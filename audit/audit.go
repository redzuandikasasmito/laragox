// Package audit lets people open the log viewer and the activity log on a
// live server without wiring up their own sign-in: they enter a shared access
// token once, and a session remembers them.
//
// Set AUDIT_TOKEN (at least 16 characters) in the server's environment and
// install the package next to the viewers:
//
//	Packages: []laravel.Package{audit.New(), logviewer.New(), activitylog.New()},
//
// Then open /audit/login. Local development (APP_ENV=local) needs no token.
// Serve the application over HTTPS, because the token is sent in a form.
//
// To use your own users instead of a token, leave AUDIT_TOKEN empty and set
// Authorize on each viewer.
package audit

import (
	"crypto/subtle"
	"embed"
	"io/fs"
	"net/url"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

//go:embed views
var views embed.FS

const sessionKey = "laragox.audit"

const (
	maxFailures = 5
	lockout     = 15 * time.Minute
	minToken    = 16
)

// Gate is the package. Install it with laravel.Options.Packages.
type Gate struct {
	mu       sync.Mutex
	failures map[string]*attempts // ponytail: in-memory per process, move to the cache for multi-server setups
	path     string
	token    string
	home     string
}

type attempts struct {
	count int
	until time.Time
}

// New returns the package.
func New() *Gate { return &Gate{} }

// Register installs the package in an application.
func (g *Gate) Register(app *laravel.Registrar) error {
	env := app.Env()
	g.path = BasePath(env)
	g.token = env.String("AUDIT_TOKEN", "")
	g.home = env.String("ACTIVITY_LOG_PATH", "/activity-log")
	g.failures = map[string]*attempts{}

	if g.token == "" {
		return nil
	}
	if len(g.token) < minToken {
		return errTokenTooShort
	}

	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("audit", files)
	app.Web(func(route *routing.Router, _ *config.Config) {
		route.Get(g.path+"/login", g.Form).Name("audit.login")
		route.Post(g.path+"/login", g.Login).Name("audit.login.store")
		route.Post(g.path+"/logout", g.Logout).Name("audit.logout")
	})

	return nil
}

type loginError string

func (e loginError) Error() string { return string(e) }

const errTokenTooShort = loginError("AUDIT_TOKEN must be at least 16 characters")

// BasePath is where the audit routes live. AUDIT_PATH sets it.
func BasePath(env *config.Env) string {
	return "/" + strings.Trim(env.String("AUDIT_PATH", "/audit"), "/")
}

// Allowed reports whether the request's session signed in with the token.
func Allowed(r *web.Request) bool {
	return r.HasSession() && r.Session().Get(sessionKey) == true
}

// LoginRedirect sends a visitor to the sign-in page, then back to where they were.
func LoginRedirect(env *config.Env, r *web.Request) *web.Response {
	return web.Redirect(BasePath(env) + "/login?next=" + url.QueryEscape(r.URL.RequestURI()))
}

// Enabled reports whether token sign-in is configured.
func Enabled(env *config.Env) bool { return env.String("AUDIT_TOKEN", "") != "" }

// Nav describes the header shared by the viewers.
type Nav struct {
	Active                 string
	Activity, Logs, Logout string
	SignOut                bool
}

// NavFor builds the header for the viewer named active ("activity" or "logs").
func NavFor(env *config.Env, active string) Nav {
	return Nav{
		Active:   active,
		Activity: "/" + strings.Trim(env.String("ACTIVITY_LOG_PATH", "/activity-log"), "/"),
		Logs:     "/" + strings.Trim(env.String("LOG_VIEWER_PATH", "/log-viewer"), "/"),
		Logout:   BasePath(env) + "/logout",
		SignOut:  Enabled(env),
	}
}

type form struct {
	Next  string
	Error string
}

// Form answers GET <path>/login.
func (g *Gate) Form(r *web.Request) *web.Response {
	return web.View("audit::login", form{Next: safeNext(r.URL.Query().Get("next"), g.home)})
}

// Login answers POST <path>/login.
func (g *Gate) Login(r *web.Request) *web.Response {
	var in struct {
		Token string `json:"token"`
		Next  string `json:"next"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	next := safeNext(in.Next, g.home)

	ip := r.IP()
	if g.locked(ip) {
		return web.View("audit::login", form{Next: next, Error: "Too many attempts. Try again in a few minutes."}).WithStatus(429)
	}
	if subtle.ConstantTimeCompare([]byte(in.Token), []byte(g.token)) != 1 {
		g.fail(ip)

		return web.View("audit::login", form{Next: next, Error: "That token is not correct."}).WithStatus(422)
	}

	g.clear(ip)
	r.Session().Regenerate()
	r.Session().Put(sessionKey, true)

	return web.Redirect(next)
}

// Logout answers POST <path>/logout.
func (g *Gate) Logout(r *web.Request) *web.Response {
	r.Session().Forget(sessionKey)

	return web.Redirect(g.path + "/login")
}

// safeNext only follows paths on this site, so the page can't redirect elsewhere.
func safeNext(next, fallback string) string {
	if strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") && !strings.Contains(next, "\\") {
		return next
	}

	return fallback
}

func (g *Gate) locked(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	a := g.failures[ip]

	return a != nil && a.count >= maxFailures && time.Now().Before(a.until)
}

func (g *Gate) fail(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	a := g.failures[ip]
	if a == nil || time.Now().After(a.until) {
		a = &attempts{}
		g.failures[ip] = a
	}
	a.count++
	a.until = time.Now().Add(lockout)
}

func (g *Gate) clear(ip string) {
	g.mu.Lock()
	delete(g.failures, ip)
	g.mu.Unlock()
}
