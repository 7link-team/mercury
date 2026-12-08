package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
	"sevenlink.im/pkg/guid"
)

func attachmentIDMigration() *goose.Migration {
	return goose.NewGoMigration(32, &goose.GoFunc{RunDB: migrateAttachmentIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the attachment ID migration")
		}})
}

// Stop Mercury replicas before migrating. Historical object keys remain valid
// without renaming or copying objects in the bucket.
func migrateAttachmentIDs(ctx context.Context, db *sql.DB) error {
	var dataType string
	if err := db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'conversation_attachments'
		  AND COLUMN_NAME = 'object_id'`).Scan(&dataType); err != nil {
		return err
	}
	if dataType != "bigint" {
		if err := rebuildAttachments(ctx, db); err != nil {
			return err
		}
	}
	// The rename may have succeeded before Goose recorded the migration.
	_, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS conversation_attachments_before_32")
	return err
}

func rebuildAttachments(ctx context.Context, db *sql.DB) error {
	for _, query := range []string{
		"DROP TABLE IF EXISTS conversation_attachments_next",
		"CREATE TABLE conversation_attachments_next LIKE conversation_attachments",
		`ALTER TABLE conversation_attachments_next
			MODIFY COLUMN object_id BIGINT NOT NULL,
			ADD COLUMN legacy_object_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
			ADD FOREIGN KEY (tenant_id, conversation_id, message_seq)
				REFERENCES messages(tenant_id, conversation_id, seq)`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}

	const decimal = `REGEXP_LIKE(object_id, '^[1-9][0-9]{0,18}$', 'c')
		AND (CHAR_LENGTH(object_id) < 19 OR object_id <= '9223372036854775807')`
	const insert = `INSERT INTO conversation_attachments_next
		(object_id, legacy_object_key, tenant_id, conversation_id, message_seq,
		 file_name, kind, media_type, size_bytes, digest, created_at, created_by)
		SELECT `
	const fields = `, tenant_id, conversation_id, message_seq,
		file_name, kind, media_type, size_bytes, digest, created_at, created_by
		FROM conversation_attachments WHERE `
	if _, err := db.ExecContext(ctx, insert+"CAST(object_id AS SIGNED), NULL"+fields+decimal); err != nil {
		return err
	}

	if err := copyLegacyAttachments(ctx, db,
		"SELECT object_id FROM conversation_attachments WHERE NOT ("+decimal+") ORDER BY object_id",
		insert+"?, object_id"+fields+"object_id = ?"); err != nil {
		return err
	}

	var sameCount bool
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM conversation_attachments)
		= (SELECT COUNT(*) FROM conversation_attachments_next)`).Scan(&sameCount); err != nil {
		return err
	}
	if !sameCount {
		return errors.New("attachment count changed during migration")
	}
	_, err := db.ExecContext(ctx, `RENAME TABLE conversation_attachments TO conversation_attachments_before_32,
		conversation_attachments_next TO conversation_attachments`)
	return err
}

func copyLegacyAttachments(ctx context.Context, db *sql.DB, selectKeys, copyRow string) (err error) {
	rows, err := db.QueryContext(ctx, selectKeys)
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
		var key string
		if err := rows.Scan(&key); err != nil {
			return err
		}
		id, err := runtime.IDs.Next()
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, copyRow, guid.ID(id), key); err != nil {
			return err
		}
		if !rows.Next() {
			return rows.Err()
		}
	}
}
