import { release } from "./release";
import type { HelpLocale, Sample } from "./types";

/** Code samples shared by every locale. They are never translated, except the layout drawing below. */

export const runLocally: Sample = { lang: "sh", code: `go run ./cmd/7link-im migrate
go run ./cmd/7link-im provision demo "Demo Support"
go run ./cmd/7link-im` };

export const bootstrapAdmin: Sample = { lang: "sh", code: `export IM_BOOTSTRAP_PASSWORD='at-least-12-bytes'
go run ./cmd/7link-im bootstrap-admin demo "Demo Support" owner` };

export const itemLink: Sample = { lang: "text", code:
`https://support.example.com/?tenant=shop-7&item_type=product&item_id=sku-1001&item_title=Desk%20lamp&item_url=https%3A%2F%2Fshop.example.com%2Fp%2F1001&item_price=RM%2059.00` };

export const sessionResponse: Sample = { lang: "json", code: `{
  "token": "<one-hour requester token: keep it on your server or give it to an SDK>",
  "actor_id": "1873400000000001",
  "expires_at": "2026-12-09T09:00:00Z",
  "handoff": { "code": "<one-time code for the browser>", "expires_at": "2026-12-09T08:01:00Z" }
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

{"abandon_minutes": 10, "message_minutes": null, "bot": true,
 "replies": {"welcome": {"en-US": "Hi! An agent will be with you shortly.", "zh-CN": "您好！客服马上为您服务。"},
             "offline": {"en-US": "Our team is offline. Leave a message and we will reply by email."}}}` };

export const platformEnv: Sample = { lang: "sh", code: `# The only integration setting on the IM side: where your public keys are.
IM_PLATFORM_JWKS_URL=https://platform.example.com/.well-known/jwks.json` };

export const pomDependency: Sample = { lang: "xml", code: `<!-- Brings Nimbus JOSE + JWT, which Spring Security already uses for OAuth2. -->
<dependency>
  <groupId>org.springframework.boot</groupId>
  <artifactId>spring-boot-starter-oauth2-resource-server</artifactId>
</dependency>` };

export const applicationYml: Sample = { lang: "yaml", code: `support:
  base-url: https://support.example.com
  # RSA private key in PKCS#8 PEM, 2048 bits or more, from your secret manager.
  #   openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:3072 -out support-signing.pem
  signing-key: file:/run/secrets/support-signing.pem
  key-id: support-2026-12
  # The top organization: its ID is fixed, its children are created on first use.
  platform:
    id: mall
    name: Mall` };

export const supportProperties: Sample = { lang: "java", code: `package com.example.support;

import java.net.URI;
import org.springframework.boot.context.properties.ConfigurationProperties;
import org.springframework.core.io.Resource;

// Register with @ConfigurationPropertiesScan or @EnableConfigurationProperties(SupportProperties.class).
@ConfigurationProperties(prefix = "support")
public record SupportProperties(URI baseUrl, Resource signingKey, String keyId, Platform platform) {
  public record Platform(String id, String name) {}
}` };

export const supportKeys: Sample = { lang: "java", code: `package com.example.support;

import com.nimbusds.jose.jwk.JWKSet;
import com.nimbusds.jose.jwk.KeyUse;
import com.nimbusds.jose.jwk.RSAKey;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.interfaces.RSAPrivateCrtKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.PKCS8EncodedKeySpec;
import java.security.spec.RSAPublicKeySpec;
import java.util.Base64;
import java.util.Map;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

/** Holds the signing key and publishes its public half at IM_PLATFORM_JWKS_URL. */
@RestController
public class SupportKeys {
  private final RSAKey key;

  public SupportKeys(SupportProperties properties) throws Exception {
    String pem = properties.signingKey().getContentAsString(StandardCharsets.US_ASCII)
        .replaceAll("-----(BEGIN|END) PRIVATE KEY-----", "").replaceAll("\\\\s", "");
    KeyFactory rsa = KeyFactory.getInstance("RSA");
    RSAPrivateCrtKey priv = (RSAPrivateCrtKey) rsa.generatePrivate(new PKCS8EncodedKeySpec(Base64.getDecoder().decode(pem)));
    RSAPublicKey pub = (RSAPublicKey) rsa.generatePublic(new RSAPublicKeySpec(priv.getModulus(), priv.getPublicExponent()));
    this.key = new RSAKey.Builder(pub).privateKey(priv).keyID(properties.keyId()).keyUse(KeyUse.SIGNATURE).build();
  }

  RSAKey signingKey() { return key; }

  /** Public keys only. During a rotation, list the previous key here as well. */
  @GetMapping("/.well-known/jwks.json")
  public Map<String, Object> jwks() {
    return new JWKSet(key.toPublicJWK()).toJSONObject();
  }
}
// Permit GET /.well-known/jwks.json without authentication in your SecurityFilterChain.` };

export const supportModels: Sample = { lang: "java", code: `// Org.java
package com.example.support;

import com.fasterxml.jackson.annotation.JsonInclude;

/** An organization as assertions name it. parent has the same shape, to any depth. */
@JsonInclude(JsonInclude.Include.NON_NULL)
public record Org(String id, String name, String type, Org parent) {}
// id: your snowflake ID as text, or lowercase letters, digits and hyphens (at most 63).
// type: your own label, such as "platform", "merchant", "agency", "property-office".

// SupportSession.java (same package; imports JsonProperty and Instant)
/** The session returned by /v1/platform/sessions. */
public record SupportSession(
    String token,
    @JsonProperty("actor_id") String actorId,
    @JsonProperty("expires_at") Instant expiresAt,
    Handoff handoff) {
  /** One-time code for the browser: #handoff=<code>, valid for one minute. */
  public record Handoff(String code, @JsonProperty("expires_at") Instant expiresAt) {}
}` };

