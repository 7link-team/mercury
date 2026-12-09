# 监控指标

[English](metrics.md)

每个副本在 `IM_METRICS_ADDR` 指定的独立监听地址（例如 `:9464`）的 `/metrics` 上暴露 Prometheus 指标。该地址只在内网：网关不代理它，只有网络内的 Prometheus 能抓取。抓取方请求时返回 OpenMetrics 格式。

示例见 [deploy/monitoring](../deploy/monitoring)：

- `prometheus.yml` 抓取配置；
- `alerts.yml` 告警规则，由 `alerts.test.yml` 通过 `promtool test rules` 测试；
- `dashboard.json` Grafana 看板。

## HTTP

| 指标 | 类型 | 标签 | 含义 |
|---|---|---|---|
| `http_server_requests_total` | counter | `method`、`route`、`status` | 到达 API 路由的所有请求，包括 404、被拒绝的请求、`/docs` 和 `/openapi.*`。 |
| `http_server_request_duration_seconds` | histogram | `method`、`route`、`status` | 请求耗时。 |
| `http_server_response_size_bytes` | histogram | `method`、`route`、`status` | 响应体大小，分桶从 128 字节到 4 MiB。 |
| `im_http_request_duration_seconds` | histogram | `operation`、`status` | 按 OpenAPI operation ID 统计的耗时，只包含 API 操作。 |

标签规则（与 7link-platform 相同）：

- **`route`** 是路由模式，例如 `/v1/conversations/{conversationID}/messages`，而不是原始路径，所以 ID 不会产生新的时间序列。未匹配任何路由的请求记为 `unmatched`。
- **`method`** 是标准 HTTP 方法，其他方法记为 `OTHER`。
- **`status`** 是数字状态码。

## 服务

| 指标 | 类型 | 标签 | 含义 |
|---|---|---|---|
| `im_dependency_up` | gauge | `dependency` | 最近一次探测成功时为 1；`dependency` 为 `mysql`、`redis` 或 `s3`（仅在已配置时出现）。 |
| `im_realtime_outbox_pending` | gauge | — | 共享实时 outbox 中等待的行数。跨副本取 `max`。 |
| `im_realtime_outbox_oldest_seconds` | gauge | — | 最旧 outbox 行的年龄。 |
| `im_realtime_outbox_sample_up` | gauge | — | 最近一次 outbox 采样成功时为 1。 |
| `im_websocket_connections` | gauge | — | 本副本上已认证的实时连接数。 |
| `im_websocket_limited_total` | counter | — | 被实时限制拒绝的握手、连接和命令数。 |
| `im_websocket_disconnects_total` | counter | `code` | 按协议码统计的断开次数。 |
| `im_websocket_tenant_connections` | gauge | `tenant` | 按租户统计的连接数，仅在 `IM_METRICS_TENANT_LABELS=on`（或对应运行时设置）开启时输出。保留连接数最多的 100 个租户，其余合计为 `other`。 |
| `im_archive_conversations_total` | counter | `result`（`archived`、`failed`） | 本副本移入归档的会话数。 |
| `im_archive_backlog` | gauge | — | 超过 `archive.hot_days` 但尚未归档的已关闭会话数，上限 100 000。只有持有归档锁的副本输出该值。 |
| `im_archive_reads_total` | counter | `result`（`hit`、`miss`、`error`） | 按缓存结果统计的归档读取次数。`error` 表示副本缺失或校验失败，请求返回 503。 |
| `im_retention_deleted_total` | counter | `kind`（`conversation`、`object`） | 超过 `archive.retention_months` 后删除的会话数和存储对象数。 |

同时注册了 Go 运行时（`go_*`）、进程（`process_*`）和 MySQL 连接池（`go_sql_*{db_name="mysql"}`）采集器。

## 告警

| 告警 | 条件 | 级别 |
|---|---|---|
| `IMInstanceUnreachable` | 抓取失败持续 1 分钟 | critical |
| `IMDependencyUnavailable` | 依赖探测失败持续 2 分钟 | critical |
| `IMRealtimeOutboxStalled` | 最旧 outbox 行超过 60 秒并持续 2 分钟 | critical |
| `IMRealtimeOutboxSampleFailed` | outbox 采样失败持续 2 分钟 | warning |
| `IMHighAPIErrorRate` | 超过 5% 的 API 请求返回 5xx 并持续 5 分钟，且请求量大于每秒 1 次 | warning |
| `IMArchiveBacklog` | 待归档会话超过 10 000 个并持续 6 小时：对象存储故障或归档速度跟不上 | warning |

业务数字（排队会话、坐席、每分钟消息数、放弃率）不是 Prometheus 指标，它们在运营控制台 `/console.html` 中展示，带趋势和告警。
