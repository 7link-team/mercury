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
		"publishes the keys IM signs product catalog requests with, " +
		"and sends notifications to people's devices with their categories, preferences and delivery status (docs/notifications.md).",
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
	{"Notifications", "A person's notification settings (which categories may reach them, on which channel) and their in-app inbox. " +
		"Devices register under Realtime and devices; delivery records, usage and the audit trail are in the operations console.",
		[]string{"/v1/notification-preferences", "/v1/notification-inbox", "/v1/notification-topics"}},
	{"Notification callbacks", "Called by message providers, not by your backend or apps: SMS, WhatsApp and mail gateway delivery reports, " +
		"and the one-click unsubscribe link in marketing email. Each SMS provider's report URL names it and carries its own callback_key, the email URL the gateway's; the console generates the keys and shows the URLs. WhatsApp signs its body.",
		[]string{"/v1/notification-callbacks", "/v1/notification-unsubscribe"}},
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

const notifyJava = `// Notify the buyer when an order ships. Retrying with the same client_ref sends nothing twice.
public void orderShipped(Map<String, Object> tenant, String buyerId, String orderId) throws JOSEException {
    Map<String, Object> notification = Map.of(
            "client_ref", "order-" + orderId + "-shipped",
            "category", "order.shipped",
            "targets", List.of(Map.of("sub", buyerId)),
            "content", Map.of(
                    "title", Map.of("zh-CN", "订单已发货", "en-US", "Order shipped", "ms-MY", "Pesanan dihantar"),
                    "body", Map.of("en-US", "Order " + orderId + " is on its way", "ms-MY", "Pesanan " + orderId + " dalam perjalanan"),
                    "link", "app://orders/" + orderId));
    String token = assertion(Map.of("act", "notify", "tenant", tenant, "notification", notification));
    restClient.post().uri("/v1/platform/notifications")
            .contentType(MediaType.APPLICATION_JSON)
            .body(Map.of("assertion", token))
            .retrieve()
            .toBodilessEntity();
}`

const notifyCurl = `# Claims: {"act":"notify","tenant":{"id":"1789"},"notification":{"client_ref":"order-1029-shipped",
#   "category":"order.shipped","targets":[{"sub":"account-77"}],"content":{"title":{"en-US":"Order shipped"},
#   "body":{"en-US":"Order 1029 is on its way"},"link":"app://orders/1029"}}}
curl -X POST https://support.example.com/v1/platform/notifications \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyMultiCurl = `# Claims: {"act":"notify","tenant":{"id":"1789"},"notification":{"client_ref":"otp-5521",
#   "category":"account.security","channels":["sms"],"template":{"key":"login_code","vars":{"code":"482913"}},
#   "locale":"ms-MY","targets":[{"phone":"+60123456789"}]}}
# Push first, then SMS for people no device reached:
#   "channels":["push","inbox"],"fallback":["sms"],"template":{"key":"order_shipped","vars":{"order":"1029"}}
curl -X POST https://support.example.com/v1/platform/notifications \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyContactsCurl = `# Claims: {"act":"notify.contact","tenant":{"id":"1789"},"contacts":[{"target":{"sub":"account-77"},
#   "phone":"+60123456789","email":"ana@example.com","locale":"ms-MY"}]}
# "phone":"" removes the phone; a field left out stays as it is.
curl -X POST https://support.example.com/v1/platform/notification-contacts \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyTemplateCurl = `# Claims: {"act":"notify.template","tenant":{"id":"1789"},"template":{"key":"login_code","channel":"sms",
#   "locale":"*","body":"Your code is {{code}}. It expires in 5 minutes.","variables":["code"],
#   "provider_refs":{"aliyun-cn":"SMS_123456789"}}}
curl -X POST https://support.example.com/v1/platform/notification-templates \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifySuppressionCurl = `# Claims: {"act":"notify.suppression","tenant":{"id":"1789"},"suppression":{"channel":"sms",
#   "address":"+60123456789","reason":"manual"}}   (add "remove":true to lift it)
curl -X POST https://support.example.com/v1/platform/notification-suppressions \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyCancelCurl = `# Claims: {"act":"notify.cancel","tenant":{"id":"1789"},"query":{"client_ref":"flash-sale-friday"}}
curl -X POST https://support.example.com/v1/platform/notification-cancellations \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyTopicCurl = `# Claims: {"act":"notify.topic","tenant":{"id":"1789"},"topic":{"app":"default","topic":"store-12-news",
#   "add":[{"sub":"account-77"}],"remove":[{"sub":"account-80"}]}}
# Then send to everyone in it: "notification":{..., "topic":"store-12-news"} (no targets),
# or to every customer: "audience":"customers"; add "send_at":"2026-12-20T02:00:00Z" to schedule.
curl -X POST https://support.example.com/v1/platform/notification-topics \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyPolicyCurl = `# Claims: {"act":"notify.policy","tenant":{"id":"1789"},"policy":{"quiet_start":1320,"quiet_end":480,
#   "time_zone":"Asia/Kuala_Lumpur","marketing_daily":{"push":3,"sms":1},"sms_daily":5000,"sends_per_minute":120}}
curl -X POST https://support.example.com/v1/platform/notification-policies \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyQueryCurl = `# Claims: {"act":"notify.read","tenant":{"id":"1789"},"query":{"client_ref":"order-1029-shipped"}}
curl -X POST https://support.example.com/v1/platform/notification-queries \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyCategoryCurl = `# Claims: {"act":"notify.category","tenant":{"id":"1789"},"category":{"key":"order.shipped",
#   "kind":"transactional","names":{"zh-CN":"物流通知","en-US":"Shipping updates","ms-MY":"Kemas kini penghantaran"}}}
curl -X POST https://support.example.com/v1/platform/notification-categories \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

