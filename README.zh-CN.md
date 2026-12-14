# Mercury

[English](README.md)

面向电商平台和 SaaS 平台的多租户客服系统：在线聊天、队列、带 SLA 的工单、邮件、移动推送和语音通话。一个 Go 服务（内嵌 Centrifuge）以多副本运行，依赖 MySQL 和 Redis Cluster。

**零配置：** 只需配置基础设施（数据库、Redis、存储、声网）。组织、商家、员工、队列和会话都在平台第一次提到时自动创建。

## 目录

- [快速开始](#快速开始)
- [接入你的平台](#接入你的平台)
- [功能](#功能)
- [配置](#配置)
- [部署](#部署)
- [客户端与 SDK](#客户端与-sdk)
- [文档](#文档)
- [许可](#许可)

## 快速开始

需要 Go 1.26、Node.js 22 和一个空的 MySQL 8.4 数据库。

~~~sh
export IM_MYSQL_DSN='user:password@tcp(127.0.0.1:3306)/im'
export IM_REDIS_URL='redis://127.0.0.1:6379'     # 可选，启用实时推送
go run ./cmd/7link-im                             # 自动迁移数据库，监听 127.0.0.1:8080

npm ci --prefix web && npm run dev --prefix web   # 网页在 Vite 输出的地址
~~~

然后创建第一位管理员：

1. 打开 `/console`。
2. 填写组织和管理员账号，以及服务日志里打印的**初始化码**。
3. 在 `/` 登录工作台，邀请坐席。

只想快速体验时，`go run ./cmd/7link-im provision demo "Demo Support"` 会输出一个 8 小时有效的坐席令牌：一个窗口以访客身份进入租户 `demo`，另一个窗口用这个令牌登录。

## 接入你的平台

只需设置一项 `IM_PLATFORM_JWKS_URL`，指向平台发布公钥的 HTTPS 地址。平台后端每次调用时签一个短时 JWT：

| 接口 | 作用 |
|---|---|
| `POST /v1/platform/sessions` | 为客户、商家成员或员工打开会话。缺少的组织（层级不限）、队列和账号当场自动创建。同时返回用于打开页面的一次性 `handoff` 交接码。 |
| `POST /v1/platform/revocations` | 结束某人的所有会话。 |
| `POST /v1/platform/tenant-states` | 停用或恢复一个组织及其所有下级。 |

- 员工不需要 IM 密码，打开 `/#handoff=<交接码>` 即可（管理员打开 `/console#handoff=<交接码>`）。请求方同样打开 `/#handoff=<交接码>`。交接码只能用一次，一分钟内有效，链接里不会出现会话令牌；SDK 直接从你的后端拿令牌。
- 匿名访客默认关闭，各组织的管理员在控制台打开**匿名访客**后才能使用。
- 下级组织的坐席可以在工作台联系上级。
- 上级管理员能看到下级的统计，看不到会话内容。

带 Spring Boot 代码的分步指南：[docs/zero-config.zh-CN.md](docs/zero-config.zh-CN.md) 和 `/help/zh-CN/spring-boot`。架构与安全：[docs/integration-architecture.zh-CN.md](docs/integration-architecture.zh-CN.md)。

## 功能

| 方面 | 能力 | 详情 |
|---|---|---|
| 聊天 | 访客和登录用户聊天、已读位置、搜索、转接、附件、语音留言 | [功能参考](docs/features.zh-CN.md#会话) |
| 分配 | 命名队列、坐席容量、自动派单、排班 | [功能参考](docs/features.zh-CN.md#队列与派单) |
| 排队 | 机器人欢迎语（排队位置、预计等待）、知识库推荐、留言 | [排队体验](docs/queue-experience.zh-CN.md) |
| 访客信息 | 页面、咨询对象、设备，以及综合最多四个 GeoIP 库的定位 | [访客信息](docs/visitor-context.zh-CN.md) |
| 工单与 SLA | 分派、优先级、备注、首次响应和解决时限、营业时间、自动升级 | [功能参考](docs/features.zh-CN.md#工单) |
| 报表与控制台 | 运营报表、实时看板、平台总览、带审计的运行时设置 | [控制台](docs/console.zh-CN.md) |
| 渠道 | 经网关的邮件、APNs 和 FCM 推送、声网语音通话 | [功能参考](docs/features.zh-CN.md#邮件进线) |
| 存储 | 已关闭会话归档到对象存储，默认保留 24 个月 | [消息存储](docs/message-storage.zh-CN.md) |
| 实时 | 退出或撤销时立即断开、在线状态、连接限额 | [实时连接管控](docs/realtime-controls.zh-CN.md) |

## 配置

除数据库外都有默认值。标注“运行时”的设置也可以在控制台修改，无需重启。

**必填**

| 变量 | 用途 |
|---|---|
| `IM_MYSQL_DSN` | MySQL 8.4 连接。连接其他主机上的数据库时使用 TLS 并校验证书（见 `IM_MYSQL_TLS`）。 |

**生产建议配置**

| 变量 | 用途 |
|---|---|
| `IM_REDIS_URL`、`IM_REDIS_PREFIX` | 跨副本实时推送（`redis://`、`rediss://`、`redis+cluster://`） |
| `IM_PLATFORM_JWKS_URL` | 平台接入 |
| `IM_S3_ENDPOINT`、`IM_S3_BUCKET`、`IM_S3_ACCESS_KEY`、`IM_S3_SECRET_KEY` | 附件和归档（`IM_S3_REGION`、`IM_S3_SESSION_TOKEN` 可选） |
| `IM_AGORA_APP_ID`、`IM_AGORA_APP_CERTIFICATE` | 所有租户的语音通话 |
| `IM_TRUSTED_PROXY_CIDRS` | 允许提供 `X-Forwarded-For` 的代理 |
| `IM_SETTINGS_KEY` | 加密密钥类运行时设置以及在控制台保存的服务商密钥（32 字节，base64） |

**可选**

| 变量 | 默认 | 用途 |
|---|---|---|
| `IM_HTTP_ADDR` | `127.0.0.1:8080` | 监听地址 |
| `IM_AUTO_MIGRATE` | `on` | 设为 `off` 后只通过 `7link-im migrate` 迁移 |
| `IM_MIGRATE_DSN` | `IM_MYSQL_DSN` | 执行迁移的账号，这样服务账号只需要数据读写权限 |
| `IM_MYSQL_TLS` | `verify` | 设为 `off` 允许以明文连接远程 MySQL（仅限可信内网）；本机回环和 Unix 套接字不受限制。私有 CA 用 `IM_MYSQL_TLS_CA_FILE` |
| `IM_OPERATOR_TENANT` | 初始化表单创建的组织，或断言中第一个声明类型为 `platform` 的顶级组织 | 其管理员为平台运营（只有一个） |
| `IM_ARCHIVE_HOT_DAYS` / `IM_ARCHIVE_RETENTION_MONTHS` | 90 / 24 | 归档和删除已关闭的会话，运行时 |
| `IM_ARCHIVE_CLIENT_IP_DAYS` | 90 | 访客 IP 地址保留天数，到期清除（0 为保留），运行时 |
| `IM_NOTIFY_RECORD_DAYS` / `IM_NOTIFY_IM_RECORD_DAYS` / `IM_NOTIFY_AUDIT_DAYS` | 30 / 7 / 180 | 平台通知记录、消息与来电推送记录、通知审计日志的保留天数，到期删除（0 为保留），运行时 |
| `IM_NOTIFY_INBOX_DAYS` / `IM_NOTIFY_USAGE_DAYS` | 90 / 400 | 应用内收件箱条目和通知每日用量计数的保留天数，到期删除（0 为保留），运行时 |
| `IM_NOTIFY_ADDRESS_HOURLY` | 10 | 同一地址在短信、邮件、WhatsApp 每个渠道每小时最多收到的条数（1–1000），运行时 |
| `IM_GEOIP_DIR`、`IM_GEOIP_SOURCES`、`IM_GEOIP_DB` | 无 | 访客定位，运行时 |
| `IM_VISITOR_IP` | `on` | 设为 `off` 不记录 IP，运行时 |
| `IM_REALTIME_*` | 见[实时连接管控](docs/realtime-controls.zh-CN.md) | 连接限额，运行时 |
| `IM_METRICS_ADDR` | 关闭 | Prometheus 采集端口 |
| `IM_API_DOCS` | `on` | `/docs` 和 `/openapi.json` |
| `IM_MAIL_CONFIG`、`IM_PUSH_CONFIG`、`IM_RTC_CONFIG` | 无 | 邮箱；通知渠道：按应用配置的推送凭据，以及可选的 `sms`、`email`、`whatsapp` 部分（[通知](docs/notifications.zh-CN.md)），即每个服务商的初始值，运营可以在控制台替换；按租户的 RTC |
| `IM_CONSOLE_LOCK` | 无 | 以逗号分隔的服务商类型，保留在环境变量中、在控制台只读：`push`、`sms`（含其路由）、`sms_routes`、`email`、`whatsapp`（[服务商配置](docs/provider-config.zh-CN.md)） |

## 部署

公开镜像 `ghcr.io/7link-team/mercury-server` 支持 Linux amd64 和 arm64，包含 API、WebSocket 和内嵌网页。Compose 使用官方 Nginx 向两个服务端副本转发流量。

从 [GitHub Releases](https://github.com/7link-team/mercury/releases) 解压同版本的 `mercury-compose.tar.gz`，按部署文档配置 `deploy/im.env`，并在提示时输入发布标签。

~~~sh
printf "%s " "Release tag:"
read -r IM_RELEASE
export IM_SERVER_IMAGE="ghcr.io/7link-team/mercury-server:${IM_RELEASE:?}"
docker compose -f deploy/compose.yml pull
docker compose -f deploy/compose.yml up --no-build -d --wait
curl --fail http://127.0.0.1:18080/readyz
~~~

**数据保留默认开启：**超过 24 个月的已关闭会话会被删除，且无法恢复。如需全部保留，请设置 `IM_ARCHIVE_RETENTION_MONTHS=0`。

生产检查清单、RDS TLS、监控、升级、测试和备份演练：[docs/deployment.zh-CN.md](docs/deployment.zh-CN.md)。

## 客户端与 SDK

| 客户端 | 位置 |
|---|---|
| Web 和 H5（访客、工作台、控制台、帮助中心） | `web/`，TypeScript SDK 在 `web/src/sdk.ts` |
| 桌面 demo 和 npm SDK | [desktop/README.md](desktop/README.md) |
| Android SDK 和 demo | [android/README.md](android/README.md) |
| iOS（Swift）SDK 和 demo | [ios/README.md](ios/README.md) |

## 文档

| 主题 | 文档 |
|---|---|
| 全部功能细节 | [docs/features.zh-CN.md](docs/features.zh-CN.md) |
| 部署与验证 | [docs/deployment.zh-CN.md](docs/deployment.zh-CN.md) |
| 平台接入 | [docs/zero-config.zh-CN.md](docs/zero-config.zh-CN.md)、[docs/integration-architecture.zh-CN.md](docs/integration-architecture.zh-CN.md) |
| 接口参考 | 运行中服务的 `/docs`，[docs/openapi.json](docs/openapi.json) |
| 工程与发布规范 | [docs/engineering.zh-CN.md](docs/engineering.zh-CN.md) |
| 监控指标 | [docs/metrics.zh-CN.md](docs/metrics.zh-CN.md) |
| 语音供应商 | [docs/rtc-providers.zh-CN.md](docs/rtc-providers.zh-CN.md) |
| 页面地址（URL、前进后退、深链接） | [docs/routing.zh-CN.md](docs/routing.zh-CN.md) |

## 许可

PolyForm Noncommercial 1.0.0，商业使用需另行授权。[许可证](LICENSE) · [发布版本](https://github.com/7link-team/mercury/releases)
