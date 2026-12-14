# 通知

[English](notifications.md)

系统产生的所有通知都由一个内置模块发送：目前是 IM 消息和来电，今后还包括平台的业务事件，渠道为应用推送、短信和邮件。各渠道的凭据按整个部署配置一次。

## 需求与决定

用户在 2026-12-14 提出：

- 推送应成为独立的内置模块，供其他业务接口调用，因为整个系统都会用到 APNs 和 Firebase。
- 短信、邮件等渠道加入同一个模块。
- 保留完整的发送记录和审计日志。

当天确认的决定：

| # | 决定 |
|---|---|
| 1 | 设备属于用户（actor），不属于 IM 会话。接受迁移现有数据。 |
| 2 | 支持多个应用，每个应用有自己的 APNs 和 FCM 凭据。 |
| 3 | 内容和接收人由业务方决定。 |
| 4 | 全部纳入：模块拆分、单发和批量发送、送达状态、主题和广播、频率限制、免打扰时段。 |
| 5 | 用户自己开关每个类别；锁定的类别不能关闭。 |
| 6 | 短信和邮件加入同一个模块。 |
| 7 | 发送记录和审计属于模块的一部分。 |

模块运行在服务端进程内，不是独立服务：单一服务端镜像、它的多个副本和 MySQL 发件箱已经提供了分布和故障转移。

## 阶段

| 阶段 | 范围 | 前置条件 |
|---|---|---|
| P1 | 模块拆分、多应用、通知接口（单人或最多 100 人）、幂等、类别和偏好、发送记录、尝试记录、审计、记录查询接口、保留期 | 后端已实现并在本地测试 |
| P1b | Android、iOS 和 Web SDK：注册时带上应用、语言和时区；读取和修改偏好 | P1 接口 |
| P1c | 控制台的记录和审计页面 | P1 接口；页面评审见下文 |
| P2 | 短信和邮件渠道、联系方式、直接地址、模板、降级、服务商回调、每日用量 | 待定事项 O1–O6 |
| P3 | 主题、租户广播、定时发送和取消 | P1 |
| P4 | 频率限制、免打扰时段、按渠道的每日上限 | P1、P3 |

每个阶段都带有自己的迁移、测试和验收。

## 待定事项（只阻塞 P2）

| # | 问题 | 建议 |
|---|---|---|
| O1 | 直接地址：向不是已知用户的手机号或邮箱发送 | 短信和邮件可以，仅限事务类，按地址限频。不支持直接推送令牌。 |
| O2 | 短信服务商 | 取决于服务的国家（马来西亚、中国或两者）。先在同一个接口后接一到两家，按国家代码路由。 |
| O3 | 邮件发送方式 | 先复用现有的 HTTP 邮件网关（`IM_MAIL_CONFIG`）。 |
| O4 | 更多渠道（应用内收件箱、WhatsApp、webhook） | 逐个渠道决定；未经确认，P2 不包含任何一个。 |
| O5 | 模板 | 同时支持内联内容和已登记的模板；短信必须用模板，因为服务商要求模板预先审核。 |
| O6 | 降级触发条件 | 只在前一个渠道没有接收端或发送失败时降级。“N 分钟内未打开”需要每个 SDK 都上报打开回执。 |

## 架构

```mermaid
flowchart LR
  P[Platform backend] -- signed assertion --> API[/v1/platform/notifications/]
  IM[IM messages and calls] --> Q
  API --> Q[(notify_notifications<br/>notify_deliveries)]
  Q --> W[Delivery worker<br/>every replica, SKIP LOCKED]
  W --> A[APNs / PushKit]
  W --> F[FCM]
  W -. P2 .-> S[SMS providers]
  W -. P2 .-> E[Email gateway]
  W --> R[(attempts, audit)]
  U[App user] -- session --> PR[/v1/notification-preferences/]
  C[Console] --> REC[/v1/console/notifications/]
```

