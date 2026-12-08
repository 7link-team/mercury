package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
)

func queueIDMigration() *goose.Migration {
	return goose.NewGoMigration(35, &goose.GoFunc{RunDB: migrateQueueIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the queue ID migration")
		}})
}

// Existing replicas must be stopped. The mapping survives interrupted DDL
// and remains available to resolve older client URLs and mailbox configuration.
func migrateQueueIDs(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS support_queue_legacy_keys (
		tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
		legacy_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
		queue_id BIGINT NOT NULL,
		PRIMARY KEY (tenant_id, legacy_key),
		UNIQUE KEY (tenant_id, queue_id)
	) ENGINE=InnoDB`); err != nil {
		return err
	}
	if err := allocateLegacyQueueIDs(ctx, db); err != nil {
		return err
	}

	columns := []struct {
		table, column, definition, fk string
		converted                     bool
	}{
		{table: "support_queues", column: "id", definition: "NOT NULL"},
		{table: "support_queue_members", column: "queue_id", definition: "NOT NULL", fk: "queue_member_queue"},
		{table: "conversations", column: "queue_id", definition: "NULL", fk: "conversation_support_queue"},
		{table: "support_tickets", column: "queue_id", definition: "NULL", fk: "ticket_support_queue"},
		{table: "chat_sessions", column: "requester_queue_id", definition: "NULL", fk: "chat_session_requester_queue"},
		{table: "ticket_sla_policies", column: "queue_key", definition: "NOT NULL"},
	}
	for i := range columns {
		c := &columns[i]
		var kind string
		err := db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, c.table, c.column).Scan(&kind)
		if err != nil {
			return err
		}
		c.converted = kind == "bigint"
		if c.converted || c.fk == "" {
			continue
		}
		fk, err := queueForeignKey(ctx, db, c.table, c.column)
		if err != nil {
			return err
		}
		if fk != "" {
			if _, err := db.ExecContext(ctx, "ALTER TABLE "+c.table+" DROP FOREIGN KEY `"+fk+"`"); err != nil {
				return err
			}
		}
	}
	for _, c := range columns {
		if c.converted {
			continue
		}
		if _, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s t JOIN support_queue_legacy_keys m
			ON m.tenant_id = t.tenant_id AND m.legacy_key = t.%s SET t.%s = CAST(m.queue_id AS CHAR)`,
			c.table, c.column, c.column)); err != nil {
			return err
		}
		if c.table == "ticket_sla_policies" {
			if _, err := db.ExecContext(ctx, "UPDATE ticket_sla_policies SET queue_key = '0' WHERE queue_key = ''"); err != nil {
				return err
			}
		}
		if _, err := db.ExecContext(ctx, "ALTER TABLE "+c.table+" MODIFY COLUMN "+c.column+" BIGINT "+c.definition); err != nil {
			return err
		}
	}
	for _, c := range columns {
		if c.fk == "" {
			continue
		}
		fk, err := queueForeignKey(ctx, db, c.table, c.column)
		if err != nil {
			return err
		}
		if fk == "" {
			_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (tenant_id, %s) REFERENCES support_queues(tenant_id, id)", c.table, c.fk, c.column))
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func queueForeignKey(ctx context.Context, db *sql.DB, table, column string) (string, error) {
	var name string
	err := db.QueryRowContext(ctx, `SELECT CONSTRAINT_NAME FROM information_schema.KEY_COLUMN_USAGE
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?
		  AND REFERENCED_TABLE_NAME = 'support_queues' AND REFERENCED_COLUMN_NAME = 'id'`,
		table, column).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func allocateLegacyQueueIDs(ctx context.Context, db *sql.DB) (err error) {
	// Inspect the textual representation so this can rerun after the parent
	// table already reached BIGINT.
	rows, err := db.QueryContext(ctx, `SELECT q.tenant_id, q.id FROM support_queues q
		LEFT JOIN support_queue_legacy_keys m ON m.tenant_id = q.tenant_id
		    AND m.legacy_key = CAST(q.id AS CHAR CHARACTER SET ascii) COLLATE ascii_bin
		WHERE m.legacy_key IS NULL AND NOT (
		    REGEXP_LIKE(CAST(q.id AS CHAR), '^[1-9][0-9]{0,18}$', 'c')
		    AND (CHAR_LENGTH(q.id) < 19 OR CAST(q.id AS CHAR) <= '9223372036854775807'))
		ORDER BY q.tenant_id, q.id`)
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
		var tenant, key string
		if err := rows.Scan(&tenant, &key); err != nil {
			return err
		}
		for {
			id, err := runtime.IDs.Next()
			if err != nil {
				return err
			}
			var used bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM support_queues WHERE tenant_id = ? AND id = CAST(? AS CHAR))
				OR EXISTS(SELECT 1 FROM support_queue_legacy_keys WHERE tenant_id = ? AND queue_id = ?)`,
				tenant, id, tenant, id).Scan(&used); err != nil {
				return err
			}
			if used {
				continue
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO support_queue_legacy_keys VALUES (?, ?, ?)", tenant, key, id); err != nil {
				return err
			}
			break
		}
		if !rows.Next() {
			return rows.Err()
		}
	}
}
