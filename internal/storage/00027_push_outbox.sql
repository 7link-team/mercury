-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS push_outbox (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_seq BIGINT NOT NULL,
    session_hash BINARY(32) NOT NULL,
    installation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    platform ENUM('apns','pushkit','fcm') NOT NULL,
    device_token_hash BINARY(32) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    expires_by BIGINT NOT NULL DEFAULT 0,
    available_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    available_by BIGINT NOT NULL DEFAULT 0,
    attempts INT NOT NULL DEFAULT 0,
    lease_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    KEY next_push (available_at, id),
    FOREIGN KEY (session_hash, installation_id, platform)
        REFERENCES push_devices(session_hash, installation_id, platform) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id, message_seq) REFERENCES messages(tenant_id, conversation_id, seq)
) ENGINE=InnoDB;