export const supportClient: Sample = { lang: "java", code: `package com.example.support;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.nimbusds.jose.JOSEException;
import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.JWSHeader;
import com.nimbusds.jose.crypto.RSASSASigner;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.SignedJWT;
import java.time.Duration;
import java.time.Instant;
import java.util.Date;
import java.util.HashMap;
import java.util.Map;
import java.util.UUID;
import java.util.function.Supplier;
import org.springframework.http.MediaType;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.stereotype.Component;
import org.springframework.web.client.ResourceAccessException;
import org.springframework.web.client.RestClient;
import org.springframework.web.client.RestClientResponseException;

/** Signs assertions and posts them to Mercury. The private key never leaves this process. */
@Component
public class SupportClient {
  private static final int MAX_RETRIES = 3;

  private final RestClient http;
  private final SupportKeys keys;
  private final ObjectMapper json;

  public SupportClient(RestClient.Builder builder, SupportProperties properties, SupportKeys keys, ObjectMapper json) {
    SimpleClientHttpRequestFactory factory = new SimpleClientHttpRequestFactory();
    factory.setConnectTimeout(Duration.ofSeconds(3));
    factory.setReadTimeout(Duration.ofSeconds(5));
    this.http = builder.baseUrl(properties.baseUrl().toString()).requestFactory(factory).build();
    this.keys = keys;
    this.json = json;
  }

  /** A customer, resident or merchant member: a one-hour session in org's tenant. */
  public SupportSession requester(Org tenant, String subject, String kind, String name, String speaksFor, String queue,
      Map<String, String> attributes) {
    Map<String, Object> claims = new HashMap<>();
    claims.put("act", "requester");
    claims.put("tenant", tenant);
    claims.put("sub", subject);
    if (kind != null) claims.put("kind", kind);
    if (name != null) claims.put("name", name);
    if (speaksFor != null) claims.put("org", speaksFor);
    if (queue != null) claims.put("queue", queue);
    if (attributes != null) claims.put("attributes", attributes);
    return post("/v1/platform/sessions", claims, SupportSession.class);
  }

  /** A staff member: an eight-hour session; queues, when not null, become exactly the memberships. */
  public SupportSession staff(Org tenant, String subject, String name, boolean admin, String position, java.util.List<String> queues) {
    Map<String, Object> claims = new HashMap<>(Map.of("act", "staff", "tenant", tenant, "sub", subject, "role", admin ? "admin" : "agent"));
    if (name != null) claims.put("name", name);
    if (position != null) claims.put("position", position);
    if (queues != null) claims.put("queues", queues);
    return post("/v1/platform/sessions", claims, SupportSession.class);
  }

  /** Ends a requester's or staff member's sessions; target is "requester" or "staff". Idempotent. */
  public void revoke(Org tenant, String target, String subject, String speaksFor) {
    Map<String, Object> claims = new HashMap<>(Map.of("act", "revoke", "tenant", tenant, "target", target, "sub", subject));
    if (speaksFor != null) claims.put("org", speaksFor);
    post("/v1/platform/revocations", claims, Map.class);
  }

  /** Disables or restores an organization and everything under it. */
  public void setDisabled(Org tenant, boolean disabled) {
    post("/v1/platform/tenant-states", Map.of("act", "tenant", "tenant", tenant, "disabled", disabled), Map.class);
  }

  /** Each attempt signs a fresh assertion: a jti is accepted once. */
  private <T> T post(String path, Map<String, Object> claims, Class<T> type) {
    return withRetry(() -> http.post().uri(path)
        .contentType(MediaType.APPLICATION_JSON)
        .body(Map.of("assertion", sign(claims)))
        .retrieve()
        .body(type));
  }

  private String sign(Map<String, Object> claims) {
    Instant now = Instant.now();
    JWTClaimsSet.Builder body = new JWTClaimsSet.Builder()
        .audience("7link-im")
        .issueTime(Date.from(now))
        .expirationTime(Date.from(now.plusSeconds(60)))
        .jwtID(UUID.randomUUID().toString());
    // Records such as Org become plain maps, as JWT claims must be.
    claims.forEach((name, value) -> body.claim(name, value instanceof String || value instanceof Boolean ? value : json.convertValue(value, Object.class)));
    try {
      SignedJWT jwt = new SignedJWT(new JWSHeader.Builder(JWSAlgorithm.RS256).keyID(keys.signingKey().getKeyID()).build(), body.build());
      jwt.sign(new RSASSASigner(keys.signingKey()));
      return jwt.serialize();
    } catch (JOSEException e) {
      throw new IllegalStateException("Could not sign a support assertion", e);
    }
  }

  /** Retries 503 and other 5xx (and connection failures) up to 3 times; 400, 401 and 403 fail at once. */
  private static <T> T withRetry(Supplier<T> call) {
    long delayMillis = 250;
    for (int attempt = 0; ; attempt++) {
      try {
        return call.get();
      } catch (RestClientResponseException e) {
        if (e.getStatusCode().value() < 500 || attempt == MAX_RETRIES) throw e;
      } catch (ResourceAccessException e) {
        if (attempt == MAX_RETRIES) throw e;
      }
      try {
        Thread.sleep(delayMillis);
      } catch (InterruptedException e) {
        Thread.currentThread().interrupt();
        throw new IllegalStateException("Interrupted while retrying a support call", e);
      }
      delayMillis *= 2;
    }
  }
}` };

