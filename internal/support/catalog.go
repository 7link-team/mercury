package support

// Product catalog: agents search the integrating platform's products live and
// send product cards that the server builds from them. IM stores no catalog;
// it calls the platform at IM_PLATFORM_CATALOG_URL with a token signed by its
// own key (catalog_keys.go). See docs/product-catalog.md.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"sevenlink.im/internal/settings"
	"sevenlink.im/pkg/guid"
)

var (
	// ErrCatalogUnavailable means the platform catalog could not be read:
	// unreachable, too slow, an error status, or a response that breaks the contract.
	ErrCatalogUnavailable = errors.New("catalog_unavailable")
	// ErrVariantRequired means the product has variants and none was chosen.
	ErrVariantRequired = errors.New("variant_required")
	// ErrUnknownVariant means the variant is not one of the product's variants.
	ErrUnknownVariant = errors.New("unknown_variant")
)

const (
	catalogTimeout         = 3 * time.Second
	catalogMaxBody         = 1 << 20
	catalogCacheTTL        = 30 * time.Second
	catalogCacheSize       = 2048
	maxCatalogOptions      = 3
	maxCatalogOptionValues = 100
	maxCatalogVariants     = 100
	maxCatalogCursor       = 512
	maxCatalogRedirects    = 3
)

// CatalogOption is one way a product varies, such as colour or size.
type CatalogOption struct {
	Name   string   `json:"name" doc:"Option name such as Colour; 1–32 characters"`
	Values []string `json:"values" doc:"The values in display order; 1–120 characters each, at most 100"`
}

// CatalogVariant is one purchasable combination of option values (a SKU).
type CatalogVariant struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	// Options names a value of every product option, keyed by option name.
	Options   map[string]string `json:"options"`
	Price     string            `json:"price,omitempty" doc:"Display text; the product price applies when absent"`
	Image     string            `json:"image,omitempty"`
	URL       string            `json:"url,omitempty"`
	Available bool              `json:"available" doc:"false shows the variant as out of stock"`
}

// CatalogProduct is a product as the platform describes it, validated by IM.
type CatalogProduct struct {
	ID       string           `json:"id"`
	Title    string           `json:"title"`
	Image    string           `json:"image,omitempty"`
	URL      string           `json:"url,omitempty"`
	Price    string           `json:"price,omitempty" doc:"Display text such as RM 59.00"`
	Options  []CatalogOption  `json:"options"`
	Variants []CatalogVariant `json:"variants"`
}

// CatalogPage is one page of search results.
type CatalogPage struct {
	Items []CatalogProduct `json:"items"`
	// NextCursor fetches the next page; absent on the last page.
	NextCursor string `json:"next_cursor,omitempty"`
}

type cachedProduct struct {
	product CatalogProduct
	expires time.Time
}

type catalogClient struct {
	base     string // without a trailing slash
	audience string // the origin of base
	client   *http.Client
	keys     *signingKeys

	mu    sync.Mutex
	cache map[string]cachedProduct
}

// ConfigureCatalog turns on the product catalog with the platform's base URL
// (IM_PLATFORM_CATALOG_URL). secrets encrypts IM's signing key and must have
// IM_SETTINGS_KEY.
func (s *Service) ConfigureCatalog(baseURL string, secrets *settings.Store) error {
	address, err := url.Parse(baseURL)
	if err != nil || address.Host == "" || address.User != nil || address.Fragment != "" || address.RawQuery != "" || address.Opaque != "" {
		return errors.New("IM_PLATFORM_CATALOG_URL must be an absolute URL without credentials, query or fragment")
	}
	host := address.Hostname()
	loopback := host == "localhost"
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		loopback = true
	}
	if address.Scheme != "https" && !(address.Scheme == "http" && loopback) {
		return errors.New("IM_PLATFORM_CATALOG_URL must use HTTPS")
	}
	if secrets == nil || !secrets.CanSeal() {
		return errors.New("IM_SETTINGS_KEY is required with IM_PLATFORM_CATALOG_URL")
	}
	origin := address.Scheme + "://" + strings.ToLower(address.Host)
	address.Host = strings.ToLower(address.Host)
	client := &http.Client{Timeout: catalogTimeout, CheckRedirect: func(request *http.Request, via []*http.Request) error {
		if len(via) >= maxCatalogRedirects {
			return errors.New("too many redirects")
		}
		if request.URL.Scheme+"://"+strings.ToLower(request.URL.Host) != origin {
			return fmt.Errorf("redirect to another host: %s", request.URL.Host)
		}
		return nil
	}}
	s.catalog = &catalogClient{base: strings.TrimRight(address.String(), "/"), audience: origin, client: client,
		keys: &signingKeys{db: s.db, secrets: secrets}, cache: map[string]cachedProduct{}}
	return nil
}

