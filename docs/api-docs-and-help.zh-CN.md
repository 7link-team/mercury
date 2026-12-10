# 接口文档、Spring Boot 集成指南与帮助中心

[English](api-docs-and-help.md)

B2B2C 平台的集成方（通常是 Spring Boot 后端）需要由产品本身提供的接口参考和分步集成指南。坐席、管理员和运营需要 Web 应用内的使用文档。本页定义接口文档站点、OpenAPI 契约检查、从 7link-platform 引入的指标，以及 Web 帮助中心。

用户在 2026-12-09 的决定：

- 照搬 7link-platform 提供接口文档和指标的方式。
- 指标保留在独立的内网端口（`IM_METRICS_ADDR`），增加 7link-platform 的 HTTP 指标并在文档中列出。公网网关不代理 `/metrics`。
- 接口文档与 7link-platform 一样公开，`IM_API_DOCS=off` 可关闭。
- 使用和流程文档放在 Web 帮助页面中。

## 范围

包含：

1. **接口文档站点。**
   - 在 `/docs` 提供 `pkg/extension/huma/docs` 中内嵌的站点。默认查看器为 Scalar，另可选择 Swagger UI、ReDoc 和 RapiDoc。所有资源均已内嵌，不依赖 CDN。
   - 在 `/openapi.json` 和 `/openapi.yaml` 提供规范文件。在 Go 端口的 `/` 提供接口入口页。
   - 保持无包装的响应契约：不使用 `{code,message,meta,data}` 包装。
   - 网关代理 `/docs`、`/docs/*` 和 `/openapi.*` 到 Go 副本，对外开放。
2. **OpenAPI 内容。**
   - `info.description` 用 Markdown 给出集成概览，并链接到帮助中心的指南。
   - 每个操作从固定列表中取一个标签，每个标签都有描述：
     - 集成：访客会话、撤销、匿名访客会话、入站邮件。
     - 会话、对话、排队体验、工单、知识库。
     - 路由与队列、员工、报表、运营控制台、通话、实时、健康检查。
   - 集成相关操作带有摘要、说明、请求示例和 `x-codeSamples`：Spring Boot 3 `RestClient` 的 Java 示例和 curl。
3. **契约检查**（与 7link-platform 相同）：
   - `7link-im openapi --out FILE [--format json|yaml]` 命令不启动监听即可写出文档。写入是原子的，版本固定为 `0.0.0`，保证输出稳定。
   - 提交 `docs/openapi.json`。服务输出与它不一致时，Go 测试 `TestPublishedOpenAPI` 失败，并提示「run `go run ./cmd/7link-im openapi --out docs/openapi.json` and commit the result」。
   - 规范检查测试：
     - 多次运行输出完全一致。
     - operationId 唯一且为 lowerCamelCase。
     - 每个操作恰好有一个列表内的标签，每个标签都有描述。
     - 每个路径参数都出现在路径模板中。
     - 每个集成操作都有摘要和代码示例。
4. **来自 7link-platform 的指标：**
   - `http_server_requests_total`（counter）、`http_server_request_duration_seconds`（histogram，默认分桶）和 `http_server_response_size_bytes`（histogram，分桶为 128 × 2ⁿ 共 16 级），标签为 `method`、`route` 和 `status`。
   - `route` 是路由模式，例如 `/v1/conversations/{id}`，未匹配时为 `unmatched`，绝不使用原始路径。
   - 由最外层路由中间件记录，因此 404 和在 Huma 之前被拒绝的请求也会计入。
   - 保留 `im_http_request_duration_seconds`，因为现有看板和告警在使用它。
   - 指标端点同时支持 OpenMetrics 格式。
   - `docs/metrics.md` 列出每个指标及其标签和含义。
   - 看板增加请求速率和错误比例面板。现有的 `IMHighAPIErrorRate` 告警已覆盖 5xx 比例，因此不新增规则。
