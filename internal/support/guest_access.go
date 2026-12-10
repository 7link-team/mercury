package support

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

// GuestAccess tells a tenant administrator whether anonymous visitors may
// chat. Applies is false without a platform: then anyone may always chat.
type GuestAccess struct {
	Open    bool `json:"open"`
	Applies bool `json:"applies"`
}

// GuestAccessChange opens or closes anonymous chat for the caller's organization.
type GuestAccessChange struct {
	Open bool `json:"open"`
}

func (s *Service) registerGuestAccess(api huma.API) {
	secured(api, "GET", "/v1/console/guest-access", "getGuestAccess", func(ctx context.Context, a actor, _ *struct{}) (GuestAccess, error) {
		return s.guestAccess(ctx, a)
	})
	secured(api, "PUT", "/v1/console/guest-access", "putGuestAccess", func(ctx context.Context, a actor, in *struct{ Body GuestAccessChange }) (GuestAccess, error) {
		if !a.admin || a.role != "agent" {
			return GuestAccess{}, ErrForbidden
		}
		// guests_open_by records who opened or last closed it.
		if _, err := s.db.ExecContext(ctx, `UPDATE tenants SET guests_open_at = IF(?, COALESCE(guests_open_at, CURRENT_TIMESTAMP(6)), NULL),
			guests_open_by = ? WHERE id = ?`, in.Body.Open, a.id, a.tenantID); err != nil {
			return GuestAccess{}, err
		}
		return s.guestAccess(ctx, a)
	})
}

func (s *Service) guestAccess(ctx context.Context, a actor) (GuestAccess, error) {
	if !a.admin || a.role != "agent" {
		return GuestAccess{}, ErrForbidden
	}
	access := GuestAccess{Applies: s.platform != nil}
	err := s.db.QueryRowContext(ctx, `SELECT guests_open_at IS NOT NULL FROM tenants WHERE id = ?`, a.tenantID).Scan(&access.Open)
	if !access.Applies {
		access.Open = true
	}
	return access, lookupError(err)
}
