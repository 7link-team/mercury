package support

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/pkg/guid"
)

type AgentShift struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

type AgentSchedule struct {
	Enabled  bool         `json:"enabled"`
	Revision int64        `json:"revision" minimum:"0"`
	Shifts   []AgentShift `json:"shifts" maxItems:"120"`
}

type StaffSchedulePath struct {
	ID string `path:"id" maxLength:"36"`
}

const onShiftSQL = `(NOT a.schedule_enabled OR EXISTS (SELECT 1 FROM agent_shifts sh
    WHERE sh.tenant_id = a.tenant_id AND sh.agent_id = a.id
    AND sh.starts_at <= UTC_TIMESTAMP(6) AND sh.ends_at > UTC_TIMESTAMP(6)))`

func registerSchedules(api huma.API, s *Service) {
	const path = "/v1/staff/{id}/schedule"
	secured(api, "GET", path, "getStaffSchedule", func(ctx context.Context, a actor, in *StaffSchedulePath) (AgentSchedule, error) {
		if a.role != "agent" {
			return AgentSchedule{}, ErrForbidden
		}
		id, err := s.resolveActorID(ctx, a.tenantID, in.ID)
		if err != nil {
			return AgentSchedule{}, err
		}
		if !a.admin && a.id != id {
			return AgentSchedule{}, ErrForbidden
		}
		return s.schedule(ctx, a.tenantID, id)
	})
	secured(api, "PUT", path, "replaceStaffSchedule", func(ctx context.Context, a actor, in *struct {
		StaffSchedulePath
		Body AgentSchedule
	}) (AgentSchedule, error) {
		actorID, err := s.resolveActorID(ctx, a.tenantID, in.ID)
		if err != nil {
			return AgentSchedule{}, err
		}
		return s.replaceSchedule(ctx, a, actorID, in.Body)
	})
}

func (s *Service) schedule(ctx context.Context, tenant guid.ID, id guid.ID) (AgentSchedule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT a.schedule_enabled, a.schedule_revision, sh.starts_at, sh.ends_at
        FROM actors a LEFT JOIN agent_shifts sh ON sh.tenant_id = a.tenant_id AND sh.agent_id = a.id
        WHERE a.tenant_id = ? AND a.id = ? AND a.enabled AND a.role = 'agent' ORDER BY sh.starts_at`, tenant, id)
	if err != nil {
		return AgentSchedule{}, err
	}
	defer rows.Close()
	result := AgentSchedule{Shifts: make([]AgentShift, 0)}
	found := false
	for rows.Next() {
		var start, end sql.NullTime
		if err := rows.Scan(&result.Enabled, &result.Revision, &start, &end); err != nil {
			return AgentSchedule{}, err
		}
		found = true
		if start.Valid {
			result.Shifts = append(result.Shifts, AgentShift{StartsAt: start.Time, EndsAt: end.Time})
		}
	}
	if err := rows.Err(); err != nil {
		return AgentSchedule{}, err
	}
	if !found {
		return AgentSchedule{}, ErrNotFound
	}
	return result, nil
}

func normalizeShifts(shifts []AgentShift) ([]AgentShift, error) {
	if len(shifts) > 120 {
		return nil, ErrInvalid
	}
	result := make([]AgentShift, len(shifts))
	for i, shift := range shifts {
		start, end := shift.StartsAt.UTC().Truncate(time.Microsecond), shift.EndsAt.UTC().Truncate(time.Microsecond)
		if start.Year() < 1000 || end.Year() > 9999 || !start.Before(end) {
			return nil, ErrInvalid
		}
		result[i] = AgentShift{StartsAt: start, EndsAt: end}
	}
	slices.SortFunc(result, func(a, b AgentShift) int { return a.StartsAt.Compare(b.StartsAt) })
	for i := 1; i < len(result); i++ {
		if result[i].StartsAt.Before(result[i-1].EndsAt) {
			return nil, ErrInvalid
		}
	}
	return result, nil
}

func (s *Service) replaceSchedule(ctx context.Context, a actor, id guid.ID, schedule AgentSchedule) (AgentSchedule, error) {
	if !a.admin {
		return AgentSchedule{}, ErrForbidden
	}
	shifts, err := normalizeShifts(schedule.Shifts)
	if err != nil {
		return AgentSchedule{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AgentSchedule{}, err
	}
	defer tx.Rollback()
	if err := enabledAgent(ctx, tx, a.tenantID, id); err != nil {
		return AgentSchedule{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE actors SET schedule_enabled = ?, schedule_revision = schedule_revision + 1
        WHERE tenant_id = ? AND id = ? AND schedule_revision = ?`, schedule.Enabled, a.tenantID, id, schedule.Revision)
	if err != nil {
		return AgentSchedule{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return AgentSchedule{}, err
	}
	if changed != 1 {
		return AgentSchedule{}, ErrConflict
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM agent_shifts WHERE tenant_id = ? AND agent_id = ?", a.tenantID, id); err != nil {
		return AgentSchedule{}, err
	}
	for _, shift := range shifts {
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_shifts (tenant_id, agent_id, starts_at, ends_at)
            VALUES (?, ?, ?, ?)`, a.tenantID, id, shift.StartsAt, shift.EndsAt); err != nil {
			return AgentSchedule{}, err
		}
	}
	if err := s.notify(ctx, tx, actorChannel(a.tenantID, id)); err != nil {
		return AgentSchedule{}, err
	}
	schedule.Revision++
	schedule.Shifts = shifts
	return schedule, tx.Commit()
}
