package support

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/mail"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"sevenlink.im/pkg/guid"
)

// QueueDefaults are the platform defaults for queue policies. A minute value
// of 0 turns that feature off.
type QueueDefaults struct {
	AbandonMinutes int
	MessageMinutes int
	Bot            bool
	// Replies are the system-wide wording; empty languages use the built-in text.
	Replies Replies
}

// replyLocales are the languages automatic replies are written in.
var replyLocales = []string{"zh-CN", "en-US", "ms-MY"}

// ReplyText is one automatic reply in each language. An empty language uses
// the next level: queue, organization default, system default, built-in text.
type ReplyText struct {
	ZhCN string `json:"zh-CN,omitempty" maxLength:"500" required:"false"`
	EnUS string `json:"en-US,omitempty" maxLength:"500" required:"false"`
	MsMY string `json:"ms-MY,omitempty" maxLength:"500" required:"false"`
}

// Get returns the text for a language from replyLocales.
func (t ReplyText) Get(locale string) string {
	switch locale {
	case "zh-CN":
		return t.ZhCN
	case "ms-MY":
		return t.MsMY
	}
	return t.EnUS
}

// Set stores the text for a language from replyLocales.
func (t *ReplyText) Set(locale, value string) {
	switch locale {
	case "zh-CN":
		t.ZhCN = value
	case "ms-MY":
		t.MsMY = value
	default:
		t.EnUS = value
	}
}

// Replies are the automatic replies an organization or the system words itself.
// Welcome greets a new waiting conversation; Offline is added to it when no
// agent is available. Other bot notes keep the built-in text.
type Replies struct {
	Welcome ReplyText `json:"welcome" required:"false"`
	Offline ReplyText `json:"offline" required:"false"`
}

func (r *Replies) texts() []*ReplyText { return []*ReplyText{&r.Welcome, &r.Offline} }

// Empty reports whether no language of any reply is set.
func (r Replies) Empty() bool {
	for _, text := range r.texts() {
		if *text != (ReplyText{}) {
			return false
		}
	}
	return true
}

// Normalize trims every text and reports whether all are valid: at most 500
// characters, line breaks allowed, no other control or text-direction characters.
func (r *Replies) Normalize() bool {
	for _, text := range r.texts() {
		for _, locale := range replyLocales {
			value := strings.TrimSpace(strings.ReplaceAll(text.Get(locale), "\r\n", "\n"))
			if !noteText(value, 500) || strings.ContainsFunc(value, func(c rune) bool { return c != '\n' && unsafeRune(c) }) {
				return false
			}
			text.Set(locale, value)
		}
	}
	return true
}

// fill copies every language that r leaves empty from fallback.
func (r Replies) fill(fallback Replies) Replies {
	own, from := r.texts(), fallback.texts()
	for i, text := range own {
		for _, locale := range replyLocales {
			if text.Get(locale) == "" {
				text.Set(locale, from[i].Get(locale))
			}
		}
	}
	return r
}

// builtInReplies are the built-in welcome and no-agent texts.
func builtInReplies() Replies {
	var replies Replies
	for _, locale := range replyLocales {
		replies.Welcome.Set(locale, botCopy[locale]["welcome"])
		replies.Offline.Set(locale, botCopy[locale]["none"])
	}
	return replies
}

// Until ConfigureQueueDefaults is called the queue features are off, so a
// Service used as a library keeps plain chat behavior. The server always
// configures the platform defaults (10 minutes, 15 minutes, bot on).
var defaultQueueDefaults = QueueDefaults{}

type queueState struct {
	defaults atomic.Pointer[QueueDefaults]
	bots     sync.Map // tenant ID → bot actor ID
}

// ConfigureQueueDefaults sets the platform defaults; runtime settings call it on change.
func (s *Service) ConfigureQueueDefaults(defaults QueueDefaults) { s.queue.defaults.Store(&defaults) }

func (s *Service) queueDefaults() QueueDefaults {
	if defaults := s.queue.defaults.Load(); defaults != nil {
		return *defaults
	}
	return defaultQueueDefaults
}

// QueueOverrides are the values a queue sets itself; null fields and empty
// languages inherit. Queue "default" is the organization default: it covers
// conversations without a queue and every field a queue leaves empty.
type QueueOverrides struct {
	Queue          string  `json:"queue"`
	Name           string  `json:"name"`
	AbandonMinutes *int    `json:"abandon_minutes"`
	MessageMinutes *int    `json:"message_minutes"`
	Bot            *bool   `json:"bot"`
	Replies        Replies `json:"replies"`
}

// QueueOverridesPage is one page of queues with their own values, in name order.
type QueueOverridesPage struct {
	Items []QueueOverrides `json:"items"`
	// NextCursor fetches the next page; absent on the last page.
	NextCursor string `json:"next_cursor,omitempty"`
}

// QueuePolicy is one queue's own values with the values in force.
type QueuePolicy struct {
	QueueOverrides
	// Effective values after inheriting the organization and system defaults.
	Effective QueuePolicyValues `json:"effective"`
	// Inherited values apply to every field this policy leaves empty.
	Inherited QueuePolicyValues `json:"inherited"`
}

// QueuePolicyValues are the values in force for a queue.
type QueuePolicyValues struct {
	AbandonMinutes int     `json:"abandon_minutes"`
	MessageMinutes int     `json:"message_minutes"`
	Bot            bool    `json:"bot"`
	Replies        Replies `json:"replies"`
}

type rowQuery interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// policyLayer is one stored queue_policies row; nil fields inherit.
type policyLayer struct {
	abandon, message *int
	bot              *bool
	replies          Replies
}