- **`internal/notify` 包**包含服务商、设备登记、偏好、队列、发送任务、记录和审计，不了解任何会话。`internal/support` 调用它并保留 HTTP 接口，因为平台断言、会话和角色都在那里。
- **IM 是调用方之一。**新消息或振铃中的来电像现在一样，在同一个事务里写入投递任务。发送前，发送任务会询问 IM 消息是否仍未读、来电是否仍在振铃，因此行为不变。
- **配置**仍然是 `IM_PUSH_CONFIG`，属于基础设施密钥。原来的单应用文档继续有效，会成为应用 `default`：

```json
{
  "apps": {
    "default":  { "apns": { "key_file": "...", "key_id": "...", "team_id": "...", "topic": "com.example.shop", "pushkit": true },
                  "fcm":  { "credentials_file": "...", "project_id": "shop-prod" } },
    "merchant": { "apns": { "...": "..." }, "fcm": { "...": "..." } }
  }
}
```

应用 ID 须匹配 `^[a-z][a-z0-9_-]{0,63}$`。未配置的应用会被拒绝，返回 400。

## 数据模型

所有时间均为 UTC。每个 `xx_at` 都有对应的 `xx_by BIGINT NOT NULL DEFAULT 0`，0 表示系统。各表与其余结构一样使用 InnoDB、utf8mb4 和 `utf8mb4_0900_ai_ci`。

### P1 表

DDL 见 `internal/storage/00005_notifications.sql`，它是唯一来源，这里不再重复。

| 表 | 一行表示 | 关键列 |
|---|---|---|
| `notify_devices` | 某人在一个安装实例、一个应用和一个平台上的令牌 | 主键 `(tenant_id, app_id, actor_id, installation_id, platform)`；唯一键 `(tenant_id, app_id, platform, device_token_hash)`；注册时会话的 `session_hash`；`locale`、`time_zone`；`expires_at` 为最后一次注册后 90 天 |
| `notify_categories` | 一种通知 | 主键 `(tenant_id, app_id, category_key)`；`tenant_id` 为 0 表示共享，`app_id` 为 `*` 表示所有应用；`kind`、多语言的 `names` 和 `descriptions`、`default_enabled`、`locked`、`position`、`disabled_at` |
| `notify_preferences` | 某人的一项明确选择 | 主键 `(tenant_id, actor_id, app_id, category_key, channel)`；`category_key` 为 `*` 表示所有营销类别；`channel` 为 `*` 或 `push`（以后增加 `sms`、`email`） |
| `notify_notifications` | 平台的一次发送 | 主键 `(tenant_id, id)`；唯一键 `(tenant_id, client_ref)`；按原样保存的 `targets`（附解析出的用户）、`payload`（最多 8 KB）、`kind`、`priority`、`collapse_key`、`expires_at`；P3 使用的列 `topic`、`send_at`、`fanout_*`、`canceled_*` |
| `notify_deliveries` | 发往一台设备的一次投递，或一个被跳过的人 | `notification_id`，或者 `conversation_id` 加 `message_seq` 或 `call_id`；`channel`、`app_id`、`installation_id`、`endpoint_hash`、`endpoint_hint`；`state`、`reason`、`attempts`、`lease_id`、`available_at`、`expires_at`、`finished_at` |
| `notify_delivery_attempts` | 一次服务商调用，或一次不调用的决定 | 主键 `(delivery_id, attempt)`；`outcome`、`http_status`、`reason`、`duration_ms`、`replica` |
| `notify_audit_events` | 一次变更 | `AUTO_INCREMENT` 主键，这样迁移之类的 SQL 也能写入事件；`source`、`entity`、`entity_key`、`action`、`before_value`、`after_value`、`occurred_by`、`assertion_hash`、`client_ip` |

决定表结构的取舍：

- **投递记录不对设备、消息或来电建外键。**设备被删除或会话被归档后，记录仍须保留。发送任务每次发送前都会像现在一样，用联表重新检查设备、消息和来电。
- **投递结束时 `available_at` 置为 NULL**，这样 `next_delivery` 的范围扫描只会遇到排队中的行。MySQL 没有部分索引。
- **平台发送中被跳过的接收人也会记录。**没有设备或关闭了该类别的接收人会得到一行 `state = 'skipped'`，`reason` 为 `no_endpoint` 或 `opted_out`，这样记录可以回答“这个人为什么没收到”。IM 消息和来电不记录没有设备的人，否则每条消息都会产生一行。
- **令牌和地址的完整值只存在设备表里。**记录中只有摘要和最后四个字符。