export const supportController: Sample = { lang: "java", code: `package com.example.support;

import com.fasterxml.jackson.annotation.JsonProperty;
import jakarta.servlet.http.HttpSession;
import java.time.Instant;
import java.util.HashSet;
import java.util.List;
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

  public record Issued(Org tenant, String target, String subject, String speaksFor) {}

  /** destination: "shop" (ask a shop) or "platform"; asMerchant: a merchant member asks the platform. */
  public record SessionRequest(String destination, String shop, boolean asMerchant) {}

  /** The browser gets the one-time hand-off code, never the session token. */
  public record SessionResponse(String handoff, @JsonProperty("expires_at") Instant expiresAt, @JsonProperty("support_url") String supportUrl) {}

  private final SupportClient support;
  private final SupportProperties properties;
  // PlatformUser (id, displayName, membershipLevel) and ShopDirectory (shop lookup, staff rights) are your own types.
  private final ShopDirectory shops;

  public SupportSessionController(SupportClient support, SupportProperties properties, ShopDirectory shops) {
    this.support = support;
    this.properties = properties;
    this.shops = shops;
  }

  private Org platform() {
    return new Org(properties.platform().id(), properties.platform().name(), "platform", null);
  }

  private Org shopOrg(Shop shop) {
    // Nothing is registered in advance: the shop is created the first time it appears here.
    return new Org(Long.toString(shop.id()), shop.name(), "merchant", platform());
  }

  /** Customers and merchant members open a conversation. */
  @PostMapping("/session")
  public SessionResponse open(@AuthenticationPrincipal PlatformUser user, @RequestBody SessionRequest request, HttpSession session) {
    if (user == null) throw new ResponseStatusException(HttpStatus.UNAUTHORIZED);
    Map<String, String> verified = Map.of("Membership", user.membershipLevel());
    String subject = Long.toString(user.id());
    Issued issued;
    SupportSession created;
    if ("shop".equals(request.destination())) {
      Shop shop = shops.find(request.shop()).orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND));
      issued = new Issued(shopOrg(shop), "requester", subject, null);
      created = support.requester(issued.tenant(), subject, "customer", user.displayName(), null, null, verified);
    } else if ("platform".equals(request.destination()) && request.asMerchant()) {
      // A merchant member speaks for the shop; check that right first.
      if (!shops.canRepresent(user.id(), request.shop())) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
      issued = new Issued(platform(), "requester", subject, request.shop());
      created = support.requester(issued.tenant(), subject, "merchant", user.displayName(), request.shop(), "Merchant support", verified);
    } else if ("platform".equals(request.destination())) {
      issued = new Issued(platform(), "requester", subject, null);
      created = support.requester(issued.tenant(), subject, "customer", user.displayName(), null, "Customer support", verified);
    } else {
      throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
    }
    remember(session, issued);
    return new SessionResponse(created.handoff().code(), created.expiresAt(), properties.baseUrl().toString());
  }

  /** Shop staff open the workbench without an IM password. */
  @PostMapping("/workbench")
  public SessionResponse workbench(@AuthenticationPrincipal PlatformUser user, @RequestBody SessionRequest request, HttpSession session) {
    Shop shop = shops.find(request.shop()).orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND));
    StaffRole role = shops.staffRole(user.id(), shop).orElseThrow(() -> new ResponseStatusException(HttpStatus.FORBIDDEN));
    String subject = Long.toString(user.id());
    Issued issued = new Issued(shopOrg(shop), "staff", subject, null);
    SupportSession created = support.staff(issued.tenant(), subject, user.displayName(), role.manager(), role.title(), List.of("Pre-sales", "After-sales"));
    remember(session, issued);
    // The page opens support_url + "#handoff=" + code; managers can also open "/console#handoff=" + code.
    return new SessionResponse(created.handoff().code(), created.expiresAt(), properties.baseUrl().toString());
  }

  @SuppressWarnings("unchecked")
  private static void remember(HttpSession session, Issued issued) {
    synchronized (session) {
      Set<Issued> all = (Set<Issued>) session.getAttribute(ISSUED);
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
  private final SupportClient support;

  public SupportLogoutHandler(SupportClient support) {
    this.support = support;
  }

  @Override
  @SuppressWarnings("unchecked")
  public void logout(HttpServletRequest request, HttpServletResponse response, Authentication authentication) {
    HttpSession session = request.getSession(false);
    if (session == null) return;
    Set<SupportSessionController.Issued> issued = (Set<SupportSessionController.Issued>) session.getAttribute(SupportSessionController.ISSUED);
    if (issued == null) return;
    for (SupportSessionController.Issued entry : issued) {
      try {
        // Ends sessions only; a staff member signs in again with the next staff assertion.
        support.revoke(entry.tenant(), entry.target(), entry.subject(), entry.speaksFor());
      } catch (RestClientException e) {
        // Do not block sign-out; requester tokens expire within an hour. Alert and retry later if needed.
        log.warn("Support revoke failed for {}", entry.tenant().id(), e);
      }
    }
  }
}

// In your SecurityFilterChain. Added handlers run before the session is invalidated.
// http.logout(logout -> logout.addLogoutHandler(supportLogoutHandler));
// When a staff member leaves a shop, call support.revoke(shopOrg, "staff", id, null) at that moment.` };

export const curlOpen: Sample = { lang: "sh", code: `# Claims of a requester assertion. Your backend adds aud, iat, exp and jti and signs it (see SupportClient).
# {"act":"requester","sub":"14","kind":"customer","name":"Tan Wei","queue":"After-sales",
#  "tenant":{"id":"1789","name":"Kedai 7","type":"merchant","parent":{"id":"mall","name":"Mall","type":"platform"}}}
curl --fail-with-body -X POST "https://support.example.com/v1/platform/sessions" \\
  -H "Content-Type: application/json" \\
  -d "{\\"assertion\\":\\"$ASSERTION\\"}"

# Sign-out: {"act":"revoke","target":"requester","sub":"14","tenant":{"id":"1789"}}
curl --fail-with-body -X POST "https://support.example.com/v1/platform/revocations" \\
  -H "Content-Type: application/json" \\
  -d "{\\"assertion\\":\\"$REVOKE_ASSERTION\\"}"` };

