-- +goose Up
CREATE TABLE runtime_settings (
    name VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    value JSON NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    updated_by BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB;

CREATE TABLE runtime_setting_changes (
    id BIGINT NOT NULL PRIMARY KEY,
    name VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    old_value JSON NULL,
    new_value JSON NULL,
    reason VARCHAR(200) NOT NULL,
    changed_at DATETIME(6) NOT NULL,
    changed_by BIGINT NOT NULL DEFAULT 0,
    changed_by_login VARCHAR(64) NOT NULL DEFAULT '',
    KEY runtime_setting_changes_name (name, changed_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE INDEX conversation_closed ON conversations (tenant_id, closed_at);

-- +goose Down
DROP INDEX conversation_closed ON conversations;
DROP TABLE runtime_setting_changes;
DROP TABLE runtime_settings;
