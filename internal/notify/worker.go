package notify

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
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
	push     bool
}

func (s *Service) claim(ctx context.Context) (claimed, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return claimed{}, err
	}
	defer tx.Rollback()
	var job claimed
	err = tx.QueryRowContext(ctx, `SELECT id, attempts, channel IN ('apns', 'pushkit', 'fcm') FROM notify_deliveries
		WHERE available_at <= UTC_TIMESTAMP(6) ORDER BY available_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&job.id, &job.attempts, &job.push)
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
	endpoint, provider                              sql.NullString
	zone                                            sql.NullString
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
	var sequence, actor sql.NullInt64
	var app sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT j.tenant_id, j.actor_id, j.channel, j.app_id, j.notification_id, j.conversation_id,
		j.message_seq, j.call_id, j.expires_at, COALESCE(d.device_token, j.endpoint), COALESCE(d.locale, j.locale), a.enabled,
		j.endpoint, j.provider, d.time_zone
		FROM notify_deliveries j
		LEFT JOIN notify_devices d ON d.tenant_id = j.tenant_id AND d.app_id = j.app_id AND d.actor_id = j.actor_id
			AND d.installation_id = j.installation_id AND d.platform = j.channel AND d.device_token_hash = j.endpoint_hash
			AND d.expires_at > UTC_TIMESTAMP(6)
		LEFT JOIN actors a ON a.tenant_id = j.tenant_id AND a.id = j.actor_id
		WHERE j.id = ? AND j.lease_id = ?`, job.id, job.lease).
		Scan(&p.tenant, &actor, &p.channel, &app, &notification, &conversation, &sequence, &call, &p.expires, &p.token, &p.locale,
			&p.enabled, &p.endpoint, &p.provider, &p.zone)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil // another replica took over the lease
	}
	if err != nil {
		return true, err
	}
	p.notification, p.conversation, p.call, p.sequence = guid.ID(notification.Int64), guid.ID(conversation.Int64), guid.ID(call.Int64), sequence.Int64
	p.actor, p.app = guid.ID(actor.Int64), app.String
	if p.channel == "sms" || p.channel == "email" || p.channel == "whatsapp" {
		return true, s.deliverText(ctx, job, p, started)
	}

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
	if message.Marketing {
		if handled, err := s.quiet(ctx, job, p, started); handled || err != nil {
			return true, err
		}
	}
	provider := s.current().apps[p.app].provider(p.channel)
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
		return true, s.settle(ctx, job, started, p.expires, result)
	default:
		return true, s.settle(ctx, job, started, p.expires, result)
	}
}

// settle records a provider's verdict: finished, or retried with backoff
// while attempts and time remain.
func (s *Service) settle(ctx context.Context, job claimed, started, expires time.Time, result Result) error {
	switch result.Outcome {
	case Accepted:
		return s.finish(ctx, job, started, "accepted", result.Reason, result, true)
	case InvalidToken:
		return s.finish(ctx, job, started, "invalid_endpoint", result.Reason, result, true)
	case Retry:
		delay := time.Duration(3<<(job.attempts-1)) * time.Second
		if job.attempts < maxAttempts && time.Now().Add(delay).Before(expires) {
			return s.retry(ctx, job, started, delay, result)
		}
		if result.Reason == "" {
			result.Reason = "attempts_exhausted"
		}
	}
	return s.finish(ctx, job, started, "rejected", result.Reason, result, true)
}

// quiet holds a marketing delivery until the person's quiet hours end, or
// skips it when they last past its expiry. The held attempt does not count.
func (s *Service) quiet(ctx context.Context, job claimed, p pending, now time.Time) (bool, error) {
	policy, err := s.PolicyFor(ctx, s.db, p.tenant)
	if err != nil {
		return false, err
	}
	until, inside := policy.quietUntil(now, p.zone.String)
	if !inside {
		return false, nil
	}
	if !until.Before(p.expires) {
		return true, s.finish(ctx, job, now, "skipped", "quiet_hours", Result{}, true)
	}
	_, err = s.db.ExecContext(ctx, `UPDATE notify_deliveries SET lease_id = NULL, attempts = attempts - 1, available_at = ?,
		reason = 'quiet_hours' WHERE id = ? AND lease_id = ?`, until, job.id, job.lease)
	return true, err
}

