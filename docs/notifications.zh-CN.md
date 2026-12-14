# 通知

[English](notifications.md)

系统产生的所有通知都由一个内置模块发送：目前是 IM 消息和来电，今后还包括平台的业务事件，渠道为应用推送、应用内收件箱、短信、邮件和 WhatsApp。各渠道的凭据按整个部署配置一次。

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
| P2 | 短信（阿里云、OneWaySMS）、邮件、WhatsApp 和应用内收件箱渠道；联系方式、直接地址、模板、降级、服务商回执、屏蔽名单、一键退订、按地址限频、每日用量 | 后端已实现并在本地测试 |
| P3 | 主题、租户广播、定时发送和取消 | 后端已实现并在本地测试 |
| P4 | 频率限制、免打扰时段、按渠道的每日上限 | 后端已实现并在本地测试 |

每个阶段都带有自己的迁移、测试和验收。

## P2 决定

用户在 2026-12-14 答复了 O1–O6：直接地址可以；最终覆盖所有国家并接入多家服务商，先接阿里云短信和 OneWaySMS（参考 v3 的短信代码）；其余事项，包括应用内收件箱和 WhatsApp，交由实现方决定。

| # | 问题 | 决定 |
|---|---|---|
| O1 | 直接地址 | 短信、邮件和 WhatsApp 可以，仅限事务类，按地址限频。不支持直接推送令牌。 |
| O2 | 短信服务商 | 阿里云短信和 OneWaySMS 位于同一个 `Sender` 接口之后。路由把国际区号映射到服务商，最长前缀优先，`*` 表示其余号码，因此新增国家或服务商只需改配置。 |
| O3 | 邮件发送方式 | 使用 `IM_MAIL_CONFIG` 的 HTTP 邮件网关协议，在 `IM_PUSH_CONFIG` 中单独配置，有自己的发件地址。 |
| O4 | 应用内收件箱 | **内置。**推送是尽力而为的，否则每个业务都要重做同样的列表；收件箱复用通知记录、偏好和保留期。丰富的业务页面仍由业务方通过 `link` 和 `data` 提供。 |
| O4 | WhatsApp | **内置，仅限模板消息**（WhatsApp Cloud API）。它与短信形态相同（预先审核的模板、手机号、送达回执）。对话、回复和 24 小时会话窗口仍由业务方或 IM 自己的渠道处理。 |
| O4 | Webhook 渠道 | 不做：平台本来就知道自己发了什么。 |
| O5 | 模板 | 推送、收件箱和邮件可以用内联内容或模板；短信和 WhatsApp 只能用模板。`provider_refs` 把服务商映射到它自己已审核的模板：阿里云模板编号放在 `sms.providers` 中该短信服务商的名称下（例如 `aliyun-cn`），WhatsApp 模板名称放在 `whatsapp` 下；OneWaySMS 发送渲染后的正文。 |
| O6 | 降级 | 当前步骤没有任何投递被接受时，按顺序对每个人尝试 `fallback` 渠道：没有接收端、已关闭、已屏蔽、超过限频、被服务商拒绝，或送达回执为失败。收件箱永远不算已触达。 |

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
| `notify_preferences` | 某人的一项明确选择 | 主键 `(tenant_id, actor_id, app_id, category_key, channel)`；`category_key` 为 `*` 表示所有营销类别；`channel` 为 `*`、`push`、`sms`、`email` 或 `whatsapp` |
| `notify_notifications` | 平台的一次发送 | 主键 `(tenant_id, id)`；唯一键 `(tenant_id, client_ref)`；按原样保存的 `targets`（附解析出的用户）、`payload`（最多 8 KB）、`kind`、`priority`、`collapse_key`、`expires_at`；P3 使用的列 `topic`、`send_at`、`fanout_*`、`canceled_*` |
| `notify_deliveries` | 发往一台设备的一次投递，或一个被跳过的人 | `notification_id`，或者 `conversation_id` 加 `message_seq` 或 `call_id`；`channel`、`app_id`、`installation_id`、`endpoint_hash`、`endpoint_hint`；`state`、`reason`、`attempts`、`lease_id`、`available_at`、`expires_at`、`finished_at` |
| `notify_delivery_attempts` | 一次服务商调用，或一次不调用的决定 | 主键 `(delivery_id, attempt)`；`outcome`、`http_status`、`reason`、`duration_ms`、`replica` |
| `notify_audit_events` | 一次变更 | `AUTO_INCREMENT` 主键，这样迁移之类的 SQL 也能写入事件；`source`、`entity`、`entity_key`、`action`、`before_value`、`after_value`、`occurred_by`、`assertion_hash`、`client_ip` |

