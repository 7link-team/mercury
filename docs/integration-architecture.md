# Integration architecture

[简体中文](integration-architecture.zh-CN.md)

This page explains how your backend (any language; the examples use Spring Boot) connects every client to 7link-IM:

- the full request path from each client, through the platform, to IM;
- which parts are public and which are private;
- the deployment architecture;
- security and performance.

The step-by-step code guide is in the help center at `/help.html#spring-boot`, and the API reference at `/docs`.

## Parties

| Party | What it is | Runs where |
|---|---|---|
| End-user clients | Web and H5 pages, the WeChat mini program web view, and Android, iOS and desktop apps of the platform | Public internet |
| Your backend | Your application's server: accounts, organizations, business data | Integrator's private network, behind its own gateway |
| 7link-IM gateway | Nginx: static Web app, `/v1`, `/connection/websocket`, `/docs`, `/openapi.*`, `/readyz` | Behind the public HTTPS ingress |
| 7link-IM replicas | Stateless Go service with embedded Centrifuge, two or more | Private network |
| Data services | MySQL (Alibaba Cloud RDS), Redis Cluster, S3-compatible private bucket (OSS) | Private network |
| External providers | APNs and FCM (push), Agora (voice), mail gateway, GeoIP download sites | Internet, outbound from IM only |
| Staff | Agents, tenant administrators and platform operators in the Web workbench and the operations console | Public internet, signed in to IM |

## Network zones

```mermaid
flowchart LR
  subgraph Internet["Public internet"]
    W["Web / H5 / mini program"]
    M["Android / iOS / desktop apps"]
    S["Agents and admins<br/>(workbench, console)"]
  end
  subgraph Edge["Edge (public HTTPS)"]
    PI["Platform ingress<br/>api.platform.example"]
    II["IM ingress / SLB<br/>support.platform.example"]
  end
  subgraph PlatformNet["Integrator private network"]
    SB["Spring Boot backend"]
    PDB[("Platform DB")]
    SEC[["Secret manager<br/>signing private key"]]
  end
  subgraph IMNet["7link-IM private network"]
    GW["Nginx gateway x2"]
    IM1["IM replica A"]
    IM2["IM replica B"]
    DB[("RDS MySQL<br/>TLS")]
    RD[("Redis Cluster")]
    OSS[("Private bucket")]
    PR["Prometheus<br/>:9464 /metrics"]
  end
  subgraph Providers["External providers"]
    PUSH["APNs / FCM"]
    RTC["Agora"]
    MAIL["Mail gateway"]
  end
  W -- "HTTPS: sign-in, ask for a support session" --> PI
  M -- HTTPS --> PI
  PI --> SB
  SB --- PDB
  SB --- SEC
  SB -- "HTTPS server-to-server<br/>POST platform/sessions<br/>signed assertion" --> II
  W -- "HTTPS /v1 + WSS /connection<br/>Bearer session token" --> II
  M -- "HTTPS /v1 + WSS /connection" --> II
  S -- "HTTPS /v1, /console.html" --> II
  II --> GW
  GW --> IM1
  GW --> IM2
  IM1 & IM2 --> DB
  IM1 & IM2 --> RD
  IM1 & IM2 --> OSS
  PR -. scrape .-> IM1
  PR -. scrape .-> IM2
  IM1 & IM2 -- outbound --> PUSH
  IM1 & IM2 -- outbound --> RTC
  MAIL -- "POST /v1/mail/inbound<br/>X-IM-Mail-Token" --> II
  IM1 & IM2 -- "outbound replies" --> MAIL
```

### What is public and what is private

