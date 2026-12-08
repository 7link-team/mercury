-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS support_queues (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    name VARCHAR(100) NOT NULL,
    PRIMARY KEY (tenant_id, id),
    UNIQUE KEY queue_name (tenant_id, name),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS support_queue_members (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    queue_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    agent_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    PRIMARY KEY (tenant_id, queue_id, agent_id),
    KEY queue_member (tenant_id, agent_id, queue_id),
    FOREIGN KEY (tenant_id, queue_id) REFERENCES support_queues(tenant_id, id),
    FOREIGN KEY (tenant_id, agent_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;

ALTER TABLE conversations
    ADD COLUMN queue_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD KEY conversation_named_queue (tenant_id, queue_id, agent_id, closed_at, created_at),
    ADD FOREIGN KEY (tenant_id, queue_id) REFERENCES support_queues(tenant_id, id);
