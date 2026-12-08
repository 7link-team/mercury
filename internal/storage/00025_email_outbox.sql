-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS outbound_email_messages (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    conversation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_seq BIGINT NOT NULL,
    mailbox VARCHAR(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    message_id VARBINARY(255) NOT NULL,
    in_reply_to VARBINARY(255) NOT NULL,
    state ENUM('queued','accepted','failed') NOT NULL DEFAULT 'queued',
    attempts INT NOT NULL DEFAULT 0,
    available_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    available_by BIGINT NOT NULL DEFAULT 0,
    lease_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    PRIMARY KEY (tenant_id, conversation_id, message_seq),
    UNIQUE KEY outbound_message_id (tenant_id, mailbox, message_id),
    KEY outbound_claim (state, available_at),
    FOREIGN KEY (tenant_id, conversation_id, message_seq) REFERENCES messages(tenant_id, conversation_id, seq)
) ENGINE=InnoDB;