| Endpoint or service | Exposure | Caller | Credential |
|---|---|---|---|
| `/`, `/index.html`, `/console.html`, `/help.html` (static) | Public | Browsers | None |
| `/v1/*` except the next two rows | Public | Clients and staff | Session token (`Authorization: Bearer`) |
| `/v1/platform/sessions`, `/revocations`, `/tenant-states` | Public route, server-to-server use only | Spring Boot backend | Assertion signed with the platform's private key, checked against `IM_PLATFORM_JWKS_URL` |
| `/v1/tenants/{slug}/requester-sessions` and `/revoke` (earlier path) | Public route, server-to-server use only | Spring Boot backend | Tenant secret; never sent to clients |
| `/v1/tenants/{slug}/guest-sessions` | Public | Anonymous clients | None; 30 requests per minute per source |
| `/v1/mail/inbound/{mailbox}` | Public route; restrict to the gateway's addresses at the ingress | Mail gateway | `X-IM-Mail-Token` |
| `/connection/websocket` | Public, same origin as the page | Clients and staff | Session token; same-origin check |
| `/docs`, `/openapi.json`, `/openapi.yaml` | Public; `IM_API_DOCS=off` removes them | Integrators | None |
| `/readyz` | Public through the gateway, for health checks | Load balancer | None |
| `IM_METRICS_ADDR` `/metrics` | **Private only**; not proxied by the gateway | Prometheus | Network policy |
| Go replica port 8080 | **Private only**; reached through the gateway | Gateway | — |
| MySQL, Redis, bucket | **Private only** | IM replicas | Credentials, TLS for RDS |
| Spring Boot backend | Integrator's choice; IM never calls it | Clients | Platform's own auth |

IM never calls the integrator. All calls go from the platform to IM, so the platform needs no inbound firewall rule for IM.

## End-to-end flows

### Customer asks a shop or the platform from Web or H5

```mermaid
sequenceDiagram
  autonumber
  actor U as Customer (browser)
  participant SB as Spring Boot backend
  participant IM as 7link-IM (gateway → replica)
  participant DB as MySQL
  participant R as Redis
  U->>SB: Sign in (platform session)
  U->>SB: POST /api/support/session {shopId, itemId}
  SB->>SB: Authenticate user, choose tenant (shop or platform), choose queue
  SB->>IM: POST /v1/platform/sessions {assertion}<br/>signed: act requester, tenant {id, name, type, parent},<br/>sub, kind, name, queue, attributes
  IM->>DB: Create missing organizations and queue,<br/>upsert requester identity, issue 1-hour session
  IM-->>SB: {token, actor_id, expires_at, handoff: {code, expires_at}}
  SB-->>U: {handoff code, supportUrl}
  U->>IM: Open supportUrl?item_…#handoff=code
  U->>IM: POST /v1/session/handoffs/redeem {code}<br/>(once, within one minute)
  IM-->>U: {token, expires_at}
  U->>IM: WSS /connection/websocket (token)
  IM->>R: Join presence and user channel
  U->>IM: POST /v1/conversations {subject, request_key, context}
  IM->>DB: Conversation + bot welcome + outbox row (one transaction)
  IM->>R: Publish {"type":"sync"} to the requester's and agents' channels
  R-->>U: sync
  U->>IM: GET /v1/conversations/{id}/messages?after=seq
  Note over U,IM: Realtime carries no message content;<br/>clients always read through the authenticated API.
```

### Mobile app with push

```mermaid
sequenceDiagram
  autonumber
  actor A as App (Android / iOS SDK)
  participant SB as Spring Boot backend
  participant IM as 7link-IM
  participant P as APNs / FCM
  A->>SB: Platform API: get support session
  SB->>IM: POST platform/sessions (signed assertion)
  IM-->>SB: token
  SB-->>A: token
  A->>IM: PUT /v1/devices/{installation_id}/{platform} (push token)
  A->>IM: WSS /connection/websocket
  Note over A,IM: App goes to background, socket closes
  IM->>P: Agent replied → notification: localized "new message" key,<br/>conversation_id and sequence only — no message text
  P-->>A: Notification
  A->>SB: Token expired? get a new session
  A->>IM: GET messages after last seq
```

### Merchant member asks the platform

```mermaid
sequenceDiagram
  autonumber
  actor MM as Merchant member
  participant SB as Spring Boot backend
  participant IM as 7link-IM (platform tenant)
  MM->>SB: Open "Contact platform"
  SB->>SB: Check the member may represent shop-7
  SB->>IM: POST /v1/platform/sessions {assertion}<br/>act requester, tenant: platform, sub: 23, kind: merchant,<br/>org: shop-7, queue: "Merchant support"
  IM-->>SB: token (bound to the merchant queue, created if missing)
  SB-->>MM: token
  MM->>IM: Conversation in the merchant queue
  Note over IM: Agents see kind, shop and display name.<br/>Merchant agents working in IM can also open<br/>their parent organization from the workbench (POST /v1/platform-support/sessions).
```

### Sign-out, suspension and token renewal

