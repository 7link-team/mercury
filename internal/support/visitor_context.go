package support

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"sevenlink.im/pkg/guid"
)

// Location is the approximate place of a client IP address.
type Location struct {
	CountryCode string `json:"country_code,omitempty"`
	Region      string `json:"region,omitempty"`
	City        string `json:"city,omitempty"`
	// Sources are the database families that agree on the country.
	Sources []string `json:"sources,omitempty"`
	// Checked is how many databases located the address.
	Checked int `json:"checked,omitempty"`
}

// GeoLocator resolves client IP addresses to locations.
type GeoLocator interface {
	Locate(netip.Addr) (Location, bool)
}

// ConfigureGeoIP sets the location source. Pass nil to disable locations.
func (s *Service) ConfigureGeoIP(locator GeoLocator) { s.geo = locator }

// ConfigureVisitorIP controls whether client IP addresses and locations are stored.
func (s *Service) ConfigureVisitorIP(enabled bool) { s.visitorIPOff.Store(!enabled) }

// ContextItem is the product, order, or service a requester asks about.
type ContextItem struct {
	Type  string `json:"type,omitempty" enum:"product,order,service,other"`
	ID    string `json:"id,omitempty" maxLength:"128"`
	Title string `json:"title,omitempty" maxLength:"200"`
	URL   string `json:"url,omitempty" maxLength:"2048"`
	Price string `json:"price,omitempty" maxLength:"32"`
	// VariantID is the product variant (SKU) the requester asks about.
	VariantID string `json:"variant_id,omitempty" maxLength:"128"`
	// Variant describes the variant for people, such as "Colour: Red / Size: L".
	Variant string `json:"variant,omitempty" maxLength:"120"`
}

// ClientContext is reported by the client when it creates a conversation.
// Agents see these values as unverified.
type ClientContext struct {
	Channel     string       `json:"channel,omitempty" enum:"web,h5,app,desktop,mini_program"`
	PageURL     string       `json:"page_url,omitempty" maxLength:"2048"`
	PageTitle   string       `json:"page_title,omitempty" maxLength:"200"`
	Referrer    string       `json:"referrer,omitempty" maxLength:"2048"`
	Locale      string       `json:"locale,omitempty" maxLength:"35"`
	TimeZone    string       `json:"time_zone,omitempty" maxLength:"64"`
	AppName     string       `json:"app_name,omitempty" maxLength:"64"`
	AppVersion  string       `json:"app_version,omitempty" maxLength:"32"`
	AppPlatform string       `json:"app_platform,omitempty" maxLength:"32"`
	Item        *ContextItem `json:"item,omitempty"`
}

// ConversationContext is what agents see about the requester of a conversation.
type ConversationContext struct {
	ClientIP    string           `json:"client_ip,omitempty"`
	Location    *Location        `json:"location,omitempty"`
	UserAgent   string           `json:"user_agent,omitempty"`
	Channel     string           `json:"channel,omitempty"`
	PageURL     string           `json:"page_url,omitempty"`
	PageTitle   string           `json:"page_title,omitempty"`
	Referrer    string           `json:"referrer,omitempty"`
	Locale      string           `json:"locale,omitempty"`
	TimeZone    string           `json:"time_zone,omitempty"`
	AppName     string           `json:"app_name,omitempty"`
	AppVersion  string           `json:"app_version,omitempty"`
	AppPlatform string           `json:"app_platform,omitempty"`
	Item        *ContextItem     `json:"item,omitempty"`
	Requester   RequesterDetails `json:"requester"`
	CreatedAt   *time.Time       `json:"created_at,omitempty"`
	Presence    *Presence        `json:"presence,omitempty"`
	// Contact is what the requester left instead of waiting.
	Contact *LeftContact `json:"contact,omitempty"`
	// QueueName is the name of the conversation's queue; absent without one.
	QueueName string `json:"queue_name,omitempty"`
}

// LeftContact is a contact left by the requester, with when it was left.
type LeftContact struct {
	Contact
	CreatedAt time.Time `json:"created_at"`
}

