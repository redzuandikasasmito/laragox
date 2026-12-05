package logviewer_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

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

func TestShowsTheIPAddressColumnAndSearchesIt(t *testing.T) {
	dir := t.TempDir()
	lines := `time=2026-12-01T10:00:00.000Z level=INFO msg="GET /a 200" status=200 ip=203.0.113.9
time=2026-12-01T10:01:00.000Z level=INFO msg="GET /b 200" status=200 ip=198.51.100.4
`
	if err := os.WriteFile(filepath.Join(dir, "laravel-2026-12-01.log"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	client := newApp(t, dir, allow)

	client.Get("/log-viewer").AssertOK().AssertSee("IP address").AssertSee("203.0.113.9").AssertSee("198.51.100.4")
	client.Get("/log-viewer?q=203.0.113").AssertOK().AssertSee("GET /a 200").AssertDontSee("GET /b 200")
}

func TestFiltersByARangeDownToTheMinute(t *testing.T) {
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })

	dir := t.TempDir()
	lines := `time=2026-12-01T10:00:30.000Z level=INFO msg="early"
time=2026-12-01T10:05:10.000Z level=INFO msg="middle"
time=2026-12-01T10:09:59.000Z level=INFO msg="late"
time=2026-12-02T08:00:00.000Z level=INFO msg="next day"
`
	if err := os.WriteFile(filepath.Join(dir, "laravel-2026-12-01.log"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	client := newApp(t, dir, allow)

	// "To" includes its whole minute: 10:09 keeps 10:09:59.
	client.Get("/log-viewer?from=2026-12-01T10:05&to=2026-12-01T10:09").AssertOK().
		AssertSee("middle").AssertSee("late").AssertDontSee("early").AssertDontSee("next day")

	client.Get("/log-viewer?from=2026-12-02T00:00").AssertOK().AssertSee("next day").AssertDontSee("middle")
	client.Get("/log-viewer?to=2026-12-01T10:00").AssertOK().AssertSee("early").AssertDontSee("middle")
	client.Get("/log-viewer?from=not-a-date").AssertOK().AssertSee("early") // a bad value leaves the end open
}
