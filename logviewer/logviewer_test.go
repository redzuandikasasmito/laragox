package logviewer_test

import (
	"os"
	"path/filepath"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/redzuandikasasmito/laragox/logviewer"
)

func allow(cfg *logviewer.Config) { cfg.Authorize = func(*web.Request) bool { return true } }

const sample = `time=2026-12-01T10:00:00.000Z level=INFO msg="Order placed." order=1042 request_id=abc
time=2026-12-01T10:01:00.000Z level=ERROR msg="charge declined" path=/orders note="said \"no\""
{"time":"2026-12-01T10:02:00Z","level":"warning","message":"slow mail","provider":"smtp"}
`

func newApp(t testing.TB, dir string, configure ...func(*logviewer.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{logviewer.New(configure...)},
	}, laraveltest.Env(map[string]string{"LOG_VIEWER_DIR": dir}))
}

func logDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "laravel-2026-12-01.log"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestOnlyLocalMayOpenThePageByDefault(t *testing.T) {
	newApp(t, logDir(t)).Get("/log-viewer").AssertStatus(403)
}

func TestShowsTextAndJSONRecordsAndFilters(t *testing.T) {
	client := newApp(t, logDir(t), allow)

	client.Get("/log-viewer").AssertOK().
		AssertSee("Order placed.").AssertSee("charge declined").AssertSee("slow mail")

	client.Get("/log-viewer?level=error").AssertOK().
		AssertSee("charge declined").AssertDontSee("Order placed.")

	client.Get("/log-viewer?q=smtp").AssertOK().
		AssertSee("slow mail").AssertDontSee("charge declined")
}

func TestFileParamCannotEscapeTheDirectory(t *testing.T) {
	// An unknown name falls back to the newest file instead of being opened.
	newApp(t, logDir(t), allow).Get("/log-viewer?file=../../etc/passwd").AssertOK().AssertSee("Order placed.")
}
