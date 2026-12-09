-- +goose Up
-- Organizations created by platform assertions: type, parent, audit and state.
ALTER TABLE tenants
    ADD COLUMN kind VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD COLUMN parent_id BIGINT NULL,
    ADD COLUMN origin ENUM('local','platform') NOT NULL DEFAULT 'local',
    ADD COLUMN created_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN updated_at DATETIME(6) NULL,
    ADD COLUMN updated_by BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN disabled_at DATETIME(6) NULL,
    ADD COLUMN disabled_by BIGINT NOT NULL DEFAULT 0,
    ALGORITHM=INSTANT;
ALTER TABLE tenants ADD KEY tenant_parent (parent_id), ALGORITHM=INPLACE, LOCK=NONE;

ALTER TABLE actors ADD COLUMN position VARCHAR(64) NULL, ALGORITHM=INSTANT;
ALTER TABLE staff_accounts ADD COLUMN display_name VARCHAR(160) NULL, ALGORITHM=INSTANT;
ALTER TABLE requester_identities ADD COLUMN kind_label VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NULL, ALGORITHM=INSTANT;

-- Staff who sign in through the platform, keyed by the platform's member ID.
CREATE TABLE staff_identities (
    tenant_id BIGINT NOT NULL,
    subject_key BINARY(32) NOT NULL,
    actor_id BIGINT NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    created_by BIGINT NOT NULL DEFAULT 0,
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, subject_key),
    UNIQUE KEY staff_identity_actor (tenant_id, actor_id),
    CONSTRAINT staff_identity_actor FOREIGN KEY (tenant_id, actor_id) REFERENCES actors (tenant_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Assertion IDs already used, kept until the assertion would have expired.
CREATE TABLE platform_assertions (
    jti_hash BINARY(32) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    expires_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (jti_hash),
    KEY platform_assertion_expiry (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- The one-time code of the setup form, printed in the log until the first
-- administrator exists. Shared by every replica.
CREATE TABLE setup_codes (
    id TINYINT UNSIGNED NOT NULL,
    code CHAR(12) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    created_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down
DROP TABLE setup_codes;
DROP TABLE platform_assertions;
DROP TABLE staff_identities;
ALTER TABLE requester_identities DROP COLUMN kind_label;
ALTER TABLE staff_accounts DROP COLUMN display_name;
ALTER TABLE actors DROP COLUMN position;
ALTER TABLE tenants DROP INDEX tenant_parent,
    DROP COLUMN disabled_by, DROP COLUMN disabled_at, DROP COLUMN updated_by, DROP COLUMN updated_at,
    DROP COLUMN created_by, DROP COLUMN origin, DROP COLUMN parent_id, DROP COLUMN kind;
