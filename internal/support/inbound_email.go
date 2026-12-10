package support

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/pkg/guid"
)

var ErrEmailReplyUnavailable = errors.New("outbound email unavailable")

type Mailbox struct {
	ID       string        `json:"id"`
	Tenant   string        `json:"tenant"`
	QueueID  string        `json:"queue_id"`
	Token    string        `json:"token"`
	Outbound *EmailGateway `json:"outbound,omitempty"`
}

func (s *Service) ConfigureInboundEmail(source io.Reader) error {
	decoder := json.NewDecoder(io.LimitReader(source, 1024*1024))
	decoder.DisallowUnknownFields()
	var entries []Mailbox
	if err := decoder.Decode(&entries); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("expected a single mailbox configuration document")
	}
	mailboxes := make(map[string]Mailbox, len(entries))
	for _, entry := range entries {
		if !slugPattern.MatchString(entry.ID) || !slugPattern.MatchString(entry.Tenant) ||
			(entry.QueueID != "" && !keyPattern.MatchString(entry.QueueID)) || len(entry.Token) < 32 ||
			len(entry.Token) > 256 || strings.TrimSpace(entry.Token) != entry.Token || (entry.Outbound != nil && !entry.Outbound.valid()) {
			return fmt.Errorf("invalid inbound mailbox configuration")
		}
		if _, exists := mailboxes[entry.ID]; exists {
			return errors.New("duplicate inbound mailbox")
		}
		mailboxes[entry.ID] = entry
	}
	s.mailboxes = mailboxes
	return nil
}

type InboundEmail struct {
	Sender    string `json:"sender" maxLength:"254"`
	MessageID string `json:"message_id" maxLength:"255"`
	InReplyTo string `json:"in_reply_to,omitempty" maxLength:"255"`
	Subject   string `json:"subject" maxLength:"160"`
	Text      string `json:"text" maxLength:"4000"`
}

type InboundEmailResult struct {
	ConversationID guid.ID `json:"conversation_id"`
	Sequence       int64   `json:"sequence"`
}

func registerInboundEmail(api huma.API, s *Service) {
	if len(s.mailboxes) == 0 {
		return
	}
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: "/v1/mail/inbound/{mailbox}",
		OperationID: "receiveInboundEmail", MaxBodyBytes: 32 * 1024, Errors: []int{400, 401, 404, 409, 500}},
		func(ctx context.Context, in *struct {
			Mailbox string `path:"mailbox" maxLength:"63"`
			Token   string `header:"X-IM-Mail-Token" maxLength:"256"`
			Body    InboundEmail
		}) (*response[InboundEmailResult], error) {
			mailbox, ok := s.mailboxes[in.Mailbox]
			expected, actual := sha256.Sum256([]byte(mailbox.Token)), sha256.Sum256([]byte(in.Token))
			if !ok || subtle.ConstantTimeCompare(expected[:], actual[:]) != 1 {
				return nil, httpError(ErrUnauthorized)
			}
			return respond(s.receiveEmail(ctx, mailbox, in.Body))
		})
}

func normalizeInboundEmail(value InboundEmail) (InboundEmail, error) {
	address, err := mail.ParseAddress(value.Sender)
	if err != nil || address.Address != value.Sender || address.Name != "" {
		return InboundEmail{}, ErrInvalid
	}
	local, domain, ok := strings.Cut(address.Address, "@")
	if !ok || local == "" || domain == "" {
		return InboundEmail{}, ErrInvalid
	}
	value.Sender = local + "@" + strings.ToLower(domain)
	value.Subject, value.Text = strings.TrimSpace(value.Subject), strings.TrimSpace(value.Text)
	if !validText(value.Subject, 160) || !validText(value.Text, 4000) ||
		!validEmailMessageID(value.MessageID) || (value.InReplyTo != "" && !validEmailMessageID(value.InReplyTo)) {
		return InboundEmail{}, ErrInvalid
	}
	return value, nil
}

func validEmailMessageID(value string) bool {
	return len(value) >= 3 && len(value) <= 255 && !strings.ContainsFunc(value, func(r rune) bool {
		return r <= 32 || r >= 127
	})
}

