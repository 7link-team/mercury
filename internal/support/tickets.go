package support

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"sevenlink.im/pkg/guid"
)

type Ticket struct {
	ID             guid.ID    `json:"id"`
	ConversationID guid.ID    `json:"conversation_id"`
	QueueID        guid.ID    `json:"queue_id,omitempty"`
	Subject        string     `json:"subject"`
	Status         string     `json:"status" enum:"open,pending,resolved"`
	Revision       int64      `json:"revision"`
	AssigneeID     string     `json:"assignee_id,omitempty"`
	Priority       string     `json:"priority" enum:"low,normal,high,urgent"`
	SLA            *TicketSLA `json:"sla,omitempty"`
}

type TicketEvent struct {
	Revision      int64      `json:"revision"`
	ActorID       string     `json:"actor_id,omitempty"`
	Status        string     `json:"status" enum:"open,pending,resolved"`
	OccurredAt    time.Time  `json:"occurred_at"`
	Kind          string     `json:"kind" enum:"status,assignment,priority,note,sla_escalation"`
	AssigneeID    string     `json:"assignee_id,omitempty"`
	Priority      string     `json:"priority" enum:"low,normal,high,urgent"`
	Note          string     `json:"note,omitempty"`
	SLADueAt      *time.Time `json:"sla_due_at,omitempty"`
	SLAResolvedAt *time.Time `json:"sla_resolved_at,omitempty"`
}

type TicketPath struct {
	ID string `path:"id" maxLength:"36"`
}

