package support

import (
	"context"
	"database/sql"
	"errors"

	"github.com/centrifugal/centrifuge"
	"sevenlink.im/internal/realtime"

	"sevenlink.im/pkg/guid"
)

func actorChannel(tenant guid.ID, actorID guid.ID) string {
	return "user:" + tenant.String() + ":" + actorID.String()
}

func queueChannel(tenant guid.ID) string { return "queue:" + tenant.String() }

func (s *Service) RealtimeIdentity(ctx context.Context, token string) (realtime.Identity, error) {
	caller, err := s.authenticate(ctx, "Bearer "+token)
	if errors.Is(err, ErrUnauthorized) {
		return realtime.Identity{}, centrifuge.DisconnectInvalidToken
	}
	if err != nil {
		return realtime.Identity{}, err
	}
	who := realtime.Identity{
		UserID:    actorChannel(caller.tenantID, caller.id),
		ExpiresAt: caller.expiresAt,
		Channels:  []string{actorChannel(caller.tenantID, caller.id)},
	}
	if caller.role == "agent" {
		who.Channels = append(who.Channels, queueChannel(caller.tenantID))
	}
	return who, nil
}

func (s *Service) notify(ctx context.Context, tx *sql.Tx, channels ...string) error {
	if !s.realtimeEnabled {
		return nil
	}
	for _, channel := range channels {
		if _, err := tx.ExecContext(ctx, "INSERT INTO realtime_outbox (channel_name) VALUES (?)", channel); err != nil {
			return err
		}
	}
	return nil
}
