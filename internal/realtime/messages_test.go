package realtime

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestMessageCounts(t *testing.T) {
	address := os.Getenv("IM_TEST_REDIS_URL")
	if address == "" {
		t.Skip("IM_TEST_REDIS_URL is unset")
	}
	counts, err := OpenMessageCounts(address, "test-msgs-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err != nil {
		t.Fatal(err)
	}
	defer counts.Close()
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 8, 30, 15, 0, time.UTC)
	for i := range 20 {
		if err := counts.Add(ctx, "7", now.Add(-time.Duration(i%10+1)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := counts.Add(ctx, "8", now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	rates, err := counts.Rates(ctx, "7", now)
	if err != nil {
		t.Fatal(err)
	}
	if rates.PerSecond != 2 || len(rates.PerMinute) != 60 || len(rates.PerHour) != 24 {
		t.Fatalf("rates = %+v", rates)
	}
	if last := rates.PerMinute[59]; !last.At.Equal(now.Truncate(time.Minute)) || last.Count != 20 {
		t.Fatalf("current minute = %+v", last)
	}
	if rates.PerHour[23].Count != 20 || rates.PerHour[21].Count != 0 {
		t.Fatalf("hours = %+v", rates.PerHour[21:])
	}
	all, err := counts.Rates(ctx, AllTenants, now)
	if err != nil {
		t.Fatal(err)
	}
	if all.PerHour[21].Count != 1 || all.PerHour[23].Count != 20 {
		t.Fatalf("all tenants = %+v", all.PerHour[21:])
	}
	hour, err := counts.LastHour(ctx, []string{"7", "8", "9"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if hour["7"] != 20 || hour["8"] != 0 || hour["9"] != 0 {
		t.Fatalf("last hour = %v", hour)
	}
}

func TestTrends(t *testing.T) {
	address := os.Getenv("IM_TEST_REDIS_URL")
	if address == "" {
		t.Skip("IM_TEST_REDIS_URL is unset")
	}
	counts, err := OpenMessageCounts(address, "test-trends-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err != nil {
		t.Fatal(err)
	}
	defer counts.Close()
	ctx := context.Background()
	minute := time.Now().Unix() / 60
	// Only one caller claims a minute.
	if ok, err := counts.ClaimMinute(ctx, minute); err != nil || !ok {
		t.Fatalf("first claim = %v, %v", ok, err)
	}
	if ok, err := counts.ClaimMinute(ctx, minute); err != nil || ok {
		t.Fatalf("second claim = %v, %v", ok, err)
	}
	if err := counts.WriteGauges(ctx, minute-1, map[string]Gauge{AllTenants: {Waiting: 5, Active: 3, Online: 40, Agents: 4}, "7": {Waiting: 2, Online: 9, Agents: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := counts.WriteGauges(ctx, minute, map[string]Gauge{AllTenants: {Waiting: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := counts.Add(ctx, "7", time.Unix((minute-1)*60+5, 0)); err != nil {
		t.Fatal(err)
	}
	points, err := counts.Trend(ctx, "7", minute-2, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := []Minute{
		{Minute: minute - 2},
		{Minute: minute - 1, Sampled: true, Gauge: Gauge{Waiting: 2, Online: 9, Agents: 1}, Messages: 1},
		{Minute: minute, Sampled: true},
	}
	for i := range want {
		if points[i] != want[i] {
			t.Fatalf("point %d = %+v, want %+v", i, points[i], want[i])
		}
	}
	all, err := counts.Trend(ctx, AllTenants, minute-1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if all[0].Gauge != (Gauge{Waiting: 5, Active: 3, Online: 40, Agents: 4}) || all[0].Messages != 1 {
		t.Fatalf("all tenants = %+v", all[0])
	}
}