func (l *policyLayer) scan(abandon, message sql.NullInt64, bot sql.NullBool, replies []byte) error {
	if abandon.Valid {
		value := int(abandon.Int64)
		l.abandon = &value
	}
	if message.Valid {
		value := int(message.Int64)
		l.message = &value
	}
	if bot.Valid {
		value := bot.Bool
		l.bot = &value
	}
	if len(replies) > 0 {
		return json.Unmarshal(replies, &l.replies)
	}
	return nil
}

// over applies the layer's own values on top of inherited ones.
func (l policyLayer) over(inherited QueuePolicyValues) QueuePolicyValues {
	values := inherited
	if l.abandon != nil {
		values.AbandonMinutes = *l.abandon
	}
	if l.message != nil {
		values.MessageMinutes = *l.message
	}
	if l.bot != nil {
		values.Bot = *l.bot
	}
	values.Replies = l.replies.fill(inherited.Replies)
	return values
}

// systemPolicy is the system default with built-in texts for empty languages.
func (s *Service) systemPolicy() QueuePolicyValues {
	defaults := s.queueDefaults()
	return QueuePolicyValues{AbandonMinutes: defaults.AbandonMinutes, MessageMinutes: defaults.MessageMinutes, Bot: defaults.Bot,
		Replies: defaults.Replies.fill(builtInReplies())}
}

func readPolicyLayer(ctx context.Context, q rowQuery, tenant, queue guid.ID) (policyLayer, error) {
	var layer policyLayer
	var abandon, message sql.NullInt64
	var bot sql.NullBool
	var replies []byte
	err := q.QueryRowContext(ctx, `SELECT abandon_minutes, message_minutes, bot, replies FROM queue_policies
		WHERE tenant_id = ? AND queue_id = ?`, tenant, int64(queue)).Scan(&abandon, &message, &bot, &replies)
	if errors.Is(err, sql.ErrNoRows) {
		return layer, nil
	}
	if err != nil {
		return layer, err
	}
	return layer, layer.scan(abandon, message, bot, replies)
}

// policy resolves a queue's values: the queue, then the organization default,
// then the system default, then the built-in texts.
func (s *Service) policy(ctx context.Context, q rowQuery, tenant, queue guid.ID) (QueuePolicyValues, error) {
	values := s.systemPolicy()
	organization, err := readPolicyLayer(ctx, q, tenant, 0)
	if err != nil {
		return values, err
	}
	values = organization.over(values)
	if queue.Zero() {
		return values, nil
	}
	own, err := readPolicyLayer(ctx, q, tenant, queue)
	if err != nil {
		return values, err
	}
	return own.over(values), nil
}

// QueueStatus is what a requester sees while waiting.
type QueueStatus struct {
	State string `json:"state" enum:"waiting,message,assigned,closed"`
	// Position is 1 for the next conversation to be served; 0 when not waiting.
	Position int64 `json:"position"`
	// Waiting counts conversations waiting in the same queue, capped at 10,000.
	Waiting         int64 `json:"waiting"`
	AgentsAvailable bool  `json:"agents_available"`
	// EstimatedWaitSeconds is absent when no agent is available.
	EstimatedWaitSeconds *int64 `json:"estimated_wait_seconds,omitempty"`
	LeftMessage          bool   `json:"left_message"`
	LeaveMessageOffered  bool   `json:"leave_message_offered"`
	CloseReason          string `json:"close_reason,omitempty"`
}

const (
	queueCountCap       = 10000
	defaultHandleSecond = 300
)

// queueFigures computes the position, length, availability and estimate of a
// waiting conversation.
func (s *Service) queueFigures(ctx context.Context, q rowQuery, tenant guid.ID, c Conversation) (QueueStatus, error) {
	status := QueueStatus{State: "waiting"}
	queue := any(nil)
	if !c.QueueID.Zero() {
		queue = c.QueueID
	}
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM conversations
		WHERE tenant_id = ? AND queue_id <=> ? AND agent_id IS NULL AND closed_at IS NULL
		AND (created_at < ? OR (created_at = ? AND id < ?)) LIMIT ?) AS ahead`,
		tenant, queue, c.CreatedAt, c.CreatedAt, c.ID, queueCountCap).Scan(&status.Position); err != nil {
		return status, err
	}
	status.Position++
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM conversations
		WHERE tenant_id = ? AND queue_id <=> ? AND agent_id IS NULL AND closed_at IS NULL LIMIT ?) AS waiting`,
		tenant, queue, queueCountCap).Scan(&status.Waiting); err != nil {
		return status, err
	}
	var agents int64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM actors AS a
		WHERE a.tenant_id = ? AND a.role = 'agent' AND a.enabled AND `+onShiftSQL+`
		AND EXISTS (SELECT 1 FROM chat_sessions AS s JOIN agent_presence AS p ON p.token_hash = s.token_hash
			WHERE s.tenant_id = a.tenant_id AND s.actor_id = a.id
			AND s.expires_at > CURRENT_TIMESTAMP AND p.valid_until > CURRENT_TIMESTAMP)
		AND (? IS NULL OR EXISTS (SELECT 1 FROM support_queue_members AS m
			WHERE m.tenant_id = a.tenant_id AND m.agent_id = a.id AND m.queue_id = ?))`,
		tenant, queue, queue).Scan(&agents); err != nil {
		return status, err
	}
	status.AgentsAvailable = agents > 0
	if !status.AgentsAvailable {
		return status, nil
	}
	var handled int64
	var handle sql.NullFloat64
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*), AVG(TIMESTAMPDIFF(SECOND, first_assigned_at, closed_at)) FROM conversations
		WHERE tenant_id = ? AND queue_id <=> ? AND closed_at >= UTC_TIMESTAMP(6) - INTERVAL 24 HOUR
		AND first_assigned_at IS NOT NULL`, tenant, queue).Scan(&handled, &handle); err != nil {
		return status, err
	}
	seconds := float64(defaultHandleSecond)
	if handled >= 3 && handle.Valid && handle.Float64 > 0 {
		seconds = handle.Float64
	}
	rounds := math.Ceil(float64(status.Position) / float64(agents))
	estimate := int64(math.Ceil(rounds*seconds/60) * 60)
	status.EstimatedWaitSeconds = &estimate
	return status, nil
}

