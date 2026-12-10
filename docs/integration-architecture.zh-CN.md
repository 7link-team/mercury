# 集成架构

[English](integration-architecture.md)

本页说明你的业务后端（任何语言均可，示例使用 Spring Boot）如何把各类客户端接入 7link-IM：

- 每个客户端经平台到 IM 的完整请求链路；
- 哪些部分在公网、哪些在内网；
- 部署架构；
- 安全与性能。

分步代码指南见帮助中心 `/help.html#spring-boot`，接口参考见 `/docs`。

## 参与方

| 参与方 | 是什么 | 运行在哪里 |
|---|---|---|
| 终端用户客户端 | 平台的 Web 和 H5 页面、微信小程序 web-view，以及 Android、iOS 和桌面应用 | 公网 |
| 你的业务后端 | 你的应用服务端：账号、组织、业务数据 | 集成方内网，位于其自有网关之后 |
| 7link-IM 网关 | Nginx：静态 Web 应用、`/v1`、`/connection/websocket`、`/docs`、`/openapi.*`、`/readyz` | 公网 HTTPS 入口之后 |
| 7link-IM 副本 | 内嵌 Centrifuge 的无状态 Go 服务，两个或更多 | 内网 |
| 数据服务 | MySQL（阿里云 RDS）、Redis Cluster、S3 兼容私有存储桶（OSS） | 内网 |
| 外部服务商 | APNs 和 FCM（推送）、声网（语音）、邮件网关、GeoIP 下载站点 | 互联网，仅由 IM 主动访问 |
| 员工 | 在 Web 工作台和运营控制台中工作的坐席、租户管理员和平台运营 | 公网，登录 IM |

## 网络分区

```mermaid
flowchart LR
  subgraph Internet["公网"]
    W["Web / H5 / 小程序"]
    M["Android / iOS / 桌面应用"]
    S["坐席和管理员<br/>（工作台、控制台）"]
  end
  subgraph Edge["边缘（公网 HTTPS）"]
    PI["平台入口<br/>api.platform.example"]
    II["IM 入口 / SLB<br/>support.platform.example"]
  end
  subgraph PlatformNet["集成方内网"]
    SB["Spring Boot 后端"]
    PDB[("平台数据库")]
    SEC[["密钥管理<br/>签名私钥"]]
  end
  subgraph IMNet["7link-IM 内网"]
    GW["Nginx 网关 x2"]
    IM1["IM 副本 A"]
    IM2["IM 副本 B"]
    DB[("RDS MySQL<br/>TLS")]
    RD[("Redis Cluster")]
    OSS[("私有存储桶")]
    PR["Prometheus<br/>:9464 /metrics"]
  end
  subgraph Providers["外部服务商"]
    PUSH["APNs / FCM"]
    RTC["声网"]
    MAIL["邮件网关"]
  end
  W -- "HTTPS：登录、申请客服会话" --> PI
  M -- HTTPS --> PI
  PI --> SB
  SB --- PDB
  SB --- SEC
  SB -- "HTTPS 服务端到服务端<br/>POST platform/sessions<br/>签名断言" --> II
  W -- "HTTPS /v1 + WSS /connection<br/>Bearer 会话令牌" --> II
  M -- "HTTPS /v1 + WSS /connection" --> II
  S -- "HTTPS /v1, /console.html" --> II
  II --> GW
  GW --> IM1
  GW --> IM2
  IM1 & IM2 --> DB
  IM1 & IM2 --> RD
  IM1 & IM2 --> OSS
  PR -. 抓取 .-> IM1
  PR -. 抓取 .-> IM2
  IM1 & IM2 -- 出站 --> PUSH
  IM1 & IM2 -- 出站 --> RTC
  MAIL -- "POST /v1/mail/inbound<br/>X-IM-Mail-Token" --> II
  IM1 & IM2 -- "出站回复" --> MAIL
```

### 哪些公开、哪些在内网

