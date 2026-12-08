-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE ticket_sla_policies
    ADD COLUMN first_response_minutes INT NOT NULL DEFAULT 0,
    ADD CHECK (first_response_minutes BETWEEN 0 AND 43200);

ALTER TABLE conversations
    ADD COLUMN first_response_due_at DATETIME(6) NULL,
    ADD COLUMN first_response_due_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN first_response_at DATETIME(6) NULL,
    ADD COLUMN first_response_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN first_response_seq BIGINT NULL;