```mermaid
sequenceDiagram
  autonumber
  actor U as User
  participant SB as Spring Boot backend
  participant IM as 7link-IM
  U->>SB: Sign out (or the platform suspends the account)
  SB->>IM: POST /v1/platform/revocations {assertion}<br/>act revoke, target requester, sub, org
  IM->>IM: End sessions, outbox disconnect to every replica
  IM-->>U: WebSocket closed
  Note over U,SB: Renewal: before expires_at the client asks SB again;<br/>same organization + subject + org → same requester and history.
```

### Anonymous visitor

A guest calls `POST /v1/tenants/{slug}/guest-sessions` directly from the page, with no platform involvement. It is limited to 30 per minute per source address. With `IM_PLATFORM_JWKS_URL` set, an organization accepts guests only after its admin turns on **Anonymous visitors** in the console; a closed organization answers 404 like an unknown one. A tenant with `require_routed_requesters` refuses guest sessions, so every conversation then goes through the platform.

### Staff

Agents and administrators sign in to IM with `POST /v1/staff/login`. Invitations are single use and expire after 24 hours. Staff accounts are separate from platform accounts. Operators use `/console.html`. Staff signed in by the platform (`act: staff`) open `/#handoff=<code>`, administrators `/console.html#handoff=<code>`, with no IM password.

## Deployment architecture

```mermaid
flowchart TB
  subgraph Region["Alibaba Cloud region (VPC)"]
    SLB["SLB / ingress<br/>HTTPS termination<br/>support.platform.example"]
    subgraph ACK["Container hosts"]
      N1["Nginx gateway"]
      N2["Nginx gateway"]
      G1["IM replica 1"]
      G2["IM replica 2"]
      GN["IM replica N"]
      MIG["migrate job<br/>(before each release)"]
    end
    RDS[("RDS MySQL 8<br/>primary + standby, TLS")]
    REDIS[("Redis Cluster<br/>broker, presence, counters")]
    OSS[("OSS private bucket<br/>attachments")]
    PROM["Prometheus + Grafana<br/>deploy/monitoring"]
  end
  subgraph Platform["Integrator VPC"]
    SBC["Spring Boot cluster"]
  end
  Internet((Clients)) --> SLB
  SBC -- "HTTPS (public route or VPC peering)" --> SLB
  SLB --> N1 & N2
  N1 & N2 --> G1 & G2 & GN
  G1 & G2 & GN --> RDS & REDIS & OSS
  MIG --> RDS
  PROM -. ":9464/metrics" .-> G1 & G2 & GN
```

- **Replicas are stateless.** Any replica serves any request. Realtime fan-out goes through Redis, and cross-replica events go through the MySQL outbox, so replicas can be added or removed freely. Each replica checks readiness against MySQL.
- **Migrations run first.** A pending migration stops replicas from starting.
- **Ingress.** Terminate HTTPS at the ingress, and preserve `Host` and `Origin` for WebSockets. Set `IM_TRUSTED_PROXY_CIDRS` to the gateway range so rate limits see real client addresses.
- **Per-replica state.** Each replica has its own GeoIP directory. Everything else is shared.
- **Spring Boot to IM.** The platform reaches IM over the public HTTPS name, or over VPC peering and a private DNS name for the same gateway. Either way the call carries a signed assertion over TLS; IM fetches the public keys from `IM_PLATFORM_JWKS_URL`, so it must reach the platform's JWKS address.

## Security

