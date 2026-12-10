package support

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-sql-driver/mysql"
	"sevenlink.im/pkg/guid"
)

// Quick replies are texts agents insert into the composer; see docs/quick-replies.md.

// QuickReplyTexts is the text of a quick reply in each language. At least one
// is set. Placeholders in braces are replaced by the client when it inserts
// the text: {customer_name}, {agent_name}, {product_title}, {organization_name}.
type QuickReplyTexts struct {
	ZhCN string `json:"zh-CN,omitempty" maxLength:"2000" required:"false"`
	EnUS string `json:"en-US,omitempty" maxLength:"2000" required:"false"`
	MsMY string `json:"ms-MY,omitempty" maxLength:"2000" required:"false"`
}

func (t *QuickReplyTexts) fields() []*string { return []*string{&t.ZhCN, &t.EnUS, &t.MsMY} }

// QuickReply is a reply the caller can see: shared by the organization, or the caller's own.
type QuickReply struct {
	ID guid.ID `json:"id"`
	// Shared replies belong to the organization; the others to the caller alone.
	Shared   bool            `json:"shared"`
	Title    string          `json:"title"`
	Shortcut string          `json:"shortcut,omitempty"`
	Texts    QuickReplyTexts `json:"texts"`
	// Scope is where the reply applies, from the most specific.
	Scope   string  `json:"scope" enum:"variant,product,queue,organization"`
	QueueID guid.ID `json:"queue_id,omitempty"`
	// QueueName is the name of the queue in queue_id.
	QueueName string `json:"queue_name,omitempty"`
	ItemID    string `json:"item_id,omitempty"`
	VariantID string `json:"variant_id,omitempty"`
	// ExternalKey is set on replies the platform maintains through the sync API.
	ExternalKey string     `json:"external_key,omitempty"`
	UseCount    int64      `json:"use_count"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	Revision    int64      `json:"revision"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	// Editable tells whether the caller may change or delete the reply.
	Editable bool `json:"editable"`
}