func (s *Service) queueStatus(ctx context.Context, caller actor, id guid.ID) (QueueStatus, error) {
	if caller.role != "guest" {
		return QueueStatus{}, ErrForbidden
	}
	c, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ?`, caller.tenantID, id))
	if err != nil {
		return QueueStatus{}, err
	}
	if c.RequesterID != caller.id {
		return QueueStatus{}, ErrNotFound
	}
	var offered sql.NullTime
	if err := s.db.QueryRowContext(ctx, `SELECT offered_message_at FROM conversations WHERE tenant_id = ? AND id = ?`,
		caller.tenantID, id).Scan(&offered); err != nil {
		return QueueStatus{}, err
	}
	switch {
	case c.ClosedAt != nil:
		reason := c.CloseReason
		if reason == "" {
			reason = "closed"
		}
		return QueueStatus{State: "closed", CloseReason: reason, LeftMessage: c.LeftMessageAt != nil}, nil
	case !c.AgentID.Zero():
		return QueueStatus{State: "assigned", LeftMessage: c.LeftMessageAt != nil}, nil
	}
	status, err := s.queueFigures(ctx, s.db, caller.tenantID, c)
	if err != nil {
		return QueueStatus{}, err
	}
	status.LeaveMessageOffered = offered.Valid
	if c.LeftMessageAt != nil {
		status.State, status.LeftMessage = "message", true
	}
	return status, nil
}

// Contact is what a requester leaves when they stop waiting.
type Contact struct {
	Name  string `json:"name,omitempty" maxLength:"80"`
	Email string `json:"email,omitempty" maxLength:"254"`
	Phone string `json:"phone,omitempty" maxLength:"32"`
	Note  string `json:"note,omitempty" maxLength:"500"`
}

var phonePattern = regexp.MustCompile(`^[0-9+()\- ]{6,32}$`)

func noteText(value string, max int) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > max {
		return false
	}
	for _, r := range value {
		if r < 0x20 && r != '\n' || r == 0x7f {
			return false
		}
	}
	return true
}

func (c *Contact) normalize() error {
	c.Name, c.Email, c.Phone, c.Note = strings.TrimSpace(c.Name), strings.TrimSpace(c.Email), strings.TrimSpace(c.Phone), strings.TrimSpace(c.Note)
	if c.Email == "" && c.Phone == "" {
		return ErrInvalid
	}
	if !noteText(c.Name, 80) || strings.Contains(c.Name, "\n") || !noteText(c.Note, 500) {
		return ErrInvalid
	}
	if c.Email != "" {
		address, err := mail.ParseAddress(c.Email)
		if err != nil || address.Address != c.Email || len(c.Email) > 254 {
			return ErrInvalid
		}
	}
	if c.Phone != "" && !phonePattern.MatchString(c.Phone) {
		return ErrInvalid
	}
	return nil
}

func (s *Service) leaveMessage(ctx context.Context, caller actor, id guid.ID, contact Contact) (QueueStatus, error) {
	if caller.role != "guest" {
		return QueueStatus{}, ErrForbidden
	}
	if err := contact.normalize(); err != nil {
		return QueueStatus{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QueueStatus{}, err
	}
	defer tx.Rollback()
	c, err := lockConversation(ctx, tx, caller, id)
	if err != nil {
		return QueueStatus{}, err
	}
	if c.RequesterID != caller.id {
		return QueueStatus{}, ErrNotFound
	}
	if c.ClosedAt != nil || !c.AgentID.Zero() || c.LeftMessageAt != nil {
		return QueueStatus{}, ErrNotWaiting
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_contacts (tenant_id, conversation_id, name, email, phone, note, created_at, created_by)
		VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?)`, caller.tenantID, id, contact.Name, contact.Email, contact.Phone, contact.Note, now, caller.id); err != nil {
		return QueueStatus{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET left_message_at = ?, left_message_by = ? WHERE tenant_id = ? AND id = ?`,
		now, caller.id, caller.tenantID, id); err != nil {
		return QueueStatus{}, err
	}
	c.LeftMessageAt = &now
	policy, err := s.policy(ctx, tx, caller.tenantID, c.QueueID)
	if err != nil {
		return QueueStatus{}, err
	}
	if policy.Bot {
		if _, err := s.postBot(ctx, tx, caller.tenantID, &c, BotContent{Type: "message_left"}); err != nil {
			return QueueStatus{}, err
		}
	} else if err := s.notify(ctx, tx, actorChannel(caller.tenantID, caller.id), queueChannel(caller.tenantID)); err != nil {
		return QueueStatus{}, err
	}
	if err := tx.Commit(); err != nil {
		return QueueStatus{}, err
	}
	return QueueStatus{State: "message", LeftMessage: true}, nil
}

// ErrNotWaiting means the conversation is assigned, closed, or already a message.
var ErrNotWaiting = errors.New("the conversation is not waiting")

// BotContent describes a bot message.
type BotContent struct {
	Type     string           `json:"type" enum:"welcome,suggestions,joined,offer,message_left,abandoned"`
	Articles []BotArticle     `json:"articles,omitempty"`
	Actions  []string         `json:"actions,omitempty" enum:"leave_message"`
	Queue    *BotQueueFigures `json:"queue,omitempty"`
}

// BotArticle is a suggested knowledge-base article.
type BotArticle struct {
	ID    guid.ID `json:"id"`
	Title string  `json:"title"`
}

// BotQueueFigures are the queue figures at the time of a welcome.
type BotQueueFigures struct {
	Position             int64  `json:"position"`
	AgentsAvailable      bool   `json:"agents_available"`
	EstimatedWaitSeconds *int64 `json:"estimated_wait_seconds,omitempty"`
}

// botActor returns the tenant's bot actor, creating it on first use.
func (s *Service) botActor(ctx context.Context, tx *sql.Tx, tenant guid.ID) (guid.ID, error) {
	if id, ok := s.queue.bots.Load(tenant); ok {
		return id.(guid.ID), nil
	}
	var id guid.ID
	err := tx.QueryRowContext(ctx, `SELECT id FROM actors WHERE tenant_id = ? AND role = 'bot' ORDER BY id LIMIT 1`, tenant).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		// Serialize creation per tenant on the tenant row.
		var locked guid.ID
		if err := tx.QueryRowContext(ctx, `SELECT id FROM tenants WHERE id = ? FOR UPDATE`, tenant).Scan(&locked); err != nil {
			return 0, err
		}
		err = tx.QueryRowContext(ctx, `SELECT id FROM actors WHERE tenant_id = ? AND role = 'bot' ORDER BY id LIMIT 1`, tenant).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			if id, err = s.nextBusinessID(); err != nil {
				return 0, err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO actors (tenant_id, id, role, enabled) VALUES (?, ?, 'bot', TRUE)`, tenant, id)
			// The cache is filled only after a committed lookup, below.
			return id, err
		}
	}
	if err != nil {
		return 0, err
	}
	s.queue.bots.Store(tenant, id)
	return id, nil
}

func randomKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// postBot appends a bot message to a conversation that the transaction has
// locked, and notifies the participants. It does not count as a first response.
func (s *Service) postBot(ctx context.Context, tx *sql.Tx, tenant guid.ID, c *Conversation, content BotContent) (Message, error) {
	author, err := s.botActor(ctx, tx, tenant)
	if err != nil {
		return Message{}, err
	}
	locale, err := conversationLocale(ctx, tx, tenant, c.ID)
	if err != nil {
		return Message{}, err
	}
	replies := builtInReplies()
	if content.Type == "welcome" {
		policy, err := s.policy(ctx, tx, tenant, c.QueueID)
		if err != nil {
			return Message{}, err
		}
		replies = policy.Replies
	}
	payload, err := json.Marshal(content)
	if err != nil {
		return Message{}, err
	}
	message := Message{Kind: "bot", Bot: &content, AuthorID: author, Body: botText(locale, content, replies), created: true}
	if message.ID, err = s.nextBusinessID(); err != nil {
		return Message{}, err
	}
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT last_seq FROM conversations WHERE tenant_id = ? AND id = ? FOR UPDATE`, tenant, c.ID).Scan(&last); err != nil {
		return Message{}, err
	}
	message.Sequence = last + 1
	message.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages (tenant_id, conversation_id, seq, id, author_id, request_key, body, kind, bot, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'bot', ?, ?)`, tenant, c.ID, message.Sequence, message.ID, author, randomKey(), message.Body, payload, message.CreatedAt); err != nil {
		return Message{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET last_seq = ? WHERE tenant_id = ? AND id = ?`, message.Sequence, tenant, c.ID); err != nil {
		return Message{}, err
	}
	c.LastSequence = message.Sequence
	channels := []string{actorChannel(tenant, c.RequesterID)}
	if !c.AgentID.Zero() {
		channels = append(channels, actorChannel(tenant, c.AgentID))
	} else {
		channels = append(channels, queueChannel(tenant))
	}
	return message, s.notify(ctx, tx, channels...)
}

func conversationLocale(ctx context.Context, q rowQuery, tenant, conversation guid.ID) (string, error) {
	var locale sql.NullString
	err := q.QueryRowContext(ctx, `SELECT locale FROM conversation_contexts WHERE tenant_id = ? AND conversation_id = ?`, tenant, conversation).Scan(&locale)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	switch value := strings.ToLower(locale.String); {
	case strings.HasPrefix(value, "zh"):
		return "zh-CN", nil
	case strings.HasPrefix(value, "ms"):
		return "ms-MY", nil
	}
	return "en-US", nil
}

var botCopy = map[string]map[string]string{
	"zh-CN": {
		"prefix": "【自动回复】", "welcome": "您好，欢迎咨询！正在为您安排人工客服。",
		"position": "您当前排在第 %d 位，预计等待约 %d 分钟。", "long": "您当前排在第 %d 位，预计等待超过 2 小时。",
		"none":        "目前暂无人工客服在线，您可以继续等待，也可以留言，我们会尽快联系您。",
		"suggestions": "以下文章可能对您有帮助：", "after": "人工客服接入后会继续为您处理。",
		"joined": "人工客服已接入，请稍候。", "offer": "当前排队时间较长，您可以留下联系方式和问题，客服会尽快联系您。",
		"message_left": "已收到您的留言，客服会通过您留下的联系方式与您联系。",
		"abandoned":    "由于您已离开，本次会话已自动结束。如需帮助，请重新发起咨询。",
	},
	"en-US": {
		"prefix": "[Auto-reply] ", "welcome": "Hello and welcome! We are finding an agent for you.",
		"position": "You are number %d in the queue. The wait is about %d minutes.", "long": "You are number %d in the queue. The wait is more than 2 hours.",
		"none":        "No agent is available right now. You can keep waiting or leave a message, and we will contact you.",
		"suggestions": "These articles may help:", "after": "An agent will continue when they join.",
		"joined": "An agent has joined. Please wait a moment.", "offer": "The wait is long right now. You can leave your contact details and question, and an agent will contact you.",
		"message_left": "We have your message. An agent will contact you using the details you left.",
		"abandoned":    "This conversation ended because you left. Start a new one if you still need help.",
	},
	"ms-MY": {
		"prefix": "[Balasan automatik] ", "welcome": "Hai, selamat datang! Kami sedang mencari ejen untuk anda.",
		"position": "Anda nombor %d dalam giliran. Anggaran menunggu kira-kira %d minit.", "long": "Anda nombor %d dalam giliran. Anggaran menunggu lebih daripada 2 jam.",
		"none":        "Tiada ejen tersedia sekarang. Anda boleh terus menunggu atau tinggalkan mesej, dan kami akan menghubungi anda.",
		"suggestions": "Artikel ini mungkin membantu:", "after": "Ejen akan menyambung apabila mereka menyertai.",
		"joined": "Seorang ejen telah menyertai. Sila tunggu sebentar.", "offer": "Masa menunggu panjang sekarang. Anda boleh tinggalkan butiran hubungan dan soalan anda, dan ejen akan menghubungi anda.",
		"message_left": "Kami telah menerima mesej anda. Ejen akan menghubungi anda menggunakan butiran yang anda berikan.",
		"abandoned":    "Perbualan ini tamat kerana anda telah pergi. Mulakan perbualan baharu jika anda masih memerlukan bantuan.",
	},
}

// botText writes a bot message in the conversation's language; replies hold
// the welcome and no-agent texts already resolved for every language.
func botText(locale string, content BotContent, replies Replies) string {
	text := botCopy[locale]
	var b strings.Builder
	b.WriteString(text["prefix"])
	switch content.Type {
	case "welcome":
		b.WriteString(replies.Welcome.Get(locale))
		if q := content.Queue; q != nil {
			b.WriteString("\n")
			switch {
			case !q.AgentsAvailable || q.EstimatedWaitSeconds == nil:
				b.WriteString(replies.Offline.Get(locale))
			case *q.EstimatedWaitSeconds > 7200:
				fmt.Fprintf(&b, text["long"], q.Position)
			default:
				fmt.Fprintf(&b, text["position"], q.Position, max(1, *q.EstimatedWaitSeconds/60))
			}
		}
	case "suggestions":
		b.WriteString(text["suggestions"])
		for i, article := range content.Articles {
			fmt.Fprintf(&b, "\n%d. %s", i+1, article.Title)
		}
		b.WriteString("\n" + text["after"])
	default:
		b.WriteString(text[content.Type])
	}
	return b.String()
}

// welcome posts the bot welcome with the queue figures for a new waiting conversation.
func (s *Service) welcome(ctx context.Context, tx *sql.Tx, tenant guid.ID, c *Conversation) error {
	policy, err := s.policy(ctx, tx, tenant, c.QueueID)
	if err != nil || !policy.Bot {
		return err
	}
	figures, err := s.queueFigures(ctx, tx, tenant, *c)
	if err != nil {
		return err
	}
	_, err = s.postBot(ctx, tx, tenant, c, BotContent{Type: "welcome", Queue: &BotQueueFigures{
		Position: figures.Position, AgentsAvailable: figures.AgentsAvailable, EstimatedWaitSeconds: figures.EstimatedWaitSeconds}})
	return err
}

// joined posts the agent-joined note in the transaction that assigns the conversation.
func (s *Service) joined(ctx context.Context, tx *sql.Tx, tenant guid.ID, c *Conversation) error {
	policy, err := s.policy(ctx, tx, tenant, c.QueueID)
	if err != nil || !policy.Bot {
		return err
	}
	_, err = s.postBot(ctx, tx, tenant, c, BotContent{Type: "joined"})
	return err
}

const (
	botMessageLimit     = 10
	suggestionSpacing   = 30 * time.Second
	suggestionQueryRune = 200
)

// suggest answers a waiting requester's message with matching articles. It
// runs after the message commits and never fails the message.
func (s *Service) suggest(tenant, conversation guid.ID, text string, logger *slog.Logger) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) < 2 {
		return
	}
	if runes := []rune(text); len(runes) > suggestionQueryRune {
		text = string(runes[:suggestionQueryRune])
	}
	// Full-text queries are the costly part; a requester flooding messages must
	// not queue unbounded work, so extra suggestions are dropped, not delayed.
	select {
	case suggestionSlots <- struct{}{}:
		defer func() { <-suggestionSlots }()
	default:
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.suggestTx(ctx, tenant, conversation, text); err != nil && logger != nil {
		logger.Debug("bot suggestion skipped", "tenant", tenant, "conversation", conversation, "error", err)
	}
}

// suggestionSlots bounds the suggestion queries running at once per replica.
var suggestionSlots = make(chan struct{}, 8)

// suggestionDue reports, without locking, whether the bot may suggest now:
// the conversation waits, its policy enables the bot, and the spacing and
// per-conversation limits allow another suggestion. suggestTx checks again
// under the lock; this only avoids a full-text query that would be thrown away.
func (s *Service) suggestionDue(ctx context.Context, tenant, conversation guid.ID) (bool, error) {
	c, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ?`, tenant, conversation))
	if err != nil || c.ClosedAt != nil || !c.AgentID.Zero() {
		return false, err
	}
	policy, err := s.policy(ctx, s.db, tenant, c.QueueID)
	if err != nil || !policy.Bot {
		return false, err
	}
	var count int64
	var last sql.NullTime
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(CASE WHEN JSON_UNQUOTE(JSON_EXTRACT(bot, '$.type')) = 'suggestions' THEN created_at END)
		FROM messages WHERE tenant_id = ? AND conversation_id = ? AND kind = 'bot'`, tenant, conversation).Scan(&count, &last); err != nil {
		return false, err
	}
	return count < botMessageLimit && !(last.Valid && time.Since(last.Time) < suggestionSpacing), nil
}

func (s *Service) suggestTx(ctx context.Context, tenant, conversation guid.ID, text string) error {
	if due, err := s.suggestionDue(ctx, tenant, conversation); err != nil || !due {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, live_title FROM knowledge_articles
		WHERE tenant_id = ? AND live_title IS NOT NULL AND MATCH(live_title, live_body) AGAINST (? IN NATURAL LANGUAGE MODE) > 0
		ORDER BY MATCH(live_title, live_body) AGAINST (? IN NATURAL LANGUAGE MODE) DESC, id LIMIT 3`, tenant, text, text)
	if err != nil {
		return err
	}
	var articles []BotArticle
	for rows.Next() {
		var article BotArticle
		if err := rows.Scan(&article.ID, &article.Title); err != nil {
			rows.Close()
			return err
		}
		articles = append(articles, article)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(articles) == 0 {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ? FOR UPDATE`, tenant, conversation))
	if err != nil {
		return err
	}
	if c.ClosedAt != nil || !c.AgentID.Zero() {
		return nil
	}
	policy, err := s.policy(ctx, tx, tenant, c.QueueID)
	if err != nil || !policy.Bot {
		return err
	}
	var count int64
	var last sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), MAX(CASE WHEN JSON_UNQUOTE(JSON_EXTRACT(bot, '$.type')) = 'suggestions' THEN created_at END)
		FROM messages WHERE tenant_id = ? AND conversation_id = ? AND kind = 'bot'`, tenant, conversation).Scan(&count, &last); err != nil {
		return err
	}
	if count >= botMessageLimit || last.Valid && time.Since(last.Time) < suggestionSpacing {
		return nil
	}
	if _, err := s.postBot(ctx, tx, tenant, &c, BotContent{Type: "suggestions", Articles: articles}); err != nil {
		return err
	}
	return tx.Commit()
}

