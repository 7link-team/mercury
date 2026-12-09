package support

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"sevenlink.im/pkg/guid"
)

var ErrAtCapacity = errors.New("agent is at conversation capacity")

type AgentRouting struct {
	Available bool `json:"available"`
	Capacity  int  `json:"capacity"`
	Active    int  `json:"active"`
	OnShift   bool `json:"on_shift"`
}

func (s *Service) agentRouting(ctx context.Context, caller actor) (AgentRouting, error) {
	if caller.role != "agent" {
		return AgentRouting{}, ErrForbidden
	}
	var status AgentRouting
	err := s.db.QueryRowContext(ctx, `SELECT capacity,
		(SELECT COUNT(*) FROM conversations AS c WHERE c.tenant_id = a.tenant_id AND c.agent_id = a.id AND c.closed_at IS NULL),
		EXISTS(SELECT 1 FROM chat_sessions AS s JOIN agent_presence AS p ON p.token_hash = s.token_hash
		WHERE s.tenant_id = a.tenant_id AND s.actor_id = a.id AND s.expires_at > CURRENT_TIMESTAMP AND p.valid_until > CURRENT_TIMESTAMP), `+onShiftSQL+`
		FROM actors AS a WHERE a.tenant_id = ? AND a.id = ? AND a.enabled`, caller.tenantID, caller.id).
		Scan(&status.Capacity, &status.Active, &status.Available, &status.OnShift)
	return status, lookupError(err)
}

func (s *Service) markAvailability(ctx context.Context, caller actor, available bool) (AgentRouting, error) {
	if caller.role != "agent" {
		return AgentRouting{}, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AgentRouting{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, caller.id); err != nil {
		return AgentRouting{}, err
	}
	if available {
		_, err := tx.ExecContext(ctx, `INSERT INTO agent_presence (token_hash, valid_until)
			SELECT token_hash, LEAST(expires_at, CURRENT_TIMESTAMP + INTERVAL 45 SECOND)
			FROM chat_sessions WHERE token_hash = ? AND expires_at > CURRENT_TIMESTAMP
			ON DUPLICATE KEY UPDATE valid_until = LEAST(
				(SELECT expires_at FROM chat_sessions WHERE token_hash = ?),
				CURRENT_TIMESTAMP + INTERVAL 45 SECOND)`, caller.tokenHash[:], caller.tokenHash[:])
		if err != nil {
			return AgentRouting{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, "DELETE FROM agent_presence WHERE token_hash = ?", caller.tokenHash[:]); err != nil {
			return AgentRouting{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return AgentRouting{}, err
	}
	return s.agentRouting(ctx, caller)
}

func (s *Service) setAgentCapacity(ctx context.Context, caller actor, id guid.ID, capacity int) error {
	if !caller.admin {
		return ErrForbidden
	}
	if capacity < 1 || capacity > 100 {
		return ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE actors SET capacity = ? WHERE tenant_id = ? AND id = ?", capacity, caller.tenantID, id); err != nil {
		return err
	}
	if err := s.notify(ctx, tx, actorChannel(caller.tenantID, id)); err != nil {
		return err
	}
	return tx.Commit()
}

// The caller holds the enabled agent row lock before reserving capacity.
func availableCapacity(ctx context.Context, tx *sql.Tx, tenant guid.ID, agent guid.ID) error {
	var room bool
	err := tx.QueryRowContext(ctx, `SELECT a.capacity > (SELECT COUNT(*) FROM conversations
		WHERE tenant_id = a.tenant_id AND agent_id = a.id AND closed_at IS NULL)
		FROM actors AS a WHERE a.tenant_id = ? AND a.id = ?`, tenant, agent).Scan(&room)
	if err != nil {
		return lookupError(err)
	}
	if !room {
		return ErrAtCapacity
	}
	return nil
}

func (s *Service) AssignWaiting(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		found, err := s.assignOne(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Warn("automatic assignment failed", "error", err)
		}
		if found && err == nil {
			continue
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return
		}
	}
}

func (s *Service) assignOne(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var tenant guid.ID
	var agent guid.ID
	err = tx.QueryRowContext(ctx, `SELECT a.tenant_id, a.id
		FROM actors AS a
		WHERE a.role='agent' AND a.enabled AND `+onShiftSQL+`
		AND EXISTS (SELECT 1 FROM chat_sessions AS s JOIN agent_presence AS p ON p.token_hash=s.token_hash
			WHERE s.tenant_id=a.tenant_id AND s.actor_id=a.id
			AND s.expires_at>CURRENT_TIMESTAMP AND p.valid_until>CURRENT_TIMESTAMP)
		AND a.capacity > (SELECT COUNT(*) FROM conversations AS assigned
			WHERE assigned.tenant_id=a.tenant_id AND assigned.agent_id=a.id AND assigned.closed_at IS NULL)
		AND EXISTS (SELECT 1 FROM conversations AS waiting
			WHERE waiting.tenant_id=a.tenant_id AND waiting.agent_id IS NULL AND waiting.closed_at IS NULL
			AND (waiting.queue_id IS NULL OR EXISTS (SELECT 1 FROM support_queue_members AS m
				WHERE m.tenant_id=a.tenant_id AND m.agent_id=a.id AND m.queue_id=waiting.queue_id)))
		ORDER BY a.tenant_id, a.id LIMIT 1 FOR UPDATE OF a SKIP LOCKED`).Scan(&tenant, &agent)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := availableCapacity(ctx, tx, tenant, agent); errors.Is(err, ErrAtCapacity) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	var id guid.ID
	var requester guid.ID
	err = tx.QueryRowContext(ctx, `SELECT c.id,c.requester_id FROM conversations AS c
		WHERE c.tenant_id=? AND c.agent_id IS NULL AND c.closed_at IS NULL
		AND (c.queue_id IS NULL OR EXISTS (SELECT 1 FROM support_queue_members AS m
			WHERE m.tenant_id=c.tenant_id AND m.queue_id=c.queue_id AND m.agent_id=?))
		ORDER BY c.created_at,c.id LIMIT 1 FOR UPDATE OF c SKIP LOCKED`, tenant, agent).Scan(&id, &requester)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE conversations SET agent_id = ?, first_assigned_at = COALESCE(first_assigned_at, UTC_TIMESTAMP(6))
        WHERE tenant_id = ? AND id = ?
		AND EXISTS (SELECT 1 FROM actors AS a WHERE a.tenant_id = ? AND a.id = ? AND `+onShiftSQL+`)`,
		agent, tenant, id, tenant, agent)
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		return false, err
	}
	assigned, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+` FROM conversations WHERE tenant_id = ? AND id = ?`, tenant, id))
	if err != nil {
		return false, err
	}
	if err := s.joined(ctx, tx, tenant, &assigned); err != nil {
		return false, err
	}
	if err := s.notify(ctx, tx, queueChannel(tenant), actorChannel(tenant, requester), actorChannel(tenant, agent)); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
