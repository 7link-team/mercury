-- +goose Up
CREATE TABLE conversation_contexts (
    tenant_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    client_ip VARCHAR(45) CHARACTER SET ascii COLLATE ascii_bin NULL,
    country_code CHAR(2) CHARACTER SET ascii COLLATE ascii_bin NULL,
    region VARCHAR(128) NULL,
    city VARCHAR(128) NULL,
    user_agent VARCHAR(512) NULL,
    channel ENUM('web','h5','app','desktop','mini_program') NULL,
    app_name VARCHAR(64) NULL,
    app_version VARCHAR(32) NULL,
    app_platform VARCHAR(32) NULL,
    page_url VARCHAR(2048) NULL,
    page_title VARCHAR(200) NULL,
    referrer VARCHAR(2048) NULL,
    locale VARCHAR(35) CHARACTER SET ascii COLLATE ascii_bin NULL,
    time_zone VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    item_type ENUM('product','order','service','other') NULL,
    item_id VARCHAR(128) NULL,
    item_title VARCHAR(200) NULL,
    item_url VARCHAR(2048) NULL,
    item_price VARCHAR(32) NULL,
    created_at TIMESTAMP(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    created_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, conversation_id),
    CONSTRAINT conversation_context_conversation FOREIGN KEY (tenant_id, conversation_id)
        REFERENCES conversations(tenant_id, id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE requester_identities ADD COLUMN attributes JSON NULL;

-- +goose Down
ALTER TABLE requester_identities DROP COLUMN attributes;
DROP TABLE conversation_contexts;