// SuggestedArticle is a published article that the bot suggested to the requester.
type SuggestedArticle struct {
	ID    guid.ID `json:"id"`
	Title string  `json:"title"`
	Body  string  `json:"body"`
}

func (s *Service) suggestedArticle(ctx context.Context, caller actor, conversation, article guid.ID) (SuggestedArticle, error) {
	if caller.role != "guest" {
		return SuggestedArticle{}, ErrForbidden
	}
	var suggested bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM messages AS m JOIN conversations AS c
			ON c.tenant_id = m.tenant_id AND c.id = m.conversation_id
		WHERE m.tenant_id = ? AND m.conversation_id = ? AND c.requester_id = ? AND m.kind = 'bot'
		AND JSON_SEARCH(m.bot, 'one', ?, NULL, '$.articles[*].id') IS NOT NULL)`,
		caller.tenantID, conversation, caller.id, article.String()).Scan(&suggested)
	if err != nil {
		return SuggestedArticle{}, err
	}
	if !suggested {
		return SuggestedArticle{}, ErrNotFound
	}
	result := SuggestedArticle{ID: article}
	err = s.db.QueryRowContext(ctx, `SELECT live_title, live_body FROM knowledge_articles
		WHERE tenant_id = ? AND id = ? AND live_title IS NOT NULL`, caller.tenantID, article).Scan(&result.Title, &result.Body)
	return result, lookupError(err)
}

// RunQueueJobs offers leave-message and closes abandoned waits every 30 seconds.
func (s *Service) RunQueueJobs(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.CheckQueues(ctx, logger); err != nil && ctx.Err() == nil {
			logger.Warn("queue check failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// CheckQueues runs one pass: leave-message offers, then abandoned waits.
func (s *Service) CheckQueues(ctx context.Context, logger *slog.Logger) error {
	if err := s.offerMessages(ctx, logger); err != nil {
		return fmt.Errorf("leave-message offers: %w", err)
	}
	if err := s.closeAbandoned(ctx, logger); err != nil {
		return fmt.Errorf("abandoned waits: %w", err)
	}
	return nil
}

type waitingRow struct {
	tenant, id, requester, queue guid.ID
	created                      time.Time
	seen                         sql.NullTime
}

const queueJobPage, queueJobMax = 200, 2000

// waitingPages walks waiting conversations oldest first. Requester last-seen
// times are included for the abandon check.
func (s *Service) waitingPages(ctx context.Context, extra string, visit func(waitingRow) error) error {
	var afterTime time.Time
	var afterID guid.ID
	for seen := 0; seen < queueJobMax; {
		rows, err := s.db.QueryContext(ctx, `SELECT c.tenant_id, c.id, c.requester_id, COALESCE(c.queue_id, 0), c.created_at, a.last_seen_at
			FROM conversations AS c JOIN actors AS a ON a.tenant_id = c.tenant_id AND a.id = c.requester_id
			WHERE c.closed_at IS NULL AND c.agent_id IS NULL AND c.left_message_at IS NULL `+extra+`
			AND (c.created_at > ? OR (c.created_at = ? AND c.id > ?))
			AND c.created_at < UTC_TIMESTAMP(6) - INTERVAL 1 MINUTE
			ORDER BY c.created_at, c.id LIMIT ?`, afterTime, afterTime, afterID, queueJobPage)
		if err != nil {
			return err
		}
		var page []waitingRow
		for rows.Next() {
			var row waitingRow
			var queue int64
			if err := rows.Scan(&row.tenant, &row.id, &row.requester, &queue, &row.created, &row.seen); err != nil {
				rows.Close()
				return err
			}
			row.queue = guid.ID(queue)
			page = append(page, row)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, row := range page {
			if err := visit(row); err != nil {
				return err
			}
		}
		if len(page) < queueJobPage {
			return nil
		}
		seen += len(page)
		afterTime, afterID = page[len(page)-1].created, page[len(page)-1].id
	}
	return nil
}

type policyCache map[[2]guid.ID]QueuePolicyValues

func (s *Service) cachedPolicy(ctx context.Context, cache policyCache, tenant, queue guid.ID) (QueuePolicyValues, error) {
	key := [2]guid.ID{tenant, queue}
	if policy, ok := cache[key]; ok {
		return policy, nil
	}
	policy, err := s.policy(ctx, s.db, tenant, queue)
	if err == nil {
		cache[key] = policy
	}
	return policy, err
}

func (s *Service) offerMessages(ctx context.Context, logger *slog.Logger) error {
	cache := policyCache{}
	now := time.Now().UTC()
	return s.waitingPages(ctx, "AND c.offered_message_at IS NULL", func(row waitingRow) error {
		policy, err := s.cachedPolicy(ctx, cache, row.tenant, row.queue)
		if err != nil {
			return err
		}
		if policy.MessageMinutes == 0 || now.Sub(row.created) < time.Duration(policy.MessageMinutes)*time.Minute {
			return nil
		}
		return s.offerOne(ctx, row, policy)
	})
}

func (s *Service) offerOne(ctx context.Context, row waitingRow, policy QueuePolicyValues) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ? AND offered_message_at IS NULL FOR UPDATE SKIP LOCKED`, row.tenant, row.id))
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if c.ClosedAt != nil || !c.AgentID.Zero() || c.LeftMessageAt != nil {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET offered_message_at = UTC_TIMESTAMP(6), offered_message_by = 0
		WHERE tenant_id = ? AND id = ?`, row.tenant, row.id); err != nil {
		return err
	}
	if policy.Bot {
		if _, err := s.postBot(ctx, tx, row.tenant, &c, BotContent{Type: "offer", Actions: []string{"leave_message"}}); err != nil {
			return err
		}
	} else if err := s.notify(ctx, tx, actorChannel(row.tenant, row.requester)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) closeAbandoned(ctx context.Context, logger *slog.Logger) error {
	if s.status == nil {
		return nil
	}
	cache := policyCache{}
	now := time.Now().UTC()
	return s.waitingPages(ctx, "", func(row waitingRow) error {
		policy, err := s.cachedPolicy(ctx, cache, row.tenant, row.queue)
		if err != nil {
			return err
		}
		since := row.created
		if row.seen.Valid && row.seen.Time.After(since) {
			since = row.seen.Time
		}
		offline := now.Sub(since)
		if policy.AbandonMinutes == 0 || offline < time.Duration(policy.AbandonMinutes)*time.Minute {
			return nil
		}
		online, err := s.status.Online("user:" + row.tenant.String() + ":" + row.requester.String())
		if err != nil || online {
			return nil
		}
		var devices bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM push_devices AS d JOIN chat_sessions AS cs ON cs.token_hash = d.session_hash
			WHERE cs.tenant_id = ? AND cs.actor_id = ? AND cs.expires_at > CURRENT_TIMESTAMP)`, row.tenant, row.requester).Scan(&devices); err != nil {
			return err
		}
		if devices {
			return nil
		}
		closed, err := s.abandonOne(ctx, row, policy)
		if err == nil && closed {
			logger.Info("closed abandoned conversation", "tenant", row.tenant, "conversation", row.id, "offline_minutes", int(offline.Minutes()))
		}
		return err
	})
}

