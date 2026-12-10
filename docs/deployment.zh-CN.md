# 部署与验证

[English](deployment.md) · [README](../README.zh-CN.md)

## 镜像

每个版本向 GHCR 发布两个镜像，支持 Linux amd64 和 arm64，公开可拉取，无需登录。

| 镜像 | 内容 | 作用 |
|---|---|---|
| `ghcr.io/7link-team/mercury-api:<版本>` | Go 服务 `7link-im` | 服务端：HTTP API、WebSocket、数据库迁移、后台任务。部署两个或更多副本。 |
| `ghcr.io/7link-team/mercury-gateway:<版本>` | Nginx + 构建好的网页（`/`、`/console.html`、`/help.html`） | 提供网页，并把 `/v1` 和 `/connection` 转发到各 API 副本。已有自己的入口和静态托管时可以不用。 |

## 生产架构

```
用户 ─HTTPS─▶ 入口 ─▶ gateway（Nginx + 网页）─▶ api 副本 A ─┐
                                            └─▶ api 副本 B ─┼─▶ MySQL（RDS）
                                                            ├─▶ Redis Cluster
                                                            └─▶ S3 存储桶（可选）
```

生产使用阿里云 RDS MySQL 和自建 Redis Cluster。

## 用 Compose 部署

1. 解压发布附件 `mercury-compose.tar.gz`（或直接用仓库里的 `deploy/`）。
2. 编写 `deploy/im.env`：

   ~~~dotenv
   IM_MYSQL_DSN=im:password@tcp(rds.example:3306)/im?tls=true
   IM_REDIS_URL=redis+cluster://redis-a.example:6379?addr=redis-b.example:6379&addr=redis-c.example:6379
   IM_REDIS_PREFIX=mercury-production
   ~~~

3. 启动预构建镜像（两个镜像用同一版本）：

   ~~~sh
   export IM_API_IMAGE=ghcr.io/7link-team/mercury-api:v0.2.6
   export IM_GATEWAY_IMAGE=ghcr.io/7link-team/mercury-gateway:v0.2.6
   docker compose -f deploy/compose.yml pull
   docker compose -f deploy/compose.yml up --no-build -d --wait
   curl --fail http://127.0.0.1:18080/readyz
   ~~~

   服务启动时自动迁移数据库。如需单独执行迁移，设置 `IM_AUTO_MIGRATE=off`，先运行 `docker compose -f deploy/compose.yml --profile tools run --rm --no-build migrate`。

从源码构建时，把 `--no-build` 换成 `--build`，不设镜像变量。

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
| 数据保留 | 已关闭的会话在 `IM_ARCHIVE_RETENTION_MONTHS`（默认 24）个月后删除，访客 IP 地址在 `IM_ARCHIVE_CLIENT_IP_DAYS`（默认 90）天后清除，有无对象存储都会执行。设为 `0` 表示保留。 |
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
- 全新安装会在 24 个月后删除已关闭会话，90 天后清除访客 IP 地址。已有会话的数据库升级后仍和以前一样全部保留：升级会在控制台把两项都记为 0，并在变更历史中留下记录。删除无法恢复，所以只有运营人员在控制台设置页填写期限后才会开始。
- 队列策略的 `welcome` 欢迎语改为 `replies`，按语言分别保存欢迎语和无人在线提示。已有欢迎语会复制到每种语言。旧字段保留到下一个版本，保证滚动升级不中断。
- 连接其他主机上的 MySQL 现在必须使用经过校验的 TLS（见上文 `IM_MYSQL_TLS`）。以明文连接远程 MySQL 的部署（例如 Compose 中的 `tcp(mysql:3306)`）升级后无法启动，需要配置 CA（`IM_MYSQL_TLS_CA_FILE` 或 `IM_RDS_CA_FILE`），或在可信内网中设置 `IM_MYSQL_TLS=off`。
- 配置了平台（`IM_PLATFORM_JWKS_URL`）时，升级后所有已有组织都不再接受匿名访客咨询；通过平台登录的客户不受影响。组织管理员可在控制台“排队设置 → 匿名访客”中重新开启。
- 迁移等待表锁最多 5 秒，超时后隔 2 秒重试，最多 30 次。等待锁的表结构变更会挡住该表上的其他所有查询，缩短等待可以在旧事务未结束时让业务查询继续执行。如果所有重试期间（约三分半钟）表一直被占用，迁移会报错并指明是在等锁：结束长时间运行的事务（可查看 `SHOW PROCESSLIST` 或 `information_schema.innodb_trx`）后重新启动。迁移事务内的语句因行锁超时不会重试，同样报错并给出相同提示。
- 迁移 31 到 39 把各类 ID 换成雪花 ID：停掉所有副本，执行迁移，再启动新版本。旧的链接和标识继续可用：

| 迁移 | 转换内容 |
|---|---|
| 31 | 知识库文章 ID（保留租户内旧文章链接） |
| 32 | 附件 ID（对象存储键不变） |
| 33 | 通话 ID 和待发送的来电推送（保留旧通话链接和 RTC 房间名） |
| 34 | 工单 ID 和事件引用（保留旧工单链接） |
| 35 | 队列 ID、路由和 SLA 引用（接口仍接受旧队列标识） |
| 36 | 租户 ID 及其引用，包括待投递的实时频道 |
| 37 | 会话 ID 及其引用（保留旧会话链接） |
| 38 | 参与者 ID 和待投递的实时频道（接口仍接受旧标识） |
| 39 | 消息和转接记录 ID（消息序号仍是会话游标） |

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
- 设置 `IM_TEST_UPGRADE_BINARY` 时用旧版本写入数据，再用 `IM_TEST_BINARY` 迁移。CI 以 `v0.1.0` 为基线。

在预发环境还要验证 RDS 时间点恢复、对象存储恢复、Redis Cluster 切换和就绪状态后再切流，并按生产数据量记录恢复耗时。

## 发布

- 打 `vMAJOR.MINOR.PATCH` 格式的标签后，测试通过的构建会发布到 [GitHub Releases](https://github.com/7link-team/mercury/releases)，两个镜像推送到 GHCR。用 `SHA256SUMS` 校验下载文件。
- 发布附件：桌面 demo（macOS arm64 和 x64、Linux、Windows）、Android demo 和 SDK、iOS 模拟器 demo、Swift SDK、Web demo、npm SDK、Compose 文件、测试报告。
