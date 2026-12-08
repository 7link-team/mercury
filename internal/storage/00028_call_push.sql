-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE push_outbox
    MODIFY COLUMN message_seq BIGINT NULL,
    ADD COLUMN call_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD FOREIGN KEY (tenant_id, call_id) REFERENCES calls(tenant_id, id),
    ADD CHECK ((message_seq IS NULL) <> (call_id IS NULL));
