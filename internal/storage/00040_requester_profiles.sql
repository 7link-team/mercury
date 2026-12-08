-- +goose Up
ALTER TABLE requester_identities
    ADD COLUMN shop VARCHAR(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,
    ADD COLUMN display_name VARCHAR(160) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL;

-- +goose Down
ALTER TABLE requester_identities
    DROP COLUMN display_name,
    DROP COLUMN shop;
