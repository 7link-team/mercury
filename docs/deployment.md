# Deployment and verification

[简体中文](deployment.zh-CN.md) · [README](../README.md)

## Images

Each release publishes two images to GHCR for Linux amd64 and arm64. They are public; no login is needed.

| Image | Contents | Role |
|---|---|---|
| `ghcr.io/7link-team/mercury-api:<version>` | The Go service `7link-im` | The server: HTTP API, WebSocket, migrations, background jobs. Run two or more replicas. |
| `ghcr.io/7link-team/mercury-gateway:<version>` | Nginx with the built web pages (`/`, `/console.html`, `/help.html`) | Serves the pages and forwards `/v1` and `/connection` to the API replicas. Optional if you have your own ingress and static hosting. |

## Production layout

```
users ─HTTPS─▶ ingress ─▶ gateway (Nginx + pages) ─▶ api replica A ─┐
                                                 └─▶ api replica B ─┼─▶ MySQL (RDS)
                                                                    ├─▶ Redis Cluster
                                                                    └─▶ S3 bucket (optional)
```

Production uses Alibaba Cloud ApsaraDB RDS for MySQL and a self-managed Redis Cluster.

## Deploy with Compose

1. Extract `mercury-compose.tar.gz` from the release (or use `deploy/` in the repository).
2. Write `deploy/im.env`:

   ~~~dotenv
   IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
   IM_REDIS_URL=redis+cluster://redis-a.example:6379?addr=redis-b.example:6379&addr=redis-c.example:6379
   IM_REDIS_PREFIX=mercury-production
   ~~~

3. Start the prebuilt images (same version for both):

   ~~~sh
   export IM_API_IMAGE=ghcr.io/7link-team/mercury-api:v0.2.6
   export IM_GATEWAY_IMAGE=ghcr.io/7link-team/mercury-gateway:v0.2.6
   docker compose -f deploy/compose.yml pull
   docker compose -f deploy/compose.yml up --no-build -d --wait
   curl --fail http://127.0.0.1:18080/readyz
   ~~~

   The service migrates the database at start-up. To migrate in a separate step instead, set `IM_AUTO_MIGRATE=off` and run `docker compose -f deploy/compose.yml --profile tools run --rm --no-build migrate` first.

To build from source, replace `--no-build` with `--build` and skip the image variables.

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
| Retention | Closed conversations are deleted after `IM_ARCHIVE_RETENTION_MONTHS` (default 24) and visitor IP addresses cleared after `IM_ARCHIVE_CLIENT_IP_DAYS` (default 90), with or without object storage. `0` keeps them. |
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
- New installations delete closed conversations after 24 months and clear visitor IP addresses after 90 days. An upgraded database that already holds conversations keeps everything, as before: the upgrade records 0 for both in the console, with an entry in the change history. Deletion cannot be undone, so it starts only when an operator sets a period on the console settings page.
- The queue policy `welcome` text became `replies` with a welcome and a no-agent text per language. An existing welcome is copied to every language. The old column stays until the next release so a rolling upgrade keeps working.
- MySQL on another host now requires verified TLS (see `IM_MYSQL_TLS` above). A deployment that reaches a remote MySQL without TLS, such as Compose with `tcp(mysql:3306)`, fails to start after the upgrade until you configure a CA (`IM_MYSQL_TLS_CA_FILE` or `IM_RDS_CA_FILE`) or set `IM_MYSQL_TLS=off` for a trusted private network.
- With a platform configured (`IM_PLATFORM_JWKS_URL`), anonymous visitors can no longer chat with any existing organization after the upgrade; customers signed in through the platform are unaffected. An organization's administrator opens anonymous chat again under Queue settings → Anonymous visitors in the console.
- Migrations wait at most 5 seconds for a table lock and retry after 2 seconds, up to 30 times. A schema change waiting for a lock holds up every other query on that table, so the short wait keeps traffic moving while an old transaction is still open. If the table stays locked for all attempts (about three and a half minutes), the migration stops with an error that names the lock wait: end the long-running transaction (see `SHOW PROCESSLIST` or `information_schema.innodb_trx`) and start again. A statement inside a migration's transaction that times out on a row lock is not retried and fails with the same advice.
- Migrations 31 to 39 convert IDs to Snowflake IDs. Stop all replicas, run the migrations, then start the new version. Legacy URLs and keys keep working:

| Migration | Converts |
|---|---|
| 31 | knowledge article IDs (legacy article URLs kept per tenant) |
| 32 | attachment IDs (object keys kept) |
| 33 | call IDs and queued call pushes (legacy call URLs and RTC room names kept) |
| 34 | ticket IDs and event references (legacy ticket URLs kept) |
| 35 | queue IDs, routing and SLA references (legacy queue keys accepted) |
| 36 | tenant IDs and references, including pending realtime channels |
| 37 | conversation IDs and references (legacy conversation URLs kept) |
| 38 | actor IDs and pending realtime channels (legacy actor keys accepted) |
| 39 | message and transfer IDs (message sequences stay the cursor) |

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
- `IM_TEST_UPGRADE_BINARY` seeds with a previous version and migrates with `IM_TEST_BINARY`. CI uses `v0.1.0`.

In staging, also verify RDS point-in-time recovery, object storage restoration, Redis Cluster failover and readiness before switching traffic, and record the recovery time at production size.

## Releases

- A tag `vMAJOR.MINOR.PATCH` publishes the tested build to [GitHub Releases](https://github.com/7link-team/mercury/releases) and pushes both images to GHCR. Verify downloads with `SHA256SUMS`.
- Release assets: desktop demos (macOS arm64 and x64, Linux, Windows), Android demo and SDK, iOS simulator demo, Swift SDK, Web demo, npm SDK, Compose files, test reports.
