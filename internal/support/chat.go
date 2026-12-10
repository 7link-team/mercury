package support

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"sevenlink.im/pkg/guid"
)

type Conversation struct {
	ID           guid.ID    `json:"id"`
	Subject      string     `json:"subject"`
	RequesterID  guid.ID    `json:"requester_id"`
	AgentID      guid.ID    `json:"agent_id"`
	LastSequence int64      `json:"last_sequence"`
	CreatedAt    time.Time  `json:"created_at"`
	ClosedAt     *time.Time `json:"closed_at,omitempty"`
	ClosedBy     guid.ID    `json:"closed_by,omitempty"`
	QueueID      guid.ID    `json:"queue_id,omitempty"`
	// CloseReason is "abandoned" when the requester left the queue; otherwise empty or "closed".
	CloseReason string `json:"close_reason,omitempty" enum:"closed,abandoned"`
	// LeftMessageAt is set when the requester left a message instead of waiting.
	LeftMessageAt *time.Time `json:"left_message_at,omitempty"`
}

type conversationJSON Conversation

// Preserve the existing empty string for a conversation without an assignee.
func (c Conversation) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		conversationJSON
		AgentID string `json:"agent_id"`
	}{conversationJSON(c), conversationAgentKey(c.AgentID)})
}

func conversationAgentKey(id guid.ID) string {
	if id.Zero() {
		return ""
	}
	return id.String()
}

type Message struct {
	ID            guid.ID     `json:"id"`
	Sequence      int64       `json:"sequence"`
	AuthorID      guid.ID     `json:"author_id"`
	Body          string      `json:"body"`
	CreatedAt     time.Time   `json:"created_at"`
	Attachment    *Attachment `json:"attachment,omitempty"`
	EmailDelivery string      `json:"email_delivery,omitempty" enum:"queued,accepted,failed"`
	// Kind is "bot" for messages the server wrote on behalf of the tenant's bot.
	// Kind is "card" for a structured card such as a product.
	Kind string `json:"kind" enum:"chat,bot,card"`
	// Bot describes a bot message; absent on chat messages.
	Bot *BotContent `json:"bot,omitempty"`
	// Card is the structured content of a card message; Body holds its plain-text form.
	Card *Card `json:"card,omitempty"`
	// created is set when this request inserted the message rather than replaying it.
	created bool
}

func (c Conversation) readableBy(caller actor) bool {
	return caller.role == "guest" && c.RequesterID == caller.id ||
		caller.role == "agent" && c.AgentID == caller.id
}

const conversationColumns = `id, subject, requester_id, agent_id, last_seq, created_at, closed_at, closed_by, queue_id, COALESCE(close_reason, ''), left_message_at`

type scanner interface{ Scan(...any) error }

func scanConversation(row scanner) (Conversation, error) {
	var c Conversation
	err := row.Scan(&c.ID, &c.Subject, &c.RequesterID, &c.AgentID, &c.LastSequence, &c.CreatedAt, &c.ClosedAt, &c.ClosedBy, &c.QueueID, &c.CloseReason, &c.LeftMessageAt)
	return c, lookupError(err)
}

