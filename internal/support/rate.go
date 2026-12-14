package support

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

type ClientAddresses struct {
	proxies []netip.Prefix
}

func ParseTrustedProxies(config string) (ClientAddresses, error) {
	var result ClientAddresses
	if strings.TrimSpace(config) == "" {
		return result, nil
	}
	for _, entry := range strings.Split(config, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(entry))
		if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
			return ClientAddresses{}, fmt.Errorf("invalid trusted proxy prefix %q", entry)
		}
		result.proxies = append(result.proxies, prefix.Masked())
	}
	return result, nil
}

func (p ClientAddresses) trusted(ip netip.Addr) bool {
	for _, prefix := range p.proxies {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func (p ClientAddresses) source(remote, forwarded string) string {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.WithZone("").Unmap()
	if !p.trusted(peer) || forwarded == "" || len(forwarded) > 2048 {
		return peer.String()
	}
	addresses := strings.Split(forwarded, ",")
	for i := len(addresses) - 1; i >= 0; i-- {
		ip, err := netip.ParseAddr(strings.TrimSpace(addresses[i]))
		if err != nil || ip.Zone() != "" {
			return peer.String()
		}
		ip = ip.Unmap()
		if !p.trusted(ip) {
			return ip.String()
		}
	}
	return peer.String()
}

func (s *Service) protectPublicEndpoints(api huma.API) {
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		var limit int
		switch ctx.Operation().OperationID {
		case "openGuestSession":
			limit = 30
		case "loginStaff":
			limit = 12
		case "acceptStaffInvite", "setupFirstAdmin":
			limit = 12
		case "redeemSessionHandoff":
			limit = 60
		case "showNotificationUnsubscribe", "applyNotificationUnsubscribe":
			limit = 30
		default:
			next(ctx)
			return
		}
		source := s.clientAddresses.source(ctx.RemoteAddr(), ctx.Header("X-Forwarded-For"))
		if s.overLimit(api, ctx, ctx.Operation().OperationID, limitSource(source), limit) {
			return
		}
		if ctx.Operation().OperationID == "loginStaff" {
			ctx = huma.WithValue(ctx, loginSourceKey{}, limitSource(source))
		}
		next(ctx)
	})
}

// GuestQuotas bound what an anonymous visitor may do each minute. Each limit
// applies to the session; writes and new conversations also to the client
// address, so opening a new session per request does not escape them. Real
// visitors stay far below the defaults.
type GuestQuotas struct {
	Reads, Writes, Conversations, Attachments int // per session
	AddressWrites, AddressConversations       int // per client address (IPv6 by /64)
}

// DefaultGuestQuotas are the limits used unless SetGuestQuotas replaces them.
var DefaultGuestQuotas = GuestQuotas{Reads: 240, Writes: 120, Conversations: 10, Attachments: 10,
	AddressWrites: 600, AddressConversations: 30}

// SetGuestQuotas replaces the guest limits before serving requests.
func (s *Service) SetGuestQuotas(quotas GuestQuotas) { s.guestQuotas = &quotas }

// guestOverQuota answers 429 and returns true when a guest request exceeds a quota.
func (s *Service) guestOverQuota(api huma.API, ctx huma.Context, caller actor) bool {
	quotas := DefaultGuestQuotas
	if s.guestQuotas != nil {
		quotas = *s.guestQuotas
	}
	session := caller.tenantID.String() + "/" + caller.id.String()
	operation := ctx.Operation()
	if operation.Method == http.MethodGet || operation.Method == http.MethodHead {
		return s.overLimit(api, ctx, "guest-read", session, quotas.Reads)
	}
	source := limitSource(s.clientAddresses.source(ctx.RemoteAddr(), ctx.Header("X-Forwarded-For")))
	if s.overLimit(api, ctx, "guest-write", session, quotas.Writes) ||
		s.overLimit(api, ctx, "guest-address-write", source, quotas.AddressWrites) {
		return true
	}
	switch operation.OperationID {
	case "createConversation":
		return s.overLimit(api, ctx, "guest-conversation", session, quotas.Conversations) ||
			s.overLimit(api, ctx, "guest-address-conversation", source, quotas.AddressConversations)
	case "sendAttachment":
		return s.overLimit(api, ctx, "guest-attachment", session, quotas.Attachments)
	}
	return false
}

// overLimit counts a request in a one-minute bucket and answers 429, or 503
// when the count cannot be stored, returning true when the request must stop.
func (s *Service) overLimit(api huma.API, ctx huma.Context, scope, key string, limit int) bool {
	retryAfter, err := s.countRequest(ctx.Context(), scope, key, limit)
	if err != nil {
		slog.Error("request limit failed", "scope", scope, "error", err)
		_ = huma.WriteErr(api, ctx, 503, "service temporarily unavailable")
		return true
	}
	if retryAfter > 0 {
		ctx.SetHeader("Retry-After", strconv.Itoa(retryAfter))
		_ = huma.WriteErr(api, ctx, 429, "too many requests")
		return true
	}
	return false
}

// limitSource is the bucket for a client address: IPv4 as is, IPv6 by its /64,
// because one subscriber usually holds a whole /64 and could rotate within it.
func limitSource(source string) string {
	ip, err := netip.ParseAddr(source)
	if err != nil || ip.Is4() {
		return source
	}
	return netip.PrefixFrom(ip, 64).Masked().String()
}

func (s *Service) countRequest(ctx context.Context, operation, source string, limit int) (int, error) {
	bucket := sha256.Sum256([]byte(operation + ":" + source))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO request_limits (bucket_hash, window_until, attempts)
		VALUES (?, CURRENT_TIMESTAMP + INTERVAL 60 SECOND, 1)
		ON DUPLICATE KEY UPDATE
			attempts = IF(window_until <= CURRENT_TIMESTAMP, 1, LEAST(attempts + 1, ?)),
			window_until = IF(window_until <= CURRENT_TIMESTAMP, CURRENT_TIMESTAMP + INTERVAL 60 SECOND, window_until)`,
		bucket[:], limit+1)
	if err != nil {
		return 0, err
	}
	var attempts, wait int
	err = tx.QueryRowContext(ctx, `SELECT attempts, GREATEST(1,TIMESTAMPDIFF(SECOND,CURRENT_TIMESTAMP,window_until))
		FROM request_limits WHERE bucket_hash = ?`, bucket[:]).Scan(&attempts, &wait)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if rand.IntN(64) == 0 {
		// Expired windows carry nothing worth keeping; clear a few now and then.
		_, _ = s.db.ExecContext(ctx, `DELETE FROM request_limits WHERE window_until < CURRENT_TIMESTAMP - INTERVAL 1 MINUTE LIMIT 500`)
	}
	if attempts > limit {
		return wait, nil
	}
	return 0, nil
}
