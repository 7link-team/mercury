-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE actors ADD COLUMN schedule_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN schedule_revision BIGINT NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS agent_shifts (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    agent_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    starts_at DATETIME(6) NOT NULL,
    starts_by BIGINT NOT NULL DEFAULT 0,
    ends_at DATETIME(6) NOT NULL,
    ends_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, agent_id, starts_at),
    FOREIGN KEY (tenant_id, agent_id) REFERENCES actors(tenant_id, id),
    CHECK (starts_at < ends_at)
) ENGINE=InnoDB;
