package activitylog

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redzuandikasasmito/laragox/audit"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"
)

type page struct {
	Nav                             audit.Nav
	Path                            string
	Rows                            []row
	Causer, Event, LogName, Subject string
	From, To                        string
	Total, Number, Last             int
	Prev, Next                      string
}

type row struct {
	Activity
	Event, Subject, Causer, Details, Address string
}

// Index answers GET <path> with the activities, newest first.
func (l *Logger) Index(r *web.Request) *web.Response {
	if !l.cfg.Authorize(r) {
		if l.defaultAuth && audit.Enabled(l.env) {
			return audit.LoginRedirect(l.env, r)
		}

		return web.Abort(403)
	}

	q := r.URL.Query()
	p := page{
		Nav:     audit.NavFor(l.env, "activity"),
		Path:    l.cfg.Path,
		Causer:  strings.TrimSpace(q.Get("causer")),
		Event:   strings.TrimSpace(q.Get("event")),
		LogName: strings.TrimSpace(q.Get("log")),
		Subject: strings.TrimSpace(q.Get("subject")),
		From:    q.Get("from"),
		To:      q.Get("to"),
	}

	query := model.Query[Activity]()
	for col, v := range map[string]string{"causer_id": p.Causer, "event": p.Event, "log_name": p.LogName, "subject_type": p.Subject} {
		if v != "" {
			query = query.WhereEq(col, v)
		}
	}

	// Both ends are read in the server's time zone; To includes its whole minute.
	if t, err := time.ParseInLocation(minuteLayout, p.From, time.Local); err == nil {
		query = query.WhereGe("created_at", t)
	}
	if t, err := time.ParseInLocation(minuteLayout, p.To, time.Local); err == nil {
		query = query.WhereLt("created_at", t.Add(time.Minute))
	}

	size := max(l.cfg.PerPage, 1)
	paged, err := query.OrderByDesc("id").Paginate(r, pagination.Page{Number: max(atoi(q.Get("page")), 1), Size: size})
	if err != nil {
		return web.Fail(err)
	}

	names := l.causerNames(r, paged.Items())
	for _, a := range paged.Items() {
		p.Rows = append(p.Rows, newRow(a, names))
	}
	p.Total, p.Number, p.Last = paged.Total(), paged.CurrentPage(), paged.LastPage()
	if p.Number > 1 {
		p.Prev = p.url(p.Number - 1)
	}
	if p.Number < p.Last {
		p.Next = p.url(p.Number + 1)
	}

	return web.View("activitylog::index", p)
}

// causerNames asks Config.Causers for the names of the users on the page.
func (l *Logger) causerNames(ctx context.Context, items []Activity) map[string]string {
	if l.cfg.Causers == nil {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, a := range items {
		if id := deref(a.CauserID); id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	names, err := l.cfg.Causers(ctx, ids)
	if err != nil {
		slog.WarnContext(ctx, "activitylog: could not load user names", "error", err)
	}

	return names
}

func newRow(a Activity, names map[string]string) row {
	r := row{Activity: a, Event: deref(a.Event), Causer: deref(a.CauserID), Address: deref(a.IP)}
	if name := names[r.Causer]; name != "" {
		r.Causer = name + " (#" + r.Causer + ")"
	} else if r.Causer != "" {
		r.Causer = "#" + r.Causer
	}
	if a.SubjectType != nil {
		r.Subject = *a.SubjectType + " #" + deref(a.SubjectID)
	}
	if a.Properties != nil {
		for _, k := range slices.Sorted(maps.Keys(a.Properties.V)) {
			r.Details += detail(k, a.Properties.V[k]) + "\n"
		}
	}

	return r
}

// detail shows an update's change as "name: Pen → Pencil", and anything else as "key = value".
func detail(key string, v any) string {
	if m, ok := v.(map[string]any); ok && len(m) == 2 {
		old, hasOld := m["old"]
		new, hasNew := m["new"]
		if hasOld && hasNew {
			return fmt.Sprintf("%s: %v → %v", key, old, new)
		}
	}

	return fmt.Sprintf("%s = %v", key, v)
}

func (p page) url(n int) string {
	return p.Path + "?" + url.Values{
		"causer": {p.Causer}, "event": {p.Event}, "log": {p.LogName}, "subject": {p.Subject}, "from": {p.From}, "to": {p.To}, "page": {strconv.Itoa(n)},
	}.Encode()
}

// minuteLayout is what <input type="datetime-local"> sends.
const minuteLayout = "2006-01-02T15:04"

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)

	return n
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}

	return fmt.Sprint(v)
}
