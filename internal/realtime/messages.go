package realtime

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/redis/rueidis"
)

// AllTenants is the counter key that sums every tenant.
const AllTenants = "*"

// MessageCounts keeps message counts per second, minute, and hour in Redis.
// Counts are shared by every replica and expire on their own.
type MessageCounts struct {
	client rueidis.Client
	prefix string
}

var countWindows = []struct {
	name string
	step time.Duration
	ttl  time.Duration
}{
	{"s", time.Second, 2 * time.Minute},
	{"m", time.Minute, 25 * time.Hour},
	{"h", time.Hour, 26 * time.Hour},
}

// OpenMessageCounts connects to Redis. The address takes the same forms as
// the broker's: "host:port" or a redis://, rediss://, redis+cluster:// or
// redis+sentinel:// URL.
func OpenMessageCounts(address, prefix string) (*MessageCounts, error) {
	options, err := redisOptions(address)
	if err != nil {
		return nil, err
	}
	options.DisableCache = true
	options.ConnWriteTimeout = 2 * time.Second
	client, err := rueidis.NewClient(options)
	if err != nil {
		return nil, err
	}
	return &MessageCounts{client: client, prefix: prefix}, nil
}

// redisOptions reads an address the way the Centrifuge Redis shard does, so one
// IM_REDIS_URL serves the broker and the counters. A cluster is detected by
// the client itself; "+cluster" only names the intent.
func redisOptions(address string) (rueidis.ClientOption, error) {
	var options rueidis.ClientOption
	if !strings.Contains(address, "://") {
		options.InitAddress = []string{address}
		return options, nil
	}
	u, err := url.Parse(address)
	if err != nil {
		return options, fmt.Errorf("invalid Redis address: %w", err)
	}
	base, variant, _ := strings.Cut(u.Scheme, "+")
	if (base != "redis" && base != "rediss" && base != "tcp") || (variant != "" && variant != "cluster" && variant != "sentinel") ||
		(base == "tcp" && variant != "") || u.Host == "" {
		return options, fmt.Errorf("unsupported Redis address scheme %q", u.Scheme)
	}
	query := u.Query()
	options.InitAddress = append([]string{u.Host}, query["addr"]...)
	if path := strings.TrimPrefix(u.Path, "/"); path != "" {
		if options.SelectDB, err = strconv.Atoi(path); err != nil {
			return options, fmt.Errorf("invalid Redis database %q", path)
		}
	}
	if u.User != nil {
		options.Username = u.User.Username()
		options.Password, _ = u.User.Password()
	}
	secure := base == "rediss"
	if value := query.Get("tls_enabled"); value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return options, fmt.Errorf("invalid tls_enabled %q", value)
		}
		secure = secure || enabled
	}
	if secure {
		options.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	if value := query.Get("force_resp2"); value != "" {
		if options.AlwaysRESP2, err = strconv.ParseBool(value); err != nil {
			return options, fmt.Errorf("invalid force_resp2 %q", value)
		}
	}
	options.Sentinel.MasterSet = query.Get("sentinel_master_name")
	if variant == "sentinel" && options.Sentinel.MasterSet == "" {
		return options, errors.New("redis+sentinel addresses need sentinel_master_name")
	}
	if options.Sentinel.MasterSet != "" {
		options.Sentinel.Username, options.Sentinel.Password = query.Get("sentinel_user"), query.Get("sentinel_password")
		if secure || query.Get("sentinel_tls_enabled") == "true" {
			options.Sentinel.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		}
	}
	return options, nil
}

// Close releases the connection.
func (m *MessageCounts) Close() { m.client.Close() }

func (m *MessageCounts) key(window, tenant string, slot int64) string {
	return m.prefix + ":msgs:" + window + ":" + tenant + ":" + strconv.FormatInt(slot, 10)
}

