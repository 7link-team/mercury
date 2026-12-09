# Mercury

[简体中文](README.zh-CN.md)

Mercury is a multi-tenant customer support service for marketplaces and SaaS applications. It provides live chat, agent queues, tickets, SLA tracking, email conversations, mobile notifications, and optional voice calls. The Go service embeds Centrifuge and runs as multiple replicas backed by MySQL and Redis Cluster.

- [Engineering and release standards](docs/engineering.md)
- [RTC configuration](docs/rtc-providers.md)
- [Android SDK and demo](android/README.md)
- [iOS SDK and demo](ios/README.md)
- [Desktop demo and TypeScript SDK](desktop/README.md)

## Run locally

Use Go 1.26 and a dedicated MySQL database. Set `IM_MYSQL_DSN` and run the following commands in separate steps.

~~~sh
go run ./cmd/7link-im migrate
go run ./cmd/7link-im provision demo "Demo Support"
go run ./cmd/7link-im
~~~

The API listens on `127.0.0.1:8080` by default. Set `IM_HTTP_ADDR` to override the address. Fetch the HTTP contract from `GET /openapi.json`. The provisioning command prints an agent token valid for eight hours. Keep it private and send it as an `Authorization: Bearer` header.

Set `IM_REDIS_URL` to enable live updates. Use Node.js 22 to run the Web and H5 demo.

~~~sh
npm ci --prefix web
npm run dev --prefix web
~~~

Open the Vite URL, enter the `demo` tenant as a guest, and sign in with the provisioned agent token in a separate window. To point Vite at another API, set `IM_DEV_TARGET`.

## Accounts and routing

Set `IM_BOOTSTRAP_PASSWORD` to an initial password of at least 12 bytes, then create the first administrator with `go run ./cmd/7link-im bootstrap-admin demo "Demo Support" owner`. Each tenant can bootstrap its administrator once. Staff sign in through `POST /v1/staff/login`. Administrators can issue 24-hour single-use invitations and disable agents. Use `POST /v1/session/logout` to revoke a session.

Administrators manage named queues, memberships, agent capacity, and shifts in the workbench. Named queues restrict claiming and handoffs to members. The default queue is available to enabled agents in the tenant. Automatic assignment selects the oldest eligible conversation for an available agent with remaining capacity. The workbench refreshes agent availability every 15 seconds and the lease expires after 45 seconds. Manual claims and handoffs also enforce capacity.

All replicas share rate limits through MySQL. Set `IM_TRUSTED_PROXY_CIDRS` to the reverse proxy ranges that may supply `X-Forwarded-For`.

## Conversations and tickets

### Platform integration (zero configuration)

Set `IM_PLATFORM_JWKS_URL` to the HTTPS address where the integrating platform publishes its public keys. That is the only integration setting. For each call the platform backend signs a short assertion (a JWT; RS256, ES256 or EdDSA, `aud` `7link-im`, at most 5 minutes, a single-use `jti`) and posts it as `{"assertion": "..."}`:

- `POST /v1/platform/sessions` with `act` `requester` or `staff` returns a session. The `tenant` claim `{id, name, type, parent}` names the organization and its parents to any depth; missing organizations, named queues, requesters and staff accounts are created on first use. Staff need no IM password and open the workbench with `/#staff=<token>`.
- `POST /v1/platform/revocations` ends a requester's or staff member's sessions; `POST /v1/platform/tenant-states` disables or restores an organization and everything under it.

Agents of an organization with a parent can contact it from the workbench. Administrators of a parent see their direct children's statistics in the console, never their conversations. Migrations run at start-up (`IM_AUTO_MIGRATE=off` to turn that off), `IM_AGORA_APP_ID` and `IM_AGORA_APP_CERTIFICATE` enable voice for every tenant, and a standalone install creates its first administrator in the console with the setup code printed in the log. See [docs/zero-config.md](docs/zero-config.md) and the Spring Boot guide at `/help.html#spring-boot`.

### Signed-in requesters with tenant secrets (earlier path)

Set `IM_REQUESTER_CONFIG` to a service-readable JSON file that maps tenant slugs to randomly generated integration secrets of at least 32 characters. Mount the same file on all Go replicas. Run the database migration before deploying the change.

After authenticating the requester and authorizing the destination, the integrating backend calls `POST /v1/tenants/{slug}/requester-sessions` with its tenant-specific secret as the bearer credential. For a customer, send `{"kind":"customer","subject":"account-14"}`. For a merchant member, send `{"kind":"merchant","subject":"member-23","shop":"shop-7"}` after checking the member's right to represent the shop. Use merchant support tenants for customers contacting shops and a platform support tenant for requests handled by platform staff.

