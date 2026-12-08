-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE calls
    ADD COLUMN caller_session_hash BINARY(32) NULL,
    ADD COLUMN callee_session_hash BINARY(32) NULL;