5. **帮助中心。**
   - `/help.html` 是公开的 Vite 页面，带目录，提供 zh-CN、en-US 和 ms-MY。章节：
     - 概览与角色。
     - 匿名访客流程。
     - 已登录顾客和商家流程（B2B2C）。
     - 坐席工作台。
     - 排队体验。
     - 管理。
     - 运营控制台。
     - Spring Boot 集成指南。
     - 邮件、推送和通话。
     - 监控与指标。
     - 故障排查。
   - 主应用顶栏和控制台导航都链接到帮助中心。
   - 架构图（网络分区、端到端时序、部署）使用 `docs/b2b2c-integration.md` 中的 Mermaid 源码。Mermaid 作为 npm 依赖由 Vite 打包，只在图表出现在屏幕上时加载，不使用 CDN。

不包含：

- `/docs` 的登录认证，按决定公开。
- 生成 Java 客户端代码（OpenAPI Generator）。指南使用手写的 `RestClient` 调用，因为服务端只调用集成接口；客户端使用 Web、Android 和 iOS SDK。
- 翻译 OpenAPI 描述。接口参考与 7link-platform 一样使用英文，帮助中心做本地化。
- Markdown 渲染库。帮助内容是结构化的 TypeScript 数据，用 DOM 节点渲染，不使用 `innerHTML`；唯一例外是 Mermaid 对页面自带图表源码返回的 SVG（`securityLevel: strict`）。
- 把指标移到主端口。

## 上线

- `IM_API_DOCS` 默认为 `on`。设为 `off` 时，Go 端口上的 `/`、`/docs*` 和 `/openapi.*` 返回 404，网关上的对应路径也随之返回 404。
- 网关镜像增加三个 `location` 块。旧网关可以继续工作，只是没有文档。
- 无数据库迁移。

## 流程

文档只读，帮助中心是静态页面，因此没有状态流转。

指南中说明的集成流程：

1. 用户登录 Spring Boot 平台。平台决定咨询目标：
   - 顾客咨询店铺：该店铺的客服租户。
   - 顾客或商家咨询平台：平台租户。
   - 对商家成员，平台还要校验其代表该店铺的权限。
2. 后端携带租户密钥调用 `POST /v1/tenants/{slug}/requester-sessions`。请求体包含 `kind`、`subject`、`shop`、`display_name`、可选的 `queue_id` 和最多 12 个 `attributes`。响应是带有 `token` 和 `expires_at`（1 小时）的会话。
3. 后端把令牌返回给浏览器或应用，绝不返回密钥。客户端把令牌交给 Web、Android 或 iOS SDK。如果要打开客服页面，后端先用 `POST /v1/session/handoffs` 把令牌换成一次性交接码，客户端再用 `#handoff=<交接码>` 打开页面；交接码只能用一次，一分钟内有效。不再接受 `#requester=<token>` 链接。
4. 用户退出登录或账号被停用时，后端用相同身份调用 `POST /v1/tenants/{slug}/requester-sessions/revoke`，这会断开实时连接。
5. 一小时到期前，客户端向后端申请新会话。相同的租户、kind、subject 和 shop 对应同一个身份，因此会话历史也相同。

错误及指南中的处理方式：

| 状态码 | 含义 | 指南处理 |
|---|---|---|
| 400 | 请求体无效（字段长度、kind、attributes 过多） | 修正请求，不要重试 |
| 401 | 密钥错误 | 告警，检查密钥轮换 |
| 404 | 未知的租户标识 | 修正配置 |
| 429 | 被限流 | 退避重试 |
| 5xx | 服务不可用 | 退避重试，最多 3 次 |

相同的会话请求是幂等的。

## 评审维度

