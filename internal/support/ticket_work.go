package support

import (
	"context"
	"database/sql"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/pkg/guid"
)

func registerTicketWork(api huma.API, s *Service) {
	secured(api, "PATCH", "/v1/tickets/{id}", "updateTicketWork", func(ctx context.Context, a actor, in *struct {
		TicketPath
		Body struct {
			Revision int64  `json:"revision" minimum:"1"`
			Action   string `json:"action" enum:"assignment,priority,note"`
			Value    string `json:"value" maxLength:"2000"`
		}
	}) (Ticket, error) {
		return s.updateTicketWork(ctx, a, in.ID, in.Body.Revision, in.Body.Action, in.Body.Value)
	})
	secured(api, "GET", "/v1/tickets/{id}/assignees", "listTicketAssignees", func(ctx context.Context, a actor, in *struct {
		TicketPath
		After string `query:"after" maxLength:"64"`
		Query string `query:"q" maxLength:"100" doc:"Matches logins and display names that contain it, ignoring case"`
	}) ([]TransferTarget, error) {
		return s.ticketAssignees(ctx, a, in.ID, in.After, in.Query)
	})
}

func lockTicket(ctx context.Context, tx *sql.Tx, a actor, id guid.ID, revision int64) (Ticket, error) {
	ticket, err := scanTicket(tx.QueryRowContext(ctx, "SELECT "+ticketColumns+
		" FROM support_tickets t WHERE t.tenant_id = ? AND t.id = ? FOR UPDATE", a.tenantID, id))
	if err != nil {
		return Ticket{}, err
	}
	if err := queueAccess(ctx, tx, a.tenantID, ticket.QueueID, a.id); err != nil {
		return Ticket{}, err
	}
	if ticket.Revision != revision {
		return Ticket{}, ErrConflict
	}
	return ticket, nil
}

func writeTicketChange(ctx context.Context, tx *sql.Tx, a actor, ticket *Ticket, kind, note string) error {
	ticket.Revision++
	_, due, resolved := ticket.SLA.persistence()
	var escalated any
	if ticket.SLA != nil {
		escalated = ticket.SLA.EscalatedAt
	}
	_, err := tx.ExecContext(ctx, `UPDATE support_tickets SET status = ?, priority = ?, assignee_id = NULLIF(?, 0), revision = ?, sla_due_at = ?, sla_resolved_at = ?, sla_escalated_at = ?
        WHERE tenant_id = ? AND id = ?`, ticket.Status, ticket.Priority, ticket.AssigneeID, ticket.Revision, due, resolved, escalated, a.tenantID, ticket.ID)
	if err != nil {
		return err
	}
	return recordTicketEvent(ctx, tx, a, *ticket, kind, note)
}

func (s *Service) updateTicketWork(ctx context.Context, a actor, key string, revision int64, action, value string) (Ticket, error) {
	if a.role != "agent" {
		return Ticket{}, ErrForbidden
	}
	id, err := s.resolveTicketID(ctx, a, key)
	if err != nil {
		return Ticket{}, err
	}
	var target guid.ID
	switch action {
	case "assignment":
		if value != "" && !keyPattern.MatchString(value) {
			return Ticket{}, ErrInvalid
		}
		if value != "" {
			target, err = s.resolveActorID(ctx, a.tenantID, value)
			if err != nil {
				return Ticket{}, err
			}
		}
	case "priority":
		switch value {
		case "low", "normal", "high", "urgent":
		default:
			return Ticket{}, ErrInvalid
		}
	case "note":
		value = strings.TrimSpace(value)
		if !validText(value, 2000) {
			return Ticket{}, ErrInvalid
		}
	default:
		return Ticket{}, ErrInvalid
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Ticket{}, err
	}
	defer tx.Rollback()
	first, second := a.id, target
	if !target.Zero() && target < first {
		first, second = target, first
	}
	if err := enabledAgent(ctx, tx, a.tenantID, first); err != nil {
		return Ticket{}, err
	}
	if !second.Zero() && second != first {
		if err := enabledAgent(ctx, tx, a.tenantID, second); err != nil {
			return Ticket{}, err
		}
	}
	ticket, err := lockTicket(ctx, tx, a, id, revision)
	if err != nil {
		return Ticket{}, err
	}
	note := ""
	switch action {
	case "assignment":
		if !target.Zero() {
			if err := queueAccess(ctx, tx, a.tenantID, ticket.QueueID, target); err != nil {
				return Ticket{}, err
			}
		}
		if target == ticket.AssigneeID {
			return ticket, nil
		}
		ticket.AssigneeID = target
	case "priority":
		if value == ticket.Priority {
			return ticket, nil
		}
		ticket.Priority = value
	case "note":
		note = value
	}
	if err := writeTicketChange(ctx, tx, a, &ticket, action, note); err != nil {
		return Ticket{}, err
	}
	return ticket, tx.Commit()
}

// ticketAssignees lists up to 100 enabled agents after a login who can take
// the ticket: members of its queue, or anyone for the default queue. Query
// matches logins and display names.
func (s *Service) ticketAssignees(ctx context.Context, a actor, key, after, query string) ([]TransferTarget, error) {
	if a.role != "agent" {
		return nil, ErrForbidden
	}
	search, searchArgs, err := staffSearch(query)
	if err != nil {
		return nil, err
	}
	id, err := s.resolveTicketID(ctx, a, key)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ticket, err := scanTicket(tx.QueryRowContext(ctx, "SELECT "+ticketColumns+
		" FROM support_tickets t WHERE t.tenant_id = ? AND t.id = ? AND "+ticketQueueScope, a.tenantID, id, a.id))
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.id, sa.login_name, COALESCE(sa.display_name, sa.login_name), COALESCE(a.position, '') FROM staff_accounts sa
        STRAIGHT_JOIN actors a ON a.tenant_id = sa.tenant_id AND a.id = sa.actor_id
        WHERE a.tenant_id = ? AND a.role = 'agent' AND a.enabled AND sa.login_name > ?
        AND (? = 0 OR EXISTS (SELECT 1 FROM support_queue_members m
            WHERE m.tenant_id = a.tenant_id AND m.queue_id = ? AND m.agent_id = a.id))`+search+`
        ORDER BY sa.login_name LIMIT 100`, append([]any{a.tenantID, after, ticket.QueueID, ticket.QueueID}, searchArgs...)...)
	if err != nil {
		return nil, err
	}
	return scanTransferTargets(rows)
}

// Staff and queue changes hold the affected actor lock before releasing assignments.
func releaseTicketAssignments(ctx context.Context, tx *sql.Tx, a actor, agent guid.ID, queue guid.ID) error {
	rows, err := tx.QueryContext(ctx, "SELECT "+ticketColumns+` FROM support_tickets t
        WHERE t.tenant_id = ? AND t.assignee_id = ? AND (? = 0 OR t.queue_id = ?) ORDER BY t.id FOR UPDATE`,
		a.tenantID, agent, queue, queue)
	if err != nil {
		return err
	}
	tickets := make([]Ticket, 0)
	for rows.Next() {
		ticket, err := scanTicket(rows)
		if err != nil {
			rows.Close()
			return err
		}
		tickets = append(tickets, ticket)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, ticket := range tickets {
		ticket.AssigneeID = 0
		if err := writeTicketChange(ctx, tx, a, &ticket, "assignment", ""); err != nil {
			return err
		}
	}
	return nil
}
