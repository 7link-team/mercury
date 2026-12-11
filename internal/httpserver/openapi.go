package httpserver

import (
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// openAPIVersion is fixed so the published document only changes with the API.
const openAPIVersion = "0.0.0"

// Tag is one group of operations in the API reference.
type Tag struct {
	Name        string
	Description string
	// Prefixes are matched against the operation path; the longest match wins.
	Prefixes []string
}

// Tags lists every group of the API reference in display order.
var Tags = []Tag{
	{"Integration", "Called by your backend, never by browsers or apps. " +
		"Send assertions signed with your private key to open requester and staff sessions, revoke them and disable organizations. " +
		"Also opens anonymous guest sessions, accepts inbound email from a mail gateway, keeps shared quick replies in step with the platform, " +
		"and publishes the keys IM signs product catalog requests with.",
		[]string{"/v1/platform", "/v1/tenants/{slug}/guest-sessions", "/v1/mail/inbound", "/v1/quick-replies/external"}},
	{"Sessions", "The current session, sign-out, one-time hand-off codes, and the session an agent opens to contact its parent organization.",
		[]string{"/v1/session", "/v1/platform-support"}},
	{"Conversations", "Create, list and read conversations, send messages and attachments, claim, transfer and close.",
		[]string{"/v1/conversations"}},
	{"Queue experience", "What a waiting requester sees: queue position and estimate, leaving a message, and articles the bot suggested.",
		[]string{"/v1/conversations/{id}/queue", "/v1/conversations/{id}/leave-message", "/v1/conversations/{id}/articles"}},
	{"Calls", "Voice calls inside a conversation: create, change state, and issue provider credentials.",
		[]string{"/v1/calls", "/v1/conversations/{id}/calls"}},
	{"Tickets", "Tickets created from conversations, their work fields, status, events and SLA policy.",
		[]string{"/v1/tickets", "/v1/conversations/{id}/ticket"}},
	{"Knowledge base", "Draft, publish and search articles used by agents and suggested by the bot.",
		[]string{"/v1/knowledge"}},
	{"Quick replies", "Texts agents insert into the composer: shared by the organization or personal, for a product variant, a product, a queue or the whole organization, ranked for a conversation.",
		[]string{"/v1/quick-replies"}},
	{"Product catalog", "Products agents search live in the integrating platform's catalog (IM_PLATFORM_CATALOG_URL), and the product a requester asks about with its variants. IM stores no catalog.",
		[]string{"/v1/catalog"}},
	{"Routing and queues", "Named queues, memberships, agent availability and automatic assignment.",
		[]string{"/v1/queues", "/v1/routing"}},
	{"Staff", "Staff sign-in, invitations, capacity, shifts and disabling accounts, and the one-time setup form of a standalone install.",
		[]string{"/v1/staff", "/v1/setup"}},
	{"Reports", "Operations reports for a time range.", []string{"/v1/reports"}},
	{"Operations console", "Live dashboard, trends, platform overview, runtime settings with their change history, and queue policies. Tenant administrators and platform operators only.",
		[]string{"/v1/console"}},
	{"Realtime and devices", "Client capabilities, connected users, and push notification devices. Realtime messages use the Centrifuge WebSocket at /connection/websocket.",
		[]string{"/v1/capabilities", "/v1/realtime", "/v1/devices"}},
	{"Health", "Liveness and readiness probes for load balancers and orchestrators.", []string{"/livez", "/readyz"}},
}

const apiOverview = `The 7link-IM customer support API. Requests and responses are JSON; errors use RFC 9457 problem details.

## Connecting your application

1. Publish your backend's public keys as a JWKS document and set ` + "`IM_PLATFORM_JWKS_URL`" + ` to its address. Nothing else is configured.
2. When a user signs in to your application, your backend signs a short-lived assertion (RS256, ES256 or EdDSA; ` + "`aud`" + ` ` + "`7link-im`" + `, at most 5 minutes, a unique ` + "`jti`" + `) naming the organization, the person and optionally a queue.
3. Your backend posts it to **POST /v1/platform/sessions**. Organizations, queues and people are created on first use. The response holds a session token and a one-time ` + "`handoff`" + ` code.
4. Open the support page with ` + "`#handoff=<code>`" + `, or pass the token to the Web, Android or iOS SDK. On sign-out, post a ` + "`revoke`" + ` assertion to **POST /v1/platform/revocations**.

The step-by-step guide is in the help center at [/help/en-US/integration-principle](/help/en-US/integration-principle).`

const assertionJava = `// Spring Boot 3 with com.nimbusds:nimbus-jose-jwt (shipped with spring-boot-starter-oauth2-resource-server).
// signingKey is your RSA key pair; publish signingKey.toPublicJWK() as the JWKS document:
//   @GetMapping("/.well-known/jwks.json") Map<String, Object> jwks() { return new JWKSet(signingKey.toPublicJWK()).toJSONObject(); }
public String assertion(Map<String, Object> claims) throws JOSEException {
    Instant now = Instant.now();
    JWTClaimsSet.Builder body = new JWTClaimsSet.Builder()
            .audience("7link-im")
            .issueTime(Date.from(now))
            .expirationTime(Date.from(now.plusSeconds(60)))
            .jwtID(UUID.randomUUID().toString());
    claims.forEach(body::claim);
    SignedJWT jwt = new SignedJWT(new JWSHeader.Builder(JWSAlgorithm.RS256).keyID(signingKey.getKeyID()).build(), body.build());
    jwt.sign(new RSASSASigner(signingKey));
    return jwt.serialize();
}

public SupportSession openSession(User user, Organization org) throws JOSEException {
    Map<String, Object> tenant = Map.of("id", org.id().toString(), "name", org.name(), "type", org.type());
    String token = assertion(Map.of("act", "requester", "tenant", tenant,
            "sub", user.id().toString(), "kind", "customer", "name", user.displayName(), "queue", "Support"));
    return restClient.post().uri("/v1/platform/sessions")
            .contentType(MediaType.APPLICATION_JSON)
            .body(Map.of("assertion", token))
            .retrieve()
            .body(SupportSession.class);
}`

const assertionCurl = `# $ASSERTION is a JWT signed by the platform backend, valid for at most 5 minutes and used once.
curl -X POST https://support.example.com/v1/platform/sessions \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const platformRevokeJava = `// Call from a Spring Security LogoutHandler, or when an account or staff member is removed.
public void revoke(String target, String subject, Map<String, Object> tenant) throws JOSEException {
    String token = assertion(Map.of("act", "revoke", "target", target, "sub", subject, "tenant", tenant));
    restClient.post().uri("/v1/platform/revocations")
            .contentType(MediaType.APPLICATION_JSON)
            .body(Map.of("assertion", token))
            .retrieve()
            .toBodilessEntity();
}`

const platformRevokeCurl = `curl -X POST https://support.example.com/v1/platform/revocations \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const tenantStateJava = `// Disable an organization; send disabled=false to restore it.
public void setDisabled(Map<String, Object> tenant, boolean disabled) throws JOSEException {
    String token = assertion(Map.of("act", "tenant", "tenant", tenant, "disabled", disabled));
    restClient.post().uri("/v1/platform/tenant-states")
            .contentType(MediaType.APPLICATION_JSON)
            .body(Map.of("assertion", token))
            .retrieve()
            .toBodilessEntity();
}`

const tenantStateCurl = `curl -X POST https://support.example.com/v1/platform/tenant-states \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const quickReplySyncJava = `// The platform keeps shared quick replies under its own keys. An admin staff session
// (act staff, role admin) authorizes the call; sending the same items again changes nothing.
public List<Map<String, Object>> syncQuickReplies(Map<String, Object> tenant, List<Map<String, Object>> items) throws JOSEException {
    String token = assertion(Map.of("act", "staff", "tenant", tenant, "sub", "quick-reply-sync", "name", "Platform sync", "role", "admin"));
    SupportSession admin = restClient.post().uri("/v1/platform/sessions")
            .contentType(MediaType.APPLICATION_JSON).body(Map.of("assertion", token))
            .retrieve().body(SupportSession.class);
    // items: [{"external_key": "faq-shipping", "title": "Shipping time", "shortcut": "shipping",
    //          "texts": {"en-US": "Hi {customer_name}, orders ship within 2 days."}, "item_id": "sku-1001"}]
    return restClient.put().uri("/v1/quick-replies/external")
            .header(HttpHeaders.AUTHORIZATION, "Bearer " + admin.token())
            .contentType(MediaType.APPLICATION_JSON).body(Map.of("items", items))
            .retrieve().body(new ParameterizedTypeReference<>() {});
}`

const quickReplySyncCurl = `# $ADMIN_TOKEN is the token of an admin staff session from POST /v1/platform/sessions.
curl -X PUT https://support.example.com/v1/quick-replies/external \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" \
  -d '{"items":[{"external_key":"faq-shipping","title":"Shipping time","shortcut":"shipping",
       "texts":{"en-US":"Hi {customer_name}, orders ship within 2 days.","zh-CN":"{customer_name}您好，订单 2 天内发货。"},
       "item_id":"sku-1001","variant_id":"sku-1001-red-l"}]}'`

