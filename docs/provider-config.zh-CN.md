# 在控制台配置服务商

[English](provider-config.md)

状态：决策 D1–D8 已于 2026-12-14 由用户确认；C1 已在 v2.2.0 发布；C2–C4 待做（事项 42，ADR-3）。

## 需求与决策

用户于 2026-12-14 要求在网页上配置短信、邮件、推送、S3 存储和其他服务商，“而不是每次都改文件再重启”。

| # | 问题 | 决策 |
|---|---|---|
| D1 | 谁来配置 | 仅平台运营，整个平台一套配置。各表保留 `tenant_id` 列（目前为 0），以后按组织配置账号时无需破坏性迁移。 |
| D2 | 现有变量和文件 | 继续有效；升级不会破坏任何东西。它们是每一项的初始值（D7）。 |
| D3 | 切换 S3 | 每个已存储的文件记录它所在的存储。新上传写入当前启用的存储；旧文件仍从原存储读取。不做批量复制。 |
| D4 | 发布 | 通知先作为 v2.1.0 发布；本功能是下一个版本。 |
| D5 | 发送策略 | 运营在控制台编辑平台默认策略。各组织仍通过 `notify.policy` 设置自己的策略。 |
| D6 | 留在控制台之外的配置 | 数据库 DSN、Redis、`IM_SETTINGS_KEY`、监听地址、`IM_OPERATOR_TENANT`、时区、`IM_WEB`/`IM_API_DOCS`。服务端读取数据库之前就需要它们，或者它们改变的是进程本身。 |
| D7 | 变量与控制台值的优先级 | **控制台优先于环境变量**，与运行时设置已有的规则相同（`internal/settings/store.go:194-202`）：变量或文件是初始值，控制台的修改覆盖它，“重置”恢复它。必须锁定某些类型的部署在 `IM_CONSOLE_LOCK` 中列出它们（如 `push,storage`）；这些类型显示为只读。用户 2026-12-14。 |
| D8 | 平台 JWKS 和商品目录地址 | 保留在环境变量中：`IM_PLATFORM_JWKS_URL` 会把整个服务端切换到平台模式（初始化码、访客登录、访客访问），这是部署决策，而不是更换服务商。用户 2026-12-14。 |

## 现状

每个服务商都在启动时读取一次，保存在普通字段中（2026-12-14 盘点）：

| 类型 | 目前来源 | 密钥 | 热切换的障碍 |
|---|---|---|---|
| 推送应用（APNs、PushKit、FCM） | `IM_PUSH_CONFIG` 文件；密钥和凭据文件按路径引用 | 有，在文件中 | 普通 map `notify.Service.apps`；FCM 令牌源绑定在启动上下文上 |
| 短信（阿里云、OneWaySMS）、路由 | `IM_PUSH_CONFIG` 的 `sms` | 有 | 普通字段 `sms`、`smsRoutes`、`keys` |
| 邮件网关（通知） | `IM_PUSH_CONFIG` 的 `email` | 有 | 普通字段；退订密钥由其令牌派生，换新令牌会使所有已发出的链接失效 |
| WhatsApp | `IM_PUSH_CONFIG` 的 `whatsapp` | 有 | 普通字段 |
| 客服邮箱（收信和发信） | `IM_MAIL_CONFIG` | 有 | 只有启动时存在邮箱才注册收信路由；`DeliverEmail` 只在有该文件时启动 |
| S3 | `IM_S3_*` | 有 | 普通字段；清理和归档任务只在启动时有端点才启动；文件记录上没有存储列 |
| 通话（Agora） | `IM_RTC_CONFIG` 或 `IM_AGORA_*` | 有 | 普通 `*rtc.Registry`；进行中的通话保留原服务商 |
| GeoIP | 运行时设置 | 两个 | 已经支持热更新（`geoManager.Apply`），是要沿用的模式 |

## 设计

### 存储

迁移 00006（00005 已在 v2.1.0 发布并锁定）。

| 表 | 用途 | 关键列 |
|---|---|---|
| `provider_configs` | 每个类型和名称一份文档 | 主键 `(tenant_id, kind, name)`；`kind` 枚举 `push_app`、`sms`、`sms_routes`、`email`、`whatsapp`、`mailbox`、`storage`、`rtc`；`document` JSON，其中密钥字段逐个加密（AES-256-GCM，`IM_SETTINGS_KEY`，附加数据 `kind/name/field`）；`disabled_at`；`revision`；`updated_at`、`updated_by` |
| `provider_config_changes` | 审计 | `id`、kind、name、`old_document`、`new_document`（密钥显示为 `***`）、`reason`、`changed_at`、`changed_by`、`changed_by_login` |
| `object_storages` | 用过的每个存储 | `id`、`name`、端点、存储桶、区域、加密的密钥、`active_at`（只有一个启用）、`retired_at` |

