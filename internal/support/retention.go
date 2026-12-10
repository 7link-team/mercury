package support

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sevenlink.im/pkg/guid"
)

// Retention deletes conversations closed longer ago than
// archive.retention_months (default 24), with every row and stored object
// that belongs to them, and clears visitor IP addresses after
// archive.client_ip_days (default 90). Each is off while its setting is 0. Conversations with a ticket that is
// not resolved are kept until it is. See docs/message-storage.md. Every round
// also deletes sessions a day after they expire, and expired hand-off codes.

const (
	retentionPeriod      = 10 * time.Minute
	retentionRoundBudget = 5 * time.Minute
	retentionBatch       = 200
	deletionBatch        = 500
)

// RunRetention runs a retention round every ten minutes.
func (s *Service) RunRetention(ctx context.Context, logger *slog.Logger) {
	ticker := time.NewTicker(retentionPeriod)
	defer ticker.Stop()
	for {
		round, cancel := context.WithTimeout(ctx, retentionRoundBudget)
		if _, err := s.RetentionRound(round, logger); err != nil && ctx.Err() == nil {
			logger.Warn("retention round failed", "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RetentionRound deletes up to one batch of expired conversations, oldest
// first, then removes the objects queued for deletion. Only the replica
// holding the retention lock does any work. It returns the conversations deleted.
func (s *Service) RetentionRound(ctx context.Context, logger *slog.Logger) (int, error) {
	release, held, err := s.namedLock(ctx, "im_retention")
	if err != nil || !held {
		return 0, err
	}
	defer release()

	if err := s.purgeExpiredSessions(ctx); err != nil {
		logger.Warn("deleting expired sessions failed", "error", err)
	}
	policy := s.archivePolicy()
	if policy.ClientIPDays > 0 {
		if err := s.clearClientIPs(ctx, policy.ClientIPDays); err != nil {
			logger.Warn("clearing visitor IP addresses failed", "error", err)
		}
	}
	months := policy.RetentionMonths
	if months <= 0 {
		_, err := s.drainObjectDeletions(ctx, logger)
		return 0, err
	}
	runID, err := s.nextBusinessID()
	if err != nil {
		return 0, err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO retention_runs (id, started_at, started_by) VALUES (?, UTC_TIMESTAMP(6), 0)`, runID); err != nil {
		return 0, err
	}

	deleted, roundErr := s.purgeExpired(ctx, months, logger)
	objects, drainErr := s.drainObjectDeletions(ctx, logger)
	roundErr = errors.Join(roundErr, drainErr)
	var message sql.NullString
	if roundErr != nil {
		message = sql.NullString{String: truncateRunes(roundErr.Error(), 500), Valid: true}
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.ExecContext(finish, `UPDATE retention_runs SET finished_at = UTC_TIMESTAMP(6), finished_by = 0,
		conversations = ?, objects = ?, error = ? WHERE id = ?`, deleted, objects, message, runID); err != nil {
		roundErr = errors.Join(roundErr, err)
	}
	return deleted, roundErr
}

// Expired sessions and hand-off codes are deleted oldest first, one batch per
// statement. A session's presence, push devices and hand-off codes go with it
// (the foreign keys cascade). Sessions stay a day past expiry, so a request
// that authenticated just before expiry never finds its session row gone.
var expiredSessionStatements = []string{
	`DELETE FROM session_handoffs WHERE expires_at < UTC_TIMESTAMP(6) ORDER BY expires_at LIMIT ?`,
	`DELETE FROM chat_sessions WHERE expires_at < CURRENT_TIMESTAMP - INTERVAL 1 DAY ORDER BY expires_at LIMIT ?`,
}

// purgeExpiredSessions deletes up to 20 batches of each per round, so a
// backlog drains over several rounds without holding locks for long.
func (s *Service) purgeExpiredSessions(ctx context.Context) error {
	var failures error
	for _, statement := range expiredSessionStatements {
		for range 20 {
			result, err := s.db.ExecContext(ctx, statement, deletionBatch)
			if err != nil {
				failures = errors.Join(failures, err)
				break
			}
			if changed, _ := result.RowsAffected(); changed < deletionBatch {
				break
			}
		}
	}
	return failures
}

// clearClientIPsStatement reads only rows that still hold an address:
// conversation_context_ip is (client_ip_held, created_at), and a cleared row
// leaves the client_ip_held = 1 range, so a round with nothing to clear reads
// no rows.
const clearClientIPsStatement = `UPDATE conversation_contexts SET client_ip = NULL
	WHERE client_ip_held = 1 AND created_at < UTC_TIMESTAMP(6) - INTERVAL ? DAY
	ORDER BY created_at LIMIT ?`

// clearClientIPs removes visitor IP addresses older than days, in batches
// small enough to keep row locks short.
func (s *Service) clearClientIPs(ctx context.Context, days int) error {
	for range 20 {
		result, err := s.db.ExecContext(ctx, clearClientIPsStatement, days, deletionBatch)
		if err != nil {
			return err
		}
		if changed, _ := result.RowsAffected(); changed < deletionBatch {
			return nil
		}
	}
	return nil
}

// retentionCandidatesQuery selects expired conversations oldest first.
// conversation_waiting starts with closed_at: an index range. Conversations
// held by an open ticket or a live call are left out here so they never block
// the ones behind them. NO_SEMIJOIN keeps each NOT EXISTS a lookup in
// ticket_conversation and call_active per candidate; as an anti-join MySQL
// may instead materialize every ticket on each round.
const retentionCandidatesQuery = `SELECT /*+ INDEX(c conversation_waiting) */ c.tenant_id, c.id
	FROM conversations AS c
	WHERE c.closed_at >= '1970-01-01 00:00:01' AND c.closed_at < UTC_TIMESTAMP(6) - INTERVAL ? MONTH
	AND NOT EXISTS (SELECT /*+ NO_SEMIJOIN() */ 1 FROM support_tickets AS t
		WHERE t.tenant_id = c.tenant_id AND t.conversation_id = c.id AND t.status <> 'resolved')
	AND NOT EXISTS (SELECT /*+ NO_SEMIJOIN() */ 1 FROM calls AS k WHERE k.tenant_id = c.tenant_id AND k.active_conversation = c.id)
	ORDER BY c.closed_at LIMIT ?`

// purgeExpired deletes expired conversations one transaction at a time.
func (s *Service) purgeExpired(ctx context.Context, months int, logger *slog.Logger) (int, error) {
	type candidate struct{ tenant, id guid.ID }
	var due []candidate
	err := eachRow(ctx, s.db, retentionCandidatesQuery, []any{months, retentionBatch}, func(rows *sql.Rows) error {
		var item candidate
		if err := rows.Scan(&item.tenant, &item.id); err != nil {
			return err
		}
		due = append(due, item)
		return nil
	})
	if err != nil {
		return 0, err
	}
	deleted := 0
	var failures error
	for _, item := range due {
		if ctx.Err() != nil {
			break
		}
		done, err := s.purgeConversation(ctx, item.tenant, item.id, months)
		if err != nil {
			logger.Warn("retention delete failed", "tenant", item.tenant, "conversation", item.id, "error", err)
			failures = err
			continue
		}
		if done {
			deleted++
			s.archive.purgedConversations.Add(1)
		}
	}
	if failures != nil && deleted == 0 {
		return 0, failures
	}
	return deleted, nil
}

// purgeConversation deletes one conversation and queues its stored objects in
// the same transaction. It returns false when the conversation is busy or no
// longer expired.
func (s *Service) purgeConversation(ctx context.Context, tenant, id guid.ID, months int) (bool, error) {
	// The archive lists the attachments whose rows were archived; read it
	// before locking anything, then check it is still the same object.
	var archive struct {
		key  string
		size int64
		sum  []byte
	}
	var attachments []string
	err := s.db.QueryRowContext(ctx, `SELECT object_key, bytes, sha256 FROM conversation_archives
		WHERE tenant_id = ? AND conversation_id = ?`, tenant, id).Scan(&archive.key, &archive.size, &archive.sum)
	switch {
	case err == nil:
		if s.archive.store == nil {
			return false, ErrArchiveUnavailable
		}
		object, _, err := s.fetchArchive(ctx, archive.key, archive.size, archive.sum)
		if err != nil {
			return false, err
		}
		for _, item := range object.Attachments {
			attachments = append(attachments, attachmentObjectKey(item.ObjectID, sql.NullString{String: item.LegacyKey, Valid: item.LegacyKey != ""}))
		}
	case !errors.Is(err, sql.ErrNoRows):
		return false, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var expired bool
	err = tx.QueryRowContext(ctx, `SELECT closed_at < UTC_TIMESTAMP(6) - INTERVAL ? MONTH FROM conversations
		WHERE tenant_id = ? AND id = ? AND closed_at IS NOT NULL FOR UPDATE SKIP LOCKED`, months, tenant, id).Scan(&expired)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !expired {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM support_tickets WHERE tenant_id = ? AND conversation_id = ?
			AND status <> 'resolved' FOR SHARE)
		OR EXISTS (SELECT 1 FROM calls WHERE tenant_id = ? AND active_conversation = ?)`, tenant, id, tenant, id).Scan(&busy); err != nil || busy {
		return false, err
	}
	var current []byte
	err = tx.QueryRowContext(ctx, `SELECT sha256 FROM conversation_archives WHERE tenant_id = ? AND conversation_id = ?`,
		tenant, id).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if string(current) != string(archive.sum) {
		return false, nil // archived while we read; the next round sees it
	}

	queue := func(kind, key string) error {
		deletion, err := s.nextBusinessID()
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO object_deletions (id, kind, object_key, created_at, created_by)
			VALUES (?, ?, ?, UTC_TIMESTAMP(6), 0)`, deletion, kind, key)
		return err
	}
	err = eachRow(ctx, tx, `SELECT object_id, legacy_object_key FROM conversation_attachments
		WHERE tenant_id = ? AND conversation_id = ?`, []any{tenant, id}, func(rows *sql.Rows) error {
		var object guid.ID
		var legacy sql.NullString
		if err := rows.Scan(&object, &legacy); err != nil {
			return err
		}
		attachments = append(attachments, attachmentObjectKey(object, legacy))
		return nil
	})
	if err != nil {
		return false, err
	}
	for _, key := range attachments {
		if err := queue("attachment", key); err != nil {
			return false, err
		}
	}
	if archive.key != "" {
		if err := queue("archive", archive.key); err != nil {
			return false, err
		}
	}

	// Children before parents, following the foreign keys.
	pair := []any{tenant, id}
	for _, step := range []struct {
		statement string
		args      []any
	}{
		{`DELETE FROM push_outbox WHERE tenant_id = ? AND (conversation_id = ?
			OR call_id IN (SELECT id FROM calls WHERE tenant_id = ? AND conversation_id = ?))`, []any{tenant, id, tenant, id}},
		{`DELETE FROM support_ticket_events WHERE tenant_id = ?
			AND ticket_id IN (SELECT id FROM support_tickets WHERE tenant_id = ? AND conversation_id = ?)`, []any{tenant, tenant, id}},
		{"DELETE FROM support_tickets WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM calls WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_attachments WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM inbound_email_messages WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM outbound_email_messages WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM messages WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_contacts WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_contexts WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_reads WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_transfers WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM email_conversations WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_archives WHERE tenant_id = ? AND conversation_id = ?", pair},
		{"DELETE FROM conversation_legacy_keys WHERE tenant_id = ? AND new_id = ?", pair},
		{"DELETE FROM conversations WHERE tenant_id = ? AND id = ?", pair},
	} {
		if _, err := tx.ExecContext(ctx, step.statement, step.args...); err != nil {
			return false, fmt.Errorf("%.40s: %w", step.statement, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if archive.key != "" {
		s.archive.cache.remove(archive.key)
	}
	return true, nil
}

// drainObjectDeletions removes queued objects. A failed delete stays queued
// and is retried next round; a missing object counts as deleted.
func (s *Service) drainObjectDeletions(ctx context.Context, logger *slog.Logger) (int, error) {
	type deletion struct {
		id        guid.ID
		kind, key string
	}
	var queued []deletion
	err := eachRow(ctx, s.db, `SELECT id, kind, object_key FROM object_deletions ORDER BY attempts, id LIMIT ?`,
		[]any{deletionBatch}, func(rows *sql.Rows) error {
			var item deletion
			if err := rows.Scan(&item.id, &item.kind, &item.key); err != nil {
				return err
			}
			queued = append(queued, item)
			return nil
		})
	if err != nil || len(queued) == 0 {
		return 0, err
	}
	removed := 0
	var failure error
	for _, item := range queued {
		if ctx.Err() != nil {
			break
		}
		var err error
		switch {
		case item.kind == "archive" && s.archive.store != nil:
			err = s.archive.store.DeleteArchive(ctx, item.key)
		case item.kind == "attachment" && s.attachments != nil:
			err = s.attachments.Delete(ctx, item.key)
		default:
			err = fmt.Errorf("no store for %s objects", item.kind)
		}
		if err == nil {
			_, err = s.db.ExecContext(ctx, "DELETE FROM object_deletions WHERE id = ?", item.id)
		}
		if err != nil {
			failure = err
			logger.Warn("object deletion failed", "kind", item.kind, "key", item.key, "error", err)
			_, _ = s.db.ExecContext(ctx, "UPDATE object_deletions SET attempts = attempts + 1 WHERE id = ?", item.id)
			continue
		}
		removed++
		s.archive.purgedObjects.Add(1)
	}
	return removed, failure
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
