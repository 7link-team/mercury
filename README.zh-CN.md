# 7link-IM

[English](README.md)

独立客服系统。一个 Go 服务逐步承载会话、消息、组织与服务队列、坐席工作台、工单、访客、邮件和声网通话。生产架构使用 MySQL、Centrifuge + Redis 和多 Go 副本。

[工程架构与交付规范](docs/engineering.zh-CN.md)

## 启动客服 API

~~~sh
go run ./cmd/7link-im
~~~

默认监听 127.0.0.1:8080。通过 IM_HTTP_ADDR 配置监听地址。设置 IM_MYSQL_DSN 后加载客服 API，启动时检查 MySQL。未配置时仅运行探针和基础 OpenAPI。

GET /openapi.json 输出当前 HTTP 契约。

## MySQL 迁移

在环境变量 IM_MYSQL_DSN 中配置指向指定数据库的 MySQL 连接串。发布时由一个独立步骤执行迁移。

~~~sh
go run ./cmd/7link-im migrate
~~~

在专用测试库设置 IM_TEST_MYSQL_DSN 可运行真实 MySQL 集成测试。首次本地验证用以下命令创建测试租户和坐席令牌。

~~~sh
go run ./cmd/7link-im provision demo "Demo Support"
~~~

命令输出的坐席令牌有效期为 8 小时。每次执行会签发一个新坐席会话。保管此令牌，在 HTTP 请求使用 Authorization: Bearer。

| 请求 | 用途 |
|---|---|
| POST /v1/tenants/{slug}/guest-sessions | 获取租户内的访客令牌 |
| POST /v1/conversations | 访客使用 request_key 和 subject 创建会话 |
| GET /v1/conversations/page | 分页查询授权会话，支持 q 搜索及未读和已读进度 |
| PUT /v1/conversations/{id}/read | 使用 sequence 推进当前参与者的已读位置 |
| GET /v1/conversations | 访客列出自己的会话，坐席列出同租户待领取和已分配给自己的会话 |
| POST /v1/conversations/{id}/claim | 坐席领取会话 |
| GET /v1/conversations/transfer-targets | 坐席查看同租户可接手的具名坐席 |
| POST /v1/conversations/{id}/transfer | 当前坐席使用 agent_id 转接 |
| POST /v1/conversations/{id}/close | 访客或当前坐席结束会话并保留历史 |
| POST /v1/conversations/{id}/messages | 访客或已分配坐席使用 request_key 和 body 发送文本 |
| GET /v1/conversations/{id}/messages?after=0 | 访客或已分配坐席按序号补拉 |

## 多队列

管理员在 Web 工作台创建命名队列并加入或移出坐席。访客创建会话时可以选择队列。命名队列只允许成员查看待领取会话、领取和接手。坐席在该队列仍有进行中的会话时，需先转接或结单，再移出队列。未指定队列和升级前的历史会话使用默认队列，租户内启用的坐席可以领取。

坐席可以在工作台开启或暂停自动接待。保持页面在线时，每 15 秒续租接待状态，最后一次成功续租的 45 秒后过期。显式暂停只关闭当前登录会话的自动接待状态。管理员可设置坐席的在办会话容量，默认 10，可配置为 1 到 100。自动派单挑选具有队列资格和剩余容量的在线坐席，并优先处理该坐席可接待的最早等待会话。手动领取和转接也检查接收坐席容量。

## 平台接入（零配置）

把 `IM_PLATFORM_JWKS_URL` 设为接入平台发布公钥的 HTTPS 地址，这是唯一的接入配置。平台后端每次调用都签一个短时断言（JWT；RS256、ES256 或 EdDSA，`aud` 为 `7link-im`，最多 5 分钟，`jti` 只能用一次），以 `{"assertion": "..."}` 提交：

- `POST /v1/platform/sessions`：`act` 为 `requester` 或 `staff`，返回会话。`tenant` 声明 `{id, name, type, parent}` 写明组织及其上级，层级不限；缺少的组织、命名队列、访客和员工账号在第一次使用时自动创建。员工不需要 IM 密码，用 `/#staff=<令牌>` 打开工作台。
- `POST /v1/platform/revocations` 结束访客或员工的会话；`POST /v1/platform/tenant-states` 停用或恢复组织及其所有下级。

