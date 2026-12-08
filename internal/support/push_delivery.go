package support

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"sevenlink.im/pkg/guid"
)

type PushNotification struct {
	ConversationID guid.ID
	Sequence       int64
	CallID         guid.ID
	ExpiresAt      time.Time
}

type PushResult int

const (
	PushAccepted PushResult = iota
	PushRetry
	PushRejected
	PushInvalidToken
)

type PushProvider interface {
	Send(context.Context, string, PushNotification) PushResult
}

func (s *Service) ConfigurePush(apns, fcm PushProvider) {
	s.push = map[string]PushProvider{"apns": apns, "fcm": fcm}
}

func (s *Service) queueMessagePush(ctx context.Context, tx *sql.Tx, a actor, room Conversation, seq int64) error {
	if s.push["apns"] == nil && s.push["fcm"] == nil {
		return nil
	}
	recipient := room.RequesterID
	if a.role == "guest" {
		recipient = room.AgentID
	}
	if recipient.Zero() {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO push_outbox
        (tenant_id, conversation_id, message_seq, session_hash, installation_id, platform, device_token_hash, expires_at)
        SELECT s.tenant_id, ?, ?, d.session_hash, d.installation_id, d.platform, d.device_token_hash,
            LEAST(s.expires_at, UTC_TIMESTAMP(6) + INTERVAL 15 MINUTE)
        FROM chat_sessions s JOIN push_devices d ON d.session_hash = s.token_hash
        WHERE s.tenant_id = ? AND s.actor_id = ? AND s.expires_at > UTC_TIMESTAMP()
        AND ((? AND d.platform = 'apns') OR (? AND d.platform = 'fcm'))`,
		room.ID, seq, a.tenantID, recipient, s.push["apns"] != nil, s.push["fcm"] != nil)
	return err
}

type queuedPush struct {
	id       int64
	attempts int
	lease    string
}

func (s *Service) claimPush(ctx context.Context) (queuedPush, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return queuedPush{}, err
	}
	defer tx.Rollback()
	var job queuedPush
	err = tx.QueryRowContext(ctx, `SELECT id, attempts FROM push_outbox WHERE available_at <= UTC_TIMESTAMP(6)
        ORDER BY available_at, id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&job.id, &job.attempts)
	if err != nil {
		return queuedPush{}, err
	}
	job.lease = rand.Text()
	_, err = tx.ExecContext(ctx, `UPDATE push_outbox SET lease_id = ?, attempts = attempts + 1,
        available_at = UTC_TIMESTAMP(6) + INTERVAL 45 SECOND WHERE id = ?`, job.lease, job.id)
	if err != nil {
		return queuedPush{}, err
	}
	return job, tx.Commit()
}

func (s *Service) deliverPush(ctx context.Context) (bool, error) {
	job, err := s.claimPush(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var token, platform string
	var notice PushNotification
	err = s.db.QueryRowContext(ctx, `SELECT d.device_token, j.platform, j.conversation_id, COALESCE(j.message_seq, 0), j.call_id, j.expires_at
        FROM push_outbox j JOIN push_devices d ON d.session_hash = j.session_hash AND d.installation_id = j.installation_id
            AND d.platform = j.platform AND d.device_token_hash = j.device_token_hash
        JOIN chat_sessions s ON s.token_hash = d.session_hash AND s.tenant_id = j.tenant_id
        JOIN actors a ON a.tenant_id = s.tenant_id AND a.id = s.actor_id
        JOIN conversations c ON c.tenant_id = j.tenant_id AND c.id = j.conversation_id
        LEFT JOIN calls ca ON ca.tenant_id = j.tenant_id AND ca.id = j.call_id AND ca.conversation_id = j.conversation_id
        LEFT JOIN chat_sessions origin ON origin.token_hash = ca.caller_session_hash AND origin.tenant_id = j.tenant_id
        LEFT JOIN conversation_reads r ON r.tenant_id = j.tenant_id AND r.conversation_id = j.conversation_id AND r.actor_id = a.id
        WHERE j.id = ? AND j.lease_id = ? AND j.expires_at > UTC_TIMESTAMP(6)
        AND a.enabled AND s.expires_at > UTC_TIMESTAMP()
        AND (c.requester_id = a.id OR c.agent_id = a.id)
        AND ((j.call_id IS NULL AND j.message_seq > COALESCE(r.last_read_seq, 0))
          OR (ca.state = 'ringing' AND ca.deadline > UTC_TIMESTAMP(6) AND ca.callee_id = a.id
          AND origin.expires_at > UTC_TIMESTAMP() AND c.closed_at IS NULL))`, job.id, job.lease).
		Scan(&token, &platform, &notice.ConversationID, &notice.Sequence, &notice.CallID, &notice.ExpiresAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return true, err
	}
	result := PushRejected
	if provider := s.push[platform]; err == nil && provider != nil && job.attempts < 6 {
		result = provider.Send(ctx, token, notice)
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if result == PushRetry && job.attempts < 5 {
		_, err = s.db.ExecContext(finish, `UPDATE push_outbox SET lease_id = NULL,
            available_at = TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP(6)) WHERE id = ? AND lease_id = ?`,
			3<<job.attempts, job.id, job.lease)
		return true, err
	}
	if result == PushInvalidToken {
		// Match the queued digest so a token rotation during delivery survives.
		_, err = s.db.ExecContext(finish, `DELETE d FROM push_devices d JOIN push_outbox j
            ON j.session_hash = d.session_hash AND j.installation_id = d.installation_id
            AND j.platform = d.platform AND j.device_token_hash = d.device_token_hash
            WHERE j.id = ? AND j.lease_id = ?`, job.id, job.lease)
		if err != nil {
			return true, err
		}
	}
	_, err = s.db.ExecContext(finish, "DELETE FROM push_outbox WHERE id = ? AND lease_id = ?", job.id, job.lease)
	return true, err
}

func (s *Service) DeliverPush(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		operation, cancel := context.WithTimeout(ctx, 12*time.Second)
		found, err := s.deliverPush(operation)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warn("push outbox processing failed", "error", err)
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