Pass `queue_id` when the integrating backend selects a named support queue. Mercury checks that the queue belongs to the target tenant. The resulting session lists that queue and uses it when creating a conversation, even if the client omits `queue_id`. A different queue in the creation request returns HTTP 403. Assign platform customer and merchant inquiries to separate named queues when their staff memberships differ.

Return the response session to the client and keep the integration secret on the backend. Mercury issues a one-hour session token and preserves the requester identity for the same tenant, kind, subject, and shop. Clients use the resulting token with existing conversation and realtime APIs. If the backend omits `queue_id`, the client can select a queue in the tenant. Guest entry remains available for support surfaces that accept anonymous requests.

To require a backend-selected queue for every new chat conversation in a tenant, use an object entry in `IM_REQUESTER_CONFIG`.

~~~json
{
  "platform": {
    "secret": "replace-with-a-random-secret-at-least-32-characters",
    "require_routed_requesters": true
  }
}
~~~

This policy disables guest session issuance and requires `queue_id` when exchanging a requester session. Previously issued unbound sessions can access their existing conversations and need a new, bound session to create another one. Apply the same configuration to every replica.

### Visitor context

Agents see a visitor panel above the messages of a chat conversation (`GET /v1/conversations/{id}/context`, agents who can see the conversation only). The server records the client IP, User-Agent and Accept-Language when the conversation is created. The Web SDK reports the channel (web, h5, desktop, mini program), page URL and title, referrer, locale, time zone, and the item being discussed. Open the Web client with `?tenant=<slug>` to pre-fill the guest tenant and `?item_type=product&item_id=...&item_title=...&item_url=...&item_price=...` to describe the item. The integrating backend can add up to 12 verified `attributes` (label up to 32, value up to 200 characters) to `requester-sessions`; agents see them as verified details. Location comes from every configured GeoIP database: MaxMind GeoLite2, IP2Location LITE, DB-IP Lite, and ip2region. The databases vote on the country by trust per country, and region and city go to the answer more databases agree with. The panel shows how many databases agree, plus the required attributions. Set `IM_GEOIP_DB` to static `.mmdb`, `.bin`, or `.xdb` files. Or set `IM_GEOIP_DIR` and `IM_GEOIP_SOURCES` (for example `ip2region,dbip`, plus `geolite2` with `IM_GEOIP_MAXMIND_ACCOUNT_ID` and `IM_GEOIP_MAXMIND_LICENSE_KEY`, or `ip2location` with `IM_GEOIP_IP2LOCATION_TOKEN`) to download them and keep them current every `IM_GEOIP_UPDATE_INTERVAL` (default 24h) without a release. `IM_GEOIP_URL_<NAME>` points a source at a mirror. Give each replica its own directory. Set `IM_VISITOR_IP=off` to stop recording IP addresses, which also disables location. Migrations 41 and 42 add the context tables. Design: [docs/visitor-context.md](docs/visitor-context.md), [docs/geoip.md](docs/geoip.md).

### Realtime controls

Logout, staff disable, and requester revoke close the affected WebSocket connections on every replica at once. Agents see whether the requester is online and when they were last seen. Admins list the tenant's online users across replicas from the workbench (`GET /v1/realtime/users`). Connections are limited per user (`IM_REALTIME_MAX_USER_CONNECTIONS`, default 20), per connection (`IM_REALTIME_COMMAND_RATE` 10/s and `IM_REALTIME_COMMAND_BURST` 40), and per client address (`IM_REALTIME_HANDSHAKES_PER_MINUTE`, default 60 per replica). `IM_METRICS_TENANT_LABELS=on` adds connections per tenant to the metrics. Migration 43 adds `actors.last_seen_at`. Design: [docs/realtime-controls.md](docs/realtime-controls.md).

The operations console at `/console.html` shows a live dashboard and, for platform operators, a platform overview and runtime settings. Tenant admins see their own tenant: waiting and active conversations per queue, wait and handling times, the last 24 hours, agents with load, online users by role, and messages per second, per minute and per hour (Redis counters). Admins of the tenant named by `IM_OPERATOR_TENANT` are operators: they see any tenant or all tenants, replicas, dependency probes, the outbox and GeoIP feeds, and change realtime limits, visitor IP capture, GeoIP downloads and per-tenant metrics without a restart. Every replica applies a change within 5 seconds, and each change is audited with its reason. Secret settings need `IM_SETTINGS_KEY` (32 bytes, base64). Migration 44 adds the settings tables. Design: [docs/console.md](docs/console.md).

