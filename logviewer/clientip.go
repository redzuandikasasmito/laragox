package logviewer

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"go.laravel.com/web"
)

// The framework's own request lines carry no IP, so the package remembers the
// IP of each request for a short while and adds it to every record that
// request logs, including the "GET /path 200" line written when it finishes.
//
// ponytail: in-memory and per process; entries live ttl so memory stays bounded.
// Move to a request-scoped value if the framework adds one.
const ipTTL = 2 * time.Minute

type ipTable struct {
	mu      sync.Mutex
	byID    map[string]ipEntry
	nextGC  time.Time
	nowFunc func() time.Time
}

type ipEntry struct {
	ip      string
	expires time.Time
}

func newIPTable() *ipTable {
	return &ipTable{byID: map[string]ipEntry{}, nowFunc: time.Now}
}

func (t *ipTable) put(id, ip string) {
	now := t.nowFunc()
	t.mu.Lock()
	defer t.mu.Unlock()
	if now.After(t.nextGC) {
		for k, e := range t.byID {
			if now.After(e.expires) {
				delete(t.byID, k)
			}
		}
		t.nextGC = now.Add(ipTTL / 2)
	}
	t.byID[id] = ipEntry{ip, now.Add(ipTTL)}
}

func (t *ipTable) get(id string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.byID[id]

	return e.ip, ok
}

// remember records the IP of every request before it is routed.
func (t *ipTable) remember(r *web.Request, next web.Next) *web.Response {
	if id := r.ID(); id != "" {
		t.put(id, r.IP())
	}

	return next(r)
}

// ipHandler adds the request's IP as "ip" to records logged with its context.
type ipHandler struct {
	slog.Handler
	ips *ipTable
}

func (h ipHandler) Handle(ctx context.Context, rec slog.Record) error {
	if id := web.RequestID(ctx); id != "" {
		if ip, ok := h.ips.get(id); ok {
			rec.AddAttrs(slog.String("ip", ip))
		}
	}

	return h.Handler.Handle(ctx, rec)
}

func (h ipHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return ipHandler{h.Handler.WithAttrs(attrs), h.ips}
}

func (h ipHandler) WithGroup(name string) slog.Handler {
	return ipHandler{h.Handler.WithGroup(name), h.ips}
}