export const frontendOpen: Sample = { lang: "js", code: `// In your platform's web page. The browser only sees a one-time hand-off code,
// valid for one minute and for one use; it never sees a session token.
async function openSupport(shop, item) {
  const response = await fetch("/api/support/session", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" }, // add your CSRF header if enabled
    body: JSON.stringify({ destination: "shop", shop }),
  });
  if (!response.ok) throw new Error("Support is unavailable (" + response.status + ")");
  const { handoff, support_url } = await response.json();

  const url = new URL(support_url);
  url.search = new URLSearchParams({
    item_type: "product", item_id: item.id, item_title: item.title,
    item_url: item.url, item_price: item.price,
  }).toString();
  url.hash = "handoff=" + encodeURIComponent(handoff);
  window.open(url.toString(), "_blank", "noopener");
}
// Result: https://support.example.com/?item_type=product&item_id=sku-1001&...#handoff=CODE
// Staff: POST /api/support/workbench, then open support_url + "#handoff=" + code
// (administrators: support_url + "console#handoff=" + code).` };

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
const stop = client.watch(() => { /* fetch new messages */ }, state => console.log(state));

// Anonymous visitor, where the organization allows it: openGuest(tenant) takes the organization ID.
const guest = await new SupportClient(undefined, "https://support.example.com").openGuest("shop-7");
const guestClient = new SupportClient(guest.token, "https://support.example.com");` };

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
  "apps": {
    "default": {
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
    },
    "merchant": {
      "fcm": {
        "credentials_file": "/run/secrets/fcm-merchant.json",
        "project_id": "<Firebase project ID of the merchant app>"
      }
    }
  }
}` };

export const deviceRegistration: Sample = { lang: "http", code: `PUT /v1/devices/7f3c2a9e-installation/fcm
Authorization: Bearer <the person's session token>
Content-Type: application/json

{
  "token": "<FCM registration token>",
  "app_id": "merchant",
  "locale": "ms-MY",
  "time_zone": "Asia/Kuala_Lumpur"
}` };

export const notifyClient: Sample = { lang: "java", code: `// Add to SupportClient. post() signs a fresh assertion per attempt; client_ref keeps a retry from sending twice.

/** Sends one notification to 1–100 people of tenant. People IM has never seen come back in "unknown". */
public Map<?, ?> notify(Org tenant, String clientRef, String category, java.util.List<String> customerIds,
    Map<String, String> title, Map<String, String> body, String link) {
  Map<String, Object> notification = new HashMap<>();
  notification.put("client_ref", clientRef);                       // 1–64 printable ASCII, unique in the organization
  notification.put("category", category);                          // registered and enabled
  notification.put("targets", customerIds.stream().map(id -> Map.of("sub", id)).toList());
  notification.put("content", Map.of("title", title, "body", body, "link", link));
  return post("/v1/platform/notifications", Map.of("act", "notify", "tenant", tenant, "notification", notification), Map.class);
}

/** Counts per state and every delivery of each target. */
public Map<?, ?> notificationStatus(Org tenant, String clientRef) {
  return post("/v1/platform/notification-queries",
      Map.of("act", "notify.read", "tenant", tenant, "query", Map.of("client_ref", clientRef)), Map.class);
}

/** Registers or changes a category; people see its names in their notification settings. */
public void notificationCategory(Org tenant, String key, String kind, Map<String, String> names) {
  post("/v1/platform/notification-categories",
      Map.of("act", "notify.category", "tenant", tenant, "category", Map.of("key", key, "kind", kind, "names", names)), Map.class);
}

/** Switches a category on or off for one customer, from your own app's settings page. */
public void notificationPreference(Org tenant, String customerId, String category, boolean enabled) {
  post("/v1/platform/notification-preferences", Map.of("act", "notify.preference", "tenant", tenant,
      "preference", Map.of("target", Map.of("sub", customerId), "category", category, "enabled", enabled)), Map.class);
}

// Once, at deployment: the category the shipping notice uses.
support.notificationCategory(shop, "order.shipped", "transactional",
    Map.of("zh-CN", "物流通知", "en-US", "Shipping updates", "ms-MY", "Kemas kini penghantaran"));

// When order 1029 ships.
support.notify(shop, "order-1029-shipped", "order.shipped", java.util.List.of("account-77"),
    Map.of("zh-CN", "订单已发货", "en-US", "Order shipped", "ms-MY", "Pesanan dihantar"),
    Map.of("zh-CN", "订单 1029 已发出", "en-US", "Order 1029 is on its way", "ms-MY", "Pesanan 1029 dalam perjalanan"),
    "app://orders/1029");` };

export const notifyCurl: Sample = { lang: "sh", code: `# Send. Claims: {"act":"notify","tenant":{"id":"1789"},"notification":{"client_ref":"order-1029-shipped",
#   "category":"order.shipped","targets":[{"sub":"account-77"}],"content":{"title":{"en-US":"Order shipped"},
#   "body":{"en-US":"Order 1029 is on its way"},"link":"app://orders/1029"}}}
curl --fail-with-body -X POST "https://support.example.com/v1/platform/notifications" \\
  -H "Content-Type: application/json" \\
  -d "{\\"assertion\\":\\"$ASSERTION\\"}"

# Status. Claims: {"act":"notify.read","tenant":{"id":"1789"},"query":{"client_ref":"order-1029-shipped"}}
curl --fail-with-body -X POST "https://support.example.com/v1/platform/notification-queries" \\
  -H "Content-Type: application/json" \\
  -d "{\\"assertion\\":\\"$QUERY_ASSERTION\\"}"` };

export const notifySent: Sample = { lang: "json", code: `{
  "id": "1880000000000004321",
  "client_ref": "order-1029-shipped",
  "duplicate": false,
  "queued": 2,
  "skipped": 1,
  "scheduled": false,
  "unknown": [{ "sub": "account-90" }]
}` };