func (s *Service) abandonOne(ctx context.Context, row waitingRow, policy QueuePolicyValues) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	c, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ? FOR UPDATE SKIP LOCKED`, row.tenant, row.id))
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if c.ClosedAt != nil || !c.AgentID.Zero() || c.LeftMessageAt != nil {
		return false, nil
	}
	if policy.Bot {
		if _, err := s.postBot(ctx, tx, row.tenant, &c, BotContent{Type: "abandoned"}); err != nil {
			return false, err
		}
	}
	bot, err := s.botActor(ctx, tx, row.tenant)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET closed_at = UTC_TIMESTAMP(6), closed_by = ?, close_reason = 'abandoned'
		WHERE tenant_id = ? AND id = ?`, bot, row.tenant, row.id); err != nil {
		return false, err
	}
	if err := endRoomCalls(ctx, tx, row.tenant, row.id); err != nil {
		return false, err
	}
	if err := s.notify(ctx, tx, actorChannel(row.tenant, row.requester), queueChannel(row.tenant)); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// QueueOverridesQuery searches and pages the queue settings list.
type QueueOverridesQuery struct {
	QueueListQuery
	// Customized keeps only queues that set at least one value themselves.
	Customized bool `query:"customized"`
}

// customizedPolicy holds for a queue_policies row AS p that sets any value;
// clearing every field stores NULLs, and an empty replies object is stored as NULL.
const customizedPolicy = `(p.abandon_minutes IS NOT NULL OR p.message_minutes IS NOT NULL OR p.bot IS NOT NULL OR p.replies IS NOT NULL)`

