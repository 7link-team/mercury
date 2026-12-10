# 零配置多租户

[English](zero-config.md)

2026-12-09 用户提出：

- 一个平台可能有 1 万个商家，为什么每个商家都要在 `IM_REQUESTER_CONFIG` 里登记一条；
- 能自动完成的全部自动完成，越简单越好；
- 只配置数据库、存储、Agora 密钥这类基础设施，其余参数全部有默认值、可选；
- 用户、商家、平台、会话尽量自动管理，不要冷启动配置，也不要批量初始化。

当天确认的决定：

1. **信任方式**：不用共享密钥。平台用自己的私钥签发短时断言（assertion），IM 用平台 JWKS 地址上的公钥验证，和企业单点登录（OIDC）的做法一样。
2. **租户**在断言第一次提到它时自动创建，标识通常是雪花 ID。
3. **员工**通过平台登录，在 IM 里没有密码。
4. **一个部署服务一个平台**，但组织类型开放：平台、商家、代理、物业管理处以及以后的任何类型，层级不限。员工职位同样开放。
5. **独立部署**时，第一位管理员通过一次性的初始化表单创建。
6. **上级组织**只能看到直属下级的统计，看不到会话内容。

## 依据：现在部署需要做什么

| 现有项 | 粒度 | 需要人做的事 | 问题 |
|---|---|---|---|
| `7link-im provision <slug> <name>` | 每个租户 | 为每个商家执行一次命令行 | 1 万个商家就是 1 万条命令 |
| `IM_REQUESTER_CONFIG` 文件：每个租户一个密钥，加 `merchant_tenants` 关联 | 每个租户 | 编辑 JSON，分发到每个副本，再重启 | 所有商家的密钥都在一个文件里；每加一个商家重启一次；64 KB 上限；文件或任一请求泄露就暴露密钥 |
| 会话里的 `queue_id` | 每个队列 | 把生成的 ID 抄到接入方后端 | 后端必须知道 IM 内部 ID |
| `bootstrap-admin` 加 `IM_BOOTSTRAP_PASSWORD`，然后邀请、设密码 | 每个租户、每个员工 | 用命令行建第一个管理员，再逐个邀请坐席 | 商家员工在平台上已经有账号 |
| 请求方 `kind` 只有 `customer` 和 `merchant` | — | — | 区分不了代理、物业、业主 |
| `IM_OPERATOR_TENANT` | 每个部署 | 指定运营方租户 | 多一个变量 |
| `IM_RTC_CONFIG` 的 `tenants` 映射 | 每个租户 | 列出允许通话的租户 | 新商家在文件更新前都不能语音 |
| `7link-im migrate` | 每次发布 | 部署前先跑迁移 | 每次升级多一个手工步骤 |

## 决定

### 需要配置的

| 类别 | 变量 | 是否必需 |
|---|---|---|
| 数据库 | `IM_MYSQL_DSN`，可选 `IM_MYSQL_TLS_CA_FILE` | 是 |
| 平台 | `IM_PLATFORM_JWKS_URL`：平台公钥的 HTTPS 地址 | 接入平台时 |
| 实时 | `IM_REDIS_URL` | 多于一个副本时 |
| 存储 | `IM_S3_ENDPOINT`、`IM_S3_BUCKET`、`IM_S3_ACCESS_KEY`、`IM_S3_SECRET_KEY` | 需要附件和归档时 |
| 语音 | `IM_AGORA_APP_ID`、`IM_AGORA_APP_CERTIFICATE` | 需要通话时 |
| 推送 | `IM_PUSH_CONFIG` | 需要手机提醒时 |
| 邮件 | `IM_MAIL_CONFIG` | 需要邮件渠道时 |

其余参数都有默认值。`IM_SETTINGS_KEY` 仍然可选：不设时，敏感的运行时设置和现在一样从环境变量读取。

### 断言

平台后端每次调用都生成一个 JWT，用私钥签名（RS256、ES256 或 EdDSA），然后发给 IM。传输的内容里没有秘密：断言最多有效 5 分钟，写明受众，并且只能用一次。

