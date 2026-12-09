package rtc

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrUnavailable = errors.New("RTC provider unavailable")

type Ref struct {
	Provider string `json:"provider"`
	Version  string `json:"version"`
}

type Credentials struct {
	Provider    string    `json:"provider"`
	Room        string    `json:"room"`
	Participant string    `json:"participant"`
	ExpiresAt   time.Time `json:"expires_at"`
	Token       string    `json:"token"`
	AppID       string    `json:"app_id,omitempty"`
}

// Adapter issues credentials for a stable room name. Implementations must
// complete promptly and respect context cancellation.
type Adapter interface {
	Issue(ctx context.Context, room, participant string, expiresAt time.Time) (Credentials, error)
}

type Registry struct {
	providers map[Ref]Adapter
	tenants   map[string]Ref
	// fallback serves every tenant not listed in tenants, when set.
	fallback *Ref
}

func NewRegistry(providers map[Ref]Adapter, tenants map[string]Ref) (*Registry, error) {
	r := &Registry{providers: make(map[Ref]Adapter, len(providers)), tenants: make(map[string]Ref, len(tenants))}
	for ref, adapter := range providers {
		if ref.Provider == "" || len(ref.Provider) > 32 || ref.Version == "" || len(ref.Version) > 48 || adapter == nil {
			return nil, errors.New("invalid RTC provider registration")
		}
		r.providers[ref] = adapter
	}
	for tenant, ref := range tenants {
		if r.providers[ref] == nil {
			return nil, fmt.Errorf("RTC tenant %q selects an unregistered provider version", tenant)
		}
		r.tenants[tenant] = ref
	}
	return r, nil
}

func (r *Registry) Select(tenant string) (Ref, bool) {
	ref, ok := r.tenants[tenant]
	if !ok && r.fallback != nil {
		return *r.fallback, true
	}
	return ref, ok
}

func (r *Registry) Issue(ctx context.Context, ref Ref, room, participant string, expiry time.Time) (Credentials, error) {
	adapter := r.providers[ref]
	if adapter == nil {
		return Credentials{}, ErrUnavailable
	}
	credentials, err := adapter.Issue(ctx, room, participant, expiry)
	if err != nil {
		return Credentials{}, err
	}
	credentials.Provider = ref.Provider
	credentials.Room = room
	credentials.Participant = participant
	credentials.ExpiresAt = expiry
	return credentials, nil
}