const quickReplyDeleteJava = `public long deleteQuickReplies(String adminToken, List<String> externalKeys) {
    Map<?, ?> result = restClient.post().uri("/v1/quick-replies/external/deletions")
            .header(HttpHeaders.AUTHORIZATION, "Bearer " + adminToken)
            .contentType(MediaType.APPLICATION_JSON).body(Map.of("external_keys", externalKeys))
            .retrieve().body(Map.class);
    return ((Number) result.get("deleted")).longValue();
}`

const quickReplyDeleteCurl = `curl -X POST https://support.example.com/v1/quick-replies/external/deletions \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H "Content-Type: application/json" \
  -d '{"external_keys":["faq-shipping"]}'`

const catalogJava = `// Spring Boot 3 resource server for the catalog IM calls (IM_PLATFORM_CATALOG_URL = https://shop.example.com/im-catalog).
// Needs com.nimbusds:nimbus-jose-jwt and com.google.crypto.tink:tink (Ed25519 signatures).
@Bean
SecurityFilterChain imCatalog(HttpSecurity http) throws Exception {
    JWKSource<SecurityContext> keys = JWKSourceBuilder
            .create(new URL("https://support.example.com/v1/platform/jwks.json")).build();
    DefaultJWTProcessor<SecurityContext> processor = new DefaultJWTProcessor<>();
    processor.setJWSKeySelector(new JWSVerificationKeySelector<>(JWSAlgorithm.EdDSA, keys));
    processor.setJWTClaimsSetVerifier(new DefaultJWTClaimsVerifier<>("https://shop.example.com",
            new JWTClaimsSet.Builder().issuer("7link-im").build(), Set.of("iat", "exp", "jti", "tenant", "sub", "role")));
    return http.securityMatcher("/im-catalog/**")
            .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
            .oauth2ResourceServer(server -> server.jwt(jwt -> jwt.decoder(new NimbusJwtDecoder(processor))))
            .build();
}

@GetMapping("/im-catalog/products/{id}")
ResponseEntity<Product> product(@PathVariable String id, @AuthenticationPrincipal Jwt jwt, Locale locale) {
    // jwt.getClaimAsString("tenant") is the shop; return only its products, in the Accept-Language locale.
    return catalog.find(jwt.getClaimAsString("tenant"), id, locale)
            .map(ResponseEntity::ok).orElse(ResponseEntity.notFound().build());
}`

