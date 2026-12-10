package support

import (
	"context"
	"database/sql"
	"sevenlink.im/pkg/guid"
	"time"
)

func enabledAgent(ctx context.Context, tx *sql.Tx, tenant guid.ID, id guid.ID) error {
	var enabled bool
	err := tx.QueryRowContext(ctx, `SELECT enabled FROM actors
		WHERE tenant_id = ? AND id = ? AND role = 'agent' FOR UPDATE`, tenant, id).Scan(&enabled)
	if err != nil {
		return lookupError(err)
	}
	if !enabled {
		return ErrConflict
	}
	return nil
}

func (s *Service) transfer(ctx context.Context, caller actor, room guid.ID, target guid.ID) (Conversation, error) {
	if caller.role != "agent" {
		return Conversation{}, ErrForbidden
	}
	if target == caller.id {
		return Conversation{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, target); err != nil {
		return Conversation{}, err
	}
	conversation, err := lockConversation(ctx, tx, caller, room)
	if err != nil {
		return Conversation{}, err
	}
	if !conversation.readableBy(caller) {
		return Conversation{}, ErrNotFound
	}
	if conversation.ClosedAt != nil {
		return Conversation{}, ErrConflict
	}
	if err := queueAccess(ctx, tx, caller.tenantID, conversation.QueueID, target); err != nil {
		return Conversation{}, err
	}

	if err := availableCapacity(ctx, tx, caller.tenantID, target); err != nil {
		return Conversation{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE conversations SET agent_id = ? WHERE tenant_id = ? AND id = ?`, target, caller.tenantID, room)
	if err != nil {
		return Conversation{}, err
	}
	transferID, err := s.nextBusinessID()
	if err != nil {
		return Conversation{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO conversation_transfers
		(id, tenant_id, conversation_id, from_agent_id, to_agent_id) VALUES (?, ?, ?, ?, ?)`, transferID, caller.tenantID, room, caller.id, target)
	if err != nil {
		return Conversation{}, err
	}
	if err := endRoomCalls(ctx, tx, caller.tenantID, room); err != nil {
		return Conversation{}, err
	}
	if err := s.notify(ctx, tx, actorChannel(caller.tenantID, conversation.RequesterID),
		actorChannel(caller.tenantID, caller.id), actorChannel(caller.tenantID, target)); err != nil {
		return Conversation{}, err
	}
	conversation.AgentID = target
	return conversation, tx.Commit()
}

func (s *Service) closeConversation(ctx context.Context, caller actor, room guid.ID) (Conversation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer tx.Rollback()
	conversation, err := lockConversation(ctx, tx, caller, room)
	if err != nil {
		return Conversation{}, err
	}
	if !conversation.readableBy(caller) {
		return Conversation{}, ErrNotFound
	}
	if conversation.ClosedAt != nil {
		return conversation, nil
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err = tx.ExecContext(ctx, `UPDATE conversations SET closed_at = ?, closed_by = ?, close_reason = 'closed' WHERE tenant_id = ? AND id = ?`,
		now, caller.id, caller.tenantID, room)
	if err != nil {
		return Conversation{}, err
	}
	if err := endRoomCalls(ctx, tx, caller.tenantID, room); err != nil {
		return Conversation{}, err
	}
	channel := queueChannel(caller.tenantID)
	if !conversation.AgentID.Zero() {
		channel = actorChannel(caller.tenantID, conversation.AgentID)
	}
	if err := s.notify(ctx, tx, actorChannel(caller.tenantID, conversation.RequesterID), channel); err != nil {
		return Conversation{}, err
	}
	conversation.ClosedAt, conversation.ClosedBy, conversation.CloseReason = &now, caller.id, "closed"
	return conversation, tx.Commit()
}

func endRoomCalls(ctx context.Context, tx *sql.Tx, tenant guid.ID, room guid.ID) error {
	_, err := tx.ExecContext(ctx, `UPDATE calls SET state = 'ended', deadline = CURRENT_TIMESTAMP(6)
		WHERE tenant_id = ? AND active_conversation = ?`, tenant, room)
	return err
}

type TransferTarget struct {
	ID    guid.ID `json:"id"`
	Login string  `json:"login"`
	// Name is the display name, or the login when none is set.
	Name string `json:"name"`
	// Position is the job title the platform asserted, such as 物业管家.
	Position string `json:"position,omitempty"`
}

// transferTargets lists up to 100 enabled agents after a login who can take
// over the conversation: members of its queue, or anyone for the default
// queue. Query matches logins and display names.
func (s *Service) transferTargets(ctx context.Context, caller actor, after, query, room string) ([]TransferTarget, error) {
	if caller.role != "agent" {
		return nil, ErrForbidden
	}
	search, searchArgs, err := staffSearch(query)
	if err != nil {
		return nil, err
	}
	var queue guid.ID
	if room != "" {
		id, err := s.resolveConversationID(ctx, caller.tenantID, room)
		if err != nil {
			return nil, err
		}
		c, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+` FROM conversations WHERE tenant_id=? AND id=?`, caller.tenantID, id))
		if err != nil {
			return nil, err
		}
		if !c.readableBy(caller) || c.ClosedAt != nil {
			return nil, ErrNotFound
		}
		queue = c.QueueID
	}
	rows, err := s.db.QueryContext(ctx, `SELECT a.id, sa.login_name, COALESCE(sa.display_name, sa.login_name), COALESCE(a.position, '') FROM staff_accounts AS sa
		STRAIGHT_JOIN actors AS a ON a.tenant_id = sa.tenant_id AND a.id = sa.actor_id
		WHERE sa.tenant_id = ? AND a.role = 'agent' AND a.enabled AND a.id <> ? AND sa.login_name > ?
		AND (? = 0 OR EXISTS (SELECT 1 FROM support_queue_members AS m
			WHERE m.tenant_id=a.tenant_id AND m.agent_id=a.id AND m.queue_id=?))`+search+`
		ORDER BY sa.login_name LIMIT 100`, append([]any{caller.tenantID, caller.id, after, queue, queue}, searchArgs...)...)
	if err != nil {
		return nil, err
	}
	return scanTransferTargets(rows)
}

func scanTransferTargets(rows *sql.Rows) ([]TransferTarget, error) {
	defer rows.Close()
	targets := make([]TransferTarget, 0)
	for rows.Next() {
		var target TransferTarget
		if err := rows.Scan(&target.ID, &target.Login, &target.Name, &target.Position); err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, rows.Err()
}
