package realtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/centrifugal/centrifuge"
)

// Options bound realtime connections. Zero values select the defaults.
type Options struct {
	// MaxUserConnections bounds the connections of one user across replicas (default 20).
	MaxUserConnections int
	// CommandRate and CommandBurst bound protocol commands per connection
	// (default 10 per second with a burst of 40).
	CommandRate  float64
	CommandBurst int
	// HandshakesPerMinute bounds WebSocket handshakes per client address on one replica (default 60).
	HandshakesPerMinute int
	// PresenceTTL is how long presence survives a replica that stops without cleanup (default 60s).
	PresenceTTL time.Duration
	// ClientIP returns the client address of a handshake, honoring trusted proxies.
	ClientIP func(*http.Request) string
	// Seen is called when a user connects or disconnects.
	Seen func(userID string)
}

func (o Options) withDefaults() Options {
	if o.MaxUserConnections <= 0 {
		o.MaxUserConnections = 20
	}
	if o.CommandRate <= 0 {
		o.CommandRate = 10
	}
	if o.CommandBurst <= 0 {
		o.CommandBurst = 40
	}
	if o.HandshakesPerMinute <= 0 {
		o.HandshakesPerMinute = 60
	}
	if o.PresenceTTL <= 0 {
		o.PresenceTTL = 60 * time.Second
	}
	if o.ClientIP == nil {
		o.ClientIP = func(r *http.Request) string {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				return r.RemoteAddr
			}
			return host
		}
	}
	return o
}

// Limits are the connection limits that can change while the broker runs.
type Limits struct {
	MaxUserConnections  int     `json:"max_user_connections"`
	CommandRate         float64 `json:"command_rate"`
	CommandBurst        int     `json:"command_burst"`
	HandshakesPerMinute int     `json:"handshakes_per_minute"`
}

// SetLimits replaces the limits. Zero fields select the defaults. New
// connections and the next handshake use them; open connections keep the
// command rate they started with.
func (b *Broker) SetLimits(limits Limits) {
	options := Options{MaxUserConnections: limits.MaxUserConnections, CommandRate: limits.CommandRate,
		CommandBurst: limits.CommandBurst, HandshakesPerMinute: limits.HandshakesPerMinute}.withDefaults()
	b.limits.Store(&Limits{MaxUserConnections: options.MaxUserConnections, CommandRate: options.CommandRate,
		CommandBurst: options.CommandBurst, HandshakesPerMinute: options.HandshakesPerMinute})
}

// Limits returns the limits in effect.
func (b *Broker) Limits() Limits { return *b.limits.Load() }

const (
	disconnectPrefix = "disconnect:"
	tokenSeparator   = "#"
	notifyDisconnect = "disconnect-token"
	surveyUsers      = "users"
	// TokenPrefixBytes is how much of a token's SHA-256 a disconnect entry carries.
	TokenPrefixBytes = 16
)

// DisconnectEntry is an outbox channel name that closes connections when the
// dispatcher reads it. With a token hash only connections using that token close;
// otherwise every connection of the user closes. Both fit the 100-byte column.
func DisconnectEntry(userID string, tokenHash []byte) string {
	entry := disconnectPrefix + userID
	if len(tokenHash) >= TokenPrefixBytes {
		entry += tokenSeparator + hex.EncodeToString(tokenHash[:TokenPrefixBytes])
	}
	return entry
}

func tokenPrefix(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:TokenPrefixBytes])
}

// disconnect closes connections across replicas. Clients are told not to
// reconnect with the same credentials.
func (b *Broker) disconnect(entry string) error {
	userID, prefix, _ := strings.Cut(strings.TrimPrefix(entry, disconnectPrefix), tokenSeparator)
	if userID == "" {
		return nil
	}
	if prefix == "" {
		return b.node.Disconnect(userID, centrifuge.WithCustomDisconnect(centrifuge.DisconnectForceNoReconnect))
	}
	data, err := json.Marshal(tokenDisconnect{UserID: userID, Token: prefix})
	if err != nil {
		return err
	}
	return b.node.Notify(notifyDisconnect, data, "")
}

type tokenDisconnect struct {
	UserID string `json:"user"`
	Token  string `json:"token"`
}

func (b *Broker) handleNotification(event centrifuge.NotificationEvent) {
	if event.Op != notifyDisconnect {
		return
	}
	var request tokenDisconnect
	if json.Unmarshal(event.Data, &request) != nil {
		return
	}
	for _, client := range b.node.Hub().UserConnections(request.UserID) {
		if token, _ := client.Context().Value(connectionTokenKey{}).(string); tokenPrefix(token) == request.Token {
			client.Disconnect(centrifuge.DisconnectForceNoReconnect)
		}
	}
}

// admit rejects a connection when the user already has the maximum number
// of connections on all replicas.
func (b *Broker) admit(userID string) error {
	stats, err := b.node.PresenceStats(userID)
	if err != nil {
		return nil // presence is advisory; do not lock users out when Redis lags
	}
	if stats.NumClients >= b.Limits().MaxUserConnections {
		b.counters.limited()
		return centrifuge.DisconnectConnectionLimit
	}
	return nil
}

