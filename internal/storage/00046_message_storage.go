package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"
)

// messageStorageMigration adds the archive tables and drops the two messages
// indexes no query uses. Every statement is either a new table or an online
// ALTER (ALGORITHM=INPLACE, LOCK=NONE): MySQL refuses rather than blocking
// writes, so the migration never needs a maintenance window.
func messageStorageMigration() *goose.Migration {
	return goose.NewGoMigration(46, &goose.GoFunc{RunDB: upMessageStorage}, &goose.GoFunc{RunDB: downMessageStorage})
}

const createArchiveTables = `CREATE TABLE IF NOT EXISTS conversation_archives (
    tenant_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    object_key VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_count INT NOT NULL,
    last_seq BIGINT NOT NULL,
    bytes BIGINT NOT NULL,
    sha256 BINARY(32) NOT NULL,
    archived_at DATETIME(6) NOT NULL,
    archived_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, conversation_id),
    CONSTRAINT conversation_archive_conversation FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

const createRetentionRuns = `CREATE TABLE IF NOT EXISTS retention_runs (
    id BIGINT NOT NULL,
    started_at DATETIME(6) NOT NULL,
    started_by BIGINT NOT NULL DEFAULT 0,
    finished_at DATETIME(6) NULL,
    finished_by BIGINT NOT NULL DEFAULT 0,
    conversations INT NOT NULL DEFAULT 0,
    objects INT NOT NULL DEFAULT 0,
    error VARCHAR(500) NULL,
    PRIMARY KEY (id),
    KEY retention_run_started (started_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

// object_deletions is an outbox: the transaction that deletes rows also
// queues the objects they pointed to, and a job removes the objects after the
// commit. A row is never left pointing at a deleted object.
const createObjectDeletions = `CREATE TABLE IF NOT EXISTS object_deletions (
    id BIGINT NOT NULL,
    kind VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    object_key VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    attempts INT NOT NULL DEFAULT 0,
    created_at DATETIME(6) NOT NULL,
    created_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

func upMessageStorage(ctx context.Context, db *sql.DB) error {
	for _, statement := range []string{createArchiveTables, createRetentionRuns, createObjectDeletions} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if exists, err := indexExists(ctx, db, "messages", "message_id"); err != nil {
		return err
	} else if exists {
		if _, err := db.ExecContext(ctx, "ALTER TABLE messages DROP INDEX message_id, ALGORITHM=INPLACE, LOCK=NONE"); err != nil {
			return err
		}
	}
	// The author key's name depends on how the table was created, so look it up.
	var key string
	err := db.QueryRowContext(ctx, `SELECT CONSTRAINT_NAME FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'messages' AND COLUMN_NAME = 'author_id'
		AND REFERENCED_TABLE_NAME = 'actors' LIMIT 1`).Scan(&key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if key != "" {
		if _, err := db.ExecContext(ctx, "ALTER TABLE messages DROP FOREIGN KEY `"+key+"`, ALGORITHM=INPLACE, LOCK=NONE"); err != nil {
			return err
		}
	}
	// The index that only served the key starts with (tenant_id, author_id).
	rows, err := db.QueryContext(ctx, `SELECT INDEX_NAME FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'messages' AND SEQ_IN_INDEX = 2 AND COLUMN_NAME = 'author_id'
		AND INDEX_NAME IN (SELECT INDEX_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE()
			AND TABLE_NAME = 'messages' AND SEQ_IN_INDEX = 1 AND COLUMN_NAME = 'tenant_id')
		AND INDEX_NAME NOT IN (SELECT INDEX_NAME FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE()
			AND TABLE_NAME = 'messages' AND SEQ_IN_INDEX = 3)`)
	if err != nil {
		return err
	}
	var indexes []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		indexes = append(indexes, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, name := range indexes {
		if _, err := db.ExecContext(ctx, "ALTER TABLE messages DROP INDEX `"+name+"`, ALGORITHM=INPLACE, LOCK=NONE"); err != nil {
			return err
		}
	}
	return nil
}

func downMessageStorage(ctx context.Context, db *sql.DB) error {
	var archived int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM conversation_archives").Scan(&archived); err != nil {
		return err
	}
	if archived > 0 {
		return fmt.Errorf("%d conversations are archived in object storage; restore a pre-upgrade backup to roll back", archived)
	}
	for _, statement := range []string{
		"DROP TABLE object_deletions",
		"DROP TABLE retention_runs",
		"DROP TABLE conversation_archives",
		"ALTER TABLE messages ADD UNIQUE KEY message_id (id)",
		"ALTER TABLE messages ADD KEY message_author (tenant_id, author_id)",
		"ALTER TABLE messages ADD CONSTRAINT message_author FOREIGN KEY (tenant_id, author_id) REFERENCES actors (tenant_id, id)",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func indexExists(ctx context.Context, db *sql.DB, table, index string) (bool, error) {
	var count int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?`, table, index).Scan(&count)
	return count > 0, err
}
