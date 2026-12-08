package support

import (
	"testing"
	"time"
)

func TestFirstResponseSLA(t *testing.T) {
	due := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	before := due.Add(-time.Microsecond)
	for _, test := range []struct {
		name              string
		responded, closed *time.Time
		now               time.Time
		want              string
	}{
		{name: "active", now: before, want: "running"},
		{name: "deadline", now: due, want: "overdue"},
		{name: "early response", responded: &before, now: due, want: "met"},
		{name: "response at deadline", responded: &due, now: due, want: "breached"},
		{name: "closed early without response", closed: &before, now: due, want: "canceled"},
		{name: "closed at deadline without response", closed: &due, now: due, want: "breached"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := firstResponseSLA(due, test.responded, 0, test.closed, test.now)
			if got.State != test.want {
				t.Fatalf("state = %q, want %q", got.State, test.want)
			}
		})
	}
}