// catalogCall is on whose behalf IM calls the platform.
type catalogCall struct {
	caller actor
	tenant string // the organization ID the platform knows: the tenant slug
	locale string
}

func (s *Service) catalogCall(ctx context.Context, caller actor, locale string) (catalogCall, error) {
	call := catalogCall{caller: caller, locale: locale}
	if err := s.db.QueryRowContext(ctx, `SELECT slug FROM tenants WHERE id = ?`, caller.tenantID).Scan(&call.tenant); err != nil {
		return catalogCall{}, lookupError(err)
	}
	if call.locale == "" {
		meta, _ := ctx.Value(requestMetaKey{}).(requestMeta)
		call.locale = headerLocale(meta.acceptLanguage)
	}
	return call, nil
}

// errPlatformNotFound is a 404 from the platform.
var errPlatformNotFound = errors.New("platform answered 404")

func (c *catalogClient) fetch(ctx context.Context, call catalogCall, path string, query url.Values) ([]byte, error) {
	token, err := c.keys.token(ctx, c.audience, call.tenant, call.caller)
	if err != nil {
		slog.Error("catalog token not signed", "tenant", call.tenant, "error", err)
		return nil, ErrCatalogUnavailable
	}
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	if call.locale != "" {
		request.Header.Set("Accept-Language", call.locale)
	}
	response, err := c.client.Do(request)
	if err != nil {
		slog.Warn("catalog request failed", "tenant", call.tenant, "path", path, "error", err)
		return nil, ErrCatalogUnavailable
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, errPlatformNotFound
	default:
		slog.Warn("catalog request failed", "tenant", call.tenant, "path", path, "status", response.StatusCode)
		return nil, ErrCatalogUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, catalogMaxBody+1))
	if err == nil && len(body) > catalogMaxBody {
		err = fmt.Errorf("response is larger than %d bytes", catalogMaxBody)
	}
	if err != nil {
		slog.Warn("catalog response unreadable", "tenant", call.tenant, "path", path, "error", err)
		return nil, ErrCatalogUnavailable
	}
	return body, nil
}