`conversation_attachments`、`conversation_archives` 和 `object_deletions` 增加 `storage_id`（默认 0 = 来自 `IM_S3_*` 的存储，因此现有记录保持正确）。读取和删除访问该记录所在的存储；写入访问当前启用的存储。

推送需要的文件（APNs `.p8`、FCM 服务账号 JSON）在控制台上传，加密后保存在文档中，而不是保存路径。`IM_PUSH_CONFIG` 中的路径仍然有效。

### 应用修改

- 设置监视器已在每个副本上每 5 秒轮询一次 `runtime_setting_changes`。它同时监视 `provider_config_changes`，重新加载有变化的类型，并构建新的服务商对象。
- 每个使用方把服务商保存在 `atomic.Pointer` 中并整体替换。进行中的投递或请求使用开始时的对象完成。
- 目前只在有配置时才启动的任务（`DeliverEmail`、`CleanAttachments`、`RunArchive`）改为总是启动，未配置时不做任何事；收信路由总是注册，未知邮箱返回 404。
- 服务商已被删除的排队投递以 `channel_unconfigured` 结束，与现在相同。
- 退订密钥改为一次生成并加密保存的随机密钥（`notify.unsubscribe_key`），因此更换邮件网关不再使链接失效。用旧的派生密钥签名的链接在 90 天内仍然有效。
- FCM 令牌源使用服务商对象自己的后台上下文，并随对象一起停止。

### 控制台

新增运营页面**集成配置**（`/console/integrations`），每种类型一个标签页：

- 每种类型一个表单，密钥字段只写（显示“已设置”/“未设置”，输入新值即替换），`.p8` 和 JSON 密钥使用文件选择器。
- 每项显示来源标记：控制台、环境变量、默认值；“重置”恢复环境变量的值（D7）。
- 每项都有**测试**按钮：向设备令牌推送，向号码发送短信或 WhatsApp，发送一封邮件，对测试对象做 S3 写入/读取/删除，生成 Agora 令牌。测试结果会显示并记入审计；测试不保存任何内容。
- 保存时要求填写原因（与运行时设置相同），并用 `revision` 处理并发修改。
- 每种类型都有变更记录。
- 通知的**策略**标签页可以编辑平台默认策略（D5）。

### API

| 方法和路径 | 调用方 | 用途 |
|---|---|---|
| `GET /v1/console/integrations` | 运营管理员 | 每种类型及其各项、来源和版本；密钥显示为 `{set: true}` |
| `PUT /v1/console/integrations/{kind}/{name}` | 运营管理员 | 创建或替换；请求体 `{document, revision, reason}`；省略的密钥字段保持原值 |
| `DELETE /v1/console/integrations/{kind}/{name}` | 运营管理员 | 删除（或重置为环境变量的值） |
| `POST /v1/console/integrations/{kind}/{name}/test` | 运营管理员 | 用提交的（未保存的）文档运行测试 |
| `GET /v1/console/integrations/changes` | 运营管理员 | 审计，分页 |
| `PUT /v1/console/notification-policy` | 运营管理员 | 平台默认策略 |

### C1 实施说明

C1 实施中确定了设计未定的内容，或与设计有出入的地方：

