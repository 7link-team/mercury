-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS conversation_reads (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    actor_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    last_read_seq BIGINT NOT NULL,
    PRIMARY KEY (tenant_id, conversation_id, actor_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
    FOREIGN KEY (tenant_id, actor_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;