| 接口或服务 | 暴露范围 | 调用方 | 凭证 |
|---|---|---|---|
| `/`、`/index.html`、`/console.html`、`/help.html`（静态） | 公网 | 浏览器 | 无 |
| `/v1/*`（下面两行除外） | 公网 | 客户端和员工 | 会话令牌（`Authorization: Bearer`） |
| `/v1/platform/sessions`、`/revocations`、`/tenant-states` | 公网路由，仅供服务端到服务端调用 | Spring Boot 后端 | 平台私钥签名的断言，用 `IM_PLATFORM_JWKS_URL` 的公钥验证 |
| `/v1/tenants/{slug}/requester-sessions` 和 `/revoke`（旧方式） | 公网路由，仅供服务端到服务端调用 | Spring Boot 后端 | 租户密钥，绝不下发给客户端 |
| `/v1/tenants/{slug}/guest-sessions` | 公网 | 匿名客户端 | 无；每个来源每分钟 30 次 |
| `/v1/mail/inbound/{mailbox}` | 公网路由；在入口处限制为邮件网关的地址 | 邮件网关 | `X-IM-Mail-Token` |
| `/connection/websocket` | 公网，须与页面同源 | 客户端和员工 | 会话令牌；同源校验 |
| `/docs`、`/openapi.json`、`/openapi.yaml` | 公网；`IM_API_DOCS=off` 可关闭 | 集成方 | 无 |
| `/readyz` | 经网关公开，用于健康检查 | 负载均衡 | 无 |
| `IM_METRICS_ADDR` `/metrics` | **仅内网**，网关不代理 | Prometheus | 网络策略 |
| Go 副本 8080 端口 | **仅内网**，经网关访问 | 网关 | — |
| MySQL、Redis、存储桶 | **仅内网** | IM 副本 | 账号密码，RDS 走 TLS |
| Spring Boot 后端 | 由集成方决定；IM 从不调用它 | 客户端 | 平台自有认证 |

IM 从不回调集成方，所有调用都由平台发往 IM，所以平台无需为 IM 开放任何入站防火墙规则。

## 端到端链路

### 顾客从 Web 或 H5 咨询店铺或平台

```mermaid
sequenceDiagram
  autonumber
  actor U as 顾客（浏览器）
  participant SB as Spring Boot 后端
  participant IM as 7link-IM（网关 → 副本）
  participant DB as MySQL
  participant R as Redis
  U->>SB: 登录（平台会话）
  U->>SB: POST /api/support/session {shopId, itemId}
  SB->>SB: 认证用户，选择租户（店铺或平台），选择队列
  SB->>IM: POST /v1/platform/sessions {assertion}<br/>签名内容：act requester、tenant {id, name, type, parent}、<br/>sub、kind、name、queue、attributes
  IM->>DB: 创建缺少的组织和队列，<br/>写入或更新访客身份，签发 1 小时会话
  IM-->>SB: {token, actor_id, expires_at, handoff: {code, expires_at}}
  SB-->>U: {交接码, supportUrl}
  U->>IM: 打开 supportUrl?item_…#handoff=code
  U->>IM: POST /v1/session/handoffs/redeem {code}<br/>（只能用一次，一分钟内有效）
  IM-->>U: {token, expires_at}
  U->>IM: WSS /connection/websocket（令牌）
  IM->>R: 加入在线状态和用户频道
  U->>IM: POST /v1/conversations {subject, request_key, context}
  IM->>DB: 会话 + 机器人欢迎语 + outbox 行（同一事务）
  IM->>R: 向访客和坐席频道发布 {"type":"sync"}
  R-->>U: sync
  U->>IM: GET /v1/conversations/{id}/messages?after=seq
  Note over U,IM: 实时通道不携带消息内容；<br/>客户端始终通过鉴权 API 读取。
```

### 带推送的移动应用

```mermaid
sequenceDiagram
  autonumber
  actor A as 应用（Android / iOS SDK）
  participant SB as Spring Boot 后端
  participant IM as 7link-IM
  participant P as APNs / FCM
  A->>SB: 平台接口：获取客服会话
  SB->>IM: POST platform/sessions（签名断言）
  IM-->>SB: token
  SB-->>A: token
  A->>IM: PUT /v1/devices/{installation_id}/{platform}（推送令牌）
  A->>IM: WSS /connection/websocket
  Note over A,IM: 应用进入后台，连接断开
  IM->>P: 坐席回复 → 通知：本地化的「新消息」键、<br/>conversation_id 和 sequence，不含消息正文
  P-->>A: 通知
  A->>SB: 令牌过期？重新获取会话
  A->>IM: GET 上次 seq 之后的消息
```

### 商家成员咨询平台

```mermaid
sequenceDiagram
  autonumber
  actor MM as 商家成员
  participant SB as Spring Boot 后端
  participant IM as 7link-IM（平台租户）
  MM->>SB: 打开「联系平台」
  SB->>SB: 校验该成员可以代表 shop-7
  SB->>IM: POST /v1/platform/sessions {assertion}<br/>act requester、tenant: 平台、sub: 23、kind: merchant、<br/>org: shop-7、queue: "商家支持"
  IM-->>SB: token（绑定商家队列）
  SB-->>MM: token
  MM->>IM: 在商家队列中发起会话
  Note over IM: 坐席能看到类型、店铺和显示名。<br/>在 IM 中工作的商家坐席也可以<br/>从工作台直接联系上级组织（POST /v1/platform-support/sessions）。
```

### 退出登录、停用与令牌续期