决定表结构的取舍：

- **投递记录不对设备、消息或来电建外键。**设备被删除或会话被归档后，记录仍须保留。发送任务每次发送前都会像现在一样，用联表重新检查设备、消息和来电。
- **投递结束时 `available_at` 置为 NULL**，这样 `next_delivery` 的范围扫描只会遇到排队中的行。MySQL 没有部分索引。
- **平台发送中被跳过的接收人也会记录。**没有设备或关闭了该类别的接收人会得到一行 `state = 'skipped'`，`reason` 为 `no_endpoint` 或 `opted_out`，这样记录可以回答“这个人为什么没收到”。IM 消息和来电不记录没有设备的人，否则每条消息都会产生一行。
- **令牌和地址的完整值只存在设备表里。**记录中只有摘要和最后四个字符。

### P2 表

同样在 `00005_notifications.sql` 中；加入 P2 时它尚未发布。

| 表 | 一行表示 | 关键列 |
|---|---|---|
| `notify_contacts` | 平台为某人设置的手机号或邮箱 | 主键 `(tenant_id, actor_id, kind)`；`address`、`address_hash`、`locale` |
| `notify_templates` | 一个渠道、一种语言的文本 | 主键 `(tenant_id, template_key, channel, locale)`；租户 0 为共享，语言 `*` 表示任意；`subject`、`body`、`html`、`variables`、`provider_refs`、`disabled_at` |
| `notify_suppressions` | 一个不得发送的地址 | 主键 `(tenant_id, channel, address_hash)`；`reason` 为 `unsubscribed`（只针对营销类）、`bounced`、`complained`、`manual` |
| `notify_inbox` | 某人收件箱中的一条通知 | 主键 `(tenant_id, actor_id, notification_id)`；自带一份载荷副本、`read_at` |
| `notify_usage_daily` | 按 UTC 日、组织、渠道、服务商和号码地区的计数 | `accepted`、`delivered`、`failed`、`segments` |

`notify_deliveries` 增加 `target_index` 和 `step`（降级）、`endpoint`（地址，投递结束时清空，由 CHECK 约束保证）、`locale`、`provider`、`region` 和 `segments`。

### P3 和 P4 的表

| 表 | 用途 | 关键列 |
|---|---|---|
| `notify_topic_members` | 主题订阅 | 主键 `(tenant_id, app_id, topic, actor_id)`；`subscribed_at`、`subscribed_by` |
| `notify_policies` | 发送策略；租户 0 为平台默认值 | 主键 `tenant_id`；`quiet_start`、`quiet_end`（本地午夜之后的分钟数，CHECK 要求两者同时有或同时没有、且都小于 1440；接口另外拒绝两者相等）、`time_zone`、`marketing_daily`（按渠道的 JSON）、`sms_daily`、`sends_per_minute`；`updated_at`、`updated_by` |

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
- 退出登录删除该会话注册的设备。平台撤销或员工被停用会删除该 actor 的所有设备；撤销还会删除其联系方式和收件箱。APNs 或 FCM 返回令牌无效时删除对应设备。每次删除都会连同原因记入审计。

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
| 对设备、类别、偏好、通知、联系方式、模板、屏蔽名单、主题和策略的每次变更 | `notify_audit_events` | `notify.audit_days`，默认 180 |

审计事件记录变更前后的值（令牌和地址已脱敏）、来源、操作人，以及断言摘要或客户端 IP。它们与变更写在同一个事务里。

### 消息渠道

