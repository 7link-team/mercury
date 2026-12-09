-- +goose Up
ALTER TABLE actors
    ADD COLUMN last_seen_at DATETIME(6) NULL,
    ADD COLUMN last_seen_by BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE actors
    DROP COLUMN last_seen_by,
    DROP COLUMN last_seen_at;