func (s *Service) create(ctx context.Context, caller actor, key, subject, queueKey string, reported *ClientContext) (Conversation, error) {
	if caller.role != "guest" {
		return Conversation{}, ErrForbidden
	}
	if !singleLine(subject, 160) || !keyPattern.MatchString(key) {
		return Conversation{}, ErrInvalid
	}
	if err := reported.validate(); err != nil {
		return Conversation{}, err
	}
	queue, err := resolveQueueID(ctx, s.db, caller.tenantID, queueKey)
	if err != nil {
		if !caller.requesterQueueID.Zero() && errors.Is(err, ErrNotFound) {
			return Conversation{}, ErrForbidden
		}
		return Conversation{}, err
	}
	if !caller.requesterQueueID.Zero() {
		if !queue.Zero() && queue != caller.requesterQueueID {
			return Conversation{}, ErrForbidden
		}
		queue = caller.requesterQueueID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer tx.Rollback()
	conversation, inserted, err := s.createConversationTx(ctx, tx, caller, key, subject, queue)
	if err != nil {
		return Conversation{}, err
	}
	if inserted {
		if err := s.recordContext(ctx, tx, caller, conversation.ID, reported); err != nil {
			return Conversation{}, err
		}
		if err := s.welcome(ctx, tx, caller.tenantID, &conversation); err != nil {
			return Conversation{}, err
		}
		if err := s.notify(ctx, tx, queueChannel(caller.tenantID), actorChannel(caller.tenantID, caller.id)); err != nil {
			return Conversation{}, err
		}
	}
	return conversation, tx.Commit()
}

func (s *Service) createConversationTx(ctx context.Context, tx *sql.Tx, caller actor, key, subject string, queue guid.ID) (Conversation, bool, error) {
	if !queue.Zero() {
		if err := queueExists(ctx, tx, caller.tenantID, queue); err != nil {
			return Conversation{}, false, err
		}
	}
	policy, now, err := ticketSLAPolicy(ctx, tx, caller.tenantID, queue)
	if err != nil {
		return Conversation{}, false, err
	}
	due, err := policy.BusinessHours.deadline(now, policy.FirstResponseMinutes)
	if err != nil {
		return Conversation{}, false, err
	}
	id, err := s.nextBusinessID()
	if err != nil {
		return Conversation{}, false, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO conversations (tenant_id, id, requester_id, request_key, subject, queue_id, created_at, first_response_due_at)
		VALUES (?, ?, ?, ?, ?, NULLIF(?, 0), ?, ?)
        ON DUPLICATE KEY UPDATE id = id`, caller.tenantID, id, caller.id, key, subject, queue, now, due)
	if err != nil {
		return Conversation{}, false, err
	}
	conversation, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND requester_id = ? AND request_key = ?`, caller.tenantID, caller.id, key))
	if err != nil {
		return Conversation{}, false, err
	}
	if conversation.Subject != subject || conversation.QueueID != queue {
		return Conversation{}, false, ErrConflict
	}
	inserted, err := result.RowsAffected()
	return conversation, inserted == 1, err
}

func (s *Service) list(ctx context.Context, caller actor) ([]Conversation, error) {
	page, err := s.inbox(ctx, caller, "", "", 100)
	if err != nil {
		return nil, err
	}
	result := make([]Conversation, 0, len(page.Items))
	for _, item := range page.Items {
		result = append(result, item.Conversation)
	}
	return result, nil
}

func lockConversation(ctx context.Context, tx *sql.Tx, caller actor, id guid.ID) (Conversation, error) {
	return scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ? FOR UPDATE`, caller.tenantID, id))
}

func (s *Service) claim(ctx context.Context, caller actor, id guid.ID) (Conversation, error) {
	if caller.role != "agent" {
		return Conversation{}, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, caller.id); err != nil {
		return Conversation{}, err
	}
	conversation, err := lockConversation(ctx, tx, caller, id)
	if err != nil {
		return Conversation{}, err
	}
	if conversation.AgentID != caller.id {
		if err := queueAccess(ctx, tx, caller.tenantID, conversation.QueueID, caller.id); err != nil {
			return Conversation{}, err
		}
	}
	if conversation.ClosedAt != nil {
		return Conversation{}, ErrConflict
	}
	if conversation.AgentID == caller.id {
		return conversation, nil
	}
	if !conversation.AgentID.Zero() {
		return Conversation{}, ErrConflict
	}
	if err := availableCapacity(ctx, tx, caller.tenantID, caller.id); err != nil {
		return Conversation{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE conversations SET agent_id = ?, first_assigned_at = COALESCE(first_assigned_at, UTC_TIMESTAMP(6))
        WHERE tenant_id = ? AND id = ?`, caller.id, caller.tenantID, id)
	if err != nil {
		return Conversation{}, err
	}
	conversation.AgentID = caller.id
	if err := s.joined(ctx, tx, caller.tenantID, &conversation); err != nil {
		return Conversation{}, err
	}
	if err := s.notify(ctx, tx, queueChannel(caller.tenantID), actorChannel(caller.tenantID, conversation.RequesterID)); err != nil {
		return Conversation{}, err
	}
	if err := tx.Commit(); err != nil {
		return Conversation{}, err
	}
	conversation.AgentID = caller.id
	return conversation, nil
}