有上级的组织，其坐席可以在工作台联系上级。上级管理员在控制台能看到直属下级的统计，看不到会话内容。启动时自动迁移（`IM_AUTO_MIGRATE=off` 可关闭），设置 `IM_AGORA_APP_ID` 和 `IM_AGORA_APP_CERTIFICATE` 后所有租户都能语音，独立部署在控制台用日志里打印的初始化码创建第一位管理员。详见 [docs/zero-config.zh-CN.md](docs/zero-config.zh-CN.md) 和帮助中心的 Spring Boot 指南 `/help.html#spring-boot`。

## 客户与商家身份（旧方式：租户密钥）

在 `IM_REQUESTER_CONFIG` 配置每个租户的集成密钥（至少 32 个字符）。集成后端验证用户后调用 `POST /v1/tenants/{slug}/requester-sessions`。客户发送 `{"kind":"customer","subject":"account-14"}`，商家成员发送 `{"kind":"merchant","subject":"member-23","shop":"shop-7"}`。商家租户接待客户咨询，平台租户接待平台客服请求。可选 `queue_id` 将会话绑定到指定队列，可选 `display_name`（最多 160 个字符）向坐席展示身份。之后未传 `display_name` 时保留已存名称。

坐席在会话列表和会话标题中看到访客、用户或商家，以及店铺和名称。`GET /v1/session` 对绑定队列的会话返回 `queue_id`，Web demo 只显示该队列。

在平台租户的配置中关联商家租户后，商家坐席可在工作台点击“联系平台客服”，以该店铺商家身份在新窗口向平台咨询。每个商家租户只能关联一个平台租户。平台租户要求路由时必须配置 `queue_id`。

~~~json
{
  "platform": {
    "secret": "至少 32 个字符的随机密钥",
    "merchant_tenants": { "shop-7": { "shop": "shop-7", "queue_id": "<商家咨询队列 ID>" } }
  }
}
~~~

运行 `npm --prefix desktop run test:b2b2c` 可在浏览器中端到端验证客户与平台、商家坐席与平台、客户与商家三种对话。需设置 `IM_TEST_BINARY`、`IM_TEST_MYSQL_DSN`、`IM_TEST_REDIS_URL` 和指向 Chrome 或 Edge 的 `IM_TEST_BROWSER`。设置 `IM_TEST_S3_*` 后还会验证图片预览。测试会自行创建租户。

`GET /v1/capabilities` 对已关联租户的坐席返回 `platform_support`。`POST /v1/platform-support/sessions` 为当前坐席签发一小时有效的平台会话。部署前执行数据库迁移。

## 租户管理员与坐席账号

给 IM_BOOTSTRAP_PASSWORD 设置至少 12 字节的初始密码，再通过服务宿主执行以下命令。每个租户只允许初始化一次管理员。

~~~sh
go run ./cmd/7link-im bootstrap-admin demo "Demo support" owner
~~~

使用 POST /v1/staff/login 提交 tenant、login、password 获取令牌。管理员通过 POST /v1/staff/invitations 签发 24 小时一次性邀请码，受邀人通过 POST /v1/staff/invitations/accept 设置密码。管理员可从 GET /v1/staff 查找成员，再通过 POST /v1/staff/{id}/disable 停用坐席。POST /v1/session/logout 撤销当前令牌。HTTP 权限即时按数据库检查。实时连接约每 30 秒重新校验权限。

### 访客信息

坐席在聊天会话消息上方看到访客面板（`GET /v1/conversations/{id}/context`，仅限能看到该会话的坐席）。服务端在创建会话时记录客户端 IP、User-Agent 和 Accept-Language。Web SDK 上报渠道（网页、H5、桌面、小程序）、页面地址与标题、来源页、语言、时区和咨询对象。Web 客户端支持 `?tenant=<slug>` 预填访客租户，`?item_type=product&item_id=...&item_title=...&item_url=...&item_price=...` 描述咨询对象。集成后端可在 `requester-sessions` 中附加最多 12 项已核实 `attributes`（名称最多 32、值最多 200 字符），坐席显示为已核实信息。定位同时使用所有已配置的 GeoIP 库：MaxMind GeoLite2、IP2Location LITE、DB-IP Lite、ip2region。