### 后续的表

| 阶段 | 表 | 用途 |
|---|---|---|
| P2 | `notify_contacts` | 每个用户的手机号和邮箱，带验证时间和来源 |
| P2 | `notify_templates` | 模板键、渠道、多语言内容、服务商模板编号 |
| P2 | `notify_usage_daily` | 按组织、渠道和日期计数，用于短信计费 |
| P3 | `notify_topic_members` | 主题订阅 |
| P4 | `notify_policies` | 带时区的免打扰时段、每日上限、发送速率；第 0 行为平台默认值 |

它们的 DDL 在使用它们的阶段编写。P2 为降级增加 `notify_deliveries.step`；P3 和 P4 使用 P1 已有的列。

### 从现有表迁移

迁移 `00005_notifications.sql`：

- **Up** 创建 P1 的表，并为所有组织和应用（`tenant_id` 0，`app_id` `*`）写入共享类别 `im.message`（可开关）和 `im.call`（锁定），名称有 zh-CN、en-US 和 ms-MY 三种语言。它把未过期会话的 `push_devices` 复制到 `notify_devices`（所有者取自会话，应用为 `default`，有效期为 90 天后），并为每台复制的设备写一条来源为 `migration` 的 `register` 审计事件。
- **排队中的 `push_outbox` 任务不复制。**滚动升级期间，上一版本的副本会继续处理它们；复制会导致发送两次。这些任务在 15 分钟内过期。
- **旧表保留**，让这些副本继续工作。之后的版本会先复制这段时间新注册的设备，再删除旧表；SDK 每次启动也会重新注册。
- **Down** 删除新表。回滚后，升级之后注册的设备会丢失；更早的注册仍在 `push_devices` 中。

## 规则

### 设备

- `PUT /v1/devices/{installation_id}/{platform}` 路径不变。请求体增加可选的 `app_id`（默认 `default`；其他值必须已配置）、`locale`（BCP 47）和 `time_zone`（IANA）。旧 SDK 继续可用。
- 设备不再随注册它的 IM 会话结束。由此改变的行为：会话过期的人在 90 天内仍会收到提醒，除非退出登录；同一个令牌可以在两个组织中注册（以前返回 409）；只要请求方有已注册的设备，排队中的会话就不会被判定为放弃而关闭（以前要求是有效会话的设备）。
- 设备属于调用方的 actor，每个组织一份：同一个客户联系两家店铺，两家都能提醒到他。如果某个令牌在同一组织、同一应用中由另一个 actor 持有，注册会把它转过来：旧行被删除并记审计（`device.moved`）。现在的行为是第二次注册返回 409。
- 注册会把 `expires_at` 延长到 90 天后。过期设备由保留任务删除。
- 退出登录删除该会话注册的设备。平台撤销或员工被停用会删除该 actor 的所有设备。APNs 或 FCM 返回令牌无效时删除对应设备。每次删除都会连同原因记入审计。

### 类别和偏好

- 每条通知都要指定一个已登记且已启用的类别。IM 使用 `im.message` 和 `im.call`。
- 平台用断言登记类别。省略 `default_enabled` 时为 true。共享类别（`shared` 为 true，以 `tenant_id` 0 保存）只接受运营方组织提交（否则返回 403）。以 `im.` 开头的键为保留键。
- 对同一个键，用户看到的是最具体的类别：本组织的优先于共享的，本应用的优先于 `*`。
- 类别锁定时，接收人一定会收到；否则按他自己的选择；他没有选择时，按类别是否默认开启。对营销类别，设为关闭的 `*` 开关优先。
- 写入投递任务时和发送前都会检查偏好，所以关闭后，仍在排队的通知也不会再发。

### 发送

