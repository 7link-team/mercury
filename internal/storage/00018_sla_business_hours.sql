-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE ticket_sla_policies ADD COLUMN business_hours JSON NULL;
ALTER TABLE support_tickets ADD COLUMN sla_business_hours JSON NULL;