- **选择规则**：各库按国家可信度投票决定国家，省份和城市取多数库一致的结果。面板显示几个库一致，并附各库要求的署名。
- **静态文件**：`IM_GEOIP_DB` 配置 `.mmdb`、`.bin`、`.xdb` 文件。
- **自动下载**：设置 `IM_GEOIP_DIR` 和 `IM_GEOIP_SOURCES`（如 `ip2region,dbip`），服务按 `IM_GEOIP_UPDATE_INTERVAL`（默认 24h）自动更新，无需发版。
  - GeoLite2：在来源中加 `geolite2`，并配置 `IM_GEOIP_MAXMIND_ACCOUNT_ID`、`IM_GEOIP_MAXMIND_LICENSE_KEY`。
  - IP2Location：在来源中加 `ip2location`，并配置 `IM_GEOIP_IP2LOCATION_TOKEN`。
  - `IM_GEOIP_URL_<NAME>` 可改用镜像地址。
  - 每个副本使用独立目录。
- **关闭**：`IM_VISITOR_IP=off` 停止记录 IP，同时停用定位。

迁移 41、42 新增上下文表和字段。设计见 [docs/visitor-context.zh-CN.md](docs/visitor-context.zh-CN.md)、[docs/geoip.zh-CN.md](docs/geoip.zh-CN.md)。

### 实时连接管控

- **立即断开**：退出登录、停用坐席、吊销请求方时，所有副本上相关的 WebSocket 连接立即断开。
- **在线状态**：坐席可以看到请求方是否在线及最后在线时间。
- **在线用户**：管理员可在工作台查看本租户跨副本的在线用户（`GET /v1/realtime/users`）。
- **连接限流**：
  - 每用户连接数：`IM_REALTIME_MAX_USER_CONNECTIONS`，默认 20。
  - 每连接命令速率：`IM_REALTIME_COMMAND_RATE` 每秒 10 条，突发上限 `IM_REALTIME_COMMAND_BURST` 40。
  - 每地址握手：`IM_REALTIME_HANDSHAKES_PER_MINUTE`，默认每副本每分钟 60 次。
- **监控**：`IM_METRICS_TENANT_LABELS=on` 时增加按租户统计的连接数。

迁移 43 新增 `actors.last_seen_at`。设计见 [docs/realtime-controls.zh-CN.md](docs/realtime-controls.zh-CN.md)。

运营控制台位于 `/console.html`：

- **租户管理员**：查看本租户的实时看板，包括各队列排队和处理中的会话、等待和处理时长、最近 24 小时数据、坐席负载、按角色统计的在线用户，以及每秒、每分钟、每小时消息数（Redis 计数）。
- **平台运营**：`IM_OPERATOR_TENANT` 指定租户的管理员。可查看任一租户或全部租户、副本、依赖探测、发件箱和 GeoIP 数据源，并且无需重启即可修改实时连接限额、访客 IP 记录、GeoIP 下载和按租户指标。修改在 5 秒内应用到所有副本，每次修改都带原因记入变更记录。
- 密钥类设置需要 `IM_SETTINGS_KEY`（32 字节，base64）。

迁移 44 新增设置表。设计见 [docs/console.zh-CN.md](docs/console.zh-CN.md)。

### 排队体验

访客排队时，带“机器人”标识的自动回复会发送欢迎语，告知排队位置、排队人数和预计等待时长，并推荐已发布的知识库文章。访客可以留下邮箱或电话改为留言。定时任务会结束访客已离线的排队会话，并在排队过久时提示留言。平台默认值是运行时设置（`queue.abandon_minutes`、`queue.message_minutes`、`queue.bot`），租户管理员可在控制台“排队设置”页按队列覆盖。迁移 45 新增相关表。设计见 [docs/queue-experience.zh-CN.md](docs/queue-experience.zh-CN.md)。

Web 工作台支持具名登录、邀请兑换和管理员成员操作。访客进线按来源每分钟允许 30 次，登录和邀请兑换各允许 12 次，超过限额返回 HTTP 429 和 Retry-After。所有副本使用 MySQL 共享限额。默认使用 TCP 对端地址，只有 IM_TRUSTED_PROXY_CIDRS 明确列出的代理可以提供 X-Forwarded-For。生产反向代理应按部署拓扑配置可信网段，并统一维护该头。