While a requester waits, a labelled bot posts a welcome with the queue position, the number waiting and the estimated wait, and suggests published knowledge-base articles. The requester can leave a message with an email or phone number instead of waiting. A job closes waits whose requester has gone offline, and offers a leave-message after a long wait. Platform defaults are runtime settings (`queue.abandon_minutes`, `queue.message_minutes`, `queue.bot`), and tenant admins override them per queue on the console page "Queue settings". Migration 45 adds the tables. Design: [docs/queue-experience.md](docs/queue-experience.md).

When a member loses access to a shop, the integrating backend stops issuing sessions for that membership and calls `POST /v1/tenants/{slug}/requester-sessions/revoke` with the same tenant credential and the requester's `kind`, `subject`, and `shop` for merchant members. The operation is idempotent. It invalidates every outstanding token for that identity in the tenant. HTTP requests check revocation on each request. Existing WebSockets revalidate at the normal session validation interval.

Pass an optional `display_name` of up to 160 characters to show agents who the requester is. A later exchange without it keeps the stored name. Agents see the requester type, shop, and display name on each chat conversation in `GET /v1/conversations/page`. A guest appears as `guest`. Requesters do not receive this field. `GET /v1/session` returns `queue_id` for a queue-bound session, and the Web demo then offers only that queue.

To let agents of a merchant tenant contact platform support from their workbench, link the merchant tenant in the platform tenant's entry. Each merchant tenant can link to one platform tenant. A routed platform tenant requires `queue_id`.

~~~json
{
  "platform": {
    "secret": "replace-with-a-random-secret-at-least-32-characters",
    "merchant_tenants": { "shop-7": { "shop": "shop-7", "queue_id": "<merchant inquiry queue ID>" } }
  }
}
~~~

`GET /v1/capabilities` reports `platform_support` for agents of a linked tenant. `POST /v1/platform-support/sessions` issues a one-hour platform session for the calling agent as a merchant requester for the linked shop. The display name combines the merchant tenant name and the agent's login. The Web workbench opens the session in a new window through **Contact platform support**. Run the database migration before deploying the change.

Run `npm --prefix desktop run test:b2b2c` to drive these roles end to end in a browser: a customer and the platform, a merchant agent and the platform, and a customer and a merchant. Set `IM_TEST_BINARY`, `IM_TEST_MYSQL_DSN`, `IM_TEST_REDIS_URL`, and `IM_TEST_BROWSER` to a Chrome or Edge executable. Add the `IM_TEST_S3_*` settings to include image previews. The test creates its own tenants.

To try an issued token in the Web, H5, or desktop demo, select **Use a customer session token** on the sign-in screen. In the Android and iOS demos, enter it in **Customer session token**. Embedded clients initialize the TypeScript SDK with `new SupportClient(session.token, mercuryOrigin)`. Android and Swift clients can pass the full session to the SDK's `authenticated` method or validate a token with `resumeRequester`.

| Operation | Endpoint |
|---|---|
| Open a guest session | `POST /v1/tenants/{slug}/guest-sessions` |
| Create a conversation | `POST /v1/conversations` |
| Search or page authorized conversations | `GET /v1/conversations/page` |
| Claim, transfer, or close | `POST /v1/conversations/{id}/{claim,transfer,close}` |
| Send text | `POST /v1/conversations/{id}/messages` |
| Read messages after a sequence | `GET /v1/conversations/{id}/messages?after=0` |
| Update the read cursor | `PUT /v1/conversations/{id}/read` |
| Create or reopen the existing ticket view | `POST /v1/conversations/{id}/ticket` |
| List tickets and their change history | `GET /v1/tickets`, `GET /v1/tickets/{id}/events` |

Reuse the original request key when retrying a conversation or message. MySQL commits conversation changes and the corresponding notifications together. WebSocket clients connect at `/connection/websocket` using their session token and fetch authorized history over HTTP after a sync event or reconnect.

Tickets support assignment, priority, internal notes, revision checks, and resolution history. A resolved ticket can be reopened. Queue policies control first-response and resolution targets, business hours, date exceptions, and automatic escalation. First-response timing includes text, attachments, and voice notes. SLA business hours use an IANA time zone. The workbench also provides queue staffing and support reporting.

## Integrations

