-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS knowledge_articles (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    draft_title VARCHAR(160) NOT NULL,
    draft_body TEXT NOT NULL,
    live_title VARCHAR(160) NULL,
    live_body TEXT NULL,
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
