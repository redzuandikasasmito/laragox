package audit_test

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/redzuandikasasmito/laragox/audit"
	"github.com/redzuandikasasmito/laragox/logviewer"
)

const token = "a-long-enough-secret"

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	dir := t.TempDir()
	line := `time=2026-12-01T10:00:00.000Z level=INFO msg="Order placed."` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "laravel-2026-12-01.log"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{audit.New(), logviewer.New()},
	}, laraveltest.Env(map[string]string{"AUDIT_TOKEN": token, "LOG_VIEWER_DIR": dir}))
}

func TestVisitorsAreSentToSignIn(t *testing.T) {
	newApp(t).Get("/log-viewer").AssertRedirect("/audit/login?next=%2Flog-viewer")
}

func TestRightTokenOpensTheViewer(t *testing.T) {
	client := newApp(t)

	client.Post("/audit/login", url.Values{"token": {token}, "next": {"/log-viewer"}}).AssertRedirect("/log-viewer")
	client.Get("/log-viewer").AssertOK().AssertSee("Order placed.").AssertSee("Sign out")

	client.Post("/audit/logout", nil).AssertRedirect("/audit/login")
	client.Get("/log-viewer").AssertRedirect("/audit/login?next=%2Flog-viewer")
}

func TestWrongTokenIsRejectedAndLockedOut(t *testing.T) {
	client := newApp(t)

	for range 5 {
		client.Post("/audit/login", url.Values{"token": {"nope"}}).AssertStatus(422)
	}
	client.Post("/audit/login", url.Values{"token": {token}}).AssertStatus(429)
	client.Get("/log-viewer").AssertRedirect("/audit/login?next=%2Flog-viewer")
}

func TestNextCannotLeaveTheSite(t *testing.T) {
	newApp(t).Post("/audit/login", url.Values{"token": {token}, "next": {"//evil.example"}}).
		AssertRedirect("/activity-log")
}

func TestShortTokenStopsTheApplication(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(map[string]string{"AUDIT_TOKEN": "short"}),
		Packages: []laravel.Package{audit.New()},
	})
	if err == nil || !strings.Contains(err.Error(), "at least 16") {
		t.Fatalf("got %v, want a token length error", err)
	}
}