```mermaid
sequenceDiagram
  autonumber
  participant SB as 平台后端
  participant J as 平台 JWKS 地址
  participant IM as 7link-IM
  participant DB as MySQL
  SB->>SB: 用私钥签发断言<br/>{act: requester, tenant: {id, name, type, parent}, sub, kind, queue}
  SB->>IM: POST /v1/platform/sessions {assertion}
  IM->>J: 获取公钥（有缓存，遇到未知密钥 ID 时刷新）
  IM->>IM: 校验签名、受众、有效期、是否已用过
  IM->>DB: 沿上级链创建缺少的租户、队列、身份
  IM-->>SB: {token, expires_at, handoff: {code, expires_at}}
  SB-->>SB: 把一次性交接码交给浏览器（#handoff=code），或把令牌交给 SDK
```

每个断言都带的声明：

| 声明 | 含义 |
|---|---|
| `aud` | `7link-im` |
| `iat`、`exp` | 签发和过期时间；`exp − iat` 不超过 300 秒 |
| `jti` | 唯一 ID，8–128 个字符；重放会被拒绝 |
| `act` | `requester`、`staff`、`revoke` 或 `tenant` |
| `tenant` | `{id, name, type, parent}`；`parent` 结构相同，层级不限 |

| `act` | 其他声明 | 作用 |
|---|---|---|
| `requester` | `sub`、`kind`（标签，如 `customer`、`resident`）、`name`、`org`（此人代表的组织）、`attributes`、`queue`（队列名称） | 请求方会话，1 小时 |
| `staff` | `sub`、`name`、`role`（`agent` 或 `admin`）、`position`（职位，如 `客服`、`物业管家`）、`queues`（队列名称） | 员工会话，8 小时；打开工作台（`/#handoff=<交接码>`），管理员也可打开控制台（`/console.html#handoff=<交接码>`） |
| `revoke` | `target`（`requester` 或 `staff`）、`sub`、`org` | 结束该身份的会话和连接；员工被停用，直到下一次 `staff` 断言。被 IM 管理员停用的员工保持停用。 |
| `tenant` | `disabled`（true 或 false） | 停用或恢复租户；停用的租户会封锁其下所有层级的组织 |

### 自动完成的事

1. **启动时自动迁移**，沿用现有的 MySQL 迁移锁。`7link-im migrate` 仍可使用；服务账号没有改表权限时，设 `IM_AUTO_MIGRATE=off` 关闭启动迁移。
2. **组织在第一次使用时创建**，`tenant.parent` 里缺少的上级一并创建。之后的断言如果名称、类型或上级不同，就更新它们；省略的名称、类型或上级保持原值，没有名称的新组织用 ID 作名称。会形成环的上级链会被拒绝。没有 `queue` 的请求方和现在一样进入组织的公共等待池，所有坐席都能看到。
3. **队列按名称指定**。不存在的队列在该租户里自动创建。旧接口仍然接受 `queue_id`。
4. **员工来自平台**。第一次 `staff` 断言创建账号；之后的断言更新名称、角色、职位，带 `queues` 时把队列成员关系设为正好这些队列。
5. **联系上级自动可用**。有上级的组织，其员工在工作台看到 **联系{上级名称}**。他们以请求方身份进入上级的公共等待池，请求方类型是本组织的类型，所属组织是本组织。`IM_REQUESTER_CONFIG` 里的关联仍然优先。
6. **运营方**是某一个组织的管理员：断言中第一个声明类型为 `platform` 的顶级组织（没有上级），或初始化表单创建的组织。除此之外不按组织在树中的位置推断。设置了 `IM_OPERATOR_TENANT` 时由它明确指定。
7. **上级管理员**可以在控制台查看任一直属下级：队列、等待、坐席和趋势，不含消息内容。
8. **语音**：设置 `IM_AGORA_APP_ID` 和 `IM_AGORA_APP_CERTIFICATE` 后，所有租户都能通话。需要多个服务商或版本时，`IM_RTC_CONFIG` 仍然优先。

### 不接平台时

没有 `IM_PLATFORM_JWKS_URL`、数据库里也没有管理员时，`/console.html` 显示一次性表单：组织名称和标识、管理员登录名和密码。每个副本启动时都在日志里打印同一个 12 位初始化码（`setup_code`）；表单始终要求填写它，在服务器本机访问也一样。管理员创建后，表单和初始化码一起消失。脚本化安装仍可使用 `bootstrap-admin`。

