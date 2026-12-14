package notify

import (
	"testing"
	"time"
)

func ptr(n int) *int { return &n }

func TestQuietUntil(t *testing.T) {
	night := Policy{QuietStart: ptr(22 * 60), QuietEnd: ptr(8 * 60), TimeZone: "Asia/Kuala_Lumpur"}
	kl, _ := time.LoadLocation("Asia/Kuala_Lumpur")
	at := func(h, m int) time.Time { return time.Date(2026, 12, 14, h, m, 0, 0, kl) }
	for _, c := range []struct {
		now    time.Time
		zone   string
		inside bool
		until  time.Time
	}{
		{at(23, 30), "", true, at(8, 0).AddDate(0, 0, 1)},
		{at(2, 0), "", true, at(8, 0)},
		{at(8, 0), "", false, time.Time{}},
		{at(21, 59), "", false, time.Time{}},
		// A device in London at 15:30 UTC (23:30 in KL) is outside its own quiet hours.
		{at(23, 30), "Europe/London", false, time.Time{}},
	} {
		until, inside := night.quietUntil(c.now, c.zone)
		if inside != c.inside || (inside && !until.Equal(c.until)) {
			t.Errorf("%v in %q: %v %v, want %v %v", c.now, c.zone, until, inside, c.until, c.inside)
		}
	}
	day := Policy{QuietStart: ptr(12 * 60), QuietEnd: ptr(13 * 60)}
	if until, inside := day.quietUntil(time.Date(2026, 12, 14, 12, 30, 0, 0, time.UTC), "Mars/Base"); !inside ||
		!until.Equal(time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC)) {
		t.Errorf("same-day window with unknown zone: %v %v", until, inside)
	}
	if _, inside := (Policy{}).quietUntil(time.Now(), ""); inside {
		t.Error("no quiet hours")
	}
}

func TestPolicyValidate(t *testing.T) {
	good := Policy{QuietStart: ptr(1320), QuietEnd: ptr(480), TimeZone: "Asia/Kuala_Lumpur", MarketingDaily: map[string]int{"push": 3},
		SMSDaily: ptr(100), SendsPerMinute: ptr(60)}
	if !good.validate() {
		t.Fatal("valid policy refused")
	}
	for name, p := range map[string]Policy{
		"half window":   {QuietStart: ptr(1)},
		"empty window":  {QuietStart: ptr(60), QuietEnd: ptr(60)},
		"out of range":  {QuietStart: ptr(1440), QuietEnd: ptr(1)},
		"bad zone":      {TimeZone: "Mars/Base"},
		"local zone":    {TimeZone: "Local"},
		"bad channel":   {MarketingDaily: map[string]int{"fax": 1}},
		"negative caps": {SMSDaily: ptr(-1)},
	} {
		if p.validate() {
			t.Errorf("%s accepted", name)
		}
	}
	if family("fcm") != "push" || family("sms") != "sms" {
		t.Error("family")
	}
}
