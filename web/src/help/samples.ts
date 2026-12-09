import type { Sample } from "./types";

/** Code samples shared by every locale. They are never translated. */

export const requesterConfig: Sample = { lang: "json", code: `{
  "platform": {
    "secret": "replace-with-a-random-secret-at-least-32-characters",
    "require_routed_requesters": true,
    "merchant_tenants": {
      "shop-7": { "shop": "shop-7", "queue_id": "<merchant inquiry queue ID>" }
    }
  },
  "shop-7": "replace-with-another-random-secret-of-32-or-more-characters"
}` };

export const runLocally: Sample = { lang: "sh", code: `go run ./cmd/7link-im migrate
go run ./cmd/7link-im provision demo "Demo Support"
go run ./cmd/7link-im` };

export const bootstrapAdmin: Sample = { lang: "sh", code: `export IM_BOOTSTRAP_PASSWORD='at-least-12-bytes'
go run ./cmd/7link-im bootstrap-admin demo "Demo Support" owner` };

export const itemLink: Sample = { lang: "text", code:
`https://support.example.com/?tenant=shop-7&item_type=product&item_id=sku-1001&item_title=Desk%20lamp&item_url=https%3A%2F%2Fshop.example.com%2Fp%2F1001&item_price=RM%2059.00` };

export const sessionRequest: Sample = { lang: "json", code: `{
  "kind": "merchant",
  "subject": "member-23",
  "shop": "shop-7",
  "display_name": "Kedai 7 · Aisyah",
  "queue_id": "<merchant inquiry queue ID>",
  "attributes": { "Plan": "Gold", "Shop since": "2021" }
}` };

export const sessionResponse: Sample = { lang: "json", code: `{
  "token": "<one-hour requester token>",
  "actor_id": "1873400000000001",
  "expires_at": "2026-12-09T09:00:00Z"
}` };

export const queueStatus: Sample = { lang: "json", code: `{
  "state": "waiting",
  "position": 3,
  "waiting": 7,
  "agents_available": true,
  "estimated_wait_seconds": 600,
  "left_message": false,
  "leave_message_offered": true
}` };

export const queuePolicy: Sample = { lang: "http", code: `PUT /v1/console/queue-policies/default
Authorization: Bearer <tenant admin token>
Content-Type: application/json

{"abandon_minutes": 10, "message_minutes": null, "bot": true, "welcome": "Hi! An agent will be with you shortly."}` };

export const applicationYml: Sample = { lang: "yaml", code: `support:
  base-url: https://support.example.com
  # One entry per Mercury tenant your backend signs sessions for.
  # The secrets must equal the ones in IM_REQUESTER_CONFIG.
  tenants:
    platform:
      secret: \${SUPPORT_PLATFORM_SECRET}
    shop-7:
      secret: \${SUPPORT_SHOP7_SECRET}
  # Named queues in the platform tenant (IDs from the workbench).
  platform-queues:
    customer: "<customer inquiry queue ID>"
    merchant: "<merchant inquiry queue ID>"` };

export const supportProperties: Sample = { lang: "java", code: `package com.example.support;

import java.net.URI;
import java.util.Map;
import org.springframework.boot.context.properties.ConfigurationProperties;

// Register with @ConfigurationPropertiesScan or @EnableConfigurationProperties(SupportProperties.class).
@ConfigurationProperties(prefix = "support")
public record SupportProperties(URI baseUrl, Map<String, Tenant> tenants, PlatformQueues platformQueues) {
  public record Tenant(String secret) {}
  public record PlatformQueues(String customer, String merchant) {}

  public String secretFor(String slug) {
    Tenant tenant = tenants.get(slug);
    if (tenant == null || tenant.secret() == null || tenant.secret().length() < 32) {
      throw new IllegalStateException("No support secret configured for tenant " + slug);
    }
    return tenant.secret();
  }
}` };

