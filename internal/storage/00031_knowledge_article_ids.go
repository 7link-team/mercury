package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
	"sevenlink.im/pkg/guid"
)

func knowledgeArticleIDMigration() *goose.Migration {
	return goose.NewGoMigration(31, &goose.GoFunc{RunDB: migrateKnowledgeArticleIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the knowledge article ID migration")
		}})
}

// Existing replicas must be stopped for this migration. The old and new schemas
// disagree on the type of id, and old replicas can still write opaque IDs.
func migrateKnowledgeArticleIDs(ctx context.Context, db *sql.DB) error {
	var idType string
	err := db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'knowledge_articles' AND COLUMN_NAME = 'id'`).Scan(&idType)
	if err != nil {
		return err
	}
	if idType == "bigint" {
		// The atomic rename may have succeeded on an earlier attempt.
		_, err = db.ExecContext(ctx, "DROP TABLE IF EXISTS knowledge_articles_before_31")
		return err
	}
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS knowledge_articles_next"); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE knowledge_articles_next (
		tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
		id BIGINT NOT NULL,
		legacy_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
		revision BIGINT NOT NULL DEFAULT 1,
		draft_title VARCHAR(160) NOT NULL,
		draft_body TEXT NOT NULL,
		live_title VARCHAR(160) NULL,
		live_body TEXT NULL,
		PRIMARY KEY (tenant_id, id),
		UNIQUE KEY (tenant_id, legacy_key),
		FOREIGN KEY (tenant_id) REFERENCES tenants(id)
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`); err != nil {
		return err
	}
	const decimal = `REGEXP_LIKE(id, '^[1-9][0-9]{0,18}$', 'c')
		AND (CHAR_LENGTH(id) < 19 OR id <= '9223372036854775807')`
	if _, err := db.ExecContext(ctx, `INSERT INTO knowledge_articles_next
		(tenant_id, id, revision, draft_title, draft_body, live_title, live_body)
		SELECT tenant_id, CAST(id AS SIGNED), revision, draft_title, draft_body, live_title, live_body
		FROM knowledge_articles WHERE `+decimal); err != nil {
		return err
	}
	if err := copyLegacyKnowledgeArticles(ctx, db, decimal); err != nil {
		return err
	}

	var sameCount bool
	err = db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM knowledge_articles)
		= (SELECT COUNT(*) FROM knowledge_articles_next)`).Scan(&sameCount)
	if err != nil {
		return err
	}
	if !sameCount {
		return errors.New("knowledge article count changed during migration")
	}
	if _, err := db.ExecContext(ctx, `RENAME TABLE knowledge_articles TO knowledge_articles_before_31,
		knowledge_articles_next TO knowledge_articles`); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DROP TABLE knowledge_articles_before_31")
	return err
}

func copyLegacyKnowledgeArticles(ctx context.Context, db *sql.DB, decimal string) (err error) {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM knowledge_articles WHERE NOT (`+decimal+`))`).Scan(&exists); err != nil || !exists {
		return err
	}
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, runtime.Close()) }()

	var lastTenant, lastID string
	for {
		rows, err := db.QueryContext(ctx, `SELECT tenant_id, id FROM knowledge_articles
			WHERE (tenant_id > ? OR (tenant_id = ? AND id > ?)) AND NOT (`+decimal+`)
			ORDER BY tenant_id, id LIMIT 500`, lastTenant, lastTenant, lastID)
		if err != nil {
			return err
		}
		type legacyArticle struct{ tenant, key string }
		var batch []legacyArticle
		for rows.Next() {
			var row legacyArticle
			if err := rows.Scan(&row.tenant, &row.key); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, row)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if len(batch) == 0 {
			return nil
		}
		for _, row := range batch {
			id, err := runtime.IDs.Next()
			if err != nil {
				return fmt.Errorf("allocate knowledge article ID: %w", err)
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO knowledge_articles_next
				(tenant_id, id, legacy_key, revision, draft_title, draft_body, live_title, live_body)
				SELECT tenant_id, ?, id, revision, draft_title, draft_body, live_title, live_body
				FROM knowledge_articles WHERE tenant_id = ? AND id = ?`, guid.ID(id), row.tenant, row.key); err != nil {
				return err
			}
			lastTenant, lastID = row.tenant, row.key
		}
	}
}