func (s *Service) receiveEmail(ctx context.Context, mailbox Mailbox, input InboundEmail) (InboundEmailResult, error) {
	email, err := normalizeInboundEmail(input)
	if err != nil {
		return InboundEmailResult{}, err
	}
	payload, err := json.Marshal(email)
	if err != nil {
		return InboundEmailResult{}, err
	}
	digest := sha256.Sum256(payload)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return InboundEmailResult{}, err
	}
	defer tx.Rollback()

	// Serialize inbound deduplication and thread creation across replicas in this tenant.
	sender := actor{role: "guest"}
	if err := tx.QueryRowContext(ctx, "SELECT id FROM tenants WHERE slug = ? FOR UPDATE", mailbox.Tenant).
		Scan(&sender.tenantID); err != nil {
		return InboundEmailResult{}, lookupError(err)
	}
	var result InboundEmailResult
	var prior []byte
	err = tx.QueryRowContext(ctx, `SELECT conversation_id, message_seq, payload_hash
        FROM inbound_email_messages WHERE tenant_id = ? AND mailbox = ? AND message_id = ?`,
		sender.tenantID, mailbox.ID, email.MessageID).Scan(&result.ConversationID, &result.Sequence, &prior)
	if err == nil {
		if !bytes.Equal(prior, digest[:]) {
			return InboundEmailResult{}, ErrConflict
		}
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return InboundEmailResult{}, err
	}

	if email.InReplyTo != "" {
		err = tx.QueryRowContext(ctx, `SELECT c.id, c.requester_id FROM email_conversations e
            JOIN conversations c ON c.tenant_id = e.tenant_id AND c.id = e.conversation_id
            WHERE e.tenant_id = ? AND e.mailbox = ? AND e.sender = ? AND c.closed_at IS NULL AND
            (EXISTS (SELECT 1 FROM inbound_email_messages m WHERE m.tenant_id = e.tenant_id AND m.mailbox = e.mailbox
                AND m.conversation_id = e.conversation_id AND m.message_id = ?)
             OR EXISTS (SELECT 1 FROM outbound_email_messages m WHERE m.tenant_id = e.tenant_id AND m.mailbox = e.mailbox
                AND m.conversation_id = e.conversation_id AND m.message_id = ?))
            FOR UPDATE OF c`, sender.tenantID, mailbox.ID, email.Sender, email.InReplyTo, email.InReplyTo).Scan(&result.ConversationID, &sender.id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return InboundEmailResult{}, err
		}
	}
	key := rand.Text()
	if result.ConversationID.Zero() {
		sender.id, err = s.nextBusinessID()
		if err != nil {
			return InboundEmailResult{}, err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO actors (tenant_id, id, role) VALUES (?, ?, 'guest')", sender.tenantID, sender.id); err != nil {
			return InboundEmailResult{}, err
		}
		queue, err := resolveQueueID(ctx, tx, sender.tenantID, mailbox.QueueID)
		if err != nil {
			return InboundEmailResult{}, err
		}
		room, _, err := s.createConversationTx(ctx, tx, sender, key, email.Subject, queue)
		if err != nil {
			return InboundEmailResult{}, err
		}
		result.ConversationID = room.ID
		if _, err := tx.ExecContext(ctx, `INSERT INTO email_conversations (tenant_id, conversation_id, mailbox, sender)
            VALUES (?, ?, ?, ?)`, sender.tenantID, room.ID, mailbox.ID, email.Sender); err != nil {
			return InboundEmailResult{}, err
		}
	}

	message, err := s.appendMessage(ctx, tx, sender, result.ConversationID, key, email.Text, nil, nil)
	if err != nil {
		return InboundEmailResult{}, err
	}
	result.Sequence = message.Sequence
	if _, err := tx.ExecContext(ctx, `INSERT INTO inbound_email_messages (tenant_id, mailbox, message_id, conversation_id, message_seq, payload_hash)
        VALUES (?, ?, ?, ?, ?, ?)`, sender.tenantID, mailbox.ID, email.MessageID, result.ConversationID, result.Sequence, digest[:]); err != nil {
		return InboundEmailResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return InboundEmailResult{}, err
	}
	s.counted(sender.tenantID, message)
	return result, nil
}
