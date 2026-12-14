package notify

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"sevenlink.im/pkg/guid"
)

// maxAttempts bounds provider calls per delivery; retries wait 3, 6, 12, 24
// and 48 seconds.
const maxAttempts = 6

type claimed struct {
	id       int64
	attempts int
	lease    string
}

func (s *Service) claim(ctx context.Context) (claimed, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return claimed{}, err
	}
	defer tx.Rollback()
	var job claimed
	err = tx.QueryRowContext(ctx, `SELECT id, attempts FROM notify_deliveries WHERE available_at <= UTC_TIMESTAMP(6)
		ORDER BY available_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&job.id, &job.attempts)
	if err != nil {
		return claimed{}, err
	}
	job.lease = rand.Text()
	job.attempts++
	// The lease lapses after 45 seconds, so a replica that dies mid-send
	// leaves the delivery to another.
	if _, err := tx.ExecContext(ctx, `UPDATE notify_deliveries SET lease_id = ?, attempts = ?,
		available_at = UTC_TIMESTAMP(6) + INTERVAL 45 SECOND WHERE id = ?`, job.lease, job.attempts, job.id); err != nil {
		return claimed{}, err
	}
	return job, tx.Commit()
}

type pending struct {
	tenant, actor, notification, conversation, call guid.ID
	sequence                                        int64
	channel, app                                    string
	expires                                         time.Time
	token, locale                                   sql.NullString
	enabled                                         sql.NullBool
}

// deliverOne sends the next due delivery, if any, and records the attempt.
func (s *Service) deliverOne(ctx context.Context) (bool, error) {
	job, err := s.claim(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	started := time.Now().UTC()
	var p pending
	var notification, conversation, call sql.NullInt64
	var sequence sql.NullInt64
	err = s.db.QueryRowContext(ctx, `SELECT j.tenant_id, j.actor_id, j.channel, j.app_id, j.notification_id, j.conversation_id,
		j.message_seq, j.call_id, j.expires_at, d.device_token, d.locale, a.enabled
		FROM notify_deliveries j
		LEFT JOIN notify_devices d ON d.tenant_id = j.tenant_id AND d.app_id = j.app_id AND d.actor_id = j.actor_id
			AND d.installation_id = j.installation_id AND d.platform = j.channel AND d.device_token_hash = j.endpoint_hash
			AND d.expires_at > UTC_TIMESTAMP(6)
		LEFT JOIN actors a ON a.tenant_id = j.tenant_id AND a.id = j.actor_id
		WHERE j.id = ? AND j.lease_id = ?`, job.id, job.lease).
		Scan(&p.tenant, &p.actor, &p.channel, &p.app, &notification, &conversation, &sequence, &call, &p.expires, &p.token, &p.locale, &p.enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil // another replica took over the lease
	}
	if err != nil {
		return true, err
	}
	p.notification, p.conversation, p.call, p.sequence = guid.ID(notification.Int64), guid.ID(conversation.Int64), guid.ID(call.Int64), sequence.Int64

	message := Message{ConversationID: p.conversation, Sequence: p.sequence, CallID: p.call, ExpiresAt: p.expires}
	reason := ""
	switch {
	case !started.Before(p.expires):
		return true, s.finish(ctx, job, started, "expired", "expired", Result{}, false)
	case !p.token.Valid:
		reason = "device_removed"
	case !p.enabled.Valid || !p.enabled.Bool:
		reason = "actor_disabled"
	case !p.notification.Zero():
		reason, err = s.prepareBusiness(ctx, p, &message)
	case s.imCheck != nil:
		reason, err = s.imCheck(ctx, p.tenant, p.actor, p.conversation, p.sequence, p.call)
	}
	if err != nil {
		return true, err
	}
	if reason == "canceled" {
		return true, s.finish(ctx, job, started, "canceled", reason, Result{}, false)
	}
	if reason != "" {
		return true, s.finish(ctx, job, started, "skipped", reason, Result{}, true)
	}
	provider := s.apps[p.app].provider(p.channel)
	if provider == nil || job.attempts > maxAttempts {
		reason := "channel_unconfigured"
		if provider != nil {
			reason = "attempts_exhausted"
		}
		return true, s.finish(ctx, job, started, "rejected", reason, Result{}, true)
	}
	result := provider.Send(ctx, p.token.String, message)
	switch result.Outcome {
	case Accepted:
		return true, s.finish(ctx, job, started, "accepted", result.Reason, result, true)
	case InvalidToken:
		return true, s.finish(ctx, job, started, "invalid_endpoint", result.Reason, result, true)
	case Retry:
		delay := time.Duration(3<<(job.attempts-1)) * time.Second
		if job.attempts < maxAttempts && time.Now().Add(delay).Before(p.expires) {
			return true, s.retry(ctx, job, started, delay, result)
		}
		if result.Reason == "" {
			result.Reason = "attempts_exhausted"
		}
		return true, s.finish(ctx, job, started, "rejected", result.Reason, result, true)
	default:
		return true, s.finish(ctx, job, started, "rejected", result.Reason, result, true)
	}
}

// prepareBusiness fills a business message for the device's locale, or says
// why it should no longer be sent.
func (s *Service) prepareBusiness(ctx context.Context, p pending, message *Message) (string, error) {
	var payload []byte
	var category, kind, priority string
	var collapse sql.NullString
	var canceled bool
	err := s.db.QueryRowContext(ctx, `SELECT payload, category_key, kind, priority, collapse_key, canceled_at IS NOT NULL
		FROM notify_notifications WHERE tenant_id = ? AND id = ?`, p.tenant, p.notification).
		Scan(&payload, &category, &kind, &priority, &collapse, &canceled)
	if errors.Is(err, sql.ErrNoRows) || canceled {
		return "canceled", nil
	}
	if err != nil {
		return "", err
	}
	c, err := s.category(ctx, s.db, p.tenant, p.app, category)
	if errors.Is(err, ErrInvalid) {
		return "category_removed", nil
	}
	if err != nil {
		return "", err
	}
	if c.Disabled {
		return "category_disabled", nil
	}
	condition, args := allowed(c)
	var ok bool
	if err := s.db.QueryRowContext(ctx, `SELECT `+condition+` FROM notify_devices d WHERE d.tenant_id = ? AND d.actor_id = ?
		AND d.app_id = ? LIMIT 1`, append(args, p.tenant, p.actor, p.app)...).Scan(&ok); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if !ok {
		return "opted_out", nil
	}
	var content Content
	if err := json.Unmarshal(payload, &content); err != nil {
		return "", err
	}
	message.NotificationID, message.Category, message.High = p.notification, category, priority == "high"
	message.CollapseKey = collapse.String
	message.Title, message.Body = pick(content.Title, p.locale.String), pick(content.Body, p.locale.String)
	message.LocKey, message.LocArgs, message.Link, message.Data = content.LocKey, content.LocArgs, content.Link, content.Data
	message.Badge, message.Sound, message.Image = content.Badge, content.Sound, content.Image
	return "", nil
}

func (s *Service) attempt(ctx context.Context, q execer, job claimed, started time.Time, outcome string, result Result, reason string) error {
	var status any
	if result.Status != 0 {
		status = result.Status
	}
	_, err := q.ExecContext(ctx, `INSERT INTO notify_delivery_attempts (delivery_id, attempt, started_at, duration_ms, outcome,
		http_status, reason, replica) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE outcome = VALUES(outcome)`, job.id, job.attempts, started,
		max(0, time.Since(started).Milliseconds()), outcome, status, nullable(reason), s.replica)
	return err
}

func (s *Service) retry(ctx context.Context, job claimed, started time.Time, delay time.Duration, result Result) error {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(finish, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updated, err := tx.ExecContext(finish, `UPDATE notify_deliveries SET lease_id = NULL, reason = ?,
		available_at = UTC_TIMESTAMP(6) + INTERVAL ? MICROSECOND WHERE id = ? AND lease_id = ?`,
		nullable(result.Reason), delay.Microseconds(), job.id, job.lease)
	if err != nil {
		return err
	}
	if n, _ := updated.RowsAffected(); n == 0 {
		return nil
	}
	if err := s.attempt(finish, tx, job, started, "retry", result, result.Reason); err != nil {
		return err
	}
	return tx.Commit()
}

// finish settles a delivery under its lease; an invalid token also removes
// the device.
func (s *Service) finish(ctx context.Context, job claimed, started time.Time, state, reason string, result Result, record bool) error {
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(finish, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updated, err := tx.ExecContext(finish, `UPDATE notify_deliveries SET state = ?, reason = ?, lease_id = NULL, available_at = NULL,
		finished_at = UTC_TIMESTAMP(6) WHERE id = ? AND lease_id = ?`, state, nullable(reason), job.id, job.lease)
	if err != nil {
		return err
	}
	if n, _ := updated.RowsAffected(); n == 0 {
		return nil // the lease lapsed; whoever holds it now settles the delivery
	}
	if record {
		outcome := map[string]string{"accepted": "accepted", "invalid_endpoint": "invalid_endpoint", "skipped": "skipped"}[state]
		if outcome == "" {
			outcome = "rejected"
		}
		if err := s.attempt(finish, tx, job, started, outcome, result, reason); err != nil {
			return err
		}
	}
	if state == "invalid_endpoint" {
		// Match the queued digest, so a token rotated during the send survives.
		if err := s.remove(finish, tx, Origin{Source: "worker"}, "invalid_token", `(tenant_id, app_id, actor_id, installation_id,
			platform, device_token_hash) = (SELECT tenant_id, app_id, actor_id, installation_id, channel, endpoint_hash
			FROM notify_deliveries WHERE id = ?)`, job.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Deliver runs the delivery loop until the context ends. Every replica runs
// one; SKIP LOCKED and leases keep them from sending the same delivery twice.
func (s *Service) Deliver(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		operation, cancel := context.WithTimeout(ctx, 12*time.Second)
		found, err := s.deliverOne(operation)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("notification delivery failed", "error", err)
		}
		if found && err == nil {
			continue
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}
