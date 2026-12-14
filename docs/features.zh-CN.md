# 功能参考

[English](features.md) · [README](../README.zh-CN.md)

各功能的细节。安装与部署见 [README](../README.zh-CN.md) 和 [docs/deployment.zh-CN.md](deployment.zh-CN.md)。

## 目录

- [账号与登录](#账号与登录)
- [队列与派单](#队列与派单)
- [会话](#会话)
- [已登录请求方](#已登录请求方)
- [访客信息](#访客信息)
- [实时连接管控](#实时连接管控)
- [运营控制台](#运营控制台)
- [排队体验](#排队体验)
- [快捷回复](#快捷回复)
- [商品目录](#商品目录)
- [附件与语音留言](#附件与语音留言)
- [工单](#工单)
- [SLA 时限](#sla-时限)
- [坐席排班](#坐席排班)
- [运营报表](#运营报表)
- [邮件进线](#邮件进线)
- [移动推送](#移动推送)
- [语音通话](#语音通话)
- [接口文档与帮助中心](#接口文档与帮助中心)

## 账号与登录

| 入口 | 做法 |
|---|---|
| 平台接入 | 员工从平台跳转 `/#handoff=<交接码>` 打开工作台（管理员打开 `/console#handoff=<交接码>`）。交接码只能用一次，一分钟内有效。不需要 IM 密码。见 [zero-config.zh-CN.md](zero-config.zh-CN.md)。 |
| 独立部署的第一位管理员 | 打开 `/console`，填写服务日志里打印的初始化码。 |
| 命令行 | 设置 `IM_BOOTSTRAP_PASSWORD`（至少 12 字节），执行 `7link-im bootstrap-admin <slug> "<名称>" <登录名>`。每个租户一次。 |
| 员工密码登录 | `POST /v1/staff/login`，提交 `tenant`、`login`、`password`。 |

- 管理员签发 24 小时一次性邀请（`POST /v1/staff/invitations`），受邀人用 `POST /v1/staff/invitations/accept` 设置密码。
- 管理员用 `GET /v1/staff` 查看成员（按登录名分页，每页 100 个，`after` 为上一页最后的登录名；`q` 匹配登录名和显示名，`enabled=true` 不含已停用账号），用 `POST /v1/staff/{id}/disable` 停用坐席。在这里停用的坐席，平台再次为其登录时仍保持停用；被平台撤销的员工，在下一次 `staff` 断言时恢复。
- `POST /v1/session/logout` 撤销当前令牌。
- HTTP 权限每次请求都按数据库检查，实时连接约每 30 秒重新校验。
- 按来源限流，所有副本通过 MySQL 共享：访客进线每分钟 30 次，登录 12 次，邀请兑换 12 次。员工登录另外按账号限制：同一地址每分钟 10 次，所有地址合计 100 次，别人在一处猜密码不会把本人锁在外面。
- 匿名访客每个会话每分钟：读取 240 次、写入 120 次、新建会话 10 个、附件 10 个；每个地址：写入 600 次、新建会话 30 个。IPv6 地址按 /64 计数。
- 超限返回 HTTP 429 和 `Retry-After`。只有 `IM_TRUSTED_PROXY_CIDRS` 列出的代理可以提供 `X-Forwarded-For`。
- 设置了 `IM_PLATFORM_JWKS_URL` 时，各组织的匿名聊天默认关闭，管理员在控制台“队列设置”中打开**匿名访客**后才可用（`GET`/`PUT /v1/console/guest-access`）。关闭的组织返回 404，与不存在的组织相同。不接平台时，始终允许匿名访客。

## 队列与派单

- 管理员在工作台创建命名队列，加入或移出坐席。命名队列的会话只有成员能看到、领取和接手。
- 默认队列（未选队列的会话和启用队列前的历史会话）对租户内所有启用的坐席开放。
- `GET /v1/queues` 按名称返回一页队列：`q` 保留名称包含该文字的队列，`limit` 为 1–100（默认 50），`next_cursor` 取下一页。平台按名称创建队列，一个组织可能有数万个；工作台里所有队列和坐席选择框都边输入边向服务器搜索，不再一次加载全部。
- 坐席在某队列还有进行中的会话时，需先转接或结单再移出该队列。
- 坐席可开启或暂停自动接待。工作台每 15 秒续租，最后一次续租 45 秒后过期。
- 每位坐席的在办容量默认 10（1 到 100）。自动派单挑选在线、有资格、有余量的坐席，给他分配能接的最早等待会话。手动领取和转接也检查容量。

## 会话

| 操作 | 接口 |
|---|---|
| 获取访客令牌 | `POST /v1/tenants/{slug}/guest-sessions` |
| 创建会话 | `POST /v1/conversations`（`request_key`、`subject`） |
| 搜索或分页查询有权查看的会话 | `GET /v1/conversations/page`（`q`、未读和已读进度） |
| 列出自己的会话 | `GET /v1/conversations` |
| 可转接的坐席 | `GET /v1/conversations/transfer-targets`（`after` 登录名之后每页 100 个；`q` 匹配登录名和显示名） |
| 领取、转接、结束 | `POST /v1/conversations/{id}/{claim,transfer,close}` |
| 发送文本 | `POST /v1/conversations/{id}/messages`（`request_key`、`body`） |
| 按序号补拉消息 | `GET /v1/conversations/{id}/messages?after=0` |
| 读取某序号之前的最新消息 | `GET /v1/conversations/{id}/messages?before=`（传 `last_sequence + 1` 得到最新一页） |
| 更新已读位置 | `PUT /v1/conversations/{id}/read` |

- 重试时沿用原来的 request key。会话变更和对应通知在同一个 MySQL 事务里提交。
- WebSocket 客户端用会话令牌连接 `/connection/websocket`。Redis 事件只提示客户端刷新，消息正文始终从有权限校验的 HTTP 历史接口读取。
- 结束会话会保留历史。
- 网页端打开会话时只加载最新 50 条消息；读者滚动到顶部或点击 **加载更早的消息** 时再加载之前的 50 条，并保持阅读位置；新消息从已加载的最新一条之后继续读取。

## 已登录请求方

平台后端用断言为客户和商家成员签发会话；声明说明见 [zero-config.zh-CN.md](zero-config.zh-CN.md)。

1. 把平台公钥发布为 JWKS 文档，并把 `IM_PLATFORM_JWKS_URL` 设为它的 HTTPS 地址。
2. 集成后端验证用户后，签署 `act: requester` 断言并提交到 `POST /v1/platform/sessions`：
   - 客户：`{"act":"requester","tenant":{"id":"shop-7","type":"merchant"},"sub":"account-14","kind":"customer"}`
   - 商家成员咨询平台（先确认其有权代表该店铺）：`{"act":"requester","tenant":{"id":"platform","type":"platform"},"sub":"member-23","kind":"merchant","org":"shop-7"}`
3. 响应包含 1 小时有效的会话令牌和一次性 `handoff` 交接码。用 `#handoff=<交接码>` 打开客服页面，或把令牌交给 SDK；私钥只留在后端。

| 声明 | 作用 |
|---|---|
| `queue` | 把会话绑定到该名称的队列，不存在时自动创建。创建会话时传别的队列返回 403。`GET /v1/session` 会返回它，Web demo 只显示该队列。 |
| `name`（≤ 160） | 展示给坐席。之后的断言不传时保留已存名称。 |
| `attributes`（≤ 12） | 坐席看到的已核实信息（名称 ≤ 32、值 ≤ 200 字符）。 |

- 撤销：向 `POST /v1/platform/revocations` 提交断言，带 `act: revoke`、`target: requester`、`sub` 和 `org`。该身份的所有令牌立即失效。
- 坐席在 `GET /v1/conversations/page` 里看到请求方类型、所属组织和名称；访客显示为 `guest`。
- **联系平台客服：**上级组织由平台断言（`tenant.parent`）设定的组织，其员工在工作台看到 **联系{上级名称}**。`GET /v1/capabilities` 对他们返回 `platform_support`；`POST /v1/platform-support/sessions` 以上级组织的商家请求方身份签发 1 小时会话，店铺为下级组织的 ID，不绑定队列。
- 客户端：Web、H5、桌面 demo 选“使用客户会话令牌”；Android、iOS 填“客户会话令牌”。嵌入式客户端用 `new SupportClient(session.token, mercuryOrigin)`；Android 和 Swift 把会话传给 `authenticated`，或调用 `resumeRequester`。
- 端到端测试：`npm --prefix desktop run test:e2e`，需设置 `IM_TEST_BINARY`、`IM_TEST_MYSQL_DSN`、`IM_TEST_REDIS_URL` 和 `IM_TEST_BROWSER`（Chrome 或 Edge）；加上 `IM_TEST_S3_*` 会同时验证图片预览。

## 访客信息

坐席在消息上方看到访客面板（`GET /v1/conversations/{id}/context`）。

| 来源 | 内容 |
|---|---|
| 服务端，创建会话时 | 客户端 IP、User-Agent、Accept-Language |
| Web SDK | 渠道（网页、H5、桌面、小程序）、页面地址与标题、来源页、语言、时区、咨询对象及其规格（`variant_id`、`variant`） |
| Web 客户端地址参数 | `?tenant=<slug>`、`?item_type=product&item_id=…&item_title=…&item_url=…&item_price=…`、`&item_image=…&item_field=名称:值`（商品卡片） |
| 集成后端 | 已核实的 `attributes` |

定位综合所有已配置的 GeoIP 库（MaxMind GeoLite2、IP2Location LITE、DB-IP Lite、ip2region）：国家按各库对该国的可信度投票，省份和城市取多数库一致的结果。面板显示几个库一致，并附各库要求的署名。

| 设置 | 用途 |
|---|---|
| `IM_GEOIP_DB` | 静态 `.mmdb`、`.bin`、`.xdb` 文件 |
| `IM_GEOIP_DIR`、`IM_GEOIP_SOURCES` | 自动下载并按 `IM_GEOIP_UPDATE_INTERVAL`（默认 24h）更新，如 `ip2region,dbip`。每个副本用独立目录。 |
| 来源 `geolite2` | 还需 `IM_GEOIP_MAXMIND_ACCOUNT_ID`、`IM_GEOIP_MAXMIND_LICENSE_KEY` |
| 来源 `ip2location` | 还需 `IM_GEOIP_IP2LOCATION_TOKEN` |
| `IM_GEOIP_URL_<NAME>` | 某个来源改用镜像地址 |
| `IM_VISITOR_IP=off` | 不记录 IP（同时停用定位） |

设计见 [visitor-context.zh-CN.md](visitor-context.zh-CN.md)、[geoip.zh-CN.md](geoip.zh-CN.md)。

### 商品卡片

商品页打开客服时，除 `item_title`、`item_price`、`item_url` 外还可以带上 `item_image=`（https）和最多四个 `item_field=名称:值`。带商品进入的顾客会进入其在目标队列中最近的未结束会话；没有时进入新建会话，主题默认是商品标题；未结束的会话会改为指向新商品（`PUT /v1/conversations/{id}/context/item`）。每次页面加载，输入框上方的“正在咨询”栏都会显示商品及规格状态（已选的值、待选的选项或“请选择规格”），直到会话的最后一张卡片就是该商品和规格，或顾客针对该会话、商品和规格关闭了它。顾客选择“发送商品”后才会发出一条 `card` 类型的消息（`POST /v1/conversations/{id}/cards`）。双方都能看到图片、标题、价格、规格和链接；坐席会看到“顾客提供，未经核实”。标题最多 120 个字符，价格最多 32 个，最多 4 个规格，图片和链接只能是 https。服务端从不抓取图片或页面；网关的 CSP 为此允许 https 图片。SDK：Web、Android、iOS 均提供 `sendCard`。

卡片可以指明商品规格（`variant_id`，最多 128 个字符），并把该规格的选项值作为规格字段。配置了[商品目录](#商品目录)时，服务端会核对该规格属于该商品（否则返回 400 `unknown_variant`），卡片仍是未经核实的。坐席从商品目录发送的卡片带有 `source: "catalog"`，显示为已核实。

## 实时连接管控

- 退出登录、停用坐席、撤销请求方时，所有副本上相关的 WebSocket 立即断开。
- 坐席能看到请求方是否在线和最后在线时间。管理员可查看跨副本的在线用户（`GET /v1/realtime/users`）。

| 限制 | 设置 | 默认 |
|---|---|---|
| 每用户连接数 | `IM_REALTIME_MAX_USER_CONNECTIONS` | 20 |
| 每连接命令速率 | `IM_REALTIME_COMMAND_RATE` / `IM_REALTIME_COMMAND_BURST` | 每秒 10，突发 40 |
| 每地址握手 | `IM_REALTIME_HANDSHAKES_PER_MINUTE` | 每副本每分钟 60 |

`IM_METRICS_TENANT_LABELS=on` 时增加按租户统计的连接数。设计见 [realtime-controls.zh-CN.md](realtime-controls.zh-CN.md)。

## 运营控制台

地址 `/console`（视图位于 `/console/*`，见 [routing.zh-CN.md](routing.zh-CN.md)）。

| 角色 | 看到的内容 |
|---|---|
| 租户管理员 | 本租户：各队列排队和处理中的会话、等待和处理时长、最近 24 小时、坐席负载、按角色的在线用户、每秒/每分钟/每小时消息数 |
| 上级组织管理员 | 以上内容，加上直属下级的统计（看不到会话内容） |
| 平台运营（`IM_OPERATOR_TENANT` 的管理员；未设置时为初始化表单创建的组织，或断言中第一个声明类型为 `platform` 的顶级组织的管理员） | 任一或全部租户、副本、依赖探测、发件箱、GeoIP 数据源；无需重启即可修改运行时设置和通知服务商（集成配置） |

修改 5 秒内应用到所有副本，每次修改都连同原因记入变更记录。密钥类设置和服务商密钥需要 `IM_SETTINGS_KEY`（32 字节，base64）。设计见 [console.zh-CN.md](console.zh-CN.md)。

## 排队体验

- 访客排队时，带“机器人”标识的消息会发送欢迎语，告知排队位置、排队人数和预计等待时长，并推荐已发布的知识库文章。
- 自动回复支持中文、英文、马来文，按会话发起时的语言发送（没有或其他语言时用英文）。每个组织可以自定义欢迎语和无人在线提示，也可以按队列单独设置；未填写的部分依次使用系统默认和内置文案。
- 访客可以留下邮箱或电话改为留言。
- 定时任务结束访客已离线的排队，排队过久时提示留言。
- 平台默认值是运行时设置（`queue.abandon_minutes`、`queue.message_minutes`、`queue.bot`），租户管理员可在控制台“排队设置”按队列覆盖。

设计见 [queue-experience.zh-CN.md](queue-experience.zh-CN.md)。

## 快捷回复

坐席插入输入框的常用文本。组织管理员维护共享回复；每位坐席可以保存只有自己能看到的个人回复。坐席不能修改共享回复。

| 操作 | 接口 |
|---|---|
| 列出、搜索或按会话排序 | `GET /v1/quick-replies`（`conversation_id`、`q`、`owner=personal\|shared`、`cursor`、`limit`） |
| 读取一条 | `GET /v1/quick-replies/{id}` |
| 新建（也用于从已发送消息“存为快捷回复”） | `POST /v1/quick-replies`（管理员可设 `shared`） |
| 按修订号编辑 | `PATCH /v1/quick-replies/{id}`（修订号过期返回 409） |
| 删除 | `DELETE /v1/quick-replies/{id}` |
| 记录一次使用 | `POST /v1/quick-replies/{id}/use` |
| 平台按外部键同步（管理员会话） | `PUT /v1/quick-replies/external`、`POST /v1/quick-replies/external/deletions` |

- 回复适用于某个商品规格（`item_id` + `variant_id`）、某个商品（`item_id`）、某个队列或整个组织。商品和规格按客户端在会话上下文中上报的咨询对象匹配。
- 打开会话时的顺序：规格、商品、队列、组织；同一级别内个人回复在前，然后按使用次数从多到少，再按标题。某规格的回复不会出现在其他规格上。
- 标题最多 80 个字符；每种语言（zh-CN、en-US、ms-MY，至少一种）最多 2,000 个字符；快捷指令由小写字母、数字和连字符组成，最多 32 个字符，同一所有者内唯一。文本可包含 `{customer_name}`、`{agent_name}`、`{product_title}`、`{organization_name}`，由客户端在插入时替换。
- 同步每次最多 100 条，全部成功或全部不写入，每个组织每分钟 60 次；同样的内容发送两次不会改变任何数据。
- 工作台界面（输入框的闪电按钮和“/”触发、知识库下的“快捷回复”页签、已发送消息上的“存为快捷回复”）随工作台改版一起提供。

设计见 [quick-replies.zh-CN.md](quick-replies.zh-CN.md)。

## 商品目录

坐席实时搜索接入平台的商品，并发送由服务端根据平台数据生成的商品卡片。IM 不保存商品目录。设置 `IM_PLATFORM_CATALOG_URL` 后开启（同时需要 `IM_SETTINGS_KEY`）；`GET /v1/capabilities` 通过 `catalog` 告知客户端。

| 操作 | 接口 |
|---|---|
| 搜索（坐席） | `GET /v1/catalog/products?q=&cursor=&limit=` |
| 查询单个商品及其规格（坐席；请求方只能查询自己会话中的商品） | `GET /v1/catalog/products/{id}?conversation_id=` |
| 发送根据商品目录生成的卡片（会话的负责坐席） | `POST /v1/conversations/{id}/catalog-cards` `{request_key, product_id, variant_id?}` |
| 供平台验证的 IM 公钥 | `GET /v1/platform/jwks.json`（公开，缓存 5 分钟） |

- IM 用自己的 Ed25519 密钥为每次平台调用签名（`iss` `7link-im`、`aud` 为目录地址的源、有效 60 秒、`tenant`、`sub`、`role`），并通过 `Accept-Language` 传递会话或用户的语言。密钥在首次需要时生成，保存在 MySQL 中，私钥加密存储，所有副本共用。
- 商品最多 3 个选项、100 个规格。有规格的商品必须选定规格（否则返回 400 `variant_required`）；规格的选项值成为卡片字段，规格的价格、图片和链接优先于商品的。不可购买的规格也可以发送，卡片带 `available: false`，显示为缺货。
- IM 丢弃不符合约定的商品和规格（长度、仅限 https 链接、控制字符或文字方向字符），最多等待 3 秒，最多读取 1 MiB，单个商品缓存 30 秒。失败返回 503 `catalog_unavailable`；平台不认识的商品返回 404。
- 坐席的商品搜索面板和顾客的规格选择随工作台改版一起提供。

设计见 [product-catalog.zh-CN.md](product-catalog.zh-CN.md)。平台接口约定和 Spring Boot 示例见帮助中心“业务后端接入 → 商品目录”。

## 附件与语音留言

- 需要配置 `IM_S3_*`（见 README）。单个文件上限 10 MiB；Web 语音留言最长 60 秒（WebM、Ogg、MP4、MP3、WAV、AAC）。
- 上传：`POST /v1/conversations/{id}/attachments?name=文件名&kind=file`，请求体 `application/octet-stream`，带 `Idempotency-Key`。
- 下载：`GET /v1/conversations/{id}/attachments/{sequence}`。接手的坐席可以读取之前的附件。
- Web demo 按扩展名预览图片和 PDF、播放音视频，所有附件都可下载。Web SDK：`sendAttachment`、`downloadAttachment`。
- 上传后一小时内未成为消息的对象会被清理。
- 关闭超过 `IM_ARCHIVE_HOT_DAYS` 天（默认 90）的会话会移入 `archive/` 下的压缩对象，读取时自动回退；`IM_ARCHIVE_RETENTION_MONTHS`（默认 24；0 为永久保留）到期后删除，有无对象存储都会执行。`IM_ARCHIVE_CLIENT_IP_DAYS`（默认 90；0 为保留）到期后清除访客 IP 地址。详见 [message-storage.zh-CN.md](message-storage.zh-CN.md)。

## 工单

- 坐席从自己接待的会话点“创建或打开工单”。每个会话一个工单，重复创建返回原工单。
- 命名队列的成员能看到该队列的工单；默认队列的工单对租户内坐席开放。能看工单不代表能看会话正文。
- 状态：处理中、待跟进、已解决；已解决可重新打开。每次变更记录操作人、时间和版本，提交旧版本返回 409。
- 支持分派、优先级（默认普通）和内部备注。停用坐席或移出队列时，释放其相应工单分派。
- 接入商城后，工单可关联订单或售后单；退款、退货等由商城执行，工作台读取处理进度。

| 操作 | 接口 |
|---|---|
| 创建或打开 | `POST /v1/conversations/{id}/ticket` |
| 列表 | `GET /v1/tickets`（`after`、`limit`、`status`） |
| 修改状态 | `PUT /v1/tickets/{id}/status`（`revision`、`status`） |
| 分派、优先级、备注 | `PATCH /v1/tickets/{id}`（`revision`，`action` 为 `assignment`/`priority`/`note`，`value`） |
| 候选坐席 | `GET /v1/tickets/{id}/assignees`（`after` 之后每页 100 个；`q` 匹配登录名和显示名） |
| 操作历史 | `GET /v1/tickets/{id}/events` |

## SLA 时限

在工作台“管理队列”按队列设置，或用 `GET`/`PUT /v1/tickets/sla-policy`（省略 `queue_id` 表示默认队列）。

| 目标 | 规则 |
|---|---|
| 解决时限（0–43200 分钟，0 为停用） | 取工单创建时所在队列的策略。待跟进期间继续计时。重开的工单沿用原时限，从重开时刻重新计时。 |
| 首次响应（`first_response_minutes`） | 从会话创建开始计时；坐席第一条消息（文字、附件或语音留言）算响应。未回复就关闭算取消。 |
| 营业时间（`business_hours`） | `mode: "always"` 全天；或 `mode: "business"`，配 IANA `time_zone` 和 `days`（`weekday` 周日为 0、`start_minute`、`end_minute`）。每个队列最多 100 个日期例外（`date`、`closed` 或特别营业时段）。只累计营业时段内的分钟；夏令时跳过的时间不计。 |
| 自动升级（`escalate_overdue`，默认关闭） | 首次响应超时且仍未回复的会话在收件箱标记为已升级；超时未解决的工单升为紧急。多个副本可同时运行，在同一个 MySQL 事务里提交。 |

## 坐席排班

- 管理员在“坐席排班”为每位坐席设置最多 120 个互不重叠的班次（界面以 UTC 输入和显示；API 接受带时区偏移的 RFC 3339）。
- 启用排班后，自动派单要求坐席在线、处于班次内、属于该队列且有余量。启用但没有班次时，暂停其自动派单。手动领取不受影响。
- `GET /v1/staff/{id}/schedule`；`PUT /v1/staff/{id}/schedule` 提交 `enabled`、`revision` 和完整的 `shifts`（`starts_at`、`ends_at`）。旧版本返回 409。

## 运营报表

- 工作台“运营报表”，按 UTC 日期和全部、默认或指定队列筛选。
- 统计所选期间创建的会话（进线、排队、处理中、已关闭），以及关联工单、首次分配用时、首次响应、首次解决、SLA 达标和当前坐席分布。
- `GET /v1/reports/operations?from=…&to=…`（RFC 3339，结束时间不含，最长 93 天），`queue` 为空、`default` 或队列 ID；坐席表用 `after_agent` 分页。

## 邮件进线

1. 所有副本使用同一份 `IM_MAIL_CONFIG` 文件：邮箱数组，每项包含 `id`、`tenant`、可选 `queue_id` 和至少 32 字节的 `token`。
2. 可信邮件网关调用 `POST /v1/mail/inbound/{mailbox}`，带 `X-IM-Mail-Token`，JSON 含 `sender`、`message_id`、可选 `in_reply_to`、`subject`、`text`。按邮箱和 Message-ID 去重，同一发件人的回复归入活跃线程。
3. 需要坐席回信时加上 `outbound`（`url`、`token`、`message_id_domain`）。网关会收到 `mailbox`、`to`、`subject`、`text`、`message_id`、`in_reply_to`，需持久化 `Idempotency-Key` 并保留 Message-ID。

工作台显示待投递、网关已接收或投递失败。连接失败、408、429 和 5xx 以同一 Message-ID 最多重试 8 次。最终投递和退信由网关处理。出站正文为纯文本。

## 移动推送

- 运营在控制台“集成配置”中配置推送应用（上传 APNs `.p8` 密钥和 FCM 服务账号 JSON）、短信服务商和路由、邮件网关以及 WhatsApp：密钥只写不读，用 `IM_SETTINGS_KEY` 加密（未设置时页面只读）；“测试”使用尚未保存的值发送；保存需要填写原因并记入变更记录；修改 5 秒内应用到所有副本，无需重启。每个短信服务商和邮件网关都有自动生成的送达回执地址可供复制，并可轮换密钥。控制台的值覆盖 `IM_PUSH_CONFIG` 中的对应项，“重置”恢复文件中的值；`IM_CONSOLE_LOCK` 让所列类型保留在环境变量中。设计见 [provider-config.zh-CN.md](provider-config.zh-CN.md)。
- `IM_PUSH_CONFIG` 指向可选的共享配置文件，即每个服务商的初始值。`apps` 把 1–32 个应用 ID 对应到各自的凭据（以前的单应用文件仍然有效，作为应用 `default`）。APNs：`key_file`、`key_id`、`team_id`、`topic`、`sandbox`，后台来电加 `pushkit: true`（`.voip` topic）。FCM：`credentials_file`、`project_id`。可选的 `sms`、`email`、`whatsapp` 部分用于配置其他通知渠道；见 [notifications.zh-CN.md](notifications.zh-CN.md)。
- 应用用已登录的会话注册设备令牌，并提供本地化文案 `IM_NEW_MESSAGE`（iOS）或 `im_new_message`（Android）。
- 发送前，发送任务重新确认：设备仍以同一令牌登记在该用户名下且未过期，用户仍处于启用状态，消息对会话参与者仍未读（来电：仍在向其振铃且主叫会话有效）。设备不再与登录会话绑定：设备保留到退出登录、被撤销、员工被停用、令牌无效，或最后一次注册 90 天后。最多尝试 6 次，通知最长有效 15 分钟。应用通过会话接口获取正文。
- 来电使用 `incoming_call` 事件（会话 ID、呼叫 ID、过期时间）：iOS 走 PushKit，Android 走 FCM 高优先级数据消息。

## 语音通话

- 所有租户共用一个声网项目：`IM_AGORA_APP_ID` 和 `IM_AGORA_APP_CERTIFICATE`。
- 按租户配置供应商：`IM_RTC_CONFIG`，优先于上面两项。

详见 [rtc-providers.zh-CN.md](rtc-providers.zh-CN.md)。

## 接口文档与帮助中心

- OpenAPI 在 `/openapi.json` 和 `/openapi.yaml`，可交互的接口参考在 `/docs`，入口页在 `/`。`IM_API_DOCS=off` 可关闭。
- `7link-im openapi --out docs/openapi.json [--format json|yaml]` 无需数据库即可导出；提交的 [openapi.json](openapi.json) 与代码不一致时测试会失败。
- `/help` 以三种语言介绍访客、坐席、管理员、运营的用法和 Spring Boot 集成。
- 设计见 [api-docs-and-help.zh-CN.md](api-docs-and-help.zh-CN.md)。页面地址见 [routing.zh-CN.md](routing.zh-CN.md)。集成架构见 [integration-architecture.zh-CN.md](integration-architecture.zh-CN.md)。
