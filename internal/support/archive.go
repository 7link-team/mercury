package support

import (
	"bytes"
	"compress/gzip"
	"container/list"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"sevenlink.im/pkg/guid"
)

// Archiving moves the messages of long-closed conversations out of MySQL into
// one compressed object per conversation, so the hot tables stay bounded by
// traffic times the hot window. Reads fall back to the object transparently.
// See docs/message-storage.md.

// ArchiveStore keeps one object per archived conversation in private storage.
type ArchiveStore interface {
	PutArchive(ctx context.Context, key string, data []byte) error
	OpenArchive(ctx context.Context, key string, size int64) (io.ReadCloser, error)
	DeleteArchive(ctx context.Context, key string) error
}

// ErrArchiveUnavailable is returned when an archived conversation cannot be
// read back intact; data is never dropped silently.
var ErrArchiveUnavailable = errors.New("archived messages are unavailable")

// ArchivePolicy holds the runtime settings archive.hot_days,
// archive.retention_months and archive.client_ip_days.
type ArchivePolicy struct {
	HotDays         int
	RetentionMonths int
	// ClientIPDays clears visitors' IP addresses this many days after the
	// conversation started; 0 keeps them.
	ClientIPDays int
}

// DefaultArchivePolicy archives after 90 days, deletes closed conversations
// after 24 months and visitor IP addresses after 90 days: personal data is
// not kept longer than support needs it (PDPA retention principle).
var DefaultArchivePolicy = ArchivePolicy{HotDays: 90, RetentionMonths: 24, ClientIPDays: 90}

// ArchiveStats are cumulative counters for metrics. Backlog is -1 until sampled.
type ArchiveStats struct {
	Archived, Failed                   int64
	ReadHits, ReadMisses, ReadErrors   int64
	PurgedConversations, PurgedObjects int64
	Backlog                            int64
}

const (
	archiveBatch         = 100
	archiveRoundBudget   = 50 * time.Second
	archiveBacklogCap    = 100_000
	archiveCacheBytes    = 64 << 20
	archiveCacheEntryMax = 8 << 20
	archiveCacheTTL      = 10 * time.Minute
	archiveSweepPeriod   = 24 * time.Hour
	archiveObjectFormat  = 1
)

type archiveState struct {
	store  ArchiveStore
	policy atomic.Pointer[ArchivePolicy]
	cache  archiveCache

	archived, failed, hits, misses, readErrors atomic.Int64
	purgedConversations, purgedObjects         atomic.Int64
	backlog                                    atomic.Int64

	// The watermark is the closed_at from which the next round scans. It only
	// passes a conversation once that conversation is archived, so skipped
	// ones are retried; a daily sweep from the start catches anything else.
	mu        sync.Mutex
	watermark time.Time
	sweptAt   time.Time
}

// ConfigureArchive enables archiving to the given store.
func (s *Service) ConfigureArchive(store ArchiveStore) {
	s.archive.store = store
	s.archive.backlog.Store(-1)
}

// ConfigureArchivePolicy applies the runtime settings; the next round uses them.
func (s *Service) ConfigureArchivePolicy(policy ArchivePolicy) { s.archive.policy.Store(&policy) }

func (s *Service) archivePolicy() ArchivePolicy {
	if policy := s.archive.policy.Load(); policy != nil {
		return *policy
	}
	return DefaultArchivePolicy
}

// ArchiveStats reports the counters for metrics.
func (s *Service) ArchiveStats() ArchiveStats {
	a := &s.archive
	backlog := a.backlog.Load()
	if a.store == nil {
		backlog = -1
	}
	return ArchiveStats{Archived: a.archived.Load(), Failed: a.failed.Load(), ReadHits: a.hits.Load(), ReadMisses: a.misses.Load(),
		ReadErrors: a.readErrors.Load(), PurgedConversations: a.purgedConversations.Load(), PurgedObjects: a.purgedObjects.Load(), Backlog: backlog}
}

// archiveObject is the stored form of one conversation's message rows.
type archiveObject struct {
	Version        int                  `json:"version"`
	TenantID       guid.ID              `json:"tenant_id"`
	ConversationID guid.ID              `json:"conversation_id"`
	LastSeq        int64                `json:"last_seq"`
	Messages       []archivedMessage    `json:"messages"`
	Attachments    []archivedAttachment `json:"attachments"`
	Inbound        []archivedInbound    `json:"inbound_email"`
	Outbound       []archivedOutbound   `json:"outbound_email"`
}

