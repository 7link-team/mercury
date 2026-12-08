package support

import (
	"testing"
	"time"
)

func TestBusinessHoursExceptions(t *testing.T) {
	hours := BusinessHours{
		Mode: "business", TimeZone: "Asia/Kuala_Lumpur",
		Days:       []BusinessDay{{time.Monday, 540, 1020}},
		Exceptions: []BusinessDate{{Date: "2026-01-05", Closed: true}, {Date: "2026-01-06", StartMinute: 1200, EndMinute: 1260}},
	}
	if err := hours.validate(); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	due, err := hours.deadline(start, 30)
	if err != nil || due == nil || !due.Equal(time.Date(2026, 1, 6, 12, 30, 0, 0, time.UTC)) {
		t.Fatalf("exception deadline = %v, %v", due, err)
	}
	for _, invalid := range []BusinessDate{
		{Date: "2026-02-30", Closed: true},
		{Date: "2026-01-05", Closed: true},
		{Date: "2026-01-07", Closed: true, EndMinute: 800},
		{Date: "2026-01-07", StartMinute: 800, EndMinute: 700},
	} {
		candidate := hours
		candidate.Exceptions = append(append([]BusinessDate(nil), hours.Exceptions...), invalid)
		if err := candidate.validate(); err == nil {
			t.Fatalf("accepted invalid calendar exception: %+v", invalid)
		}
	}
}

func TestBusinessHoursDeadline(t *testing.T) {
	for _, test := range []struct {
		name, zone, start, want string
		days                    []BusinessDay
		minutes                 int
	}{
		{"closed weekend", "Asia/Kuala_Lumpur", "2026-01-02T08:30:00Z", "2026-01-05T02:00:00Z", []BusinessDay{{time.Friday, 540, 1020}, {time.Monday, 540, 1020}}, 90},
		{"spring gap", "America/New_York", "2026-03-08T06:00:00Z", "2026-03-08T07:30:00Z", []BusinessDay{{time.Sunday, 60, 240}}, 90},
		{"fall repeated hour", "America/New_York", "2026-11-01T05:00:00Z", "2026-11-01T06:30:00Z", []BusinessDay{{time.Sunday, 60, 180}}, 90},
		{"minute after midnight", "UTC", "2026-01-02T23:59:00Z", "2026-01-03T00:01:00Z", []BusinessDay{{time.Friday, 1380, 1440}, {time.Saturday, 0, 60}}, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			start, err := time.Parse(time.RFC3339, test.start)
			if err != nil {
				t.Fatal(err)
			}
			hours := BusinessHours{Mode: "business", TimeZone: test.zone, Days: test.days}
			if err := hours.validate(); err != nil {
				t.Fatal(err)
			}
			result, err := hours.deadline(start, test.minutes)
			if err != nil || result == nil || result.Format(time.RFC3339) != test.want {
				t.Fatalf("deadline = %v, %v, want %s", result, err, test.want)
			}
		})
	}
}
