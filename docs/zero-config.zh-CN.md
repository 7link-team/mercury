# 零配置租户

[English](zero-config.md)

用户在 2026-12-09 提出：

- 为什么每个商家都要在 `IM_REQUESTER_CONFIG` 里写一条，平台可能有 1 万个商家；
- 能自动完成的全部自动完成，要最简单易用；
- 只配置数据库、存储、Agora key 这类基础设施，其余参数一律默认 + 可选；
- 用户、商家、平台、会话尽可能自动管理，不要冷启动配置和大量初始化。

本页定义运维人员还需要配置什么，以及租户、员工和访客如何在无人注册的情况下自动产生。

## 现状：一次部署需要人工做什么

| 现在的步骤 | 粒度 | 人要做什么 | 问题 |
|---|---|---|---|
| `7link-im provision <slug> <name>` | 每个租户 | 为每个商家运行一次命令行 | 1 万个商家就是 1 万次 |
| `IM_REQUESTER_CONFIG` 文件：每租户一个密钥、`merchant_tenants` 关联、`require_routed_requesters` | 每个租户 | 编辑 JSON，分发到每个副本，重启 | 所有商家的密钥都在文件里；每加一个商家重启一次；文件上限 64 KB |
| 会话和关联中的 `queue_id` | 每个队列 | 从控制台复制生成的 ID 到接入方后端 | 后端必须知道 IM 内部 ID |
| `7link-im bootstrap-admin` 加 `IM_BOOTSTRAP_PASSWORD` | 每个租户 | 用命令行建第一个管理员 | 每个租户一次，之后每个员工还要邀请、设密码 |
| 员工账号密码、邀请 | 每个员工 | 管理员逐个邀请 | 商家员工在平台里本来就有账号 |
| `IM_OPERATOR_TENANT` | 每个部署 | 指定运营租户 | 多一个变量 |
| `IM_SETTINGS_KEY` | 每个部署 | 生成 32 字节密钥 | 多一个密钥，不配就不能保存任何密文设置 |
| `IM_RTC_CONFIG` 的 `tenants` 列表 | 每个租户 | 列出允许通话的租户 | 新商家在改文件前都不能通话 |
| `7link-im migrate` | 每次发版 | 部署前手动迁移 | 每次升级多一步 |

## 决定

平台后端和 IM 之间只用一个密钥连接。平台后端用自己的标识指明租户、队列、员工和访客，IM 在第一次用到时自动创建不存在的对象。

```mermaid
sequenceDiagram
  autonumber
  participant SB as 平台后端（Spring Boot）
  participant IM as 7link-IM
  participant DB as MySQL
  SB->>IM: POST /v1/platform/requester-sessions<br/>Bearer IM_PLATFORM_KEY<br/>{tenant: "shop-7", tenant_name: "Kedai 7", queue: "售后", kind, subject, …}
  IM->>DB: 租户 shop-7 不存在 → 创建，并建默认队列
  IM->>DB: 队列“售后”不存在 → 创建
  IM->>DB: 访客身份 → 创建或更新
  IM-->>SB: {token, expires_at}
  SB->>IM: POST /v1/platform/staff-sessions<br/>{tenant: "shop-7", subject: "member-23", name, role: "admin"}
  IM->>DB: 员工身份不存在 → 创建坐席账号
  IM-->>SB: {token, expires_at}
```

### 需要配置的

| 类别 | 变量 | 是否必需 |
|---|---|---|
| 数据库 | `IM_MYSQL_DSN`，可选 `IM_MYSQL_TLS_CA_FILE` | 必需 |
| 平台连接 | `IM_PLATFORM_KEY`（不少于 32 个字符，与平台后端共用） | 接入平台时必需 |
| 实时 | `IM_REDIS_URL` | 多副本时必需 |
| 存储 | `IM_S3_ENDPOINT`、`IM_S3_BUCKET`、`IM_S3_ACCESS_KEY`、`IM_S3_SECRET_KEY`（`IM_S3_REGION`、`IM_S3_SESSION_TOKEN` 可选） | 附件和归档需要 |
| 语音 | `IM_AGORA_APP_ID`、`IM_AGORA_APP_CERTIFICATE` | 通话需要 |
| 推送 | `IM_PUSH_CONFIG`（APNs 密钥、FCM 凭证） | 移动端提醒需要 |
| 邮件 | `IM_MAIL_CONFIG`（网关地址和令牌） | 邮件渠道需要 |

其余都是有默认值的运行时设置，需要时在控制台修改。环境变量里不再有任何按租户的配置。

### 改为自动的