const catalogCurl = `# The keys a platform verifies IM's catalog requests with. Cache for 5 minutes.
curl https://support.example.com/v1/platform/jwks.json
# {"keys":[{"kty":"OKP","crv":"Ed25519","kid":"…","use":"sig","alg":"EdDSA","x":"…"}]}`

const guestCurl = `curl -X POST https://support.example.com/v1/tenants/shop-7/guest-sessions`

type integration struct {
	summary, description string
	example              any
	samples              []map[string]string
}

var integrations = map[string]integration{
	"openPlatformSession": {
		summary: "Open a session from a platform assertion",
		description: "The assertion is a JWT signed with the platform's private key and verified with the keys at `IM_PLATFORM_JWKS_URL`. " +
			"Every assertion carries `aud` `7link-im`, `iat`, `exp` (at most 300 seconds later), a unique `jti` (8–128 characters, accepted once) and " +
			"`tenant` `{id, name, type, parent}`, where `parent` has the same shape to any depth. Missing organizations are created. " +
			"`act` `requester` takes `sub`, `kind` (a label such as `resident`), `name`, `org` (the organization the person speaks for), " +
			"`attributes` and `queue` (a name; created if missing), and returns a one-hour session. " +
			"`act` `staff` takes `sub`, `name`, `role` (`agent` or `admin`), `position` and `queues` (names; when present, the memberships become exactly this list), " +
			"and returns an eight-hour staff session. A disabled organization or ancestor is refused with 403.",
		example: map[string]any{"assertion": "eyJhbGciOiJSUzI1NiIsImtpZCI6ImsxIn0.eyJhY3QiOiJyZXF1ZXN0ZXIiLCJ0ZW5hbnQiOnsiaWQiOiIxNzg5In19.c2lnbmF0dXJl"},
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": assertionJava}, {"lang": "Shell", "label": "curl", "source": assertionCurl}},
	},
	"revokePlatformIdentity": {
		summary: "Revoke a requester or staff member",
		description: "`act` `revoke` with `target` `requester` (`sub`, and `org` when the person spoke for one) or `staff` (`sub`). " +
			"Ends the sessions and realtime connections; a staff member is disabled until the next `staff` assertion. Unknown organizations and people are ignored.",
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": platformRevokeJava}, {"lang": "Shell", "label": "curl", "source": platformRevokeCurl}},
	},
	"setPlatformTenantState": {
		summary: "Disable or restore an organization",
		description: "`act` `tenant` with `disabled` true or false. Disabling ends the sessions of the organization and of every organization under it, " +
			"and refuses new ones until it is restored. Data is kept.",
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": tenantStateJava}, {"lang": "Shell", "label": "curl", "source": tenantStateCurl}},
	},
	"getPlatformJWKS": {
		summary: "Public keys of IM's catalog requests",
		description: "With `IM_PLATFORM_CATALOG_URL` set, IM calls the platform's catalog with `Authorization: Bearer <JWT>` signed by its own Ed25519 key (`alg` `EdDSA`, `kid` header). " +
			"Claims: `iss` `7link-im`, `aud` the origin of `IM_PLATFORM_CATALOG_URL`, `iat`, `exp` (60 seconds later), a unique `jti`, " +
			"`tenant` (the organization ID your assertions use), `sub` (the IM actor ID) and `role` (`agent` or `requester`). `Accept-Language` carries the conversation or user language. " +
			"Calls: `GET {base}/products?q=&cursor=&limit=` answers `{items: [product], next_cursor}`; `GET {base}/products/{id}` answers a product or 404. " +
			"A product is `{id, title, image?, url?, price?, options: [{name, values}], variants: [{id, title?, options: {name: value}, price?, image?, url?, available}]}` " +
			"with at most 3 options and 100 variants. IM drops invalid products and variants, waits at most 3 seconds, reads at most 1 MiB and follows redirects only on the same origin. " +
			"This document is public, cacheable for 5 minutes, and answers 404 while the catalog is not configured. The key is created on first use and kept.",
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": catalogJava}, {"lang": "Shell", "label": "curl", "source": catalogCurl}},
	},
	"openGuestSession": {
		summary:     "Open an anonymous guest session",
		description: "Issues a guest session for anonymous support. It is rate limited per client address. When a platform is configured, only organizations that opened anonymous chat accept guests.",
		samples:     []map[string]string{{"lang": "Shell", "label": "curl", "source": guestCurl}},
	},
	"syncQuickReplies": {
		summary: "Create or update shared quick replies by your keys",
		description: "Call with the bearer token of an admin staff session (`act` `staff`, `role` `admin`). Up to 100 items, all or none. " +
			"Each item has `external_key` (your key, 1–128 of `A-Z a-z 0-9 . _ : / -`), `title` (up to 80), `texts` (`zh-CN`, `en-US`, `ms-MY`, up to 2,000 each, at least one), " +
			"an optional `shortcut` (lowercase letters, digits and hyphens, up to 32) and at most one scope: `item_id` (with an optional `variant_id`), `queue_id`, or `queue` (a name; created if missing). " +
			"No scope applies to the whole organization. Placeholders `{customer_name}`, `{agent_name}`, `{product_title}` and `{organization_name}` are replaced by the client when an agent inserts the text. " +
			"A key that exists is updated in place, keeping its use count; the same items sent again report `unchanged`. A shortcut held by another shared reply answers 409. 60 calls per minute per organization.",
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": quickReplySyncJava}, {"lang": "Shell", "label": "curl", "source": quickReplySyncCurl}},
	},
	"deleteSyncedQuickReplies": {
		summary:     "Delete shared quick replies by your keys",
		description: "Call with the bearer token of an admin staff session. Deletes up to 100 replies by `external_key` and returns how many existed. Unknown keys are ignored, so a retry is safe. Shares the sync rate limit.",
		samples:     []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": quickReplyDeleteJava}, {"lang": "Shell", "label": "curl", "source": quickReplyDeleteCurl}},
	},
	"receiveInboundEmail": {
		summary:     "Accept an inbound email from the mail gateway",
		description: "Called by the trusted mail gateway with `X-IM-Mail-Token` for the mailbox configured in `IM_MAIL_CONFIG`. Send an `Idempotency-Key` so retries do not duplicate messages.",
	},
}