// stored loads a business notification for sending or fan-out.
func (s *Service) stored(ctx context.Context, q execer, tenant, id guid.ID, lock bool) (*notification, []Target, bool, error) {
	var n notification
	var channels string
	var fallback sql.NullString
	var body, targets []byte
	var categoryKey string
	var canceled bool
	query := `SELECT app_id, category_key, channels, fallback, payload, targets, expires_at, canceled_at IS NOT NULL
		FROM notify_notifications WHERE tenant_id = ? AND id = ?`
	if lock {
		query += " FOR UPDATE"
	}
	err := q.QueryRowContext(ctx, query, tenant, id).Scan(&n.app, &categoryKey, &channels, &fallback, &body, &targets, &n.expires, &canceled)
	if err != nil {
		return nil, nil, false, err
	}
	n.tenant, n.id = tenant, id
	n.channels = strings.Split(channels, ",")
	if fallback.String != "" {
		n.fallback = strings.Split(fallback.String, ",")
	}
	if err := json.Unmarshal(body, &n.payload); err != nil {
		return nil, nil, false, err
	}
	var list []Target
	if len(targets) > 0 {
		if err := json.Unmarshal(targets, &list); err != nil {
			return nil, nil, false, err
		}
	}
	n.category.Key = categoryKey
	c, err := s.category(ctx, q, tenant, n.app, categoryKey)
	switch {
	case errors.Is(err, ErrInvalid):
		n.category.Disabled = true
	case err != nil:
		return nil, nil, false, err
	default:
		n.category = c
	}
	return &n, list, canceled, nil
}

// deliverText sends one SMS, email or WhatsApp message.
func (s *Service) deliverText(ctx context.Context, job claimed, p pending, started time.Time) error {
	skip := func(reason string) error { return s.finish(ctx, job, started, "skipped", reason, Result{}, true) }
	if !started.Before(p.expires) {
		return s.finish(ctx, job, started, "expired", "expired", Result{}, false)
	}
	if !p.actor.Zero() && (!p.enabled.Valid || !p.enabled.Bool) {
		return skip("actor_disabled")
	}
	n, _, canceled, err := s.stored(ctx, s.db, p.tenant, p.notification, false)
	if errors.Is(err, sql.ErrNoRows) || canceled {
		return s.finish(ctx, job, started, "canceled", "canceled", Result{}, false)
	}
	if err != nil {
		return err
	}
	if n.category.Disabled {
		return skip("category_disabled")
	}
	if !p.actor.Zero() {
		ok, err := s.permits(ctx, s.db, n.category, p.channel, p.tenant, p.actor, n.app)
		if err != nil {
			return err
		}
		if !ok {
			return skip("opted_out")
		}
	}
	if n.category.Kind == "marketing" {
		if handled, err := s.quiet(ctx, job, p, started); handled || err != nil {
			return err
		}
	}
	address := p.endpoint.String
	condition, args := suppressedSQL("?", p.channel, n.category.Kind)
	var suppressed bool
	if err := s.db.QueryRowContext(ctx, `SELECT `+condition, append([]any{p.tenant}, append(args, addressHash(address))...)...).
		Scan(&suppressed); err != nil {
		return err
	}
	if suppressed {
		return skip("suppressed")
	}
	r, ok, err := s.render(ctx, s.db, p.tenant, n.payload, p.channel, p.locale.String)
	if err != nil {
		return err
	}
	if !ok {
		return s.finish(ctx, job, started, "rejected", "template_missing", Result{}, true)
	}
	envelope := Envelope{Delivery: job.id, To: address, Locale: p.locale.String, Subject: r.Subject, Text: r.Text, HTML: r.HTML,
		Params: r.Params, Order: r.Order}
	var sender Sender
	active := s.current()
	switch p.channel {
	case "sms":
		if provider, ok := active.sms[p.provider.String]; ok {
			sender, envelope.Template = provider.sender, r.Refs[p.provider.String]
		}
	case "whatsapp":
		if active.whatsapp != nil {
			sender, envelope.Template = active.whatsapp, r.Refs["whatsapp"]
		}
		if r.Locale != "" && r.Locale != "*" {
			envelope.Locale = r.Locale
		}
	case "email":
		if active.email != nil {
			sender = active.email
		}
		if envelope.Subject == "" {
			envelope.Subject = pick(n.category.Names, p.locale.String)
		}
		if n.category.Kind == "marketing" && !p.actor.Zero() {
			envelope.Unsubscribe = s.unsubscribeURL(p.tenant, p.actor, n.app, n.category.Key)
			envelope.Text += "\n\n" + envelope.Unsubscribe
		}
	}
	if sender == nil || job.attempts > maxAttempts {
		reason := "channel_unconfigured"
		if sender != nil {
			reason = "attempts_exhausted"
		}
		return s.finish(ctx, job, started, "rejected", reason, Result{}, true)
	}
	return s.settle(ctx, job, started, p.expires, sender.Send(ctx, envelope))
}