export const notificationPreferences: Sample = { lang: "http", code: `GET /v1/notification-preferences?app=default&locale=ms-MY
Authorization: Bearer <the person's session token>

{ "app": "default", "marketing": true, "categories": [
  { "key": "im.call", "kind": "transactional", "name": "Panggilan suara", "enabled": true, "locked": true, "default_enabled": true },
  { "key": "im.message", "kind": "transactional", "name": "Mesej sokongan", "enabled": true, "locked": false, "default_enabled": true },
  { "key": "promo.flash", "kind": "marketing", "name": "Jualan kilat", "enabled": false, "locked": false, "default_enabled": true }
] }

PUT /v1/notification-preferences/default/promo.flash
Authorization: Bearer <the person's session token>
Content-Type: application/json

{ "enabled": false, "channel": "push" }` };

export const notificationRecords: Sample = { lang: "http", code: `GET /v1/console/notifications?category=order.shipped&from=2026-12-14T00:00:00Z&limit=50
GET /v1/console/notifications/1880000000000004321
GET /v1/console/notification-deliveries?source=im_call&state=rejected&cursor=<next>
GET /v1/console/notification-deliveries/88
GET /v1/console/notification-audit?entity=preference&source=platform
Authorization: Bearer <administrator session token>

# Operators add tenant=<organization ID> for another organization, or tenant=* for all of them.` };

export const messagingConfig: Sample = { lang: "json", code: `{
  "apps": { "default": { "fcm": { "credentials_file": "/run/secrets/fcm.json", "project_id": "<Firebase project ID>" } } },
  "sms": {
    "providers": {
      "oneway": { "type": "onewaysms", "username": "<user>", "password": "<password>", "sender_id": "INFO", "prefix": "RM0.00 ",
                  "callback_key": "<32+ random characters; part of this provider's report URL>" },
      "aliyun-cn": { "type": "aliyun", "access_key_id": "<AccessKey ID>", "access_key_secret": "<AccessKey secret>", "sign_name": "<approved signature>",
                     "callback_key": "<32+ random characters; part of this provider's report URL>" }
    },
    "routes": { "60": "oneway", "86": "aliyun-cn", "*": "aliyun-cn" }
  },
  "email": {
    "url": "https://mail-gateway.example.com/send",
    "token": "<32+ characters, shared with the mail gateway>",
    "from": "notify@example.com",
    "message_id_domain": "example.com",
    "public_url": "https://support.example.com",
    "callback_key": "<32+ random characters; part of the report URL>"
  },
  "whatsapp": {
    "phone_number_id": "<WhatsApp phone number ID>",
    "access_token": "<system user access token>",
    "app_secret": "<Meta app secret>",
    "verify_token": "<16+ characters you also enter at Meta>"
  }
}` };

export const notifyChannels: Sample = { lang: "json", code: `{
  "act": "notify",
  "tenant": { "id": "1789" },
  "notification": {
    "client_ref": "order-1029-otp",
    "category": "account.security",
    "channels": ["push", "inbox"],
    "fallback": ["whatsapp", "sms", "email"],
    "template": { "key": "login.code", "vars": { "code": "482913" } },
    "locale": "ms-MY",
    "targets": [ { "sub": "account-77" }, { "phone": "+60 12-345 6789" }, { "email": "guest@example.com" } ]
  }
}` };

export const notifyTemplates: Sample = { lang: "json", code: `// act notify.template, one template per channel and locale. Variables are written {{name}}.
{ "act": "notify.template", "tenant": { "id": "1789" }, "template": {
  "key": "login.code", "channel": "push", "locale": "en-US",
  "subject": "Sign-in code",
  "body": "Your code is {{code}}.",
  "variables": ["code"] } }

{ "act": "notify.template", "tenant": { "id": "1789" }, "template": {
  "key": "login.code", "channel": "sms", "locale": "*",
  "body": "Your code is {{code}}. It expires in 5 minutes.",
  "variables": ["code"],
  "provider_refs": { "aliyun-cn": "SMS_123456789" } } }

{ "act": "notify.template", "tenant": { "id": "1789" }, "template": {
  "key": "login.code", "channel": "whatsapp", "locale": "ms-MY",
  "body": "Kod anda ialah {{code}}.",
  "variables": ["code"],
  "provider_refs": { "whatsapp": "login_code" } } }

{ "act": "notify.template", "tenant": { "id": "1789" }, "template": {
  "key": "login.code", "channel": "email", "locale": "en-US",
  "subject": "Your sign-in code",
  "body": "Your code is {{code}}.",
  "html": "<p>Your code is <b>{{code}}</b>.</p>",
  "variables": ["code"] } }` };

export const notifyContacts: Sample = { lang: "json", code: `// act notify.contact: up to 100 people. A missing field stays as it is; "" removes it.
{ "act": "notify.contact", "tenant": { "id": "1789" }, "contacts": [
  { "target": { "sub": "account-77" }, "phone": "+60123456789", "email": "amir@example.com", "locale": "ms-MY" },
  { "target": { "sub": "account-78" }, "email": "" }
] }

// Response
{ "updated": 2, "unknown": [] }

// act notify.suppression: block an address on one channel, or unblock it with "remove": true.
{ "act": "notify.suppression", "tenant": { "id": "1789" },
  "suppression": { "channel": "email", "address": "old@example.com", "reason": "manual" } }` };

export const notificationInbox: Sample = { lang: "http", code: `GET /v1/notification-inbox?app=default&locale=en-US&limit=20
Authorization: Bearer <the person's session token>

{ "unread": 1, "next": "<cursor>", "items": [
  { "id": "1880000000000004321", "category": "order.shipped", "title": "Order shipped",
    "body": "Order 1029 is on its way", "link": "app://orders/1029", "created_at": "2026-12-14T09:30:00Z" }
] }

POST /v1/notification-inbox/read
{ "app": "default", "ids": ["1880000000000004321"] }      # or { "all": true }

DELETE /v1/notification-inbox/1880000000000004321` };

export const notificationUsage: Sample = { lang: "http", code: `GET /v1/console/notification-usage?from=2026-12-01&to=2026-12-14&channel=sms
Authorization: Bearer <administrator session token>

{ "items": [
  { "day": "2026-12-14", "tenant": "1789", "channel": "sms", "provider": "oneway", "region": "60",
    "accepted": 120, "delivered": 117, "failed": 3, "segments": 131 }
] }` };