type archivedMessage struct {
	Seq        int64           `json:"seq"`
	ID         guid.ID         `json:"id"`
	AuthorID   guid.ID         `json:"author_id"`
	RequestKey string          `json:"request_key"`
	Kind       string          `json:"kind"`
	Body       string          `json:"body"`
	Bot        json.RawMessage `json:"bot,omitempty"`
	Card       json.RawMessage `json:"card,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

type archivedAttachment struct {
	ObjectID   guid.ID   `json:"object_id"`
	MessageSeq int64     `json:"message_seq"`
	FileName   string    `json:"file_name"`
	Kind       string    `json:"kind"`
	MediaType  string    `json:"media_type"`
	Size       int       `json:"size"`
	Digest     []byte    `json:"digest"`
	CreatedAt  time.Time `json:"created_at"`
	CreatedBy  guid.ID   `json:"created_by"`
}

type archivedInbound struct {
	Mailbox     string `json:"mailbox"`
	MessageID   []byte `json:"message_id"`
	MessageSeq  int64  `json:"message_seq"`
	PayloadHash []byte `json:"payload_hash"`
}

type archivedOutbound struct {
	MessageSeq int64  `json:"message_seq"`
	Mailbox    string `json:"mailbox"`
	MessageID  []byte `json:"message_id"`
	InReplyTo  []byte `json:"in_reply_to"`
	State      string `json:"state"`
	Attempts   int    `json:"attempts"`
}

func archiveKey(tenant, conversation guid.ID) string {
	return strconv.FormatInt(int64(tenant), 10) + "/" + strconv.FormatInt(int64(conversation), 10) + ".json.gz"
}

// RunArchive archives due conversations every minute while a store is configured.
func (s *Service) RunArchive(ctx context.Context, logger *slog.Logger) {
	if s.archive.store == nil {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		round, cancel := context.WithTimeout(ctx, archiveRoundBudget)
		if _, err := s.ArchiveRound(round, logger); err != nil && ctx.Err() == nil {
			logger.Warn("archive round failed", "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ArchiveRound archives up to one batch of due conversations, oldest first,
// when this replica holds the archive lock. It returns how many it archived.
func (s *Service) ArchiveRound(ctx context.Context, logger *slog.Logger) (int, error) {
	if s.archive.store == nil {
		return 0, nil
	}
	release, held, err := s.namedLock(ctx, "im_archive")
	if err != nil || !held {
		return 0, err
	}
	defer release()

	a := &s.archive
	a.mu.Lock()
	if time.Since(a.sweptAt) > archiveSweepPeriod {
		a.watermark, a.sweptAt = time.Time{}, time.Now()
	}
	from := a.watermark
	a.mu.Unlock()
	if from.IsZero() {
		from = time.Unix(1, 0).UTC() // the smallest TIMESTAMP value
	}

	hotDays := s.archivePolicy().HotDays
	type candidate struct {
		tenant, id guid.ID
		closed     time.Time
	}
	// conversation_waiting starts with closed_at, so this is an index range in
	// closed_at order; archived conversations are skipped by the anti-join.
	rows, err := s.db.QueryContext(ctx, `SELECT /*+ INDEX(c conversation_waiting) */ c.tenant_id, c.id, c.closed_at
		FROM conversations AS c
		WHERE c.closed_at >= ? AND c.closed_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY
		AND NOT EXISTS (SELECT 1 FROM conversation_archives AS a WHERE a.tenant_id = c.tenant_id AND a.conversation_id = c.id)
		ORDER BY c.closed_at LIMIT ?`, from, hotDays, archiveBatch)
	if err != nil {
		return 0, err
	}
	var due []candidate
	for rows.Next() {
		var item candidate
		if err := rows.Scan(&item.tenant, &item.id, &item.closed); err != nil {
			rows.Close()
			return 0, err
		}
		due = append(due, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	archived := 0
	next := from
	stalled := false
	for _, item := range due {
		if ctx.Err() != nil {
			break
		}
		done, err := s.archiveConversation(ctx, item.tenant, item.id)
		switch {
		case err != nil:
			a.failed.Add(1)
			logger.Warn("archive conversation failed", "tenant", item.tenant, "conversation", item.id, "error", err)
		case done:
			a.archived.Add(1)
			archived++
		}
		if !done {
			stalled = true // keep the watermark here so this one is retried
		} else if !stalled {
			next = item.closed
		}
	}
	a.mu.Lock()
	if len(due) > 0 {
		a.watermark = next
	}
	a.mu.Unlock()
	s.sampleArchiveBacklog(ctx, next, hotDays)
	return archived, nil
}

// sampleArchiveBacklog counts due conversations not yet archived, capped.
func (s *Service) sampleArchiveBacklog(ctx context.Context, from time.Time, hotDays int) {
	var count int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM conversations AS c
		WHERE c.closed_at >= ? AND c.closed_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY
		AND NOT EXISTS (SELECT 1 FROM conversation_archives AS a WHERE a.tenant_id = c.tenant_id AND a.conversation_id = c.id)
		LIMIT ?) AS due`, from, hotDays, archiveBacklogCap).Scan(&count)
	if err == nil {
		s.archive.backlog.Store(count)
	}
}

