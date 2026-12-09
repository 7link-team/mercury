package support

import (
	"context"
	"strings"
	"unicode/utf8"
)

// Capabilities lists optional features available to the caller.
type Capabilities struct {
	Voice       bool `json:"voice"`
	Attachments bool `json:"attachments"`
	// PlatformSupport reports whether the caller's tenant is linked to a
	// platform tenant that its agents can contact as merchant requesters.
	PlatformSupport bool `json:"platform_support"`
	// PlatformName names the parent organization that platform support
	// reaches, when the tenant was placed under one by its platform.
	PlatformName string `json:"platform_name,omitempty"`
}

// platformLinkFor returns the organization the caller's agents can contact:
// a link from IM_REQUESTER_CONFIG, or else the tenant's parent organization.
func (s *Service) platformLinkFor(ctx context.Context, caller actor) (platformLink, bool, error) {
	if caller.role != "agent" {
		return platformLink{}, false, nil
	}
	var slug, parentSlug, parentName, kind string
	if err := s.db.QueryRowContext(ctx, `SELECT t.slug, COALESCE(t.kind, ''), COALESCE(p.slug, ''), COALESCE(p.display_name, '')
		FROM tenants AS t LEFT JOIN tenants AS p ON p.id = t.parent_id AND p.disabled_at IS NULL WHERE t.id = ?`,
		caller.tenantID).Scan(&slug, &kind, &parentSlug, &parentName); err != nil {
		return platformLink{}, false, lookupError(err)
	}
	if link, linked := s.platformLinks[slug]; linked {
		return link, true, nil
	}
	if parentSlug == "" {
		return platformLink{}, false, nil
	}
	return platformLink{platform: parentSlug, shop: slug, name: parentName, kind: kind}, true, nil
}

// openPlatformSupport issues a platform tenant session for an agent of a
// linked merchant tenant. The agent becomes a merchant requester for the
// configured shop, so the platform sees one stable identity per agent.
func (s *Service) openPlatformSupport(ctx context.Context, caller actor) (Session, error) {
	if caller.role != "agent" {
		return Session{}, ErrForbidden
	}
	link, linked, err := s.platformLinkFor(ctx, caller)
	if err != nil {
		return Session{}, err
	}
	if !linked {
		return Session{}, ErrNotFound
	}
	target, err := readOrg(ctx, s.db, link.platform)
	if err != nil {
		return Session{}, lookupError(err)
	}
	if err := s.refuseDisabled(ctx, target.id); err != nil {
		return Session{}, err
	}
	var tenantName, login string
	if err := s.db.QueryRowContext(ctx, `SELECT t.display_name, COALESCE(a.display_name, a.login_name, '') FROM tenants AS t
		LEFT JOIN staff_accounts AS a ON a.tenant_id = t.id AND a.actor_id = ?
		WHERE t.id = ?`, caller.id, caller.tenantID).Scan(&tenantName, &login); err != nil {
		return Session{}, lookupError(err)
	}
	name := strings.TrimSpace(tenantName)
	if login != "" {
		name += " · " + login
	}
	if utf8.RuneCountInString(name) > 160 {
		name = strings.TrimSpace(string([]rune(name)[:160]))
	}
	return s.issueRequesterSession(ctx, link.platform, requesterIdentity{
		Kind: "merchant", Subject: "staff:" + caller.tenantID.String() + ":" + caller.id.String(),
		Shop: link.shop, QueueID: link.queueID, DisplayName: name, KindLabel: link.kind,
	})
}