- **配置**（`IM_PUSH_CONFIG`，与 `apps` 并列）：

  ```json
  {
    "apps": { "default": { "fcm": { "project_id": "shop-app", "credentials_file": "/run/secrets/fcm.json" } } },
    "sms": {
      "providers": {
        "oneway": { "type": "onewaysms", "username": "…", "password": "…", "sender_id": "INFO", "prefix": "RM0.00 ",
                    "callback_key": "32+ random characters" },
        "aliyun-cn": { "type": "aliyun", "access_key_id": "…", "access_key_secret": "…", "sign_name": "七联",
                       "callback_key": "32+ random characters" }
      },
      "routes": { "60": "oneway", "86": "aliyun-cn", "*": "aliyun-cn" }
    },
    "email": { "url": "https://mail-gateway.example.com/send", "token": "32+ characters", "from": "notify@example.com",
               "message_id_domain": "example.com", "public_url": "https://im.example.com", "callback_key": "32+ characters" },
    "whatsapp": { "phone_number_id": "1234567890", "access_token": "…", "app_secret": "32+ characters", "verify_token": "16+ characters" }
  }
  ```

  每个短信服务商有自己的 `callback_key`，用于它的送达回执地址。v2.1.0 共享的 `sms.callback_key` 仍然有效：没有自己密钥的服务商需要它，下面的旧回执地址也靠它继续工作。在运营控制台保存的服务商和邮件网关会自动生成密钥（32 个随机字节，base64url），控制台显示完整回执地址供复制，并可按需轮换密钥（[provider-config.md](provider-config.zh-CN.md)）。OneWaySMS 的 `prefix`（例如马来西亚的 `RM0.00 `）是配置，不写在代码里。WhatsApp 还可选配 `api_version` 和 `endpoint`。阿里云发往 +86 的号码不带国家代码，其他号码带国家代码。
- **谁收到什么。**已知用户的短信和 WhatsApp 发到其联系手机号，邮件发到其联系邮箱，使用联系方式中的语言（否则使用请求的 `locale`）。单独的 `{phone}` 或 `{email}` 接收人使用请求的 `locale`。偏好按渠道生效；屏蔽名单和按地址限频（`notify.address_hourly`，默认每个地址每个渠道每小时 10 条，跨组织计算）对每个地址都生效。
- **发送。**每次短信、邮件或 WhatsApp 投递都在发送时渲染，所以期间修正过的模板会生效。重试规则与推送相同。无效的号码或地址以 `invalid_endpoint` 结束。
- **送达回执**把 `accepted` 变为 `delivered` 或 `rejected`，失败时开始下一个降级步骤。短信回执地址指明服务商，回执只匹配该服务商的投递，因为同一服务商的两个账号可能给出相同的消息 ID：
  - OneWaySMS：`GET /v1/notification-callbacks/sms/{provider}/{callback_key}?mtid=&status=`。状态 0 和 1 为已送达，100 为中间状态并忽略，其余为失败。v3 只把 1 当作成功；这一点须在正式账号上与 OneWaySMS 确认。
  - 阿里云：`POST /v1/notification-callbacks/sms/{provider}/{callback_key}`，请求体为 SmsReport 数组，应答 `{"code":0,"msg":"成功"}`；按 `out_id`（我们的投递 ID）匹配。
  - 未知服务商、密钥错误，或使用另一类型的方法（阿里云用 GET、OneWaySMS 用 POST）时返回 404。
  - 自本版本起弃用、为 v2.1.0 配置保留：`GET /v1/notification-callbacks/onewaysms/{key}` 和 `POST /v1/notification-callbacks/aliyun/{key}`，使用共享的 `sms.callback_key`；它们在所有服务商的投递中按消息 ID 匹配。
  - WhatsApp：`GET` 和 `POST /v1/notification-callbacks/whatsapp`，用 `verify_token` 和 `X-Hub-Signature-256` HMAC 校验。
  - 邮件网关：`POST /v1/notification-callbacks/email/{callback_key}`，请求体为 `{events: [{message_id, event}]}`；`bounced` 和 `complained` 还会屏蔽该地址。