// archiveConversation stores one conversation and removes its rows. It
// returns false without error when the conversation must wait (a pending
// push, an active call, or a change while it was being stored).
func (s *Service) archiveConversation(ctx context.Context, tenant, id guid.ID) (bool, error) {
	object, ready, err := s.readArchiveObject(ctx, tenant, id)
	if err != nil || !ready {
		return false, err
	}
	data, err := encodeArchive(object)
	if err != nil {
		return false, err
	}
	sum := sha256.Sum256(data)
	key := archiveKey(tenant, id)
	if err := s.archive.store.PutArchive(ctx, key, data); err != nil {
		return false, err
	}
	// Read back before deleting anything: the copy must be intact.
	if _, _, err := s.fetchArchive(ctx, key, int64(len(data)), sum[:]); err != nil {
		return false, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var last int64
	var closed sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT last_seq, closed_at FROM conversations WHERE tenant_id = ? AND id = ? FOR UPDATE`,
		tenant, id).Scan(&last, &closed); err != nil {
		return false, err
	}
	if last != object.LastSeq || !closed.Valid {
		return false, nil
	}
	if blocked, err := archiveBlocked(ctx, tx, tenant, id); err != nil || blocked {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_archives
		(tenant_id, conversation_id, object_key, message_count, last_seq, bytes, sha256, archived_at, archived_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), 0)`, tenant, id, key, len(object.Messages), last, len(data), sum[:]); err != nil {
		return false, err
	}
	for _, statement := range []string{
		"DELETE FROM push_outbox WHERE tenant_id = ? AND conversation_id = ? AND message_seq IS NOT NULL",
		"DELETE FROM outbound_email_messages WHERE tenant_id = ? AND conversation_id = ?",
		"DELETE FROM inbound_email_messages WHERE tenant_id = ? AND conversation_id = ?",
		"DELETE FROM conversation_attachments WHERE tenant_id = ? AND conversation_id = ? AND message_seq IS NOT NULL",
		"DELETE FROM messages WHERE tenant_id = ? AND conversation_id = ?",
	} {
		if _, err := tx.ExecContext(ctx, statement, tenant, id); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	s.archive.cache.remove(key)
	return true, nil
}

// archiveBlocked reports work that still needs the message rows: an unexpired
// push or a ringing or accepted call.
func archiveBlocked(ctx context.Context, q queryer, tenant, id guid.ID) (bool, error) {
	var blocked bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM push_outbox WHERE tenant_id = ? AND conversation_id = ?
			AND message_seq IS NOT NULL AND expires_at > UTC_TIMESTAMP(6))
		OR EXISTS (SELECT 1 FROM notify_deliveries WHERE tenant_id = ? AND conversation_id = ? AND message_seq IS NOT NULL
			AND state = 'queued' AND expires_at > UTC_TIMESTAMP(6))
		OR EXISTS (SELECT 1 FROM calls WHERE tenant_id = ? AND active_conversation = ?)`, tenant, id, tenant, id, tenant, id).Scan(&blocked)
	return blocked, err
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// readArchiveObject reads every row to archive from one consistent snapshot.
func (s *Service) readArchiveObject(ctx context.Context, tenant, id guid.ID) (archiveObject, bool, error) {
	object := archiveObject{Version: archiveObjectFormat, TenantID: tenant, ConversationID: id,
		Messages: []archivedMessage{}, Attachments: []archivedAttachment{}, Inbound: []archivedInbound{}, Outbound: []archivedOutbound{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return object, false, err
	}
	defer tx.Rollback()
	var closed sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT last_seq, closed_at FROM conversations WHERE tenant_id = ? AND id = ?`, tenant, id).
		Scan(&object.LastSeq, &closed); err != nil {
		return object, false, lookupError(err)
	}
	if !closed.Valid {
		return object, false, nil
	}
	if blocked, err := archiveBlocked(ctx, tx, tenant, id); err != nil || blocked {
		return object, false, err
	}
	err = eachRow(ctx, tx, `SELECT seq, id, author_id, request_key, kind, body, bot, card, created_at FROM messages
		WHERE tenant_id = ? AND conversation_id = ? ORDER BY seq`, []any{tenant, id}, func(rows *sql.Rows) error {
		var m archivedMessage
		var bot, card []byte
		if err := rows.Scan(&m.Seq, &m.ID, &m.AuthorID, &m.RequestKey, &m.Kind, &m.Body, &bot, &card, &m.CreatedAt); err != nil {
			return err
		}
		if len(card) > 0 {
			m.Card = json.RawMessage(card)
		}
		if len(bot) > 0 {
			m.Bot = json.RawMessage(bot)
		}
		object.Messages = append(object.Messages, m)
		return nil
	})
	if err != nil {
		return object, false, err
	}
	err = eachRow(ctx, tx, `SELECT object_id, message_seq, file_name, kind, media_type, size_bytes, digest, created_at, created_by
		FROM conversation_attachments WHERE tenant_id = ? AND conversation_id = ? AND message_seq IS NOT NULL ORDER BY message_seq`,
		[]any{tenant, id}, func(rows *sql.Rows) error {
			var item archivedAttachment
			if err := rows.Scan(&item.ObjectID, &item.MessageSeq, &item.FileName, &item.Kind, &item.MediaType,
				&item.Size, &item.Digest, &item.CreatedAt, &item.CreatedBy); err != nil {
				return err
			}
			object.Attachments = append(object.Attachments, item)
			return nil
		})
	if err != nil {
		return object, false, err
	}
	err = eachRow(ctx, tx, `SELECT mailbox, message_id, message_seq, payload_hash FROM inbound_email_messages
		WHERE tenant_id = ? AND conversation_id = ? ORDER BY message_seq`, []any{tenant, id}, func(rows *sql.Rows) error {
		var item archivedInbound
		if err := rows.Scan(&item.Mailbox, &item.MessageID, &item.MessageSeq, &item.PayloadHash); err != nil {
			return err
		}
		object.Inbound = append(object.Inbound, item)
		return nil
	})
	if err != nil {
		return object, false, err
	}
	err = eachRow(ctx, tx, `SELECT message_seq, mailbox, message_id, in_reply_to, state, attempts FROM outbound_email_messages
		WHERE tenant_id = ? AND conversation_id = ? ORDER BY message_seq`, []any{tenant, id}, func(rows *sql.Rows) error {
		var item archivedOutbound
		if err := rows.Scan(&item.MessageSeq, &item.Mailbox, &item.MessageID, &item.InReplyTo, &item.State, &item.Attempts); err != nil {
			return err
		}
		object.Outbound = append(object.Outbound, item)
		return nil
	})
	return object, err == nil, err
}

