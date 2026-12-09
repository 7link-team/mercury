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
	{"Integration", "Called by the integrating backend (for example a Spring Boot platform), never by browsers or apps. " +
		"Send assertions signed with the platform's private key to open requester and staff sessions, revoke them and disable organizations; " +
		"or use the older per-tenant secret. Also opens anonymous guest sessions and accepts inbound email from a mail gateway.",
		[]string{"/v1/platform", "/v1/tenants/{slug}/requester-sessions", "/v1/tenants/{slug}/guest-sessions", "/v1/mail/inbound"}},
	{"Sessions", "The current session, sign-out, and the platform support session a linked merchant agent opens from the workbench.",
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

## Integrating a B2B2C platform

1. Publish your platform's public keys as a JWKS document and set ` + "`IM_PLATFORM_JWKS_URL`" + ` to its address. Nothing else is configured per merchant.
2. When a user signs in to your platform, your backend signs a short-lived assertion with its private key (RS256, ES256 or EdDSA; ` + "`aud`" + ` ` + "`7link-im`" + `, at most 5 minutes, a unique ` + "`jti`" + `). It names the organization with its parents, the person, and optionally a queue by name.
3. Your backend posts it to **POST /v1/platform/sessions**. Organizations, their parents, the queue and the person are created on first use. The response holds the session token: one hour for requesters, eight hours for staff.
4. Return only the token to the browser or app. Open the support page with ` + "`#requester=<token>`" + ` (staff: ` + "`#staff=<token>`" + `), or pass it to the Web, Android or iOS SDK. On sign-out, post a ` + "`revoke`" + ` assertion to **POST /v1/platform/revocations**.

IM holds only your public keys. The step-by-step guide with Spring Boot code is in the help center at [/help.html#spring-boot](/help.html#spring-boot). The older per-tenant secrets of ` + "`IM_REQUESTER_CONFIG`" + ` and **POST /v1/tenants/{slug}/requester-sessions** keep working.`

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

public SupportSession openSession(Member member, Shop shop) throws JOSEException {
    Map<String, Object> tenant = Map.of("id", shop.id().toString(), "name", shop.name(), "type", "merchant",
            "parent", Map.of("id", "mall", "name", "Mall", "type", "platform"));
    String token = assertion(Map.of("act", "requester", "tenant", tenant,
            "sub", member.id().toString(), "kind", "customer", "name", member.nickname(), "queue", "After-sales"));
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

const tenantStateJava = `// Disable a merchant that left the platform; send disabled=false to restore it.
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

const requesterJava = `// Spring Boot 3: RestClient bean with base URL https://support.example.com
public record RequesterSessionRequest(String kind, String subject, String shop,
        @JsonProperty("queue_id") String queueId,
        @JsonProperty("display_name") String displayName,
        Map<String, String> attributes) {}

public record SupportSession(String token,
        @JsonProperty("actor_id") String actorId,
        @JsonProperty("expires_at") Instant expiresAt) {}

public SupportSession openSession(String tenant, RequesterSessionRequest request) {
    return restClient.post()
            .uri("/v1/tenants/{slug}/requester-sessions", tenant)
            .headers(h -> h.setBearerAuth(secrets.forTenant(tenant)))
            .contentType(MediaType.APPLICATION_JSON)
            .body(request)
            .retrieve()
            .body(SupportSession.class);
}`

const requesterCurl = `curl -X POST https://support.example.com/v1/tenants/shop-7/requester-sessions \
  -H "Authorization: Bearer $IM_TENANT_SECRET" \
  -H "Content-Type: application/json" \
  -d '{"kind":"customer","subject":"account-14","display_name":"Aisyah","attributes":{"Membership":"Gold"}}'`

const revokeJava = `// Call from a Spring Security LogoutHandler or when an account is suspended.
public void revoke(String tenant, String kind, String subject, String shop) {
    restClient.post()
            .uri("/v1/tenants/{slug}/requester-sessions/revoke", tenant)
            .headers(h -> h.setBearerAuth(secrets.forTenant(tenant)))
            .contentType(MediaType.APPLICATION_JSON)
            .body(Map.of("kind", kind, "subject", subject, "shop", shop == null ? "" : shop))
            .retrieve()
            .toBodilessEntity();
}`

const revokeCurl = `curl -X POST https://support.example.com/v1/tenants/shop-7/requester-sessions/revoke \
  -H "Authorization: Bearer $IM_TENANT_SECRET" \
  -H "Content-Type: application/json" \
  -d '{"kind":"customer","subject":"account-14"}'`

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
	"openRequesterSession": {
		summary: "Exchange a signed-in user for a support session",
		description: "Called by the integrating backend after it has authenticated the user and authorized the destination tenant. " +
			"`kind` is `customer` or `merchant`; send `shop` for a merchant member after checking their right to represent the shop. " +
			"`queue_id` binds the session to a named queue of this tenant, and is required when the tenant sets `require_routed_requesters`. " +
			"Up to 12 verified `attributes` (label up to 32, value up to 200 characters) are shown to agents. " +
			"The same tenant, kind, subject and shop always map to the same requester. The token is valid for one hour.",
		example: map[string]any{"kind": "customer", "subject": "account-14", "display_name": "Aisyah",
			"attributes": map[string]string{"Membership": "Gold"}},
		samples: []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": requesterJava}, {"lang": "Shell", "label": "curl", "source": requesterCurl}},
	},
	"revokeRequesterSessions": {
		summary:     "Revoke a requester's sessions",
		description: "Ends every session of the requester identified by kind, subject and shop, and disconnects their realtime connections on every replica. Call it on sign-out or when an account is suspended.",
		example:     map[string]any{"kind": "customer", "subject": "account-14"},
		samples:     []map[string]string{{"lang": "Java", "label": "Spring Boot", "source": revokeJava}, {"lang": "Shell", "label": "curl", "source": revokeCurl}},
	},
	"openGuestSession": {
		summary:     "Open an anonymous guest session",
		description: "Issues a guest session for anonymous support. It is rate limited per client address, and refused when the tenant requires routed requesters.",
		samples:     []map[string]string{{"lang": "Shell", "label": "curl", "source": guestCurl}},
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