// QuickReplyPage is one page of quick replies in ranking order.
type QuickReplyPage struct {
	Items      []QuickReply `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

// QuickReplyInput creates a quick reply. Give at most one of queue_id and
// item_id; variant_id needs item_id. None applies to the whole organization.
type QuickReplyInput struct {
	// Shared creates an organization reply (administrators only); otherwise the reply is the caller's own.
	Shared    bool            `json:"shared,omitempty"`
	Title     string          `json:"title" maxLength:"80"`
	Shortcut  string          `json:"shortcut,omitempty" maxLength:"32"`
	Texts     QuickReplyTexts `json:"texts"`
	QueueID   string          `json:"queue_id,omitempty" maxLength:"36"`
	ItemID    string          `json:"item_id,omitempty" maxLength:"128"`
	VariantID string          `json:"variant_id,omitempty" maxLength:"128"`
}

// QuickReplyChange edits a quick reply. Absent fields keep their value; an
// empty shortcut, queue_id, item_id or variant_id clears it. The result must
// still have at most one of queue_id and item_id, and variant_id needs item_id.
type QuickReplyChange struct {
	Revision  int64            `json:"revision" minimum:"1"`
	Title     *string          `json:"title,omitempty" maxLength:"80"`
	Shortcut  *string          `json:"shortcut,omitempty" maxLength:"32"`
	Texts     *QuickReplyTexts `json:"texts,omitempty"`
	QueueID   *string          `json:"queue_id,omitempty" maxLength:"36"`
	ItemID    *string          `json:"item_id,omitempty" maxLength:"128"`
	VariantID *string          `json:"variant_id,omitempty" maxLength:"128"`
}

// QuickReplySyncItem is one shared reply the platform keeps under its own key.
// Give at most one of queue_id, queue (a name; created if missing) and item_id.
type QuickReplySyncItem struct {
	ExternalKey string          `json:"external_key" minLength:"1" maxLength:"128"`
	Title       string          `json:"title" maxLength:"80"`
	Shortcut    string          `json:"shortcut,omitempty" maxLength:"32"`
	Texts       QuickReplyTexts `json:"texts"`
	QueueID     string          `json:"queue_id,omitempty" maxLength:"36"`
	Queue       string          `json:"queue,omitempty" maxLength:"100"`
	ItemID      string          `json:"item_id,omitempty" maxLength:"128"`
	VariantID   string          `json:"variant_id,omitempty" maxLength:"128"`
}

// QuickReplySyncResult reports what one sync item did.
type QuickReplySyncResult struct {
	ExternalKey string  `json:"external_key"`
	ID          guid.ID `json:"id"`
	Outcome     string  `json:"outcome" enum:"created,updated,unchanged"`
}

// QuickReplyDeletion reports how many synced replies were deleted.
type QuickReplyDeletion struct {
	Deleted int64 `json:"deleted"`
}

const (
	maxQuickReplyBatch = 100
	// quickReplySyncsPerMinute bounds sync and delete-by-key calls per organization.
	quickReplySyncsPerMinute = 60
	// quickReplySyncBody fits 100 items of three 2,000-character texts of 4-byte characters.
	quickReplySyncBody = 3 << 20
	maxUseCount        = 4294967295
)

var (
	shortcutPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	externalKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
	placeholderPattern = regexp.MustCompile(`\{[^{}]*\}`)
	quickReplyNames    = map[string]bool{"{customer_name}": true, "{agent_name}": true, "{product_title}": true, "{organization_name}": true}
)

type QuickReplyPath struct {
	ID string `path:"id" maxLength:"36"`
}

func registerQuickReplies(api huma.API, s *Service) {
	const path = "/v1/quick-replies"
	secured(api, "GET", path, "listQuickReplies", func(ctx context.Context, a actor, in *struct {
		// ConversationID ranks the replies for this conversation and leaves out those for other queues, products and variants.
		ConversationID string `query:"conversation_id" maxLength:"36"`
		Query          string `query:"q" maxLength:"100"`
		Owner          string `query:"owner" enum:"personal,shared"`
		Cursor         string `query:"cursor" maxLength:"400"`
		Limit          int    `query:"limit" minimum:"1" maximum:"100" default:"30"`
	}) (QuickReplyPage, error) {
		return s.quickReplies(ctx, a, quickReplyQuery{conversation: in.ConversationID, query: in.Query, owner: in.Owner,
			cursor: in.Cursor, limit: in.Limit})
	})
	secured(api, "GET", path+"/{id}", "getQuickReply", func(ctx context.Context, a actor, in *QuickReplyPath) (QuickReply, error) {
		if err := agentOnly(a); err != nil {
			return QuickReply{}, err
		}
		id, err := parseArticleID(in.ID)
		if err != nil {
			return QuickReply{}, err
		}
		return readQuickReply(ctx, s.db, a, id, false)
	})
	secured(api, "POST", path, "createQuickReply", func(ctx context.Context, a actor, in *struct{ Body QuickReplyInput }) (QuickReply, error) {
		return s.createQuickReply(ctx, a, in.Body)
	})
	secured(api, "PATCH", path+"/{id}", "updateQuickReply", func(ctx context.Context, a actor, in *struct {
		QuickReplyPath
		Body QuickReplyChange
	}) (QuickReply, error) {
		return s.updateQuickReply(ctx, a, in.ID, in.Body)
	})
	secured(api, "DELETE", path+"/{id}", "deleteQuickReply", func(ctx context.Context, a actor, in *QuickReplyPath) (completedAction, error) {
		err := s.deleteQuickReply(ctx, a, in.ID)
		return completedAction{Completed: err == nil}, err
	})
	secured(api, "POST", path+"/{id}/use", "useQuickReply", func(ctx context.Context, a actor, in *QuickReplyPath) (QuickReply, error) {
		return s.useQuickReply(ctx, a, in.ID)
	})
	securedBody(api, "PUT", path+"/external", "syncQuickReplies", quickReplySyncBody, func(ctx context.Context, a actor, in *struct {
		Body struct {
			Items []QuickReplySyncItem `json:"items" minItems:"1" maxItems:"100"`
		}
	}) ([]QuickReplySyncResult, error) {
		return s.syncQuickReplies(ctx, a, in.Body.Items)
	})
	secured(api, "POST", path+"/external/deletions", "deleteSyncedQuickReplies", func(ctx context.Context, a actor, in *struct {
		Body struct {
			ExternalKeys []string `json:"external_keys" minItems:"1" maxItems:"100"`
		}
	}) (QuickReplyDeletion, error) {
		return s.deleteSyncedQuickReplies(ctx, a, in.Body.ExternalKeys)
	})
}

func agentOnly(a actor) error {
	if a.role != "agent" {
		return ErrForbidden
	}
	return nil
}

// normalizeTexts trims every language and reports whether all are valid: at
// most 2,000 characters, line breaks allowed, no other control or
// text-direction characters, only known placeholders, and at least one set.
func normalizeTexts(texts *QuickReplyTexts) bool {
	set := false
	for _, field := range texts.fields() {
		value := strings.TrimSpace(strings.ReplaceAll(*field, "\r\n", "\n"))
		if !noteText(value, 2000) || strings.ContainsFunc(value, func(c rune) bool { return c != '\n' && unsafeRune(c) }) ||
			!knownPlaceholders(value) {
			return false
		}
		*field = value
		set = set || value != ""
	}
	return set
}

// knownPlaceholders reports whether every brace in value belongs to one of
// the placeholders the clients replace.
func knownPlaceholders(value string) bool {
	for _, name := range placeholderPattern.FindAllString(value, -1) {
		if !quickReplyNames[name] {
			return false
		}
	}
	return !strings.ContainsAny(placeholderPattern.ReplaceAllString(value, ""), "{}")
}

// quickReplyFields are the validated, stored values of a reply.
type quickReplyFields struct {
	title, shortcut   string
	texts             QuickReplyTexts
	queue             guid.ID
	item, variant     string
	queueKey, queueBy string // unresolved queue ID or name
}

// normalize validates the fields and the scope; the queue is resolved later.
func (f *quickReplyFields) normalize() error {
	f.title = strings.TrimSpace(f.title)
	f.shortcut = strings.TrimSpace(f.shortcut)
	if !singleLine(f.title, 80) || (f.shortcut != "" && !shortcutPattern.MatchString(f.shortcut)) || !normalizeTexts(&f.texts) ||
		!plainText(f.item, 128) || !plainText(f.variant, 128) {
		return ErrInvalid
	}
	scopes := 0
	for _, set := range []bool{!f.queue.Zero() || f.queueKey != "", f.queueBy != "", f.item != ""} {
		if set {
			scopes++
		}
	}
	if scopes > 1 || (f.variant != "" && f.item == "") || (f.queueBy != "" && !cleanText(f.queueBy, 100)) {
		return ErrInvalid
	}
	return nil
}

// resolveQueue turns a queue ID into a known queue of the tenant, or a name into a queue, creating it.
func (s *Service) resolveQueue(ctx context.Context, tx *sql.Tx, tenant guid.ID, f *quickReplyFields) error {
	switch {
	case f.queueBy != "":
		queue, err := s.ensureQueue(ctx, tx, tenant, f.queueBy)
		f.queue = queue
		return err
	case f.queueKey != "":
		queue, err := resolveQueueID(ctx, tx, tenant, f.queueKey)
		if err != nil {
			return err
		}
		f.queue = queue
		return queueExists(ctx, tx, tenant, queue)
	}
	return nil
}

func encodeTexts(texts QuickReplyTexts) string {
	raw, _ := json.Marshal(texts)
	return string(raw)
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableID(id guid.ID) any {
	if id.Zero() {
		return nil
	}
	return id
}

const quickReplyColumns = `id, owner_id, title, COALESCE(shortcut, ''), texts, queue_id,
	(SELECT sq.name FROM support_queues AS sq WHERE sq.tenant_id = quick_replies.tenant_id AND sq.id = quick_replies.queue_id), COALESCE(item_id, ''), COALESCE(variant_id, ''),
	COALESCE(external_key, ''), use_count, last_used_at, revision, created_at, updated_at`

func scanQuickReply(row scanner, caller actor) (QuickReply, error) {
	var reply QuickReply
	var owner guid.ID
	var texts []byte
	var lastUsed, updated sql.NullTime
	var queueName sql.NullString
	if err := row.Scan(&reply.ID, &owner, &reply.Title, &reply.Shortcut, &texts, &reply.QueueID, &queueName, &reply.ItemID, &reply.VariantID,
		&reply.ExternalKey, &reply.UseCount, &lastUsed, &reply.Revision, &reply.CreatedAt, &updated); err != nil {
		return QuickReply{}, err
	}
	if err := json.Unmarshal(texts, &reply.Texts); err != nil {
		return QuickReply{}, err
	}
	reply.QueueName = queueName.String
	reply.Shared = owner.Zero()
	reply.Editable = !reply.Shared || caller.admin
	if lastUsed.Valid {
		reply.LastUsedAt = &lastUsed.Time
	}
	if updated.Valid {
		reply.UpdatedAt = &updated.Time
	}
	switch {
	case reply.VariantID != "":
		reply.Scope = "variant"
	case reply.ItemID != "":
		reply.Scope = "product"
	case !reply.QueueID.Zero():
		reply.Scope = "queue"
	default:
		reply.Scope = "organization"
	}
	return reply, nil
}

// readQuickReply returns a reply the caller can see, locking it for a change.
func readQuickReply(ctx context.Context, q rowQuery, caller actor, id guid.ID, lock bool) (QuickReply, error) {
	query := "SELECT " + quickReplyColumns + " FROM quick_replies WHERE tenant_id = ? AND id = ? AND owner_id IN (0, ?)"
	if lock {
		query += " FOR UPDATE"
	}
	reply, err := scanQuickReply(q.QueryRowContext(ctx, query, caller.tenantID, id, caller.id), caller)
	return reply, lookupError(err)
}

func (s *Service) createQuickReply(ctx context.Context, caller actor, in QuickReplyInput) (QuickReply, error) {
	if err := agentOnly(caller); err != nil {
		return QuickReply{}, err
	}
	if in.Shared && !caller.admin {
		return QuickReply{}, ErrForbidden
	}
	fields := quickReplyFields{title: in.Title, shortcut: in.Shortcut, texts: in.Texts, queueKey: in.QueueID, item: in.ItemID, variant: in.VariantID}
	if err := fields.normalize(); err != nil {
		return QuickReply{}, err
	}
	owner := caller.id
	if in.Shared {
		owner = 0
	}
	id, err := s.nextBusinessID()
	if err != nil {
		return QuickReply{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QuickReply{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, caller.id); err != nil {
		return QuickReply{}, err
	}
	if err := s.resolveQueue(ctx, tx, caller.tenantID, &fields); err != nil {
		return QuickReply{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO quick_replies (tenant_id, id, owner_id, title, shortcut, texts, queue_id, item_id, variant_id, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, caller.tenantID, id, owner, fields.title, nullable(fields.shortcut), encodeTexts(fields.texts),
		nullableID(fields.queue), nullable(fields.item), nullable(fields.variant), caller.id)
	if err != nil {
		return QuickReply{}, dbConflict(err)
	}
	reply, err := readQuickReply(ctx, tx, caller, id, false)
	if err != nil {
		return QuickReply{}, err
	}
	return reply, tx.Commit()
}

// changeableQuickReply locks a reply the caller may change: their own, or a shared one for administrators.
func changeableQuickReply(ctx context.Context, tx *sql.Tx, caller actor, key string) (QuickReply, error) {
	if err := agentOnly(caller); err != nil {
		return QuickReply{}, err
	}
	id, err := parseArticleID(key)
	if err != nil {
		return QuickReply{}, err
	}
	if err := enabledAgent(ctx, tx, caller.tenantID, caller.id); err != nil {
		return QuickReply{}, err
	}
	reply, err := readQuickReply(ctx, tx, caller, id, true)
	if err == nil && !reply.Editable {
		err = ErrForbidden
	}
	return reply, err
}

func (s *Service) updateQuickReply(ctx context.Context, caller actor, key string, change QuickReplyChange) (QuickReply, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QuickReply{}, err
	}
	defer tx.Rollback()
	current, err := changeableQuickReply(ctx, tx, caller, key)
	if err != nil {
		return QuickReply{}, err
	}
	fields := quickReplyFields{title: current.Title, shortcut: current.Shortcut, texts: current.Texts, queue: current.QueueID,
		item: current.ItemID, variant: current.VariantID}
	set := func(target *string, value *string) {
		if value != nil {
			*target = *value
		}
	}
	set(&fields.title, change.Title)
	set(&fields.shortcut, change.Shortcut)
	set(&fields.item, change.ItemID)
	set(&fields.variant, change.VariantID)
	if change.Texts != nil {
		fields.texts = *change.Texts
	}
	if change.QueueID != nil {
		fields.queue, fields.queueKey = 0, *change.QueueID
	}
	if err := fields.normalize(); err != nil {
		return QuickReply{}, err
	}
	if change.Revision != current.Revision {
		return QuickReply{}, ErrConflict
	}
	if err := s.resolveQueue(ctx, tx, caller.tenantID, &fields); err != nil {
		return QuickReply{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE quick_replies SET title = ?, shortcut = ?, texts = ?, queue_id = ?, item_id = ?, variant_id = ?,
		revision = revision + 1, updated_at = CURRENT_TIMESTAMP(6), updated_by = ? WHERE tenant_id = ? AND id = ?`,
		fields.title, nullable(fields.shortcut), encodeTexts(fields.texts), nullableID(fields.queue), nullable(fields.item), nullable(fields.variant),
		caller.id, caller.tenantID, current.ID)
	if err != nil {
		return QuickReply{}, dbConflict(err)
	}
	reply, err := readQuickReply(ctx, tx, caller, current.ID, false)
	if err != nil {
		return QuickReply{}, err
	}
	return reply, tx.Commit()
}

