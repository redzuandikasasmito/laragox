# laragox

Community packages for [Laravel for Go](https://go.laravel.com).

| Package | What it does |
| --- | --- |
| `logviewer` | Web page for the `daily` log files: file picker, level filter, search, pagination. Reads text and JSON logs. |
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

Both pages are visible only when `APP_ENV=local`. Open them to your own admins:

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

## Settings

| Variable | Default |
| --- | --- |
| `LOG_VIEWER_ENABLED`, `LOG_VIEWER_PATH`, `LOG_VIEWER_DIR`, `LOG_VIEWER_PER_PAGE` | on, `/log-viewer`, `storage/logs`, `50` |
| `ACTIVITY_LOG_ENABLED`, `ACTIVITY_LOG_PATH`, `ACTIVITY_LOG_PER_PAGE` | on, `/activity-log`, `25` |

## Develop

```shell
go test ./...
```