## 实时推送与 Web demo

给每个 Go 副本配置共享的 IM_MYSQL_DSN 和 IM_REDIS_URL。IM_REDIS_PREFIX 用于区分环境，同一环境的副本使用同一前缀，默认为 7link-im。启用 Redis 后，WebSocket 端点为 /connection/websocket。客户端使用现有访客或坐席令牌，服务端按验证后的租户和角色分配订阅。消息、领取和会话变更与通知记录通过 MySQL 同时提交。Redis 事件提示客户端刷新，会话正文始终通过权限校验后的 HTTP 历史接口加载。

本地运行 demo：

~~~sh
cd web
npm ci
npm run dev
~~~

打开 Vite 输出的本地 URL。在一个窗口使用租户 slug 以访客进入，在另一个窗口输入 provision 输出的坐席令牌。默认代理到 http://127.0.0.1:8080，可通过 IM_DEV_TARGET 修改。生产静态站点使用同源代理转发 /v1 和 /connection，WebSocket 代理保留 Host 和 Origin。

Web SDK 当前位于 web/src/sdk.ts。双副本验收使用 Node 22，设置 IM_TEST_BINARY 为已构建的 7link-im 可执行文件、IM_TEST_MYSQL_DSN 为专用测试库、IM_TEST_REDIS_URL 为测试 Redis，再在 web 执行 npm run test:cluster。

该测试会启动替代副本并检查 `/readyz`，停止一个仍有客户端连接的副本，向存活副本写入消息，再用原会话连接替代副本，从最后收到的序号补拉并验证后续实时通知。测试在 Linux 检查 `SIGTERM` 后的正常退出，Windows 通过终止测试进程模拟副本故障。测试直接连接各副本，生产负载均衡器切换仍需在部署环境验证。

设置 `IM_TEST_CLUSTER_LOAD=1` 可在同一轮测试中追加并发消息写入。`IM_TEST_LOAD_ROOMS` 默认是 8，支持 1 到 24 个会话，每个会话写入 100 条消息并保持一条 WebSocket 连接。测试交替向两个副本写入，逐会话检查同步通知数量和历史消息顺序，并分别报告 HTTP 写入延迟和最后一次写入后的通知等待时间。

### 双副本容器部署

部署模板使用同一套 Go 镜像启动两个 API 副本，由 Nginx 提供工作台并代理 HTTP API 和 WebSocket。将 RDS MySQL、Redis 的连接配置写入 `deploy/im.env`。两个副本接入同一数据库，并共用 `IM_REDIS_PREFIX`。请为不同环境配置不同前缀。

```dotenv
IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
IM_REDIS_URL=redis+cluster://redis-a.example:6379?addr=redis-b.example:6379&addr=redis-c.example:6379
IM_REDIS_PREFIX=7link-im-production
```

生产目标是阿里云 RDS MySQL 和自建 Redis Cluster。`addr` 参数可重复，供客户端在某个种子节点不可用时发现拓扑。Go 副本还需要能访问 Redis Cluster 通告的节点地址。Redis 客户端启用 TLS 时，在 Cluster URL 加上 `tls_enabled=true`，在实际部署网络验证证书与节点连通性。

RDS 使用专用 CA 时，把实例的 PEM CA 文件以只读方式挂载到迁移容器和每个 Go 副本的同一路径，例如 `/run/certs/rds-ca.pem`，并在 `deploy/im.env` 设置 `IM_MYSQL_TLS_CA_FILE=/run/certs/rds-ca.pem`。Compose 可通过附加配置为 `migrate`、`im-a`、`im-b` 分别声明该挂载。命令行执行租户初始化时，使用当前进程可读的 CA 路径。DSN 使用证书中匹配的 RDS 域名。设置 CA 文件后，服务使用 TLS 1.2 或更高版本校验证书链和主机名，连接失败时禁止回退到明文。

验收可在隔离环境设置 `IM_TEST_REDIS_SERVER` 和未占用的本机 `IM_TEST_REDIS_URL`，由脚本启动并重启测试 Redis。验证已有测试集群的协调主从切换时，改用 Cluster URL，并将 `IM_TEST_REDIS_FAILOVER_PORT` 指向本机测试从节点端口。两种情况分别检查故障时的 MySQL 待投递记录，以及切换后已有 WebSocket 的续用。

