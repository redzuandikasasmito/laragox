// Package logviewer adds a read-only web page for the application's daily log
// files (the `daily` log channel, written to storage/logs).
//
// Install it with laravel.Options.Packages:
//
//	Packages: []laravel.Package{logviewer.New()},
//
// then open /log-viewer. By default only APP_ENV=local may see it. On a live
// server, install the audit package and set AUDIT_TOKEN to sign in with a
// token, or set Config.Authorize to use your own admins.
package logviewer

import (
	"embed"
	"io/fs"
	"log/slog"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redzuandikasasmito/laragox/audit"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

//go:embed views
var views embed.FS

// Config is the package's settings.
type Config struct {
	// Enabled turns the page on. LOG_VIEWER_ENABLED sets it; on unless set.
	Enabled bool
	// Path is the URL of the page. LOG_VIEWER_PATH sets it.
	Path string
	// Dir holds the *.log files. LOG_VIEWER_DIR sets it; defaults to storage/logs.
	Dir string
	// PerPage is the number of records on a page. LOG_VIEWER_PER_PAGE sets it.
	PerPage int
	// CaptureIP adds each request's IP address to its log lines, so the page can
	// show it. LOG_VIEWER_CAPTURE_IP sets it; on unless set. IP addresses are
	// personal data: turn it off if you must not keep them.
	CaptureIP bool
	// Authorize decides who may open the page. Defaults to APP_ENV=local only.
	Authorize func(r *web.Request) bool
}

// Viewer is the package. Install it with laravel.Options.Packages.
type Viewer struct {
	configure   []func(cfg *Config)
	cfg         Config
	env         *config.Env
	defaultAuth bool
}

// New returns the package. Each configure function changes the settings read
// from the environment.
func New(configure ...func(cfg *Config)) *Viewer {
	return &Viewer{configure: configure}
}

// Register installs the package in an application.
func (v *Viewer) Register(app *laravel.Registrar) error {
	env, appCfg := app.Env(), app.Config()
	v.cfg = Config{
		Enabled:   env.Bool("LOG_VIEWER_ENABLED", true),
		Path:      "/" + strings.Trim(env.String("LOG_VIEWER_PATH", "/log-viewer"), "/"),
		Dir:       env.String("LOG_VIEWER_DIR", appCfg.App.StoragePath("logs")),
		PerPage:   env.Int("LOG_VIEWER_PER_PAGE", 50),
		CaptureIP: env.Bool("LOG_VIEWER_CAPTURE_IP", true),
	}
	for _, change := range v.configure {
		change(&v.cfg)
	}
	v.env = env
	if v.defaultAuth = v.cfg.Authorize == nil; v.defaultAuth {
		local := appCfg.App.Env == config.Local
		v.cfg.Authorize = func(r *web.Request) bool { return local || audit.Allowed(r) }
	}
	if !v.cfg.Enabled {
		return nil
	}

	if v.cfg.CaptureIP {
		ips := newIPTable()
		app.Middleware(func(m *laravel.Middleware) { m.Global.Prepend(web.MiddlewareFunc(ips.remember)) })
		app.LogHandler(func(next slog.Handler) slog.Handler { return ipHandler{next, ips} })
	}

	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("logviewer", files)
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get(v.cfg.Path, v.Index).Name("logviewer.index")
	})

	return nil
}

type page struct {
	Nav                 audit.Nav
	Path                string
	Files               []string
	File, Level, Query  string
	From, To            string
	Levels              []string
	Entries             []Entry
	Total, Number, Last int
	Prev, Next          string
}

var levels = []string{"error", "warning", "info", "debug"}

// Index answers GET <path> with the records of one log file, newest first.
func (v *Viewer) Index(r *web.Request) *web.Response {
	if !v.cfg.Authorize(r) {
		if v.defaultAuth && audit.Enabled(v.env) {
			return audit.LoginRedirect(v.env, r)
		}

		return web.Abort(403)
	}

	names := v.files()
	q := r.URL.Query()
	p := page{Nav: audit.NavFor(v.env, "logs"), Path: v.cfg.Path, Files: names, Levels: levels, Level: q.Get("level"), From: q.Get("from"), To: q.Get("to"), Query: strings.TrimSpace(q.Get("q"))}

	// Only names found in the directory are opened, so ?file= can't traverse paths.
	p.File = q.Get("file")
	if !slices.Contains(names, p.File) && len(names) > 0 {
		p.File = names[0]
	}

	if p.File != "" {
		all, err := readEntries(filepath.Join(v.cfg.Dir, p.File))
		if err != nil {
			return web.Fail(err)
		}
		slices.Reverse(all)
		p.Entries = filter(all, p.Level, p.Query, parseRange(p.From, p.To))
	}

	p.Total = len(p.Entries)
	size := max(v.cfg.PerPage, 1)
	p.Last = max((p.Total+size-1)/size, 1)
	p.Number = min(max(atoi(q.Get("page")), 1), p.Last)
	p.Entries = p.Entries[min((p.Number-1)*size, p.Total):min(p.Number*size, p.Total)]
	if p.Number > 1 {
		p.Prev = p.url(p.Number - 1)
	}
	if p.Number < p.Last {
		p.Next = p.url(p.Number + 1)
	}

	return web.View("logviewer::index", p)
}

func (p page) url(n int) string {
	return p.Path + "?" + url.Values{
		"file": {p.File}, "level": {p.Level}, "q": {p.Query}, "from": {p.From}, "to": {p.To}, "page": {strconv.Itoa(n)},
	}.Encode()
}

func (v *Viewer) files() []string {
	paths, _ := filepath.Glob(filepath.Join(v.cfg.Dir, "*.log"))
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(p)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))

	return names
}

// timeRange is the optional window the From and To fields select. To is
// exclusive; parseRange moves it to the end of the minute the visitor chose.
type timeRange struct{ from, to time.Time }

const minuteLayout = "2006-01-02T15:04" // what <input type="datetime-local"> sends

// parseRange reads the From and To fields in the server's time zone. A field
// that is empty or not a date leaves that end of the window open.
func parseRange(from, to string) timeRange {
	var r timeRange
	if t, err := time.ParseInLocation(minuteLayout, from, time.Local); err == nil {
		r.from = t
	}
	if t, err := time.ParseInLocation(minuteLayout, to, time.Local); err == nil {
		r.to = t.Add(time.Minute)
	}

	return r
}

func (r timeRange) contains(t time.Time) bool {
	if r.from.IsZero() && r.to.IsZero() {
		return true
	}
	if t.IsZero() {
		return false
	}

	return (r.from.IsZero() || !t.Before(r.from)) && (r.to.IsZero() || t.Before(r.to))
}

func filter(entries []Entry, level, query string, window timeRange) []Entry {
	query = strings.ToLower(query)
	out := entries[:0:0]
	for _, e := range entries {
		if level != "" && e.Level != level {
			continue
		}
		if query != "" && !e.matches(query) {
			continue
		}
		if !window.contains(e.At) {
			continue
		}
		out = append(out, e)
	}

	return out
}

func (e Entry) matches(query string) bool {
	if strings.Contains(strings.ToLower(e.Message), query) || strings.Contains(e.IP, query) {
		return true
	}
	for _, f := range e.Fields {
		if strings.Contains(strings.ToLower(f.Key+"="+f.Value), query) {
			return true
		}
	}

	return false
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)

	return n
}