| 维度 | 决定 |
|---|---|
| 依据 | `pkg/extension/huma/docs`（来自 7link-platform 的内嵌站点）和 `pkg/extension/huma/huma.go`：`PlainResponses` 在 `docs.Register` 之前就返回，因此目前 `/docs` 关闭，操作也没有标签。`internal/httpserver/monitor.go` 有按操作统计的 `im_http_request_duration_seconds` 和独立的指标监听端口。`deploy/monitoring` 有看板、告警和 promtool 测试。对 7link-platform 的调研：`/docs` 和 `/openapi.*` 公开、导出命令、`openapi-check` 漂移测试、`openapi_test.go` 中的规范检查、按 chi 路由模式打标签的 HTTP 指标，那里没有帮助页面和 Spring Boot 指南。访客会话接口在 `internal/support/requester_sessions.go`，`#requester=` 交接在 `web/src/main.ts`。用户决定见上文。 |
| 范围 | 见「范围」。 |
| 上线 | 见「上线」。 |
| 流程 | 见「流程」。 |
| 异常 | 文档关闭：404。未知的章节锚点：页面从顶部打开。不支持的语言：回退到 en-US。未启用 JavaScript 的浏览器：帮助页面提示启用 JavaScript。 |
| 审计 | 无。页面只读，访问记录在网关日志中。 |
| 删除与保留 | 无。 |
| 权限 | `/docs`、`/openapi.*` 和 `/help.html` 公开，不包含任何密钥或租户数据。`/metrics` 保留在内网端口。指南要求集成方把租户密钥保留在服务端。 |
| 计算 | 仅指标：错误比例为 `sum(rate(http_server_requests_total{status=~"5.."}[5m])) / sum(rate(http_server_requests_total[5m]))`。 |
| 模式 | 文档：在 Scalar 中查看和试调接口（请求发往同源）。帮助：只读，带目录和语言切换。 |
| 字段依赖 | 无。 |
| 状态操作 | 帮助：代码块的复制按钮显示「已复制」2 秒。复制失败时显示「复制失败，请手动选择文本」。 |
| 校验 | `IM_API_DOCS`：`on` 或 `off`，其他值会使启动失败并报错。导出命令接受 `json` 或 `yaml`，文档为空（没有路径）时报错。 |
| 数据模型 | 无。 |
| 时间审计 | 无。 |
| 索引 | 无。 |
| DDL | 无。 |
| 本地化 | 帮助中心：完整的 zh-CN、en-US 和 ms-MY 文本。代码示例不翻译。OpenAPI 参考使用英文。 |
| 配置 | `IM_API_DOCS`（环境变量，运维，on/off，默认 on）。 |
| 状态 | 帮助：已加载、已切换语言。文档：默认 Scalar，其他查看器通过 `/docs` 上的链接打开。 |
| 对核心流程的影响 | 无。新中间件只观察请求。 |
| 对存量数据的影响 | 无。 |
| 外部依赖 | 运行时无。文档站点已构建并内嵌。Mermaid 在构建时打包。 |
| 兼容性 | 兼容。API 不变，标签和描述只是新增。看板继续使用旧指标。 |
| 冲突 | 网关上的 `/` 是 Web 应用，因此接口入口页只在 Go 端口上。通过网关访问文档请使用 `/docs`。 |
| 可测试性 | Go：文档开启和关闭时的路由、OpenAPI 漂移、规范检查、指标中间件标签（路由模式、`unmatched`、状态码）、导出命令。promtool：现有规则。Web：构建产物包含 `help.html`；在 1440、768 和 390 px 下用浏览器检查三种语言的帮助页面、复制按钮，以及从应用和控制台进入的链接；通过 Vite 代理打开 Scalar。 |
| 验收追溯 | 「范围」中每一项都对应上面的测试。没有 Figma 设计，以下布局即为约定。 |
| 响应式交付 | 帮助页面在 1200 px 及以上：左侧固定目录，内容最宽 760 px。768–1199 px：目录折叠为顶部菜单。768 px 以下：单栏，代码块横向滚动，表格变为卡片。 |
| 精度 | 指标名、标签和分桶如上所列。文档路径严格为 `/docs`、`/docs/*`、`/openapi.json` 和 `/openapi.yaml`。 |
