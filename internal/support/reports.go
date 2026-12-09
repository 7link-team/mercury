package support

import (
	"context"
	"database/sql"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/pkg/guid"
)

type OperationsReport struct {
	Conversations            int64         `json:"conversations"`
	Closed                   int64         `json:"closed"`
	Waiting                  int64         `json:"waiting"`
	Active                   int64         `json:"active"`
	QueueSamples             int64         `json:"queue_samples"`
	AverageQueueSeconds      float64       `json:"average_queue_seconds"`
	ResponseSamples          int64         `json:"response_samples"`
	AverageResponseSeconds   float64       `json:"average_response_seconds"`
	FirstResponseSLA         SLAResults    `json:"first_response_sla"`
	Tickets                  int64         `json:"tickets"`
	TicketsResolved          int64         `json:"tickets_resolved"`
	ResolutionSamples        int64         `json:"resolution_samples"`
	AverageResolutionSeconds float64       `json:"average_resolution_seconds"`
	ResolutionSLA            SLAResults    `json:"resolution_sla"`
	Agents                   []AgentReport `json:"agents"`
}

type SLAResults struct {
	Met      int64 `json:"met"`
	Breached int64 `json:"breached"`
}

type AgentReport struct {
	ID            guid.ID `json:"id"`
	Login         string  `json:"login,omitempty"`
	Conversations int64   `json:"conversations"`
	Active        int64   `json:"active"`
}

type ReportQuery struct {
	From       time.Time `query:"from" required:"true"`
	To         time.Time `query:"to" required:"true"`
	Queue      string    `query:"queue" maxLength:"36" doc:"Empty for all queues, default for unqueued conversations, or a queue ID."`
	AfterAgent string    `query:"after_agent" maxLength:"36"`
}

func registerReports(api huma.API, s *Service) {
	secured(api, "GET", "/v1/reports/operations", "getOperationsReport",
		func(ctx context.Context, a actor, in *ReportQuery) (OperationsReport, error) {
			return s.operationsReport(ctx, a, *in)
		})
}

func (s *Service) operationsReport(ctx context.Context, a actor, query ReportQuery) (OperationsReport, error) {
	if !a.admin {
		return OperationsReport{}, ErrForbidden
	}
	from, to := query.From.UTC(), query.To.UTC()
	if from.Year() < 1970 || to.Year() > 2038 || !from.Before(to) || to.Sub(from) > 93*24*time.Hour {
		return OperationsReport{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return OperationsReport{}, err
	}
	defer tx.Rollback()
	cohort := " WHERE c.tenant_id = ? AND c.created_at >= ? AND c.created_at < ?"
	args := []any{a.tenantID, from, to}
	switch query.Queue {
	case "":
	case "default":
		cohort += " AND c.queue_id IS NULL"
	default:
		queue, err := resolveQueueID(ctx, tx, a.tenantID, query.Queue)
		if err != nil {
			return OperationsReport{}, err
		}
		if err := queueExists(ctx, tx, a.tenantID, queue); err != nil {
			return OperationsReport{}, err
		}
		cohort += " AND c.queue_id = ?"
		args = append(args, queue)
	}
	var result OperationsReport
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*),
        COUNT(CASE WHEN c.closed_at IS NOT NULL THEN 1 END),
        COUNT(CASE WHEN c.closed_at IS NULL AND c.agent_id IS NULL THEN 1 END),
        COUNT(CASE WHEN c.closed_at IS NULL AND c.agent_id IS NOT NULL THEN 1 END),
        COUNT(c.first_assigned_at), COALESCE(AVG(TIMESTAMPDIFF(MICROSECOND, c.created_at, c.first_assigned_at)), 0) / 1000000,
        COUNT(c.first_response_at), COALESCE(AVG(TIMESTAMPDIFF(MICROSECOND, c.created_at, c.first_response_at)), 0) / 1000000,
        COUNT(CASE WHEN c.first_response_at < c.first_response_due_at THEN 1 END),
        COUNT(CASE WHEN c.first_response_at >= c.first_response_due_at OR
            (c.first_response_at IS NULL AND COALESCE(c.closed_at, UTC_TIMESTAMP(6)) >= c.first_response_due_at) THEN 1 END)
        FROM conversations c`+cohort, args...).Scan(&result.Conversations, &result.Closed, &result.Waiting, &result.Active,
		&result.QueueSamples, &result.AverageQueueSeconds, &result.ResponseSamples, &result.AverageResponseSeconds,
		&result.FirstResponseSLA.Met, &result.FirstResponseSLA.Breached)
	if err != nil {
		return OperationsReport{}, err
	}

	err = tx.QueryRowContext(ctx, `WITH ticket_cohort AS (
        SELECT t.tenant_id, t.id, t.status, t.sla_resolved_at, t.sla_due_at,
            (SELECT e.occurred_at FROM support_ticket_events e
                WHERE e.tenant_id = t.tenant_id AND e.ticket_id = t.id AND e.revision = 1) AS opened_at,
            (SELECT e.occurred_at FROM support_ticket_events e
                WHERE e.tenant_id = t.tenant_id AND e.ticket_id = t.id AND e.event_kind = 'status' AND e.status = 'resolved'
                ORDER BY e.revision LIMIT 1) AS first_resolved_at
        FROM conversations c JOIN support_tickets t ON t.tenant_id = c.tenant_id AND t.conversation_id = c.id`+cohort+`)
        SELECT COUNT(*), COUNT(CASE WHEN status = 'resolved' THEN 1 END),
        COUNT(first_resolved_at), COALESCE(AVG(TIMESTAMPDIFF(MICROSECOND, opened_at, first_resolved_at)), 0) / 1000000,
        COUNT(CASE WHEN sla_resolved_at < sla_due_at THEN 1 END),
        COUNT(CASE WHEN COALESCE(sla_resolved_at, UTC_TIMESTAMP(6)) >= sla_due_at THEN 1 END) FROM ticket_cohort`, args...).Scan(
		&result.Tickets, &result.TicketsResolved, &result.ResolutionSamples, &result.AverageResolutionSeconds,
		&result.ResolutionSLA.Met, &result.ResolutionSLA.Breached)
	if err != nil {
		return OperationsReport{}, err
	}
	var cursor guid.ID
	if query.AfterAgent != "" {
		cursor, err = s.resolveActorID(ctx, a.tenantID, query.AfterAgent)
		if err != nil {
			return OperationsReport{}, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT c.agent_id, COALESCE(sa.display_name, sa.login_name, ''), COUNT(*),
        COUNT(CASE WHEN c.closed_at IS NULL THEN 1 END)
        FROM conversations c LEFT JOIN staff_accounts sa ON sa.tenant_id = c.tenant_id AND sa.actor_id = c.agent_id`+
		cohort+" AND c.agent_id > ? GROUP BY c.agent_id, sa.display_name, sa.login_name ORDER BY c.agent_id LIMIT 100",
		append(args, cursor)...)
	if err != nil {
		return OperationsReport{}, err
	}
	defer rows.Close()
	result.Agents = make([]AgentReport, 0)
	for rows.Next() {
		var agent AgentReport
		if err := rows.Scan(&agent.ID, &agent.Login, &agent.Conversations, &agent.Active); err != nil {
			return OperationsReport{}, err
		}
		result.Agents = append(result.Agents, agent)
	}
	return result, rows.Err()
}
