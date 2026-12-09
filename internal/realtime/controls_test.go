package realtime

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/centrifugal/centrifuge"
	"github.com/gorilla/websocket"
)

func TestDisconnectEntryFitsTheOutbox(t *testing.T) {
	sum := sha256.Sum256([]byte("token"))
	user := "user:4958819421100441800:4958819421100441899"
	all, one := DisconnectEntry(user, nil), DisconnectEntry(user, sum[:])
	if all != "disconnect:"+user || !strings.HasPrefix(one, all+"#") || len(one) > 100 {
		t.Fatalf("entries %q (%d bytes) and %q", one, len(one), all)
	}
	if strings.TrimPrefix(one, all+"#") != tokenPrefix("token") {
		t.Fatal("the entry must carry the token hash prefix")
	}
	if DisconnectEntry(user, sum[:4]) != all {
		t.Fatal("a short hash cannot select a token")
	}
}

func TestTokenBucket(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	bucket := newBucket(2, 3)
	for i := range 3 {
		if !bucket.take(start) {
			t.Fatalf("burst command %d refused", i)
		}
	}
	if bucket.take(start) {
		t.Fatal("command beyond the burst accepted")
	}
	if !bucket.take(start.Add(500*time.Millisecond)) || bucket.take(start.Add(500*time.Millisecond)) {
		t.Fatal("refill must allow one command per half second at rate 2")
	}
	if !bucket.take(start.Add(time.Hour)) {
		t.Fatal("a long pause refills the bucket")
	}
}

func TestHandshakeLimiter(t *testing.T) {
	now := time.Date(2026, 12, 9, 8, 0, 10, 0, time.UTC)
	limiter := newHandshakeLimiter()
	if !limiter.allow("203.0.113.7", now, 2) || !limiter.allow("203.0.113.7", now, 2) || limiter.allow("203.0.113.7", now, 2) {
		t.Fatal("the third handshake in a minute must be refused")
	}
	if !limiter.allow("198.51.100.9", now, 2) {
		t.Fatal("addresses are limited separately")
	}
	if !limiter.allow("203.0.113.7", now.Add(time.Minute), 2) {
		t.Fatal("a new minute resets the count")
	}
	limiter.maxKeys = 1
	if limiter.allow("192.0.2.1", now.Add(time.Minute), 2) {
		t.Fatal("new addresses are refused when the table is full")
	}
}

func TestOptionsDefaults(t *testing.T) {
	o := Options{}.withDefaults()
	if o.MaxUserConnections != 20 || o.CommandRate != 10 || o.CommandBurst != 40 || o.HandshakesPerMinute != 60 || o.PresenceTTL != time.Minute {
		t.Fatalf("defaults: %+v", o)
	}
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "203.0.113.7:4000"
	if o.ClientIP(request) != "203.0.113.7" {
		t.Fatal("the default client address is the TCP peer")
	}
	request.RemoteAddr = "pipe"
	if o.ClientIP(request) != "pipe" {
		t.Fatal("an address without a port is used as is")
	}
}

type replica struct {
	broker *Broker
	server *httptest.Server
}

func openReplica(t *testing.T, address, prefix string, options Options) replica {
	t.Helper()
	tokens := map[string]string{"agent-a": "user:t1:a", "agent-a-2": "user:t1:a", "agent-b": "user:t1:b", "other": "user:t2:c"}
	broker, err := OpenWith(address, prefix, func(_ context.Context, token string) (Identity, error) {
		user, found := tokens[token]
		if !found {
			return Identity{}, centrifuge.ErrorUnauthorized
		}
		return Identity{UserID: user, ExpiresAt: time.Now().Add(time.Minute), Channels: []string{user, "queue:t1"}}, nil
	}, options)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(broker.Handler())
	t.Cleanup(func() {
		server.Close()
		_ = broker.Close(context.Background())
	})
	return replica{broker, server}
}

func dial(t *testing.T, r replica, token string) (*websocket.Conn, string, error) {
	t.Helper()
	conn, response, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(r.server.URL, "http"), nil)
	if err != nil {
		if response != nil {
			return nil, response.Status, err
		}
		return nil, "", err
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteJSON(map[string]any{"id": 1, "connect": map[string]string{"token": token}}); err != nil {
		t.Fatal(err)
	}
	_, reply, err := conn.ReadMessage()
	return conn, string(reply), err
}

// closed waits for the server to close the connection and returns the close code.
func closed(t *testing.T, conn *websocket.Conn) int {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			var closeErr *websocket.CloseError
			if errors.As(err, &closeErr) {
				return closeErr.Code
			}
			t.Fatalf("connection ended without a close frame: %v", err)
		}
	}
}

func waitFor(t *testing.T, what string, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func dispatch(t *testing.T, broker *Broker, channels ...string) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows := sqlmock.NewRows([]string{"id", "channel_name"})
	args := make([]driver.Value, 0, len(channels))
	for i, channel := range channels {
		rows.AddRow(i+1, channel)
		args = append(args, int64(i+1))
	}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id, channel_name FROM realtime_outbox").WithArgs(32).WillReturnRows(rows)
	mock.ExpectExec("DELETE FROM realtime_outbox").WithArgs(args...).WillReturnResult(sqlmock.NewResult(0, int64(len(channels))))
	mock.ExpectCommit()
	if found, err := broker.dispatchBatch(t.Context(), db); err != nil || !found {
		t.Fatalf("dispatch: %v", err)
	}
}

