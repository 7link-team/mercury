# Mercury

[简体中文](README.zh-CN.md)

Multi-tenant customer support for marketplaces and SaaS platforms: live chat, queues, tickets with SLA, email, mobile push and voice calls. One Go service (with embedded Centrifuge) runs as several replicas on MySQL and Redis Cluster.

**Zero configuration:** you configure only infrastructure (database, Redis, storage, Agora). Organizations, merchants, staff, queues and sessions are created automatically the first time your platform mentions them.

## Contents

- [Quick start](#quick-start)
- [Connect your platform](#connect-your-platform)
- [Features](#features)
- [Configuration](#configuration)
- [Deployment](#deployment)
- [Clients and SDKs](#clients-and-sdks)
- [Documentation](#documentation)
- [License](#license)

## Quick start

Needs Go 1.26, Node.js 22 and an empty MySQL 8.4 database.

~~~sh
export IM_MYSQL_DSN='user:password@tcp(127.0.0.1:3306)/im'
export IM_REDIS_URL='redis://127.0.0.1:6379'     # optional, enables live updates
go run ./cmd/7link-im                             # migrates the database, then listens on 127.0.0.1:8080

npm ci --prefix web && npm run dev --prefix web   # web pages on the Vite URL
~~~

Then create the first administrator:

1. Open `/console`.
2. Fill in the organization and admin account, and the **setup code** printed in the service log.
3. Sign in to the workbench at `/` and invite agents.

For a throwaway demo instead, `go run ./cmd/7link-im provision demo "Demo Support"` prints an agent token valid for eight hours; enter tenant `demo` as a guest in one window and use the token in another.

## Connect your platform

Set one variable, `IM_PLATFORM_JWKS_URL`, to the HTTPS address where your platform publishes its public keys. Your backend then signs a short-lived JWT for each call:

| Call | Does |
|---|---|
| `POST /v1/platform/sessions` | Opens a session for a customer, merchant member or staff member. Missing organizations (any depth), queues and accounts are created on the spot. Returns a one-time `handoff` code for opening the page. |
| `POST /v1/platform/revocations` | Ends a person's sessions. |
| `POST /v1/platform/tenant-states` | Disables or restores an organization and everything below it. |

- Staff need no IM password: open `/#handoff=<code>` (administrators: `/console#handoff=<code>`). Requesters open `/#handoff=<code>` too. The code works once, within one minute, so no session token appears in a link; SDKs take the token from your backend directly.
- Anonymous visitors are closed in each organization until its admin turns on **Anonymous visitors** in the console.
- Agents of a child organization can contact its parent from the workbench.
- Parent admins see their children's statistics, never their conversations.

Step-by-step guide with Spring Boot code: [docs/zero-config.md](docs/zero-config.md) and `/help/en-US/spring-boot`. Architecture and security: [docs/integration-architecture.md](docs/integration-architecture.md).

## Features

| Area | What you get | Details |
|---|---|---|
| Chat | Guest and signed-in chat, read cursors, search, transfers, attachments, voice notes | [features](docs/features.md#conversations) |
| Routing | Named queues, capacity, automatic assignment, shifts | [features](docs/features.md#queues-and-assignment) |
| Waiting | Bot welcome with position and estimated wait, knowledge-base suggestions, leave a message | [queue-experience](docs/queue-experience.md) |
| Visitor context | Page, item, device and location from up to four GeoIP databases | [visitor-context](docs/visitor-context.md) |
| Tickets and SLA | Assignment, priority, notes, first-response and resolution targets, business hours, escalation | [features](docs/features.md#tickets) |
| Reports and console | Operations report, live dashboard, platform overview, runtime settings with audit | [console](docs/console.md) |
| Channels | Email through a gateway, APNs and FCM push, Agora voice calls | [features](docs/features.md#email) |
| Storage | Closed conversations archived to object storage, kept 24 months by default | [message-storage](docs/message-storage.md) |
| Realtime | Instant disconnect on logout or revoke, presence, connection limits | [realtime-controls](docs/realtime-controls.md) |

## Configuration

Everything has a default except the database. Settings marked *runtime* can also be changed in the console without a restart.

**Required**

| Variable | Purpose |
|---|---|
| `IM_MYSQL_DSN` | MySQL 8.4 connection. A server on another host is reached over TLS with a verified certificate (see `IM_MYSQL_TLS`). |

**Recommended for production**

| Variable | Purpose |
|---|---|
| `IM_REDIS_URL`, `IM_REDIS_PREFIX` | Live updates across replicas (`redis://`, `rediss://`, `redis+cluster://`) |
| `IM_PLATFORM_JWKS_URL` | Platform integration |
| `IM_S3_ENDPOINT`, `IM_S3_BUCKET`, `IM_S3_ACCESS_KEY`, `IM_S3_SECRET_KEY` | Attachments and archive (`IM_S3_REGION`, `IM_S3_SESSION_TOKEN` optional) |
| `IM_AGORA_APP_ID`, `IM_AGORA_APP_CERTIFICATE` | Voice calls for every tenant |
| `IM_TRUSTED_PROXY_CIDRS` | Proxies allowed to send `X-Forwarded-For` |
| `IM_SETTINGS_KEY` | Encrypts secret runtime settings and provider secrets saved in the console (32 bytes, base64) |

**Optional**

| Variable | Default | Purpose |
|---|---|---|
| `IM_HTTP_ADDR` | `127.0.0.1:8080` | Listen address |
| `IM_AUTO_MIGRATE` | `on` | `off` to migrate only with `7link-im migrate` |
| `IM_MIGRATE_DSN` | `IM_MYSQL_DSN` | Account for migrations, so the serving account needs only data rights |
| `IM_MYSQL_TLS` | `verify` | `off` allows clear text to a remote MySQL (only inside a trusted private network); loopback and Unix sockets are exempt. `IM_MYSQL_TLS_CA_FILE` for a private CA |
| `IM_OPERATOR_TENANT` | the setup organization, or the first top-level organization an assertion declares with type `platform` | Tenant whose admins are operators (only one) |
| `IM_ARCHIVE_HOT_DAYS` / `IM_ARCHIVE_RETENTION_MONTHS` | 90 / 24 | Archive and deletion of closed conversations, *runtime* |
| `IM_ARCHIVE_CLIENT_IP_DAYS` | 90 | Clears visitor IP addresses after this many days (0 keeps them), *runtime* |
| `IM_NOTIFY_RECORD_DAYS` / `IM_NOTIFY_IM_RECORD_DAYS` / `IM_NOTIFY_AUDIT_DAYS` | 30 / 7 / 180 | Days before platform notification records, message and call push records, and the notification audit trail are deleted (0 keeps them), *runtime* |
| `IM_NOTIFY_INBOX_DAYS` / `IM_NOTIFY_USAGE_DAYS` | 90 / 400 | Days before in-app inbox items and daily notification usage counts are deleted (0 keeps them), *runtime* |
| `IM_NOTIFY_ADDRESS_HOURLY` | 10 | SMS, email or WhatsApp messages one address may get per hour on each channel (1–1000), *runtime* |
| `IM_GEOIP_DIR`, `IM_GEOIP_SOURCES`, `IM_GEOIP_DB` | none | Visitor location, *runtime* |
| `IM_VISITOR_IP` | `on` | `off` stops recording IP addresses, *runtime* |
| `IM_REALTIME_*` | see [realtime-controls](docs/realtime-controls.md) | Connection limits, *runtime* |
| `IM_METRICS_ADDR` | off | Prometheus listener |
| `IM_API_DOCS` | `on` | `/docs` and `/openapi.json` |
| `IM_MAIL_CONFIG`, `IM_PUSH_CONFIG`, `IM_RTC_CONFIG` | none | Email mailboxes; notification channels: push credentials per app plus optional `sms`, `email` and `whatsapp` sections ([notifications](docs/notifications.md)), the starting value of each provider, which operators may replace in the console; per-tenant RTC |
| `IM_CONSOLE_LOCK` | none | Comma-separated provider kinds kept in the environment and read-only in the console: `push`, `sms` (with its routes), `sms_routes`, `email`, `whatsapp` ([provider configuration](docs/provider-config.md)) |

## Deployment

The public image `ghcr.io/7link-team/mercury-server` supports Linux amd64 and arm64 and includes the API, WebSocket endpoint and built-in pages. Compose uses stock Nginx to proxy traffic to two server replicas.

Extract `mercury-compose.tar.gz` from [GitHub Releases](https://github.com/7link-team/mercury/releases), configure `deploy/im.env` as shown in the deployment guide, and enter that release tag when prompted.

~~~sh
printf "%s " "Release tag:"
read -r IM_RELEASE
export IM_SERVER_IMAGE="ghcr.io/7link-team/mercury-server:${IM_RELEASE:?}"
docker compose -f deploy/compose.yml pull
docker compose -f deploy/compose.yml up --no-build -d --wait
curl --fail http://127.0.0.1:18080/readyz
~~~

**Retention is on by default:** closed conversations older than 24 months are deleted, and that cannot be undone. Set `IM_ARCHIVE_RETENTION_MONTHS=0` to keep everything.

Production checklist, RDS TLS, monitoring, upgrades, tests and backup drills: [docs/deployment.md](docs/deployment.md).

## Clients and SDKs

| Client | Where |
|---|---|
| Web and H5 (visitor, workbench, console, help center) | `web/`, TypeScript SDK in `web/src/sdk.ts` |
| Desktop demo and npm SDK | [desktop/README.md](desktop/README.md) |
| Android SDK and demo | [android/README.md](android/README.md) |
| iOS (Swift) SDK and demo | [ios/README.md](ios/README.md) |

## Documentation

| Topic | Document |
|---|---|
| Every feature in detail | [docs/features.md](docs/features.md) |
| Deployment and verification | [docs/deployment.md](docs/deployment.md) |
| Platform integration | [docs/zero-config.md](docs/zero-config.md), [docs/integration-architecture.md](docs/integration-architecture.md) |
| API reference | `/docs` on a running service, [docs/openapi.json](docs/openapi.json) |
| Engineering and release standards | [docs/engineering.md](docs/engineering.md) |
| Metrics | [docs/metrics.md](docs/metrics.md) |
| Voice providers | [docs/rtc-providers.md](docs/rtc-providers.md) |
| Page addresses (URLs, back and forward, deep links) | [docs/routing.md](docs/routing.md) |

## License

PolyForm Noncommercial 1.0.0. Commercial use requires a separate license. [License](LICENSE) · [Releases](https://github.com/7link-team/mercury/releases)
