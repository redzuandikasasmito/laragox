package activitylog

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"
)

type page struct {
	Path                            string
	Rows                            []row
	Causer, Event, LogName, Subject string
	Total, Number, Last             int
	Prev, Next                      string
}

type row struct {
	Activity
	Event, Subject, Causer, Details string
}

// Index answers GET <path> with the activities, newest first.
func (l *Logger) Index(r *web.Request) *web.Response {
	if !l.cfg.Authorize(r) {
		return web.Abort(403)
	}

	q := r.URL.Query()
	p := page{
		Path:    l.cfg.Path,
		Causer:  strings.TrimSpace(q.Get("causer")),
		Event:   strings.TrimSpace(q.Get("event")),
		LogName: strings.TrimSpace(q.Get("log")),
		Subject: strings.TrimSpace(q.Get("subject")),
	}

	query := model.Query[Activity]()
	for col, v := range map[string]string{"causer_id": p.Causer, "event": p.Event, "log_name": p.LogName, "subject_type": p.Subject} {
		if v != "" {
			query = query.WhereEq(col, v)
		}
	}

	size := max(l.cfg.PerPage, 1)
	paged, err := query.OrderByDesc("id").Paginate(r, pagination.Page{Number: max(atoi(q.Get("page")), 1), Size: size})
	if err != nil {
		return web.Fail(err)
	}

	for _, a := range paged.Items() {
		p.Rows = append(p.Rows, newRow(a))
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

func newRow(a Activity) row {
	r := row{Activity: a, Event: deref(a.Event), Causer: deref(a.CauserID)}
	if a.SubjectType != nil {
		r.Subject = *a.SubjectType + " #" + deref(a.SubjectID)
	}
	if a.Properties != nil {
		for k, v := range a.Properties.V {
			r.Details += fmt.Sprintf("%s = %v\n", k, v)
		}
	}

	return r
}

func (p page) url(n int) string {
	return p.Path + "?" + url.Values{
		"causer": {p.Causer}, "event": {p.Event}, "log": {p.LogName}, "subject": {p.Subject}, "page": {strconv.Itoa(n)},
	}.Encode()
}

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
