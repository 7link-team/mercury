package support

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net"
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
		default:
			next(ctx)
			return
		}
		source := s.clientAddresses.source(ctx.RemoteAddr(), ctx.Header("X-Forwarded-For"))
		retryAfter, err := s.countRequest(ctx.Context(), ctx.Operation().OperationID, source, limit)
		if err != nil {
			slog.Error("public request limit failed", "error", err)
			_ = huma.WriteErr(api, ctx, 503, "service temporarily unavailable")
			return
		}
		if retryAfter > 0 {
			ctx.SetHeader("Retry-After", strconv.Itoa(retryAfter))
			_ = huma.WriteErr(api, ctx, 429, "too many requests")
			return
		}
		next(ctx)
	})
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
	if attempts > limit {
		return wait, nil
	}
	return 0, nil
}
