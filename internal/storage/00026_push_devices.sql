-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS push_devices (
    session_hash BINARY(32) NOT NULL,
    installation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    platform ENUM('apns','pushkit','fcm') NOT NULL,
    device_token VARBINARY(4096) NOT NULL,
    device_token_hash BINARY(32) NOT NULL,
    PRIMARY KEY (session_hash, installation_id, platform),
    UNIQUE KEY push_provider_token (platform, device_token_hash),
    FOREIGN KEY (session_hash) REFERENCES chat_sessions(token_hash) ON DELETE CASCADE
) ENGINE=InnoDB;
