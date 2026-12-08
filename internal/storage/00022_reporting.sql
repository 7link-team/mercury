-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE conversations
    ADD COLUMN first_assigned_at DATETIME(6) NULL,
    ADD COLUMN first_assigned_by BIGINT NOT NULL DEFAULT 0,
    ADD KEY conversation_report (tenant_id, created_at, queue_id);