1. **启动时自动迁移。** 每个副本在对外服务前，在 goose 锁下执行待执行的迁移，其他副本等待。`7link-im migrate` 保留，但不再是部署步骤。
2. **首次启动即有平台租户。** 标识为 `platform`，不存在则创建。它的管理员就是运营人员，不再需要 `IM_OPERATOR_TENANT`；若设置了，仍以它为准。
3. **商家租户首次使用时创建。** 任何指明租户标识的平台调用，在租户不存在时按 `tenant_name`（缺省用标识）创建它和默认队列。之后 `tenant_name` 变了就改名。这样创建的租户都隶属于平台租户。
4. **队列用名称，不用编号。** 平台调用传 `queue: "<名称>"`，该租户没有这个队列就创建。`queue_id` 仍然可用。
5. **员工来自平台单点登录。** `POST /v1/platform/staff-sessions {tenant, subject, name, role, queues}` 以平台的成员 ID 为键创建或更新员工账号并返回会话。`role` 为 `agent` 或 `admin`；`queues` 是要加入的队列名称。没有密码，没有邀请。平台把令牌放在 `#staff=` 片段里打开工作台。
6. **吊销跟随平台。** `POST /v1/platform/staff-sessions/revoke {tenant, subject}` 停用账号，并在所有副本上断开连接。访客吊销不变。
7. **商家联系平台客服无需关联。** 通过平台创建的租户都自动关联平台；店铺标识就是租户标识，显示名就是租户名称。任何商家的坐席都能看到“联系平台客服”。平台接待商家的队列由运行时设置 `platform.merchant_queue` 指定（默认为平台默认队列）。
8. **配置了 Agora 密钥，所有租户就能通话。** 控制台可以按租户关闭。需要多个提供方或版本时，`IM_RTC_CONFIG` 仍然可读。
9. **设置加密密钥自动派生。** 对 `IM_PLATFORM_KEY` 做 HKDF-SHA256，标签 `7link-im settings v1`。若设置了 `IM_SETTINGS_KEY`，仍以它为准。轮换平台密钥时，同时提供 `IM_PLATFORM_KEY` 和 `IM_PLATFORM_KEY_PREVIOUS` 的第一次启动会把已存的密文重新加密。
10. **其他一律默认。** `IM_REDIS_PREFIX` 默认 `7link-im`；监听地址、实时限流、排队和归档设置本来就有默认值。

### 没有平台后端时

只使用访客渠道的部署不需要平台密钥。首次启动且没有任何管理员时，控制台只在 `127.0.0.1` 上显示一次性初始化表单：填写第一个管理员和密码。`bootstrap-admin` 命令保留给脚本化安装。

## 范围

包含：

1. 平台接口：`POST /v1/platform/requester-sessions`、`POST /v1/platform/requester-sessions/revoke`、`POST /v1/platform/staff-sessions`、`POST /v1/platform/staff-sessions/revoke`、`GET /v1/platform/tenants`（分页，用于对账）、`PATCH /v1/platform/tenants/{slug}`（`name`、`disabled`）。全部使用 `Authorization: Bearer IM_PLATFORM_KEY`，按副本限流。
2. 租户、默认队列、命名队列、访客身份和员工身份的按需创建，并发首次调用下保持幂等。
3. 工作台通过 `#staff=` 片段登录；密码登录表单保留给密码账号。
4. 启动时迁移、平台租户、派生设置密钥、默认 Agora 路由、`platform.merchant_queue`。
5. 无管理员且未设置平台密钥时的本机初始化表单。
6. 以平台密钥为主线重写 Spring Boot 接入指南、帮助中心、README 和 API 参考；按租户配置文件仅作为旧方式说明。

不包含：

- 一个部署服务多个平台。一个部署服务一个平台及其商家。
- 计费、套餐和按租户配额。
- 把现有 `IM_REQUESTER_CONFIG` 租户自动迁移过来：两种方式都继续可用（见兼容性）。

## 流程

| 状态 | 进入方式 | 离开方式 |
|---|---|---|
| 租户：不存在 | — | 第一次被平台调用指明 → 启用 |
| 租户：启用 | 创建，或 `PATCH disabled=false` | `PATCH disabled=true` → 停用 |
| 租户：停用 | `PATCH disabled=true` | `PATCH disabled=false` → 启用 |
| 员工：不存在 | — | 第一次员工会话 → 启用 |
| 员工：启用 | 员工会话 | 员工吊销 → 停用 |
| 员工：停用 | 员工吊销 | 平台再次签发员工会话 → 重新启用 |

非法转换：

- 为已停用租户申请会话：403，不创建任何东西。
- 平台租户不能通过接口停用或改名。
- 指明平台租户的员工会话只能是平台自己的员工；商家永远不是平台租户的管理员（由平台后端判断，IM 只接受调用）。

## 评审维度

