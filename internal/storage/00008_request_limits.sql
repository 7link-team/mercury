-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS request_limits (
    bucket_hash BINARY(32) PRIMARY KEY,
    window_until TIMESTAMP NOT NULL,
    attempts SMALLINT UNSIGNED NOT NULL,
    KEY request_limits_expiry (window_until)
) ENGINE=InnoDB;