func TestBrokerControlsAcrossReplicas(t *testing.T) {
	address := os.Getenv("IM_TEST_REDIS_URL")
	if address == "" {
		t.Skip("IM_TEST_REDIS_URL is unset")
	}
	prefix := "controls-test-" + time.Now().Format("20060102150405.000000000")
	var mu sync.Mutex
	seen := map[string]int{}
	options := Options{MaxUserConnections: 2, Seen: func(user string) { mu.Lock(); seen[user]++; mu.Unlock() }}
	one, two := openReplica(t, address, prefix, options), openReplica(t, address, prefix, options)

	a1, reply, err := dial(t, one, "agent-a")
	if err != nil || !strings.Contains(reply, `"user:t1:a"`) {
		t.Fatalf("connect: %s %v", reply, err)
	}
	a2, _, _ := dial(t, two, "agent-a-2")
	b1, _, _ := dial(t, two, "agent-b")
	c1, _, _ := dial(t, one, "other")

	// Presence is shared, so either replica knows who is online.
	waitFor(t, "presence", func() bool { online, _ := two.broker.Online("user:t1:a"); return online })
	if online, err := one.broker.Online("user:t1:nobody"); err != nil || online {
		t.Fatalf("unknown user online=%v err=%v", online, err)
	}

	// The per-user limit counts connections on every replica.
	if _, reply, err := dial(t, one, "agent-a"); !websocket.IsCloseError(err, int(centrifuge.DisconnectConnectionLimit.Code)) {
		t.Fatalf("third connection for user a was accepted: %s %v", reply, err)
	}

	// A survey returns one tenant's users from every replica.
	nodes, err := one.broker.Users(t.Context(), "user:t1:")
	if err != nil || len(nodes) != 2 {
		t.Fatalf("survey: %+v %v", nodes, err)
	}
	total := map[string]int{}
	for _, node := range nodes {
		for user, count := range node.Users {
			total[user] += count
		}
	}
	if total["user:t1:a"] != 2 || total["user:t1:b"] != 1 || total["user:t2:c"] != 0 {
		t.Fatalf("survey users: %+v", total)
	}
	if _, err := one.broker.Users(t.Context(), ""); err == nil {
		t.Fatal("a survey needs a prefix")
	}
	if groups := one.broker.ConnectionsBy(); groups["t1"] != 1 || groups["t2"] != 1 {
		t.Fatalf("local tenant groups: %+v", groups)
	}

	// Logging out one token closes only that token's connections, on any replica.
	sum := sha256.Sum256([]byte("agent-a-2"))
	dispatch(t, one.broker, DisconnectEntry("user:t1:a", sum[:]))
	if code := closed(t, a2); code != int(centrifuge.DisconnectForceNoReconnect.Code) {
		t.Fatalf("logout close code %d", code)
	}
	_ = a1.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, _, err := a1.ReadMessage(); err == nil || websocket.IsCloseError(err) {
		t.Fatalf("the other token must stay connected: %v", err)
	}

	// Revoking a user closes all of the user's connections on every replica.
	dispatch(t, two.broker, DisconnectEntry("user:t1:b", nil))
	if code := closed(t, b1); code != int(centrifuge.DisconnectForceNoReconnect.Code) {
		t.Fatalf("revoke close code %d", code)
	}
	dispatch(t, one.broker, "disconnect:")

	// Too many commands on one connection close it.
	for i := range 60 {
		if err := c1.WriteJSON(map[string]any{"id": i + 2, "rpc": map[string]string{"method": "x"}}); err != nil {
			break
		}
	}
	if code := closed(t, c1); code != int(centrifuge.DisconnectTooManyRequests.Code) {
		t.Fatalf("flood close code %d", code)
	}
	waitFor(t, "seen callbacks", func() bool { mu.Lock(); defer mu.Unlock(); return seen["user:t1:b"] >= 2 && seen["user:t2:c"] >= 2 })
	stats := one.broker.Stats()
	if stats.Limited < 2 || stats.Disconnects[centrifuge.DisconnectTooManyRequests.Code] != 1 {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestBrokerLimitsHandshakes(t *testing.T) {
	address := os.Getenv("IM_TEST_REDIS_URL")
	if address == "" {
		t.Skip("IM_TEST_REDIS_URL is unset")
	}
	r := openReplica(t, address, "handshake-test-"+time.Now().Format("20060102150405.000000000"), Options{HandshakesPerMinute: 2})
	for range 2 {
		if _, _, err := dial(t, r, "agent-b"); err != nil {
			t.Fatal(err)
		}
	}
	if _, status, err := dial(t, r, "agent-b"); err == nil || !strings.HasPrefix(status, "429") {
		t.Fatalf("third handshake: %s %v", status, err)
	}
}
