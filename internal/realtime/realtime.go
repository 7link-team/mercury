package realtime

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/centrifugal/centrifuge"
)

type Identity struct {
	UserID    string
	ExpiresAt time.Time
	Channels  []string
}

type Authenticate func(context.Context, string) (Identity, error)

type connectionTokenKey struct{}

func recheckAt(expiry time.Time) int64 {
	return min(expiry.Unix(), time.Now().Add(30*time.Second).Unix())
}

type Broker struct {
	node     *centrifuge.Node
	shard    *centrifuge.RedisShard
	options  Options
	limits   atomic.Pointer[Limits]
	limiter  *handshakeLimiter
	counters counters
	buckets  sync.Map // client ID to *tokenBucket
}

// Open connects a broker with default limits.
func Open(address, prefix string, authenticate Authenticate) (*Broker, error) {
	return OpenWith(address, prefix, authenticate, Options{})
}

// OpenWith connects a broker. Connections join presence on their user channel
// so that other replicas can tell whether a user is online.
func OpenWith(address, prefix string, authenticate Authenticate, options Options) (*Broker, error) {
	options = options.withDefaults()
	node, err := centrifuge.New(centrifuge.Config{})
	if err != nil {
		return nil, err
	}
	shard, err := centrifuge.NewRedisShard(node, centrifuge.RedisShardConfig{
		Address: address, ConnectTimeout: 3 * time.Second, IOTimeout: 2 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	broker, err := centrifuge.NewRedisBroker(node, centrifuge.RedisBrokerConfig{
		Prefix: prefix, Shards: []*centrifuge.RedisShard{shard},
	})
	if err != nil {
		shard.Close()
		return nil, err
	}
	presence, err := centrifuge.NewRedisPresenceManager(node, centrifuge.RedisPresenceManagerConfig{
		Prefix: prefix, Shards: []*centrifuge.RedisShard{shard}, PresenceTTL: options.PresenceTTL,
	})
	if err != nil {
		shard.Close()
		return nil, err
	}
	node.SetBroker(broker)
	node.SetPresenceManager(presence)
	b := &Broker{node: node, shard: shard, options: options, limiter: newHandshakeLimiter()}
	b.SetLimits(Limits{MaxUserConnections: options.MaxUserConnections, CommandRate: options.CommandRate,
		CommandBurst: options.CommandBurst, HandshakesPerMinute: options.HandshakesPerMinute})
	node.OnConnecting(func(ctx context.Context, event centrifuge.ConnectEvent) (centrifuge.ConnectReply, error) {
		authCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		who, err := authenticate(authCtx, event.Token)
		if err != nil {
			return centrifuge.ConnectReply{}, err
		}
		if err := b.admit(who.UserID); err != nil {
			return centrifuge.ConnectReply{}, err
		}
		subscriptions := make(map[string]centrifuge.SubscribeOptions, len(who.Channels))
		for _, channel := range who.Channels {
			subscriptions[channel] = centrifuge.SubscribeOptions{EmitPresence: channel == who.UserID}
		}
		return centrifuge.ConnectReply{
			Context:       context.WithValue(ctx, connectionTokenKey{}, event.Token),
			Credentials:   &centrifuge.Credentials{UserID: who.UserID, ExpireAt: recheckAt(who.ExpiresAt)},
			Subscriptions: subscriptions,
		}, nil
	})
	node.OnConnect(func(client *centrifuge.Client) {
		b.seen(client.UserID())
		limits := b.Limits()
		b.buckets.Store(client.ID(), newBucket(limits.CommandRate, limits.CommandBurst))
		client.OnDisconnect(func(event centrifuge.DisconnectEvent) {
			b.buckets.Delete(client.ID())
			b.counters.disconnect(event.Disconnect.Code)
			b.seen(client.UserID())
		})
		client.OnRefresh(func(_ centrifuge.RefreshEvent, callback centrifuge.RefreshCallback) {
			ctx, cancel := context.WithTimeout(client.Context(), 3*time.Second)
			defer cancel()
			token, _ := ctx.Value(connectionTokenKey{}).(string)
			who, err := authenticate(ctx, token)
			if err != nil || client.UserID() != who.UserID {
				callback(centrifuge.RefreshReply{Expired: true}, nil)
				return
			}
			callback(centrifuge.RefreshReply{ExpireAt: recheckAt(who.ExpiresAt)}, nil)
		})
		client.OnRPC(func(_ centrifuge.RPCEvent, callback centrifuge.RPCCallback) {
			callback(centrifuge.RPCReply{}, centrifuge.ErrorMethodNotFound)
		})
	})
	node.OnCommandRead(func(client *centrifuge.Client, _ centrifuge.CommandReadEvent) error {
		bucket, found := b.buckets.Load(client.ID())
		if found && !bucket.(*tokenBucket).take(time.Now()) {
			b.counters.limited()
			return centrifuge.DisconnectTooManyRequests
		}
		return nil
	})
	node.OnNotification(b.handleNotification)
	node.OnSurvey(b.handleSurvey)
	if err := node.Run(); err != nil {
		shard.Close()
		return nil, err
	}
	return b, nil
}

func (b *Broker) Connections() int { return b.node.Hub().NumClients() }

func (b *Broker) Probe(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := b.node.Publish("monitor:health", []byte("{}"))
	return err
}

// Handler serves WebSocket connections. Each client address may open a bounded
// number of handshakes per minute on this replica.
func (b *Broker) Handler() http.Handler {
	websocket := centrifuge.NewWebsocketHandler(b.node, centrifuge.WebsocketConfig{})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !b.limiter.allow(b.options.ClientIP(r), time.Now(), b.Limits().HandshakesPerMinute) {
			b.counters.limited()
			w.Header().Set("Retry-After", "60")
			http.Error(w, "too many connection attempts", http.StatusTooManyRequests)
			return
		}
		websocket.ServeHTTP(w, r)
	})
}