```mermaid
sequenceDiagram
  autonumber
  actor U as 用户
  participant SB as Spring Boot 后端
  participant IM as 7link-IM
  U->>SB: 退出登录（或平台停用账号）
  SB->>IM: POST /v1/platform/revocations {assertion}<br/>act revoke、target requester、sub、org
  IM->>IM: 结束会话，通过 outbox 通知所有副本断开连接
  IM-->>U: WebSocket 关闭
  Note over U,SB: 续期：在 expires_at 之前客户端再次向 SB 申请；<br/>相同的组织 + subject + org → 同一个访客和历史记录。
```

### 匿名访客

访客直接从页面调用 `POST /v1/tenants/{slug}/guest-sessions`，不经过平台。每个来源地址每分钟最多 30 次。设置了 `IM_PLATFORM_JWKS_URL` 时，组织的管理员在控制台打开**匿名访客**后才接受访客；关闭的组织返回 404，与不存在的组织相同。开启了 `require_routed_requesters` 的租户会拒绝访客会话，此时所有会话都必须经过平台。

### 员工

坐席和管理员通过 `POST /v1/staff/login` 登录 IM。邀请只能使用一次，24 小时后过期。员工账号与平台账号相互独立。运营使用 `/console.html`。由平台登录的员工（`act: staff`）打开 `/#handoff=<交接码>`，管理员打开 `/console.html#handoff=<交接码>`，不需要 IM 密码。

## 部署架构

```mermaid
flowchart TB
  subgraph Region["阿里云地域（VPC）"]
    SLB["SLB / 入口<br/>HTTPS 终止<br/>support.platform.example"]
    subgraph ACK["容器主机"]
      N1["Nginx 网关"]
      N2["Nginx 网关"]
      G1["IM 副本 1"]
      G2["IM 副本 2"]
      GN["IM 副本 N"]
      MIG["迁移任务<br/>（每次发布前）"]
    end
    RDS[("RDS MySQL 8<br/>主备，TLS")]
    REDIS[("Redis Cluster<br/>消息代理、在线状态、计数器")]
    OSS[("OSS 私有存储桶<br/>附件")]
    PROM["Prometheus + Grafana<br/>deploy/monitoring"]
  end
  subgraph Platform["集成方 VPC"]
    SBC["Spring Boot 集群"]
  end
  Internet((客户端)) --> SLB
  SBC -- "HTTPS（公网路由或 VPC 对等连接）" --> SLB
  SLB --> N1 & N2
  N1 & N2 --> G1 & G2 & GN
  G1 & G2 & GN --> RDS & REDIS & OSS
  MIG --> RDS
  PROM -. ":9464/metrics" .-> G1 & G2 & GN
```

- **副本无状态。** 任一副本都能处理任意请求。实时扇出经 Redis，跨副本事件经 MySQL outbox，所以可以随意增减副本。每个副本的就绪检查依赖 MySQL。
- **先跑迁移。** 存在未执行的迁移时副本不会启动。
- **入口。** 在入口终止 HTTPS，并为 WebSocket 保留 `Host` 和 `Origin`。把 `IM_TRUSTED_PROXY_CIDRS` 设为网关网段，让限流看到真实的客户端地址。
- **副本本地状态。** 每个副本有自己的 GeoIP 目录，其余全部共享。
- **Spring Boot 访问 IM。** 平台可以通过公网 HTTPS 域名访问 IM，也可以通过 VPC 对等连接加内网 DNS 访问同一个网关。两种方式都在 TLS 上携带签名断言；IM 从 `IM_PLATFORM_JWKS_URL` 获取公钥，因此需要能访问平台的 JWKS 地址。

## 安全