// TagFor returns the tag of an operation path, or "" when no tag matches.
func TagFor(path string) string {
	best, length := "", 0
	for _, tag := range Tags {
		for _, prefix := range tag.Prefixes {
			if (path == prefix || strings.HasPrefix(path, prefix+"/")) && len(prefix) > length {
				best, length = tag.Name, len(prefix)
			}
		}
	}
	return best
}

// describeOpenAPI adds the overview, tags and integration guidance to the
// generated document. It runs after every operation is registered.
func describeOpenAPI(document *huma.OpenAPI) {
	document.Info.Title = "7link-IM API"
	document.Info.Description = apiOverview
	document.Tags = make([]*huma.Tag, len(Tags))
	for i, tag := range Tags {
		document.Tags[i] = &huma.Tag{Name: tag.Name, Description: tag.Description}
	}
	for path, item := range document.Paths {
		for _, operation := range []*huma.Operation{item.Get, item.Put, item.Post, item.Patch, item.Delete} {
			if operation == nil {
				continue
			}
			if tag := TagFor(path); tag != "" {
				operation.Tags = []string{tag}
			}
			guide, found := integrations[operation.OperationID]
			if !found {
				continue
			}
			operation.Summary, operation.Description = guide.summary, guide.description
			if guide.example != nil && operation.RequestBody != nil {
				if media := operation.RequestBody.Content["application/json"]; media != nil {
					media.Example = guide.example
				}
			}
			if len(guide.samples) > 0 {
				if operation.Extensions == nil {
					operation.Extensions = map[string]any{}
				}
				operation.Extensions["x-codeSamples"] = guide.samples
			}
		}
	}
}
