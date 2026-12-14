package notify

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"sevenlink.im/pkg/guid"
)

// Audiences a notification can go to instead of a target list.
const (
	AudienceCustomers = "customers" // everyone who signed in through the platform as a requester
	AudienceStaff     = "staff"
)

// fanOutBatch is how many people one fan-out step queues for a topic or
// broadcast, in one transaction.
const fanOutBatch = 500

// TopicChange adds people to, or removes them from, one topic of an app.
type TopicChange struct {
	Tenant      guid.ID
	App, Topic  string
	Add, Remove []guid.ID
}

// ChangeTopic applies a membership change; people already in or out are left alone.
func (s *Service) ChangeTopic(ctx context.Context, c TopicChange, origin Origin) (added, removed int, err error) {
	if c.App == "" {
		c.App = "default"
	}
	if !appPattern.MatchString(c.App) || !keyPattern.MatchString(c.Topic) || len(c.Add)+len(c.Remove) > 1000 {
		return 0, 0, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	for _, actor := range c.Add {
		result, err := tx.ExecContext(ctx, `INSERT IGNORE INTO notify_topic_members (tenant_id, app_id, topic, actor_id, subscribed_by)
			VALUES (?, ?, ?, ?, ?)`, c.Tenant, c.App, c.Topic, actor, origin.By)
		if err != nil {
			return 0, 0, err
		}
		n, _ := result.RowsAffected()
		added += int(n)
	}
	for _, actor := range c.Remove {
		result, err := tx.ExecContext(ctx, `DELETE FROM notify_topic_members WHERE tenant_id = ? AND app_id = ? AND topic = ? AND actor_id = ?`,
			c.Tenant, c.App, c.Topic, actor)
		if err != nil {
			return 0, 0, err
		}
		n, _ := result.RowsAffected()
		removed += int(n)
	}
	if added+removed > 0 {
		if err := writeAudit(ctx, tx, c.Tenant, origin, "topic", c.App+":"+c.Topic, "change", nil,
			map[string]int{"added": added, "removed": removed}); err != nil {
			return 0, 0, err
		}
	}
	return added, removed, tx.Commit()
}

// TopicMembership is one topic a person is in.
type TopicMembership struct {
	Topic        string    `json:"topic"`
	SubscribedAt time.Time `json:"subscribed_at"`
}

// Topics lists the topics a person is in for an app.
func (s *Service) Topics(ctx context.Context, tenant, actor guid.ID, app string) ([]TopicMembership, error) {
	if app == "" {
		app = "default"
	}
	if !appPattern.MatchString(app) {
		return nil, ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT topic, subscribed_at FROM notify_topic_members WHERE tenant_id = ? AND actor_id = ?
		AND app_id = ? ORDER BY topic LIMIT 1000`, tenant, actor, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []TopicMembership{}
	for rows.Next() {
		var m TopicMembership
		if err := rows.Scan(&m.Topic, &m.SubscribedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// LeaveTopic removes a person from a topic at their own request.
func (s *Service) LeaveTopic(ctx context.Context, tenant, actor guid.ID, app, topic string, origin Origin) error {
	_, removed, err := s.ChangeTopic(ctx, TopicChange{Tenant: tenant, App: app, Topic: topic, Remove: []guid.ID{actor}}, origin)
	if err == nil && removed == 0 {
		return ErrNotFound
	}
	return err
}

// fanOutDue queues the next batch of a scheduled, topic or broadcast
// notification whose time has come. Replicas share the work through SKIP LOCKED.
func (s *Service) fanOutDue(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var tenant, id guid.ID
	var kind string
	var topic sql.NullString
	var cursor sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT tenant_id, id, target_kind, topic, fanout_cursor FROM notify_notifications
		WHERE fanout_at IS NULL AND send_at <= UTC_TIMESTAMP(6) ORDER BY send_at LIMIT 1 FOR UPDATE SKIP LOCKED`).
		Scan(&tenant, &id, &kind, &topic, &cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	n, targets, canceled, err := s.stored(ctx, tx, tenant, id, false)
	if err != nil {
		return true, err
	}
	finish := func(last any) error {
		_, err := tx.ExecContext(ctx, `UPDATE notify_notifications SET fanout_cursor = ?, fanout_at = IF(? IS NULL, UTC_TIMESTAMP(6), NULL)
			WHERE tenant_id = ? AND id = ?`, last, last, tenant, id)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if canceled || !time.Now().Before(n.expires) || n.category.Disabled {
		return true, finish(nil)
	}
	var people []person
	var last any
	switch kind {
	case "actors":
		for i, target := range targets {
			if !target.Actor.Zero() || target.Phone != "" || target.Email != "" {
				people = append(people, person{index: i, actor: target.Actor, phone: target.Phone, email: target.Email})
			}
		}
	default:
		query := `SELECT m.actor_id FROM notify_topic_members m JOIN actors a ON a.tenant_id = m.tenant_id AND a.id = m.actor_id
			WHERE m.tenant_id = ? AND m.app_id = ? AND m.topic = ? AND a.enabled AND m.actor_id > ? ORDER BY m.actor_id LIMIT ?`
		args := []any{tenant, n.app, topic.String, cursor.Int64, fanOutBatch}
		if kind == "tenant" {
			table := "requester_identities"
			if n.payload.Audience == AudienceStaff {
				table = "staff_identities"
			}
			query = `SELECT i.actor_id FROM ` + table + ` i JOIN actors a ON a.tenant_id = i.tenant_id AND a.id = i.actor_id
				WHERE i.tenant_id = ? AND a.enabled AND i.actor_id > ? ORDER BY i.actor_id LIMIT ?`
			args = []any{tenant, cursor.Int64, fanOutBatch}
		}
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return true, err
		}
		for rows.Next() {
			var actor guid.ID
			if err := rows.Scan(&actor); err != nil {
				rows.Close()
				return true, err
			}
			people = append(people, person{index: -1, actor: actor})
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return true, err
		}
		if len(people) == fanOutBatch {
			last = people[len(people)-1].actor
		}
	}
	if len(people) > 0 {
		if err := s.queueStep(ctx, tx, n, people, 0, &Sent{}); err != nil {
			return true, err
		}
	}
	return true, finish(last)
}

// Canceled answers a cancel.
type Canceled struct {
	ID       guid.ID `json:"id"`
	Canceled int     `json:"canceled" doc:"Deliveries that were still queued and will not be sent"`
	Already  bool    `json:"already" doc:"The notification was canceled before"`
}

// Cancel stops a notification: deliveries still queued are canceled and
// fan-out stops. A delivery being sent at that moment may still arrive.
func (s *Service) Cancel(ctx context.Context, tenant, id guid.ID, ref string, origin Origin) (Canceled, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Canceled{}, err
	}
	defer tx.Rollback()
	where, args := "id = ?", []any{tenant, id}
	if id.Zero() {
		where, args = "client_ref = ?", []any{tenant, ref}
	}
	var result Canceled
	var at sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT id, canceled_at FROM notify_notifications WHERE tenant_id = ? AND `+where, args...).
		Scan(&result.ID, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Canceled{}, ErrNotFound
	}
	if err != nil {
		return Canceled{}, err
	}
	if at.Valid {
		result.Already = true
		return result, nil
	}
	// Deliveries first, then the notification: the order the worker locks them in.
	updated, err := tx.ExecContext(ctx, `UPDATE notify_deliveries SET state = 'canceled', reason = 'canceled', lease_id = NULL,
		available_at = NULL, endpoint = NULL, finished_at = UTC_TIMESTAMP(6), finished_by = ?
		WHERE tenant_id = ? AND notification_id = ? AND state = 'queued'`, origin.By, tenant, result.ID)
	if err != nil {
		return Canceled{}, err
	}
	n, _ := updated.RowsAffected()
	result.Canceled = int(n)
	if _, err := tx.ExecContext(ctx, `UPDATE notify_notifications SET canceled_at = UTC_TIMESTAMP(6), canceled_by = ?,
		fanout_at = COALESCE(fanout_at, UTC_TIMESTAMP(6)) WHERE tenant_id = ? AND id = ?`, origin.By, tenant, result.ID); err != nil {
		return Canceled{}, err
	}
	if err := writeAudit(ctx, tx, tenant, origin, "notification", result.ID.String(), "cancel", nil,
		map[string]int{"canceled": result.Canceled}); err != nil {
		return Canceled{}, err
	}
	return result, tx.Commit()
}

func validAudience(audience string) bool {
	return audience == AudienceCustomers || audience == AudienceStaff
}

func targetKind(r Request) string {
	switch {
	case r.Topic != "":
		return "topic"
	case r.Audience != "":
		return "tenant"
	}
	return "actors"
}