export const supportModels: Sample = { lang: "java", code: `// RequesterIdentity.java
package com.example.support;

import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;
import java.time.Instant;
import java.util.Map;

/** Body of requester-sessions and requester-sessions/revoke. */
@JsonInclude(JsonInclude.Include.NON_EMPTY)
public record RequesterIdentity(
    String kind,                                  // "customer" or "merchant"
    String subject,                               // your stable account or member ID, at most 128 characters
    String shop,                                  // merchant only, at most 128 characters
    @JsonProperty("display_name") String displayName, // optional, at most 160 characters
    @JsonProperty("queue_id") String queueId,     // optional named queue; not allowed on revoke
    Map<String, String> attributes) {             // optional, at most 12; label <= 32, value <= 200 characters

  /** The same identity without session-only fields, as the revoke call expects. */
  public RequesterIdentity forRevoke() {
    return new RequesterIdentity(kind, subject, shop, null, null, null);
  }
}

// SupportSession.java (same package; imports JsonProperty and Instant)
/** The session returned by requester-sessions. */
public record SupportSession(
    String token,
    @JsonProperty("actor_id") String actorId,
    @JsonProperty("expires_at") Instant expiresAt) {}` };

export const supportClient: Sample = { lang: "java", code: `package com.example.support;

import java.time.Duration;
import java.util.function.Supplier;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.client.ResourceAccessException;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientResponseException;

/** Server-side calls to Mercury. The tenant secret never leaves this class. */
@Component
public class SupportSessionClient {
  private static final int MAX_RETRIES = 3;

  private final RestClient http;
  private final SupportProperties properties;

  public SupportSessionClient(RestClient.Builder builder, SupportProperties properties) {
    SimpleClientHttpRequestFactory factory = new SimpleClientHttpRequestFactory();
    factory.setConnectTimeout(Duration.ofSeconds(3));
    factory.setReadTimeout(Duration.ofSeconds(5));
    this.http = builder.baseUrl(properties.baseUrl().toString()).requestFactory(factory).build();
    this.properties = properties;
  }

  /** POST /v1/tenants/{slug}/requester-sessions: a one-hour token for this identity. */
  public SupportSession open(String tenant, RequesterIdentity identity) {
    return withRetry(() -> http.post()
        .uri("/v1/tenants/{slug}/requester-sessions", tenant)
        .headers(headers -> headers.setBearerAuth(properties.secretFor(tenant)))
        .contentType(MediaType.APPLICATION_JSON)
        .body(identity)
        .retrieve()
        .body(SupportSession.class));
  }

  /** POST /v1/tenants/{slug}/requester-sessions/revoke: idempotent; closes realtime connections. */
  public void revoke(String tenant, RequesterIdentity identity) {
    withRetry(() -> http.post()
        .uri("/v1/tenants/{slug}/requester-sessions/revoke", tenant)
        .headers(headers -> headers.setBearerAuth(properties.secretFor(tenant)))
        .contentType(MediaType.APPLICATION_JSON)
        .body(identity.forRevoke())
        .retrieve()
        .toBodilessEntity());
  }

  /** Retries 429 and 5xx (and connection failures) up to 3 times; 400, 401 and 404 fail at once. */
  private static <T> T withRetry(Supplier<T> call) {
    long delayMillis = 250;
    for (int attempt = 0; ; attempt++) {
      try {
        return call.get();
      } catch (RestClientResponseException e) {
        int status = e.getStatusCode().value();
        if ((status != 429 && status < 500) || attempt == MAX_RETRIES) throw e;
        pause(retryAfterMillis(e).orElse(delayMillis));
      } catch (ResourceAccessException e) {
        if (attempt == MAX_RETRIES) throw e;
        pause(delayMillis);
      }
      delayMillis *= 2;
    }
  }

  private static java.util.Optional<Long> retryAfterMillis(RestClientResponseException e) {
    HttpHeaders headers = e.getResponseHeaders();
    String value = headers == null ? null : headers.getFirst(HttpHeaders.RETRY_AFTER);
    try {
      return value == null ? java.util.Optional.empty() : java.util.Optional.of(Math.min(Long.parseLong(value), 30) * 1000);
    } catch (NumberFormatException ignored) {
      return java.util.Optional.empty();
    }
  }

  private static void pause(long millis) {
    try {
      Thread.sleep(millis);
    } catch (InterruptedException e) {
      Thread.currentThread().interrupt();
      throw new IllegalStateException("Interrupted while retrying a support call", e);
    }
  }
}` };