// prepareBusiness fills a business message for the device's locale, or says
// why it should no longer be sent.
func (s *Service) prepareBusiness(ctx context.Context, p pending, message *Message) (string, error) {
	var raw []byte
	var category, kind, priority string
	var collapse sql.NullString
	var canceled bool
	err := s.db.QueryRowContext(ctx, `SELECT payload, category_key, kind, priority, collapse_key, canceled_at IS NOT NULL
		FROM notify_notifications WHERE tenant_id = ? AND id = ?`, p.tenant, p.notification).
		Scan(&raw, &category, &kind, &priority, &collapse, &canceled)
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
	condition, args := devicesAllowed(c)
	var ok bool
	if err := s.db.QueryRowContext(ctx, `SELECT `+condition+` FROM notify_devices d WHERE d.tenant_id = ? AND d.actor_id = ?
		AND d.app_id = ? LIMIT 1`, append(args, p.tenant, p.actor, p.app)...).Scan(&ok); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if !ok {
		return "opted_out", nil
	}
	var stored payload
	if err := json.Unmarshal(raw, &stored); err != nil {
		return "", err
	}
	content := stored.Content
	title, body := pick(content.Title, p.locale.String), pick(content.Body, p.locale.String)
	if stored.Template != "" {
		r, ok, err := s.render(ctx, s.db, p.tenant, stored, "push", p.locale.String)
		if err != nil {
			return "", err
		}
		if !ok {
			return "template_missing", nil
		}
		title, body = r.Subject, r.Text
	}
	message.NotificationID, message.Category, message.High = p.notification, category, priority == "high"
	message.Marketing = kind == "marketing"
	message.CollapseKey = collapse.String
	message.Title, message.Body = title, body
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
	var segments any
	if result.Segments > 0 {
		segments = min(result.Segments, 255)
	}
	updated, err := tx.ExecContext(finish, `UPDATE notify_deliveries SET state = ?, reason = ?, lease_id = NULL, available_at = NULL,
		finished_at = UTC_TIMESTAMP(6), endpoint = NULL, provider_message_id = ?, segments = ? WHERE id = ? AND lease_id = ?`,
		state, nullable(reason), nullable(result.MessageID), segments, job.id, job.lease)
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
	if err := s.settled(finish, tx, job.id, state, result.Segments); err != nil {
		return err
	}
	if state == "invalid_endpoint" && job.push {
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
		fanned, err := s.fanOutDue(operation)
		if err != nil && ctx.Err() == nil {
			logger.Warn("notification fan-out failed", "error", err)
		}
		found, err := s.deliverOne(operation)
		found = found || fanned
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
