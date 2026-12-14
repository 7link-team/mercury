# 部署与验证

[English](deployment.md) · [README](../README.zh-CN.md)

## 镜像

公开镜像 `ghcr.io/7link-team/mercury-server:<版本>` 支持 Linux amd64 和 arm64。它包含 HTTP API、WebSocket、迁移工具、后台任务和内嵌 Web 页面。请使用 [GitHub Releases](https://github.com/7link-team/mercury/releases) 列出的具体版本标签。服务端设置 `IM_WEB=off` 可关闭内嵌页面。

## 生产架构

```
用户 → HTTPS 入口 → Nginx → im-a、im-b（mercury-server） → 共享 MySQL、Redis、可选 S3
```

生产使用阿里云 RDS MySQL 和自建 Redis Cluster。

## 用 Compose 部署

1. 解压同版本的发布附件 `mercury-compose.tar.gz`。Compose 使用官方 `nginx:1.28-alpine` 并挂载包内的 `deploy/nginx.conf`。
2. 编写 `deploy/im.env`：

   ~~~dotenv
   IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
   IM_REDIS_URL=redis+cluster://redis-a.example:6379?addr=redis-b.example:6379&addr=redis-c.example:6379
   IM_REDIS_PREFIX=mercury-production
   ~~~

3. 启动服务。出现提示时输入所选版本的标签。

   ~~~sh
   printf "%s " "Release tag:"
   read -r IM_RELEASE
   export IM_SERVER_IMAGE="ghcr.io/7link-team/mercury-server:${IM_RELEASE:?}"
   docker compose -f deploy/compose.yml pull
   docker compose -f deploy/compose.yml up --no-build -d --wait
   curl --fail http://127.0.0.1:18080/readyz
   ~~~

   服务启动时自动迁移数据库。如需单独执行迁移，设置 `IM_AUTO_MIGRATE=off`，拉取镜像后、启动服务前运行 `docker compose -f deploy/compose.yml --profile tools run --rm --pull never migrate`。

从源码构建时，跳过镜像变量配置和 `pull`，然后把 `--no-build` 换成 `--build`。从旧双镜像部署升级时，使用新版 Compose 和 Nginx 配置，将旧镜像变量替换为 `IM_SERVER_IMAGE`。

### 检查清单

| 事项 | 做法 |
|---|---|
| Redis 前缀 | 同一环境的副本用同一前缀，不同环境用不同前缀（默认 `7link-im`）。 |
| Redis 网络 | 每个副本都要能访问 Redis 节点通告的地址。`addr` 可重复填写多个种子节点。集群要求 TLS 时加 `tls_enabled=true`。 |
| 公网 HTTPS | Compose 把 Nginx 绑定在主机回环地址。由外层入口提供 HTTPS，同源转发 `/v1` 和 `/connection`，WebSocket 保留 `Host` 和 `Origin`。 |
| 客户端地址 | 把 `IM_TRUSTED_PROXY_CIDRS` 设为代理网段，否则限流会把所有请求算作来自代理。 |
| 健康检查 | API 端口提供 `/livez` 和 `/readyz`；MySQL 故障时 `/readyz` 返回 503。 |
| MySQL TLS | `IM_MYSQL_TLS` 默认为 `verify`：连接其他主机上的 MySQL 时使用 TLS 并校验证书，DSN 中对远程主机写 `tls=false` 或 `tls=preferred` 会被拒绝。本机回环和 Unix 套接字不受限制。`IM_MYSQL_TLS=off` 允许明文，只应在可信内网中使用。 |
| 数据库账号 | 把 `IM_MIGRATE_DSN` 设为有改表权限的账号，`IM_MYSQL_DSN` 里的服务账号就只需要数据读写权限。未设置时用 `IM_MYSQL_DSN` 迁移。 |
| 数据保留 | 已关闭的会话在 `IM_ARCHIVE_RETENTION_MONTHS`（默认 24）个月后删除，访客 IP 地址在 `IM_ARCHIVE_CLIENT_IP_DAYS`（默认 90）天后清除，有无对象存储都会执行。通知记录在 `IM_NOTIFY_RECORD_DAYS`（平台发送，默认 30）或 `IM_NOTIFY_IM_RECORD_DAYS`（消息与来电推送，默认 7）天后删除，通知审计日志在 `IM_NOTIFY_AUDIT_DAYS`（默认 180）天后删除，应用内收件箱条目在 `IM_NOTIFY_INBOX_DAYS`（默认 90）天后删除，通知每日用量在 `IM_NOTIFY_USAGE_DAYS`（默认 400）天后删除。设为 `0` 表示保留。 |
| 通知 | 服务商需要 `IM_MYSQL_DSN`。运营在控制台“集成配置”中配置推送应用（上传 APNs `.p8` 和 FCM JSON）、短信服务商和路由、邮件网关以及 WhatsApp，可先测试，保存时填写原因；修改 5 秒内应用到所有副本，无需重启。保存需要 `IM_SETTINGS_KEY`（32 字节，base64，所有副本相同），用于加密密钥；未设置时该页面只读。`IM_PUSH_CONFIG` 可选：它包含推送应用，以及可选的 `sms`（阿里云和 OneWaySMS 服务商，按国际区号路由）、`email`（HTTP 邮件网关，与 `IM_MAIL_CONFIG` 相互独立）和 `whatsapp`（Cloud API）部分，作为每个服务商的初始值；控制台的值覆盖对应项，“重置”恢复文件中的值。任何一部分无效都会导致启动失败。`IM_CONSOLE_LOCK`（如 `push,sms`）让所列类型保留在环境变量中、在控制台只读（[provider-config.zh-CN.md](provider-config.zh-CN.md)）。各副本必须能访问服务商，服务商也必须能通过公网访问 `/v1/notification-callbacks/…` 以推送送达回执：每个短信服务商和邮件网关的回执地址从“集成配置”复制（密钥在首次保存时生成；“轮换密钥”会替换它，旧地址随即失效）；其他地址见 [notifications.zh-CN.md](notifications.zh-CN.md#消息渠道) 和帮助中心。`IM_NOTIFY_ADDRESS_HOURLY`（默认 10，范围 1–1000）限制每个地址每小时收到的短信、邮件或 WhatsApp 条数。 |
| 匿名访客 | 设置了 `IM_PLATFORM_JWKS_URL` 时，每个组织默认不接受匿名访客咨询，组织管理员在控制台“排队设置 → 匿名访客”中开启后才接受。通过平台登录的客户不受影响。 |
| 商品目录 | 把 `IM_PLATFORM_CATALOG_URL` 设为平台商品目录接口的基础地址（HTTPS；只有回环主机可用 HTTP；不能带凭据、查询参数或片段），坐席即可搜索商品并发送目录卡片。需要同时配置 `IM_MYSQL_DSN` 和 `IM_SETTINGS_KEY`，后者用于加密 IM 自己的签名私钥；所有副本必须使用同一个 `IM_SETTINGS_KEY`，更换后已保存的签名密钥无法解密（目录调用返回 503，直到删除 `platform_signing_keys` 中的记录并重新生成密钥）。平台用 `GET /v1/platform/jwks.json` 中的公钥验证 IM 的调用。各副本都要能访问目录主机；调用 3 秒超时。不设置时该功能关闭。接口约定见帮助中心“业务后端接入 → 商品目录”。 |
| 安全加固 | 网关发送安全响应头（Content-Security-Policy、`X-Frame-Options: DENY`、`X-Content-Type-Options: nosniff`），并隐藏版本号（`server_tokens off`）。容器以只读方式运行，去掉全部 capabilities，并启用 `no-new-privileges`。 |

### RDS 使用专用 CA

- 把 `IM_RDS_CA_FILE` 设为主机上的 PEM 路径，并在每条命令的 `-f deploy/compose.yml` 后加 `-f deploy/compose.rds-tls.yml`，CA 会以只读方式挂载到迁移容器和两个副本。
- DSN 使用证书中的域名。
- 在 Docker 外运行时，把 `IM_MYSQL_TLS_CA_FILE` 设为进程可读的路径。
- 配置 CA 后，连接要求 TLS 1.2 及以上，校验证书链和主机名，失败时不会回退到明文。

## 监控

- 设置 `IM_METRICS_ADDR`（如 `127.0.0.1:9095`）启动独立的 Prometheus 采集端口，放在内网，并把每个副本加入采集目标。指标清单见 [metrics.zh-CN.md](metrics.zh-CN.md)。
- `deploy/monitoring/prometheus.yml` 是采集配置模板；把 `deploy/monitoring/dashboard.json` 导入 Grafana（请求与延迟、按路由的 5xx 比例、WebSocket、依赖状态、投递积压）。
- S3 探针需要 `HeadBucket` 权限。
- 用 `promtool check config deploy/monitoring/prometheus.yml` 和 `promtool test rules deploy/monitoring/alerts.test.yml` 检查配置和告警规则。告警包括实例不可用、依赖故障、投递积压、积压采样失败和 API 错误率过高。

## 升级

- 升级前备份 MySQL。回滚时先恢复备份，再启动旧版本。
- 迁移等待表锁最多 5 秒，超时后隔 2 秒重试，最多 30 次。等待锁的表结构变更会挡住该表上的其他所有查询，缩短等待可以在旧事务未结束时让业务查询继续执行。如果所有重试期间（约三分半钟）表一直被占用，迁移会报错并指明是在等锁：结束长时间运行的事务（可查看 `SHOW PROCESSLIST` 或 `information_schema.innodb_trx`）后重新启动。迁移事务内的语句因行锁超时不会重试，同样报错并给出相同提示。

## 验证构建

~~~sh
go vet ./...
go test -count=1 -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go build ./...
npm run test:sdk --prefix web
bash deploy/test-compose.sh
~~~

Linux CI 还会执行 `-race` 和覆盖率门槛；本地跑 `-race` 需要支持 cgo 的工具链。下面每项测试都要使用专用的 MySQL 和 Redis。

| 测试 | 命令 | 配置 |
|---|---|---|
| Go 集成测试 | `go test -count=1 ./...` | `IM_TEST_MYSQL_DSN`、`IM_TEST_REDIS_URL`。MySQL 账号还需要能创建和删除 `im_setup_*` 库。 |
| 双副本 | `npm --prefix web run test:cluster` | `IM_TEST_BINARY`、`IM_TEST_MYSQL_DSN`、`IM_TEST_REDIS_URL` |
| ……加压 | 同上 | `IM_TEST_CLUSTER_LOAD=1`，`IM_TEST_LOAD_ROOMS` 1–24（默认 8，每个会话 100 条） |
| ……Redis 重启 | 同上 | `IM_TEST_REDIS_SERVER` 和一个空闲的本机 `IM_TEST_REDIS_URL` |
| ……Redis 主从切换 | 同上 | Cluster 地址和 `IM_TEST_REDIS_FAILOVER_PORT`（从节点端口） |
| ……经过 Nginx | 同上 | `IM_TEST_NGINX`（Nginx 1.28 或兼容版本） |
| ……附件 | 同上 | `IM_TEST_S3_*` |
| 容器 | `bash deploy/test-compose.sh` | 有 Docker Compose、curl、jq 的 Linux |
| MySQL TLS | `bash deploy/test-mysql-tls.sh` | 有 Docker 和 OpenSSL 的 Linux；或 `IM_TEST_MYSQL_TLS_DSN`、`IM_TEST_MYSQL_TLS_CA_FILE`、`IM_TEST_MYSQL_UNRELATED_CA_FILE`、`IM_TEST_MYSQL_TLS_MISMATCH_DSN` |
| 浏览器端到端 | `npm --prefix desktop run test:e2e` | `IM_TEST_BINARY`、`IM_TEST_MYSQL_DSN`、`IM_TEST_REDIS_URL`、`IM_TEST_BROWSER` |

双副本测试会启动替代副本，在有客户端连接时停掉一个副本，向存活副本写入，然后重连，验证从最后序号补拉和后续通知。

## 备份恢复演练

运行 `node web/test/restore.mjs`。

- 需要 `IM_TEST_BINARY` 和 `IM_TEST_REDIS_URL`。默认用 `127.0.0.1:3306` 的 `root`，可用 `IM_TEST_MYSQL_PORT`、`IM_TEST_MYSQL_USER`、`MYSQL_PWD` 修改，账号需要建库删库权限。客户端不在 PATH 时用 `IM_TEST_MYSQL_CLI` 和 `IM_TEST_MYSQLDUMP_CLI` 指定。
- 演练写入会话、消息和工单，把逻辑备份恢复到第二个库，检查授权、消息序号、工单版本、租户隔离、幂等重试和恢复后的写入。
- 设置 `IM_TEST_S3_ENDPOINT`、`IM_TEST_S3_ACCESS_KEY`、`IM_TEST_S3_SECRET_KEY`（可选 `IM_TEST_S3_REGION`）会同时演练附件恢复，需要支持 `--aws-sigv4` 的 curl。

在预发环境还要验证 RDS 时间点恢复、对象存储恢复、Redis Cluster 切换和就绪状态后再切流，并按生产数据量记录恢复耗时。

## 发布

- 打 `vMAJOR.MINOR.PATCH` 格式的标签后，测试通过的构建会发布到 [GitHub Releases](https://github.com/7link-team/mercury/releases)，服务端镜像推送到 GHCR。用 `SHA256SUMS` 校验下载文件。
- 发布附件：桌面 demo（macOS arm64 和 x64、Linux、Windows）、Android demo 和 SDK、iOS 模拟器 demo、Swift SDK、Web demo、npm SDK、Compose 文件、测试报告。