export const notifyTopics: Sample = { lang: "json", code: `// act notify.topic: add and remove up to 100 people each. Topics need no registration.
{ "act": "notify.topic", "tenant": { "id": "1789" }, "topic": {
  "app": "default", "topic": "price.alerts",
  "add": [ { "sub": "account-77" }, { "sub": "account-78" } ],
  "remove": [ { "sub": "account-12" } ] } }

// Response
{ "added": 2, "removed": 1, "unknown": [] }` };

export const notificationTopics: Sample = { lang: "http", code: `GET /v1/notification-topics?app=default
Authorization: Bearer <the person's session token>

{ "topics": [ { "topic": "price.alerts", "subscribed_at": "2026-12-14T09:30:00Z" } ] }

DELETE /v1/notification-topics/default/price.alerts` };

export const notifyBroadcast: Sample = { lang: "json", code: `// Everyone in a topic, at 09:00 Kuala Lumpur time on 20 December
{ "act": "notify", "tenant": { "id": "1789" }, "notification": {
  "client_ref": "flash-sale-1220", "category": "promo.flash", "topic": "price.alerts",
  "send_at": "2026-12-20T09:00:00+08:00", "channels": ["push", "inbox"],
  "content": { "title": { "en-US": "Flash sale" }, "body": { "en-US": "Prices drop at noon" } } } }

// Every customer of the organization, now
{ "act": "notify", "tenant": { "id": "1789" }, "notification": {
  "client_ref": "terms-2027", "category": "account.notice", "audience": "customers",
  "content": { "title": { "en-US": "New terms" }, "body": { "en-US": "Our terms change on 1 January" } } } }

// Response to either: nothing is counted yet
{ "id": "1880000000000004400", "client_ref": "flash-sale-1220", "duplicate": false,
  "queued": 0, "skipped": 0, "scheduled": true, "unknown": [] }` };

export const notifyCancel: Sample = { lang: "json", code: `// act notify.cancel: by client_ref or by id, not both
{ "act": "notify.cancel", "tenant": { "id": "1789" }, "query": { "client_ref": "flash-sale-1220" } }

// Response; canceling again answers "already": true
{ "id": "1880000000000004400", "canceled": 0, "already": false }` };

export const notifyPolicy: Sample = { lang: "json", code: `// act notify.policy replaces the organization's policy; a field left out inherits the platform default.
{ "act": "notify.policy", "tenant": { "id": "1789" }, "policy": {
  "quiet_start": 1320, "quiet_end": 480, "time_zone": "Asia/Kuala_Lumpur",
  "marketing_daily": { "push": 3 }, "sms_daily": 5000 } }

// The operator organization sets the platform default with "shared": true.
{ "act": "notify.policy", "tenant": { "id": "operator" }, "policy": {
  "marketing_daily": { "email": 2 }, "sends_per_minute": 600, "shared": true } }` };

export const notificationPolicy: Sample = { lang: "http", code: `GET /v1/console/notification-policy
Authorization: Bearer <administrator session token>

{ "own": { "quiet_start": 1320, "quiet_end": 480, "time_zone": "Asia/Kuala_Lumpur",
           "marketing_daily": { "push": 3 }, "sms_daily": 5000 },
  "effective": { "quiet_start": 1320, "quiet_end": 480, "time_zone": "Asia/Kuala_Lumpur",
                 "marketing_daily": { "email": 2, "push": 3 }, "sms_daily": 5000, "sends_per_minute": 600 } }

# Operators add tenant=<organization ID> for another organization.` };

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

