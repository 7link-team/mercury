package realtime

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/redis/rueidis"
)

// Gauge is one minute's reading of a tenant's open conversations and
// connected users.
type Gauge struct {
	Waiting int64
	Active  int64
	Online  int64
	Agents  int64
}

// Minute is one minute of trend data. Sampled is false when no replica
// recorded gauges for that minute.
type Minute struct {
	Minute   int64
	Sampled  bool
	Gauge    Gauge
	Messages int64
}

const (
	gaugeTTL    = 25 * time.Hour
	sampleLease = 90 * time.Second
)

func (m *MessageCounts) gaugeKey(minute int64) string {
	return m.prefix + ":gauges:" + strconv.FormatInt(minute, 10)
}

// ClaimMinute reports whether this replica should sample the minute. Exactly
// one caller per minute gets true while Redis is reachable.
func (m *MessageCounts) ClaimMinute(ctx context.Context, minute int64) (bool, error) {
	key := m.prefix + ":gauges:lock:" + strconv.FormatInt(minute, 10)
	err := m.client.Do(ctx, m.client.B().Set().Key(key).Value("1").Nx().Ex(sampleLease).Build()).Error()
	if rueidis.IsRedisNil(err) {
		return false, nil
	}
	return err == nil, err
}

// WriteGauges stores one minute's gauges by tenant ID. The AllTenants field
// must be present; it marks the minute as sampled.
func (m *MessageCounts) WriteGauges(ctx context.Context, minute int64, gauges map[string]Gauge) error {
	key := m.gaugeKey(minute)
	set := m.client.B().Hset().Key(key).FieldValue()
	for tenant, gauge := range gauges {
		set = set.FieldValue(tenant, strings.Join([]string{
			strconv.FormatInt(gauge.Waiting, 10), strconv.FormatInt(gauge.Active, 10),
			strconv.FormatInt(gauge.Online, 10), strconv.FormatInt(gauge.Agents, 10)}, ","))
	}
	for _, result := range m.client.DoMulti(ctx, set.Build(),
		m.client.B().Expire().Key(key).Seconds(int64(gaugeTTL/time.Second)).Build()) {
		if err := result.Error(); err != nil {
			return err
		}
	}
	return nil
}

// Trend reads count minutes starting at from (Unix minutes) for a tenant ID,
// or every tenant with AllTenants, oldest first.
func (m *MessageCounts) Trend(ctx context.Context, tenant string, from int64, count int) ([]Minute, error) {
	commands := make(rueidis.Commands, count)
	keys := make([]string, count)
	for i := range count {
		minute := from + int64(i)
		commands[i] = m.client.B().Hmget().Key(m.gaugeKey(minute)).Field(AllTenants, tenant).Build()
		keys[i] = m.key("m", tenant, minute)
	}
	messages, err := m.values(ctx, keys)
	if err != nil {
		return nil, err
	}
	result := make([]Minute, count)
	for i, reply := range m.client.DoMulti(ctx, commands...) {
		values, err := reply.ToArray()
		if err != nil {
			return nil, err
		}
		point := Minute{Minute: from + int64(i), Messages: messages[i]}
		if len(values) == 2 {
			if _, err := values[0].ToString(); err == nil {
				point.Sampled = true
				if text, err := values[1].ToString(); err == nil {
					point.Gauge = parseGauge(text)
				}
			}
		}
		result[i] = point
	}
	return result, nil
}

func parseGauge(text string) Gauge {
	parts := strings.Split(text, ",")
	numbers := make([]int64, 4)
	for i := range min(len(parts), 4) {
		numbers[i], _ = strconv.ParseInt(parts[i], 10, 64)
	}
	return Gauge{Waiting: numbers[0], Active: numbers[1], Online: numbers[2], Agents: numbers[3]}
}