func (s *Service) deleteQuickReply(ctx context.Context, caller actor, key string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := changeableQuickReply(ctx, tx, caller, key)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM quick_replies WHERE tenant_id = ? AND id = ?", caller.tenantID, current.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// useQuickReply counts one insertion of a reply the caller can see.
func (s *Service) useQuickReply(ctx context.Context, caller actor, key string) (QuickReply, error) {
	if err := agentOnly(caller); err != nil {
		return QuickReply{}, err
	}
	id, err := parseArticleID(key)
	if err != nil {
		return QuickReply{}, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE quick_replies SET use_count = LEAST(use_count + 1, ?),
		last_used_at = CURRENT_TIMESTAMP(6), last_used_by = ? WHERE tenant_id = ? AND id = ? AND owner_id IN (0, ?)`,
		maxUseCount, caller.id, caller.tenantID, id, caller.id)
	if err != nil {
		return QuickReply{}, err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return QuickReply{}, errors.Join(err, ErrNotFound)
	}
	return readQuickReply(ctx, s.db, caller, id, false)
}

type quickReplyQuery struct {
	conversation, query, owner, cursor string
	limit                              int
}

// quickReplyCursor is the ranking key of the last reply on a page.
type quickReplyCursor struct {
	level, shared int
	uses          int64
	id            guid.ID
	title         string
}

func (c quickReplyCursor) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d|%d|%d|%d|%s", c.level, c.shared, c.uses, c.id, c.title)))
}

func decodeQuickReplyCursor(value string) (quickReplyCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	parts := strings.SplitN(string(raw), "|", 5)
	if err != nil || len(parts) != 5 {
		return quickReplyCursor{}, ErrInvalid
	}
	var c quickReplyCursor
	numbers := make([]int64, 4)
	for i := range numbers {
		if numbers[i], err = strconv.ParseInt(parts[i], 10, 64); err != nil || numbers[i] < 0 {
			return quickReplyCursor{}, ErrInvalid
		}
	}
	c.level, c.shared, c.uses, c.id, c.title = int(numbers[0]), int(numbers[1]), numbers[2], guid.ID(numbers[3]), parts[4]
	if c.level > 3 || c.shared > 1 || c.uses > maxUseCount || c.id.Zero() || !validText(c.title, 80) {
		return quickReplyCursor{}, ErrInvalid
	}
	return c, nil
}

// conversationScope returns the queue, product and variant of a conversation the agent can see.
func (s *Service) conversationScope(ctx context.Context, caller actor, key string) (queue guid.ID, item, variant any, err error) {
	id, err := s.resolveConversationID(ctx, caller.tenantID, key)
	if err != nil {
		return 0, nil, nil, err
	}
	var itemID, variantID sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT c.queue_id, IF(cc.item_type IS NULL OR cc.item_type = 'product', cc.item_id, NULL), cc.item_variant_id
		FROM conversations AS c
		LEFT JOIN conversation_contexts AS cc ON cc.tenant_id = c.tenant_id AND cc.conversation_id = c.id
		WHERE c.tenant_id = ? AND c.id = ?
		AND (c.agent_id = ? OR (c.agent_id IS NULL AND c.closed_at IS NULL AND (c.queue_id IS NULL OR EXISTS (
			SELECT 1 FROM support_queue_members AS m WHERE m.tenant_id = c.tenant_id AND m.queue_id = c.queue_id AND m.agent_id = ?))))`,
		caller.tenantID, id, caller.id, caller.id).Scan(&queue, &itemID, &variantID)
	if err != nil {
		return 0, nil, nil, lookupError(err)
	}
	if itemID.Valid {
		item = itemID.String
		if variantID.Valid {
			variant = variantID.String
		}
	}
	return queue, item, variant, nil
}

// quickReplies lists the replies the caller can see: shared ones and their
// own. With a conversation, only replies for its variant, product, queue or
// the whole organization are listed. The order is the scope (variant,
// product, queue, organization), personal before shared, use count from the
// highest, title, then ID.
//
// Each scope and owner is one part of that order and one range of an index
// already sorted by use count, title and ID: quick_reply_rank by scope_level
// without a conversation and for organization replies, quick_reply_item_rank
// for the conversation's variant and product, quick_reply_queue_rank for its
// queue. Every part reads at most a page from its range, starting after the
// cursor, and only the at most eight short parts are merged and sorted, so a
// page costs the same with ten replies or a hundred thousand. A search reads
// the same ranges and stops as soon as a part has a page.
func (s *Service) quickReplies(ctx context.Context, caller actor, in quickReplyQuery) (QuickReplyPage, error) {
	if err := agentOnly(caller); err != nil {
		return QuickReplyPage{}, err
	}
	query := strings.TrimSpace(in.query)
	if query != "" && !validText(query, 100) {
		return QuickReplyPage{}, ErrInvalid
	}
	var queue guid.ID
	var item, variant any
	if in.conversation != "" {
		var err error
		if queue, item, variant, err = s.conversationScope(ctx, caller, in.conversation); err != nil {
			return QuickReplyPage{}, err
		}
	}
	var search string
	var searchArgs []any
	if query != "" {
		pattern := likePattern(query)
		search = ` AND (title LIKE ? ESCAPE '!' OR shortcut LIKE ? ESCAPE '!'`
		searchArgs = append(searchArgs, pattern, pattern)
		for _, locale := range replyLocales {
			search += ` OR (texts->>'$."` + locale + `"') COLLATE utf8mb4_0900_ai_ci LIKE ? ESCAPE '!'`
			searchArgs = append(searchArgs, pattern)
		}
		search += ")"
	}
	var cursor *quickReplyCursor
	if in.cursor != "" {
		c, err := decodeQuickReplyCursor(in.cursor)
		if err != nil {
			return QuickReplyPage{}, err
		}
		cursor = &c
	}
	limit := in.limit
	if limit < 1 || limit > 100 {
		limit = 30
	}
	var parts []string
	var args []any
	for level := range 4 {
		for shared := range 2 {
			if (in.owner == "personal" && shared == 1) || (in.owner == "shared" && shared == 0) ||
				(cursor != nil && (level < cursor.level || (level == cursor.level && shared < cursor.shared))) {
				continue
			}
			owner := caller.id
			if shared == 1 {
				owner = 0
			}
			where := " WHERE tenant_id = ? AND owner_id = ?"
			partArgs := []any{caller.tenantID, owner}
			index := "quick_reply_rank"
			switch {
			case in.conversation == "":
				where += " AND scope_level = ?"
				partArgs = append(partArgs, level)
			case level == 0 && variant != nil:
				where += " AND item_id = ? AND variant_id = ?"
				partArgs, index = append(partArgs, item, variant), "quick_reply_item_rank"
			case level == 1 && item != nil:
				where += " AND item_id = ? AND variant_id IS NULL"
				partArgs, index = append(partArgs, item), "quick_reply_item_rank"
			case level == 2 && !queue.Zero():
				where += " AND queue_id = ?"
				partArgs, index = append(partArgs, queue), "quick_reply_queue_rank"
			case level == 3:
				where += " AND scope_level = 3"
			default:
				continue
			}
			where += search
			partArgs = append(partArgs, searchArgs...)
			if cursor != nil && level == cursor.level && shared == cursor.shared {
				where += " AND (use_count < ? OR (use_count = ? AND (title > ? OR (title = ? AND id > ?))))"
				partArgs = append(partArgs, cursor.uses, cursor.uses, cursor.title, cursor.title, cursor.id)
			}
			parts = append(parts, "(SELECT scope_level, "+quickReplyColumns+" FROM quick_replies FORCE INDEX ("+index+")"+where+
				" ORDER BY use_count DESC, title, id LIMIT ?)")
			args = append(append(args, partArgs...), limit+1)
		}
	}
	page := QuickReplyPage{Items: make([]QuickReply, 0)}
	if len(parts) == 0 {
		return page, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT * FROM ("+strings.Join(parts, " UNION ALL ")+
		") AS ranked ORDER BY scope_level, owner_id = 0, use_count DESC, title, id LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return QuickReplyPage{}, err
	}
	defer rows.Close()
	var level int
	for rows.Next() {
		reply, err := scanQuickReply(prefixScanner{rows, &level}, caller)
		if err != nil {
			return QuickReplyPage{}, err
		}
		page.Items = append(page.Items, reply)
	}
	if err := rows.Err(); err != nil {
		return QuickReplyPage{}, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		last := page.Items[limit-1]
		shared := 0
		if last.Shared {
			shared = 1
		}
		page.NextCursor = quickReplyCursor{level: map[string]int{"variant": 0, "product": 1, "queue": 2, "organization": 3}[last.Scope],
			shared: shared, uses: last.UseCount, id: last.ID, title: last.Title}.encode()
	}
	return page, nil
}

// syncAdmin checks that the caller is an organization administrator within the sync rate.
func (s *Service) syncAdmin(ctx context.Context, caller actor) error {
	if caller.role != "agent" || !caller.admin {
		return ErrForbidden
	}
	wait, err := s.countRequest(ctx, "quick-reply-sync", caller.tenantID.String(), quickReplySyncsPerMinute)
	if err != nil {
		return err
	}
	if wait > 0 {
		return RetryAfter(wait)
	}
	return nil
}

// syncQuickReplies creates or updates shared replies by the platform's keys,
// all or none. Sending the same items again changes nothing.
func (s *Service) syncQuickReplies(ctx context.Context, caller actor, items []QuickReplySyncItem) ([]QuickReplySyncResult, error) {
	if err := s.syncAdmin(ctx, caller); err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > maxQuickReplyBatch {
		return nil, ErrInvalid
	}
	fields := make([]quickReplyFields, len(items))
	seen := map[string]bool{}
	for i, item := range items {
		if !externalKeyPattern.MatchString(item.ExternalKey) || seen[item.ExternalKey] {
			return nil, fmt.Errorf("item %d: %w", i, ErrInvalid)
		}
		seen[item.ExternalKey] = true
		fields[i] = quickReplyFields{title: item.Title, shortcut: item.Shortcut, texts: item.Texts, queueKey: item.QueueID,
			queueBy: strings.TrimSpace(item.Queue), item: item.ItemID, variant: item.VariantID}
		if item.Queue != "" && fields[i].queueBy == "" {
			return nil, fmt.Errorf("item %d: %w", i, ErrInvalid)
		}
		if err := fields[i].normalize(); err != nil {
			return nil, fmt.Errorf("item %d: %w", i, err)
		}
	}
	for attempt := 0; ; attempt++ {
		results, err := s.syncOnce(ctx, caller, items, fields)
		if retryable(err) {
			if attempt < 2 {
				continue
			}
			// A concurrent sync of the same new keys kept winning.
			err = ErrConflict
		}
		return results, err
	}
}

func (s *Service) syncOnce(ctx context.Context, caller actor, items []QuickReplySyncItem, fields []quickReplyFields) ([]QuickReplySyncResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, caller.id); err != nil {
		return nil, err
	}
	keys := make([]any, 0, len(items)+1)
	keys = append(keys, caller.tenantID)
	for i := range items {
		keys = append(keys, items[i].ExternalKey)
		if err := s.resolveQueue(ctx, tx, caller.tenantID, &fields[i]); err != nil {
			return nil, fmt.Errorf("item %d: %w", i, err)
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT external_key, "+quickReplyColumns+" FROM quick_replies WHERE tenant_id = ? AND external_key IN (?"+
		strings.Repeat(", ?", len(items)-1)+") FOR UPDATE", keys...)
	if err != nil {
		return nil, err
	}
	existing := map[string]QuickReply{}
	for rows.Next() {
		var key string
		reply, err := scanQuickReply(prefixScanner{rows, &key}, caller)
		if err != nil {
			rows.Close()
			return nil, err
		}
		existing[key] = reply
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	results := make([]QuickReplySyncResult, len(items))
	var moved []any
	for i, item := range items {
		f := fields[i]
		results[i] = QuickReplySyncResult{ExternalKey: item.ExternalKey, Outcome: "created"}
		if current, found := existing[item.ExternalKey]; found {
			results[i].ID, results[i].Outcome = current.ID, "unchanged"
			if current.Title != f.title || current.Shortcut != f.shortcut || current.Texts != f.texts || current.QueueID != f.queue ||
				current.ItemID != f.item || current.VariantID != f.variant {
				results[i].Outcome = "updated"
				if current.Shortcut != f.shortcut && current.Shortcut != "" {
					moved = append(moved, current.ID)
				}
			}
		}
	}
	// Free shortcuts that change first, so one batch can move a shortcut between its replies.
	if len(moved) > 0 {
		if _, err := tx.ExecContext(ctx, "UPDATE quick_replies SET shortcut = NULL WHERE tenant_id = ? AND id IN (?"+
			strings.Repeat(", ?", len(moved)-1)+")", append([]any{caller.tenantID}, moved...)...); err != nil {
			return nil, err
		}
	}
	for i, f := range fields {
		switch results[i].Outcome {
		case "created":
			if results[i].ID, err = s.nextBusinessID(); err != nil {
				return nil, err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO quick_replies (tenant_id, id, owner_id, title, shortcut, texts, queue_id, item_id, variant_id,
				external_key, created_by) VALUES (?, ?, 0, ?, ?, ?, ?, ?, ?, ?, ?)`, caller.tenantID, results[i].ID, f.title, nullable(f.shortcut),
				encodeTexts(f.texts), nullableID(f.queue), nullable(f.item), nullable(f.variant), items[i].ExternalKey, caller.id)
		case "updated":
			_, err = tx.ExecContext(ctx, `UPDATE quick_replies SET title = ?, shortcut = ?, texts = ?, queue_id = ?, item_id = ?, variant_id = ?,
				revision = revision + 1, updated_at = CURRENT_TIMESTAMP(6), updated_by = ? WHERE tenant_id = ? AND id = ?`,
				f.title, nullable(f.shortcut), encodeTexts(f.texts), nullableID(f.queue), nullable(f.item), nullable(f.variant),
				caller.id, caller.tenantID, results[i].ID)
		}
		if shortcutTaken(err) {
			return nil, fmt.Errorf("item %d: %w", i, ErrConflict)
		}
		if err != nil {
			return nil, err
		}
	}
	return results, tx.Commit()
}

// shortcutTaken reports a duplicate shortcut, as opposed to a duplicate key
// from a concurrent sync of the same new reply, which is retried.
func shortcutTaken(err error) bool {
	var mysqlError *mysql.MySQLError
	return errors.As(err, &mysqlError) && mysqlError.Number == 1062 && strings.Contains(mysqlError.Message, "quick_reply_shortcut")
}

// prefixScanner scans one leading column before the reply columns.
type prefixScanner struct {
	row   scanner
	first any
}

func (p prefixScanner) Scan(dest ...any) error { return p.row.Scan(append([]any{p.first}, dest...)...) }

// deleteSyncedQuickReplies deletes shared replies by the platform's keys; unknown keys are ignored.
func (s *Service) deleteSyncedQuickReplies(ctx context.Context, caller actor, keys []string) (QuickReplyDeletion, error) {
	if err := s.syncAdmin(ctx, caller); err != nil {
		return QuickReplyDeletion{}, err
	}
	if len(keys) == 0 || len(keys) > maxQuickReplyBatch {
		return QuickReplyDeletion{}, ErrInvalid
	}
	args := []any{caller.tenantID}
	for i, key := range keys {
		if !externalKeyPattern.MatchString(key) {
			return QuickReplyDeletion{}, fmt.Errorf("item %d: %w", i, ErrInvalid)
		}
		args = append(args, key)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return QuickReplyDeletion{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, caller.tenantID, caller.id); err != nil {
		return QuickReplyDeletion{}, err
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM quick_replies WHERE tenant_id = ? AND external_key IN (?"+
		strings.Repeat(", ?", len(keys)-1)+")", args...)
	if err != nil {
		return QuickReplyDeletion{}, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return QuickReplyDeletion{}, err
	}
	return QuickReplyDeletion{Deleted: deleted}, tx.Commit()
}