func (s *Service) send(ctx context.Context, caller actor, id guid.ID, key, text string) (Message, error) {
	if !validText(text, 4000) || !keyPattern.MatchString(key) {
		return Message{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback()
	message, err := s.appendMessage(ctx, tx, caller, id, key, text, nil, nil)
	if err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}
	s.counted(caller.tenantID, message)
	if caller.role == "guest" && message.created {
		go s.suggest(caller.tenantID, id, text, nil)
	}
	return message, nil
}

const messageColumns = `m.id, m.seq, m.author_id, m.body, m.created_at, a.file_name, a.kind, a.media_type, a.size_bytes, a.digest, COALESCE(o.state, ''), m.kind, m.bot, m.card`

const messagesWithAttachments = ` FROM messages m` + messageAttachments

const messageAttachments = ` LEFT JOIN conversation_attachments a
    ON a.tenant_id = m.tenant_id AND a.conversation_id = m.conversation_id AND a.message_seq = m.seq
	LEFT JOIN outbound_email_messages o ON o.tenant_id = m.tenant_id AND o.conversation_id = m.conversation_id AND o.message_seq = m.seq`

func scanMessage(row scanner) (Message, []byte, error) {
	var message Message
	var name, kind, mediaType sql.NullString
	var size sql.NullInt64
	var digest, bot, card []byte
	err := row.Scan(&message.ID, &message.Sequence, &message.AuthorID, &message.Body, &message.CreatedAt,
		&name, &kind, &mediaType, &size, &digest, &message.EmailDelivery, &message.Kind, &bot, &card)
	if err == nil && len(card) != 0 {
		message.Card = &Card{}
		if json.Unmarshal(card, message.Card) != nil {
			message.Card = nil
		}
	}
	if err == nil && len(bot) != 0 {
		message.Bot = &BotContent{}
		if json.Unmarshal(bot, message.Bot) != nil {
			message.Bot = nil
		}
	}
	if err == nil && name.Valid {
		message.Attachment = &Attachment{Name: name.String, Kind: kind.String, MediaType: mediaType.String, Size: int(size.Int64)}
	}
	return message, digest, err
}

func findMessageRequest(ctx context.Context, tx *sql.Tx, caller actor, id guid.ID, key, text string, attachment *stagedAttachment, card *Card) (Message, error) {
	message, digest, err := scanMessage(tx.QueryRowContext(ctx, "SELECT "+messageColumns+messagesWithAttachments+`
        WHERE m.tenant_id = ? AND m.conversation_id = ? AND m.author_id = ? AND m.request_key = ?`, caller.tenantID, id, caller.id, key))
	if err == nil {
		if message.Body != text || (attachment == nil) != (message.Attachment == nil) || !sameCard(message.Card, card) {
			return Message{}, ErrConflict
		}
		if attachment != nil && (*message.Attachment != attachment.Attachment || !bytes.Equal(digest, attachment.digest[:])) {
			return Message{}, ErrConflict
		}
	}
	return message, err
}

func (s *Service) appendMessage(ctx context.Context, tx *sql.Tx, caller actor, id guid.ID, key, text string, attachment *stagedAttachment, card *Card) (Message, error) {
	conversation, err := lockConversation(ctx, tx, caller, id)
	if err != nil {
		return Message{}, err
	}
	if !conversation.readableBy(caller) {
		return Message{}, ErrNotFound
	}
	// A closed conversation takes no new messages, but a retry of a stored one
	// still returns it. Open conversations insert first and look the request
	// up only on a duplicate key, saving a query on every send.
	if conversation.ClosedAt != nil {
		message, err := findMessageRequest(ctx, tx, caller, id, key, text, attachment, card)
		if errors.Is(err, sql.ErrNoRows) {
			return Message{}, ErrConflict
		}
		return message, err
	}
	var message Message
	var mailbox Mailbox
	if caller.role == "agent" {
		mailbox, err = s.outboundMailbox(ctx, tx, caller.tenantID, id, attachment != nil)
		if err != nil {
			return Message{}, err
		}
	}
	message.ID, err = s.nextBusinessID()
	if err != nil {
		return Message{}, err
	}
	seq := conversation.LastSequence + 1
	message.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	message.Kind = "chat"
	var cardJSON any
	if card != nil {
		encoded, err := json.Marshal(card)
		if err != nil {
			return Message{}, err
		}
		message.Kind, message.Card, cardJSON = "card", card, string(encoded)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO messages (tenant_id, conversation_id, seq, id, author_id, request_key, body, created_at, kind, card)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, caller.tenantID, id, seq, message.ID, caller.id, key, text, message.CreatedAt, message.Kind, cardJSON)
	if isDuplicateKey(err) {
		// The same request was stored before; the failed statement changed nothing.
		stored, lookupErr := findMessageRequest(ctx, tx, caller, id, key, text, attachment, card)
		if errors.Is(lookupErr, sql.ErrNoRows) {
			return Message{}, err
		}
		return stored, lookupErr
	}
	if err != nil {
		return Message{}, err
	}
	message.created = true
	if attachment != nil {
		_, err := tx.ExecContext(ctx, `UPDATE conversation_attachments SET message_seq = ? WHERE object_id = ?`, seq, attachment.objectID)
		if err != nil {
			return Message{}, err
		}
		message.Attachment = &attachment.Attachment
	}
	if mailbox.Outbound != nil {
		if err := queueEmailReply(ctx, tx, caller.tenantID, id, seq, mailbox); err != nil {
			return Message{}, err
		}
		message.EmailDelivery = "queued"
	}
	firstResponse := caller.role == "agent"
	_, err = tx.ExecContext(ctx, `UPDATE conversations SET last_seq = ?,
        first_response_seq = IF(? AND first_response_at IS NULL, ?, first_response_seq),
        first_response_at = IF(? AND first_response_at IS NULL, ?, first_response_at)
        WHERE tenant_id = ? AND id = ?`, seq, firstResponse, seq, firstResponse, message.CreatedAt, caller.tenantID, id)
	if err != nil {
		return Message{}, err
	}
	channels := []string{actorChannel(caller.tenantID, conversation.RequesterID)}
	if !conversation.AgentID.Zero() {
		channels = append(channels, actorChannel(caller.tenantID, conversation.AgentID))
	} else {
		channels = append(channels, queueChannel(caller.tenantID))
	}
	if err := s.notify(ctx, tx, channels...); err != nil {
		return Message{}, err
	}
	if err := s.queueMessagePush(ctx, tx, caller, conversation, seq); err != nil {
		return Message{}, err
	}
	message.Sequence, message.AuthorID, message.Body = seq, caller.id, text
	return message, nil
}

// history lists up to limit messages after a sequence, oldest first. With
// before (non-zero) they are the latest ones before it instead: a client opens
// a conversation at its newest page and walks back from the oldest message it
// has. Both read a range of the messages primary key.
func (s *Service) history(ctx context.Context, caller actor, id guid.ID, after, before int64, limit int) ([]Message, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	conversation, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ?`, caller.tenantID, id))
	if err != nil {
		return nil, err
	}
	if !conversation.readableBy(caller) {
		return nil, ErrNotFound
	}
	order, bound := "", ""
	args := []any{caller.tenantID, id, after}
	if before > 0 {
		order, bound = " DESC", " AND m.seq < ?"
		args = append(args, before)
	}
	// The page is a range of the primary key read in order. Left to itself,
	// MySQL may prefer the shorter message_request index on the same
	// conversation and sort the whole conversation for every page.
	rows, err := tx.QueryContext(ctx, "SELECT "+messageColumns+" FROM messages m FORCE INDEX (PRIMARY)"+messageAttachments+`
        WHERE m.tenant_id = ? AND m.conversation_id = ? AND m.seq > ?`+bound+` ORDER BY m.seq`+order+` LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]Message, 0)
	for rows.Next() {
		message, _, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if before > 0 {
		slices.Reverse(messages)
	}
	// A closed conversation without rows past the cursor may be archived;
	// hot conversations never pay for this lookup.
	if len(messages) == 0 && conversation.ClosedAt != nil && after < conversation.LastSequence && (before == 0 || before > after+1) {
		object, err := s.archived(ctx, caller.tenantID, id)
		if err != nil || object == nil {
			return messages, err
		}
		return object.history(after, before, limit), nil
	}
	return messages, nil
}

func (s *Service) resolveConversationID(ctx context.Context, tenant guid.ID, key string) (guid.ID, error) {
	id, err := guid.Parse(key)
	if err == nil && !id.Zero() && id.String() == key {
		return id, nil
	}
	return 0, ErrNotFound
}
