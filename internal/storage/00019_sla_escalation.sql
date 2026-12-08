-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE ticket_sla_policies ADD COLUMN escalate_overdue BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE conversations
    ADD COLUMN first_response_escalated_at DATETIME(6) NULL,
    ADD COLUMN first_response_escalated_by BIGINT NOT NULL DEFAULT 0,
    ADD KEY first_response_escalation (first_response_escalated_at, first_response_at, closed_at, first_response_due_at);

ALTER TABLE support_tickets
    ADD COLUMN sla_escalated_at DATETIME(6) NULL,
    ADD COLUMN sla_escalated_by BIGINT NOT NULL DEFAULT 0,
    ADD KEY resolution_escalation (sla_escalated_at, sla_resolved_at, sla_due_at);

ALTER TABLE support_ticket_events
    MODIFY COLUMN actor_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    MODIFY COLUMN event_kind ENUM('status','assignment','priority','note','sla_escalation') NOT NULL DEFAULT 'status';