在仓库根目录执行以下命令。

```sh
docker compose -f deploy/compose.yml --profile tools run --rm --build migrate
docker compose -f deploy/compose.yml up --build -d --wait
curl --fail http://127.0.0.1:18080/readyz
```

模板把入口绑定到部署主机的回环端口，由外层入口提供 HTTPS。若由外层代理接收公网连接，需按该代理的实际地址配置 Nginx 的可信来源与真实客户端地址，否则应用会按代理地址合并统计来源限流。两个 Go 副本的端口仅供内部网络使用。

可将 `IM_TEST_NGINX` 指向 Nginx 1.28 或兼容版本，在独立测试库执行 `npm --prefix web run test:cluster`。测试替换模板中的容器地址为本地测试副本，验证停掉一台后，Nginx 仍可转发就绪探针、消息写入和 WebSocket 通知。

在有 Docker Compose、curl 和 jq 的 Linux 环境运行 `bash deploy/test-compose.sh` 可以复跑完整容器验收。脚本用两套独立的测试容器提供 MySQL 和 Redis，执行迁移并构建应用镜像，再验证静态工作台、访客登录和逐个停止副本后的消息读写。验收结束后清理本次创建的容器和数据卷。脚本已纳入 CI。

### MySQL 备份恢复演练

在 `web` 执行 `node test/restore.mjs`。使用本地 MySQL 测试实例，设置 `IM_TEST_BINARY` 和 `IM_TEST_REDIS_URL`。脚本默认使用 `127.0.0.1:3306` 的 `root` 测试账号，可通过 `IM_TEST_MYSQL_PORT`、`IM_TEST_MYSQL_USER` 和 `MYSQL_PWD` 指定测试连接，账号需要创建和删除演练库的权限。如果客户端未加入 PATH，用 `IM_TEST_MYSQL_CLI` 和 `IM_TEST_MYSQLDUMP_CLI` 指定路径。

演练创建两个随机命名的临时库，写入会话、消息和工单后，将 MySQL 一致性逻辑备份导入第二个库。恢复服务使用单独的 Redis 前缀。测试检查原会话授权、消息序号、工单版本、跨租户拒绝、幂等重试以及恢复后写入。运行结束后删除两个演练库。

要同时演练附件恢复，设置 `IM_TEST_S3_ENDPOINT`、`IM_TEST_S3_ACCESS_KEY`、`IM_TEST_S3_SECRET_KEY` 和可选的 `IM_TEST_S3_REGION`，使用支持 `--aws-sigv4` 的 curl。测试凭证需能创建和删除临时测试桶。脚本会将二进制附件复制到恢复桶，验证原访客与坐席下载字节一致，另一个租户收到 404。演练结束后清理测试桶。

生产使用 RDS 时，在独立实例上演练快照恢复或时间点恢复，并在切流前核对数据库迁移版本和应用就绪状态。如果部署启用了附件，还需恢复对象存储并验证附件下载。用生产规模的数据记录可恢复时间点和完整服务恢复耗时。

## 会话附件与语音留言

各副本设置相同的 `IM_S3_ENDPOINT`、`IM_S3_BUCKET`、`IM_S3_ACCESS_KEY` 和 `IM_S3_SECRET_KEY` 以启用附件。可设置 `IM_S3_REGION` 和 `IM_S3_SESSION_TOKEN`。生产使用 HTTPS 私有桶，服务凭证需要读、写及删除 `attachments/` 和 `archive/` 对象的权限。配置存储桶后，关闭超过 `IM_ARCHIVE_HOT_DAYS` 天（默认 90）的会话会移入 `archive/` 下每会话一个的压缩对象，读取时透明回退；`IM_ARCHIVE_RETENTION_MONTHS`（默认 0，永久保留）会在会话关闭该月数后将其删除。两者也是运行时设置，详见 [docs/message-storage.zh-CN.md](docs/message-storage.zh-CN.md)。升级前执行数据库迁移。

