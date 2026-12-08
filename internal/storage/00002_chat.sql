-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS actors (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    role ENUM('guest','agent') NOT NULL,
    PRIMARY KEY (tenant_id, id),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS chat_sessions (
    token_hash BINARY(32) NOT NULL PRIMARY KEY,
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    actor_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    KEY chat_sessions_expiry (expires_at),
    FOREIGN KEY (tenant_id, actor_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;
CREATE TABLE IF NOT EXISTS conversations (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    requester_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    agent_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    request_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    subject VARCHAR(160) NOT NULL,
    last_seq BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (tenant_id, id),
    UNIQUE KEY conversation_request (tenant_id, requester_id, request_key),
    KEY conversation_queue (tenant_id, agent_id, created_at, id),
    KEY conversation_requester (tenant_id, requester_id, created_at, id),
    FOREIGN KEY (tenant_id, requester_id) REFERENCES actors(tenant_id, id),
    FOREIGN KEY (tenant_id, agent_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS messages (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    seq BIGINT NOT NULL,
    author_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    body TEXT NOT NULL,
    created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (tenant_id, conversation_id, seq),
    UNIQUE KEY message_request (tenant_id, conversation_id, author_id, request_key),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
    FOREIGN KEY (tenant_id, author_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
