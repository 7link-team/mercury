-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS calls (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    caller_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    callee_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    request_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    provider VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    provider_version VARCHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    state ENUM('ringing','accepted','declined','ended','expired') NOT NULL,
    deadline TIMESTAMP(6) NOT NULL,
    created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    active_conversation CHAR(36) CHARACTER SET ascii COLLATE ascii_bin
        GENERATED ALWAYS AS (CASE WHEN state IN ('ringing','accepted') THEN conversation_id END) STORED,
    PRIMARY KEY (tenant_id, id),
    UNIQUE KEY call_request (tenant_id, conversation_id, caller_id, request_key),
    UNIQUE KEY call_active (tenant_id, active_conversation),
    KEY call_history (tenant_id, conversation_id, created_at, id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
    FOREIGN KEY (tenant_id, caller_id) REFERENCES actors(tenant_id, id),
    FOREIGN KEY (tenant_id, callee_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;