// queueOverrides lists one page of the tenant's queues with their own values,
// in name order. The organization default is read separately (queuePolicy).
func (s *Service) queueOverrides(ctx context.Context, caller actor, in QueueOverridesQuery) (QueueOverridesPage, error) {
	if !caller.admin || caller.role != "agent" {
		return QueueOverridesPage{}, ErrForbidden
	}
	where, args, limit, err := queueSearch(in.QueueListQuery)
	if err != nil {
		return QueueOverridesPage{}, err
	}
	// All queues: walk queue_name in order and look each policy up by key.
	// Customized only: start from the organization's policy rows, which exist
	// only for queues an administrator edited, and sort just those by name,
	// rather than walking every queue to find the few that match.
	query := `SELECT q.id, q.name, p.abandon_minutes, p.message_minutes, p.bot, p.replies
		FROM support_queues AS q LEFT JOIN queue_policies AS p ON p.tenant_id = q.tenant_id AND p.queue_id = q.id
		WHERE q.tenant_id = ?` + where + ` ORDER BY q.name LIMIT ?`
	if in.Customized {
		query = `SELECT q.id, q.name, p.abandon_minutes, p.message_minutes, p.bot, p.replies
		FROM queue_policies AS p STRAIGHT_JOIN support_queues AS q ON q.tenant_id = p.tenant_id AND q.id = p.queue_id
		WHERE p.tenant_id = ? AND p.queue_id <> 0 AND ` + customizedPolicy + where + ` ORDER BY q.name LIMIT ?`
	}
	rows, err := s.db.QueryContext(ctx, query, append(append([]any{caller.tenantID}, args...), limit+1)...)
	if err != nil {
		return QueueOverridesPage{}, err
	}
	defer rows.Close()
	page := QueueOverridesPage{Items: []QueueOverrides{}}
	for rows.Next() {
		var id guid.ID
		var item QueueOverrides
		var abandon, message sql.NullInt64
		var bot sql.NullBool
		var replies []byte
		if err := rows.Scan(&id, &item.Name, &abandon, &message, &bot, &replies); err != nil {
			return QueueOverridesPage{}, err
		}
		var layer policyLayer
		if err := layer.scan(abandon, message, bot, replies); err != nil {
			return QueueOverridesPage{}, err
		}
		item.Queue = id.String()
		item.AbandonMinutes, item.MessageMinutes, item.Bot, item.Replies = layer.abandon, layer.message, layer.bot, layer.replies
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return QueueOverridesPage{}, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextCursor = queueCursor(page.Items[limit-1].Name)
	}
	return page, nil
}

