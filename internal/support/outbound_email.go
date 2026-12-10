package support

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"sevenlink.im/pkg/guid"
)

type EmailGateway struct {
	URL             string `json:"url"`
	Token           string `json:"token"`
	MessageIDDomain string `json:"message_id_domain"`
}

func (g EmailGateway) valid() bool {
	endpoint, err := url.Parse(g.URL)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.Fragment != "" {
		return false
	}
	host := endpoint.Hostname()
	local := host == "127.0.0.1" || host == "::1" || host == "localhost"
	if endpoint.Scheme != "https" && !(local && endpoint.Scheme == "http") {
		return false
	}
	domain := strings.Split(g.MessageIDDomain, ".")
	if len(g.Token) < 32 || len(g.Token) > 256 || strings.ContainsAny(g.Token, "\r\n") ||
		len(g.MessageIDDomain) > 210 || len(domain) < 2 {
		return false
	}
	for _, label := range domain {
		if len(label) > 63 || !slugPattern.MatchString(label) || strings.HasSuffix(label, "-") {
			return false
		}
	}
	return true
}

type outboundEmail struct {
	Mailbox   string `json:"mailbox"`
	To        string `json:"to"`
	Subject   string `json:"subject"`
	Text      string `json:"text"`
	MessageID string `json:"message_id"`
	InReplyTo string `json:"in_reply_to"`
}

func (s *Service) outboundMailbox(ctx context.Context, tx *sql.Tx, tenant guid.ID, conversation guid.ID, attachment bool) (Mailbox, error) {
	var mailboxID, tenantSlug string
	err := tx.QueryRowContext(ctx, "SELECT e.mailbox, t.slug FROM email_conversations e JOIN tenants t ON t.id = e.tenant_id WHERE e.tenant_id = ? AND e.conversation_id = ?", tenant, conversation).Scan(&mailboxID, &tenantSlug)
	if errors.Is(err, sql.ErrNoRows) {
		return Mailbox{}, nil
	}
	if err != nil {
		return Mailbox{}, err
	}
	mailbox := s.mailboxes[mailboxID]
	if mailbox.Outbound == nil || mailbox.Tenant != tenantSlug || attachment {
		return Mailbox{}, ErrEmailReplyUnavailable
	}
	return mailbox, nil
}

func queueEmailReply(ctx context.Context, tx *sql.Tx, tenant guid.ID, conversation guid.ID, seq int64, mailbox Mailbox) error {
	id := "<" + strings.ToLower(rand.Text()) + "@" + mailbox.Outbound.MessageIDDomain + ">"
	result, err := tx.ExecContext(ctx, `INSERT INTO outbound_email_messages
        (tenant_id, conversation_id, message_seq, mailbox, message_id, in_reply_to)
        SELECT tenant_id, conversation_id, ?, mailbox, ?, message_id FROM inbound_email_messages
        WHERE tenant_id = ? AND conversation_id = ? AND mailbox = ? ORDER BY message_seq DESC LIMIT 1`,
		seq, id, tenant, conversation, mailbox.ID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err == nil && rows != 1 {
		return ErrEmailReplyUnavailable
	}
	return err
}

const mailAttemptLimit = 8

func (s *Service) DeliverEmail(ctx context.Context, logger *slog.Logger) {
	client := &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for ctx.Err() == nil {
		found, err := s.deliverOneEmail(ctx, client)
		if err != nil && ctx.Err() == nil {
			logger.Warn("outbound email processing failed", "error", err)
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

func (s *Service) deliverOneEmail(ctx context.Context, client *http.Client) (bool, error) {
	scanCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(scanCtx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var email outboundEmail
	var tenant guid.ID
	var tenantSlug string
	var conversation guid.ID
	var sequence int64
	var attempts int
	err = tx.QueryRowContext(scanCtx, `SELECT o.tenant_id, o.conversation_id, o.message_seq, o.mailbox,
        o.message_id, o.in_reply_to, o.attempts, e.sender, c.subject, m.body, t.slug
        FROM outbound_email_messages o JOIN tenants t ON t.id = o.tenant_id
        JOIN email_conversations e ON e.tenant_id = o.tenant_id AND e.conversation_id = o.conversation_id
        JOIN conversations c ON c.tenant_id = o.tenant_id AND c.id = o.conversation_id
        JOIN messages m ON m.tenant_id = o.tenant_id AND m.conversation_id = o.conversation_id AND m.seq = o.message_seq
        WHERE o.state = 'queued' AND o.available_at <= UTC_TIMESTAMP(6)
		AND NOT EXISTS (SELECT 1 FROM outbound_email_messages earlier WHERE earlier.tenant_id = o.tenant_id
		AND earlier.conversation_id = o.conversation_id AND earlier.message_seq < o.message_seq AND earlier.state = 'queued')
        ORDER BY o.available_at, o.tenant_id, o.conversation_id, o.message_seq LIMIT 1 FOR UPDATE OF o SKIP LOCKED`).Scan(
		&tenant, &conversation, &sequence, &email.Mailbox, &email.MessageID, &email.InReplyTo, &attempts, &email.To, &email.Subject, &email.Text, &tenantSlug)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Subjects from before line breaks were refused must not reach a mail header.
	email.Subject = strings.Map(func(r rune) rune {
		if unsafeRune(r) {
			return ' '
		}
		return r
	}, email.Subject)
	lease := rand.Text()
	if _, err = tx.ExecContext(scanCtx, `UPDATE outbound_email_messages SET attempts = attempts + 1, lease_id = ?,
        available_at = UTC_TIMESTAMP(6) + INTERVAL 45 SECOND
        WHERE tenant_id = ? AND conversation_id = ? AND message_seq = ?`, lease, tenant, conversation, sequence); err != nil {
		return true, err
	}
	if err := tx.Commit(); err != nil {
		return true, err
	}

	state, delay := "failed", 0
	mailbox := s.mailboxes[email.Mailbox]
	gateway := mailbox.Outbound
	if gateway != nil && mailbox.Tenant == tenantSlug && attempts < mailAttemptLimit {
		status, err := gateway.send(ctx, client, email)
		if err == nil && status >= 200 && status < 300 {
			state = "accepted"
		} else if attempts+1 < mailAttemptLimit && (err != nil || status == 408 || status == 429 || status >= 500) {
			state, delay = "queued", 5<<attempts
		}
	}
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	_, err = s.db.ExecContext(finish, `UPDATE outbound_email_messages SET state = ?, lease_id = NULL,
        available_at = TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP(6))
        WHERE tenant_id = ? AND conversation_id = ? AND message_seq = ? AND lease_id = ?`,
		state, delay, tenant, conversation, sequence, lease)
	return true, err
}

func (g EmailGateway) send(ctx context.Context, client *http.Client, email outboundEmail) (int, error) {
	raw, err := json.Marshal(email)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, g.URL, bytes.NewReader(raw))
	if err != nil {
		return 0, fmt.Errorf("create outbound mail request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+g.Token)
	request.Header.Set("Idempotency-Key", email.MessageID)
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	response.Body.Close()
	return response.StatusCode, nil
}
