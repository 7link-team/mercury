-- +goose Up
CREATE TABLE requester_identities (
    tenant_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    kind ENUM('customer','merchant') NOT NULL,
    subject_key BINARY(32) NOT NULL,
    actor_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    PRIMARY KEY (tenant_id, kind, subject_key),
    UNIQUE KEY requester_actor (tenant_id, actor_id),
    FOREIGN KEY (tenant_id, actor_id) REFERENCES actors(tenant_id, id)
) ENGINE=InnoDB;

-- +goose Down
DROP TABLE requester_identities;
