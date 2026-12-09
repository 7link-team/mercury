package support

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"sevenlink.im/internal/realtime"
	"sevenlink.im/pkg/guid"
)

// ErrTrendsUnavailable means the trend store could not be read.
var ErrTrendsUnavailable = errors.New("console trends are unavailable")

// TrendStore keeps per-minute gauges for the console charts.
type TrendStore interface {
	ClaimMinute(ctx context.Context, minute int64) (bool, error)
	WriteGauges(ctx context.Context, minute int64, gauges map[string]realtime.Gauge) error
	Trend(ctx context.Context, tenant string, from int64, count int) ([]realtime.Minute, error)
}

// TrendPoint is one bucket of a trend chart. Gauges average the sampled
// minutes of the bucket; Messages sums them.
type TrendPoint struct {
	At       time.Time `json:"at"`
	Sampled  bool      `json:"sampled"`
	Waiting  float64   `json:"waiting"`
	Active   float64   `json:"active"`
	Online   float64   `json:"online"`
	Agents   float64   `json:"agents"`
	Messages int64     `json:"messages"`
}

// Trends is the history behind the console charts.
type Trends struct {
	Range       string       `json:"range"`
	StepSeconds int64        `json:"step_seconds"`
	Points      []TrendPoint `json:"points"`
}

var trendRanges = map[string]struct{ step, points int }{
	"1h":  {1, 60},
	"6h":  {5, 72},
	"24h": {15, 96},
}

func (s *Service) consoleTrends(ctx context.Context, caller actor, slug, span string) (Trends, error) {
	shape, found := trendRanges[span]
	if span == "" {
		span, shape, found = "1h", trendRanges["1h"], true
	}
	if !found {
		return Trends{}, ErrInvalid
	}
	target, _, err := s.consoleScope(ctx, caller, slug)
	if err != nil {
		return Trends{}, err
	}
	store := s.console.config.Trends
	result := Trends{Range: span, StepSeconds: int64(shape.step * 60), Points: []TrendPoint{}}
	if store == nil {
		return result, nil
	}
	// Buckets align to the step so that refreshes keep the same boundaries;
	// the last bucket holds the current minute.
	current := time.Now().Unix() / 60
	last := current - current%int64(shape.step)
	from := last - int64(shape.step*(shape.points-1))
	readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	minutes, err := store.Trend(readCtx, target.key(), from, int(current-from+1))
	if err != nil {
		return Trends{}, ErrTrendsUnavailable
	}
	result.Points = make([]TrendPoint, shape.points)
	for i := range result.Points {
		start := from + int64(i*shape.step)
		point := TrendPoint{At: time.Unix(start*60, 0).UTC()}
		var sampled int
		var sum realtime.Gauge
		for _, minute := range minutes {
			if minute.Minute < start || minute.Minute >= start+int64(shape.step) {
				continue
			}
			point.Messages += minute.Messages
			if minute.Sampled {
				sampled++
				sum.Waiting += minute.Gauge.Waiting
				sum.Active += minute.Gauge.Active
				sum.Online += minute.Gauge.Online
				sum.Agents += minute.Gauge.Agents
			}
		}
		if sampled > 0 {
			point.Sampled = true
			average := func(total int64) float64 { return math.Round(float64(total)/float64(sampled)*10) / 10 }
			point.Waiting, point.Active, point.Online, point.Agents = average(sum.Waiting), average(sum.Active), average(sum.Online), average(sum.Agents)
		}
		result.Points[i] = point
	}
	return result, nil
}

// RunTrendSampler records console gauges once a minute until ctx ends. Every
// replica runs it; a Redis lease lets one of them sample each minute.
func (s *Service) RunTrendSampler(ctx context.Context, logger *slog.Logger) {
	if s.console.config.Trends == nil {
		return
	}
	for {
		now := time.Now()
		// Sample a few seconds into each minute so the reading belongs to it.
		next := now.Truncate(time.Minute).Add(time.Minute + 5*time.Second)
		if now.Sub(now.Truncate(time.Minute)) < 5*time.Second {
			next = now.Truncate(time.Minute).Add(5 * time.Second)
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if err := s.SampleTrends(ctx, time.Now()); err != nil {
			logger.Warn("sample console trends", "error", err)
		}
	}
}

// SampleTrends records the gauges of the minute containing at, unless another
// replica already did.
func (s *Service) SampleTrends(ctx context.Context, at time.Time) error {
	store := s.console.config.Trends
	if store == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	minute := at.Unix() / 60
	claimed, err := store.ClaimMinute(ctx, minute)
	if err != nil || !claimed {
		return err
	}
	gauges := map[guid.ID]*realtime.Gauge{}
	total := realtime.Gauge{}
	gauge := func(tenant guid.ID) *realtime.Gauge {
		if gauges[tenant] == nil {
			gauges[tenant] = &realtime.Gauge{}
		}
		return gauges[tenant]
	}
	rows, err := s.db.QueryContext(ctx, `SELECT tenant_id, COUNT(CASE WHEN agent_id IS NULL THEN 1 END), COUNT(agent_id)
		FROM conversations WHERE closed_at IS NULL GROUP BY tenant_id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var tenant guid.ID
		var waiting, active int64
		if err := rows.Scan(&tenant, &waiting, &active); err != nil {
			rows.Close()
			return err
		}
		g := gauge(tenant)
		g.Waiting, g.Active = waiting, active
		total.Waiting += waiting
		total.Active += active
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, users, ok := s.survey(ctx, "user:"); ok && len(users) > 0 {
		agents, err := s.enabledAgents(ctx)
		if err != nil {
			return err
		}
		for user := range users {
			g := gauge(user.tenant)
			g.Online++
			total.Online++
			if agents[user] {
				g.Agents++
				total.Agents++
			}
		}
	}
	values := make(map[string]realtime.Gauge, len(gauges)+1)
	for tenant, g := range gauges {
		if *g != (realtime.Gauge{}) {
			values[tenant.String()] = *g
		}
	}
	values[realtime.AllTenants] = total
	return store.WriteGauges(ctx, minute, values)
}

func (s *Service) enabledAgents(ctx context.Context) (map[onlineUser]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT tenant_id, id FROM actors WHERE role = 'agent' AND enabled")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	agents := map[onlineUser]bool{}
	for rows.Next() {
		var user onlineUser
		if err := rows.Scan(&user.tenant, &user.id); err != nil {
			return nil, err
		}
		agents[user] = true
	}
	return agents, rows.Err()
}
