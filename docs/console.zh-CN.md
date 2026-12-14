# 运营控制台

[English](console.md)

位于 `/console` 的生产环境网页控制台（视图位于 `/console/*`，地址见 [routing.zh-CN.md](routing.zh-CN.md)），面向两类用户：

- **平台运营**：`IM_OPERATOR_TENANT` 所指租户的管理员；未设置时为初始化表单创建的组织，或断言中第一个声明类型为 `platform` 的顶级组织的管理员。可查看所有租户、服务健康状况和 GeoIP 状态，并在保留审计记录的前提下编辑运行时设置。
- **租户管理员**：查看本租户的实时看板。

按日期范围查询的运营报表仍留在工作台。控制台展示实时状态和滚动 24 小时的数据。

## 范围

- 单个租户的**实时看板**。运营方可选择任意租户或“全部租户”。
  - **会话：**
    - 排队中和进行中的会话数，以及有未结束会话的最繁忙 50 个队列的排队中和进行中数量（空闲队列不列出，队列多达数千个的组织也能快速加载）；
    - 排队会话的最长等待时间和平均等待时间；
    - 进行中会话的平均时长；
    - 最近 24 小时：开启数、关闭数、平均时长、平均首次响应时间、首次响应超时数。
  - **坐席：**
    - 已启用、已连接（实时在线状态）、可接待（路由在线状态）的数量；
    - 负载，即进行中的会话数相对总容量；
    - 最多 200 个坐席的表格，按繁忙程度从高到低排列。
  - **用户：**按角色统计连接数和在线用户数。
  - **消息：**最近 10 秒的每秒速率、60 个点的分钟序列和 24 个点的小时序列。
  - 页面可见时每 5 秒轮询一次。
- **平台总览**（仅运营方）：
  - 所有租户的合计；
  - 最多 100 个租户的表格，按活跃度从高到低排列，可按 slug 筛选；
  - 各副本及其连接数和用户数；
  - 依赖探测；
  - 发件箱的待处理数量和最早记录的时长；
  - 各 GeoIP 数据源的加载状态和最近更新时间。
- **运行时设置**（仅运营方）：
  - 可查看和修改下方目录中的设置。
  - 变更无需重启，5 秒内应用到所有副本。
  - 每次变更都会记录旧值、新值、操作人、时间和原因。
  - 密钥值只写不读。