- `client_ref` 是幂等键。保留期内重复使用它会返回第一次的通知，不会再发送。
- 内容为按语言区分的 `title` 和 `body`，或 `loc_key` 加 `loc_args`，另有可选的 `link`、`data`（字符串映射）、`badge`、`sound`、`image`。文本按设备语言选择：先完全匹配，再匹配语种，然后是 en-US，最后取第一项。
- `ttl_seconds` 为 0 到 604800（默认 86400）。`priority` 为 `high` 时对应 APNs 优先级 10 和 FCM HIGH。
- 每次调用最多 100 个接收人。IM 不认识的接收人会在响应中列出，不会为他们创建投递记录。
- 重试间隔为 3、6、12、24 和 48 秒，最多六次尝试，不会超过 `expires_at`。每次尝试都有记录。

### 记录和审计

| 内容 | 位置 | 保留期（运行时设置） |
|---|---|---|
| 通知及其内容和接收人 | `notify_notifications` | `notify.record_days`，默认 30 |
| 每次投递及其最终状态 | `notify_deliveries` | 业务通知：`notify.record_days`；IM 消息和来电：`notify.im_record_days`，默认 7 |
| 每次服务商尝试 | `notify_delivery_attempts` | 随所属投递 |
| 对设备、类别、偏好、通知以及以后的联系方式、策略和主题的每次变更 | `notify_audit_events` | `notify.audit_days`，默认 180 |

审计事件记录变更前后的值（令牌和地址已脱敏）、来源、操作人，以及断言摘要或客户端 IP。它们与变更写在同一个事务里。

## 接口

| 方法和路径 | 调用方 | 用途 |
|---|---|---|
| `POST /v1/platform/notifications` | 平台，`act: notify` | 向最多 100 个接收人发送 |
| `POST /v1/platform/notification-queries` | 平台，`act: notify.read` | 按通知 ID 或 `client_ref` 查询状态，包含各状态的数量和每个接收人的结果 |
| `POST /v1/platform/notification-categories` | 平台，`act: notify.category` | 创建、修改或停用一个类别 |
| `POST /v1/platform/notification-preferences` | 平台，`act: notify.preference` | 代用户修改偏好 |
| `GET /v1/notification-preferences?app=` | 已登录用户 | 类别列表，含本地化名称、状态和是否锁定 |
| `PUT /v1/notification-preferences/{app}/{category}` | 已登录用户 | 开关一个类别（`*` 表示所有营销类别）；请求体 `{enabled, channel}`，`channel` 为 `push` 或 `*`（默认） |
| `GET /v1/console/notifications` | 组织管理员；运营方可以选择任一组织或 `*` | 平台发送的通知及各状态数量，可按时间和类别筛选；用 `cursor` 分页 |
| `GET /v1/console/notifications/{id}` | 同上 | 一条通知及其内容和每个人的投递 |
| `GET /v1/console/notification-deliveries` | 同上 | 所有来源（`im_message`、`im_call`、`business`）的投递，可按状态、渠道和时间筛选；分页 |
| `GET /v1/console/notification-deliveries/{id}` | 同上 | 一次投递及其每次服务商尝试 |
| `GET /v1/console/notification-audit` | 同上 | 审计事件，可按时间、对象和来源筛选；分页 |

记录中有人名和内容，所以上级组织的管理员看不到下级组织的记录（与控制台统计不同）。平台调用遵循 `docs/zero-config.md`：请求完全包含在一个短时、一次性的断言里，因此不会产生新的凭据。断言不超过 16 KB 上限；100 个接收人加 8 KB 内容可以放下。访问其他组织的数据返回 404。

一次发送的断言内容示例：

```json
{
  "act": "notify",
  "tenant": { "id": "1880000000000000001", "name": "Kedai 7", "type": "merchant" },
  "notification": {
    "client_ref": "order-1029-shipped",
    "app": "default",
    "category": "order.shipped",
    "priority": "normal",
    "ttl_seconds": 86400,
    "targets": [ { "sub": "account-77" } ],
    "content": {
      "title": { "zh-CN": "订单已发货", "en-US": "Order shipped", "ms-MY": "Pesanan dihantar" },
      "body":  { "zh-CN": "订单 1029 已发出", "en-US": "Order 1029 is on its way", "ms-MY": "Pesanan 1029 dalam perjalanan" },
      "link": "app://orders/1029"
    }
  }
}
```

## 评审

