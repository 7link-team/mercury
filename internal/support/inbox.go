package support

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

type InboxItem struct {
	Conversation
	EmailReplyEnabled bool              `json:"email_reply_enabled,omitempty"`
	Channel           string            `json:"channel" enum:"chat,email"`
	Unread            int64             `json:"unread"`
	ReadSequence      int64             `json:"read_sequence"`
	PeerReadSequence  int64             `json:"peer_read_sequence"`
	FirstResponseSLA  *FirstResponseSLA `json:"first_response_sla,omitempty"`
	// Requester tells agents who opened a chat conversation.
	Requester *RequesterProfile `json:"requester,omitempty"`
}

// RequesterProfile identifies the requester of a chat conversation for agents.
type RequesterProfile struct {
	Kind string `json:"kind" enum:"guest,customer,merchant"`
	Shop string `json:"shop,omitempty"`
	Name string `json:"name,omitempty"`
}

func (item InboxItem) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		conversationJSON
		AgentID           string            `json:"agent_id"`
		EmailReplyEnabled bool              `json:"email_reply_enabled,omitempty"`
		Channel           string            `json:"channel"`
		Unread            int64             `json:"unread"`
		ReadSequence      int64             `json:"read_sequence"`
		PeerReadSequence  int64             `json:"peer_read_sequence"`
		FirstResponseSLA  *FirstResponseSLA `json:"first_response_sla,omitempty"`
		Requester         *RequesterProfile `json:"requester,omitempty"`
	}{
		conversationJSON: conversationJSON(item.Conversation), AgentID: conversationAgentKey(item.AgentID),
		EmailReplyEnabled: item.EmailReplyEnabled, Channel: item.Channel, Unread: item.Unread,
		ReadSequence: item.ReadSequence, PeerReadSequence: item.PeerReadSequence, FirstResponseSLA: item.FirstResponseSLA,
		Requester: item.Requester,
	})
}