- **退订。**发给已知用户的营销邮件带有签名的一键退订链接（`List-Unsubscribe`，RFC 8058），指向 `/v1/notification-unsubscribe`。GET 显示确认页面，POST 关闭该类别的邮件。签名密钥由邮件网关令牌派生，因此不需要新增配置。
- **收件箱。**`channels` 中的 `inbox` 为每个没有关闭该类别的已知用户保存这条通知；应用用 `GET /v1/notification-inbox` 列出，标记为已读并删除。文本在列出时按读者的语言渲染。条目保留 `notify.inbox_days`（默认 90）天。
- **用量。**每个最终状态都会计入 `notify_usage_daily`；短信条数按文本计算（GSM 160/153，UCS-2 70/67）。保留 `notify.usage_days`（默认 400）天。

### 主题、广播和定时

- **主题。**平台按应用在主题中添加和移除用户（`sub`）；未知的主体会在响应中列出，不会被创建。用户可以列出自己的主题并退出其中一个。主题键遵循类别键的规则。
- **接收人。**一次发送必须且只能有 `targets`（最多 100 个）、`topic` 或 `audience` 之一：`customers`（组织的所有请求方身份）或 `staff`。
- **展开。**主题和人群发送立即返回 `scheduled: true` 和全为零的计数；发送任务在后台每步展开 500 人，因此大人群不会占住请求或长事务。偏好、策略和降级按人生效，与直接发送相同。
- **定时。**`send_at`（RFC 3339，最多提前 30 天）让整次发送等到该时间；过去的时间或空值表示立即发送。
- **取消。**`notification-cancellations` 按 ID 或 `client_ref` 把排队中的投递标记为 `canceled`，并停止尚未完成的展开或定时。已被接受的投递不会撤回。再次取消返回 `already: true`。

### 策略

- **范围。**运营方设置平台默认值（租户 0）；组织设置自己的策略。组织留空的每个字段继承默认值；默认值为空表示不限制。控制台显示组织自己的策略和实际生效的策略。
- **免打扰时段**只作用于营销类别。落在其中的投递等到时段在该用户的时区结束（时区取自设备，否则取策略的 `time_zone`，否则为 UTC），不消耗尝试次数；如果时段持续到投递过期之后，则以 `quiet_hours` 记为 `skipped`。事务类类别不受影响。
- **`marketing_daily`** 按人、渠道和 UTC 日限制营销通知数量；推送到多台设备只算一次。超出上限：`skipped`，原因 `capped`。
- **`sms_daily`** 按组织和 UTC 日限制短信数量，适用于所有类别：`skipped`，原因 `tenant_cap`。
- **`sends_per_minute`** 限制每个组织的平台发送次数；超出时发送返回 429 和 `Retry-After: 60`，不保存任何内容。
- 每次策略和主题变更都会记入审计（实体 `policy`、`topic`）。

## 接口