func (b *Broker) Close(ctx context.Context) error {
	defer b.shard.Close()
	return b.node.Shutdown(ctx)
}

func (b *Broker) Dispatch(ctx context.Context, db *sql.DB, logger *slog.Logger) {
	for ctx.Err() == nil {
		found, err := b.dispatchBatch(ctx, db)
		if err != nil && ctx.Err() == nil {
			logger.Warn("realtime delivery failed", "error", err)
		}
		if found && err == nil {
			continue
		}
		delay := 100 * time.Millisecond
		if err != nil {
			delay = time.Second
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return
		}
	}
}

func (b *Broker) dispatchBatch(ctx context.Context, db *sql.DB) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	const batchSize = 32
	rows, err := tx.QueryContext(ctx, "SELECT id, channel_name FROM realtime_outbox ORDER BY id LIMIT ? FOR UPDATE SKIP LOCKED", batchSize)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	ids := make([]any, 0, batchSize)
	channels := make([]string, 0, batchSize)
	for rows.Next() {
		var id int64
		var channel string
		if err := rows.Scan(&id, &channel); err != nil {
			return false, err
		}
		ids = append(ids, id)
		channels = append(channels, channel)
	}
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return false, err
	}
	// Keep the selected rows locked until all publications succeed.
	// A rolled-back batch can replay sync signals, which tell clients to fetch history.
	for _, channel := range channels {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		if strings.HasPrefix(channel, disconnectPrefix) {
			if err := b.disconnect(channel); err != nil {
				return true, err
			}
			continue
		}
		if _, err := b.node.Publish(channel, []byte("{\"type\":\"sync\"}")); err != nil {
			return true, err
		}
	}
	placeholders := strings.Repeat("?,", len(ids)-1) + "?"
	if _, err := tx.ExecContext(ctx, "DELETE FROM realtime_outbox WHERE id IN ("+placeholders+")", ids...); err != nil {
		return true, err
	}
	return true, tx.Commit()
}
