-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS conversation_transfers (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    from_agent_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    to_agent_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
    FOREIGN KEY (tenant_id, from_agent_id) REFERENCES actors(tenant_id, id),
    FOREIGN KEY (tenant_id, to_agent_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;

ALTER TABLE conversations
    ADD COLUMN closed_at TIMESTAMP(6) NULL,
    ADD COLUMN closed_by CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD FOREIGN KEY (tenant_id, closed_by) REFERENCES actors(tenant_id, id);