- **集成配置**（仅运营方）：通知服务商（推送应用、短信及其路由、邮件网关、WhatsApp），密钥只写不读，可测试并有变更记录；见[集成配置](#集成配置)。
- **不包含：**
  - 编辑租户、员工或队列（由工作台负责）；
  - 需要重启的设置（数据库、Redis、S3、监听地址、`IM_OPERATOR_TENANT`、`IM_SETTINGS_KEY`）；
  - 长期指标存储（由 Prometheus 和 Grafana 负责）；
  - 告警规则。

## 角色

| 角色 | 授予方式 | 控制台权限 |
|---|---|---|
| 平台运营 | slug 等于 `IM_OPERATOR_TENANT` 的租户的管理员员工（未设置时，为初始化或第一个 `platform` 断言标记的运营组织） | 所有视图；任意租户；设置和审计 |
| 租户管理员 | 其他任意租户的管理员员工 | 本租户的实时看板 |
| 其他员工和请求方 | — | 拒绝访问（403），页面显示“无权访问” |

`GET /v1/session` 对运营方额外返回 `"operator": true`。`IM_OPERATOR_TENANT` 仅为部署配置，因此控制台用户无法给自己授予运营权限。

## API

所有端点都需要员工 bearer 令牌。时间为 UTC RFC 3339 格式，时长单位为秒。

### `GET /v1/console/live?tenant=<slug>`

- 租户管理员可省略 `tenant`，或传入自己的 slug。
- 运营方可传入任意 slug，或用 `*` 表示所有租户。默认为其所在租户。

```json
{
  "tenant": {"slug": "platform", "name": "Platform Support"},
  "generated_at": "2026-12-09T08:00:00Z",
  "conversations": {
    "waiting": 3, "active": 12, "oldest_wait_seconds": 140, "average_wait_seconds": 61,
    "average_active_seconds": 830,
    "last_24h": {"opened": 240, "closed": 221, "average_duration_seconds": 512,
      "average_first_response_seconds": 38, "first_response_breaches": 4},
    "queues": [{"id": "1", "name": "用户咨询", "waiting": 2, "active": 9}]
  },
  "agents": {
    "enabled": 8, "connected": 6, "accepting": 5, "active_conversations": 12, "capacity": 50,
    "list": [{"id": "9", "login": "agent1", "connected": true, "accepting": true, "active": 4, "capacity": 10}]
  },
  "users": {"connections": 31, "online": 27, "agents": 6, "customers": 15, "merchants": 2, "guests": 4},
  "messages": {
    "per_second": 1.7,
    "per_minute": [{"at": "2026-12-09T07:01:00Z", "count": 95}],
    "per_hour": [{"at": "2026-12-08T09:00:00Z", "count": 4210}]
  }
}
```

- 使用 `*` 时，`tenant` 为 `{"slug": "*", "name": ""}`，队列和坐席列表为空（`[]`），其余数据覆盖所有租户。
- 没有队列的会话计入 `id` 为空的队列行（页面显示“默认队列”）。
- `users` 来自跨副本 survey，没有 Redis 时不返回。其中还有 `replicas`（已响应的副本数）和 `truncated`（在线用户超过 10,000；角色仅按连接数最多的 10,000 个用户统计）。
- 在 `messages` 中，序列按从旧到新排列，没有消息的分钟计为 0。
- `agents.list` 最多 200 个坐席：先按进行中会话数从多到少，再按是否已连接，再按登录名；组织的启用坐席更多时 `agents.truncated` 为 true。计数只读索引，进行中会话按坐席分组，只读取列出坐席的行，因此有数万坐席的组织与只有十个坐席的组织开销相近。没有登录名的空闲坐席（由 `provision` 命令创建）只在忙碌或已连接时列出。
- 上级组织的管理员可以传入直属下级组织的 slug。页面上的组织字段通过 `GET /v1/console/children` 分页搜索下级组织（`q` 匹配以其开头的 slug 和包含它的名称；`cursor`、`limit` 1–100，默认 50；按 slug 顺序返回 `{items, next_cursor}`）。运营方还可以输入任意组织的 slug 来查看。

### `GET /v1/console/overview`（运营方）

```json
{
  "generated_at": "…",
  "totals": {"tenants": 42, "waiting": 9, "active": 80, "connections": 400, "online": 350, "messages_per_second": 6.2},
  "tenants": [{"slug": "shop-7", "name": "Kedai 7", "waiting": 2, "active": 7, "agents_connected": 3, "online": 40, "messages_last_hour": 820}],
  "replicas": [{"name": "im-a", "connections": 210, "users": 180}],
  "dependencies": [{"name": "mysql", "up": true}],
  "outbox": {"pending": 0, "oldest_seconds": 0},
  "geoip": [{"feed": "dbip", "kind": "dbip", "loaded": true, "updated_at": "…", "checked_at": "…"}]
}
```

- survey 失败时 `realtime` 为 false，连接数据此时为 0。
- 宕机的依赖会将 `error` 设为 `timeout` 或 `unavailable`。始终会探测 MySQL。
- `?q=` 按 slug 前缀筛选租户。
- 租户列表先按排队中加进行中的数量排序，再按最近一小时的消息数排序，最多 100 行。候选为最繁忙的 500 个租户（只对进行中会话分组），再按 slug 索引顺序补充空闲租户；不会读取全部租户。

### `GET /v1/console/trends?tenant=<slug>&range=1h|6h|24h`

监控图表的历史数据，租户规则与 `live` 相同。

```json
{
  "range": "1h", "step_seconds": 60,
  "points": [{"at": "…", "sampled": true, "waiting": 3, "active": 12, "online": 240, "agents": 9, "messages": 118}]
}
```

- 每个副本每分钟运行一次采样器，每分钟用一个 Redis 锁（`SET NX`，90 秒）选出一个副本执行。采样器用一条分组查询读取各租户的未结束会话，加上跨副本调查，每分钟写入一个 Redis 哈希：字段为租户 ID 或 `*`，值为 `waiting,active,online,agents`，25 小时后过期。四项都为 0 的租户不写入；`*` 字段总是写入，因此缺少哈希表示该分钟没有采样。
- 每分钟的消息计数改为 25 小时后过期（原为 2 小时），因此 `messages` 覆盖整个时间范围。
- `1h` 返回 60 个 1 分钟点，`6h` 返回 72 个 5 分钟点，`24h` 返回 96 个 15 分钟点，按时间从早到晚。每个区间对已采样分钟取平均（计量值，保留一位小数），消息数求和。区间内没有任何已采样分钟时 `sampled` 为 false，图表显示为断点。
- 页面每 30 秒刷新一次趋势，并把最新的实时读数追加到每条序列末尾，因此图表随 5 秒轮询移动。
- 告警由浏览器根据 `live` 和 `overview` 推导：有排队会话但没有接待中坐席（严重）、最长等待超过 5 分钟（警告）、24 小时内有首次响应超时（警告）、坐席负载达到 90% 以上（警告）、访客放弃占已关闭会话 20% 以上（警告）、有租户访客排队但没有坐席在线（警告，平台总览）、实时不可用或调查不完整（警告）、依赖服务不可用（严重）、发件箱积压超过 60 秒（警告）、GeoIP 数据源未加载（提示）。

### 设置（运营方）

- `GET /v1/console/settings` 为目录中的每个设置返回：
  - `name`、`type`、`group`、`secret`、`value`、`configured`、`source`（`console`、`environment` 或 `default`）、`revision`、`limits`、`env`、`applies` 和 `editable`；
  - `value` 是当前生效的值。密钥则为 `null`，由 `configured` 表示是否已设置。时长为 Go 字符串，如 `"24h0m0s"`。
  - `limits` 可包含 `min` 和 `max`（数字；时长以秒计）、`min_length` 和 `max_length`（字符数）、`values`（列表可选值）以及 `pattern`。
  - `revision` 是该设置最近一次变更的 ID，或 `"0"`。不同副本产生的 ID 并非严格有序，因此“最近”先按 `changed_at` 判定，再按 ID 判定。
- `PUT /v1/console/settings/{name}` 接收 `{"value": …, "revision": "<revision from GET>", "reason": "…"}`。
  - 修订版本过期时返回 409。
  - 值无效或缺少原因时返回 422。名称未知时返回 404。
  - 成功时返回 `{"completed": true}`。
  - 未设置 `IM_SETTINGS_KEY` 时，写入密钥返回 409。
- `DELETE /v1/console/settings/{name}?revision=…&reason=…` 删除控制台值，恢复使用环境变量值或默认值。重置没有控制台值的设置返回 409。
- `GET /v1/console/settings/changes?after=<id>` 列出变更，最新的在前（先按 `changed_at`，再按 ID），每页 50 条。`after` 为上一页的最后一个 ID。每条记录包含 `{id, name, old_value, new_value, reason, changed_at, changed_by, changed_by_login}`。密钥值显示为 `"***"`。

## 设置的应用

每个副本每 5 秒检查一次 `runtime_setting_changes`（行数和最新 ID）。发现变化后，副本读取所有控制台值并覆盖到环境变量配置之上，然后记录日志 `runtime settings applied`，并附上控制台值的名称。

- 实时连接限额会原子地替换 broker 的限额。新连接和下一次握手使用新值；已打开的连接保持其建立时的命令速率。
- `visitor.ip_capture` 对下一个会话切换 IP 采集。
- GeoIP 设置仅在最终配置发生变化时才重启更新器。重启期间继续使用已加载的数据库。没有数据源时，只加载已存储的副本。
- `metrics.tenant_labels` 在每次抓取时读取。
- 已存储的值若不再通过校验，或密钥无法用当前密钥解封，则会被跳过并记为错误日志；该副本对此设置保留其环境变量值。

## 设置目录

| 名称 | 类型 | 限制 | 环境变量 | 生效范围 |
|---|---|---|---|---|
| `realtime.max_user_connections` | 整数 | 1–1000 | `IM_REALTIME_MAX_USER_CONNECTIONS` | 新连接 |
| `realtime.command_rate` | 数字 | 0.1–1000 | `IM_REALTIME_COMMAND_RATE` | 新连接 |
| `realtime.command_burst` | 整数 | 1–10000 | `IM_REALTIME_COMMAND_BURST` | 新连接 |
| `realtime.handshakes_per_minute` | 整数 | 1–100000 | `IM_REALTIME_HANDSHAKES_PER_MINUTE` | 下一次握手 |
| `visitor.ip_capture` | 布尔 | — | `IM_VISITOR_IP` | 新会话 |
| `geoip.sources` | 列表 | `geolite2`, `ip2location`, `dbip`, `ip2region` | `IM_GEOIP_SOURCES` | 更新器重启 |
| `geoip.update_interval` | 时长 | 1h–744h | `IM_GEOIP_UPDATE_INTERVAL` | 更新器重启 |
| `geoip.maxmind_account_id` | 文本 | 1–20 位数字 | `IM_GEOIP_MAXMIND_ACCOUNT_ID` | 更新器重启 |
| `geoip.maxmind_license_key` | 密钥 | 1–64 个字符 | `IM_GEOIP_MAXMIND_LICENSE_KEY` | 更新器重启 |
| `geoip.ip2location_token` | 密钥 | 1–128 个字符 | `IM_GEOIP_IP2LOCATION_TOKEN` | 更新器重启 |
| `geoip.url.geolite2`, `.ip2location`, `.dbip`, `.ip2region_v4`, `.ip2region_v6` | URL | http 或 https，最多 2048 个字符，或为空 | `IM_GEOIP_URL_*` | 更新器重启 |
| `metrics.tenant_labels` | 布尔 | — | `IM_METRICS_TENANT_LABELS` | 下一次抓取 |

- 下载仍需要 `IM_GEOIP_DIR`，因为该目录属于部署配置。
- 密钥使用 AES-256-GCM 封装。密钥来自 `IM_SETTINGS_KEY`（32 字节，base64），设置名称作为附加数据。

## 通知记录

`/console/notifications` 以五个标签页（业务通知、投递、审计、用量、策略（见下文））只读展示通知模块（[notifications.md](notifications.md)）的记录。管理员看自己的组织；运营方用与实时看板相同的选择器选择任意组织或"全部组织"。上级组织管理员看不到下级组织的记录，因为记录涉及具体人员。

| 维度 | 决定 |
|---|---|
| 依据 | `GET /v1/console/notifications`、`/notifications/{id}`、`/notification-deliveries`、`/notification-deliveries/{id}`、`/notification-audit`、`/notification-usage`（`internal/support/notifications.go`、`internal/support/notify_channels.go`、`internal/notify/records.go`、`docs/openapi.json` 的 "Notifications" 标签）。 |
| 范围 | 业务通知（时间、分类、客户端引用、应用、优先级、目标人数、各状态投递数）；投递（时间、来源、渠道、终端提示、路由、状态、原因代码、尝试次数、完成时间；路由为目标序号、回退步骤，短信另有服务商、国际区号和条数，有值时才显示）；审计（时间、来源、对象、键、操作、操作人、客户端 IP、变更前后）。用量：先按渠道和服务商合计，再按 UTC 日期、组织（仅全部组织时）、渠道、服务商和国际区号逐行列出已受理、已送达、失败和短信条数。通知可打开其目标和投递，并链接到按该通知、或该通知中某个人筛选的投递标签页；投递可打开服务商尝试（时间、耗时、结果、HTTP 状态码、原因、副本）。不含：发送、取消或编辑、通知内容、按人员筛选的输入控件（该筛选只来自通知中的链接）、图表和导出。 |
| 发布 | 无：随版本对所有管理员出现。 |
| 流程 | 只读。筛选和打开的记录写在地址中；改筛选新增历史记录，关闭抽屉返回上一级。开始日期晚于结束日期，或用量范围超过 400 天时，页面提示且不加载。通知和人员筛选显示为可移除的标签。 |
| 异常 | 加载中、加载失败（可重试）、空列表（"尚无记录"，筛选后为"没有符合条件的记录"）、抽屉中记录不存在或已过期（404）、加载更多失败时保留已加载的行。过长的键和客户端引用截断，完整内容见提示。 |
| 审计 | 查看不记录。页面展示模块的审计记录。 |
| 删除与保留 | 页面不删除。记录按 `notify.record_days`、`notify.im_record_days`、`notify.audit_days`、`notify.usage_days` 过期。同一设置组还包含 `notify.inbox_days`（应用内收件箱条目，本页不显示）和 `notify.address_hourly`（每个地址每个渠道每小时的条数，不是保留期；超出的投递显示原因 `rate_limited`）。 |
| 权限 | 服务端按会话限定范围：管理员为本组织，运营方可为任意 slug 或 `*`；其他组织返回 404。页面只为运营方发送 `tenant`。 |
| 计算 | `from` 为开始日的本地零点，`to` 为结束日次日的本地零点，时区为页头和日期旁标注的浏览器时区，以 UTC RFC 3339 发送；服务端 `to` 不含。用量改用 UTC 日期，含起止两天：不填日期时为服务端默认的最近 30 天；只填结束日期时发送其前 30 天，只填开始日期时以今天（UTC）为结束日期。用量合计为已加载行按渠道和服务商求和。 |
| 模式 | 每个标签页为列表，详情为只读抽屉。无新建或编辑。 |
| 字段依赖 | 每个标签页只发送自己的筛选：业务通知 `category`；投递 `state`、`channel`、`source`（`im_message`、`im_call`、`business`）、`notification` 和 `actor`（ID）；用量 `channel`；审计 `source`（`platform`、`user`、`console`、`worker`、`migration`）和 `entity`。 |
| 状态操作 | 无。 |
| 校验 | 日期为 `YYYY-MM-DD`；用量范围最多 400 天；分类最多 64 个字符；`notification` 和 `actor` 为最多 19 位的正整数 ID；列表外的选项值会从地址中去掉。 |
| 数据模型 | 无（无表结构变更）。 |
| 时间审计 | 无。 |
| 索引 | 无（使用模块已有索引）。 |
| DDL | 无。 |
| 本地化 | zh-CN、en-US、ms-MY。状态、渠道（`apns`、`pushkit`、`fcm`、`sms`、`email`、`whatsapp`、`inbox`）、来源、对象（含 `template` 和 `suppression`）、类型和优先级有名称；未知值显示原始代码。原因始终显示原始代码。 |
| 配置 | 无。 |
| 状态 | 投递状态 `queued`、`accepted`、`delivered`、`rejected`、`invalid_endpoint`、`expired`、`skipped`、`canceled`；尝试结果另有 `retry`。 |
| 核心流程影响 | 无。 |
| 现有数据影响 | 无。 |
| 外部依赖 | 无。 |
| 兼容性 | 兼容。`whatsapp` 和 `inbox` 渠道筛选需要服务端支持。 |
| 冲突 | 无。 |
| 可测试性 | `test/routes.mjs`（地址和各标签页筛选）、`test/sdk.mjs`（接口），以及基于模拟响应的浏览器验证：点击行打开抽屉、关闭返回、筛选和加载更多发送预期查询。 |
| 验收追溯 | 无 Figma 设计；有 1440、900、390 px 明暗两种主题的截图。 |
| 响应式交付 | 桌面：表格。平板：筛选换行，表格在带标签的滚动容器中。手机：两列筛选，行显示为卡片（用量合计和按日明细也是），抽屉为全屏页。终端只显示最后四个字符，邮箱只显示域名。 |
| 精确性 | 列表按时间倒序，每页 50 条，不轮询；重新打开标签页或修改筛选时重新加载。用量一次请求最多 2000 行，按日期倒序；满 2000 行时页面提示已截断，建议缩小日期范围或选择渠道。 |

### 发送策略

`/console/notifications/policy` 只读展示组织的发送策略（[notifications.md](notifications.md#policies)）：免打扰时段、设备未提供时区时使用的时区、推送、短信、邮件和 WhatsApp 每人每个 UTC 日的营销通知上限、每个组织每个 UTC 日的短信上限，以及每分钟平台发送次数。策略由业务服务器通过 `notify.policy` 断言（`POST /v1/platform/notification-policies`）设置；页面会说明这一点并链接到帮助中心的通知文章。

运营方查看平台自身组织（不带 `tenant`）时，可在 `/console/notifications/policy/edit` 通过 `PUT /v1/console/notification-policy` 编辑平台默认策略（[provider-config.md](provider-config.zh-CN.md) 的 D5）：免打扰开关及开始、结束时间（`HH:MM`，不能相同）、时区（IANA 时区列表、"未设置（UTC）"以及使用浏览器检测时区的按钮）、各渠道营销上限（0–1000）、每日短信和每分钟发送次数（0–10,000,000）；留空表示不限。保存需要填写原因并确认，变更连同原因记入通知审计（`policy` 对象，来源 `console`）。编辑器以接口返回的 `default`（平台默认策略本身）为起点，因此无论该组织是否另有自己的策略都可以编辑。

| 维度 | 决定 |
|---|---|
| 依据 | `GET /v1/console/notification-policy`（`getNotificationPolicy`，`internal/support/notify_channels.go`；`notify.Policy` 的 `PolicyView` `{own, effective, default}`，`internal/notify/policy.go`）。 |
| 范围 | 每个设置项一行，显示生效值和来源：`own` 设置了该字段（营销上限按渠道判断）时为"本组织"，否则为"平台默认"。运营方在自己的组织下编辑平台默认策略（见上文）。不含：编辑各组织的策略、历史（审计标签页的 `policy` 对象可查）。 |
| 发布 | 无。 |
| 流程 | 只读；切换组织时重新加载。没有日期和筛选：地址只保留 `tenant`。 |
| 异常 | 加载中；加载失败（可重试）；没有本组织策略（无 `own`）：提示所有值来自平台默认，并显示表格；404（组织不存在或无权查看）：只显示提示。"全部组织"没有单一策略，服务端也拒绝 `*`，因此页面提示运营方选择一个组织，不发请求。 |
| 审计 | 查看不记录。策略变更由模块审计（`policy` 对象）。 |
| 删除与保留 | 无。 |
| 权限 | 与其他标签页相同：管理员为本组织，运营方可为任意 slug；只有运营方发送 `tenant`。 |
| 计算 | 免打扰时段为本地零点后的分钟数，显示为 `HH:MM–HH:MM`，结束早于开始时标注"（次日）"；`effective` 中缺少的字段显示"不限"（免打扰时段为"无"，时区为"未设置（UTC）"）。 |
| 模式 | 查看；运营方在自己没有策略的组织下可编辑平台默认策略。 |
| 字段依赖 | 生效值来自服务端以本组织覆盖默认的合并结果；页面只比较 `own` 来标注来源。编辑器以生效值为初始值。 |
| 状态操作 | 编辑默认策略：保存 → 确认 → 已保存提示；取消回到查看。400 时显示服务端消息。 |
| 校验 | 编辑器：开启免打扰时开始和结束时间必填且不同；在上述范围内的整数。 |
| 数据模型 | 无。 |
| 时间审计 | 无。 |
| 索引 | 无。 |
| DDL | 无。 |
| 本地化 | zh-CN、en-US、ms-MY，键相同；时区显示 IANA 名称。 |
| 配置 | 策略本身由业务服务器设置；控制台无配置。 |
| 状态 | 每个字段为继承或本组织；两者都没有时为不限。 |
| 核心流程影响 | 无。 |
| 现有数据影响 | 无。 |
| 外部依赖 | 无。 |
| 兼容性 | 需要提供 `getNotificationPolicy` 的服务端；旧服务端返回 404，页面显示不存在提示。 |
| 冲突 | 无。 |
| 可测试性 | `test/routes.mjs`（地址和被去掉的筛选）、`test/sdk.mjs`（接口），以及基于模拟响应的浏览器验证：本组织策略、仅继承、404、失败和"全部组织"。 |
| 验收追溯 | 无 Figma 设计；有 1440、900、390 px 明暗两种主题以及 zh-CN、ms-MY 的截图。 |
| 响应式交付 | 桌面和平板：三列表格。手机：每个设置项一张卡片。 |
| 精确性 | 每次进入或切换组织请求一次；不轮询。 |

## 集成配置

`/console/integrations`（仅运营方）通过上述 API 编辑 [provider-config.md](provider-config.zh-CN.md) C1 阶段的通知服务商。标签页：推送应用（`/console/integrations`）、短信、短信路由、邮件、WhatsApp（`/console/integrations/{sms|routes|email|whatsapp}`）和变更记录（`/console/integrations/changes?kind=`）。单项在抽屉中打开，地址为 `/console/integrations/{tab}/{name}`（`new` 添加推送应用或短信服务商；单例类型只有 `default`），测试在抽屉上方的对话框中打开，地址为 `…/{name}/test`。存储、邮箱和通话（C2–C4）暂不显示。

接口：`GET /v1/console/integrations`、`PUT`/`DELETE /v1/console/integrations/{kind}/{name}`（`{document, revision, reason, disabled}`；删除时 `revision`、`reason` 放在查询参数中）、`POST …/{kind}/{name}/test`、`GET /v1/console/integrations/changes`、`PUT /v1/console/notification-policy`，详见英文版。密钥字段读取为 `{"set": true|false}`；原样回传 `{"set": true}` 保留，`""` 清除，字符串替换。

| 维度 | 决定 |
|---|---|
| 依据 | `listIntegrations`、`putIntegration`、`resetIntegration`、`testIntegration`、`listIntegrationChanges`（`internal/support/integrations.go`、`internal/providers/store.go`）；文档字段和校验见 `internal/notify/{config,providers,messaging}.go`。 |
| 范围 | 包含：按类型列出各项及来源、停用状态和问题；凭原因添加、编辑、停用、启用、重置或删除；用未保存的值测试；变更记录。不含：C2–C4 类型、按组织的账号、`IM_SETTINGS_KEY` 和 `IM_CONSOLE_LOCK`（部署配置）。 |
| 发布 | 无；没有控制台值时行为不变。 |
| 流程 | 单项：不存在 → 已保存（控制台）→ 停用 ↔ 启用 → 重置（回到环境变量）或删除（环境中没有）。保存和重置需要原因和确认。版本过期（409）时重新加载列表、保留输入并提示重新保存；文档被拒绝（422）时在抽屉中显示服务端原因。 |
| 异常 | 加载中；加载失败时显示数据过期提示；没有项（单例类型显示"未配置"和"配置"）；`editable: false`：横幅提示"设置 IM_SETTINGS_KEY"，表单只读，可测试；类型被锁定：横幅指出 `IM_CONSOLE_LOCK`，只读，可测试；`problem: unreadable`：标记并提示重新填写所有密钥；地址中的项不存在：抽屉中显示不存在提示；有短信服务商但无路由：提示短信尚不会发送。 |
| 审计 | 保存、停用、重置和测试由服务端记录；"变更记录"标签页列出项、操作、测试结果、操作人、原因以及密钥显示为 `***` 的文档。 |
| 删除与保留 | 重置和删除会删除控制台值；变更记录保留。 |
| 权限 | 仅运营方（其他管理员不创建该视图；服务端返回 403）。密钥从不返回或显示。 |
| 计算 | 无。 |
| 模式 | 列表（编辑或查看、测试）、新建（推送应用和短信服务商：名称字段）、编辑、查看（只读状态）。测试对话框：推送渠道（`apns`、开启 PushKit 时的 `pushkit`、`fcm`）和设备令牌；手机号、模板代码或名称、变量（`name=value`，逗号分隔），WhatsApp 还有模板语言；邮箱地址和主题；内容；可选原因。 |
| 字段依赖 | 推送：APNs（密钥、密钥 ID、团队 ID、主题、PushKit、沙盒）和 FCM（项目 ID、服务账号）各有开关，至少开启一个。短信：类型 `aliyun`（AccessKey ID 和 Secret、签名）或 `onewaysms`（用户名、密码、发送方 ID、前缀），可选接口地址。路由：前缀 → 已保存且启用的短信服务商，必须有 `*`。邮件：URL、令牌、发件人、Message-ID 域名、公开地址。短信服务商和邮件网关显示送达回执地址，附带复制、粘贴位置说明和“轮换密钥”（需原因和确认；旧地址立即失效）；新建的条目在首次保存后显示地址。WhatsApp：电话号码 ID、访问令牌、应用密钥、验证令牌，可选 API 版本和接口地址。环境中从文件读取密钥的推送应用会显示路径并要求选择该文件，因为控制台文档保存的是密钥内容。 |
| 状态操作 | 密钥显示"已设置"或"未设置"，可"替换"（可选密钥还可"清除"；C1 的密钥都是必填）；回传 `{"set": true}` 保留已存储的值。密钥字段把 `.p8` 或 JSON 文件（最大 64 KB）读入文档但不显示，也可粘贴文本。"启用"开关决定保存为停用还是启用。来源为控制台时提供重置：环境中有该项时为"重置为环境变量的值"，否则为"删除"。 |
| 校验 | 名称 `^[a-z][a-z0-9_-]{0,63}$`，同类型内唯一；密钥最小长度（网关令牌和应用密钥 32，验证令牌 16），不含控制字符；服务账号 JSON 必须可解析；路由前缀为 `*` 或 1–8 位不以 0 开头的数字，不重复，各有服务商，且必须有 `*`；原因 1–200 个字符。服务端会再次检查整体配置。 |
| 数据模型 | 浏览器中无；见 [provider-config.zh-CN.md](provider-config.zh-CN.md)。 |
| 时间审计 | 显示控制台项的 `updated_at`。 |
| 索引 | 无。 |
| DDL | 无。 |
| 本地化 | zh-CN、en-US、ms-MY，键相同；字段名同时显示其 JSON 键。 |
| 配置 | `IM_SETTINGS_KEY` 和 `IM_CONSOLE_LOCK` 决定只读状态。 |
| 状态 | 来源为控制台或环境、"环境中也有"、已停用、无法解密、已锁定、新建。 |
| 核心流程影响 | 保存的项 5 秒内在所有副本生效（服务端）。 |
| 现有数据影响 | 无。 |
| 外部依赖 | 测试会请求真实的服务商。 |
| 兼容性 | 需要提供集成接口的服务端；旧服务端返回 404，页面显示加载失败。 |
| 冲突 | 两名运营同时编辑：版本检查拒绝后保存的一方。 |
| 可测试性 | `test/routes.mjs`（地址、无效名称和标签页）、`test/sdk.mjs`（接口），以及基于模拟响应的截图：每个标签页、编辑器、422 原因、路由错误、确认步骤、测试结果、`editable: false` 和锁定类型。 |
| 验收追溯 | 无 Figma 设计；有 1440、900、390 px 明暗两种主题，以及 zh-CN、ms-MY 1440 和 390 px 的截图。 |
| 响应式交付 | 桌面和平板：每项一行，带"编辑"和"测试"，抽屉宽 560 px。手机：行内容换行、操作按钮占满宽度；抽屉和测试对话框为全屏，操作按钮固定在底部。 |
| 精确性 | 每次进入请求一次；不轮询。 |

## 评审维度

| 维度 | 结论 |
|---|---|
| 依据 | 现有数据：`conversations`（`first_assigned_at`、`first_response_at`、`first_response_due_at`、`closed_at`、`queue_id`、`agent_id`）、`actors.capacity`、`agent_presence`、实时 presence 和 survey、Monitor 探测、发件箱采样，以及 GeoIP 数据源状态文件。消息速率需要新增 Redis 计数器，因为 `messages` 没有时间索引。 |
| 范围 | 见“范围”。 |
| 上线 | 控制台随 Web 客户端一起提供。运营方角色属于初始化表单创建的组织或第一个类型为 `platform` 的顶级组织，除非 `IM_OPERATOR_TENANT` 指定了其他组织。设置初始为空，因此在运营方编辑设置之前行为不变。 |
| 流程 | 每个设置：未设置 → 控制台值（PUT）→ 已变更（PUT）→ 未设置（DELETE）。修订版本过期返回 409，页面会重新加载该设置并保留运营方的输入。输入无效返回 422 及字段提示。 |
| 异常 | 没有 Redis 时，`users` 和消息数据不返回，页面显示“实时功能不可用”。survey 中某副本超时时，该副本被省略，页面显示“部分数据”。依赖探测失败时显示为宕机。轮询失败时保留最后一次数据，并显示“自某时起已过期”的时间。 |
| 审计 | 每次 PUT 和 DELETE 都在同一事务中写入一行 `runtime_setting_changes`：名称、新旧值（密钥已掩码）、原因、时间、操作人 ID 和登录名。记录永不修改。 |
| 删除与保留 | 重置时设置行被物理删除。变更记录永久保留。Redis 消息计数器分别在 2 分钟（每秒）、25 小时（每分钟）和 26 小时（每小时）后过期。每分钟的计量哈希 25 小时后过期。 |
| 访问控制 | 见“角色”。租户管理员在服务端被限制在本租户内；任何其他 `tenant` 参数返回 403。survey 结果按租户前缀过滤。 |
| 计算 | 等待时间 = 当前时间 − `created_at`，针对未分配的未关闭会话。进行时长 = 当前时间 − `first_assigned_at`（为 null 时用 `created_at`），针对已分配的未关闭会话。24 小时时长 = `closed_at` − `created_at`，针对窗口内关闭的会话。首次响应 = `first_response_at` − `created_at`，针对窗口内创建且已被响应的会话。超时指 `first_response_due_at` < （`first_response_at`，否则 `closed_at`，否则当前时间），针对窗口内创建的会话。每秒消息数 = 最近 10 个完整秒的总和 ÷ 10。分钟和小时序列以当前尚未结束的周期结尾。负载 = 已启用坐席的进行中会话数 ÷ 容量。平均值四舍五入到整秒。 |
| 模式 | 看板：仅查看。设置：列表、按行内联编辑（保存和重置，必须填写 1–200 个字符的原因）、查看变更历史。 |
| 字段依赖 | 密钥类设置需要 `IM_SETTINGS_KEY`。GeoIP 设置仅在有 `IM_GEOIP_DIR` 时生效。`visitor.ip_capture` 关闭时，不存储 IP，也不查询位置。 |
| 状态操作 | 保存和重置都需要填写原因，并就地确认。失败时在该行旁显示服务端消息。变更可通过再次变更来撤销，历史记录保留。 |
| 校验 | 同目录所述。原因为 1–200 个字符，不含控制字符。时长使用 Go 语法（`24h`、`90m`）。列表会去重并转为小写。`tenant` 查询参数为 slug 或 `*`。`q` 最多 64 个字符。 |
| 数据模型 | `runtime_settings`：`name VARCHAR(64) ascii PK`、`value JSON NOT NULL`（已封装的密钥为 `{"sealed": "<base64>"}`）、`updated_at DATETIME(6) NOT NULL`、`updated_by BIGINT NOT NULL DEFAULT 0`。`runtime_setting_changes`：`id BIGINT PK`、`name VARCHAR(64) ascii NOT NULL`、`old_value JSON NULL`、`new_value JSON NULL`、`reason VARCHAR(200) NOT NULL`、`changed_at DATETIME(6) NOT NULL`、`changed_by BIGINT NOT NULL DEFAULT 0`、`changed_by_login VARCHAR(64) NOT NULL DEFAULT ''`。 |
| 时间审计 | `updated_at`/`updated_by` 和 `changed_at`/`changed_by`。 |
| 索引 | `runtime_setting_changes (name, changed_at, id)` 用于修订版本检查和单个设置的历史。主键服务于分页列表。未关闭会话和 24 小时关闭数据使用新索引 `conversations (tenant_id, closed_at)`；24 小时开启数据使用现有的 `conversation_report (tenant_id, created_at, queue_id)`。 |
| DDL | 基线架构（`00001_schema.sql`）包含这两张表和 `closed_at` 索引。 |
| 本地化 | 控制台的所有文案提供 zh-CN、en-US 和 ms-MY。数字和时间按查看者的语言使用 `Intl` 格式化。时间显示浏览器时区，并在页头标明时区名称。 |
| 配置 | `IM_OPERATOR_TENANT`（slug）、`IM_SETTINGS_KEY`（base64 编码的 32 字节），以及上方目录中的设置。 |
| 状态 | 加载骨架屏、租户为空（“暂无会话”）、无权访问、实时功能不可用、survey 部分数据、数据已过期，以及未配置密钥的设置。 |
| 对核心流程的影响 | 创建消息时，还会在提交后于后台以 2 秒超时递增 Redis 计数器；失败仅记录 debug 级别日志，绝不导致消息失败。重放的请求（相同请求键）不计数。实时连接限额和 GeoIP 可在运行时重新配置。 |
| 对现有数据的影响 | 基线架构（`00001_schema.sql`）包含表和索引。部署后消息速率从零开始。 |
| 外部依赖 | MySQL 和 Redis（已有）。 |
| 兼容性 | 兼容。环境变量仍可作为回退值使用。 |
| 冲突 | 两名运营方同时编辑同一设置：修订版本检查会拒绝后一次保存。控制台值会覆盖环境变量值，页面显示来源，使这一点可见。 |
| 可测试性 | Go：角色检查、基于预置会话和坐席的实时数据、消息计数器、总览、设置校验、封装、修订版本、审计、重载回调，以及通过 Redis 在两个副本间传播。Web：SDK 端点测试。浏览器：运营方和租户管理员视图、编辑设置，以及审计记录。 |
| 验收追溯 | “范围”中的每一项都对应一个控制台区块和上述测试。没有 Figma 设计稿；布局遵循下方的响应式约定。 |
| 响应式交付 | 桌面 ≥1200px：左侧导航、4 列数据网格和表格。平板 768–1199px：可折叠导航、2 列网格，表格置于带标签的滚动容器中。手机 <768px：导航抽屉、单列、数据卡片、坐席和租户行以卡片显示、设置为堆叠表单。触控目标至少 44px。页面级不出现横向滚动。 |
| 精度 | 实时数据是每 5 秒轮询的时点读数。survey 计数可能漏掉 3 秒内未响应的副本。消息速率统计通过 API 创建的消息，包括系统消息。 |