实现说明（2026-12-09）：设计最初只允许本机回环地址使用表单。网关转发每个请求时都带 `X-Forwarded-For`，容器部署永远看不到这个表单；因此改为 Jenkins、Grafana 采用的初始化码方式。后来本机访问的豁免也已取消，初始化码始终必填。

## 范围

包含：

1. 迁移 47：`tenants` 增加组织类型、上级和审计列；`actors` 增加 `position`；`staff_accounts` 增加 `display_name`；`requester_identities` 增加 `kind_label`；新表 `staff_identities`、`platform_assertions`、`setup_codes`。队列名称本来就按租户唯一（`queue_name`）。
2. 用标准库获取 JWKS 并验证 JWT（RS256、ES256、EdDSA）；缓存 10 分钟，遇到未知密钥 ID 时刷新，最多每 30 秒一次。
3. `POST /v1/platform/sessions`、`POST /v1/platform/revocations`、`POST /v1/platform/tenant-states`，请求体都是 `{"assertion": "<JWT>"}`。
4. 自动创建组织、上级、队列、请求方和员工身份；员工停用和恢复。
5. 工作台联系上级，推广现有的平台客服入口。
6. 控制台里的运营方和上级管理员。
7. 所有租户从环境变量使用 Agora。
8. 启动时迁移和第一位管理员的初始化表单。
9. 工作台和控制台显示员工名称、职位和请求方类型标签。
10. 围绕断言重写 Spring Boot 指南（Nimbus JOSE + JWT，Spring Security 已自带），三种语言的帮助中心和 README，API 参考。

不包含：

- 一个部署接多个平台。
- 计费、套餐和配额。
- 上级查看下级会话内容。

## 状态流转

| 状态 | 进入方式 | 离开方式 |
|---|---|---|
| 组织：不存在 | — | 被断言直接提到或作为上级提到 → 正常 |
| 组织：正常 | 创建，或 `disabled: false` 的 `tenant` 断言 | `disabled: true` 的 `tenant` 断言 → 停用 |
| 组织：停用 | `disabled: true` 的 `tenant` 断言 | `disabled: false` 的 `tenant` 断言 → 正常 |
| 员工：不存在 | — | 第一次 `staff` 断言 → 正常 |
| 员工：正常 | `staff` 断言 | `target: staff` 的 `revoke` → 停用 |
| 员工：停用 | `revoke`，或 IM 管理员停用 | 仅在 `revoke` 之后，下一次 `staff` 断言 → 正常；被 IM 管理员停用的保持停用 |

无效流转：

- 为停用的组织、或上级已停用的组织开会话：403，不创建任何东西。
- 把组织移到自己或自己的下级之下：400。
- 命令行或初始化表单创建的组织，不会被断言修改，除非断言提到它；那时它加入平台的层级。

## 评审维度