export const supportController: Sample = { lang: "java", code: `package com.example.support;

import com.fasterxml.jackson.annotation.JsonProperty;
import jakarta.servlet.http.HttpSession;
import java.time.Instant;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/support")
public class SupportSessionController {
  /** Issued identities, kept in the HTTP session so logout can revoke them. */
  static final String ISSUED = "support.issued";

  public record IssuedIdentity(String tenant, RequesterIdentity identity) {}

  /** destination: "shop" (a customer asks a shop) or "platform"; asMerchant: a merchant member asks the platform. */
  public record SessionRequest(String destination, String shop, boolean asMerchant) {}

  public record SessionResponse(
      String token,
      @JsonProperty("expires_at") Instant expiresAt,
      @JsonProperty("support_url") String supportUrl) {}

  private final SupportSessionClient support;
  private final SupportProperties properties;
  // PlatformUser (id, displayName, membershipLevel) and ShopDirectory are your own types:
  // ShopDirectory maps a shop to its support tenant slug and checks member rights.
  private final ShopDirectory shops;

  public SupportSessionController(SupportSessionClient support, SupportProperties properties, ShopDirectory shops) {
    this.support = support;
    this.properties = properties;
    this.shops = shops;
  }

  @PostMapping("/session")
  public SessionResponse open(@AuthenticationPrincipal PlatformUser user, @RequestBody SessionRequest request, HttpSession session) {
    if (user == null) throw new ResponseStatusException(HttpStatus.UNAUTHORIZED);
    String tenant;
    RequesterIdentity identity;
    Map<String, String> verified = Map.of("Membership", user.membershipLevel());

    if ("shop".equals(request.destination())) {
      // Customer -> shop: the shop's own support tenant.
      tenant = shops.supportTenantOf(request.shop())
          .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND));
      identity = new RequesterIdentity("customer", "account-" + user.id(), null, user.displayName(), null, verified);
    } else if ("platform".equals(request.destination()) && request.asMerchant()) {
      // Merchant member -> platform: check the right to represent the shop first.
      if (!shops.canRepresent(user.id(), request.shop())) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
      tenant = "platform";
      identity = new RequesterIdentity("merchant", "member-" + user.id(), request.shop(), user.displayName(),
          properties.platformQueues().merchant(), verified);
    } else if ("platform".equals(request.destination())) {
      // Customer -> platform.
      tenant = "platform";
      identity = new RequesterIdentity("customer", "account-" + user.id(), null, user.displayName(),
          properties.platformQueues().customer(), verified);
    } else {
      throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
    }

    SupportSession issued = support.open(tenant, identity);
    remember(session, new IssuedIdentity(tenant, identity));
    // Return the token only. Never the tenant secret, never the actor ID if you do not need it.
    return new SessionResponse(issued.token(), issued.expiresAt(), properties.baseUrl().toString());
  }

  @SuppressWarnings("unchecked")
  private static void remember(HttpSession session, IssuedIdentity issued) {
    synchronized (session) {
      Set<IssuedIdentity> all = (Set<IssuedIdentity>) session.getAttribute(ISSUED);
      if (all == null) all = new HashSet<>();
      all.add(issued);
      session.setAttribute(ISSUED, all);
    }
  }
}` };

