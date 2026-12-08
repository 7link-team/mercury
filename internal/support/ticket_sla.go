package support

import (
	"context"
	"database/sql"
	"sevenlink.im/pkg/guid"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

type TicketSLAPolicy struct {
	ResolutionMinutes    int            `json:"resolution_minutes" minimum:"0" maximum:"43200"`
	FirstResponseMinutes int            `json:"first_response_minutes" minimum:"0" maximum:"43200"`
	BusinessHours        *BusinessHours `json:"business_hours,omitempty"`
	EscalateOverdue      bool           `json:"escalate_overdue"`
}

type TicketSLA struct {
	Minutes     int        `json:"resolution_minutes"`
	DueAt       time.Time  `json:"due_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
	EscalatedAt *time.Time `json:"escalated_at,omitempty"`
	calendar    []byte
	State       string `json:"state" enum:"running,overdue,met,breached"`
}

type TicketSLAQueue struct {
	QueueID string `query:"queue_id" maxLength:"36"`
}

func registerTicketSLA(api huma.API, s *Service) {
	const path = "/v1/tickets/sla-policy"
	secured(api, "GET", path, "getTicketSLAPolicy", func(ctx context.Context, a actor, in *TicketSLAQueue) (TicketSLAPolicy, error) {
		if !a.admin {
			return TicketSLAPolicy{}, ErrForbidden
		}
		queue, err := resolveQueueID(ctx, s.db, a.tenantID, in.QueueID)
		if err != nil {
			return TicketSLAPolicy{}, err
		}
		if !queue.Zero() {
			if err := queueExists(ctx, s.db, a.tenantID, queue); err != nil {
				return TicketSLAPolicy{}, err
			}
		}
		policy, _, err := ticketSLAPolicy(ctx, s.db, a.tenantID, queue)
		return policy, err
	})
	secured(api, "PUT", path, "setTicketSLAPolicy", func(ctx context.Context, a actor, in *struct {
		TicketSLAQueue
		Body struct {
			ResolutionMinutes    int            `json:"resolution_minutes" minimum:"0" maximum:"43200"`
			FirstResponseMinutes *int           `json:"first_response_minutes,omitempty" minimum:"0" maximum:"43200"`
			BusinessHours        *BusinessHours `json:"business_hours,omitempty"`
			EscalateOverdue      *bool          `json:"escalate_overdue,omitempty"`
		}
	}) (TicketSLAPolicy, error) {
		if !a.admin {
			return TicketSLAPolicy{}, ErrForbidden
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return TicketSLAPolicy{}, err
		}
		defer tx.Rollback()
		if err := enabledAgent(ctx, tx, a.tenantID, a.id); err != nil {
			return TicketSLAPolicy{}, err
		}
		queue, err := resolveQueueID(ctx, tx, a.tenantID, in.QueueID)
		if err != nil {
			return TicketSLAPolicy{}, err
		}
		if !queue.Zero() {
			if err := queueExists(ctx, tx, a.tenantID, queue); err != nil {
				return TicketSLAPolicy{}, err
			}
		}
		calendar, err := encodeBusinessHours(in.Body.BusinessHours)
		if err != nil {
			return TicketSLAPolicy{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO ticket_sla_policies (tenant_id, queue_key, resolution_minutes, first_response_minutes, business_hours, escalate_overdue)
            VALUES (?, ?, ?, COALESCE(?, 0), ?, COALESCE(?, FALSE)) ON DUPLICATE KEY UPDATE resolution_minutes = ?,
                first_response_minutes = COALESCE(?, first_response_minutes), business_hours = COALESCE(?, business_hours), escalate_overdue = COALESCE(?, escalate_overdue)`,
			a.tenantID, queue, in.Body.ResolutionMinutes, in.Body.FirstResponseMinutes, calendar, in.Body.EscalateOverdue,
			in.Body.ResolutionMinutes, in.Body.FirstResponseMinutes, calendar, in.Body.EscalateOverdue)
		if err != nil {
			return TicketSLAPolicy{}, err
		}
		policy, _, err := ticketSLAPolicy(ctx, tx, a.tenantID, queue)
		if err != nil {
			return TicketSLAPolicy{}, err
		}
		return policy, tx.Commit()
	})
}

func ticketSLAPolicy(ctx context.Context, db rowQuerier, tenant guid.ID, queue guid.ID) (TicketSLAPolicy, time.Time, error) {
	var policy TicketSLAPolicy
	var now time.Time
	var calendar []byte
	err := db.QueryRowContext(ctx, `SELECT COALESCE(p.resolution_minutes, 0), COALESCE(p.first_response_minutes, 0), p.business_hours, COALESCE(p.escalate_overdue, FALSE), UTC_TIMESTAMP(6)
        FROM (SELECT 1) AS singleton LEFT JOIN ticket_sla_policies p ON p.tenant_id = ? AND p.queue_key = ?`,
		tenant, queue).Scan(&policy.ResolutionMinutes, &policy.FirstResponseMinutes, &calendar, &policy.EscalateOverdue, &now)
	if err == nil {
		policy.BusinessHours, err = decodeBusinessHours(calendar)
	}
	return policy, now, err
}

func startTicketSLA(minutes int, now time.Time, hours *BusinessHours) (*TicketSLA, error) {
	due, err := hours.deadline(now, minutes)
	if err != nil || due == nil {
		return nil, err
	}
	calendar, err := encodeBusinessHours(hours)
	if err != nil {
		return nil, err
	}
	return &TicketSLA{Minutes: minutes, DueAt: *due, State: "running", calendar: calendar}, nil
}

func (sla *TicketSLA) updateState(now time.Time) {
	if sla.ResolvedAt == nil {
		sla.State = "running"
		if !now.Before(sla.DueAt) {
			sla.State = "overdue"
		}
		return
	}
	sla.State = "met"
	if !sla.ResolvedAt.Before(sla.DueAt) {
		sla.State = "breached"
	}
}

func (sla *TicketSLA) persistence() (int, *time.Time, *time.Time) {
	if sla == nil {
		return 0, nil, nil
	}
	return sla.Minutes, &sla.DueAt, sla.ResolvedAt
}

func changeTicketSLA(ctx context.Context, tx *sql.Tx, ticket *Ticket, next string) error {
	if ticket.SLA == nil || (next != "resolved" && ticket.Status != "resolved") {
		return nil
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&now); err != nil {
		return err
	}
	if next == "resolved" {
		ticket.SLA.ResolvedAt = &now
		ticket.SLA.updateState(now)
	} else {
		hours, err := decodeBusinessHours(ticket.SLA.calendar)
		if err != nil {
			return err
		}
		ticket.SLA, err = startTicketSLA(ticket.SLA.Minutes, now, hours)
		return err
	}
	return nil
}
