// Package activitylog records what users do in the application ("who did what
// to which record, and when") in the activities table, and adds a page to
// browse it.
//
// Install it with laravel.Options.Packages:
//
//	Packages: []laravel.Package{activitylog.New()},
//
// then record activity from handlers, jobs, or commands:
//
//	activitylog.Log(r, "Created invoice").
//		Event("created").
//		On("invoice", invoice.ID).
//		With("total", invoice.Total).
//		Save()
//
// The causer is the signed-in user (auth.ID), and the request ID and IP are
// filled in when the context is a request. Browse the records at /activity-log.
// By default only APP_ENV=local may open the page. On a live server, install
// the audit package and set AUDIT_TOKEN to sign in with a token, or set
// Config.Authorize to use your own admins.
package activitylog

import (
	"context"
	"embed"
	"io/fs"
	"strings"
	"time"

	"github.com/redzuandikasasmito/laragox/audit"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/redzuandikasasmito/laragox/activitylog/migrations"
)

//go:embed views
var views embed.FS

// Config is the package's settings.
type Config struct {
	// Enabled turns the page on. ACTIVITY_LOG_ENABLED sets it; on unless set.
	// Recording with Log always works.
	Enabled bool
	// Path is the URL of the page. ACTIVITY_LOG_PATH sets it.
	Path string
	// PerPage is the number of records on a page. ACTIVITY_LOG_PER_PAGE sets it.
	PerPage int
	// Causers turns user IDs into display names for the page, for example by
	// querying the users table. Optional; without it the page shows "#ID".
	Causers func(ctx context.Context, ids []string) (map[string]string, error)
	// Authorize decides who may open the page. Defaults to APP_ENV=local only.
	Authorize func(r *web.Request) bool
}

// Activity is one recorded action.
type Activity struct {
	ID          int64                    `json:"id"`
	LogName     string                   `json:"log_name"`
	Event       *string                  `json:"event"`
	Description string                   `json:"description"`
	SubjectType *string                  `json:"subject_type"`
	SubjectID   *string                  `json:"subject_id"`
	CauserID    *string                  `json:"causer_id"`
	Properties  *db.JSON[map[string]any] `json:"properties"`
	RequestID   *string                  `json:"request_id"`
	IP          *string                  `json:"ip"`
	CreatedAt   time.Time                `json:"created_at"`
}

// TableName is the table the package writes to.
func (Activity) TableName() string { return "activities" }

// Logger is the package. Install it with laravel.Options.Packages.
type Logger struct {
	configure   []func(cfg *Config)
	cfg         Config
	env         *config.Env
	defaultAuth bool
}

// New returns the package. Each configure function changes the settings read
// from the environment.
func New(configure ...func(cfg *Config)) *Logger {
	return &Logger{configure: configure}
}

// Register installs the package in an application.
func (l *Logger) Register(app *laravel.Registrar) error {
	env, appCfg := app.Env(), app.Config()
	l.cfg = Config{
		Enabled: env.Bool("ACTIVITY_LOG_ENABLED", true),
		Path:    "/" + strings.Trim(env.String("ACTIVITY_LOG_PATH", "/activity-log"), "/"),
		PerPage: env.Int("ACTIVITY_LOG_PER_PAGE", 25),
	}
	for _, change := range l.configure {
		change(&l.cfg)
	}
	l.env = env
	if l.defaultAuth = l.cfg.Authorize == nil; l.defaultAuth {
		local := appCfg.App.Env == config.Local
		l.cfg.Authorize = func(r *web.Request) bool { return local || audit.Allowed(r) }
	}

	app.Migrations(migrations.All...)
	app.Commands(&Clean{})
	if !l.cfg.Enabled {
		return nil
	}

	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("activitylog", files)
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get(l.cfg.Path, l.Index).Name("activitylog.index")
	})

	return nil
}

// Entry builds one activity. Start it with Log.
type Entry struct {
	ctx context.Context
	a   Activity
}

// Log starts recording an activity described by description. ctx is a request
// in handlers, or the ctx that jobs and commands receive.
func Log(ctx context.Context, description string) *Entry {
	e := &Entry{ctx: ctx, a: Activity{LogName: "default", Description: description}}
	if id := auth.ID(ctx); id != "" {
		e.a.CauserID = &id
	}
	if id := web.RequestID(ctx); id != "" {
		e.a.RequestID = &id
	}
	if r, ok := ctx.(*web.Request); ok {
		if ip := r.IP(); ip != "" {
			e.a.IP = &ip
		}
	}

	return e
}

// In sets the log name, to group activities (for example "billing").
func (e *Entry) In(name string) *Entry { e.a.LogName = name; return e }

// Event sets what happened, like "created", "updated", or "deleted".
func (e *Entry) Event(event string) *Entry { e.a.Event = &event; return e }

// On sets the record the activity is about.
func (e *Entry) On(subjectType string, id any) *Entry {
	e.a.SubjectType = &subjectType
	sid := toString(id)
	e.a.SubjectID = &sid

	return e
}

// By overrides the causer, for example for work done by a command.
func (e *Entry) By(id any) *Entry {
	cid := toString(id)
	e.a.CauserID = &cid

	return e
}

// With adds a detail, like the old and new value of a field.
func (e *Entry) With(key string, value any) *Entry {
	if e.a.Properties == nil {
		e.a.Properties = &db.JSON[map[string]any]{V: map[string]any{}}
	}
	e.a.Properties.V[key] = value

	return e
}

// Save writes the activity.
func (e *Entry) Save() error {
	e.a.CreatedAt = date.Now(e.ctx)

	return model.Create(e.ctx, &e.a)
}