export const logoutHandler: Sample = { lang: "java", code: `package com.example.support;

import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.servlet.http.HttpSession;
import java.util.Set;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.security.core.Authentication;
import org.springframework.security.web.authentication.logout.LogoutHandler;
import org.springframework.stereotype.Component;
import org.springframework.web.client.RestClientException;

/** Revokes every support identity issued in this login when the user signs out. */
@Component
public class SupportLogoutHandler implements LogoutHandler {
  private static final Logger log = LoggerFactory.getLogger(SupportLogoutHandler.class);
  private final SupportSessionClient support;

  public SupportLogoutHandler(SupportSessionClient support) {
    this.support = support;
  }

  @Override
  @SuppressWarnings("unchecked")
  public void logout(HttpServletRequest request, HttpServletResponse response, Authentication authentication) {
    HttpSession session = request.getSession(false);
    if (session == null) return;
    Set<SupportSessionController.IssuedIdentity> issued =
        (Set<SupportSessionController.IssuedIdentity>) session.getAttribute(SupportSessionController.ISSUED);
    if (issued == null) return;
    for (SupportSessionController.IssuedIdentity entry : issued) {
      try {
        support.revoke(entry.tenant(), entry.identity());
      } catch (RestClientException e) {
        // Do not block sign-out; the token still expires within an hour. Alert and retry later if needed.
        log.warn("Support session revoke failed for tenant {}", entry.tenant(), e);
      }
    }
  }
}

// In your SecurityFilterChain. Added handlers run before the session is invalidated.
// http.logout(logout -> logout.addLogoutHandler(supportLogoutHandler));` };

export const curlOpen: Sample = { lang: "sh", code: `curl --fail-with-body -X POST "https://support.example.com/v1/tenants/platform/requester-sessions" \\
  -H "Authorization: Bearer $SUPPORT_PLATFORM_SECRET" \\
  -H "Content-Type: application/json" \\
  -d '{"kind":"customer","subject":"account-14","display_name":"Tan Wei","queue_id":"<customer inquiry queue ID>"}'

curl --fail-with-body -X POST "https://support.example.com/v1/tenants/platform/requester-sessions/revoke" \\
  -H "Authorization: Bearer $SUPPORT_PLATFORM_SECRET" \\
  -H "Content-Type: application/json" \\
  -d '{"kind":"customer","subject":"account-14"}'` };

export const frontendOpen: Sample = { lang: "js", code: `// In your platform's web page. The browser only ever sees the requester token.
async function openSupport(shop, item) {
  const response = await fetch("/api/support/session", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" }, // add your CSRF header if enabled
    body: JSON.stringify({ destination: "shop", shop }),
  });
  if (!response.ok) throw new Error("Support is unavailable (" + response.status + ")");
  const { token, support_url } = await response.json();

  const url = new URL(support_url);
  url.search = new URLSearchParams({
    item_type: "product", item_id: item.id, item_title: item.title,
    item_url: item.url, item_price: item.price,
  }).toString();
  url.hash = "requester=" + encodeURIComponent(token);
  window.open(url.toString(), "_blank", "noopener");
}
// Result: https://support.example.com/?item_type=product&item_id=sku-1001&...#requester=TOKEN` };

export const sdkOpen: Sample = { lang: "ts", code: `import { SupportClient, pageContext } from "@sevenlink/support-sdk";

const { token } = await (await fetch("/api/support/session", { method: "POST", /* ... */ })).json();
const client = new SupportClient(token, "https://support.example.com");

const me = await client.identity();          // GET /v1/session; queue_id is set for a queue-bound session
const conversation = await client.create(
  "Question about order 1001",
  crypto.randomUUID(),                        // request key: reuse it when retrying
  me.queue_id ?? "",
  pageContext({ item: { type: "order", id: "1001", title: "Order 1001" } }),
);
await client.send(conversation.id, "Hello, my parcel has not arrived.", crypto.randomUUID());
const stop = client.watch(() => { /* fetch new messages */ }, state => console.log(state));` };