// queuePolicy returns one queue's own values with the values in force and
// those it inherits; queue "default" is the organization default.
func (s *Service) queuePolicy(ctx context.Context, caller actor, queueKey string) (QueuePolicy, error) {
	if !caller.admin || caller.role != "agent" {
		return QueuePolicy{}, ErrForbidden
	}
	policy := QueuePolicy{QueueOverrides: QueueOverrides{Queue: "default"}, Inherited: s.systemPolicy()}
	organization, err := readPolicyLayer(ctx, s.db, caller.tenantID, 0)
	if err != nil {
		return QueuePolicy{}, err
	}
	layer := organization
	if queueKey != "default" {
		queue, err := guid.Parse(queueKey)
		if err != nil || queue.Zero() {
			return QueuePolicy{}, ErrNotFound
		}
		err = s.db.QueryRowContext(ctx, `SELECT name FROM support_queues WHERE tenant_id = ? AND id = ?`,
			caller.tenantID, queue).Scan(&policy.Name)
		if err != nil {
			return QueuePolicy{}, lookupError(err)
		}
		if layer, err = readPolicyLayer(ctx, s.db, caller.tenantID, queue); err != nil {
			return QueuePolicy{}, err
		}
		policy.Queue, policy.Inherited = queue.String(), organization.over(policy.Inherited)
	}
	policy.AbandonMinutes, policy.MessageMinutes, policy.Bot, policy.Replies = layer.abandon, layer.message, layer.bot, layer.replies
	policy.Effective = layer.over(policy.Inherited)
	return policy, nil
}

// QueuePolicyChange replaces a queue's overrides; null fields and empty
// languages inherit the organization default, then the system default.
type QueuePolicyChange struct {
	AbandonMinutes *int     `json:"abandon_minutes" required:"false" minimum:"0" maximum:"1440" nullable:"true"`
	MessageMinutes *int     `json:"message_minutes" required:"false" minimum:"0" maximum:"1440" nullable:"true"`
	Bot            *bool    `json:"bot" required:"false" nullable:"true"`
	Replies        *Replies `json:"replies" required:"false"`
}

func (s *Service) putQueuePolicy(ctx context.Context, caller actor, queueKey string, change QueuePolicyChange) error {
	if !caller.admin || caller.role != "agent" {
		return ErrForbidden
	}
	for _, minutes := range []*int{change.AbandonMinutes, change.MessageMinutes} {
		if minutes != nil && (*minutes < 0 || *minutes > 1440) {
			return ErrInvalid
		}
	}
	var replies any
	if change.Replies != nil {
		if !change.Replies.Normalize() {
			return ErrInvalid
		}
		if !change.Replies.Empty() {
			encoded, err := json.Marshal(change.Replies)
			if err != nil {
				return err
			}
			replies = string(encoded)
		}
	}
	var queue guid.ID
	if queueKey != "default" {
		id, err := guid.Parse(queueKey)
		if err != nil {
			return ErrInvalid
		}
		if err := queueExists(ctx, s.db, caller.tenantID, id); err != nil {
			return err
		}
		queue = id
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO queue_policies (tenant_id, queue_id, abandon_minutes, message_minutes, bot, replies, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?) AS new
		ON DUPLICATE KEY UPDATE abandon_minutes = new.abandon_minutes, message_minutes = new.message_minutes,
		bot = new.bot, replies = new.replies, updated_at = new.updated_at, updated_by = new.updated_by`,
		caller.tenantID, int64(queue), change.AbandonMinutes, change.MessageMinutes, change.Bot, replies, caller.id)
	return err
}