- **API reference and help center.** The service publishes the OpenAPI document at `/openapi.json` and `/openapi.yaml`, an interactive reference at `/docs`, and a landing page at `/`. Set `IM_API_DOCS=off` to remove them. `7link-im openapi --out docs/openapi.json [--format json|yaml]` exports the same document without a database, and a test fails when the committed [docs/openapi.json](docs/openapi.json) drifts. The Web help center at `/help.html` covers the visitor, agent, admin and operator workflows and the Spring Boot integration, in three languages. Architecture, security and deployment of a B2B2C integration: [docs/b2b2c-integration.md](docs/b2b2c-integration.md). Design: [docs/api-docs-and-help.md](docs/api-docs-and-help.md).
- **Attachments.** Set `IM_S3_ENDPOINT`, `IM_S3_BUCKET`, `IM_S3_ACCESS_KEY`, and `IM_S3_SECRET_KEY` to use a private S3-compatible bucket. `IM_S3_REGION` and `IM_S3_SESSION_TOKEN` are optional. Uploads accept up to 10 MiB, and the Web demo records voice notes up to 60 seconds. Voice notes accept WebM, Ogg, MP4, MP3, WAV, and AAC recordings. The Web demo previews images and PDF files and plays audio and video according to the file extension. Every attachment remains available for download. Upload with `POST /v1/conversations/{id}/attachments?name=example.pdf&kind=file`, `application/octet-stream`, and an `Idempotency-Key`. Download by message sequence.
- **Message storage.** With a bucket configured, conversations closed more than `IM_ARCHIVE_HOT_DAYS` days ago (default 90) move to one compressed object each under `archive/`, and reads fall back to it transparently. `IM_ARCHIVE_RETENTION_MONTHS` (default 0, keep forever) deletes conversations that long after closing. Both are also runtime settings. The service credentials need read, write and delete on `archive/` as well. See [docs/message-storage.md](docs/message-storage.md).
- **Email.** Set `IM_MAIL_CONFIG` to a JSON mailbox array with `id`, `tenant`, optional `queue_id`, and `token` of at least 32 bytes. A trusted gateway posts messages to `/v1/mail/inbound/{mailbox}` with `X-IM-Mail-Token`. For agent replies, configure the mailbox's `outbound` object with `url`, `token`, and `message_id_domain`. The gateway persists `Idempotency-Key` and preserves the supplied Message-ID. The workbench reports acceptance by the gateway and the gateway handles final delivery and bounces.
- **Mobile notifications.** Set `IM_PUSH_CONFIG` to the shared provider configuration. The APNs object uses `key_file`, `key_id`, `team_id`, `topic`, and `sandbox`. Enable `pushkit` for background calls. The FCM object uses `credentials_file` and `project_id`. Clients register tokens against a signed-in session.
- **Voice calls.** Set `IM_RTC_CONFIG` to enable voice per tenant. Agora is the available media provider. [RTC setup and testing](docs/rtc-providers.md)

## Production deployment

The Compose template runs two replicas of the same Go image behind Nginx. The production dependencies are Alibaba Cloud ApsaraDB RDS for MySQL and a self-managed Redis Cluster. Configure `deploy/im.env` using the actual addresses and credentials.

~~~dotenv
IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
IM_REDIS_URL=redis+cluster://redis-a.example:6379?addr=redis-b.example:6379&addr=redis-c.example:6379
IM_REDIS_PREFIX=mercury-production
~~~

All replicas share a database and Redis key prefix. Use a different prefix per environment. Allow each replica to reach the addresses announced by the Redis nodes. Add `tls_enabled=true` to the Redis URL when the cluster requires TLS.

For RDS with a private CA, set `IM_RDS_CA_FILE` to the host path of the PEM and add `-f deploy/compose.rds-tls.yml` after `-f deploy/compose.yml` in each command. The override mounts the CA read-only in the migration container and both Go replicas. Use the certificate hostname in the DSN. For command-line provisioning outside Docker, set `IM_MYSQL_TLS_CA_FILE` to a path readable by that process. With a CA file configured, the connection requires TLS 1.2 or later and verifies the certificate chain and hostname.

~~~sh
docker compose -f deploy/compose.yml --profile tools run --rm --build migrate
docker compose -f deploy/compose.yml up --build -d --wait
curl --fail http://127.0.0.1:18080/readyz
~~~

The template binds Nginx to the deployment host's loopback interface. Terminate public HTTPS at the upstream ingress and forward `/v1` and `/connection` on the same origin. Preserve `Host` and `Origin` for WebSockets and configure trusted proxy ranges for source-based rate limits.

The service supplies `/livez` and `/readyz`. Optional metrics are exposed on a separate listener configured by `IM_METRICS_ADDR`; keep it on the private network. The metric list is in [docs/metrics.md](docs/metrics.md), and monitoring examples live under [deploy/monitoring](deploy/monitoring).

