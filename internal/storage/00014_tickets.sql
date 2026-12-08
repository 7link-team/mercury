-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS support_tickets (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    queue_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    subject VARCHAR(160) NOT NULL,
    status ENUM('open','pending','resolved') NOT NULL DEFAULT 'open',
    revision BIGINT NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, id),
    UNIQUE KEY ticket_conversation (tenant_id, conversation_id),
    KEY ticket_queue_status (tenant_id, queue_id, status, id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
    FOREIGN KEY (tenant_id, queue_id) REFERENCES support_queues(tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS support_ticket_events (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ticket_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    revision BIGINT NOT NULL,
    actor_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    status ENUM('open','pending','resolved') NOT NULL,
    occurred_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    occurred_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, ticket_id, revision),
    FOREIGN KEY (tenant_id, ticket_id) REFERENCES support_tickets(tenant_id, id),
    FOREIGN KEY (tenant_id, actor_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;
