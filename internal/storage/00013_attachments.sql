-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS conversation_attachments (
    object_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_seq BIGINT NULL,
    file_name VARCHAR(180) NOT NULL,
    kind ENUM('file','voice') NOT NULL,
    media_type VARCHAR(32) CHARACTER SET ascii NOT NULL,
    size_bytes INT NOT NULL,
    digest BINARY(32) NOT NULL,
    created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    created_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (object_id),
    UNIQUE KEY message_attachment (tenant_id, conversation_id, message_seq),
    KEY uncommitted_attachments (message_seq, created_at, object_id),
    FOREIGN KEY (tenant_id, conversation_id, message_seq)
        REFERENCES messages(tenant_id, conversation_id, seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
