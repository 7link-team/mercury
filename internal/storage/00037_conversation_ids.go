package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
)

func conversationIDMigration() *goose.Migration {
	return goose.NewGoMigration(37, &goose.GoFunc{RunDB: migrateConversationIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the conversation ID migration")
		}})
}

func migrateConversationIDs(ctx context.Context, db *sql.DB) error {
	const catalog = "migration_37_conversation_fks"
	tables := []string{"conversations", "messages", "calls", "conversation_attachments", "conversation_reads",
		"conversation_transfers", "email_conversations", "inbound_email_messages", "outbound_email_messages",
		"push_outbox", "support_tickets"}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS conversation_legacy_keys (
		tenant_id BIGINT NOT NULL,
		legacy_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
		new_id BIGINT NOT NULL,
		PRIMARY KEY (tenant_id, legacy_id),
		UNIQUE KEY (tenant_id, new_id)
	) ENGINE=InnoDB`); err != nil {
		return err
	}
	if err := allocateLegacyConversationIDs(ctx, db); err != nil {
		return err
	}
	keys, err := loadMigrationForeignKeys(ctx, db, catalog,
		"SUM(k.COLUMN_NAME = 'conversation_id') > 0 OR SUM(k.REFERENCED_TABLE_NAME = 'conversations' AND k.REFERENCED_COLUMN_NAME = 'id') > 0")
	if err != nil {
		return err
	}

	type column struct{ table, name string }
	var pending []column
	for _, table := range tables {
		name := "conversation_id"
		if table == "conversations" {
			name = "id"
		}
		var kind string
		if err := db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, table, name).Scan(&kind); err != nil {
			return err
		}
		if kind != "bigint" {
			pending = append(pending, column{table, name})
		}
	}

	if len(pending) != 0 {
		for _, key := range keys {
			exists, err := key.exists(ctx, db)
			if err != nil {
				return err
			}
			if exists {
				if _, err := db.ExecContext(ctx, "ALTER TABLE "+key.table+" DROP FOREIGN KEY "+key.name); err != nil {
					return err
				}
			}
		}
		for _, c := range pending {
			if _, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s t JOIN conversation_legacy_keys m ON m.tenant_id = t.tenant_id AND m.legacy_id = t.%s
				SET t.%s = CAST(m.new_id AS CHAR)`, c.table, c.name, c.name)); err != nil {
				return err
			}
			query := "ALTER TABLE " + c.table + " MODIFY COLUMN " + c.name + " BIGINT NOT NULL"
			if c.table == "calls" {
				query += `, MODIFY COLUMN active_conversation BIGINT GENERATED ALWAYS AS
					(CASE WHEN state IN ('ringing','accepted') THEN conversation_id END) STORED`
			}
			if _, err := db.ExecContext(ctx, query); err != nil {
				return err
			}
		}
	}
	for _, key := range keys {
		exists, err := key.exists(ctx, db)
		if err != nil {
			return err
		}
		if !exists {
			query := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s(%s) ON UPDATE %s ON DELETE %s",
				key.table, key.name, key.columns, key.target, key.targetColumns, key.updateRule, key.deleteRule)
			if _, err := db.ExecContext(ctx, query); err != nil {
				return err
			}
		}
	}
	_, err = db.ExecContext(ctx, "DROP TABLE "+catalog)
	return err
}

func allocateLegacyConversationIDs(ctx context.Context, db *sql.DB) (err error) {
	rows, err := db.QueryContext(ctx, `SELECT t.tenant_id, t.id FROM conversations t
		LEFT JOIN conversation_legacy_keys m ON m.tenant_id = t.tenant_id AND m.legacy_id = CAST(t.id AS CHAR CHARACTER SET ascii) COLLATE ascii_bin
		WHERE m.legacy_id IS NULL AND NOT (REGEXP_LIKE(CAST(t.id AS CHAR), '^[1-9][0-9]{0,18}$', 'c')
			AND (CHAR_LENGTH(t.id) < 19 OR CAST(t.id AS CHAR) <= '9223372036854775807')) ORDER BY t.tenant_id, t.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		return rows.Err()
	}
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, runtime.Close()) }()
	for {
		var tenant int64
		var legacy string
		if err := rows.Scan(&tenant, &legacy); err != nil {
			return err
		}
		for {
			id, err := runtime.IDs.Next()
			if err != nil {
				return err
			}
			var exists bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM conversations WHERE tenant_id = ? AND id = CAST(? AS CHAR))
				OR EXISTS(SELECT 1 FROM conversation_legacy_keys WHERE tenant_id = ? AND new_id = ?)`, tenant, id, tenant, id).Scan(&exists); err != nil {
				return err
			}
			if exists {
				continue
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO conversation_legacy_keys VALUES (?, ?, ?)", tenant, legacy, id); err != nil {
				return err
			}
			break
		}
		if !rows.Next() {
			return rows.Err()
		}
	}
}