| 维度 | 内容 |
|---|---|
| 依据 | `internal/support/push_*.go`、`devices.go`、`outbound_email.go`、`platform.go`、`00001_schema.sql`（`push_devices`、`push_outbox`）、`docs/zero-config.md`、`internal/settings/catalog.go` |
| 范围 | 包含：上述各阶段。不包含：按属性细分的营销人群、A/B 测试、打开率分析、模板编辑界面 |
| 发布 | 迁移 00005，保留旧表；旧 SDK 不变；IM 推送行为不变 |
| 流程 | 投递：queued → accepted / rejected / invalid_endpoint / expired / skipped / canceled；P2 增加 accepted → delivered。其他转换由租约检查拒绝。类别：enabled ↔ disabled。通知：只有在仍有排队中的投递时才能 created → canceled |
| 异常 | 未知应用或类别：400。未知接收人：在响应中列出。没有设备：记为 skipped。服务商不可达：重试，之后记为 rejected。内容或断言过大：400 |
| 审计 | `notify_audit_events`，以及上文的尝试记录和发送记录 |
| 删除和保留 | 超过保留设置后物理删除；设备在退出登录、撤销、令牌无效或 90 天后删除 |
| 访问控制 | 平台凭断言并限于组织；用户只能操作自己的偏好；控制台限组织管理员，运营方可跨组织；跨组织返回 404 |
| 计算 | 只有重试间隔和 TTL |
| 模式 | 控制台的记录和审计是只读列表加详情；偏好是一个开关列表 |
| 字段依赖 | 锁定的类别不能关闭；锁定时 `default_enabled` 必须为 1；`topic` 只用于主题类接收人 |
| 状态操作 | 切换偏好立即生效并记审计；取消（P3）把排队中的投递标为 `canceled` |
| 校验 | 应用和类别键 `^[a-z][a-z0-9._-]{0,63}$`；`client_ref` 为 1–64 个可打印 ASCII 字符；标题 1–100 个字符，正文 1–1000 个字符；语言为 zh-CN、en-US、ms-MY 或任意不超过 35 个字符的 BCP 47 标签；时区取自 IANA 时区数据库 |
| 数据模型 | 见上文；DDL 在 `internal/storage/00005_notifications.sql` |
| 时间审计 | 每个 `xx_at` 都有 `xx_by` |
| 索引 | 见上文，每个查询一个：队列、按通知、按用户、按消息和来电、保留清理、审计列表 |
| DDL | `internal/storage/00005_notifications.sql` |
| 本地化 | 类别名称和控制台文案提供 zh-CN、en-US 和 ms-MY；缺少的翻译回退到 en-US，并在控制台中标出 |
| 配置 | `IM_PUSH_CONFIG`（应用）；运行时设置 `notify.record_days`（`IM_NOTIFY_RECORD_DAYS`，30）、`notify.im_record_days`（`IM_NOTIFY_IM_RECORD_DAYS`，7）、`notify.audit_days`（`IM_NOTIFY_AUDIT_DAYS`，180），范围 0–3650，可在控制台修改 |
| 状态 | 没有设备的投递记为 `skipped`，不会一直停在排队状态 |
| 核心流程影响 | IM 消息和来电推送移入本模块，行为不变 |
| 现有数据影响 | 复制设备，排队任务留给上一版本处理；旧表保留一个版本 |
| 外部服务依赖 | APNs、FCM；P2 增加短信和邮件服务商 |
| 兼容性 | 兼容升级 |
| 冲突 | 目前没有已知冲突 |
| 可测试性 | `internal/notify` 单元测试（配置、APNs 和 FCM 载荷、语言选择、内容校验）；`TestBusinessNotificationsMySQL`（类别、发送、幂等、投递、状态、偏好、记录、隔离、退出登录、撤销、审计、保留）；`TestPushDevicesMySQL` 和 `TestCallMySQL`（IM 提醒、重试、无效和更换的令牌、两个发送任务） |
| 验收追溯 | P1c 控制台页面在该步骤之前设计 |
| 响应式交付 | P1c 控制台页面：桌面为表格，平板为可折叠筛选，手机为卡片；用 1440、900 和 390 px 截图评审 |
| 精度 | 上文的限制和默认值均以数字给出 |
