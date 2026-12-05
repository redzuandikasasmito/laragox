package logviewer

import (
	"testing"
	"time"
)

func TestIPTableForgetsOldRequests(t *testing.T) {
	now := time.Now()
	tbl := newIPTable()
	tbl.nowFunc = func() time.Time { return now }

	tbl.put("a", "203.0.113.9")
	if ip, ok := tbl.get("a"); !ok || ip != "203.0.113.9" {
		t.Fatalf("got %q, %v", ip, ok)
	}

	now = now.Add(ipTTL + time.Minute)
	tbl.put("b", "198.51.100.4") // a later request clears expired entries
	if _, ok := tbl.get("a"); ok {
		t.Fatal("the expired entry was kept")
	}
}