| 维度 | 决定 |
|---|---|
| 依据 | 见“依据”。 |
| 范围 | 见“范围”。 |
| 上线 | 一次发布。现有部署的所有机制照常工作；设置 `IM_PLATFORM_JWKS_URL` 后增加平台路径。迁移 47 在线执行。 |
| 流程 | 见“状态流转”。 |
| 异常 | JWKS 不可达：已缓存的公钥继续可用；没有缓存时返回 503。签名、受众、有效期错误或重放：401。声明无效或上级成环：400。组织停用：403。并发的首次断言：租户标识、队列名称和身份的唯一键保证只有一次插入成功，其余读取它。 |
| 审计 | `tenants.created_by`、`updated_at/by`、`disabled_at/by`（0 表示平台）。`staff_identities` 有 `created_at/by`、`updated_at/by`。每个断言都记录 `act`、租户、身份和 `jti`，从不记录令牌。 |
| 删除与保留 | 断言不删除数据；停用保留数据。已用过的 `jti` 在过期后删除。 |
| 访问控制 | IM 只保存公钥；数据库备份和配置都不能用来签名。员工令牌带有平台断言的租户、角色和职位。上级管理员只能读下级统计。 |
| 计算 | 层级深度不限；IM 逐级向上遍历，遇到重复即停止。 |
| 模式 | 平台模式（设置了 JWKS 地址）和独立模式。两种模式都可以有密码账号。 |
| 字段依赖 | 代表自己的人 `org` 为空。`queues` 只用于 `staff`。 |
| 状态动作 | 停用组织会结束它及其所有下级的会话，并拒绝新会话。 |
| 校验 | 组织 ID `^[a-z0-9][a-z0-9-]{0,62}$`；名称 1–160 个字符；类型和请求方标签 `^[a-z][a-z0-9_-]{0,31}$`；职位 1–64 个字符；`sub` 1–128；队列名称最多 20 个；断言最大 16 KB。 |
| 数据模型 | `setup_codes(id, code, created_at, created_by)`，第一位管理员创建前保留一行。`tenants` 增加 `kind VARCHAR(32) NULL`、`parent_id BIGINT NULL`、`origin ENUM('local','platform')`、`created_by`、`updated_at NULL/updated_by`、`disabled_at NULL/disabled_by`，索引 `(parent_id)`。`actors` 增加 `position VARCHAR(64) NULL`。`staff_accounts` 增加 `display_name VARCHAR(160) NULL`。`requester_identities` 增加 `kind_label VARCHAR(32) NULL`。`staff_identities(tenant_id, subject_key BINARY(32), actor_id, created_at, created_by, updated_at, updated_by, PK (tenant_id, subject_key), UNIQUE (tenant_id, actor_id))`。`platform_assertions(jti_hash BINARY(32) PK, expires_at, expires_by, KEY (expires_at))`。`support_queues` 保留原有唯一键 `queue_name (tenant_id, name)`。 |
| 时间审计 | 每个 `xx_at` 都有对应的 `xx_by BIGINT NOT NULL DEFAULT 0`。 |
| 索引 | `tenants (parent_id)`、两个新主键、`staff_identities (tenant_id, actor_id)`、`platform_assertions (expires_at)`。 |
| DDL | 加列用 `ALGORITHM=INSTANT`；上级索引用 `ALGORITHM=INPLACE, LOCK=NONE`。 |
| 本地化 | 联系上级按钮、职位和类型标签、初始化表单、控制台下级选择、帮助中心，提供 zh-CN、en-US、ms-MY。 |
| 配置 | 见“需要配置的”。不再必需：`IM_REQUESTER_CONFIG`、`IM_OPERATOR_TENANT`、`IM_BOOTSTRAP_PASSWORD`、`IM_RTC_CONFIG`、`migrate` 和 `provision` 步骤。 |
| 状态 | 见“状态流转”。 |
| 核心流程影响 | 多了一种获取请求方会话的方式；员工会话不需要密码；联系上级取代固定的平台关联。 |
| 现有数据影响 | 现有租户为 `origin = local`、没有上级。不改写任何数据。 |
| 外部依赖 | 平台提供 JWKS 文档。Agora 密钥改到环境变量。 |
| 兼容性 | 现有机制全部可用：`IM_REQUESTER_CONFIG`、`merchant_tenants`、`queue_id`、密码、邀请、命令行、`IM_OPERATOR_TENANT`、`IM_RTC_CONFIG`。 |
| 冲突 | 一个租户两种方式都能访问：都可用。队列名称与现有队列相同：复用。员工既有密码账号又有平台身份：平台身份是另一个账号。 |
| 可测试性 | Go 加 MySQL 和本地 JWKS 服务：第一次断言创建组织链、队列和身份；20 个并发的首次断言各只创建一个；重放、错误受众、过期、未知密钥和错误签名被拒绝；能识别密钥轮换；拒绝成环；上级停用时拒绝；员工创建、更新、设置队列、撤销和恢复；联系上级会话；上级管理员能看下级统计、不能看其他租户；初始化表单不带初始化码只能从本机使用，其他地方需要日志里的初始化码，只能用一次，5 个并发提交只有一个成功。 |
| 验收追溯 | “范围”每一项都对应上面的测试。 |
| 响应式交付 | 初始化表单、联系按钮和下级选择沿用现有组件。 |
| 精度 | 无。 |