// Presence tells whether the requester is connected now and when they were last seen.
type Presence struct {
	// Online is absent when realtime delivery is not configured.
	Online     *bool      `json:"online,omitempty"`
	LastSeenAt *time.Time `json:"last_seen_at,omitempty"`
}

// RequesterDetails adds backend-verified attributes to the requester profile.
type RequesterDetails struct {
	RequesterProfile
	Attributes map[string]string `json:"attributes,omitempty"`
}

var localePattern = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

// headerLocale returns the first language tag of an Accept-Language header,
// used when the client does not report a locale.
func headerLocale(header string) string {
	tag, _, _ := strings.Cut(header, ",")
	tag, _, _ = strings.Cut(tag, ";")
	tag = strings.TrimSpace(tag)
	if len(tag) > 35 || !localePattern.MatchString(tag) {
		return ""
	}
	return tag
}

// plainText accepts optional text that agents see, filtered like other
// requester text: no control or text-direction characters.
func plainText(value string, max int) bool {
	return value == "" || singleLine(value, max)
}

// webURL accepts an optional absolute HTTP(S) address. Credentials and the
// fragment can hold tokens the agent must not see, so either is refused.
func webURL(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 2048 || !utf8.ValidString(value) || strings.ContainsFunc(value, unsafeRune) || strings.Contains(value, "#") {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil
}

func (c *ClientContext) validate() error {
	if c == nil {
		return nil
	}
	valid := plainText(c.PageTitle, 200) && webURL(c.PageURL) && webURL(c.Referrer) &&
		(c.Locale == "" || len(c.Locale) <= 35 && localePattern.MatchString(c.Locale)) &&
		plainText(c.AppName, 64) && plainText(c.AppVersion, 32) && plainText(c.AppPlatform, 32)
	switch c.Channel {
	case "", "web", "h5", "app", "desktop", "mini_program":
	default:
		valid = false
	}
	if c.TimeZone != "" {
		if len(c.TimeZone) > 64 || strings.ContainsAny(c.TimeZone, " \\") || strings.EqualFold(c.TimeZone, "Local") {
			valid = false
		} else if _, err := time.LoadLocation(c.TimeZone); err != nil {
			valid = false
		}
	}
	if item := c.Item; item != nil {
		switch item.Type {
		case "", "product", "order", "service", "other":
		default:
			valid = false
		}
		valid = valid && plainText(item.ID, 128) && plainText(item.Title, 200) && webURL(item.URL) && plainText(item.Price, 32) &&
			plainText(item.VariantID, 128) && plainText(item.Variant, 120)
	}
	if !valid {
		return ErrInvalid
	}
	return nil
}

func validAttributes(attributes map[string]string) bool {
	if len(attributes) > 12 {
		return false
	}
	for label, value := range attributes {
		if label == "" || value == "" || !plainText(label, 32) || !plainText(value, 200) ||
			label != strings.TrimSpace(label) || value != strings.TrimSpace(value) {
			return false
		}
	}
	return true
}

type requestMeta struct {
	remote, forwarded, userAgent, acceptLanguage string
}

type requestMetaKey struct{}

func clip(value string, max int) string {
	if len(value) <= max {
		return value
	}
	value = value[:max]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

// recordContext stores the observed and reported context of a new conversation.
func (s *Service) recordContext(ctx context.Context, tx *sql.Tx, caller actor, conversation guid.ID, reported *ClientContext) error {
	meta, _ := ctx.Value(requestMetaKey{}).(requestMeta)
	var ip, country, region, city, sources string
	checked := 0
	if !s.visitorIPOff.Load() {
		if address, err := netip.ParseAddr(s.clientAddresses.source(meta.remote, meta.forwarded)); err == nil {
			ip = address.String()
			if s.geo != nil {
				if location, found := s.geo.Locate(address); found {
					country, region, city = location.CountryCode, location.Region, location.City
					sources, checked = clip(strings.Join(location.Sources, ","), 64), min(location.Checked, 255)
				}
			}
		}
	}
	userAgent := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, clip(strings.ToValidUTF8(meta.userAgent, ""), 512))
	c := ClientContext{}
	if reported != nil {
		c = *reported
	}
	if c.Locale == "" {
		c.Locale = headerLocale(meta.acceptLanguage)
	}
	item := ContextItem{}
	if c.Item != nil {
		item = *c.Item
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO conversation_contexts (tenant_id, conversation_id, client_ip, country_code, region, city, geo_sources, geo_checked,
		user_agent, channel, app_name, app_version, app_platform, page_url, page_title, referrer, locale, time_zone,
		item_type, item_id, item_title, item_url, item_price, item_variant_id, item_variant, created_by)
		VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
		NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''),
		NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?)`,
		caller.tenantID, conversation, ip, country, region, city, sources, checked, userAgent, c.Channel, c.AppName, c.AppVersion, c.AppPlatform,
		c.PageURL, c.PageTitle, c.Referrer, c.Locale, c.TimeZone, item.Type, item.ID, item.Title, item.URL, item.Price,
		item.VariantID, item.Variant, caller.id)
	return err
}

// agentSeesConversation limits conversation c to those the agent sees in the
// inbox: assigned to them, or waiting unassigned in a queue they belong to.
// It takes the agent's ID twice.
const agentSeesConversation = `(c.agent_id = ? OR (c.agent_id IS NULL AND c.closed_at IS NULL AND (c.queue_id IS NULL OR EXISTS (
	SELECT 1 FROM support_queue_members AS m WHERE m.tenant_id = c.tenant_id AND m.queue_id = c.queue_id AND m.agent_id = ?))))`

// conversationContext returns the context of a conversation the agent can see in the inbox.
func (s *Service) conversationContext(ctx context.Context, caller actor, id guid.ID) (ConversationContext, error) {
	if caller.role != "agent" {
		return ConversationContext{}, ErrNotFound
	}
	var result ConversationContext
	var ip, country, region, city, userAgent, channel, appName, appVersion, appPlatform sql.NullString
	var pageURL, pageTitle, referrer, locale, timeZone, itemType, itemID, itemTitle, itemURL, itemPrice sql.NullString
	var variantID, variant sql.NullString
	var kind, shop, name, label, sources sql.NullString
	var attributes []byte
	var createdAt, lastSeen sql.NullTime
	var checked int
	var queueName sql.NullString
	var requesterID guid.ID
	err := s.db.QueryRowContext(ctx, `SELECT cc.client_ip, cc.country_code, cc.region, cc.city, cc.user_agent, cc.channel,
		cc.app_name, cc.app_version, cc.app_platform, cc.page_url, cc.page_title, cc.referrer, cc.locale, cc.time_zone,
		cc.item_type, cc.item_id, cc.item_title, cc.item_url, cc.item_price, cc.item_variant_id, cc.item_variant, cc.created_at,
		ri.kind, ri.shop, ri.display_name, ri.kind_label, ri.attributes, cc.geo_sources, COALESCE(cc.geo_checked, 0), c.requester_id, a.last_seen_at, sq.name
		FROM conversations AS c
		LEFT JOIN support_queues AS sq ON sq.tenant_id = c.tenant_id AND sq.id = c.queue_id
		JOIN actors AS a ON a.tenant_id = c.tenant_id AND a.id = c.requester_id
		LEFT JOIN conversation_contexts AS cc ON cc.tenant_id = c.tenant_id AND cc.conversation_id = c.id
		LEFT JOIN requester_identities AS ri ON ri.tenant_id = c.tenant_id AND ri.actor_id = c.requester_id
		LEFT JOIN email_conversations AS em ON em.tenant_id = c.tenant_id AND em.conversation_id = c.id
		WHERE c.tenant_id = ? AND c.id = ? AND em.conversation_id IS NULL AND `+agentSeesConversation,
		caller.tenantID, id, caller.id, caller.id).Scan(&ip, &country, &region, &city, &userAgent, &channel,
		&appName, &appVersion, &appPlatform, &pageURL, &pageTitle, &referrer, &locale, &timeZone,
		&itemType, &itemID, &itemTitle, &itemURL, &itemPrice, &variantID, &variant, &createdAt, &kind, &shop, &name, &label, &attributes,
		&sources, &checked, &requesterID, &lastSeen, &queueName)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationContext{}, ErrNotFound
	}
	if err != nil {
		return ConversationContext{}, err
	}
	result = ConversationContext{
		ClientIP: ip.String, UserAgent: userAgent.String, Channel: channel.String,
		AppName: appName.String, AppVersion: appVersion.String, AppPlatform: appPlatform.String,
		PageURL: pageURL.String, PageTitle: pageTitle.String, Referrer: referrer.String, Locale: locale.String, TimeZone: timeZone.String,
		Requester: RequesterDetails{RequesterProfile: RequesterProfile{Kind: "guest"}},
		QueueName: queueName.String,
	}
	if country.Valid || region.Valid || city.Valid {
		result.Location = &Location{CountryCode: country.String, Region: region.String, City: city.String, Checked: checked}
		if sources.String != "" {
			result.Location.Sources = strings.Split(sources.String, ",")
		}
	}
	if itemType.Valid || itemID.Valid || itemTitle.Valid || itemURL.Valid || itemPrice.Valid || variantID.Valid || variant.Valid {
		result.Item = &ContextItem{Type: itemType.String, ID: itemID.String, Title: itemTitle.String, URL: itemURL.String, Price: itemPrice.String,
			VariantID: variantID.String, Variant: variant.String}
	}
	if createdAt.Valid {
		result.CreatedAt = &createdAt.Time
	}
	result.Presence = s.presenceOf(caller.tenantID, requesterID, lastSeen)
	var contact LeftContact
	var email, phone sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT name, email, phone, note, created_at FROM conversation_contacts WHERE tenant_id = ? AND conversation_id = ?`,
		caller.tenantID, id).Scan(&contact.Name, &email, &phone, &contact.Note, &contact.CreatedAt)
	if err == nil {
		contact.Email, contact.Phone = email.String, phone.String
		result.Contact = &contact
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ConversationContext{}, err
	}
	if kind.Valid {
		result.Requester.RequesterProfile = RequesterProfile{Kind: kind.String, Shop: shop.String, Name: name.String, Label: label.String}
		if len(attributes) > 0 {
			if err := json.Unmarshal(attributes, &result.Requester.Attributes); err != nil {
				return ConversationContext{}, err
			}
		}
	}
	return result, nil
}