## Verify a release

~~~sh
go vet ./...
go test -count=1 -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go build ./...
npm run test:sdk --prefix web
bash deploy/test-compose.sh
~~~

Use a dedicated database and Redis instance for integration tests. Set `IM_TEST_MYSQL_DSN`, `IM_TEST_REDIS_URL`, and `IM_TEST_BINARY`, then run `npm --prefix web run test:cluster`. Set `IM_TEST_CLUSTER_LOAD=1` to include concurrent writes, and `IM_TEST_LOAD_ROOMS` to select 1 to 24 concurrent conversations. The test verifies message order and reports HTTP and notification timings. Set `IM_TEST_REDIS_SERVER` for a local Redis restart drill, or point `IM_TEST_REDIS_FAILOVER_PORT` to a replica in an isolated Redis Cluster for a coordinated failover drill. Set `IM_TEST_NGINX` to exercise the reverse proxy.

Run `bash deploy/test-mysql-tls.sh` on a Linux host with Docker and OpenSSL to verify migrations over MySQL TLS and rejection of an unrelated CA and mismatched host. To use your own fixtures, set `IM_TEST_MYSQL_TLS_DSN`, `IM_TEST_MYSQL_TLS_CA_FILE`, and `IM_TEST_MYSQL_UNRELATED_CA_FILE`. Set `IM_TEST_MYSQL_TLS_MISMATCH_DSN` to a reachable address absent from the server certificate. Run `go test -count=1 -v -run '^TestMigrateMySQLWithPrivateCA$' ./internal/storage`.

Run `node web/test/restore.mjs` against a test MySQL instance to rehearse logical backup and recovery. Set `IM_TEST_MYSQL_PORT`, `IM_TEST_MYSQL_USER`, and `MYSQL_PWD` as needed. The test account must create and drop temporary databases. Configure the `IM_TEST_S3_*` settings to verify attachment restoration as well. In staging, verify RDS point-in-time recovery, Redis Cluster failover, and service readiness before switching traffic.

Set `IM_TEST_UPGRADE_BINARY` to a previous Mercury version to create the source database and seed data with that executable. The rehearsal restores the dump into an isolated database and applies migrations using `IM_TEST_BINARY`. CI uses `v0.1.0` as the upgrade baseline.

[GitHub Actions](https://github.com/7link-team/mercury/actions)

## Releases and license

GitHub Actions runs tests and builds the SDKs and demos. A Git tag in the form `vMAJOR.MINOR.PATCH` publishes the tested release to GitHub Releases and pushes the API and gateway images to GHCR for Linux amd64 and arm64. Use the release's `SHA256SUMS` to verify downloads. The iOS demo is a simulator build. [GitHub Releases](https://github.com/7link-team/mercury/releases)

For an upgrade across migrations 31 through 39, take a MySQL backup and stop the Mercury replicas before running the migrations. Migration 31 converts knowledge article IDs and preserves legacy article URLs within their tenant. Migration 32 converts attachment IDs and preserves existing object storage keys. Migration 33 converts call IDs and updates queued call pushes while preserving legacy call URLs and RTC room names. Migration 34 converts ticket IDs and event references while preserving legacy ticket URLs. Migration 35 converts queue IDs, routing and SLA references, and preserves legacy queue keys at the API boundary. Migration 36 converts tenant IDs and their references, including pending realtime channel names. Migration 37 converts conversation IDs and references while preserving legacy conversation URLs. Migration 38 converts actor IDs, rewrites pending realtime channels, and preserves legacy actor keys in API requests. Migration 39 assigns Snowflake IDs to messages and transfer records. Message sequences remain the conversation cursor. Start the upgraded replicas after the migration succeeds. To roll back, restore the pre-upgrade backup before restarting the previous version.

To deploy prebuilt images, extract `mercury-compose.tar.gz`, configure `deploy/im.env`, and select the same version for both images. If GHCR requires credentials, authenticate before pulling.

~~~sh
export IM_API_IMAGE=ghcr.io/7link-team/mercury-api:v0.1.0
export IM_GATEWAY_IMAGE=ghcr.io/7link-team/mercury-gateway:v0.1.0
docker compose -f deploy/compose.yml --profile tools pull
docker compose -f deploy/compose.yml --profile tools run --rm --no-build migrate
docker compose -f deploy/compose.yml up --no-build -d --wait
~~~

Mercury is licensed under PolyForm Noncommercial 1.0.0. Commercial use requires a separate license. [License](LICENSE)
