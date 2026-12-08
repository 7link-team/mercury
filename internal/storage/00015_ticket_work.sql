-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE support_tickets
    ADD COLUMN assignee_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD COLUMN priority ENUM('low','normal','high','urgent') NOT NULL DEFAULT 'normal',
    ADD KEY ticket_assignee (tenant_id, assignee_id, id),
    ADD FOREIGN KEY (tenant_id, assignee_id) REFERENCES actors(tenant_id, id);

ALTER TABLE support_ticket_events
    ADD COLUMN event_kind ENUM('status','assignment','priority','note') NOT NULL DEFAULT 'status',
    ADD COLUMN assignee_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD COLUMN priority ENUM('low','normal','high','urgent') NOT NULL DEFAULT 'normal',
    ADD COLUMN note VARCHAR(2000) NULL,
    ADD FOREIGN KEY (tenant_id, assignee_id) REFERENCES actors(tenant_id, id);