// Add counts one message for the tenant and for all tenants.
func (m *MessageCounts) Add(ctx context.Context, tenant string, at time.Time) error {
	commands := make(rueidis.Commands, 0, 12)
	for _, scope := range []string{tenant, AllTenants} {
		for _, window := range countWindows {
			key := m.key(window.name, scope, at.Unix()/int64(window.step/time.Second))
			commands = append(commands, m.client.B().Incr().Key(key).Build(),
				m.client.B().Expire().Key(key).Seconds(int64(window.ttl/time.Second)).Build())
		}
	}
	for _, result := range m.client.DoMulti(ctx, commands...) {
		if err := result.Error(); err != nil {
			return err
		}
	}
	return nil
}

// Point is the count of one minute or hour, starting at At.
type Point struct {
	At    time.Time `json:"at"`
	Count int64     `json:"count"`
}

// Rates are a tenant's recent message counts.
type Rates struct {
	// PerSecond averages the last 10 complete seconds.
	PerSecond float64 `json:"per_second"`
	// PerMinute has 60 points and PerHour 24, oldest first; the last point is
	// the current, incomplete period.
	PerMinute []Point `json:"per_minute"`
	PerHour   []Point `json:"per_hour"`
}

// Rates reads a tenant's counts, or every tenant's with AllTenants.
func (m *MessageCounts) Rates(ctx context.Context, tenant string, now time.Time) (Rates, error) {
	second := now.Unix()
	keys := make([]string, 0, 10+60+24)
	for i := int64(10); i >= 1; i-- {
		keys = append(keys, m.key("s", tenant, second-i))
	}
	minute := second / 60
	for i := int64(59); i >= 0; i-- {
		keys = append(keys, m.key("m", tenant, minute-i))
	}
	hour := second / 3600
	for i := int64(23); i >= 0; i-- {
		keys = append(keys, m.key("h", tenant, hour-i))
	}
	counts, err := m.values(ctx, keys)
	if err != nil {
		return Rates{}, err
	}
	rates := Rates{PerMinute: make([]Point, 60), PerHour: make([]Point, 24)}
	var sum int64
	for _, count := range counts[:10] {
		sum += count
	}
	rates.PerSecond = float64(sum) / 10
	for i := range 60 {
		rates.PerMinute[i] = Point{At: time.Unix((minute-59+int64(i))*60, 0).UTC(), Count: counts[10+i]}
	}
	for i := range 24 {
		rates.PerHour[i] = Point{At: time.Unix((hour-23+int64(i))*3600, 0).UTC(), Count: counts[70+i]}
	}
	return rates, nil
}

// LastHour sums each tenant's counts over the last 60 minutes, including the
// current one.
func (m *MessageCounts) LastHour(ctx context.Context, tenants []string, now time.Time) (map[string]int64, error) {
	minute := now.Unix() / 60
	keys := make([]string, 0, 60*len(tenants))
	for _, tenant := range tenants {
		for i := int64(59); i >= 0; i-- {
			keys = append(keys, m.key("m", tenant, minute-i))
		}
	}
	counts, err := m.values(ctx, keys)
	if err != nil {
		return nil, err
	}
	totals := make(map[string]int64, len(tenants))
	for i, tenant := range tenants {
		for _, count := range counts[i*60 : (i+1)*60] {
			totals[tenant] += count
		}
	}
	return totals, nil
}

func (m *MessageCounts) values(ctx context.Context, keys []string) ([]int64, error) {
	// One GET per key, pipelined: the keys live in different hash slots, so a
	// multi-key MGET would fail with CROSSSLOT on Redis Cluster.
	counts := make([]int64, len(keys))
	for start := 0; start < len(keys); start += 500 {
		end := min(start+500, len(keys))
		commands := make(rueidis.Commands, 0, end-start)
		for _, key := range keys[start:end] {
			commands = append(commands, m.client.B().Get().Key(key).Build())
		}
		for i, reply := range m.client.DoMulti(ctx, commands...) {
			count, err := reply.AsInt64()
			if err != nil && !rueidis.IsRedisNil(err) {
				var parse *strconv.NumError
				if !errors.As(err, &parse) {
					return nil, err
				}
			}
			counts[start+i] = count
		}
	}
	return counts, nil
}
