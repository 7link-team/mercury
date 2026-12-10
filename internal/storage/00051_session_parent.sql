-- +goose Up
-- A session redeemed from a hand-off code remembers the session that issued
-- the code, so signing out of that session ends it too. Sessions issued by an
-- earlier release have no parent and end only on their own.
ALTER TABLE chat_sessions ADD COLUMN parent_hash BINARY(32) NULL, ALGORITHM=INSTANT;
ALTER TABLE chat_sessions ADD KEY chat_session_parent (parent_hash), ALGORITHM=INPLACE, LOCK=NONE;

-- +goose Down
ALTER TABLE chat_sessions DROP KEY chat_session_parent, DROP COLUMN parent_hash;
