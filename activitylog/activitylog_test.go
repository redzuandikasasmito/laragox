package activitylog_test

import (
	"context"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/redzuandikasasmito/laragox/activitylog"
)

func allow(cfg *activitylog.Config) { cfg.Authorize = func(*web.Request) bool { return true } }

func newApp(t testing.TB, configure ...func(*activitylog.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{activitylog.New(configure...)},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/invoice", func(r *web.Request) *web.Response {
					err := activitylog.Log(r, "Created invoice").
						Event("created").On("invoice", 7).With("total", 4999).Save()
					if err != nil {
						return web.Fail(err)
					}

					return web.Text("ok")
				})
			},
		},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
}

func TestRecordsActivityAndListsIt(t *testing.T) {
	client := newApp(t, allow)

	client.Get("/invoice").AssertOK()

	rows, err := model.Query[activitylog.Activity]().Get(client.Context())
	if err != nil || len(rows) != 1 {
		t.Fatalf("got %d rows, err %v; want 1 row", len(rows), err)
	}
	if got := rows[0]; got.Description != "Created invoice" || *got.SubjectID != "7" || *got.Event != "created" || got.RequestID == nil {
		t.Fatalf("unexpected row: %+v", got)
	}

	client.Get("/activity-log").AssertOK().AssertSee("Created invoice").AssertSee("invoice #7")
	client.Get("/activity-log?event=deleted").AssertOK().AssertDontSee("Created invoice")
}

func TestOnlyLocalMayOpenThePageByDefault(t *testing.T) {
	newApp(t).Get("/activity-log").AssertStatus(403)
}

type Product struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Secret    string    `json:"secret"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func TestObserveRecordsModelChangesWithoutHiddenColumns(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers:   []db.Driver{sqlite.Driver},
		Packages:  []laravel.Package{activitylog.New(allow)},
		Listeners: activitylog.Observe[Product]("secret"),
		Migrations: []db.Migration{{Name: "2026_12_02_000000_create_products_table", Run: func(ctx context.Context) error {
			return schema.Create(ctx, "products", func(table *schema.Blueprint) {
				table.ID()
				table.String("name")
				table.String("secret")
				table.Timestamps()
			})
		}}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)

	ctx := client.Context()
	p := Product{Name: "Pen", Secret: "s1"}
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	p.Name, p.Secret = "Pencil", "s2"
	if err := model.Save(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if err := model.Delete(ctx, &p); err != nil {
		t.Fatal(err)
	}

	rows, err := model.Query[activitylog.Activity]().OrderBy("id").Get(ctx)
	if err != nil || len(rows) != 3 {
		t.Fatalf("got %d rows, err %v; want 3", len(rows), err)
	}
	for i, want := range []string{"created", "updated", "deleted"} {
		if got := *rows[i].Event; got != want {
			t.Errorf("row %d event = %s, want %s", i, got, want)
		}
		if _, leaked := rows[i].Properties.V["secret"]; leaked {
			t.Errorf("row %d recorded the hidden column", i)
		}
	}
	client.Get("/activity-log").AssertOK().AssertSee("name: Pen → Pencil")
	if _, ok := rows[1].Properties.V["name"]; !ok {
		t.Errorf("update did not record the name change: %v", rows[1].Properties.V)
	}
}

func TestShowsUserNamesWhenResolverIsSet(t *testing.T) {
	client := newApp(t, allow, func(cfg *activitylog.Config) {
		cfg.Causers = func(_ context.Context, ids []string) (map[string]string, error) {
			return map[string]string{"5": "Dewi"}, nil
		}
	})
	if err := activitylog.Log(client.Context(), "Reset password").By(5).Save(); err != nil {
		t.Fatal(err)
	}

	client.Get("/activity-log").AssertOK().AssertSee("Dewi (#5)")
}

func TestFiltersByARangeAndShowsTheIP(t *testing.T) {
	client := newApp(t, allow)
	client.Get("/invoice").AssertOK()

	now := time.Now()
	layout := "2006-01-02T15:04"
	around := "from=" + now.Add(-time.Hour).Format(layout) + "&to=" + now.Add(time.Hour).Format(layout)
	later := "from=" + now.Add(time.Hour).Format(layout)
	earlier := "to=" + now.Add(-time.Hour).Format(layout)

	client.Get("/activity-log?" + around).AssertOK().AssertSee("Created invoice").AssertSee("IP address")
	client.Get("/activity-log?" + later).AssertOK().AssertDontSee("Created invoice")
	client.Get("/activity-log?" + earlier).AssertOK().AssertDontSee("Created invoice")
}
