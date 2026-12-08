-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS agent_presence (
    token_hash BINARY(32) NOT NULL PRIMARY KEY,
    valid_until TIMESTAMP NOT NULL,
    FOREIGN KEY (token_hash) REFERENCES chat_sessions(token_hash) ON DELETE CASCADE
) ENGINE=InnoDB;

ALTER TABLE actors ADD COLUMN capacity SMALLINT UNSIGNED NOT NULL DEFAULT 10,
    ADD CONSTRAINT actor_capacity_range CHECK (capacity BETWEEN 1 AND 100);