func eachRow(ctx context.Context, q queryer, query string, args []any, visit func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := visit(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func encodeArchive(object archiveObject) ([]byte, error) {
	var buffer bytes.Buffer
	writer, err := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if err := json.NewEncoder(writer).Encode(object); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// fetchArchive downloads an object, checks its size and SHA-256 and decodes
// it. It also returns the decoded size, which approximates its memory use.
func (s *Service) fetchArchive(ctx context.Context, key string, size int64, sum []byte) (*archiveObject, int64, error) {
	body, err := s.archive.store.OpenArchive(ctx, key, size)
	if err != nil {
		return nil, 0, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, size+1))
	if err != nil {
		return nil, 0, err
	}
	actual := sha256.Sum256(data)
	if int64(len(data)) != size || !bytes.Equal(actual[:], sum) {
		return nil, 0, fmt.Errorf("archive object %s failed its integrity check", key)
	}
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		return nil, 0, err
	}
	var object archiveObject
	if err := json.Unmarshal(plain, &object); err != nil {
		return nil, 0, err
	}
	if object.Version != archiveObjectFormat {
		return nil, 0, fmt.Errorf("archive object %s has unknown version %d", key, object.Version)
	}
	return &object, int64(len(plain)), nil
}

// archived loads the archived copy of a conversation, or returns nil when the
// conversation is not archived.
func (s *Service) archived(ctx context.Context, tenant, id guid.ID) (*archiveObject, error) {
	var key string
	var size int64
	var sum []byte
	err := s.db.QueryRowContext(ctx, `SELECT object_key, bytes, sha256 FROM conversation_archives
		WHERE tenant_id = ? AND conversation_id = ?`, tenant, id).Scan(&key, &size, &sum)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if object := s.archive.cache.get(key); object != nil {
		s.archive.hits.Add(1)
		return object, nil
	}
	s.archive.misses.Add(1)
	if s.archive.store == nil {
		s.archive.readErrors.Add(1)
		return nil, ErrArchiveUnavailable
	}
	object, decoded, err := s.fetchArchive(ctx, key, size, sum)
	if err != nil {
		s.archive.readErrors.Add(1)
		slog.Error("read archived conversation", "tenant", tenant, "conversation", id, "error", err)
		return nil, errors.Join(ErrArchiveUnavailable, err)
	}
	s.archive.cache.put(key, object, decoded)
	return object, nil
}

// archivedHistory pages an archived conversation like history does.
// history returns up to limit archived messages after a sequence: the first
// ones, or with before (non-zero) the last ones before it, oldest first.
func (object *archiveObject) history(after, before int64, limit int) []Message {
	attachments := make(map[int64]archivedAttachment, len(object.Attachments))
	for _, item := range object.Attachments {
		attachments[item.MessageSeq] = item
	}
	delivery := make(map[int64]string, len(object.Outbound))
	for _, item := range object.Outbound {
		delivery[item.MessageSeq] = item.State
	}
	selected := make([]archivedMessage, 0, limit)
	for _, m := range object.Messages {
		if m.Seq <= after || (before > 0 && m.Seq >= before) {
			continue
		}
		if len(selected) == limit {
			if before == 0 {
				break
			}
			selected = selected[1:]
		}
		selected = append(selected, m)
	}
	messages := make([]Message, 0, len(selected))
	for _, m := range selected {
		message := Message{ID: m.ID, Sequence: m.Seq, AuthorID: m.AuthorID, Body: m.Body, CreatedAt: m.CreatedAt.UTC(),
			EmailDelivery: delivery[m.Seq], Kind: m.Kind}
		if item, ok := attachments[m.Seq]; ok {
			message.Attachment = &Attachment{Name: item.FileName, Kind: item.Kind, MediaType: item.MediaType, Size: item.Size}
		}
		if len(m.Bot) > 0 {
			message.Bot = &BotContent{}
			if json.Unmarshal(m.Bot, message.Bot) != nil {
				message.Bot = nil
			}
		}
		if len(m.Card) > 0 {
			message.Card = &Card{}
			if json.Unmarshal(m.Card, message.Card) != nil {
				message.Card = nil
			}
		}
		messages = append(messages, message)
	}
	return messages
}

// archiveCache is a small per-replica LRU of decoded archives.
type archiveCache struct {
	mu      sync.Mutex
	entries map[string]*list.Element
	order   list.List
	bytes   int64
}

type archiveCacheEntry struct {
	key     string
	object  *archiveObject
	size    int64
	expires time.Time
}

func (c *archiveCache) get(key string) *archiveObject {
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return nil
	}
	entry := element.Value.(*archiveCacheEntry)
	if time.Now().After(entry.expires) {
		c.drop(element)
		return nil
	}
	c.order.MoveToFront(element)
	return entry.object
}

