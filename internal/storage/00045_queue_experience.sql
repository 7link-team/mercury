-- +goose Up
ALTER TABLE actors MODIFY role ENUM('guest','agent','bot') NOT NULL;
CREATE INDEX actor_role ON actors (tenant_id, role);

ALTER TABLE conversations
    ADD COLUMN close_reason ENUM('closed','abandoned') NULL,
    ADD COLUMN left_message_at DATETIME(6) NULL,
    ADD COLUMN left_message_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN offered_message_at DATETIME(6) NULL,
    ADD COLUMN offered_message_by BIGINT NOT NULL DEFAULT 0;
CREATE INDEX conversation_waiting ON conversations (closed_at, agent_id, left_message_at, created_at);

ALTER TABLE messages
    ADD COLUMN kind ENUM('chat','bot') NOT NULL DEFAULT 'chat',
    ADD COLUMN bot JSON NULL;

CREATE TABLE conversation_contacts (
    tenant_id BIGINT NOT NULL,
    conversation_id BIGINT NOT NULL,
    name VARCHAR(80) NOT NULL DEFAULT '',
    email VARCHAR(254) NULL,
    phone VARCHAR(32) NULL,
    note VARCHAR(500) NOT NULL DEFAULT '',
    created_at DATETIME(6) NOT NULL,
    created_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, conversation_id),
    CONSTRAINT conversation_contact_conversation FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE queue_policies (
    tenant_id BIGINT NOT NULL,
    queue_id BIGINT NOT NULL DEFAULT 0,
    abandon_minutes SMALLINT UNSIGNED NULL,
    message_minutes SMALLINT UNSIGNED NULL,
    bot BOOLEAN NULL,
    welcome VARCHAR(500) NULL,
    updated_at DATETIME(6) NOT NULL,
    updated_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, queue_id),
    CONSTRAINT queue_policy_tenant FOREIGN KEY (tenant_id) REFERENCES tenants (id),
    CONSTRAINT queue_policy_abandon CHECK (abandon_minutes IS NULL OR abandon_minutes <= 1440),
    CONSTRAINT queue_policy_message CHECK (message_minutes IS NULL OR message_minutes <= 1440)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE FULLTEXT INDEX knowledge_search ON knowledge_articles (live_title, live_body) WITH PARSER ngram;

-- +goose Down
DROP INDEX knowledge_search ON knowledge_articles;
DROP TABLE queue_policies;
DROP TABLE conversation_contacts;
DELETE m FROM messages AS m JOIN actors AS a ON a.tenant_id = m.tenant_id AND a.id = m.author_id WHERE a.role = 'bot';
UPDATE conversations AS c JOIN actors AS a ON a.tenant_id = c.tenant_id AND a.id = c.closed_by SET c.closed_by = NULL WHERE a.role = 'bot';
DELETE FROM actors WHERE role = 'bot';
ALTER TABLE messages DROP COLUMN bot, DROP COLUMN kind;
DROP INDEX conversation_waiting ON conversations;
ALTER TABLE conversations DROP COLUMN offered_message_by, DROP COLUMN offered_message_at,
    DROP COLUMN left_message_by, DROP COLUMN left_message_at, DROP COLUMN close_reason;
DROP INDEX actor_role ON actors;
ALTER TABLE actors MODIFY role ENUM('guest','agent') NOT NULL;