const notifyPreferenceCurl = `# Claims: {"act":"notify.preference","tenant":{"id":"1789"},"preference":{"target":{"sub":"account-77"},
#   "category":"promo.flash","enabled":false}}
curl -X POST https://support.example.com/v1/platform/notification-preferences \
  -H "Content-Type: application/json" \
  -d "{\"assertion\":\"$ASSERTION\"}"`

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
	"sendPlatformNotification": {
		summary: "Send a notification by push, inbox, SMS, email or WhatsApp",
		description: "`act` `notify` with `notification` `{client_ref, app, category, priority, collapse_key, ttl_seconds, channels, fallback, targets, content | template, locale}`. " +
			"`channels` (default `[\"push\"]`) are any of `push`, `inbox`, `sms`, `email` and `whatsapp`; `fallback` lists up to 3 more, tried in order for each person no earlier channel reached. " +
			"SMS and WhatsApp send only a registered `template` `{key, vars}`; push, inbox and email take `content` or a template. " +
			"A target may also be a bare `{phone}` (E.164) or `{email}` for transactional categories; `locale` picks their template text. " +
			"Instead of `targets`, `topic` sends to everyone in a topic of the app and `audience` `customers` or `staff` to everyone of the organization; " +
			"`send_at` (RFC 3339, up to 30 days ahead) schedules the send. These answer `scheduled` true with zero counts and are fanned out in the background, 500 people per step. " +
			"Known people get SMS, email and WhatsApp at the contacts set with `notify.contact`. Suppressed addresses and more than `notify.address_hourly` messages to one address per hour are skipped. " +
			"`client_ref` (1–64 printable ASCII) makes the call idempotent: repeating it returns the first send with `duplicate` true. " +
			"`app` names an app of `IM_PUSH_CONFIG` (default `default`); `category` must be registered and enabled. " +
			"`targets` lists 1–100 people as `{sub}`, `{sub, org}` for someone speaking for an organization, or `{sub, staff: true}`. " +
			"`content` has `title` and `body` per locale (the device's locale picks the text, then its language, then en-US), or `loc_key` with `loc_args`; " +
			"optional `link`, `data` (up to 20 strings), `badge`, `sound` and an https `image`. `ttl_seconds` is 0–604800, default 86400. " +
			"The response counts queued deliveries (one per device, address or inbox) and skipped ones (no device or address, switched off, suppressed, over the limit), " +
			"and lists `unknown` targets IM has never seen. A channel without a configured provider answers 503; more sends than the policy's `sends_per_minute` answer 429.",
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": notifyJava}, {"lang": "Shell", "label": "curl", "source": notifyCurl},
			{"lang": "Shell", "label": "curl (SMS, fallback)", "source": notifyMultiCurl}},
	},
	"cancelPlatformNotification": {
		summary: "Cancel a notification",
		description: "`act` `notify.cancel` with `query` `{id}` or `{client_ref}`. Deliveries still queued become `canceled` and a scheduled, topic or broadcast send stops fanning out. " +
			"A delivery being sent at that moment may still arrive. Repeating the call answers `already` true.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyCancelCurl}},
	},
	"changePlatformNotificationTopic": {
		summary: "Add people to or remove them from a topic",
		description: "`act` `notify.topic` with `topic` `{app, topic, add, remove}`, up to 100 targets each (`{sub}`, `{sub, org}` or `{sub, staff: true}`). " +
			"Topics need no registration; the key matches `^[a-z][a-z0-9._-]{0,63}$`. People may leave a topic themselves; only the platform adds them. Unknown people are returned as `unknown`.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyTopicCurl}},
	},
	"putPlatformNotificationPolicy": {
		summary: "Set the organization's sending policy",
		description: "`act` `notify.policy` with `policy` `{quiet_start, quiet_end, time_zone, marketing_daily, sms_daily, sends_per_minute, shared}`. " +
			"Quiet hours (minutes after local midnight, in the device's time zone, else `time_zone`) hold marketing deliveries until they end, or skip them when they end after the notification expires. " +
			"`marketing_daily` caps marketing notifications per person per UTC day by channel; `sms_daily` caps the organization's SMS per UTC day; `sends_per_minute` caps platform sends. " +
			"The whole policy is replaced; absent fields inherit the default, which `shared` sets and only the operator organization may send. Without any policy nothing is limited.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyPolicyCurl}},
	},
	"putPlatformNotificationContacts": {
		summary: "Set people's phone, email and locale for notifications",
		description: "`act` `notify.contact` with `contacts` `[{target, phone, email, locale}]`, 1–100 items. `phone` is E.164 (`+60123456789`), " +
			"`email` one address; an empty string removes it and a field left out stays. WhatsApp uses the phone. " +
			"Only people IM has seen are stored; the others are returned as `unknown`. Contacts go when the person is revoked.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyContactsCurl}},
	},
	"putPlatformNotificationTemplate": {
		summary: "Register, change or disable a message template",
		description: "`act` `notify.template` with `template` `{key, channel, locale, subject, body, html, variables, provider_refs, disabled, shared}`. " +
			"`channel` is `push`, `inbox`, `sms`, `email` or `whatsapp`; `locale` a tag or `*` for any. `body` uses `{{name}}` for each of `variables` (up to 20). " +
			"Email needs a `subject` and may add `html`. `provider_refs` names the provider's own approved template by provider name: " +
			"the Aliyun template code under the SMS provider's name, and the WhatsApp template name under `whatsapp`. " +
			"The organization's templates come before shared ones; `shared` is accepted from the operator organization only.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyTemplateCurl}},
	},
	"putPlatformNotificationSuppression": {
		summary: "Block or unblock an address",
		description: "`act` `notify.suppression` with `suppression` `{channel, address, reason, remove}`. `channel` is `sms`, `email` or `whatsapp`; " +
			"`reason` `unsubscribed` stops marketing only, `bounced`, `complained` and `manual` (default) stop everything. " +
			"Hard bounces and complaints reported by the mail gateway are added automatically.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifySuppressionCurl}},
	},
	"queryPlatformNotification": {
		summary: "Delivery status of a notification",
		description: "`act` `notify.read` with `query` `{id}` or `{client_ref}`. Returns counts per state and, for each target, " +
			"whether IM knows the person and each delivery with its state and reason " +
			"(`accepted`, `rejected`, `invalid_endpoint`, `expired`, `skipped` with `no_endpoint` or `opted_out`, `canceled`). " +
			"Records are kept for `notify.record_days` (default 30).",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyQueryCurl}},
	},
	"putPlatformNotificationCategory": {
		summary: "Register, change or disable a notification category",
		description: "`act` `notify.category` with `category` `{key, kind, names, descriptions, default_enabled, locked, position, app, disabled, shared}`. " +
			"`key` matches `^[a-z][a-z0-9._-]{0,63}$` and may not start with `im.`; `kind` is `transactional` or `marketing`; " +
			"`names` and `descriptions` are text per locale and are shown in the app's notification settings. " +
			"`default_enabled` (default true) applies until the person chooses; `locked` categories cannot be switched off. " +
			"`app` limits the category to one app (default every app). `shared` makes it available to every organization and is accepted from the operator organization only.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyCategoryCurl}},
	},
	"putPlatformNotificationPreference": {
		summary: "Change a person's notification preference",
		description: "`act` `notify.preference` with `preference` `{target, app, category, channel, enabled}`, for a settings page in the platform's own app. " +
			"`category` `*` switches every marketing category. Locked categories answer 409; unknown people 404.",
		samples: []map[string]string{{"lang": "Shell", "label": "curl", "source": notifyPreferenceCurl}},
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