单个文件上限 10 MiB，Web 语音留言可录至 60 秒。当前参与者可通过消息序号下载附件，接手坐席可访问历史附件。语音留言支持 WebM、Ogg、MP4、MP3、WAV 和 AAC。Web demo 按扩展名预览图片和 PDF，播放音频和视频，其他文件提供下载。所有附件都保留下载入口。服务定期回收超过一小时且未提交为消息的对象。

上传使用 `POST /v1/conversations/{id}/attachments?name=文件名&kind=file`，请求体为 `application/octet-stream`，并携带 `Idempotency-Key`。下载使用 `GET /v1/conversations/{id}/attachments/{sequence}`。两者都要求会话令牌。历史消息中的 `attachment` 字段提供名称、类型和大小。Web SDK 对应 `sendAttachment` 和 `downloadAttachment`。

用专用 MySQL 测试库和私有 S3 测试桶执行 `go test -count=1 -run '^TestAttachmentsS3MySQL$' ./internal/httpserver`。测试环境使用 `IM_TEST_MYSQL_DSN`、`IM_TEST_S3_ENDPOINT`、`IM_TEST_S3_BUCKET`、`IM_TEST_S3_REGION`、`IM_TEST_S3_ACCESS_KEY` 和 `IM_TEST_S3_SECRET_KEY`。将同一组 `IM_TEST_S3_*` 配置传给 `npm --prefix web run test:cluster` 可验证跨副本上传、通知和下载。

## 客服工单

7link-IM 管理从客服会话发起的工单、坐席协作和 SLA，可独立运行。接入商城后，客服工单可关联商城订单或售后单。退款、退货、赔付和交易裁决由 Mall 执行，客服工作台可读取 Mall 返回的处理进度。

坐席工作台从本人接待的会话「创建或打开工单」。每个会话对应一个工单，重复创建返回原工单。命名队列的当前成员可在「工单」中查看和处理，默认队列工单在租户内对坐席开放。查看工单不授予会话正文访问权限。

工单在处理中、待跟进和已解决之间流转。已解决的工单可以重新打开。每次变更记录操作者、时间和版本，提交旧版本返回 HTTP 409。

用 `POST /v1/conversations/{id}/ticket` 创建。用 `GET /v1/tickets` 分页查询，支持 `after`、`limit` 和 `status`。用 `PUT /v1/tickets/{id}/status` 提交 `revision` 和 `status`。从 `GET /v1/tickets/{id}/events` 读取操作记录。真实 MySQL 集成测试使用 `go test -count=1 -run '^TestTicketsMySQL$' ./internal/httpserver`。

工单详情支持分派、优先级、内部备注和操作历史。新工单待分派，默认优先级为普通。坐席可在当前队列内分派，停用坐席或移出队列时，系统释放其相应工单分派并记录管理员操作。内部备注仅对有权查看工单的坐席开放。

通过 `GET /v1/tickets/{id}/assignees` 查询具名候选坐席，通过 `PATCH /v1/tickets/{id}` 提交 `revision`、`action` 和 `value`。操作支持 `assignment`、`priority` 和 `note`。分派传空字符串可清空负责人。操作历史按版本分页，包含状态、分派、优先级和内部备注。

### 工单解决时限

管理员可在「管理队列」分别配置默认队列和命名队列的解决分钟数，允许 0 到 43200，0 表示停用。新工单采用创建时所在队列的策略。计时使用连续自然时间，待跟进期间继续计时。已解决的工单重开时，沿用工单原有时限并从重开时间起重新计时，前一轮结果保留在状态变更历史。到达截止时间仍未解决即超时。

`GET /v1/tickets/sla-policy` 和 `PUT /v1/tickets/sla-policy` 用于读写队列策略，省略 `queue_id` 使用默认队列。工单列表和详情在启用时返回 `sla`，包含目标分钟数、截止时间、解决时间和当前状态。坐席工作台刷新工单时更新状态。

### 首次响应时限

在同一队列策略中设置 `first_response_minutes`，填 0 停用。新会话从创建时计时，第一条成功提交的坐席消息计为首次响应，文字、附件及语音留言均适用。未响应且提前关闭的会话计为取消。到达截止时间后才首次回复或关闭则计为未达标。坐席会话列表显示截止时间和状态。

### SLA 营业时间

