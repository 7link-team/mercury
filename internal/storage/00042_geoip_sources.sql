-- +goose Up
ALTER TABLE conversation_contexts
    ADD COLUMN geo_sources VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER city,
    ADD COLUMN geo_checked TINYINT UNSIGNED NOT NULL DEFAULT 0 AFTER geo_sources;

-- +goose Down
ALTER TABLE conversation_contexts
    DROP COLUMN geo_checked,
    DROP COLUMN geo_sources;
