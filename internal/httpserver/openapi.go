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
	{"Integration", "Called by the integrating backend (for example a Spring Boot platform) with the tenant secret, never by browsers or apps. " +
		"Exchange a signed-in customer or merchant member for a support session, revoke it on sign-out, open anonymous guest sessions, and accept inbound email from a mail gateway.",
		[]string{"/v1/tenants/{slug}/requester-sessions", "/v1/tenants/{slug}/guest-sessions", "/v1/mail/inbound"}},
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
	{"Staff", "Staff sign-in, invitations, capacity, shifts and disabling accounts.",
		[]string{"/v1/staff"}},
	{"Reports", "Operations reports for a time range.", []string{"/v1/reports"}},
	{"Operations console", "Live dashboard, trends, platform overview, runtime settings with their change history, and queue policies. Tenant administrators and platform operators only.",
		[]string{"/v1/console"}},
	{"Realtime and devices", "Client capabilities, connected users, and push notification devices. Realtime messages use the Centrifuge WebSocket at /connection/websocket.",
		[]string{"/v1/capabilities", "/v1/realtime", "/v1/devices"}},
	{"Health", "Liveness and readiness probes for load balancers and orchestrators.", []string{"/livez", "/readyz"}},
}

const apiOverview = `The 7link-IM customer support API. Requests and responses are JSON; errors use RFC 9457 problem details.

## Integrating a B2B2C platform

1. A user signs in to your platform (for example a Spring Boot backend). Your backend decides the destination: a shop's support tenant for a customer asking a shop, or the platform tenant for customers and merchant members asking the platform. For a merchant member, check their right to represent the shop first.
2. Your backend calls **POST /v1/tenants/{slug}/requester-sessions** with the tenant secret from ` + "`IM_REQUESTER_CONFIG`" + ` as the bearer credential. The response holds a one-hour session token.
3. Return only the token to the browser or app. Open the support page with ` + "`#requester=<token>`" + ` in the URL fragment, or pass the token to the Web, Android or iOS SDK. Clients then use the bearer scheme for every other operation.
4. Request a new session before ` + "`expires_at`" + `; the same tenant, kind, subject and shop keep the same requester and history. On sign-out, call **POST /v1/tenants/{slug}/requester-sessions/revoke**.

Keep the tenant secret on the server. The step-by-step guide with Spring Boot code is in the help center at [/help.html#spring-boot](/help.html#spring-boot).`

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
