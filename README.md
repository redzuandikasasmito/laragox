# laragox

Community packages for [Laravel for Go](https://go.laravel.com).

| Package | What it does |
| --- | --- |
| `logviewer` | Web page for the `daily` log files: file picker, level filter, search, pagination. Reads text and JSON logs. |
| `audit` | Token sign-in so the two pages can be opened on a live server without building your own login. |
| `activitylog` | "Who did what to which record" in an `activities` table, with a browse page and `activitylog:clean`. |

Tested with `go.laravel.com` v0.2.0. The framework is pre-1.0, so its APIs may change between releases.

## Install

```shell
go get github.com/redzuandikasasmito/laragox
```

```go
// bootstrap/app.go
Packages: []laravel.Package{logviewer.New(), activitylog.New()},
```

Run `laravel migrate` once for the activity table. Set `LOG_CHANNEL=stderr,daily` so there are files to read.

Both pages are visible only when `APP_ENV=local`. Pick one way to open them on a live server.

**A. Shared access token** (no login system needed):

```go
Packages: []laravel.Package{audit.New(), logviewer.New(), activitylog.New()},
```

```ini
AUDIT_TOKEN=at-least-16-characters-long
```

Then open `/audit/login`, enter the token once, and use the **Activity** and **Logs** tabs. Visitors without a session are sent to the sign-in page and back. Five wrong tries lock an IP out for 15 minutes (kept in memory per process). The app refuses to start if the token is shorter than 16 characters. Serve the site over HTTPS.

**B. Your own users:**

```go
logviewer.New(func(cfg *logviewer.Config) {
	cfg.Authorize = func(r *web.Request) bool { return models.CurrentUser(r).IsAdmin }
})
```

## Record activity

```go
activitylog.Log(r, "Created invoice").
	Event("created").
	On("invoice", invoice.ID).
	With("total", invoice.Total).
	Save()
```

The signed-in user, request ID and IP are filled in automatically.

### Record model changes automatically

```go
Listeners: append(listeners.All, activitylog.Observe[models.Product]("cost_price")...),
```

Every create, update (old and new value per column) and delete of `Product` is recorded in the same transaction as the change. `password` and `remember_token`, plus any column you name, are never stored. Raw SQL and bulk writes skip model events, so they are not recorded.

Updates are stored per changed column and shown as `name: Pen → Pencil`.

### Show user names

```go
activitylog.New(func(cfg *activitylog.Config) {
	cfg.Causers = func(ctx context.Context, ids []string) (map[string]string, error) {
		users, err := model.Query[models.User]().WhereIn("id", ids).Get(ctx)
		names := map[string]string{}
		for _, u := range users {
			names[strconv.FormatInt(u.ID, 10)] = u.Name
		}
		return names, err
	}
})
```

### Log sign-ins

Laravel for Go v0.2.0 dispatches no sign-in or sign-out events, so record them where you call `auth.Attempt` and `auth.Logout`:

```go
activitylog.Log(r, "Signed in").Event("login").Save()
activitylog.Log(r, "Signed out").Event("logout").Save()
```

Call it after `auth.Attempt` succeeds, so the user is already the causer. Call it before `auth.Logout`, while the user is still signed in.

## Settings

| Variable | Default |
| --- | --- |
| `LOG_VIEWER_ENABLED`, `LOG_VIEWER_PATH`, `LOG_VIEWER_DIR`, `LOG_VIEWER_PER_PAGE` | on, `/log-viewer`, `storage/logs`, `50` |
| `AUDIT_TOKEN`, `AUDIT_PATH` | none (sign-in off), `/audit` |
| `ACTIVITY_LOG_ENABLED`, `ACTIVITY_LOG_PATH`, `ACTIVITY_LOG_PER_PAGE` | on, `/activity-log`, `25` |

## Develop

```shell
go test ./...
```
