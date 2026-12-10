# 实时连接管控

[English](realtime-controls.md)

本功能基于 Mercury 内置的 MIT 许可 centrifuge 库实现，覆盖 Centrifugo PRO 中适用于 Mercury 服务端订阅模式的能力。这是独立实现，没有使用任何 PRO 代码。

## 范围

- **立即断开**：以下操作在删除凭证的同一个事务里向 MySQL 实时 outbox 写入断开记录。
  - 退出登录：所有副本上使用该令牌的连接被关闭。
  - 停用坐席、吊销请求方：该用户的所有连接被关闭。
  - 客户端收到 3503（force disconnect），不会用同一令牌重连。
- **在线状态**：每个连接在自己的用户频道上登记 Redis presence。
  - 访客面板显示请求方当前是否在线，以及最后在线时间。
  - 连接和断开时更新 `actors.last_seen_at`。
- **限流**：
  - 每个用户跨副本最多 `IM_REALTIME_MAX_USER_CONNECTIONS` 个连接（默认 20，超出返回 3504）。
  - 每个连接每秒最多 `IM_REALTIME_COMMAND_RATE` 条协议命令（默认 10），突发上限 `IM_REALTIME_COMMAND_BURST`（默认 40，超出返回 3013）。
  - 每个客户端地址在每个副本上每分钟最多 `IM_REALTIME_HANDSHAKES_PER_MINUTE` 次 WebSocket 握手（默认 60），超出返回 HTTP 429 和 `Retry-After: 60`。客户端地址遵循 `IM_TRUSTED_PROXY_CIDRS`。
  - 拒绝客户端 RPC 调用。
- **跨副本连接查询**：`GET /v1/realtime/users`（仅租户管理员）通过 centrifuge survey 查询所有副本，返回：
  - 本租户的连接总数；
  - 每个副本的连接数和用户数；
  - 最多 500 个用户，按连接数从多到少排列，附角色以及账号或请求方信息。
- **监控指标**：
  - 固定导出 `im_websocket_limited_total` 和 `im_websocket_disconnects_total{code}`。
  - `IM_METRICS_TENANT_LABELS=on` 时导出 `im_websocket_tenant_connections{tenant}`，按副本取连接数最多的 100 个租户，其余合计为 `other`。
- **不包含**：频道历史与恢复、增量压缩、客户端订阅、PRO 式管理界面、推送（Mercury 已支持 APNs、FCM）、连接追踪。

## 评审维度

| 维度 | 结论 |
|---|---|
| 依据 | centrifuge v0.40.1 源码：`Node.Disconnect` 向所有节点发布控制命令，`Node.Notify` 和 `Node.Survey` 包含本节点，`OnCommandRead` 可以拒绝命令，Redis presence 带 TTL。吊销点为 `logout`、`disableStaff`、`revokeRequesterSessions`。 |
| 范围 | 见上文。 |
| 上线 | 配置 Redis 即启用。默认限额足够现有客户端使用。没有 Redis 时没有实时连接，也就没有在线状态，`/v1/realtime/users` 返回 503。 |
| 流程 | 吊销 → 同一事务写入 outbox → 任一副本的分发器在全集群关闭连接。事务回滚则不断开；分发失败时记录保留并重试。 |
| 异常 | Redis presence 不可用时不执行连接数限制，也不返回在线状态，避免把用户锁在外面。3 秒内未响应 survey 的副本不计入结果。没有前缀的 survey 请求会被拒绝。 |
| 审计 | 断开和限流计入监控指标。吊销本身已删除会话记录。失败写入服务日志。 |
| 删除与保留 | `last_seen_at` 原地覆盖。presence 超过 60 秒未刷新即过期。 |
| 权限 | 在线状态只能通过会话上下文读取，仅限能看到该会话的坐席。`/v1/realtime/users` 需要租户管理员，并按用户 ID 前缀限定在本租户。 |
| 计算 | 令牌桶按命令速率补充，最多补到突发上限。握手按地址每分钟固定窗口计数，每个窗口最多记录 100,000 个地址。 |
| 模式 | 坐席和管理员只读，限额由运维通过环境变量设置。 |
| 字段依赖 | 在线状态依赖 Redis。`last_seen_at` 只在有实时连接时写入，从未连接过则为空。 |
| 状态动作 | 断开不可撤销，客户端需重新登录。坐席再次打开会话时刷新在线状态。 |
| 校验 | 每用户连接数 1–1000，突发 1–10000，每分钟握手 1–100000，命令速率 0.1–1000。租户标签开关取 `on` 或 `off`。 |
| 数据模型 | `actors.last_seen_at DATETIME(6) NULL`，`actors.last_seen_by BIGINT NOT NULL DEFAULT 0`（始终为 0，表示由系统写入）。 |
| 时间审计 | `last_seen_at` 配有 `last_seen_by`。 |
| 索引 | 无，按主键关联。 |
| DDL | 基线架构（`00001_schema.sql`）包含这两列。 |
| 多语言 | 状态文案：zh-CN 在线状态/在线/离线/最后在线；en-US Status/Online/Offline/last seen；ms-MY Status/Dalam talian/Luar talian/kali terakhir dilihat。管理员在线用户文案三种语言齐全。相对时间使用 `Intl.RelativeTimeFormat`。 |
| 配置 | 环境变量见"范围"，由运维管理。 |
| 状态 | 在线状态未知（无 Redis）：不返回该字段。从未连接：没有最后在线时间。离线且有最后在线：显示相对时间，悬停显示具体时间。 |
| 核心流程影响 | 退出登录、停用坐席、吊销请求方时多写一条 outbox 记录。 |
| 存量数据影响 | 基线架构（`00001_schema.sql`）包含可空或有默认值的列。现有用户在下次连接前没有最后在线时间。 |
| 外部依赖 | Redis（实时功能原本就需要）。 |
| 兼容性 | 兼容。客户端本来就会在 3500 以下的代码时重连，在 3503、3504 时停止。 |
| 冲突 | 超过 20 个标签页或设备的用户，超出部分会被拒绝；需要时调高 `IM_REALTIME_MAX_USER_CONNECTIONS`。 |
| 可测试性 | `internal/realtime` 用两个副本连接 Redis 测试：跨副本 presence、每用户连接上限、survey、通过 outbox 按令牌和按用户断开、命令洪泛、握手限流、令牌桶、限流器、默认值。HTTP 集成测试覆盖：退出、停用、吊销写入的 outbox 记录，上下文中的在线状态和最后在线，管理员的在线用户列表。浏览器测试覆盖在线圆点和管理员列表。 |
| 验收追踪 | 访客面板的状态行，以及管理面板的"在线用户"。没有 Figma 稿，沿用现有面板。 |
| 响应式 | 状态只占访客面板一行，在线用户在坐席管理面板内以普通列表换行显示。 |
| 精确性 | 副本异常退出、来不及清理时，其上的用户最多还会显示在线 60 秒。最后在线时间指最近一次连接或断开，不是每次操作的时间。 |
