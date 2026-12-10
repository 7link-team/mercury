-- +goose Up
-- Who disabled a staff member: 0 for the platform, else the administrator.
-- Platform sign-in re-enables only members the platform itself disabled.
ALTER TABLE actors
    ADD COLUMN disabled_at DATETIME(6) NULL,
    ADD COLUMN disabled_by BIGINT NOT NULL DEFAULT 0,
    ALGORITHM=INSTANT;

-- The operator organization, named explicitly: the setup form's organization
-- or the first organization a platform assertion declares as type "platform".
-- The generated column lets at most one organization hold the role.
ALTER TABLE tenants
    ADD COLUMN operator_at DATETIME(6) NULL,
    ADD COLUMN operator_by BIGINT NOT NULL DEFAULT 0,
    ALGORITHM=INSTANT;
ALTER TABLE tenants
    ADD COLUMN operator_slot TINYINT GENERATED ALWAYS AS (IF(operator_at IS NULL, NULL, 1)) STORED,
    ADD UNIQUE KEY tenant_operator (operator_slot);
-- Upgrades keep the operator an earlier release inferred, when it is a
-- top-level organization the platform declared as type "platform".
UPDATE tenants SET operator_at = CURRENT_TIMESTAMP(6)
    WHERE origin = 'platform' AND parent_id IS NULL AND kind = 'platform' ORDER BY id LIMIT 1;

-- With a platform, anonymous visitors may chat only with organizations whose
-- administrators opened it; customers signed in through the platform always can.
ALTER TABLE tenants
    ADD COLUMN guests_open_at DATETIME(6) NULL,
    ADD COLUMN guests_open_by BIGINT NOT NULL DEFAULT 0,
    ALGORITHM=INSTANT;

-- One-time codes that open a page as a session's owner; see handoff.go.
CREATE TABLE session_handoffs (
    code_hash BINARY(32) NOT NULL,
    session_hash BINARY(32) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    expires_by BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    created_by BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (code_hash),
    KEY session_handoff_expiry (expires_at),
    CONSTRAINT session_handoff_session FOREIGN KEY (session_hash) REFERENCES chat_sessions (token_hash) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Visitor IP addresses are cleared after archive.client_ip_days.
ALTER TABLE conversation_contexts ADD KEY conversation_context_created (created_at), ALGORITHM=INPLACE, LOCK=NONE;

-- +goose Down
DROP TABLE session_handoffs;
ALTER TABLE tenants DROP COLUMN guests_open_by, DROP COLUMN guests_open_at;
ALTER TABLE conversation_contexts DROP INDEX conversation_context_created;
ALTER TABLE tenants DROP INDEX tenant_operator, DROP COLUMN operator_slot,
    DROP COLUMN operator_by, DROP COLUMN operator_at;
ALTER TABLE actors DROP COLUMN disabled_by, DROP COLUMN disabled_at;
