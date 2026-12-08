-- +goose NO TRANSACTION
-- +goose Up
CREATE TABLE IF NOT EXISTS ticket_sla_policies (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    queue_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    resolution_minutes INT NOT NULL,
    PRIMARY KEY (tenant_id, queue_key),
    FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CHECK (resolution_minutes BETWEEN 0 AND 43200)
) ENGINE=InnoDB;

ALTER TABLE support_tickets
    ADD COLUMN sla_minutes INT NOT NULL DEFAULT 0,
    ADD COLUMN sla_due_at DATETIME(6) NULL,
    ADD COLUMN sla_due_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN sla_resolved_at DATETIME(6) NULL,
    ADD COLUMN sla_resolved_by BIGINT NOT NULL DEFAULT 0,
    ADD KEY ticket_sla_due (tenant_id, sla_resolved_at, sla_due_at, id);

ALTER TABLE support_ticket_events
    ADD COLUMN sla_due_at DATETIME(6) NULL,
    ADD COLUMN sla_due_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN sla_resolved_at DATETIME(6) NULL,
    ADD COLUMN sla_resolved_by BIGINT NOT NULL DEFAULT 0;