// changeContextItem replaces the item of the requester's own open
// conversation, such as when they come back from another product page.
// Only the requester may change it, and it is validated like the item
// reported when the conversation was created.
func (s *Service) changeContextItem(ctx context.Context, caller actor, id guid.ID, item ContextItem) (ContextItem, error) {
	if caller.role != "guest" {
		return ContextItem{}, ErrForbidden
	}
	if err := (&ClientContext{Item: &item}).validate(); err != nil {
		return ContextItem{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ContextItem{}, err
	}
	defer tx.Rollback()
	conversation, err := scanConversation(tx.QueryRowContext(ctx, "SELECT "+conversationColumns+
		" FROM conversations WHERE tenant_id = ? AND id = ? FOR UPDATE", caller.tenantID, id))
	if err != nil {
		return ContextItem{}, err
	}
	if conversation.RequesterID != caller.id {
		return ContextItem{}, ErrNotFound
	}
	if conversation.ClosedAt != nil {
		return ContextItem{}, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO conversation_contexts (tenant_id, conversation_id, item_type, item_id, item_title, item_url, item_price,
		item_variant_id, item_variant, created_by) VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?)
		ON DUPLICATE KEY UPDATE item_type = VALUES(item_type), item_id = VALUES(item_id), item_title = VALUES(item_title), item_url = VALUES(item_url),
		item_price = VALUES(item_price), item_variant_id = VALUES(item_variant_id), item_variant = VALUES(item_variant)`,
		caller.tenantID, id, item.Type, item.ID, item.Title, item.URL, item.Price, item.VariantID, item.Variant, caller.id)
	if err != nil {
		return ContextItem{}, err
	}
	channel := queueChannel(caller.tenantID)
	if !conversation.AgentID.Zero() {
		channel = actorChannel(caller.tenantID, conversation.AgentID)
	}
	if err := s.notify(ctx, tx, actorChannel(caller.tenantID, caller.id), channel); err != nil {
		return ContextItem{}, err
	}
	return item, tx.Commit()
}