| 维度 | 决定 |
|---|---|
| 实测依据 | 见“现状”：现在有 9 个人工步骤，其中 3 个按租户重复。 |
| 范围 | 见“范围”。 |
| 上线 | 一次发版完成。现有部署保留 `IM_REQUESTER_CONFIG`、员工密码和 `IM_SETTINGS_KEY`；设置 `IM_PLATFORM_KEY` 后平台接口与它们并存。 |
| 流程 | 见“流程”。 |
| 异常 | 密钥错误：401。标识或名称无效：400 并指出字段。租户已停用：403。两个首次调用同时到达：标识、队列名称和 subject 上的唯一键保证一个插入成功，另一个读取它。迁移锁被崩溃的副本持有：goose 锁过期后下一次启动继续。 |
| 审计 | `tenants.created_at/created_by`（0 = 平台接口）、`disabled_at/disabled_by`。员工身份记录 `created_at/by`、`updated_at/by`、`disabled_at/by`。平台调用日志记录租户和 subject，从不记录密钥。 |
| 删除与保留 | 接口不提供删除；停用保留数据。保留期遵循 `archive.retention_months`。 |
| 访问控制 | 平台密钥可在任何租户操作，与现在所有租户密钥合起来的权限相同。它绝不下发到浏览器或 App。员工令牌携带平台调用给出的租户和角色。运营人员是平台租户的管理员。 |
| 计算 | 设置密钥 = HKDF-SHA256(IM_PLATFORM_KEY, 空盐, info "7link-im settings v1")，32 字节。 |
| 模式 | 平台模式（设置了密钥）和独立模式（未设置）。两种模式都可以有密码账号。 |
| 字段依赖 | 商家访客省略 `shop` 时默认为租户标识。员工会话的 `queues` 只对 `agent` 和 `admin` 有效。 |
| 状态操作 | 停用租户会结束其会话并拒绝新会话；会话记录对运营人员仍可读。 |
| 校验 | 标识 `^[a-z0-9][a-z0-9-]{0,62}$`；租户和队列名称 1–160 个字符；subject 1–128；role 为 `agent`/`admin`；每次调用最多 20 个队列名称。 |
| 数据模型 | `tenants` 增加 `platform_tenant_id BIGINT NULL`、`created_by`、`disabled_at NULL`、`disabled_by`。新表 `staff_identities(tenant_id, subject_key BINARY(32), actor_id, subject VARCHAR(128), display_name VARCHAR(160), created_at, created_by, updated_at, updated_by, disabled_at NULL, disabled_by, PK (tenant_id, subject_key), UNIQUE (tenant_id, actor_id))`。`support_queues` 在重名加后缀后增加 `UNIQUE (tenant_id, name)`。 |
| 时间审计 | 上述每个 `xx_at` 都有对应的 `xx_by BIGINT NOT NULL DEFAULT 0`。 |
| 索引 | `tenants_slug_uq`（已有）、新增唯一键 `support_queues (tenant_id, name)`、`staff_identities` 主键和 actor 唯一键。 |
| DDL | 新表，加上 `tenants` 的 `ADD COLUMN …, ALGORITHM=INSTANT`；队列唯一键在把重名改为“名称 (2)”之后在线 `ADD UNIQUE`。 |
| 本地化 | 默认队列名称、初始化表单、工作台员工登录提示、控制台租户状态、帮助中心，覆盖 zh-CN、en-US 和 ms-MY。 |
| 配置 | 见“需要配置的”。新增运行时设置 `platform.merchant_queue`。不再必需：`IM_REQUESTER_CONFIG`、`IM_OPERATOR_TENANT`、`IM_SETTINGS_KEY`、`IM_BOOTSTRAP_PASSWORD`、`IM_RTC_CONFIG` 的租户列表、`IM_REDIS_PREFIX`，以及 `migrate` 和 `provision` 步骤。 |
| 状态 | 见“流程”。 |
| 核心流程影响 | 访客会话增加平台密钥路径。员工增加单点登录会话。商家联系平台客服不再需要关联。 |
| 存量数据影响 | 现有租户不变，在平台调用指明它之前不关联平台。迁移会给同一租户内的重名队列加后缀。 |
| 外部依赖 | Agora 密钥改从环境变量读取，不再依赖 RTC 文件。 |
| 兼容性 | `IM_REQUESTER_CONFIG`、按租户密钥、`queue_id`、密码、邀请、`bootstrap-admin`、`provision`、`migrate`、`IM_OPERATOR_TENANT`、`IM_SETTINGS_KEY` 和 `IM_RTC_CONFIG` 全部继续可用。 |
| 冲突 | 同一租户同时出现在 `IM_REQUESTER_CONFIG` 和平台调用中：两种凭证都有效。队列名称与现有队列相同：复用。 |
| 可测试性 | Go + MySQL：首次调用创建租户、队列和身份；50 个并发首次调用各只创建一份；停用租户拒绝；员工会话创建、更新和吊销；商家坐席无需关联即可联系平台；设置密钥派生和重新加密；双副本启动迁移；旧配置文件仍可用。浏览器：B2B2C 测试改为只用平台密钥。 |
| 验收追溯 | 范围中的每一项都对应上面的测试。 |
| 响应式交付 | 初始化表单和员工登录复用现有登录布局。 |
| 精度 | 无。 |
