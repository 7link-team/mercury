package support

import (
	"context"
	"database/sql"
	"encoding/base64"
	"strings"

	"sevenlink.im/pkg/guid"
)

type Queue struct {
	ID   guid.ID `json:"id"`
	Name string  `json:"name"`
}

// QueuePage is one page of queues in name order.
type QueuePage struct {
	Items []Queue `json:"items"`
	// NextCursor fetches the next page; absent on the last page.
	NextCursor string `json:"next_cursor,omitempty"`
}

// QueueListQuery searches and pages a queue list. The platform creates queues
// by name, so an organization may have tens of thousands: every queue list is
// a bounded page.
type QueueListQuery struct {
	// Query matches queue names that contain it, ignoring case.
	Query  string `query:"q" maxLength:"100"`
	Cursor string `query:"cursor" maxLength:"600" doc:"next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"50"`
}

// queueSearch returns the conditions on support_queues AS q for a name search
// and a page cursor, and the page size. Names are unique per organization
// (index queue_name on tenant_id, name), so the name alone orders queues
// stably and a page is a range of that index starting after the cursor. A
// search reads only the organization's entries of the same index, which hold
// the name and ID, and stops as soon as the page is full.
func queueSearch(in QueueListQuery) (string, []any, int, error) {
	var where string
	var args []any
	if query := strings.TrimSpace(in.Query); query != "" {
		if !singleLine(query, 100) {
			return "", nil, 0, ErrInvalid
		}
		where += ` AND q.name LIKE ? ESCAPE '!'`
		args = append(args, likePattern(query))
	}
	if in.Cursor != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(in.Cursor)
		if err != nil || !validText(string(decoded), 100) {
			return "", nil, 0, ErrInvalid
		}
		where += ` AND q.name > ?`
		args = append(args, string(decoded))
	}
	limit := in.Limit
	if limit < 1 || limit > 100 {
		limit = 50
	}
	return where, args, limit, nil
}

// queueCursor is the next_cursor of a page that ends at the queue named name.
func queueCursor(name string) string { return base64.RawURLEncoding.EncodeToString([]byte(name)) }

// queues lists the caller's queues in name order. A requester bound to a
// queue sees only that queue.
func (s *Service) queues(ctx context.Context, caller actor, in QueueListQuery) (QueuePage, error) {
	where, args, limit, err := queueSearch(in)
	if err != nil {
		return QueuePage{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.name FROM support_queues AS q
		WHERE q.tenant_id = ? AND (? = 0 OR q.id = ?)`+where+` ORDER BY q.name LIMIT ?`,
		append(append([]any{caller.tenantID, caller.requesterQueueID, caller.requesterQueueID}, args...), limit+1)...)
	if err != nil {
		return QueuePage{}, err
	}
	defer rows.Close()
	page := QueuePage{Items: []Queue{}}
	for rows.Next() {
		var queue Queue
		if err := rows.Scan(&queue.ID, &queue.Name); err != nil {
			return QueuePage{}, err
		}
		page.Items = append(page.Items, queue)
	}
	if err := rows.Err(); err != nil {
		return QueuePage{}, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextCursor = queueCursor(page.Items[limit-1].Name)
	}
	return page, nil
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
	return 0, ErrNotFound
}
