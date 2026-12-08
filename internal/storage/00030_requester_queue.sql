-- +goose Up
ALTER TABLE chat_sessions
    ADD COLUMN requester_queue_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD CONSTRAINT chat_session_requester_queue
        FOREIGN KEY (tenant_id, requester_queue_id) REFERENCES support_queues(tenant_id, id);

-- +goose Down
ALTER TABLE chat_sessions
    DROP FOREIGN KEY chat_session_requester_queue,
    DROP COLUMN requester_queue_id;