- `provider_configs.kind` 另有 `secret`，用于服务端为自己生成的值：退订密钥是 `secret`/`notify.unsubscribe_key` 这一行，在设置了 `IM_SETTINGS_KEY` 时首次启动生成，从不列出。没有 `IM_SETTINGS_KEY` 时，链接仍用从网关令牌派生的密钥签名。用派生密钥签名的链接在该行 `updated_at` 之后 90 天内仍被接受。
- `provider_config_changes` 有 `tenant_id`、`action`（`save`、`disable`、`reset`、`test`）和 `result`（测试结果和地址末尾）。`revision` 是该项最近一次非测试变更的 ID，与运行时设置相同；`provider_configs.revision` 保存写入该行的变更 ID。
- 短信分为两种类型：每个服务商一项的 `sms`，以及保存路由的 `sms_routes`（`default`）。在路由存在之前保存的服务商不发送。
- 每个短信服务商和邮件网关都有自己的 `callback_key`，这是一个密钥字段。控制台保存时如果没有它或为 `""`，就会生成（32 个随机字节，base64url）；`"callback_key": {"rotate": true}` 替换它，各副本应用变更后旧地址立即失效。审计中该密钥显示为 `***`。`GET /v1/console/integrations` 为这些项返回 `report_path`，即带密钥的回执地址路径，控制台在前面加上自己的源地址，供运营复制；其他密钥仍然隐藏。短信回执地址为 `/v1/notification-callbacks/sms/{provider}/{key}`，只匹配该服务商的投递。
- 控制台保存 `sms_routes` 时如果省略 `IM_PUSH_CONFIG` 的共享 `callback_key`，则保留它（v2.1.0 的地址 `/v1/notification-callbacks/onewaysms/{key}` 和 `/aliyun/{key}`，现已弃用）；控制台不再编辑它。没有自己密钥的环境变量服务商需要这个共享密钥。
- 停用和启用是 `PUT` 的 `disabled` 标志；停用的项即使环境变量中有也会被排除。
- `IM_CONSOLE_LOCK` 接受 `push`、`sms`（含其路由）、`sms_routes`、`email`、`whatsapp`，以及已预留的 `mailbox`、`storage`、`rtc`。被锁定的类型对保存和重置返回 409，在解除锁定前其已保存的控制台值被忽略。测试仍然允许。
- 控制台文档携带密钥内容（`apns.key`、`fcm.credentials`），拒绝文件路径，因此控制台不能让服务端读取它自己的文件。
- 被替换的服务商在替换一分钟后停止后台工作（FCM 令牌刷新、空闲连接），这比任何一次服务商调用都长。

## 阶段

| 阶段 | 范围 |
|---|---|
| C1 | 表、加密、监视器、集成配置页面框架；通知服务商（推送应用、短信及路由、邮件网关、WhatsApp）；退订密钥；可编辑的默认策略 |
| C2 | 客服邮箱（收信和发信） |
| C3 | 带 `storage_id` 的对象存储、切换和测试 |
| C4 | 通话（Agora）；可信代理列表改为运行时设置 |

每个阶段都随测试和验收一起交付；除非用户要求提前发布，否则在 C1–C4 之后发布。

## 评审

| 维度 | 内容 |
|---|---|
| 依据 | `internal/settings/{catalog,store}.go`、`cmd/7link-im/{main,console,geoip}.go`、`internal/notify/{notify,providers}.go`、`internal/support/{inbound_email,outbound_email,attachments,archive,identity,platform,catalog}.go`、`internal/storage/objects.go`、`00001_schema.sql` |
| 范围 | 包含：上述类型。不包含：按组织配置账号（D1）、平台地址（D8）、启动配置（D6）、`IM_SETTINGS_KEY` 的密钥轮换 |
| 上线 | 迁移 00006；没有控制台值时一切行为与 v2.1.0 相同 |
| 流程 | 配置项：不存在 → 已保存 → 停用 ↔ 启用 → 删除；存储：启用 → 退役（仍可读）→ 没有记录引用时才删除 |
| 异常 | 没有 `IM_SETTINGS_KEY`：页面只读并附说明（保存返回 409）。测试失败：显示服务商的错误码，不保存任何内容。文档无法解密：跳过、记录日志、显示为损坏 |
| 审计 | `provider_config_changes` 记录原因和操作人；密钥从不写入日志 |
| 权限 | 仅运营管理员；其他人返回 403；密钥从不返回 |
| 校验 | 与现有文件加载器（`notify.loadSMS` 等）相同的检查：需要时密钥至少 32 个字符，除 localhost 外必须是 https 地址，路由必须指向已知服务商 |
| 字段依赖 | 短信路由引用已有的短信服务商；只有一个启用的存储；推送应用密钥需要对应的团队 ID 和密钥 ID |
| 状态操作 | 保存、测试、停用、启用、删除、重置；每项都记入审计 |
| 本地化 | 页面提供 zh-CN、en-US、ms-MY，键相同 |
| 数据模型 | 见上文 |
| 时间审计 | 每个 `xx_at` 都有 `xx_by` |
| 索引 | 上述主键；变更按 `(kind, changed_at)` |
| 配置 | 控制台密钥需要 `IM_SETTINGS_KEY`；`IM_CONSOLE_LOCK`（D7） |
| 核心流程影响 | 发送、邮件和附件通过原子指针读取服务商 |
| 现有数据影响 | 现有记录的 `storage_id` 为 0 |
| 服务商依赖 | 不变 |
| 兼容性 | 兼容升级 |
| 可测试性 | 每种类型的单元测试（校验、加密、在负载下用 `-race` 测试替换）；MySQL 测试：在一个服务实例上保存，在第二个实例上通过监视器看到生效；S3 切换后新旧文件都可读；控制台页面在 1440、900 和 390 px 的截图 |
| 响应式交付 | 手机上表单纵向排列；表格变为卡片 |