func (c *catalogClient) search(ctx context.Context, call catalogCall, q, cursor string, limit int) (CatalogPage, error) {
	query := url.Values{"limit": {strconv.Itoa(limit)}}
	if q != "" {
		query.Set("q", q)
	}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	body, err := c.fetch(ctx, call, "/products", query)
	if errors.Is(err, errPlatformNotFound) {
		slog.Warn("catalog search answered 404; check IM_PLATFORM_CATALOG_URL", "tenant", call.tenant)
		return CatalogPage{}, ErrCatalogUnavailable
	}
	if err != nil {
		return CatalogPage{}, err
	}
	var raw struct {
		Items      []json.RawMessage `json:"items"`
		NextCursor string            `json:"next_cursor"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		slog.Warn("catalog search response is not a page", "tenant", call.tenant, "error", err)
		return CatalogPage{}, ErrCatalogUnavailable
	}
	page := CatalogPage{Items: []CatalogProduct{}}
	dropped := 0
	for _, item := range raw.Items {
		if len(page.Items) == limit {
			break
		}
		if product, ok := normalizeProduct(item); ok {
			page.Items = append(page.Items, product)
		} else {
			dropped++
		}
	}
	if validCursor(raw.NextCursor) {
		page.NextCursor = raw.NextCursor
	} else if raw.NextCursor != "" {
		slog.Warn("catalog cursor dropped", "tenant", call.tenant, "length", len(raw.NextCursor))
	}
	if dropped > 0 {
		slog.Warn("catalog products dropped", "tenant", call.tenant, "count", dropped)
	}
	return page, nil
}

// product returns one product, from a cache of at most 30 seconds per
// organization, language and product.
func (c *catalogClient) product(ctx context.Context, call catalogCall, id string) (CatalogProduct, error) {
	key := call.tenant + "\x00" + call.locale + "\x00" + id
	now := time.Now()
	c.mu.Lock()
	cached, found := c.cache[key]
	c.mu.Unlock()
	if found && now.Before(cached.expires) {
		return cached.product, nil
	}
	body, err := c.fetch(ctx, call, "/products/"+url.PathEscape(id), nil)
	if errors.Is(err, errPlatformNotFound) {
		return CatalogProduct{}, ErrNotFound
	}
	if err != nil {
		return CatalogProduct{}, err
	}
	product, ok := normalizeProduct(body)
	if !ok || product.ID != id {
		slog.Warn("catalog product is invalid", "tenant", call.tenant, "product", id)
		return CatalogProduct{}, ErrCatalogUnavailable
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.cache) >= catalogCacheSize {
		for name, entry := range c.cache {
			if !now.Before(entry.expires) {
				delete(c.cache, name)
			}
		}
		if len(c.cache) >= catalogCacheSize {
			clear(c.cache)
		}
	}
	c.cache[key] = cachedProduct{product: product, expires: now.Add(catalogCacheTTL)}
	return product, nil
}

func validCursor(cursor string) bool {
	if cursor == "" || len(cursor) > maxCatalogCursor {
		return false
	}
	for i := 0; i < len(cursor); i++ {
		if cursor[i] < 0x21 || cursor[i] > 0x7e {
			return false
		}
	}
	return true
}

// catalogLine trims a platform value and checks it like card text.
func catalogLine(value string, max int, required bool) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", !required
	}
	return value, singleLine(value, max)
}

func catalogLink(value string) (string, bool) {
	value = strings.TrimSpace(value)
	return value, httpsURL(value)
}

// normalizeProduct validates one product of the platform contract. A product
// that breaks it is refused; an invalid variant is left out, but a product
// whose variants are all invalid is refused, so no card is sent without a
// variant the platform meant to require.
func normalizeProduct(raw json.RawMessage) (CatalogProduct, bool) {
	var in struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Image   string `json:"image"`
		URL     string `json:"url"`
		Price   string `json:"price"`
		Options []struct {
			Name   string   `json:"name"`
			Values []string `json:"values"`
		} `json:"options"`
		Variants []json.RawMessage `json:"variants"`
	}
	if json.Unmarshal(raw, &in) != nil || len(in.Options) > maxCatalogOptions || len(in.Variants) > maxCatalogVariants {
		return CatalogProduct{}, false
	}
	product := CatalogProduct{Options: []CatalogOption{}, Variants: []CatalogVariant{}}
	checks := make([]bool, 5)
	product.ID, checks[0] = catalogLine(in.ID, 128, true)
	product.Title, checks[1] = catalogLine(in.Title, 120, true)
	product.Price, checks[2] = catalogLine(in.Price, 32, false)
	product.Image, checks[3] = catalogLink(in.Image)
	product.URL, checks[4] = catalogLink(in.URL)
	for _, ok := range checks {
		if !ok {
			return CatalogProduct{}, false
		}
	}
	values := map[string]map[string]bool{}
	for _, option := range in.Options {
		name, ok := catalogLine(option.Name, 32, true)
		if !ok || values[name] != nil || len(option.Values) == 0 || len(option.Values) > maxCatalogOptionValues {
			return CatalogProduct{}, false
		}
		normalized := CatalogOption{Name: name, Values: make([]string, 0, len(option.Values))}
		values[name] = map[string]bool{}
		for _, value := range option.Values {
			value, ok := catalogLine(value, 120, true)
			if !ok || values[name][value] {
				return CatalogProduct{}, false
			}
			values[name][value] = true
			normalized.Values = append(normalized.Values, value)
		}
		product.Options = append(product.Options, normalized)
	}
	seen := map[string]bool{}
	for _, item := range in.Variants {
		variant, ok := normalizeVariant(item, values)
		if ok && !seen[variant.ID] {
			seen[variant.ID] = true
			product.Variants = append(product.Variants, variant)
		}
	}
	if len(in.Variants) > 0 && len(product.Variants) == 0 {
		return CatalogProduct{}, false
	}
	return product, true
}

func normalizeVariant(raw json.RawMessage, values map[string]map[string]bool) (CatalogVariant, bool) {
	var in struct {
		ID        string            `json:"id"`
		Title     string            `json:"title"`
		Options   map[string]string `json:"options"`
		Price     string            `json:"price"`
		Image     string            `json:"image"`
		URL       string            `json:"url"`
		Available bool              `json:"available"`
	}
	if json.Unmarshal(raw, &in) != nil || len(in.Options) != len(values) {
		return CatalogVariant{}, false
	}
	variant := CatalogVariant{Available: in.Available, Options: map[string]string{}}
	checks := make([]bool, 5)
	variant.ID, checks[0] = catalogLine(in.ID, 128, true)
	variant.Title, checks[1] = catalogLine(in.Title, 120, false)
	variant.Price, checks[2] = catalogLine(in.Price, 32, false)
	variant.Image, checks[3] = catalogLink(in.Image)
	variant.URL, checks[4] = catalogLink(in.URL)
	for _, ok := range checks {
		if !ok {
			return CatalogVariant{}, false
		}
	}
	for name, value := range in.Options {
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !values[name][value] {
			return CatalogVariant{}, false
		}
		variant.Options[name] = value
	}
	return variant, len(variant.Options) == len(values)
}

// catalogCard builds the card of a product and, when it has variants, the
// chosen one: the variant's option values become the fields, and its price,
// image and link replace the product's.
func catalogCard(product CatalogProduct, variantID string) (Card, error) {
	card := Card{Template: "product", ID: product.ID, Title: product.Title, Price: product.Price,
		Image: product.Image, URL: product.URL, Source: "catalog"}
	if len(product.Variants) == 0 {
		if variantID != "" {
			return Card{}, ErrUnknownVariant
		}
		return card, nil
	}
	if variantID == "" {
		return Card{}, ErrVariantRequired
	}
	for _, variant := range product.Variants {
		if variant.ID != variantID {
			continue
		}
		card.VariantID = variant.ID
		if variant.Price != "" {
			card.Price = variant.Price
		}
		if variant.Image != "" {
			card.Image = variant.Image
		}
		if variant.URL != "" {
			card.URL = variant.URL
		}
		for _, option := range product.Options {
			card.Fields = append(card.Fields, CardField{Label: option.Name, Value: variant.Options[option.Name]})
		}
		available := variant.Available
		card.Available = &available
		return card, nil
	}
	return Card{}, ErrUnknownVariant
}

func hasVariant(product CatalogProduct, variantID string) bool {
	for _, variant := range product.Variants {
		if variant.ID == variantID {
			return true
		}
	}
	return false
}

// catalogConversation returns the product of a conversation's context and
// its language, for a requester's own conversation or one the agent can see.
func (s *Service) catalogConversation(ctx context.Context, caller actor, id guid.ID) (item, locale string, err error) {
	query := `SELECT COALESCE(cc.item_type, ''), COALESCE(cc.item_id, ''), COALESCE(cc.locale, '')
		FROM conversations AS c LEFT JOIN conversation_contexts AS cc ON cc.tenant_id = c.tenant_id AND cc.conversation_id = c.id
		WHERE c.tenant_id = ? AND c.id = ? AND `
	args := []any{caller.tenantID, id}
	switch caller.role {
	case "guest":
		query += `c.requester_id = ?`
		args = append(args, caller.id)
	case "agent":
		query += agentSeesConversation
		args = append(args, caller.id, caller.id)
	default:
		return "", "", ErrNotFound
	}
	var kind string
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&kind, &item, &locale); err != nil {
		return "", "", lookupError(err)
	}
	if kind != "" && kind != "product" {
		item = ""
	}
	return item, locale, nil
}

func (s *Service) searchCatalog(ctx context.Context, caller actor, q, cursor string, limit int) (CatalogPage, error) {
	if s.catalog == nil {
		return CatalogPage{}, ErrNotFound
	}
	if caller.role != "agent" {
		return CatalogPage{}, ErrForbidden
	}
	if q != "" && !singleLine(q, 100) || cursor != "" && !validCursor(cursor) {
		return CatalogPage{}, ErrInvalid
	}
	call, err := s.catalogCall(ctx, caller, "")
	if err != nil {
		return CatalogPage{}, err
	}
	return s.catalog.search(ctx, call, strings.TrimSpace(q), cursor, limit)
}

// catalogProduct looks a product up for an agent, or for a requester only
// when it is the product of their own conversation's context.
func (s *Service) catalogProduct(ctx context.Context, caller actor, id, conversation string) (CatalogProduct, error) {
	if s.catalog == nil {
		return CatalogProduct{}, ErrNotFound
	}
	if !singleLine(id, 128) {
		return CatalogProduct{}, ErrNotFound
	}
	locale := ""
	if conversation != "" || caller.role != "agent" {
		room, err := s.resolveConversationID(ctx, caller.tenantID, conversation)
		if err != nil {
			return CatalogProduct{}, err
		}
		item, language, err := s.catalogConversation(ctx, caller, room)
		if err != nil {
			return CatalogProduct{}, err
		}
		if caller.role != "agent" && item != id {
			return CatalogProduct{}, ErrNotFound
		}
		locale = language
	}
	call, err := s.catalogCall(ctx, caller, locale)
	if err != nil {
		return CatalogProduct{}, err
	}
	return s.catalog.product(ctx, call, id)
}

// storedCard is the card message a caller already sent with this request key.
func (s *Service) storedCard(ctx context.Context, caller actor, id guid.ID, key string) (Message, bool, error) {
	message, _, err := scanMessage(s.db.QueryRowContext(ctx, "SELECT "+messageColumns+messagesWithAttachments+`
		WHERE m.tenant_id = ? AND m.conversation_id = ? AND m.author_id = ? AND m.request_key = ?`, caller.tenantID, id, caller.id, key))
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, false, nil
	}
	return message, err == nil, err
}

// sameCatalogRequest reports whether a stored message answers a catalog card
// request: the same product and variant, built from the catalog.
func sameCatalogRequest(message Message, product, variant string) bool {
	return message.Card != nil && message.Card.Source == "catalog" && message.Card.ID == product && message.Card.VariantID == variant
}

// sendCatalogCard sends a card the server builds from the platform catalog.
// A retry with the same request key returns the stored card without asking
// the platform again; the same key for another product or variant is a conflict.
func (s *Service) sendCatalogCard(ctx context.Context, caller actor, id guid.ID, key, productID, variantID string) (Message, error) {
	if s.catalog == nil {
		return Message{}, ErrNotFound
	}
	if caller.role != "agent" {
		return Message{}, ErrForbidden
	}
	if !keyPattern.MatchString(key) || !singleLine(productID, 128) || !optionalLine(variantID, 128) {
		return Message{}, ErrInvalid
	}
	var agent guid.ID
	var closed bool
	var locale string
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(c.agent_id, 0), c.closed_at IS NOT NULL, COALESCE(cc.locale, '')
		FROM conversations AS c LEFT JOIN conversation_contexts AS cc ON cc.tenant_id = c.tenant_id AND cc.conversation_id = c.id
		WHERE c.tenant_id = ? AND c.id = ?`, caller.tenantID, id).Scan(&agent, &closed, &locale)
	if err != nil {
		return Message{}, lookupError(err)
	}
	if agent != caller.id {
		return Message{}, ErrNotFound
	}
	if stored, found, err := s.storedCard(ctx, caller, id, key); err != nil || found {
		if err == nil && !sameCatalogRequest(stored, productID, variantID) {
			err = ErrConflict
		}
		return stored, err
	}
	if closed {
		return Message{}, ErrConflict
	}
	call, err := s.catalogCall(ctx, caller, locale)
	if err != nil {
		return Message{}, err
	}
	product, err := s.catalog.product(ctx, call, productID)
	if err != nil {
		return Message{}, err
	}
	card, err := catalogCard(product, variantID)
	if err != nil {
		return Message{}, err
	}
	message, err := s.postCard(ctx, caller, id, key, card)
	if errors.Is(err, ErrConflict) {
		// A concurrent retry stored the card first, perhaps from a newer copy of the product.
		if stored, found, lookupErr := s.storedCard(ctx, caller, id, key); lookupErr == nil && found && sameCatalogRequest(stored, productID, variantID) {
			return stored, nil
		}
	}
	return message, err
}

