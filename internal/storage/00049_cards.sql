-- +goose Up
ALTER TABLE messages
    MODIFY kind ENUM('chat','bot','card') NOT NULL DEFAULT 'chat',
    ADD COLUMN card JSON NULL;

-- +goose Down
UPDATE messages SET kind = 'chat' WHERE kind = 'card';
ALTER TABLE messages
    DROP COLUMN card,
    MODIFY kind ENUM('chat','bot') NOT NULL DEFAULT 'chat';
