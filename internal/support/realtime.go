package support

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/centrifugal/centrifuge"
	"sevenlink.im/internal/realtime"

	"sevenlink.im/pkg/guid"
)

func actorChannel(tenant guid.ID, actorID guid.ID) string {
	return "user:" + tenant.String() + ":" + actorID.String()
}

func queueChannel(tenant guid.ID) string { return "queue:" + tenant.String() }

func (s *Service) RealtimeIdentity(ctx context.Context, token string) (realtime.Identity, error) {
	caller, err := s.authenticate(ctx, "Bearer "+token)
	if errors.Is(err, ErrUnauthorized) {
		return realtime.Identity{}, centrifuge.DisconnectInvalidToken
	}
	if err != nil {
		return realtime.Identity{}, err
	}
	who := realtime.Identity{
		UserID:    actorChannel(caller.tenantID, caller.id),
		ExpiresAt: caller.expiresAt,
		Channels:  []string{actorChannel(caller.tenantID, caller.id)},
	}
	if caller.role == "agent" {
		who.Channels = append(who.Channels, queueChannel(caller.tenantID))
	}
	return who, nil
}

func (s *Service) notify(ctx context.Context, tx *sql.Tx, channels ...string) error {
	if !s.realtimeEnabled {
		return nil
	}
	for _, channel := range channels {
		if _, err := tx.ExecContext(ctx, "INSERT INTO realtime_outbox (channel_name) VALUES (?)", channel); err != nil {
			return err
		}
	}
	return nil
}

// ErrRealtimeUnavailable means realtime delivery is not configured.
var ErrRealtimeUnavailable = errors.New("realtime delivery unavailable")

// RealtimeStatus reports connections shared by every replica.
type RealtimeStatus interface {
	Online(userID string) (bool, error)
	Users(ctx context.Context, prefix string) ([]realtime.NodeUsers, error)
}

// ConfigureRealtimeStatus enables online status and the connection query.
func (s *Service) ConfigureRealtimeStatus(status RealtimeStatus) { s.status = status }

// disconnect queues the closing of an actor's connections in the transaction
// that revokes the credentials. A token hash limits it to one session.
func (s *Service) disconnect(ctx context.Context, tx *sql.Tx, tenant, actorID guid.ID, tokenHash []byte) error {
	return s.notify(ctx, tx, realtime.DisconnectEntry(actorChannel(tenant, actorID), tokenHash))
}

// MarkSeen records when a user connected or disconnected. The broker calls it
// for user IDs in the "user:<tenant>:<actor>" form.
func (s *Service) MarkSeen(userID string) {
	parts := strings.Split(userID, ":")
	if len(parts) != 3 || parts[0] != "user" {
		return
	}
	tenant, err := guid.Parse(parts[1])
	if err != nil {
		return
	}
	actorID, err := guid.Parse(parts[2])
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(ctx, `UPDATE actors SET last_seen_at = CURRENT_TIMESTAMP(6), last_seen_by = 0
			WHERE tenant_id = ? AND id = ?`, tenant, actorID)
	}()
}

// ClientBucket groups requests for per-address limits: the client address,
// or its /64 for IPv6.
func (s *Service) ClientBucket(r *http.Request) string { return limitSource(s.ClientIP(r)) }

// ClientIP returns the client address of a request, honoring trusted proxies.
func (s *Service) ClientIP(r *http.Request) string {
	return s.clientAddresses.source(r.RemoteAddr, r.Header.Get("X-Forwarded-For"))
}

func (s *Service) presenceOf(tenant, actorID guid.ID, lastSeen sql.NullTime) *Presence {
	presence := &Presence{}
	if lastSeen.Valid {
		presence.LastSeenAt = &lastSeen.Time
	}
	if s.status != nil {
		if online, err := s.status.Online(actorChannel(tenant, actorID)); err == nil {
			presence.Online = &online
		}
	}
	if presence.Online == nil && presence.LastSeenAt == nil {
		return nil
	}
	return presence
}

// OnlineUser is a connected user of the caller's tenant.
type OnlineUser struct {
	ID          guid.ID           `json:"id"`
	Role        string            `json:"role"`
	Name        string            `json:"name,omitempty"`
	Requester   *RequesterProfile `json:"requester,omitempty"`
	Connections int               `json:"connections"`
}

// RealtimeNode is one replica's share of the tenant's connections.
type RealtimeNode struct {
	Node        string `json:"node"`
	Connections int    `json:"connections"`
	Users       int    `json:"users"`
}

// RealtimeUsers lists the tenant's connections across replicas.
type RealtimeUsers struct {
	Connections int            `json:"connections"`
	Nodes       []RealtimeNode `json:"nodes"`
	Users       []OnlineUser   `json:"users"`
	Truncated   bool           `json:"truncated,omitempty"`
}

const maxOnlineUsers = 500

func (s *Service) realtimeUsers(ctx context.Context, caller actor) (RealtimeUsers, error) {
	if !caller.admin {
		return RealtimeUsers{}, ErrForbidden
	}
	if s.status == nil {
		return RealtimeUsers{}, ErrRealtimeUnavailable
	}
	surveyCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	prefix := "user:" + caller.tenantID.String() + ":"
	nodes, err := s.status.Users(surveyCtx, prefix)
	if err != nil {
		return RealtimeUsers{}, err
	}
	result := RealtimeUsers{Nodes: []RealtimeNode{}, Users: []OnlineUser{}}
	counts := map[guid.ID]int{}
	for _, node := range nodes {
		result.Nodes = append(result.Nodes, RealtimeNode{Node: node.Name, Connections: node.Connections, Users: len(node.Users)})
		result.Connections += node.Connections
		for user, count := range node.Users {
			if id, err := guid.Parse(strings.TrimPrefix(user, prefix)); err == nil {
				counts[id] += count
			}
		}
	}
	ids := make([]guid.ID, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return counts[ids[i]] > counts[ids[j]] || counts[ids[i]] == counts[ids[j]] && ids[i] < ids[j]
	})
	if len(ids) > maxOnlineUsers {
		ids, result.Truncated = ids[:maxOnlineUsers], true
	}
	if len(ids) == 0 {
		return result, nil
	}
	args := []any{caller.tenantID}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.role, COALESCE(sa.display_name, sa.login_name, ''), ri.kind, ri.shop, ri.display_name, ri.kind_label
		FROM actors AS a
		LEFT JOIN staff_accounts AS sa ON sa.tenant_id = a.tenant_id AND sa.actor_id = a.id
		LEFT JOIN requester_identities AS ri ON ri.tenant_id = a.tenant_id AND ri.actor_id = a.id
		WHERE a.tenant_id = ? AND a.id IN (`+strings.Repeat("?,", len(ids)-1)+`?)`, args...)
	if err != nil {
		return RealtimeUsers{}, err
	}
	defer rows.Close()
	known := map[guid.ID]OnlineUser{}
	for rows.Next() {
		var user OnlineUser
		var kind, shop, name, label sql.NullString
		if err := rows.Scan(&user.ID, &user.Role, &user.Name, &kind, &shop, &name, &label); err != nil {
			return RealtimeUsers{}, err
		}
		if kind.Valid {
			user.Requester = &RequesterProfile{Kind: kind.String, Shop: shop.String, Name: name.String, Label: label.String}
		}
		known[user.ID] = user
	}
	if err := rows.Err(); err != nil {
		return RealtimeUsers{}, err
	}
	for _, id := range ids {
		if user, found := known[id]; found {
			user.Connections = counts[id]
			result.Users = append(result.Users, user)
		}
	}
	return result, nil
}
