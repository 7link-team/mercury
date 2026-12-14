# Deployment and verification

[简体中文](deployment.zh-CN.md) · [README](../README.md)

## Images

The public image `ghcr.io/7link-team/mercury-server:<version>` supports Linux amd64 and arm64. It includes the HTTP API, WebSocket endpoint, migrations, background jobs and built-in Web pages. Use the exact version tag listed in [GitHub Releases](https://github.com/7link-team/mercury/releases). Set `IM_WEB=off` on the server to disable the built-in pages.

## Production layout

```
Users → HTTPS ingress → Nginx → im-a and im-b (mercury-server) → shared MySQL, Redis and optional S3
```

Production uses Alibaba Cloud ApsaraDB RDS for MySQL and a self-managed Redis Cluster.

## Deploy with Compose

1. Extract `mercury-compose.tar.gz` from the selected release. Compose uses stock `nginx:1.28-alpine` with the included `deploy/nginx.conf` mounted.
2. Write `deploy/im.env`:

   ~~~dotenv
   IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
   IM_REDIS_URL=redis+cluster://redis-a.example:6379?addr=redis-b.example:6379&addr=redis-c.example:6379
   IM_REDIS_PREFIX=mercury-production
   ~~~

3. Start the service. Enter the selected release tag when prompted.

   ~~~sh
   printf "%s " "Release tag:"
   read -r IM_RELEASE
   export IM_SERVER_IMAGE="ghcr.io/7link-team/mercury-server:${IM_RELEASE:?}"
   docker compose -f deploy/compose.yml pull
   docker compose -f deploy/compose.yml up --no-build -d --wait
   curl --fail http://127.0.0.1:18080/readyz
   ~~~

   The service migrates the database at start-up. To migrate separately, set `IM_AUTO_MIGRATE=off`, then run `docker compose -f deploy/compose.yml --profile tools run --rm --pull never migrate` after pulling the image and before starting the services.

To build from source, skip setting the image variable and running `pull`, then use `--build` in place of `--no-build`. To upgrade from a two-image deployment, use the new Compose and Nginx configuration and replace the old image variables with `IM_SERVER_IMAGE`.

### Checklist

| Topic | What to do |
|---|---|
| Redis prefix | Same prefix on all replicas of an environment, different per environment (default `7link-im`). |
| Redis network | Each replica must reach the addresses the Redis nodes announce. Repeat `addr` for more seed nodes. Add `tls_enabled=true` when the cluster requires TLS. |
| Public HTTPS | Compose binds Nginx to the host's loopback. Terminate HTTPS at the ingress and forward `/v1` and `/connection` on the same origin, keeping `Host` and `Origin` for WebSockets. |
| Client addresses | Set `IM_TRUSTED_PROXY_CIDRS` to the proxy ranges, or rate limits count every request as coming from the proxy. |
| Health | `/livez` and `/readyz` on the API port; `/readyz` returns 503 when MySQL is down. |
| MySQL TLS | `IM_MYSQL_TLS` defaults to `verify`: a MySQL server on another host is reached over TLS with a verified certificate, and a DSN with `tls=false` or `tls=preferred` to a remote host is refused. Loopback and Unix sockets are exempt. `IM_MYSQL_TLS=off` allows clear text; use it only inside a trusted private network. |
| Database accounts | Set `IM_MIGRATE_DSN` to an account that may change the schema; the serving account in `IM_MYSQL_DSN` then needs only data rights. Without it, migrations use `IM_MYSQL_DSN`. |
| Retention | Closed conversations are deleted after `IM_ARCHIVE_RETENTION_MONTHS` (default 24) and visitor IP addresses cleared after `IM_ARCHIVE_CLIENT_IP_DAYS` (default 90), with or without object storage. Notification records are deleted after `IM_NOTIFY_RECORD_DAYS` (platform sends, default 30) and `IM_NOTIFY_IM_RECORD_DAYS` (message and call push, default 7), the notification audit trail after `IM_NOTIFY_AUDIT_DAYS` (default 180), in-app inbox items after `IM_NOTIFY_INBOX_DAYS` (default 90) and daily notification usage after `IM_NOTIFY_USAGE_DAYS` (default 400). `0` keeps them. |
| Notifications | Providers need `IM_MYSQL_DSN`. Operators configure push apps (APNs `.p8` and FCM JSON uploaded), SMS providers and routes, the email gateway and WhatsApp in the console under Integrations, test them and save with a reason; every replica applies a change within 5 seconds without a restart. Saving needs `IM_SETTINGS_KEY` (32 bytes, base64, the same on every replica), which seals the secrets; without it the page is read-only. `IM_PUSH_CONFIG` is optional: it holds the push apps and the optional `sms` (Aliyun and OneWaySMS providers routed by dialing prefix), `email` (HTTP mail gateway, separate from `IM_MAIL_CONFIG`) and `whatsapp` (Cloud API) sections as the starting value of each provider; a console value overrides an item and Reset returns to the file's. An invalid section stops start-up. `IM_CONSOLE_LOCK` (such as `push,sms`) keeps the listed kinds in the environment and read-only in the console ([provider-config.md](provider-config.md)). Replicas must reach the providers, and the providers must reach `/v1/notification-callbacks/…` on the public origin for delivery reports: copy each SMS provider's and the email gateway's report URL from Integrations (its key is generated on the first save; Rotate key replaces it and the old URL stops working); the other URLs are in [notifications.md](notifications.md#messaging-channels) and the help center. `IM_NOTIFY_ADDRESS_HOURLY` (default 10, 1–1000) caps SMS, email or WhatsApp messages per address and hour. |
| Anonymous visitors | With `IM_PLATFORM_JWKS_URL` set, each organization refuses anonymous chat until its administrator turns it on under Queue settings → Anonymous visitors in the console. Customers signed in through the platform are unaffected. |
| Product catalog | Set `IM_PLATFORM_CATALOG_URL` to the base URL of the platform's catalog API (HTTPS; plain HTTP only for a loopback host; no credentials, query or fragment) to let agents search products and send catalog cards. It needs `IM_MYSQL_DSN` and `IM_SETTINGS_KEY`, which encrypts IM's own signing key; the same key must be on every replica, and changing it makes the stored signing key unreadable (catalog calls answer 503 until the row in `platform_signing_keys` is deleted and a new key is created). The platform verifies IM's calls with the keys at `GET /v1/platform/jwks.json`. Replicas must reach the catalog host; calls time out after 3 seconds. Unset, the feature is off. Contract: help center, Business backend integration → Product catalog. |
| Hardening | The gateway sends security headers (Content-Security-Policy, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`) and hides its version (`server_tokens off`). Containers run read-only with all capabilities dropped and `no-new-privileges`. |

### RDS with a private CA

- Set `IM_RDS_CA_FILE` to the PEM on the host and add `-f deploy/compose.rds-tls.yml` after `-f deploy/compose.yml` in every command. The CA is mounted read-only into the migration container and both replicas.
- Use the hostname from the certificate in the DSN.
- Outside Docker, set `IM_MYSQL_TLS_CA_FILE` to a path the process can read.
- With a CA configured, connections require TLS 1.2 or later, verify chain and hostname, and never fall back to plain text.

## Monitoring

- Set `IM_METRICS_ADDR` (for example `127.0.0.1:9095`) for a separate Prometheus listener; keep it on the private network and list every replica as a target. Metrics: [metrics.md](metrics.md).
- `deploy/monitoring/prometheus.yml` is the scrape template; import `deploy/monitoring/dashboard.json` into Grafana (requests and latency, 5xx share per route, WebSockets, dependencies, delivery backlog).
- The S3 probe needs `HeadBucket` permission.
- Check the config and alert rules with `promtool check config deploy/monitoring/prometheus.yml` and `promtool test rules deploy/monitoring/alerts.test.yml`. Alerts cover instance down, dependency failure, delivery backlog, failed backlog sampling and high API error rate.

## Upgrades

- Take a MySQL backup before upgrading. To roll back, restore that backup before starting the previous version.
- Migrations wait at most 5 seconds for a table lock and retry after 2 seconds, up to 30 times. A schema change waiting for a lock holds up every other query on that table, so the short wait keeps traffic moving while an old transaction is still open. If the table stays locked for all attempts (about three and a half minutes), the migration stops with an error that names the lock wait: end the long-running transaction (see `SHOW PROCESSLIST` or `information_schema.innodb_trx`) and start again. A statement inside a migration's transaction that times out on a row lock is not retried and fails with the same advice.

## Verify a build

~~~sh
go vet ./...
go test -count=1 -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go build ./...
npm run test:sdk --prefix web
bash deploy/test-compose.sh
~~~

Linux CI also runs `-race` and the coverage gates; `-race` locally needs a cgo toolchain. Use a dedicated MySQL and Redis for every test below.

| Test | Command | Settings |
|---|---|---|
| Go integration | `go test -count=1 ./...` | `IM_TEST_MYSQL_DSN`, `IM_TEST_REDIS_URL`. The MySQL user must also create and drop `im_setup_*` databases. |
| Two replicas | `npm --prefix web run test:cluster` | `IM_TEST_BINARY`, `IM_TEST_MYSQL_DSN`, `IM_TEST_REDIS_URL` |
| … with load | same | `IM_TEST_CLUSTER_LOAD=1`, `IM_TEST_LOAD_ROOMS` 1–24 (default 8, 100 messages each) |
| … Redis restart | same | `IM_TEST_REDIS_SERVER` and a free local `IM_TEST_REDIS_URL` |
| … Redis failover | same | cluster URL and `IM_TEST_REDIS_FAILOVER_PORT` (a replica port) |
| … through Nginx | same | `IM_TEST_NGINX` (Nginx 1.28 or compatible) |
| … attachments | same | `IM_TEST_S3_*` |
| Containers | `bash deploy/test-compose.sh` | Linux with Docker Compose, curl, jq |
| MySQL TLS | `bash deploy/test-mysql-tls.sh` | Linux with Docker and OpenSSL; or `IM_TEST_MYSQL_TLS_DSN`, `IM_TEST_MYSQL_TLS_CA_FILE`, `IM_TEST_MYSQL_UNRELATED_CA_FILE`, `IM_TEST_MYSQL_TLS_MISMATCH_DSN` |
| End to end in a browser | `npm --prefix desktop run test:e2e` | `IM_TEST_BINARY`, `IM_TEST_MYSQL_DSN`, `IM_TEST_REDIS_URL`, `IM_TEST_BROWSER` |

The two-replica test starts a replacement replica, stops one with clients connected, writes to the survivor, reconnects and checks catch-up from the last sequence and later notifications.

## Backup and restore drill

Run `node web/test/restore.mjs`.

- Needs `IM_TEST_BINARY` and `IM_TEST_REDIS_URL`. Defaults to `root` on `127.0.0.1:3306`; change with `IM_TEST_MYSQL_PORT`, `IM_TEST_MYSQL_USER`, `MYSQL_PWD`. The account must create and drop databases. Use `IM_TEST_MYSQL_CLI` and `IM_TEST_MYSQLDUMP_CLI` when the clients are not on PATH.
- It seeds conversations, messages and tickets, restores a logical dump into a second database, and checks authorization, sequences, ticket revisions, tenant isolation, idempotent retries and new writes.
- `IM_TEST_S3_ENDPOINT`, `IM_TEST_S3_ACCESS_KEY`, `IM_TEST_S3_SECRET_KEY` (and optional `IM_TEST_S3_REGION`) add attachment restoration; needs curl with `--aws-sigv4`.

In staging, also verify RDS point-in-time recovery, object storage restoration, Redis Cluster failover and readiness before switching traffic, and record the recovery time at production size.

## Releases

- A tag `vMAJOR.MINOR.PATCH` publishes the tested build to [GitHub Releases](https://github.com/7link-team/mercury/releases) and pushes the server image to GHCR. Verify downloads with `SHA256SUMS`.
- Release assets: desktop demos (macOS arm64 and x64, Linux, Windows), Android demo and SDK, iOS simulator demo, Swift SDK, Web demo, npm SDK, Compose files, test reports.