func registerTickets(api huma.API, s *Service) {
	registerTicketWork(api, s)
	registerTicketSLA(api, s)
	secured(api, "POST", "/v1/conversations/{id}/ticket", "createConversationTicket",
		func(ctx context.Context, a actor, in *ConversationPath) (Ticket, error) {
			id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
			if err != nil {
				return Ticket{}, err
			}
			return s.createTicket(ctx, a, id)
		})
	secured(api, "GET", "/v1/tickets", "listTickets", func(ctx context.Context, a actor, in *struct {
		After  string `query:"after" maxLength:"36"`
		Status string `query:"status" enum:"open,pending,resolved"`
		Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"30"`
	}) ([]Ticket, error) {
		return s.tickets(ctx, a, in.After, in.Status, in.Limit)
	})
	secured(api, "GET", "/v1/tickets/{id}", "getTicket", func(ctx context.Context, a actor, in *TicketPath) (Ticket, error) {
		if a.role != "agent" {
			return Ticket{}, ErrForbidden
		}
		id, err := s.resolveTicketID(ctx, a, in.ID)
		if err != nil {
			return Ticket{}, err
		}
		return scanTicket(s.db.QueryRowContext(ctx, "SELECT "+ticketColumns+
			" FROM support_tickets t WHERE t.tenant_id = ? AND t.id = ? AND "+ticketQueueScope, a.tenantID, id, a.id))
	})
	secured(api, "PUT", "/v1/tickets/{id}/status", "changeTicketStatus", func(ctx context.Context, a actor, in *struct {
		TicketPath
		Body struct {
			Revision int64  `json:"revision" minimum:"1"`
			Status   string `json:"status" enum:"open,pending,resolved"`
		}
	}) (Ticket, error) {
		return s.changeTicketStatus(ctx, a, in.ID, in.Body.Revision, in.Body.Status)
	})
	secured(api, "GET", "/v1/tickets/{id}/events", "listTicketEvents", func(ctx context.Context, a actor, in *struct {
		TicketPath
		After int64 `query:"after" minimum:"0"`
		Limit int   `query:"limit" minimum:"1" maximum:"100" default:"30"`
	}) ([]TicketEvent, error) {
		return s.ticketEvents(ctx, a, in.ID, in.After, in.Limit)
	})
}

const ticketColumns = "t.id, t.conversation_id, t.queue_id, t.subject, t.status, t.revision, COALESCE(t.assignee_id, ''), t.priority, t.sla_minutes, t.sla_due_at, t.sla_resolved_at, t.sla_business_hours, t.sla_escalated_at, UTC_TIMESTAMP(6)"
const ticketQueueScope = `(t.queue_id IS NULL OR EXISTS (SELECT 1 FROM support_queue_members m
    WHERE m.tenant_id = t.tenant_id AND m.queue_id = t.queue_id AND m.agent_id = ?))`

func scanTicket(row scanner) (Ticket, error) {
	var ticket Ticket
	var sla TicketSLA
	var now time.Time
	var due *time.Time
	err := row.Scan(&ticket.ID, &ticket.ConversationID, &ticket.QueueID, &ticket.Subject, &ticket.Status, &ticket.Revision, &ticket.AssigneeID, &ticket.Priority, &sla.Minutes, &due, &sla.ResolvedAt, &sla.calendar, &sla.EscalatedAt, &now)
	if err == nil && due != nil {
		sla.DueAt = *due
		sla.updateState(now)
		ticket.SLA = &sla
	}
	return ticket, lookupError(err)
}

func (s *Service) createTicket(ctx context.Context, a actor, conversationID guid.ID) (Ticket, error) {
	if a.role != "agent" {
		return Ticket{}, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Ticket{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, a.tenantID, a.id); err != nil {
		return Ticket{}, err
	}
	conversation, err := lockConversation(ctx, tx, a, conversationID)
	if err != nil {
		return Ticket{}, err
	}
	if !conversation.readableBy(a) {
		return Ticket{}, ErrNotFound
	}
	if err := queueAccess(ctx, tx, a.tenantID, conversation.QueueID, a.id); err != nil {
		return Ticket{}, err
	}
	ticket, err := scanTicket(tx.QueryRowContext(ctx, "SELECT "+ticketColumns+
		" FROM support_tickets t WHERE t.tenant_id = ? AND t.conversation_id = ?", a.tenantID, conversationID))
	if !errors.Is(err, ErrNotFound) {
		return ticket, err
	}
	ticketID, err := s.nextBusinessID()
	if err != nil {
		return Ticket{}, err
	}
	ticket = Ticket{ID: ticketID, ConversationID: conversationID, QueueID: conversation.QueueID,
		Subject: conversation.Subject, Status: "open", Revision: 1, Priority: "normal"}
	policy, now, err := ticketSLAPolicy(ctx, tx, a.tenantID, ticket.QueueID)
	if err != nil {
		return Ticket{}, err
	}
	ticket.SLA, err = startTicketSLA(policy.ResolutionMinutes, now, policy.BusinessHours)
	if err != nil {
		return Ticket{}, err
	}
	var calendar []byte
	if ticket.SLA != nil {
		calendar = ticket.SLA.calendar
	}
	minutes, due, _ := ticket.SLA.persistence()
	_, err = tx.ExecContext(ctx, `INSERT INTO support_tickets (tenant_id, id, conversation_id, queue_id, subject, sla_minutes, sla_due_at, sla_business_hours)
        VALUES (?, ?, ?, NULLIF(?, 0), ?, ?, ?, ?)`, a.tenantID, ticket.ID, conversationID, ticket.QueueID, ticket.Subject, minutes, due, calendar)
	if err != nil {
		return Ticket{}, err
	}
	if err := recordTicketEvent(ctx, tx, a, ticket, "status", ""); err != nil {
		return Ticket{}, err
	}
	return ticket, tx.Commit()
}

func (s *Service) tickets(ctx context.Context, a actor, after, status string, limit int) ([]Ticket, error) {
	if a.role != "agent" {
		return nil, ErrForbidden
	}
	var cursor guid.ID
	if after != "" {
		id, err := s.resolveTicketID(ctx, a, after)
		if err != nil {
			return nil, err
		}
		cursor = id
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+ticketColumns+` FROM support_tickets t
        WHERE t.tenant_id = ? AND t.id > ? AND (? = '' OR t.status = ?) AND `+ticketQueueScope+
		" ORDER BY t.id LIMIT ?", a.tenantID, cursor, status, status, a.id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tickets := make([]Ticket, 0)
	for rows.Next() {
		ticket, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		tickets = append(tickets, ticket)
	}
	return tickets, rows.Err()
}

func (s *Service) changeTicketStatus(ctx context.Context, a actor, key string, revision int64, status string) (Ticket, error) {
	if a.role != "agent" {
		return Ticket{}, ErrForbidden
	}
	id, err := s.resolveTicketID(ctx, a, key)
	if err != nil {
		return Ticket{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Ticket{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, a.tenantID, a.id); err != nil {
		return Ticket{}, err
	}
	ticket, err := lockTicket(ctx, tx, a, id, revision)
	if err != nil {
		return Ticket{}, err
	}
	if status == ticket.Status {
		return ticket, nil
	}
	if !ticketTransition(ticket.Status, status) {
		return Ticket{}, ErrConflict
	}
	if err := changeTicketSLA(ctx, tx, &ticket, status); err != nil {
		return Ticket{}, err
	}
	ticket.Status = status
	if err := writeTicketChange(ctx, tx, a, &ticket, "status", ""); err != nil {
		return Ticket{}, err
	}
	return ticket, tx.Commit()
}

func ticketTransition(from, to string) bool {
	switch from {
	case "open":
		return to == "pending" || to == "resolved"
	case "pending":
		return to == "open" || to == "resolved"
	case "resolved":
		return to == "open"
	default:
		return false
	}
}

func recordTicketEvent(ctx context.Context, tx *sql.Tx, a actor, ticket Ticket, kind, note string) error {
	_, due, resolved := ticket.SLA.persistence()
	_, err := tx.ExecContext(ctx, `INSERT INTO support_ticket_events (tenant_id, ticket_id, revision, actor_id, status, event_kind, assignee_id, priority, note, sla_due_at, sla_resolved_at)
        VALUES (?, ?, ?, NULLIF(?, ''), ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?)`,
		a.tenantID, ticket.ID, ticket.Revision, a.id, ticket.Status, kind, ticket.AssigneeID, ticket.Priority, note, due, resolved)
	return err
}

func (s *Service) ticketEvents(ctx context.Context, a actor, key string, after int64, limit int) ([]TicketEvent, error) {
	if a.role != "agent" {
		return nil, ErrForbidden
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
	var visible int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM support_tickets t WHERE t.tenant_id = ? AND t.id = ? AND "+
		ticketQueueScope, a.tenantID, id, a.id).Scan(&visible)
	if err != nil {
		return nil, lookupError(err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT revision, COALESCE(actor_id, ''), status, occurred_at, event_kind, COALESCE(assignee_id, ''), priority, COALESCE(note, ''), sla_due_at, sla_resolved_at FROM support_ticket_events
        WHERE tenant_id = ? AND ticket_id = ? AND revision > ? ORDER BY revision LIMIT ?`, a.tenantID, id, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]TicketEvent, 0)
	for rows.Next() {
		var event TicketEvent
		if err := rows.Scan(&event.Revision, &event.ActorID, &event.Status, &event.OccurredAt, &event.Kind, &event.AssigneeID, &event.Priority, &event.Note, &event.SLADueAt, &event.SLAResolvedAt); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Service) resolveTicketID(ctx context.Context, a actor, key string) (guid.ID, error) {
	id, err := guid.Parse(key)
	if err == nil && !id.Zero() && id.String() == key {
		return id, nil
	}
	if !keyPattern.MatchString(key) {
		return 0, ErrNotFound
	}
	err = s.db.QueryRowContext(ctx, `SELECT id FROM support_tickets WHERE tenant_id = ? AND legacy_ticket_key = ?`,
		a.tenantID, key).Scan(&id)
	return id, lookupError(err)
}