// checkVariant refuses a client card whose variant the catalog does not list
// for its product. The caller must be able to read the conversation.
func (s *Service) checkVariant(ctx context.Context, caller actor, id guid.ID, productID, variantID string) error {
	conversation, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+`
		FROM conversations WHERE tenant_id = ? AND id = ?`, caller.tenantID, id))
	if err != nil {
		return err
	}
	if !conversation.readableBy(caller) {
		return ErrNotFound
	}
	var locale string
	err = s.db.QueryRowContext(ctx, `SELECT COALESCE(locale, '') FROM conversation_contexts WHERE tenant_id = ? AND conversation_id = ?`,
		caller.tenantID, id).Scan(&locale)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	call, err := s.catalogCall(ctx, caller, locale)
	if err != nil {
		return err
	}
	product, err := s.catalog.product(ctx, call, productID)
	if errors.Is(err, ErrNotFound) || err == nil && !hasVariant(product, variantID) {
		return ErrUnknownVariant
	}
	return err
}

type jwksOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         JWKS
}

func (s *Service) registerCatalog(api huma.API) {
	huma.Register(api, huma.Operation{
		Method: http.MethodGet, Path: "/v1/platform/jwks.json", OperationID: "getPlatformJWKS", Errors: []int{404, 503},
	}, func(ctx context.Context, _ *struct{}) (*jwksOutput, error) {
		if s.catalog == nil {
			return nil, httpError(ErrNotFound)
		}
		document, err := s.catalog.keys.publicKeys(ctx)
		if err != nil {
			slog.Error("signing keys unavailable", "error", err)
			return nil, httpError(ErrCatalogUnavailable)
		}
		return &jwksOutput{CacheControl: "public, max-age=300", Body: document}, nil
	})
	secured(api, "GET", "/v1/catalog/products", "searchCatalogProducts", func(ctx context.Context, a actor, in *struct {
		Query  string `query:"q" maxLength:"100" doc:"Search text, passed to the platform"`
		Cursor string `query:"cursor" maxLength:"512" doc:"next_cursor of the previous page"`
		Limit  int    `query:"limit" minimum:"1" maximum:"50" default:"20"`
	}) (CatalogPage, error) {
		return s.searchCatalog(ctx, a, in.Query, in.Cursor, in.Limit)
	})
	secured(api, "GET", "/v1/catalog/products/{id}", "getCatalogProduct", func(ctx context.Context, a actor, in *struct {
		ID string `path:"id" minLength:"1" maxLength:"128" doc:"The platform's product ID"`
		// ConversationID is required for requesters: the product must be the one in their conversation's context.
		ConversationID string `query:"conversation_id" maxLength:"36" doc:"The conversation whose language and context apply; required for requesters"`
	}) (CatalogProduct, error) {
		return s.catalogProduct(ctx, a, in.ID, in.ConversationID)
	})
	secured(api, "POST", "/v1/conversations/{id}/catalog-cards", "sendCatalogCard", func(ctx context.Context, a actor, in *struct {
		ConversationPath
		Body struct {
			RequestKey string `json:"request_key" maxLength:"36"`
			ProductID  string `json:"product_id" minLength:"1" maxLength:"128"`
			// VariantID is required when the product has variants.
			VariantID string `json:"variant_id,omitempty" maxLength:"128"`
		}
	}) (Message, error) {
		id, err := s.resolveConversationID(ctx, a.tenantID, in.ID)
		if err != nil {
			return Message{}, err
		}
		return s.sendCatalogCard(ctx, a, id, in.Body.RequestKey, in.Body.ProductID, in.Body.VariantID)
	})
}
