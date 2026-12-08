package support

import (
	"context"
)

func (s *Service) activeCalls(ctx context.Context, actor actor) ([]Call, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+callColumns+` FROM calls
		WHERE tenant_id = ? AND deadline > CURRENT_TIMESTAMP(6)
		AND (caller_id = ? OR callee_id = ?) AND state IN ('ringing','accepted')
		AND EXISTS (
			SELECT 1 FROM conversations AS c
			WHERE c.tenant_id = calls.tenant_id AND c.id = calls.conversation_id
			AND (c.requester_id = ? OR c.agent_id = ?)
		)
		ORDER BY created_at DESC, id DESC LIMIT 100`,
		actor.tenantID, actor.id, actor.id, actor.id, actor.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	calls := make([]Call, 0)
	for rows.Next() {
		call, err := scanCall(rows)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
	}
	return calls, rows.Err()
}
