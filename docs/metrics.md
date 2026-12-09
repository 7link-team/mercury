# Metrics

[简体中文](metrics.zh-CN.md)

Each replica exposes Prometheus metrics on a separate listener set by `IM_METRICS_ADDR` (for example `:9464`) at `/metrics`. The listener is private: the gateway does not proxy it, so only Prometheus inside the network can scrape it. Responses use the OpenMetrics format when the scraper asks for it.

Examples are in [deploy/monitoring](../deploy/monitoring):

- `prometheus.yml` scrape config;
- `alerts.yml` alert rules, tested by `alerts.test.yml` with `promtool test rules`;
- `dashboard.json` Grafana dashboard.

## HTTP

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `http_server_requests_total` | counter | `method`, `route`, `status` | Every request that reaches the API router, including 404s, rejected requests, `/docs` and `/openapi.*`. |
| `http_server_request_duration_seconds` | histogram | `method`, `route`, `status` | Request duration. |
| `http_server_response_size_bytes` | histogram | `method`, `route`, `status` | Response body size, buckets from 128 bytes to 4 MiB. |
| `im_http_request_duration_seconds` | histogram | `operation`, `status` | Duration per OpenAPI operation ID, for API operations only. |

Label rules (the same as 7link-platform):

- **`route`** is the router pattern, such as `/v1/conversations/{conversationID}/messages`, never the raw path, so IDs do not create series. Requests that match no route use `unmatched`.
- **`method`** is a standard HTTP method, or `OTHER`.
- **`status`** is the numeric status code.

## Service

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `im_dependency_up` | gauge | `dependency` | 1 when the last probe succeeded; `dependency` is `mysql`, `redis` or `s3` (each only when configured). |
| `im_realtime_outbox_pending` | gauge | — | Rows waiting in the shared realtime outbox. Use `max` across replicas. |
| `im_realtime_outbox_oldest_seconds` | gauge | — | Age of the oldest outbox row. |
| `im_realtime_outbox_sample_up` | gauge | — | 1 when the last outbox sample succeeded. |
| `im_websocket_connections` | gauge | — | Authenticated realtime connections on this replica. |
| `im_websocket_limited_total` | counter | — | Handshakes, connections and commands refused by realtime limits. |
| `im_websocket_disconnects_total` | counter | `code` | Disconnects by protocol code. |
| `im_websocket_tenant_connections` | gauge | `tenant` | Connections per tenant, only while `IM_METRICS_TENANT_LABELS=on` (or the runtime setting) is enabled. The 100 largest tenants are kept; the rest are summed as `other`. |
| `im_archive_conversations_total` | counter | `result` (`archived`, `failed`) | Conversations this replica moved to the archive. |
| `im_archive_backlog` | gauge | — | Closed conversations past `archive.hot_days` that are not archived yet, capped at 100 000. Only the replica holding the archive lock reports it. |
| `im_archive_reads_total` | counter | `result` (`hit`, `miss`, `error`) | Reads of archived conversations by cache result. `error` means a copy was missing or failed its checksum, and the request returned 503. |
| `im_retention_deleted_total` | counter | `kind` (`conversation`, `object`) | Conversations and stored objects deleted after `archive.retention_months`. |

The Go runtime (`go_*`), process (`process_*`) and MySQL connection pool (`go_sql_*{db_name="mysql"}`) collectors are also registered.

## Alerts

| Alert | Condition | Severity |
|---|---|---|
| `IMInstanceUnreachable` | Scrape fails for 1 minute | critical |
| `IMDependencyUnavailable` | A dependency probe fails for 2 minutes | critical |
| `IMRealtimeOutboxStalled` | Oldest outbox row older than 60 seconds for 2 minutes | critical |
| `IMRealtimeOutboxSampleFailed` | Outbox sampling fails for 2 minutes | warning |
| `IMHighAPIErrorRate` | More than 5% of API requests return 5xx for 5 minutes, with more than 1 request per second | warning |
| `IMArchiveBacklog` | More than 10 000 conversations wait for archiving for 6 hours: object storage is failing or archiving cannot keep up | warning |

Business figures (waiting conversations, agents, messages per minute, abandon rate) are not Prometheus metrics. The operations console shows them, with trends and alarms, at `/console.html`.