type InboxPage struct {
	Items      []InboxItem `json:"items"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

func decodeInboxCursor(cursor string) (time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", ErrInvalid
	}
	stamp, id, found := strings.Cut(string(decoded), "|")
	if !found || !keyPattern.MatchString(id) {
		return time.Time{}, "", ErrInvalid
	}
	created, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || created.Year() < 1970 || created.Year() > 2038 {
		return time.Time{}, "", ErrInvalid
	}
	return created.UTC(), id, nil
}

func (s *Service) inbox(ctx context.Context, caller actor, query, cursor string, limit int) (InboxPage, error) {
	query = strings.TrimSpace(query)
	if query != "" && !validText(query, 100) {
		return InboxPage{}, ErrInvalid
	}

	access := "c.requester_id = ?"
	participant := "c.requester_id = ?"
	accessArgs := []any{caller.id}
	if caller.role == "agent" {
		participant = "c.agent_id = ?"
		access = `(c.agent_id = ? OR (c.agent_id IS NULL AND c.closed_at IS NULL
			AND (c.queue_id IS NULL OR EXISTS (SELECT 1 FROM support_queue_members AS m
			WHERE m.tenant_id=c.tenant_id AND m.queue_id=c.queue_id AND m.agent_id=?))))`
		accessArgs = append(accessArgs, caller.id)
	}
	conditions := " WHERE c.tenant_id = ? AND " + access
	args := []any{caller.id, caller.id, caller.id, caller.id, caller.id, caller.tenantID}
	args = append(args, accessArgs...)
	if query != "" {
		conditions += ` AND (LOCATE(?,c.subject) > 0 OR (` + participant + ` AND EXISTS (
			SELECT 1 FROM messages AS hit WHERE hit.tenant_id = c.tenant_id AND hit.conversation_id = c.id
			AND LOCATE(?, hit.body) > 0)))`
		args = append(args, query, caller.id, query)
	}
	if cursor != "" {
		created, key, err := decodeInboxCursor(cursor)
		if err != nil {
			return InboxPage{}, err
		}
		id, err := s.resolveConversationID(ctx, caller.tenantID, key)
		if err != nil {
			return InboxPage{}, err
		}
		conditions += " AND (c.created_at < ? OR (c.created_at = ? AND c.id < ?))"
		args = append(args, created, created, id)
	}
	args = append(args, limit+1)
	rows, err := s.db.QueryContext(ctx, `SELECT
		c.id,c.subject,c.requester_id,c.agent_id,c.last_seq,c.created_at,c.closed_at,c.closed_by,c.queue_id,COALESCE(c.close_reason, ''),c.left_message_at,
		CASE WHEN `+participant+` THEN (SELECT COUNT(*) FROM messages AS m
			WHERE m.tenant_id=c.tenant_id AND m.conversation_id=c.id AND m.seq>COALESCE(r.last_read_seq,0) AND m.author_id<>?) ELSE 0 END,
		COALESCE(r.last_read_seq,0),
		CASE WHEN `+participant+` THEN COALESCE(peer.last_read_seq,0) ELSE 0 END,
		IF(em.conversation_id IS NULL, 'chat', 'email'), COALESCE(em.mailbox, ''), c.first_response_due_at, c.first_response_at, c.first_response_escalated_at, COALESCE(c.first_response_seq,0), UTC_TIMESTAMP(6),
		COALESCE(ri.kind, ''), COALESCE(ri.shop, ''), COALESCE(ri.display_name, '')
		FROM conversations AS c
		LEFT JOIN requester_identities AS ri ON ri.tenant_id = c.tenant_id AND ri.actor_id = c.requester_id
		LEFT JOIN email_conversations AS em ON em.tenant_id = c.tenant_id AND em.conversation_id = c.id
		LEFT JOIN conversation_reads AS r ON r.tenant_id=c.tenant_id AND r.conversation_id=c.id AND r.actor_id=?
		LEFT JOIN conversation_reads AS peer ON peer.tenant_id=c.tenant_id AND peer.conversation_id=c.id
			AND peer.actor_id=CASE WHEN c.requester_id=? THEN c.agent_id ELSE c.requester_id END
		`+conditions+" ORDER BY c.created_at DESC,c.id DESC LIMIT ?", args...)
	if err != nil {
		return InboxPage{}, err
	}
	defer rows.Close()
	page := InboxPage{Items: make([]InboxItem, 0, limit)}
	for rows.Next() {
		var item InboxItem
		var dueAt, respondedAt, escalatedAt *time.Time
		var sequence int64
		var mailbox string
		var now time.Time
		var profile RequesterProfile
		c := &item.Conversation
		if err := rows.Scan(&c.ID, &c.Subject, &c.RequesterID, &c.AgentID, &c.LastSequence, &c.CreatedAt, &c.ClosedAt, &c.ClosedBy, &c.QueueID, &c.CloseReason, &c.LeftMessageAt,
			&item.Unread, &item.ReadSequence, &item.PeerReadSequence, &item.Channel, &mailbox, &dueAt, &respondedAt, &escalatedAt, &sequence, &now,
			&profile.Kind, &profile.Shop, &profile.Name); err != nil {
			return InboxPage{}, err
		}
		if len(page.Items) == limit {
			last := page.Items[len(page.Items)-1]
			page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + last.ID.String()))
			break
		}
		if caller.role == "agent" && dueAt != nil {
			item.FirstResponseSLA = firstResponseSLA(*dueAt, respondedAt, sequence, c.ClosedAt, now)
			item.FirstResponseSLA.EscalatedAt = escalatedAt
		}
		item.EmailReplyEnabled = s.mailboxes[mailbox].Outbound != nil
		if caller.role == "agent" && item.Channel == "chat" {
			if profile.Kind == "" {
				profile = RequesterProfile{Kind: "guest"}
			}
			item.Requester = &profile
		}
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}

func (s *Service) readThrough(ctx context.Context, caller actor, id guid.ID, seq int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	room, err := lockConversation(ctx, tx, caller, id)
	if err != nil {
		return err
	}
	if !room.readableBy(caller) {
		return ErrNotFound
	}
	if seq < 1 || seq > room.LastSequence {
		return ErrInvalid
	}
	update, err := tx.ExecContext(ctx, `INSERT INTO conversation_reads (tenant_id,conversation_id,actor_id,last_read_seq)
		VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE last_read_seq=GREATEST(last_read_seq,?)`, caller.tenantID, id, caller.id, seq, seq)
	if err != nil {
		return err
	}
	affected, err := update.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		channels := []string{actorChannel(caller.tenantID, room.RequesterID)}
		if !room.AgentID.Zero() {
			channels = append(channels, actorChannel(caller.tenantID, room.AgentID))
		}
		if err := s.notify(ctx, tx, channels...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