在「管理队列」选择全天或营业时间。营业时间使用明确保存的 IANA 时区和每周营业日，每天配置一个开始和结束时间。跨午夜营业可拆成两个日期的时段。首次响应和工单解决都只累计营业时段内的实际分钟数。夏令时跳过的时间不累计，重复的时间按实际经过时间累计。可为每个队列添加最多 100 个日期例外，将当地日期设为休息或指定特别营业时段。日期例外覆盖当天的每周时段。

策略 API 可选传入 `business_hours`。营业时间模式使用 `mode: "business"`、`time_zone` 和 `days`。每项包含 `weekday`（周日为 0）、`start_minute` 和 `end_minute`。日期例外使用 `exceptions` 数组，填 `date`（`YYYY-MM-DD`）和 `closed`。特别营业时填写 `start_minute` 和 `end_minute`。全天模式使用 `mode: "always"`。已有工单重开时沿用创建时保存的日历。

### SLA 超时自动升级

管理员可在「管理队列」开启自动升级，默认关闭。首次响应超时且仍未回复的会话会在坐席收件箱标记已升级。仍未解决的超时工单会升为紧急，并在操作历史中记录系统升级。开启后，后台也会处理当前仍符合条件的超时项。工单重开后的新计时周期可再次升级。

策略接口使用 `escalate_overdue` 开关。多个服务副本可同时运行后台任务，升级、工单审计和实时通知在同一笔 MySQL 事务提交。

### 坐席排班

管理员可在「坐席排班」为启用的坐席配置最多 120 个互不重叠的班次。工作台以 UTC 输入和显示班次。API 接受带时区偏移的 RFC 3339 时间并统一保存为 UTC。班次包含开始时刻，截止时刻起停止自动派单。

启用排班后，自动派单要求坐席在线、处于班次内、属于目标队列且仍有容量。排班仅用于自动派单，坐席可继续处理已有会话并按现有权限手动领取。启用排班但班次为空时暂停该坐席的自动派单。

`GET /v1/staff/{id}/schedule` 供管理员或坐席本人读取。`PUT /v1/staff/{id}/schedule` 由管理员提交 `enabled`、`revision` 和完整的 `shifts` 列表。列表项包含 `starts_at` 和 `ends_at`，旧版本提交返回 HTTP 409。

## 客服运营报表

管理员可在工作台打开「运营报表」，按 UTC 日期和全部、默认或指定队列筛选。报表按所选期间创建的会话统计进线、排队、当前处理和关闭状态，并汇总关联工单、首次分配用时、首次响应、首次解决、SLA 达标及当前坐席分布。

首次分配用时从会话创建算起。首次响应和解决均展示可计算样本数。升级前缺少相应时间的记录仍计入会话总数，时长平均值按可计算样本统计。SLA 达标率按达标数除以达标与超时数之和。工单 SLA 取当前周期，平均解决时长取首次解决。坐席分布按查询时会话负责人归属。

`GET /v1/reports/operations` 接受 RFC 3339 格式的 `from` 和 `to`，查询区间包含开始时间，结束时间为排他边界，最长 93 天。`queue` 为空表示全部，值为 `default` 表示默认队列，也可传入队列 ID。坐席表格使用 `after_agent` 分页。

## 客服邮件进线

给各副本提供相同的 `IM_MAIL_CONFIG` JSON 文件。文件为邮箱数组，每项包含 `id`、租户标识 `tenant`、可选 `queue_id` 和至少 32 字节的 `token`。租户和队列由这份服务端配置决定。

可信邮件网关调用 `POST /v1/mail/inbound/{mailbox}`，通过 `X-IM-Mail-Token` 认证。JSON 含 `sender`、`message_id`、可选 `in_reply_to`、`subject` 和 `text`。网关负责信封验证和纯文本提取。按邮箱和 Message-ID 去重，已知的同发件人活跃线程归入原会话。坐席收件箱以邮件标签标识进线。

需要坐席回信时，为相应邮箱配置 `outbound`，包含网关 `url`、认证 `token` 和生成邮件 Message-ID 用的 `message_id_domain`。网关 POST 请求包含 `mailbox`、`to`、`subject`、`text`、`message_id` 和 `in_reply_to`。网关需要使用 `Idempotency-Key` 持久化去重，并保留指定 Message-ID 供客户回复归并。配置使用 HTTPS，回环地址允许本地 HTTP 测试。

