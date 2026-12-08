-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS email_conversations (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    mailbox VARCHAR(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    sender VARCHAR(254) COLLATE utf8mb4_bin NOT NULL,
    PRIMARY KEY (tenant_id, conversation_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS inbound_email_messages (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    mailbox VARCHAR(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_id VARBINARY(255) NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_seq BIGINT NOT NULL,
    payload_hash BINARY(32) NOT NULL,
    PRIMARY KEY (tenant_id, mailbox, message_id),
    FOREIGN KEY (tenant_id, conversation_id, message_seq) REFERENCES messages(tenant_id, conversation_id, seq)
) ENGINE=InnoDB;
