package support

import (
	"context"
	"database/sql"

	"sevenlink.im/pkg/guid"
)

func (s *Service) queueCallPush(ctx context.Context, tx *sql.Tx, tenant guid.ID, call Call) error {
	if s.push["pushkit"] == nil && s.push["fcm"] == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO push_outbox
		(tenant_id, conversation_id, call_id, session_hash, installation_id, platform, device_token_hash, expires_at)
		SELECT s.tenant_id, ?, ?, d.session_hash, d.installation_id, d.platform, d.device_token_hash, LEAST(s.expires_at, ?)
		FROM chat_sessions s JOIN push_devices d ON d.session_hash = s.token_hash
		WHERE s.tenant_id = ? AND s.actor_id = ? AND s.expires_at > UTC_TIMESTAMP()
		AND ((? AND d.platform = 'pushkit') OR (? AND d.platform = 'fcm'))`,
		call.ConversationID, call.ID, call.Deadline, tenant, call.CalleeID, s.push["pushkit"] != nil, s.push["fcm"] != nil)
	return err
}
