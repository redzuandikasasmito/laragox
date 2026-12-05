# laragox

Community packages for [Laravel for Go](https://go.laravel.com): read your logs in the browser, and keep an audit trail of who changed what.

> This is a community project, not an official Laravel package. Tested with `go.laravel.com` **v0.2.0**. The framework is pre-1.0, so its APIs may change between releases.

| Package | What it does |
| --- | --- |
| [`logviewer`](#logviewer) | Web page for the `daily` log files: file picker, level filter, search, pagination. Reads text and JSON logs. |
| [`activitylog`](#activitylog) | Records who did what to which record, with a browse page, automatic model tracking, and a cleanup command. |
| [`audit`](#audit) | Token sign-in so both pages can be opened on a live server without building your own login. |

You can install any of them alone. `audit` is only needed when you want token sign-in.

## Contents

- [Requirements](#requirements)
- [Install](#install)
- [Quick start](#quick-start)
- [logviewer](#logviewer)
- [activitylog](#activitylog)
- [audit](#audit)
- [Opening the pages on a live server](#opening-the-pages-on-a-live-server)
- [All settings](#all-settings)
- [Databases](#databases)
- [Security notes](#security-notes)
- [Troubleshooting](#troubleshooting)
- [Develop and test](#develop-and-test)
- [Contributing](#contributing)
- [License](#license)

## Requirements

- Go 1.27 or newer, and an application built on `go.laravel.com` v0.2.0.
- A database the framework supports: MariaDB, MySQL, PostgreSQL, or SQLite. Only `activitylog` needs one.
- For `logviewer`: the `daily` log channel, so there are files to read.

## Install

```shell
go get github.com/redzuandikasasmito/laragox
```

List the packages in `bootstrap/app.go`:

```go
import (
	"github.com/redzuandikasasmito/laragox/activitylog"
	"github.com/redzuandikasasmito/laragox/audit"
	"github.com/redzuandikasasmito/laragox/logviewer"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{audit.New(), logviewer.New(), activitylog.New()},
		// ...
	}
}
```

Then run the migration for the activity table, and turn on log files:

```shell
laravel migrate
```

```ini
# .env
LOG_CHANNEL=stderr,daily
```

## Quick start

1. Install the packages as above and run `laravel migrate`.
2. Start the app with `APP_ENV=local`.
3. Open `/activity-log` and `/log-viewer`. Both are open on a local machine and closed everywhere else by default.
4. Record something from a handler:

   ```go
   activitylog.Log(r, "Created invoice").Event("created").On("invoice", id).Save()
   ```

5. Refresh `/activity-log` to see it.

To open the pages on a live server, see [Opening the pages on a live server](#opening-the-pages-on-a-live-server).

## logviewer

A read-only page for the application's daily log files (the `daily` log channel, written to `storage/logs`).

**Features**

- File picker for every `*.log` file, newest first.
- A table with the time, **IP address**, level, and message of every record.
- Filter by level (`error`, `warning`, `info`, `debug`).
- Filter by a **date and time range** (year, month, day, hour, and minute) with the From and To fields.
- Search in the message, the IP address, and every structured field.
- Records are shown newest first, with pagination.
- Click a record to see its fields (`request_id`, `path`, `location`, ...).
- Reads both text (`key=value`) and JSON log formats, including quoted values.
- Lines that cannot be parsed are still shown, with the level `unknown`.

**The IP address column**

The framework's own request lines (`GET /path 200`) do not carry an IP. The package adds it: a small middleware remembers each request's IP for two minutes, and a log handler adds it as `ip=...` to every record that request writes, including the line written when the request finishes. Records written before you installed the package, and records written outside a request (commands, jobs), show `-`.

IP addresses are personal data. Turn the capture off with `LOG_VIEWER_CAPTURE_IP=false` if you must not keep them. Behind a proxy or load balancer, list it in the framework's trusted proxies, or every record shows the proxy's address.

**The date and time range**

- **From** and **To** use the browser's date-time picker, so you choose the year, month, day, hour, and minute.
- They are read in the server's time zone. **To** includes the whole minute you pick: `10:09` keeps `10:09:59`.
- Leave one empty to leave that end open. A record whose time cannot be read is hidden while a range is set.

**Notes**

- Only the last 20 MB of a file is read. Older bytes in a very large file are skipped.
- The `?file=` parameter only accepts names found in the log folder, so it cannot be used to read other files.
- It never writes or deletes anything.

**Settings:** `LOG_VIEWER_ENABLED`, `LOG_VIEWER_PATH`, `LOG_VIEWER_DIR`, `LOG_VIEWER_PER_PAGE`. See [All settings](#all-settings).

## activitylog

Keeps an audit trail in the `activities` table and shows it on a page.

### What each record holds

| Column | Meaning |
| --- | --- |
| `log_name` | Group name. Default `default`. Change with `.In("billing")`. |
| `event` | What happened: `created`, `updated`, `deleted`, or any name you choose. |
| `description` | A short sentence, like `Created invoice`. |
| `subject_type`, `subject_id` | The record it is about, like `invoice` and `7`. |
| `causer_id` | The signed-in user's ID (`auth.ID`). Empty when nobody is signed in. |
| `properties` | Details as JSON (see below). |
| `request_id` | The request ID, to match a record with the same request in the log viewer. |
| `ip` | The visitor's IP address. |
| `created_at` | When it happened. |

### Record activity by hand

```go
activitylog.Log(r, "Created invoice").
	Event("created").
	On("invoice", invoice.ID).
	With("total", invoice.Total).
	Save()
```

| Method | Purpose |
| --- | --- |
| `Log(ctx, description)` | Start an entry. Pass the request in handlers, or the `ctx` that jobs and commands receive. |
| `.Event(name)` | What happened. |
| `.On(type, id)` | The record it is about. |
| `.By(id)` | Override the causer, for example in a command. |
| `.In(name)` | Group the entry under a log name. |
| `.With(key, value)` | Add a detail. Call it as often as you need. |
| `.Save()` | Write the entry. Returns an error. |

The causer, request ID, and IP are filled in for you. In jobs and commands there is no request, so the IP is empty, and the causer is empty unless you call `.By(...)`.

### Record model changes automatically

```go
Listeners: append(listeners.All, activitylog.Observe[models.Product]("cost_price")...),
```

| Model event | What is stored in `properties` |
| --- | --- |
| Create | Every field of the new record (the values after). |
| Update | Each changed column with its old and new value. |
| Delete | Every field of the removed record. |

The page shows updates as `name: Pen → Pencil`.

- `password` and `remember_token` are never stored. Name more columns in the call, like `"cost_price"` above.
- An update that only touches hidden columns creates no record.
- The activity is written in the same transaction as the change. If the change is rolled back, so is the record.
- Raw SQL and bulk writes do not trigger model events, so they are not recorded.

### Show user names

By default the page shows `#5`. Give the package a function that looks up names, and it shows `Dewi (#5)`:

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

### Log sign-ins and sign-outs

Laravel for Go v0.2.0 dispatches no sign-in or sign-out events, so record them where you call `auth.Attempt` and `auth.Logout`:

```go
// after auth.Attempt succeeds, so the user is already the causer
activitylog.Log(r, "Signed in").Event("login").Save()

// before auth.Logout, while the user is still signed in
activitylog.Log(r, "Signed out").Event("logout").Save()
```

### What is not captured

- Page views and reads.
- Raw SQL and bulk updates.
- Models you did not register with `Observe`.
- User names (only IDs are stored) and the browser's user agent.
- Failed actions that were rolled back.

### Clean up old records

The table grows forever unless you trim it:

```shell
laravel activitylog:clean --days 365
```

Run it from a scheduled task or a cron job.

### The page

`/activity-log` is a table of records, newest first, with the time, user, **IP address**, event, description, and subject. It has filters for user ID, event, subject type, log name, and a **date and time range** (From and To, down to the minute, read in the server's time zone; **To** includes its whole minute). A record with details has a toggle that shows them. Times are shown in the server's time zone.

## audit

Sign-in for the two pages, using one shared access token. It exists so you can look at logs and activity on a live server without writing a login system first.

- `/audit/login` asks for the token. After a correct one, a session remembers the visitor.
- The header of both pages gets **Activity** and **Logs** tabs and a **Sign out** button.
- A visitor without a session is sent to the sign-in page, and back to the page they wanted.
- Five wrong tries lock that IP for 15 minutes. The counter lives in memory, per process.
- The token must be at least 16 characters, or the application refuses to start.
- After sign-in, the redirect only goes to pages on your own site.

Settings: `AUDIT_TOKEN`, `AUDIT_PATH`.

## Opening the pages on a live server

By default, both pages open only when `APP_ENV=local`. Pick one way to open them in production.

**A. Shared access token** (no login system needed)

```go
Packages: []laravel.Package{audit.New(), logviewer.New(), activitylog.New()},
```

```ini
AUDIT_TOKEN=at-least-16-random-characters
```

Open `/audit/login`, enter the token once, and use the tabs. Without `AUDIT_TOKEN`, nothing opens outside `local`.

**B. Your own users**

Leave `AUDIT_TOKEN` empty and decide per page who may enter:

```go
logviewer.New(func(cfg *logviewer.Config) {
	cfg.Authorize = func(r *web.Request) bool { return models.CurrentUser(r).IsAdmin }
})

activitylog.New(func(cfg *activitylog.Config) {
	cfg.Authorize = func(r *web.Request) bool { return models.CurrentUser(r).IsAdmin }
})
```

A page with its own `Authorize` answers `403` to everyone else.

**Production checklist**

- [ ] Serve the site over HTTPS. The token is sent in a form.
- [ ] `AUDIT_TOKEN` is long and random, and stored only in the server's environment.
- [ ] `LOG_CHANNEL` includes `daily`, and `storage/logs` is writable.
- [ ] `laravel migrate` has run, so the `activities` table exists.
- [ ] A schedule runs `activitylog:clean`.
- [ ] Models with sensitive columns list those columns in `Observe`.

## All settings

Every setting can also be changed in code through the function you pass to `New`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `LOG_VIEWER_ENABLED` | `true` | Turns the log page on or off. |
| `LOG_VIEWER_PATH` | `/log-viewer` | URL of the log page. |
| `LOG_VIEWER_DIR` | `storage/logs` | Folder with the `*.log` files. |
| `LOG_VIEWER_PER_PAGE` | `50` | Records per page. |
| `LOG_VIEWER_CAPTURE_IP` | `true` | Adds each request's IP address to its log lines. |
| `ACTIVITY_LOG_ENABLED` | `true` | Turns the activity page on or off. Recording keeps working. |
| `ACTIVITY_LOG_PATH` | `/activity-log` | URL of the activity page. |
| `ACTIVITY_LOG_PER_PAGE` | `25` | Records per page. |
| `AUDIT_TOKEN` | empty | Access token. Empty turns token sign-in off. |
| `AUDIT_PATH` | `/audit` | Base URL of the sign-in routes. |

Settings available only in code:

| Field | Package | Meaning |
| --- | --- | --- |
| `Authorize func(*web.Request) bool` | `logviewer`, `activitylog` | Who may open the page. |
| `Causers func(ctx, ids) (map[string]string, error)` | `activitylog` | Looks up user names for the page. |

## Databases

- `activitylog` uses the framework's schema builder and models, so it works on every database the framework supports.
- It is tested on SQLite (the test suite) and on MariaDB (a real application).
- The migration creates one table, so it is safe on MySQL and MariaDB, where table changes cannot be rolled back.
- Ids of the subject and the causer are stored as text, so numeric and UUID keys both work.

## Security notes

- **Logs and audit records can contain personal data**, including IP addresses. Keep the pages closed to the public, and follow the privacy rules that apply to you.
- Nothing in these packages can edit or delete records from the web. The pages are read-only.
- Do not put secrets in `With(...)` or in log messages.
- Use a long random `AUDIT_TOKEN`, and rotate it by changing the environment variable and restarting.
- The lockout counter is per process. With several servers, a visitor gets five tries on each.

## Troubleshooting

| Problem | Likely cause |
| --- | --- |
| The page answers `403` | `APP_ENV` is not `local`, and neither `AUDIT_TOKEN` nor `Authorize` is set. |
| Redirected to `/audit/login` and it is a 404 | `AUDIT_TOKEN` is set, but `audit.New()` is not in `Packages`. |
| The app will not start: token too short | `AUDIT_TOKEN` has fewer than 16 characters. |
| The log page says "No log files found" | Add `daily` to `LOG_CHANNEL`, or check `LOG_VIEWER_DIR`. |
| A record is missing from the activity log | Raw SQL and bulk writes skip model events, or the model is not registered with `Observe`. |
| The IP column of the activity log is empty | The activity was written in a job or command, where there is no request. |
| The IP column of the log page shows `-` | The record is older than the install, was written outside a request, or `LOG_VIEWER_CAPTURE_IP` is `false`. |
| Every IP is the same address | The app sits behind a proxy. Add it to the framework's trusted proxies. |
| `Access denied` or SSL errors with MariaDB | Check `DATABASE_URL`. The `mysql` command-line client may need `--skip-ssl` on a local server. |

## Develop and test

```shell
go test ./...
go vet ./...
```

While you work on the library next to an application, point the application at your checkout with a workspace instead of releasing a tag:

```shell
go work init . ../laragox
```

Remove `go.work` and use `go get github.com/redzuandikasasmito/laragox@vX.Y.Z` when you finish.

## Contributing

Issues and pull requests are welcome. Please:

- keep changes small and focused,
- add a test for new behavior (the tests use the framework's `laraveltest` client),
- run `gofmt`, `go vet ./...`, and `go test ./...` before you open a pull request.

## License

MIT. See [LICENSE](LICENSE).
