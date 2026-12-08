package support

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"sevenlink.im/pkg/guid"
)

const slaEscalationInterval = 5 * time.Second

func (s *Service) EscalateOverdue(ctx context.Context, logger *slog.Logger) {
	timer := time.NewTicker(slaEscalationInterval)
	defer timer.Stop()
	for {
		for _, escalate := range []func(context.Context) (bool, error){s.escalateFirstResponse, s.escalateResolution} {
			for range 32 {
				operationCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
				found, err := escalate(operationCtx)
				cancel()
				if err != nil && ctx.Err() == nil {
					logger.Warn("SLA escalation failed", "error", err)
				}
				if !found || err != nil {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func (s *Service) escalateFirstResponse(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var tenant guid.ID
	var id guid.ID
	err = tx.QueryRowContext(ctx, `SELECT c.tenant_id, c.id FROM conversations c
        JOIN ticket_sla_policies p ON p.tenant_id = c.tenant_id AND p.queue_key = COALESCE(c.queue_id, 0)
        WHERE p.escalate_overdue AND c.first_response_at IS NULL AND c.closed_at IS NULL
            AND c.first_response_escalated_at IS NULL AND c.first_response_due_at <= UTC_TIMESTAMP(6)
        ORDER BY c.first_response_due_at, c.tenant_id, c.id LIMIT 1 FOR UPDATE OF c SKIP LOCKED`).Scan(&tenant, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE conversations SET first_response_escalated_at = UTC_TIMESTAMP(6)
        WHERE tenant_id = ? AND id = ?`, tenant, id); err != nil {
		return true, err
	}
	if err := s.notify(ctx, tx, queueChannel(tenant)); err != nil {
		return true, err
	}
	return true, tx.Commit()
}

func (s *Service) escalateResolution(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var tenant guid.ID
	var id guid.ID
	var now time.Time
	err = tx.QueryRowContext(ctx, `SELECT t.tenant_id, t.id, UTC_TIMESTAMP(6) FROM support_tickets t
        JOIN ticket_sla_policies p ON p.tenant_id = t.tenant_id AND p.queue_key = COALESCE(t.queue_id, 0)
        WHERE p.escalate_overdue AND t.sla_resolved_at IS NULL AND t.sla_escalated_at IS NULL
            AND t.status <> 'resolved' AND t.sla_due_at <= UTC_TIMESTAMP(6)
        ORDER BY t.sla_due_at, t.tenant_id, t.id LIMIT 1 FOR UPDATE OF t SKIP LOCKED`).Scan(&tenant, &id, &now)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ticket, err := scanTicket(tx.QueryRowContext(ctx, "SELECT "+ticketColumns+
		" FROM support_tickets t WHERE t.tenant_id = ? AND t.id = ?", tenant, id))
	if err != nil {
		return true, err
	}

	// The same row lock guards status, escalation, and the user-facing revision.
	ticket.Priority = "urgent"
	ticket.SLA.EscalatedAt = &now
	if err := writeTicketChange(ctx, tx, actor{tenantID: tenant}, &ticket, "sla_escalation", ""); err != nil {
		return true, err
	}
	if err := s.notify(ctx, tx, queueChannel(tenant)); err != nil {
		return true, err
	}
	return true, tx.Commit()
}
