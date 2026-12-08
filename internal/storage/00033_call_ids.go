package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
)

func callIDMigration() *goose.Migration {
	return goose.NewGoMigration(33, &goose.GoFunc{RunDB: migrateCallIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the call ID migration")
		}})
}

func migrateCallIDs(ctx context.Context, db *sql.DB) error {
	var idType string
	if err := db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'calls' AND COLUMN_NAME = 'id'`).Scan(&idType); err != nil {
		return err
	}
	if idType != "bigint" {
		if err := rebuildCalls(ctx, db); err != nil {
			return err
		}
	}

	// The multi-table rename may have completed before Goose saved the version.
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS push_outbox_before_33"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS calls_before_33")
	return err
}

func rebuildCalls(ctx context.Context, db *sql.DB) error {
	const decimal = `REGEXP_LIKE(id, '^[1-9][0-9]{0,18}$', 'c')
		AND (CHAR_LENGTH(id) < 19 OR id <= '9223372036854775807')`
	const insertCall = `INSERT INTO calls_next
		(tenant_id, id, legacy_call_key, conversation_id, caller_id, callee_id, request_key, provider,
		 provider_version, state, deadline, created_at, caller_session_hash, callee_session_hash)
		SELECT tenant_id, `
	const callFields = `, conversation_id, caller_id, callee_id, request_key, provider, provider_version,
		state, deadline, created_at, caller_session_hash, callee_session_hash FROM calls WHERE `
	for _, query := range []string{
		"DROP TABLE IF EXISTS push_outbox_next",
		"DROP TABLE IF EXISTS calls_next",
		"CREATE TABLE calls_next LIKE calls",
		`ALTER TABLE calls_next MODIFY COLUMN id BIGINT NOT NULL,
			ADD COLUMN legacy_call_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
			ADD UNIQUE KEY (tenant_id, legacy_call_key),
			ADD FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
			ADD FOREIGN KEY (tenant_id, caller_id) REFERENCES actors(tenant_id, id),
			ADD FOREIGN KEY (tenant_id, callee_id) REFERENCES actors(tenant_id, id)`,
		insertCall + "CAST(id AS SIGNED), NULL" + callFields + decimal,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}

	if err := copyLegacyCalls(ctx, db, decimal, insertCall+"?, id"+callFields+"tenant_id = ? AND id = ?"); err != nil {
		return err
	}
	for _, query := range []string{
		"CREATE TABLE push_outbox_next LIKE push_outbox",
		`ALTER TABLE push_outbox_next MODIFY COLUMN call_id BIGINT NULL,
			ADD FOREIGN KEY (session_hash, installation_id, platform)
				REFERENCES push_devices(session_hash, installation_id, platform) ON DELETE CASCADE,
			ADD FOREIGN KEY (tenant_id, conversation_id, message_seq) REFERENCES messages(tenant_id, conversation_id, seq),
			ADD FOREIGN KEY (tenant_id, call_id) REFERENCES calls_next(tenant_id, id)`,
		`INSERT INTO push_outbox_next
			(id, tenant_id, conversation_id, message_seq, session_hash, installation_id, platform,
			 device_token_hash, expires_at, expires_by, available_at, available_by, attempts, lease_id, call_id)
			SELECT p.id, p.tenant_id, p.conversation_id, p.message_seq, p.session_hash, p.installation_id,
				p.platform, p.device_token_hash, p.expires_at, p.expires_by, p.available_at, p.available_by,
				p.attempts, p.lease_id, COALESCE(legacy.id, numeric_call.id)
			FROM push_outbox p
			LEFT JOIN calls_next legacy ON legacy.tenant_id = p.tenant_id AND legacy.legacy_call_key = p.call_id
			LEFT JOIN calls_next numeric_call ON numeric_call.tenant_id = p.tenant_id
				AND numeric_call.id = CASE
					WHEN REGEXP_LIKE(p.call_id, '^[1-9][0-9]{0,18}$', 'c')
					  AND (CHAR_LENGTH(p.call_id) < 19 OR p.call_id <= '9223372036854775807')
					THEN CAST(p.call_id AS SIGNED)
				END
			WHERE p.call_id IS NULL OR COALESCE(legacy.id, numeric_call.id) IS NOT NULL`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}

	var complete bool
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM calls) = (SELECT COUNT(*) FROM calls_next)
		AND (SELECT COUNT(*) FROM push_outbox) = (SELECT COUNT(*) FROM push_outbox_next)`).Scan(&complete); err != nil {
		return err
	}
	if !complete {
		return errors.New("call or push outbox count changed during migration")
	}
	_, err := db.ExecContext(ctx, `RENAME TABLE push_outbox TO push_outbox_before_33, calls TO calls_before_33,
		calls_next TO calls, push_outbox_next TO push_outbox`)
	return err
}

func copyLegacyCalls(ctx context.Context, db *sql.DB, decimal, insert string) (err error) {
	rows, err := db.QueryContext(ctx, "SELECT tenant_id, id FROM calls WHERE NOT ("+decimal+") ORDER BY tenant_id, id")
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
		var tenantID, legacyID string
		if err := rows.Scan(&tenantID, &legacyID); err != nil {
			return err
		}
		id, err := runtime.IDs.Next()
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, insert, id, tenantID, legacyID); err != nil {
			return err
		}
		if !rows.Next() {
			return rows.Err()
		}
	}
}