export const mailConfig: Sample = { lang: "json", code: `[
  {
    "id": "support-inbox",
    "tenant": "demo",
    "queue_id": "<optional queue ID>",
    "token": "<at least 32 bytes, shared with the mail gateway>",
    "outbound": {
      "url": "https://mail-gateway.example.com/send",
      "token": "<gateway token>",
      "message_id_domain": "support.example.com"
    }
  }
]` };

export const pushConfig: Sample = { lang: "json", code: `{
  "apns": {
    "key_file": "/run/secrets/apns.p8",
    "key_id": "<key ID>",
    "team_id": "<team ID>",
    "topic": "com.example.app",
    "sandbox": false,
    "pushkit": true
  },
  "fcm": {
    "credentials_file": "/run/secrets/fcm.json",
    "project_id": "<Firebase project ID>"
  }
}` };

export const rtcConfig: Sample = { lang: "json", code: `{
  "agora": [
    { "version": "v1", "app_id": "<32-character hex App ID>", "certificate": "<32-character hex certificate>" }
  ],
  "tenants": {
    "demo": { "provider": "agora", "version": "v1" }
  }
}` };

export const prometheus: Sample = { lang: "yaml", code: `# deploy/monitoring/prometheus.yml (IM_METRICS_ADDR=127.0.0.1:9095)
scrape_configs:
  - job_name: 7link-im
    static_configs:
      - targets: ['127.0.0.1:9095']` };

export const errorRatio: Sample = { lang: "promql", code: `sum(rate(http_server_requests_total{status=~"5.."}[5m]))
  / sum(rate(http_server_requests_total[5m]))` };

export const migrate: Sample = { lang: "sh", code: `# Local
go run ./cmd/7link-im migrate
# Compose deployment
docker compose -f deploy/compose.yml --profile tools run --rm --build migrate` };

export const androidClient: Sample = { lang: "kotlin", code: `// build.gradle.kts: implementation(files("libs/sdk-release.aar"))
//                   implementation("io.github.centrifugal:centrifuge-java:0.8.1")
// Every SDK call is blocking: run it off the main thread.
val api = SupportClient("https://support.example.com")
val session = api.resumeRequester(tokenFromYourBackend)   // or api.openGuest("shop-7") for a guest
val client = api.authenticated(session)

val room = client.createConversation("Order question", requestKey,
    context = ClientContext.app(applicationContext))
client.send(room.id, "Hello, my parcel has not arrived.", messageKey)   // reuse the key on retry

var last = 0L
val watch = client.watch(onSync = {
    val fresh = client.history(room.id, after = last)          // only the new messages
    if (fresh.isNotEmpty()) { last = fresh.last().sequence; client.markRead(room.id, last) }
    runOnUiThread { show(fresh) }
})
// onStop(): watch.close()` };

export const iosClient: Sample = { lang: "swift", code: `// Xcode: File > Add Package Dependencies > Add Local... > ios/ ; link SevenLinkSupport
import SevenLinkSupport

let api = try SupportClient(origin: URL(string: "https://support.example.com")!)
let session = try await api.resumeRequester(token: tokenFromYourBackend) // or api.openGuest(tenant:)
let client = try api.authenticated(session)

let room = try await client.createConversation(subject: "Order question", requestKey: key,
                                               context: ClientContext.app())
_ = try await client.send(conversationId: room.id, text: "Hello", requestKey: messageKey)

var last: Int64 = 0
let watch = try client.watch()                 // keep it while in the foreground
for await event in watch.events where event == .sync {
    let fresh = try await client.history(conversationId: room.id, after: last)
    if let newest = fresh.last { last = newest.sequence
        try await client.markRead(conversationId: room.id, sequence: last) }
}
// sceneDidEnterBackground: watch.close()` };

export const desktopClient: Sample = { lang: "sh", code: `cd web && npm ci && npm run build          # the workbench the window loads
cd ../desktop && npm ci
IM_DESKTOP_URL=https://support.example.com npm start
npm run package                             # installer for the current OS` };