| 方面 | 措施 |
|---|---|
| 平台密钥 | 平台用私钥（RS256、ES256 或 EdDSA）签署每次调用；IM 只保存从 `IM_PLATFORM_JWKS_URL` 取得的公钥，IM 侧存储的任何内容都不能用来签名。断言最多有效 5 分钟，`aud` 为 `7link-im`，`jti` 只被接受一次。轮换时把新公钥与旧公钥一起发布、改用新密钥签名、5 分钟后移除旧公钥，不需要重启。仍在使用 `IM_REQUESTER_CONFIG` 的部署照旧每个租户一个密钥。 |
| 访客身份 | IM 信任平台选择的租户、kind、subject 和 shop，因此平台必须先认证用户并校验店铺成员关系。attributes 会以「已验证」的形式展示给坐席，所以只发送平台确知的事实。 |
| 会话令牌 | 有效期 1 小时，通过向平台申请来续期。退出登录或停用账号时撤销，撤销会同时断开所有副本上的连接。链接里只带一分钟内有效、只能用一次的 `#handoff=` 交接码，从不带令牌（RFC 9700 建议不要把令牌放进 URL）。 |
| 队列绑定 | 绑定了 `queue_id` 的令牌不能在其他队列创建会话（403）。`require_routed_requesters` 强制所有会话经过平台，并禁用匿名访客。 |
| 实时通道 | 订阅由服务端根据令牌决定，客户端无法订阅其他频道。发布内容只有 `{"type":"sync"}`，消息正文从不经过消息代理。WebSocket 要求与页面同源。每个用户的命令速率和连接数都有限制（运行时设置）。 |
| 租户隔离 | 每条查询都按 `tenant_id` 限定。坐席只能看到本租户、本队列的会话；访客只能看到自己的会话。 |
| 限流 | 匿名访客会话每个来源每分钟 30 次，员工登录和接受邀请每分钟 12 次，员工登录另外按账号限制：同一地址每分钟 10 次，所有地址合计 100 次。匿名访客每个会话每分钟：读取 240 次、写入 120 次、新建会话 10 个、附件 10 个；每个地址：写入 600 次、新建会话 30 个。IPv6 按 /64 计数。通过 MySQL 在所有副本间共享计数；超限返回 429 和 `Retry-After`。 |
| 传输 | 入口处 HTTPS；连接其他主机上的 MySQL 时默认使用 TLS 1.2+ 并校验证书（`IM_MYSQL_TLS=verify`；私有 CA 用 `IM_RDS_CA_FILE`）；Redis 可选 TLS。 |
| 附件 | 私有存储桶，经鉴权 API 下载，上限 10 MiB。 |
| 推送 | 通知只携带本地化的「新消息」键、会话 ID 和序号，绝不包含消息正文。应用再通过 API 获取消息。 |
| 隐私 | `IM_VISITOR_IP=off` 停止记录 IP 地址和位置。消息里留下的联系方式只有能看到该会话的坐席可见。 |
| 员工 | 密码登录、一次性邀请、可停用账号，运行时设置修改有审计并需填写原因。 |
| 运维接口 | `/metrics` 只在内网端口；`/docs` 公开但不含任何密钥，并可关闭。 |

## 性能

| 链路 | 开销 | 说明 |
|---|---|---|
| 会话交换 | 一次 upsert 和一次会话插入 | 在平台缓存令牌，直到 `expires_at` 前几分钟再换，不要每次打开页面都换。 |
| 发送消息 | 一个事务：消息行、会话 `last_seq`、outbox 行 | 幂等键（`request_key`）保证重试安全。 |
| 实时 | outbox → Redis → 各副本上的连接，不含内容 | 客户端随后只读取新消息（`after=seq`）。 |
| 读取会话 | `(tenant_id, conversation_id, seq)` 主键范围读 | 不随表变大而变慢。 |
| 收件箱搜索 | 每个分支按索引顺序取一页；只在热数据期内搜消息正文，3 秒预算 | 一年数据量下有结果时 1–2 ms；关闭 90 天后的会话移入对象存储。见 [message-storage.zh-CN.md](message-storage.zh-CN.md)。 |
| 控制台 | 分组查询得到实时数字，每分钟一次采样 | 趋势只读 Redis。 |

扩容与限制：

- **横向扩容。** 在网关后增加副本，连接会分散到各副本。Redis Cluster 承担消息代理和在线状态负载。MySQL 承担全部写入，所以按每秒消息写入量规划 RDS 规格，纵向升级，或为报表加只读实例。
- **保护服务的限制。** 每用户连接数、命令速率和突发量（运行时设置）；每个接口都有请求体大小限制（会话交换 2 KiB，附件 10 MiB）；公网入口有限流。
- **平台侧。** `RestClient` 使用连接池，连接超时 2 秒、读取超时 5 秒，只对 429 和 5xx 做指数退避重试，最多 3 次。
- **容量数字。** 必须来自实测，而不是本页。`web/test/cluster.mjs` 配合 `IM_TEST_CLUSTER_LOAD=1` 会在两个副本间压测消息并报告延迟。上线前请在与生产同规格的预发环境中运行。

## 故障表现

| 故障 | 影响 | 恢复 |
|---|---|---|
| 一个 IM 副本宕机 | 网关重试下一个副本；该副本上的连接重连到其他副本 | 自动 |
| Redis 宕机 | 没有实时、在线状态和控制台趋势；HTTP API 继续工作，客户端轮询 | 恢复 Redis；连接自动重连 |
| MySQL 宕机 | `/readyz` 失败，API 返回 503 | RDS 主备切换 |
| Spring Boot 宕机 | 无法签发新会话；已有令牌在过期前仍可用 | 恢复平台 |
| 密钥、时钟错误或断言重放 | 会话交换返回 401 | 检查密钥 ID 和时钟；对 401 设置告警 |
| JWKS 地址不可达 | 已缓存的公钥继续可用；没有缓存时返回 503 | 恢复平台的 JWKS 接口 |
