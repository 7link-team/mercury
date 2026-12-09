package support

import (
	"context"
	"database/sql"
	"sevenlink.im/pkg/guid"
	"strings"
)

type Queue struct {
	ID   guid.ID `json:"id"`
	Name string  `json:"name"`
}

func (s *Service) queues(ctx context.Context, caller actor, after string) ([]Queue, error) {
	cursor, err := resolveQueueID(ctx, s.db, caller.tenantID, after)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM support_queues WHERE tenant_id = ? AND id > ?
		AND (? = 0 OR id = ?) ORDER BY id LIMIT 100`, caller.tenantID, cursor, caller.requesterQueueID, caller.requesterQueueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Queue, 0)
	for rows.Next() {
		var queue Queue
		if err := rows.Scan(&queue.ID, &queue.Name); err != nil {
			return nil, err
		}
		items = append(items, queue)
	}
	return items, rows.Err()
}

func (s *Service) createQueue(ctx context.Context, caller actor, name string) (Queue, error) {
	if !caller.admin {
		return Queue{}, ErrForbidden
	}
	name = strings.TrimSpace(name)
	if !validText(name, 100) {
		return Queue{}, ErrInvalid
	}
	id, err := s.nextBusinessID()
	if err != nil {
		return Queue{}, err
	}
	queue := Queue{ID: id, Name: name}
	_, err = s.db.ExecContext(ctx, "INSERT INTO support_queues (tenant_id,id,name) VALUES (?,?,?)", caller.tenantID, queue.ID, queue.Name)
	if err != nil {
		return Queue{}, dbConflict(err)
	}
	return queue, nil
}

func queueExists(ctx context.Context, query rowQuerier, tenant guid.ID, queue guid.ID) error {
	var present int
	err := query.QueryRowContext(ctx, "SELECT 1 FROM support_queues WHERE tenant_id = ? AND id = ?", tenant, queue).Scan(&present)
	return lookupError(err)
}

func queueAccess(ctx context.Context, tx *sql.Tx, tenant guid.ID, queue guid.ID, agent guid.ID) error {
	if queue.Zero() {
		return nil
	}
	var present int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM support_queue_members WHERE tenant_id = ? AND queue_id = ?
		AND agent_id = ? FOR UPDATE`, tenant, queue, agent).Scan(&present)
	return lookupError(err)
}

func (s *Service) setQueueMember(ctx context.Context, caller actor, key string, agent guid.ID, member bool) error {
	if !caller.admin {
		return ErrForbidden
	}
	queue, err := resolveQueueID(ctx, s.db, caller.tenantID, key)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, agent); err != nil {
		return err
	}
	if queue.Zero() {
		return ErrNotFound
	}
	if err := queueExists(ctx, tx, caller.tenantID, queue); err != nil {
		return err
	}
	if member {
		_, err = tx.ExecContext(ctx, `INSERT INTO support_queue_members (tenant_id,queue_id,agent_id) VALUES (?,?,?)
			ON DUPLICATE KEY UPDATE agent_id = agent_id`, caller.tenantID, queue, agent)
	} else {
		var pending int
		err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM conversations WHERE tenant_id = ?
			AND queue_id = ? AND agent_id = ? AND closed_at IS NULL`, caller.tenantID, queue, agent).Scan(&pending)
		if err != nil {
			return err
		}
		if pending > 0 {
			return ErrConflict
		}
		if err := releaseTicketAssignments(ctx, tx, caller, agent, queue); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM support_queue_members WHERE tenant_id = ? AND queue_id = ? AND agent_id = ?",
			caller.tenantID, queue, agent)
	}
	if err != nil {
		return err
	}
	if err := s.notify(ctx, tx, actorChannel(caller.tenantID, agent)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) queueMembers(ctx context.Context, caller actor, key, after string) ([]TransferTarget, error) {
	if !caller.admin {
		return nil, ErrForbidden
	}
	queue, err := resolveQueueID(ctx, s.db, caller.tenantID, key)
	if err != nil {
		return nil, err
	}
	if queue.Zero() {
		return nil, ErrNotFound
	}
	if err := queueExists(ctx, s.db, caller.tenantID, queue); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.agent_id, sa.login_name, COALESCE(sa.display_name, sa.login_name), COALESCE(a.position, '')
		FROM support_queue_members AS m
		JOIN staff_accounts AS sa ON sa.tenant_id=m.tenant_id AND sa.actor_id=m.agent_id
		JOIN actors AS a ON a.tenant_id=m.tenant_id AND a.id=m.agent_id
		WHERE m.tenant_id=? AND m.queue_id=? AND sa.login_name>?
		ORDER BY sa.login_name LIMIT 100`, caller.tenantID, queue, after)
	if err != nil {
		return nil, err
	}
	return scanTransferTargets(rows)
}

func resolveQueueID(ctx context.Context, query rowQuerier, tenant guid.ID, key string) (guid.ID, error) {
	if key == "" {
		return 0, nil
	}
	id, err := guid.Parse(key)
	if err == nil && !id.Zero() && id.String() == key {
		return id, nil
	}
	if !keyPattern.MatchString(key) {
		return 0, ErrNotFound
	}
	err = query.QueryRowContext(ctx, `SELECT queue_id FROM support_queue_legacy_keys WHERE tenant_id = ? AND legacy_key = ?`, tenant, key).Scan(&id)
	return id, lookupError(err)
}