func (b *Broker) seen(userID string) {
	if b.options.Seen != nil && userID != "" {
		b.options.Seen(userID)
	}
}

// Online reports whether the user has a connection on any replica.
func (b *Broker) Online(userID string) (bool, error) {
	stats, err := b.node.PresenceStats(userID)
	if err != nil {
		return false, err
	}
	return stats.NumClients > 0, nil
}

// NodeUsers is one replica's connections for a user prefix.
type NodeUsers struct {
	Node        string         `json:"node"`
	Name        string         `json:"name"`
	Connections int            `json:"connections"`
	Users       map[string]int `json:"users"`
}

// Users asks every replica for the connections of users whose ID starts with
// prefix, for example one tenant. Replicas that do not answer before the
// context ends are omitted.
func (b *Broker) Users(ctx context.Context, prefix string) ([]NodeUsers, error) {
	if prefix == "" {
		return nil, errors.New("a user prefix is required")
	}
	results, err := b.node.Survey(ctx, surveyUsers, []byte(prefix), "")
	if err != nil {
		return nil, err
	}
	nodes := make([]NodeUsers, 0, len(results))
	for id, result := range results {
		var node NodeUsers
		if result.Code != 0 || json.Unmarshal(result.Data, &node) != nil {
			continue
		}
		node.Node = id
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Node < nodes[j].Node })
	return nodes, nil
}

func (b *Broker) handleSurvey(event centrifuge.SurveyEvent, callback centrifuge.SurveyCallback) {
	if event.Op != surveyUsers || len(event.Data) == 0 {
		callback(centrifuge.SurveyReply{Code: 1})
		return
	}
	prefix := string(event.Data)
	result := NodeUsers{Name: b.nodeName(), Users: map[string]int{}}
	for _, client := range b.node.Hub().Connections() {
		if user := client.UserID(); strings.HasPrefix(user, prefix) {
			result.Users[user]++
			result.Connections++
		}
	}
	data, err := json.Marshal(result)
	if err != nil {
		callback(centrifuge.SurveyReply{Code: 2})
		return
	}
	callback(centrifuge.SurveyReply{Data: data})
}

// nodeName labels this replica: the host name and the start of the node ID,
// since several replicas can share a host.
func (b *Broker) nodeName() string {
	id := b.node.ID()
	if len(id) > 8 {
		id = id[:8]
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		return host + "/" + id
	}
	return id
}

// ConnectionsBy groups this replica's connections by the segment of the user
// ID after the first colon, which is the tenant for "user:<tenant>:<actor>".
func (b *Broker) ConnectionsBy() map[string]int {
	groups := map[string]int{}
	for _, client := range b.node.Hub().Connections() {
		parts := strings.SplitN(client.UserID(), ":", 3)
		if len(parts) == 3 {
			groups[parts[1]]++
		}
	}
	return groups
}

// Stats are counters since the broker started.
type Stats struct {
	Limited     uint64
	Disconnects map[uint32]uint64
}

// Stats returns rate-limit rejections and disconnects by code.
func (b *Broker) Stats() Stats { return b.counters.snapshot() }

type counters struct {
	limitedCount atomic.Uint64
	mu           sync.Mutex
	codes        map[uint32]uint64
}

func (c *counters) limited() { c.limitedCount.Add(1) }

func (c *counters) disconnect(code uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.codes == nil {
		c.codes = map[uint32]uint64{}
	}
	c.codes[code]++
}

func (c *counters) snapshot() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	stats := Stats{Limited: c.limitedCount.Load(), Disconnects: make(map[uint32]uint64, len(c.codes))}
	for code, count := range c.codes {
		stats.Disconnects[code] = count
	}
	return stats
}

// tokenBucket limits commands on one connection.
type tokenBucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newBucket(rate float64, burst int) *tokenBucket {
	return &tokenBucket{rate: rate, burst: float64(burst), tokens: float64(burst)}
}

func (t *tokenBucket) take(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.last.IsZero() {
		t.tokens = min(t.burst, t.tokens+now.Sub(t.last).Seconds()*t.rate)
	}
	t.last = now
	if t.tokens < 1 {
		return false
	}
	t.tokens--
	return true
}

// handshakeLimiter counts handshakes per address in fixed one-minute windows.
type handshakeLimiter struct {
	mu      sync.Mutex
	window  time.Time
	counts  map[string]int
	maxKeys int
}

func newHandshakeLimiter() *handshakeLimiter {
	return &handshakeLimiter{counts: map[string]int{}, maxKeys: 100_000}
}

func (h *handshakeLimiter) allow(address string, now time.Time, limit int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	window := now.Truncate(time.Minute)
	if !window.Equal(h.window) {
		h.window, h.counts = window, map[string]int{}
	}
	if _, known := h.counts[address]; !known && len(h.counts) >= h.maxKeys {
		return false // refuse new addresses rather than grow without bound under a flood
	}
	h.counts[address]++
	return h.counts[address] <= limit
}
