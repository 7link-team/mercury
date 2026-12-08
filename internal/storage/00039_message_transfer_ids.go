package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
)

func messageIDMigration() *goose.Migration {
	return goose.NewGoMigration(39, &goose.GoFunc{RunDB: migrateMessageAndTransferIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the message and transfer ID migration")
		}})
}

func migrateMessageAndTransferIDs(ctx context.Context, db *sql.DB) (err error) {
	var messageNullable, transferExtra string
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(IS_NULLABLE), '') FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'messages' AND COLUMN_NAME = 'id'`).Scan(&messageNullable); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, `SELECT EXTRA FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'conversation_transfers' AND COLUMN_NAME = 'id'`).Scan(&transferExtra); err != nil {
		return err
	}
	if messageNullable == "NO" && transferExtra == "" {
		return nil
	}
	if messageNullable == "" {
		if _, err := db.ExecContext(ctx, "ALTER TABLE messages ADD COLUMN id BIGINT NULL, ADD UNIQUE KEY message_id (id)"); err != nil {
			return err
		}
	}
	if transferExtra == "auto_increment" {
		var staged bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'conversation_transfers'
			AND COLUMN_NAME = 'snowflake_id')`).Scan(&staged); err != nil {
			return err
		}
		if !staged {
			if _, err := db.ExecContext(ctx, "ALTER TABLE conversation_transfers ADD COLUMN snowflake_id BIGINT NULL, ADD UNIQUE KEY (snowflake_id)"); err != nil {
				return err
			}
		}
	}

	runtime, err := platform.Open(ctx, db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, runtime.Close()) }()
	if messageNullable != "NO" {
		err := backfillSnowflakes(ctx, db, runtime.IDs.Next,
			"SELECT tenant_id, conversation_id, seq FROM messages WHERE id IS NULL ORDER BY tenant_id, conversation_id, seq",
			"UPDATE messages SET id = ? WHERE tenant_id = ? AND conversation_id = ? AND seq = ? AND id IS NULL", 3)
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, "ALTER TABLE messages MODIFY COLUMN id BIGINT NOT NULL"); err != nil {
			return err
		}
	}
	if transferExtra == "auto_increment" {
		if err := backfillSnowflakes(ctx, db, runtime.IDs.Next, "SELECT id FROM conversation_transfers WHERE snowflake_id IS NULL ORDER BY id",
			"UPDATE conversation_transfers SET snowflake_id = ? WHERE id = ? AND snowflake_id IS NULL", 1); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `ALTER TABLE conversation_transfers DROP PRIMARY KEY, DROP COLUMN id,
			CHANGE COLUMN snowflake_id id BIGINT NOT NULL, ADD PRIMARY KEY (id), DROP INDEX snowflake_id`); err != nil {
			return err
		}
	}
	return nil
}

func backfillSnowflakes(ctx context.Context, db *sql.DB, next func() (int64, error), selectSQL, updateSQL string, columns int) error {
	rows, err := db.QueryContext(ctx, selectSQL)
	if err != nil {
		return err
	}
	defer rows.Close()
	keys := make([]int64, columns)
	dest := make([]any, columns)
	args := make([]any, columns+1)
	for i := range keys {
		dest[i] = &keys[i]
	}
	var tx *sql.Tx
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	const batchSize = 500
	pending := 0
	for rows.Next() {
		if tx == nil {
			tx, err = db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
		}
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		id, err := next()
		if err != nil {
			return err
		}
		args[0] = id
		for i, key := range keys {
			args[i+1] = key
		}
		if _, err := tx.ExecContext(ctx, updateSQL, args...); err != nil {
			return err
		}
		pending++
		if pending == batchSize {
			if err := tx.Commit(); err != nil {
				return err
			}
			tx = nil
			pending = 0
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if tx != nil {
		return tx.Commit()
	}
	return nil
}