const aar = release?.files ? `libs/${release.files.androidSdk.name}` : "libs/sdk-release.aar";
export const androidClient: Sample = { lang: "kotlin", code: `// build.gradle.kts: implementation(files("${aar}"))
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

const swiftPackage = release?.files ? `ios/ from ${release.files.swiftSdk.name} (${release.tag})` : "ios/";
export const iosClient: Sample = { lang: "swift", code: `// Xcode: File > Add Package Dependencies > Add Local... > ${swiftPackage} ; link SevenLinkSupport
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

export const quickStart: Sample = { lang: "sh", code: `# Terminal 1: the server (an empty MySQL 8.4 database)
export IM_MYSQL_DSN='root@tcp(127.0.0.1:3306)/im?parseTime=true'
go run ./cmd/7link-im          # prints a one-time setup code in its log

# Terminal 2: the web pages
cd web && npm ci && npm run dev` };

/** With a release the deployment names it; a development build asks for the tag. */
const composeFiles = release?.files ? `curl -fLO ${release.files.compose.url}
tar -xzf ${release.files.compose.name}         # unpacks deploy/
` : "";
const serverImage = release ? `export IM_SERVER_IMAGE="${release.image}"` : `printf "%s " "Release tag:"
read -r IM_RELEASE
export IM_SERVER_IMAGE="ghcr.io/7link-team/mercury-server:\${IM_RELEASE:?}"`;
export const composeStart: Sample = { lang: "sh", code: `${composeFiles}# deploy/im.env
#   IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
#   IM_REDIS_URL=redis://redis.example:6379
#   IM_REDIS_PREFIX=mercury-production
${serverImage}
docker compose -f deploy/compose.yml pull
docker compose -f deploy/compose.yml up --no-build -d --wait
curl --fail http://127.0.0.1:18080/readyz` };

const layoutLabels: Record<HelpLocale, string[]> = {
  "zh-CN": ["浏览器 / 应用", "负载均衡或入口（TLS）", "流量转发", "2 个或更多", "TLS", "实时更新、在线状态", "S3 兼容存储（附件、归档）"],
  "en-US": ["Browser / app", "Load balancer or ingress (TLS)", "reverse proxy", "2 or more", "TLS", "live updates, presence", "S3-compatible storage (attachments, archive)"],
  "ms-MY": ["Pelayar / aplikasi", "Pengimbang beban atau ingress (TLS)", "proksi songsang", "2 atau lebih", "TLS", "kemas kini langsung, kehadiran", "Storan serasi S3 (lampiran, arkib)"],
};

/** The production layout is a drawing rather than code, so its labels follow the reader's language. */
export function productionLayout(locale: HelpLocale): Sample {
  const [client, ingress, gateway, replicas, tls, live, storage] = layoutLabels[locale];
  const wrap = (text: string) => locale === "zh-CN" ? "（" + text + "）" : " (" + text + ")";
  return { lang: "text", code: `${client}
   │ HTTPS
${ingress}
   │
nginx:1.28-alpine${wrap(gateway)}
   │
mercury-server × ${replicas}
   ├─ MySQL 8.4${wrap(tls)}
   ├─ Redis${wrap(live)}
   └─ ${storage}` };
}

export const webInstall: Sample = { lang: "sh", code: release?.files
  ? `# @sevenlink/support-sdk from the ${release.tag} release
npm install ${release.files.webSdk.url}`
  : `# From this repository until the package is published
cd web && npm ci && npm run build:sdk
npm install ../path/to/web/sdk        # @sevenlink/support-sdk` };

export const cardLink: Sample = { lang: "text", code:
`https://support.example.com/?tenant=shop-7&item_type=product&item_id=sku-1001&item_title=Desk%20lamp&item_price=RM%2059.00&item_image=https%3A%2F%2Fcdn.shop.example.com%2F1001.jpg&item_url=https%3A%2F%2Fshop.example.com%2Fp%2F1001&item_field=Colour%3ABlack&item_field=Size%3AM` };

export const quickReplySync: Sample = { lang: "java", code: `// Add to SupportClient. An admin staff session authorizes the sync; one per batch is enough.
public java.util.List<Map<String, Object>> syncQuickReplies(Org tenant, java.util.List<Map<String, Object>> items) {
  SupportSession admin = staff(tenant, "quick-reply-sync", "Catalogue sync", true, null, null);
  return http.put().uri("/v1/quick-replies/external")
      .header("Authorization", "Bearer " + admin.token())
      .contentType(MediaType.APPLICATION_JSON)
      .body(Map.of("items", items))                    // up to 100; all or none
      .retrieve()
      .body(new org.springframework.core.ParameterizedTypeReference<>() {});
}

// One item per reply, keyed by your own ID. Sending the same items again changes nothing.
Map<String, Object> item = Map.of(
    "external_key", "sku-1001/shipping",               // your key, up to 128 of A-Z a-z 0-9 . _ : / -
    "title", "Shipping time",                          // up to 80
    "shortcut", "ship",                                // optional: lowercase, digits, hyphens
    "texts", Map.of(                                   // at least one language, up to 2,000 each
        "zh-CN", "{customer_name}您好，{product_title} 2 天内发货。",
        "en-US", "Hi {customer_name}, {product_title} ships within 2 days."),
    "item_id", "sku-1001",                             // or "queue": "After-sales", or neither for everyone
    "variant_id", "sku-1001-black");                   // optional, only with item_id

// Removing replies: POST /v1/quick-replies/external/deletions {"external_keys": ["sku-1001/shipping"]}` };

export const sendCard: Sample = { lang: "ts", code: `// Your own interface: offer the item, then send it when the customer agrees.
await client.sendCard(conversation.id, {
  template: "product",
  id: "sku-1001",
  title: "Desk lamp",                                  // required, up to 120 characters
  price: "RM 59.00",                                   // display text
  image: "https://cdn.shop.example.com/1001.jpg",      // https only
  url: "https://shop.example.com/p/1001",              // https only
  fields: [{ label: "Colour", value: "Black" }],       // up to 4
}, requestKey);                                        // reuse the key on retry` };

export const catalogEnv: Sample = { lang: "sh", code: `# IM side: the base URL of your catalog API. IM calls {base}/products and {base}/products/{id}.
IM_PLATFORM_CATALOG_URL=https://platform.example.com/im-catalog
# Required with it: encrypts IM's own signing key in MySQL (32 random bytes in base64, the same on every replica).
IM_SETTINGS_KEY=<openssl rand -base64 32>` };

export const catalogToken: Sample = { lang: "json", code: `// Header
{"alg": "EdDSA", "typ": "JWT", "kid": "<RFC 7638 thumbprint of IM's key>"}
// Claims
{
  "iss": "7link-im",
  "aud": "https://platform.example.com",     // the origin of IM_PLATFORM_CATALOG_URL
  "iat": 1797000000,
  "exp": 1797000060,                          // 60 seconds later
  "jti": "2bqK1bYk9iWJc6o3m1f0Lw",            // unique per call
  "tenant": "shop-7",                         // the organization ID your assertions use
  "sub": "1907263512736112640",               // the IM actor ID of the agent or requester
  "role": "agent"                             // agent | requester
}` };

export const catalogProduct: Sample = { lang: "json", code: `// GET {base}/products/lamp-1001        Accept-Language: zh-CN
{
  "id": "lamp-1001",                                    // up to 128 characters
  "title": "Desk lamp",                                 // up to 120
  "image": "https://cdn.platform.example.com/1001.jpg", // https, optional
  "url": "https://platform.example.com/p/1001",         // https, optional
  "price": "RM 59.00",                                  // display text up to 32, optional
  "options": [                                          // up to 3
    {"name": "Colour", "values": ["Black", "White"]},   // name up to 32, values up to 120 each
    {"name": "Size", "values": ["S", "M"]}
  ],
  "variants": [                                         // up to 100
    {"id": "lamp-1001-black-s", "options": {"Colour": "Black", "Size": "S"}, "available": true},
    {"id": "lamp-1001-white-s", "title": "White, small", "options": {"Colour": "White", "Size": "S"},
     "price": "RM 49.00", "image": "https://cdn.platform.example.com/1001-white.jpg", "available": false}
  ]
}
// GET {base}/products?q=lamp&limit=20&cursor=…  →  {"items": [ …products… ], "next_cursor": "…"}` };

export const catalogDependency: Sample = { lang: "xml", code: `<!-- Spring Security's resource server brings Nimbus JOSE + JWT; Tink adds Ed25519 (EdDSA) signatures. -->
<dependency>
  <groupId>org.springframework.boot</groupId>
  <artifactId>spring-boot-starter-oauth2-resource-server</artifactId>
</dependency>
<dependency>
  <groupId>com.google.crypto.tink</groupId>
  <artifactId>tink</artifactId>
  <version>1.15.0</version>
</dependency>` };

export const catalogSecurity: Sample = { lang: "java", code: `package com.example.support;

import com.nimbusds.jose.JWSAlgorithm;
import com.nimbusds.jose.jwk.source.JWKSource;
import com.nimbusds.jose.jwk.source.JWKSourceBuilder;
import com.nimbusds.jose.proc.JWSVerificationKeySelector;
import com.nimbusds.jose.proc.SecurityContext;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.proc.DefaultJWTClaimsVerifier;
import com.nimbusds.jwt.proc.DefaultJWTProcessor;
import java.net.URL;
import java.util.Set;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.oauth2.jwt.NimbusJwtDecoder;
import org.springframework.security.web.SecurityFilterChain;

// Accepts only requests IM signed: EdDSA with a key from IM's JWKS, issuer 7link-im,
// audience = your origin, and an unexpired exp.
@Configuration
public class CatalogSecurity {
  @Bean
  @Order(1)
  SecurityFilterChain imCatalog(HttpSecurity http, SupportProperties support) throws Exception {
    JWKSource<SecurityContext> keys = JWKSourceBuilder
        .create(new URL(support.baseUrl() + "/v1/platform/jwks.json"))   // cached; refetched for an unknown kid
        .build();
    DefaultJWTProcessor<SecurityContext> processor = new DefaultJWTProcessor<>();
    processor.setJWSKeySelector(new JWSVerificationKeySelector<>(JWSAlgorithm.EdDSA, keys));
    processor.setJWTClaimsSetVerifier(new DefaultJWTClaimsVerifier<>(
        "https://platform.example.com",                                   // aud: the origin of IM_PLATFORM_CATALOG_URL
        new JWTClaimsSet.Builder().issuer("7link-im").build(),
        Set.of("iat", "exp", "jti", "tenant", "sub", "role")));
    return http.securityMatcher("/im-catalog/**")
        .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
        .oauth2ResourceServer(server -> server.jwt(jwt -> jwt.decoder(new NimbusJwtDecoder(processor))))
        .build();
  }
}` };

export const catalogController: Sample = { lang: "java", code: `package com.example.support;

import com.fasterxml.jackson.annotation.JsonInclude;
import com.fasterxml.jackson.annotation.JsonProperty;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/im-catalog")
public class CatalogController {
  @JsonInclude(JsonInclude.Include.NON_NULL)
  public record Product(String id, String title, String image, String url, String price,
                        List<Option> options, List<Variant> variants) {}
  public record Option(String name, List<String> values) {}
  @JsonInclude(JsonInclude.Include.NON_NULL)
  public record Variant(String id, String title, Map<String, String> options, String price,
                        String image, String url, boolean available) {}
  @JsonInclude(JsonInclude.Include.NON_NULL)
  public record Page(List<Product> items, @JsonProperty("next_cursor") String nextCursor) {}

  private final ProductCatalog catalog;   // your own product service

  public CatalogController(ProductCatalog catalog) { this.catalog = catalog; }

  // Agents search; IM never sends requesters here.
  @GetMapping("/products")
  public Page search(@AuthenticationPrincipal Jwt jwt, @RequestParam(defaultValue = "") String q,
                     @RequestParam(required = false) String cursor, @RequestParam(defaultValue = "20") int limit,
                     Locale locale) {                                  // from Accept-Language
    if (!"agent".equals(jwt.getClaimAsString("role"))) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
    return catalog.search(shop(jwt), q, cursor, Math.min(limit, 50), locale);
  }

  // Agents, and requesters for the product of their own conversation (IM checks that).
  @GetMapping("/products/{id}")
  public ResponseEntity<Product> product(@AuthenticationPrincipal Jwt jwt, @PathVariable String id, Locale locale) {
    return catalog.find(shop(jwt), id, locale)                         // only this shop's products
        .map(ResponseEntity::ok)
        .orElse(ResponseEntity.notFound().build());                    // IM answers 404 too
  }

  // tenant is the organization ID your assertions use, such as the shop.
  private static String shop(Jwt jwt) { return jwt.getClaimAsString("tenant"); }
}` };

export const catalogSdk: Sample = { lang: "ts", code: `// Agent: search, then send the chosen variant. The server builds the card from your catalog.
if ((await client.capabilities()).catalog) {
  const page = await client.catalogProducts({ q: "lamp", limit: 20 });
  const product = page.items[0];
  const variant = product.variants.find((v) => v.options.Colour === "White" && v.options.Size === "S");
  await client.sendCatalogCard(conversation.id, product.id, variant?.id, requestKey);  // 400 variant_required without one
}

// Customer: send the page's variant when the selection is complete; otherwise ask them to choose first.
const product = await client.catalogProduct(item.id, conversation.id);  // only the conversation's own product
let chosen = product.variants.find((v) => v.id === item.variant_id);
if (!chosen && product.variants.length > 0) chosen = await askCustomerToChoose(product);  // your variant picker
await client.sendCard(conversation.id, {
  template: "product", id: product.id, variant_id: chosen?.id, title: product.title,
  fields: chosen ? product.options.map((o) => ({ label: o.name, value: chosen.options[o.name] })) : [],
}, requestKey);` };