| Area | Measure |
|---|---|
| Platform keys | The platform signs each call with its private key (RS256, ES256 or EdDSA); IM holds only the public keys from `IM_PLATFORM_JWKS_URL`, so nothing stored on the IM side can sign. An assertion lives at most 5 minutes, names `aud` `7link-im`, and its `jti` is accepted once. Rotate by publishing the new key next to the old one, switching signing, and removing the old key 5 minutes later; nothing restarts. Deployments that still use `IM_REQUESTER_CONFIG` keep one tenant secret each, as before. |
| Requester identity | IM trusts the platform's choice of tenant, kind, subject and shop, so the platform must authenticate the user and check shop membership first. Attributes are shown to agents as verified, so send only facts the platform knows. |
| Session tokens | Valid for one hour; renew by asking the platform. Revoke on sign-out or suspension, which also disconnects open sockets on every replica. Links carry a one-time `#handoff=` code valid for one minute, never a token (RFC 9700 advises against tokens in URLs). |
| Queue binding | A token bound to `queue_id` cannot create conversations in another queue (403). `require_routed_requesters` forces every conversation through the platform and disables guests. |
| Realtime | Subscriptions are decided by the server from the token. Clients cannot subscribe to other channels. Publications carry only `{"type":"sync"}`, so message content never travels over the broker. The WebSocket requires the same origin as the page. Command rates and connections per user are limited (runtime settings). |
| Tenant isolation | Every query is scoped by `tenant_id`. Agents only see conversations of their tenant and queues; requesters only their own. |
| Rate limits | Guest sessions 30 per minute per source, staff sign-in and invitation acceptance 12 per minute, staff sign-in also per account: 10 per minute from one address, 100 from all addresses. Anonymous visitors per session per minute: 240 reads, 120 writes, 10 new conversations, 10 attachments; per address 600 writes and 30 new conversations. IPv6 counts per /64. Shared by all replicas through MySQL; over a limit returns 429 with `Retry-After`. |
| Transport | HTTPS at the ingress; TLS 1.2+ with certificate verification to a MySQL server on another host by default (`IM_MYSQL_TLS=verify`; private CA via `IM_RDS_CA_FILE`); optional TLS to Redis. |
| Attachments | Private bucket, downloaded through the authenticated API, 10 MiB limit. |
| Push | Notifications carry a localized "new message" key, the conversation ID and the sequence, never message text. The app fetches the message through the API. |
| Privacy | `IM_VISITOR_IP=off` stops recording IP addresses and location. Contacts left in a message are visible only to agents who can see the conversation. |
| Staff | Passwords, single-use invitations, disabling accounts, audited runtime settings with reasons. |
| Operational endpoints | `/metrics` only on the private port; `/docs` public but contains no secrets, and can be turned off. |

## Performance

| Path | Cost | Notes |
|---|---|---|
| Session exchange | One upsert and one session insert | Cache the token in the platform until a few minutes before `expires_at`, rather than exchanging on every page view. |
| Sending a message | One transaction: message row, conversation `last_seq`, outbox row | The idempotency key (`request_key`) makes retries safe. |
| Realtime | Outbox → Redis → sockets on every replica, content-free | Clients then read only the new messages (`after=seq`). |
| Reading a conversation | Primary-key range on `(tenant_id, conversation_id, seq)` | Does not slow down as the table grows. |
| Inbox search | Index-ordered page per branch; message text only in the hot window, under a 3-second budget | 1–2 ms with matches on a year of data; closed conversations move to object storage after 90 days. See [message-storage.md](message-storage.md). |
| Console | Live figures from grouped queries and a once-a-minute sampler | Trends read Redis only. |

Scaling and limits:

- **Scaling out.** Add replicas behind the gateway; connections spread across them. Redis Cluster carries broker and presence load. MySQL carries all writes, so size RDS by message writes per second and scale it vertically or with read-only instances for reports.
- **Limits that protect the service.** Per-user connections, command rate and burst (runtime settings), body size limits on every operation (2 KiB for session exchange, 10 MiB for attachments), and rate limits on public entry points.
- **Platform side.** Use connection pooling in `RestClient`, timeouts of 2 seconds to connect and 5 seconds to read, and retry only 429 and 5xx with exponential backoff, at most 3 times.
- **Capacity numbers.** These must come from measurement, not this page. `web/test/cluster.mjs` with `IM_TEST_CLUSTER_LOAD=1` drives messages across two replicas and reports latencies. Run it against a staging stack sized like production before launch.

## Failure behaviour

| Failure | Effect | Recovery |
|---|---|---|
| One IM replica down | The gateway retries the next replica; that replica's sockets reconnect to others | Automatic |
| Redis down | No realtime, presence or console trends; HTTP API keeps working, and clients poll | Restore Redis; sockets reconnect |
| MySQL down | `/readyz` fails, the API returns 503 | RDS failover |
| Spring Boot down | No new sessions; existing tokens work until they expire | Restore the platform |
| Wrong key, clock or replayed assertion | 401 on session exchange | Check the key ID and clock; alert on 401 |
| JWKS address unreachable | Cached keys keep working; with none cached, 503 | Restore the platform's JWKS endpoint |