| 方法和路径 | 调用方 | 用途 |
|---|---|---|
| `POST /v1/platform/notifications` | 平台，`act: notify` | 向最多 100 个接收人发送 |
| `POST /v1/platform/notification-queries` | 平台，`act: notify.read` | 按通知 ID 或 `client_ref` 查询状态，包含各状态的数量和每个接收人的结果 |
| `POST /v1/platform/notification-categories` | 平台，`act: notify.category` | 创建、修改或停用一个类别 |
| `POST /v1/platform/notification-preferences` | 平台，`act: notify.preference` | 代用户修改偏好 |
| `GET /v1/notification-preferences?app=` | 已登录用户 | 类别列表，含本地化名称、状态和是否锁定 |
| `PUT /v1/notification-preferences/{app}/{category}` | 已登录用户 | 开关一个类别（`*` 表示所有营销类别）；请求体 `{enabled, channel}`，`channel` 为 `push`、`sms`、`email`、`whatsapp` 或 `*`（默认） |
| `GET /v1/notification-inbox` | 已登录用户 | 一个应用的收件箱，最新的在前，附未读数；`unread=true` 只列未读 |
| `POST /v1/notification-inbox/read` | 已登录用户 | 把指定条目（`ids`）或全部（`all`）标记为已读 |
| `DELETE /v1/notification-inbox/{id}` | 已登录用户 | 删除一条 |
| `POST /v1/platform/notification-contacts` | 平台，`act: notify.contact` | 设置或清除用户的手机号、邮箱和语言 |
| `POST /v1/platform/notification-templates` | 平台，`act: notify.template` | 创建、修改或停用模板；`shared` 只接受运营方提交 |
| `POST /v1/platform/notification-suppressions` | 平台，`act: notify.suppression` | 屏蔽或解除屏蔽一个地址 |
| `POST /v1/platform/notification-topics` | 平台，`act: notify.topic` | 在主题中添加或移除用户 |
| `GET /v1/notification-topics?app=` | 已登录用户 | 该用户的主题 |
| `DELETE /v1/notification-topics/{app}/{topic}` | 已登录用户 | 退出一个主题 |
| `POST /v1/platform/notification-cancellations` | 平台，`act: notify.cancel` | 按 ID 或 `client_ref` 取消一条通知 |
| `POST /v1/platform/notification-policies` | 平台，`act: notify.policy` | 设置组织的策略；`shared`（默认值）只接受运营方提交 |
| `GET /v1/console/notification-policy` | 组织管理员 | 自己的策略、实际生效的策略和平台默认策略 |
| `GET /v1/console/notification-usage` | 组织管理员；运营方可选任一组织或 `*` | 按渠道、服务商和地区的每日用量 |
| `/v1/notification-callbacks/…`、`/v1/notification-unsubscribe` | 服务商；邮件收件人 | 送达回执和退订，见上文 |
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
| 异常 | 未知应用或类别：400。未知接收人：在响应中列出。没有设备：记为 skipped。请求的渠道未配置：503（推送到未配置的应用：400）。每分钟发送过多：429。服务商不可达：重试，之后记为 rejected。内容或断言过大：400 |
| 审计 | `notify_audit_events`，以及上文的尝试记录和发送记录 |
| 删除和保留 | 超过保留设置后物理删除；设备在退出登录、撤销、令牌无效或 90 天后删除；联系方式和收件箱在撤销时删除 |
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
| 配置 | `IM_PUSH_CONFIG`（应用）；运行时设置 `notify.record_days`（`IM_NOTIFY_RECORD_DAYS`，30）、`notify.im_record_days`（`IM_NOTIFY_IM_RECORD_DAYS`，7）、`notify.audit_days`（`IM_NOTIFY_AUDIT_DAYS`，180）、`notify.inbox_days`（`IM_NOTIFY_INBOX_DAYS`，90）、`notify.usage_days`（`IM_NOTIFY_USAGE_DAYS`，400），范围 0–3650；`notify.address_hourly`（`IM_NOTIFY_ADDRESS_HOURLY`，10，范围 1–1000）；可在控制台修改 |
| 状态 | 没有设备的投递记为 `skipped`，不会一直停在排队状态 |
| 核心流程影响 | IM 消息和来电推送移入本模块，行为不变 |
| 现有数据影响 | 复制设备，排队任务留给上一版本处理；旧表保留一个版本 |
| 外部服务依赖 | APNs、FCM；阿里云短信、OneWaySMS、HTTP 邮件网关、WhatsApp Cloud API |
| 兼容性 | 兼容升级 |
| 冲突 | 目前没有已知冲突 |
| 可测试性 | `internal/notify` 单元测试（配置、APNs 和 FCM 载荷、语言选择、内容校验；地址、路由、模板、OneWaySMS、阿里云签名、WhatsApp、邮件网关、回执解析、退订令牌）；`TestNotificationSchedulingMySQL`（取消、定时、主题和退出、主题降级、客户广播、营销和短信上限、免打扰时段、事务类绕过、每分钟发送数、策略查看和审计）；`TestNotificationChannelsMySQL`（短信、邮件、WhatsApp、收件箱、降级、回执、屏蔽名单、退订、按地址限频、用量、撤销）；`TestBusinessNotificationsMySQL`（类别、发送、幂等、投递、状态、偏好、记录、隔离、退出登录、撤销、审计、保留）；`TestPushDevicesMySQL` 和 `TestCallMySQL`（IM 提醒、重试、无效和更换的令牌、两个发送任务） |
| 验收追溯 | P1c 控制台页面在该步骤之前设计 |
| 响应式交付 | P1c 控制台页面：桌面为表格，平板为可折叠筛选，手机为卡片；用 1440、900 和 390 px 截图评审 |
| 精度 | 上文的限制和默认值均以数字给出 |