func (c *archiveCache) put(key string, object *archiveObject, size int64) {
	if size > archiveCacheEntryMax {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]*list.Element)
	}
	if element, ok := c.entries[key]; ok {
		c.drop(element)
	}
	c.entries[key] = c.order.PushFront(&archiveCacheEntry{key: key, object: object, size: size, expires: time.Now().Add(archiveCacheTTL)})
	c.bytes += size
	for c.bytes > archiveCacheBytes {
		c.drop(c.order.Back())
	}
}

func (c *archiveCache) remove(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if element, ok := c.entries[key]; ok {
		c.drop(element)
	}
}

func (c *archiveCache) drop(element *list.Element) {
	entry := c.order.Remove(element).(*archiveCacheEntry)
	delete(c.entries, entry.key)
	c.bytes -= entry.size
}

// namedLock takes a MySQL named lock on a dedicated connection without
// waiting. The release function frees the lock and the connection.
func (s *Service) namedLock(ctx context.Context, name string) (func(), bool, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, false, err
	}
	var held sql.NullInt64
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 0)", name).Scan(&held); err != nil || held.Int64 != 1 {
		conn.Close()
		return nil, false, err
	}
	return func() {
		release, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(release, "DO RELEASE_LOCK(?)", name)
		conn.Close()
	}, true, nil
}