坐席回复入库后由后台提交网关。工作台显示待投递、网关已接收或投递失败。连接失败、HTTP 408、429 和 5xx 会以同一 Message-ID 重试，最多 8 次。网关接收表示网关已接受投递请求，最终邮箱投递与退信由网关处理。当前出站正文为纯文本。

## 移动消息推送

通过 `IM_PUSH_CONFIG` 指定部署配置文件。可分别启用 APNs 和 FCM。APNs 对象使用 `key_file`、`key_id`、`team_id`、`topic` 和 `sandbox`。FCM 对象使用 `credentials_file` 和 `project_id`。各副本使用相同配置。应用先通过登录会话注册设备令牌，并提供本地化通知文案 `IM_NEW_MESSAGE`（iOS）或 `im_new_message`（Android）。

通知包含会话与消息标识。后台发送前重新校验登录会话、会话权限、设备绑定和已读状态。临时故障最多尝试六次，通知有效期最多 15 分钟，受登录会话到期时间约束。客户端打开通知后通过会话 API 获取正文。

后台来电使用 `incoming_call` 事件，包含会话 ID、呼叫 ID 和过期时间。iOS 使用 PushKit 令牌，在 APNs 配置中设置 `pushkit: true` 后向应用的 `.voip` topic 投递。Android 使用 FCM 高优先级数据消息。投递前校验来电处于响铃状态，并检查发起方登录会话及接听方权限。客户端须按平台规则呈现系统来电界面，并在接听前核验呼叫状态。

## 接口文档与帮助中心

服务在 `/openapi.json` 和 `/openapi.yaml` 发布 OpenAPI 文档，在 `/docs` 提供可交互的接口参考，在 `/` 提供入口页。设置 `IM_API_DOCS=off` 可关闭这些地址。`7link-im openapi --out docs/openapi.json [--format json|yaml]` 无需数据库即可导出同一份文档，提交的 [docs/openapi.json](docs/openapi.json) 与代码不一致时测试会失败。Web 帮助中心 `/help.html` 以三种语言介绍访客、坐席、管理员和运营的使用流程以及 Spring Boot 集成。B2B2C 集成的架构、安全和部署见 [docs/b2b2c-integration.zh-CN.md](docs/b2b2c-integration.zh-CN.md)。

## 服务端监控

Prometheus 和 Grafana 为可选部署。设置 `IM_METRICS_ADDR` 启动独立的 Prometheus 采集端口，例如 `127.0.0.1:9095`。在生产环境，将采集端口放在监控网络内，并在 Prometheus 目标列表中配置每个 IM 副本。应用端口继续提供 `/livez` 和 `/readyz`。配置了 MySQL 的实例在数据库故障时返回 503。Redis 和 S3 状态通过各自的指标和告警报告。指标清单见 [docs/metrics.zh-CN.md](docs/metrics.zh-CN.md)。

将 `deploy/monitoring/prometheus.yml` 作为采集配置模板，将 `deploy/monitoring/dashboard.json` 导入 Grafana 并选择 Prometheus 数据源。看板包括 API 请求和延迟、按路由的 HTTP 请求和 5xx 比例、WebSocket 连接、依赖状态及实时投递积压。Redis 探针通过已配置的发布连接发送探测消息。S3 探针检查桶是否可访问，部署凭证需允许 `HeadBucket`。共享 MySQL 投递队列按副本最大值显示。

在仓库根目录运行 `promtool check config deploy/monitoring/prometheus.yml` 和 `promtool test rules deploy/monitoring/alerts.test.yml`。告警包含实例不可用、依赖故障、投递积压、积压采样失败和 API 错误率过高。生产告警通知接收人由部署环境设置。

## 语音通话

语音服务端通过 IM_RTC_CONFIG 按租户启用。使用同一迁移命令安装通话表。Web SDK 已提供通话信令和凭证接口。 [可插拔 RTC 供应商设计](docs/rtc-providers.zh-CN.md)

## 本地验证

~~~sh
go vet ./...
go test -count=1 -covermode=atomic "-coverprofile=coverage.out" ./...
go tool cover "-func=coverage.out"
go build ./...
~~~

Linux CI 执行 race 检测及覆盖率门槛。本地执行 go test -race ./... 需要支持 cgo 的工具链。
