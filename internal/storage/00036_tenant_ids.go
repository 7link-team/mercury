package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
)

func tenantIDMigration() *goose.Migration {
	return goose.NewGoMigration(36, &goose.GoFunc{RunDB: migrateTenantIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the tenant ID migration")
		}})
}

type tenantForeignKey struct {
	table, name, columns, target, targetColumns, updateRule, deleteRule string
}

func migrateTenantIDs(ctx context.Context, db *sql.DB) error {
	tenantTables := []string{
		"actors", "agent_shifts", "calls", "chat_sessions", "conversation_attachments",
		"conversation_reads", "conversation_transfers", "conversations", "email_conversations",
		"inbound_email_messages", "knowledge_articles", "messages", "outbound_email_messages", "push_outbox",
		"requester_identities", "staff_accounts", "staff_invitations", "support_queue_legacy_keys",
		"support_queue_members", "support_queues", "support_ticket_events", "support_tickets", "ticket_sla_policies",
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS migration_36_tenant_ids (
		legacy_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
		new_id BIGINT NOT NULL UNIQUE
	) ENGINE=InnoDB`); err != nil {
		return err
	}
	if err := allocateLegacyTenantIDs(ctx, db); err != nil {
		return err
	}
	keys, err := loadTenantForeignKeys(ctx, db)
	if err != nil {
		return err
	}

	type column struct{ table, name string }
	var pending []column
	for _, table := range append([]string{"tenants"}, tenantTables...) {
		name := "tenant_id"
		if table == "tenants" {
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
			if _, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s t JOIN migration_36_tenant_ids m ON m.legacy_id = t.%s
				SET t.%s = CAST(m.new_id AS CHAR)`, c.table, c.name, c.name)); err != nil {
				return err
			}
			if _, err := db.ExecContext(ctx, "ALTER TABLE "+c.table+" MODIFY COLUMN "+c.name+" BIGINT NOT NULL"); err != nil {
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
	if _, err := db.ExecContext(ctx, `UPDATE realtime_outbox e JOIN migration_36_tenant_ids m
		ON e.channel_name = CONCAT('queue:', m.legacy_id)
		OR (LEFT(e.channel_name, 5) = 'user:' AND SUBSTRING_INDEX(SUBSTRING(e.channel_name, 6), ':', 1) = m.legacy_id)
		SET e.channel_name = CASE WHEN LEFT(e.channel_name, 6) = 'queue:' THEN CONCAT('queue:', m.new_id)
			ELSE CONCAT('user:', m.new_id, ':', SUBSTRING_INDEX(e.channel_name, ':', -1)) END`); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP TABLE migration_36_tenant_ids, migration_36_tenant_fks")
	return err
}

// Save definitions before the first ALTER because MySQL commits DDL independently.
// Also capture inbound references so MySQL validates every restored constraint.
func loadTenantForeignKeys(ctx context.Context, db *sql.DB) ([]tenantForeignKey, error) {
	return loadMigrationForeignKeys(ctx, db, "migration_36_tenant_fks",
		"SUM(k.COLUMN_NAME = 'tenant_id') > 0 OR SUM(k.REFERENCED_TABLE_NAME = 'tenants' AND k.REFERENCED_COLUMN_NAME = 'id') > 0")
}

func loadMigrationForeignKeys(ctx context.Context, db *sql.DB, catalog, predicate string) ([]tenantForeignKey, error) {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS `+catalog+` ENGINE=InnoDB AS
		SELECT CONCAT(CHAR(96), REPLACE(k.TABLE_NAME, CHAR(96), REPEAT(CHAR(96), 2)), CHAR(96)) AS source_table,
			CONCAT(CHAR(96), REPLACE(k.CONSTRAINT_NAME, CHAR(96), REPEAT(CHAR(96), 2)), CHAR(96)) AS fk_name,
			GROUP_CONCAT(CONCAT(CHAR(96), REPLACE(k.COLUMN_NAME, CHAR(96), REPEAT(CHAR(96), 2)), CHAR(96)) ORDER BY k.ORDINAL_POSITION) AS source_columns,
			CONCAT(CHAR(96), REPLACE(k.REFERENCED_TABLE_NAME, CHAR(96), REPEAT(CHAR(96), 2)), CHAR(96)) AS target_table,
			GROUP_CONCAT(CONCAT(CHAR(96), REPLACE(k.REFERENCED_COLUMN_NAME, CHAR(96), REPEAT(CHAR(96), 2)), CHAR(96)) ORDER BY k.ORDINAL_POSITION) AS target_columns,
			r.UPDATE_RULE AS update_rule, r.DELETE_RULE AS delete_rule
		FROM information_schema.KEY_COLUMN_USAGE k
		JOIN information_schema.REFERENTIAL_CONSTRAINTS r
		  ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND r.TABLE_NAME = k.TABLE_NAME
		WHERE k.TABLE_SCHEMA = DATABASE() AND k.REFERENCED_TABLE_SCHEMA = DATABASE()
		GROUP BY k.TABLE_NAME, k.CONSTRAINT_NAME, k.REFERENCED_TABLE_NAME, r.UPDATE_RULE, r.DELETE_RULE
		HAVING `+predicate); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT source_table, fk_name, source_columns, target_table, target_columns, update_rule, delete_rule FROM "+catalog+" ORDER BY source_table, fk_name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []tenantForeignKey
	for rows.Next() {
		var key tenantForeignKey
		if err := rows.Scan(&key.table, &key.name, &key.columns, &key.target, &key.targetColumns, &key.updateRule, &key.deleteRule); err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func (k tenantForeignKey) exists(ctx context.Context, db *sql.DB) (bool, error) {
	unquote := func(name string) string { return strings.ReplaceAll(name[1:len(name)-1], "``", "`") }
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.REFERENTIAL_CONSTRAINTS
		WHERE CONSTRAINT_SCHEMA = DATABASE() AND TABLE_NAME = ? AND CONSTRAINT_NAME = ?)`,
		unquote(k.table), unquote(k.name)).Scan(&exists)
	return exists, err
}

func allocateLegacyTenantIDs(ctx context.Context, db *sql.DB) (err error) {
	rows, err := db.QueryContext(ctx, `SELECT t.id FROM tenants t
		LEFT JOIN migration_36_tenant_ids m ON m.legacy_id = CAST(t.id AS CHAR CHARACTER SET ascii) COLLATE ascii_bin
		WHERE m.legacy_id IS NULL AND NOT (REGEXP_LIKE(CAST(t.id AS CHAR), '^[1-9][0-9]{0,18}$', 'c')
			AND (CHAR_LENGTH(t.id) < 19 OR CAST(t.id AS CHAR) <= '9223372036854775807')) ORDER BY t.id`)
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
		var legacy string
		if err := rows.Scan(&legacy); err != nil {
			return err
		}
		for {
			id, err := runtime.IDs.Next()
			if err != nil {
				return err
			}
			var exists bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tenants WHERE id = CAST(? AS CHAR))
				OR EXISTS(SELECT 1 FROM migration_36_tenant_ids WHERE new_id = ?)`, id, id).Scan(&exists); err != nil {
				return err
			}
			if exists {
				continue
			}
			if _, err := db.ExecContext(ctx, "INSERT INTO migration_36_tenant_ids VALUES (?, ?)", legacy, id); err != nil {
				return err
			}
			break
		}
		if !rows.Next() {
			return rows.Err()
		}
	}
}
