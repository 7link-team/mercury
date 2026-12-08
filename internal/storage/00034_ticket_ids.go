package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pressly/goose/v3"
	"sevenlink.im/internal/platform"
)

func ticketIDMigration() *goose.Migration {
	return goose.NewGoMigration(34, &goose.GoFunc{RunDB: migrateTicketIDs},
		&goose.GoFunc{RunDB: func(context.Context, *sql.DB) error {
			return errors.New("restore a pre-upgrade backup to roll back the ticket ID migration")
		}})
}

func migrateTicketIDs(ctx context.Context, db *sql.DB) error {
	var idType string
	if err := db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'support_tickets' AND COLUMN_NAME = 'id'`).Scan(&idType); err != nil {
		return err
	}
	if idType != "bigint" {
		if err := rebuildTickets(ctx, db); err != nil {
			return err
		}
	}

	// The multi-table rename may have completed before Goose saved the version.
	if _, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS support_ticket_events_before_34"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, "DROP TABLE IF EXISTS support_tickets_before_34")
	return err
}

func rebuildTickets(ctx context.Context, db *sql.DB) error {
	const decimal = `REGEXP_LIKE(id, '^[1-9][0-9]{0,18}$', 'c')
		AND (CHAR_LENGTH(id) < 19 OR id <= '9223372036854775807')`
	const insert = `INSERT INTO support_tickets_next
		(tenant_id, id, legacy_ticket_key, conversation_id, queue_id, subject, status, revision, assignee_id,
		 priority, sla_minutes, sla_due_at, sla_due_by, sla_resolved_at, sla_resolved_by, sla_business_hours,
		 sla_escalated_at, sla_escalated_by)
		SELECT tenant_id, `
	const fields = `, conversation_id, queue_id, subject, status, revision, assignee_id,
		priority, sla_minutes, sla_due_at, sla_due_by, sla_resolved_at, sla_resolved_by, sla_business_hours,
		sla_escalated_at, sla_escalated_by FROM support_tickets WHERE `
	for _, query := range []string{
		"DROP TABLE IF EXISTS support_ticket_events_next",
		"DROP TABLE IF EXISTS support_tickets_next",
		"CREATE TABLE support_tickets_next LIKE support_tickets",
		`ALTER TABLE support_tickets_next MODIFY COLUMN id BIGINT NOT NULL,
			ADD COLUMN legacy_ticket_key CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
			ADD UNIQUE KEY (tenant_id, legacy_ticket_key),
			ADD FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations(tenant_id, id),
			ADD FOREIGN KEY (tenant_id, queue_id) REFERENCES support_queues(tenant_id, id),
			ADD FOREIGN KEY (tenant_id, assignee_id) REFERENCES actors(tenant_id, id)`,
		insert + "CAST(id AS SIGNED), NULL" + fields + decimal,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}

	if err := copyLegacyTickets(ctx, db, decimal, insert+"?, id"+fields+"tenant_id = ? AND id = ?"); err != nil {
		return err
	}
	for _, query := range []string{
		"CREATE TABLE support_ticket_events_next LIKE support_ticket_events",
		`ALTER TABLE support_ticket_events_next MODIFY COLUMN ticket_id BIGINT NOT NULL,
			ADD FOREIGN KEY (tenant_id, ticket_id) REFERENCES support_tickets_next(tenant_id, id),
			ADD FOREIGN KEY (tenant_id, actor_id) REFERENCES actors(tenant_id, id),
			ADD FOREIGN KEY (tenant_id, assignee_id) REFERENCES actors(tenant_id, id)`,
		`INSERT INTO support_ticket_events_next
			(tenant_id, ticket_id, revision, actor_id, status, occurred_at, occurred_by, event_kind,
			 assignee_id, priority, note, sla_due_at, sla_due_by, sla_resolved_at, sla_resolved_by)
			SELECT e.tenant_id, COALESCE(legacy.id, numeric_ticket.id), e.revision, e.actor_id, e.status,
				e.occurred_at, e.occurred_by, e.event_kind, e.assignee_id, e.priority, e.note,
				e.sla_due_at, e.sla_due_by, e.sla_resolved_at, e.sla_resolved_by
			FROM support_ticket_events e
			LEFT JOIN support_tickets_next legacy ON legacy.tenant_id = e.tenant_id AND legacy.legacy_ticket_key = e.ticket_id
			LEFT JOIN support_tickets_next numeric_ticket ON numeric_ticket.tenant_id = e.tenant_id
				AND numeric_ticket.id = CASE
					WHEN REGEXP_LIKE(e.ticket_id, '^[1-9][0-9]{0,18}$', 'c')
					  AND (CHAR_LENGTH(e.ticket_id) < 19 OR e.ticket_id <= '9223372036854775807')
					THEN CAST(e.ticket_id AS SIGNED)
				END`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return err
		}
	}

	var complete bool
	if err := db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM support_tickets) = (SELECT COUNT(*) FROM support_tickets_next)
		AND (SELECT COUNT(*) FROM support_ticket_events) = (SELECT COUNT(*) FROM support_ticket_events_next)`).Scan(&complete); err != nil {
		return err
	}
	if !complete {
		return errors.New("ticket or ticket event count changed during migration")
	}
	_, err := db.ExecContext(ctx, `RENAME TABLE support_ticket_events TO support_ticket_events_before_34,
		support_tickets TO support_tickets_before_34, support_tickets_next TO support_tickets,
		support_ticket_events_next TO support_ticket_events`)
	return err
}

func copyLegacyTickets(ctx context.Context, db *sql.DB, decimal, insert string) (err error) {
	rows, err := db.QueryContext(ctx, "SELECT tenant_id, id FROM support_tickets WHERE NOT ("+decimal+") ORDER BY tenant_id, id")
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		return rows.Err()
	}
	runtime, err := platform.Open(ctx, db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, runtime.Close()) }()
	for {
		var tenantID, legacyID string
		if err := rows.Scan(&tenantID, &legacyID); err != nil {
			return err
		}
		id, err := runtime.IDs.Next()
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, insert, id, tenantID, legacyID); err != nil {
			return err
		}
		if !rows.Next() {
			return rows.Err()
		}
	}
}
