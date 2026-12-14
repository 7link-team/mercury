import * as s from "./samples";
import { a, b, c, type HelpContent } from "./types";

const content: HelpContent = {
  locale: "zh-CN",
  ui: {
    title: "帮助中心",
    tagline: "介绍如何运行 7link 客服、如何把你的平台接入，以及如何在各个客户端中使用。",
    brand: "7link 客服",
    language: "语言",
    contents: "目录",
    openApp: "打开客服应用",
    console: "运营控制台",
    apiReference: "API 参考",
    skip: "跳到正文",
    copy: "复制",
    copied: "已复制",
    copyFailed: "复制失败，请手动选择文本",
    copyLabel: "复制 {lang} 代码",
    note: "说明",
    warning: "警告",
    backToTop: "返回顶部",
    onThisPage: "本页内容",
    previous: "上一篇",
    next: "下一篇",
    releaseLabel: "版本 {version}：发布说明",
    releasePublished: "版本 {version}，发布于 {date}（UTC）。",
    releaseFilesElsewhere: "版本 {version}。下载文件见发布页面。",
    releaseDevelopment: "这是开发构建（{version}）。已发布的版本及其下载文件见全部版本。",
    releaseNotes: "发布说明",
    releaseAll: "全部版本",
    releaseImage: "服务端镜像",
    releaseFile: "文件",
    releaseSize: "大小",
    releaseChecksums: "请用同一版本的 SHA256SUMS 校验每个下载文件。",
  },
  groups: [
    {
      id: "get-started",
      title: "入门",
      articles: [
        {
          id: "introduction",
          title: "简介",
          intro: [
            { type: "p", text: "7link 客服（Mercury）是面向电商平台和 SaaS 应用的多租户客服服务。它提供带坐席队列的在线聊天、带 SLA 跟踪的工单、知识库、邮件会话、移动端通知以及可选的语音通话。Go 服务以多个副本运行，后端依赖 MySQL 和 Redis。" },
            { type: "p", text: "菜单按使用顺序排列：入门、部署、业务后端接入、客户端 SDK 与应用、日常使用、运维与安全，最后是配置项和断言的参考。" },
          ],
          sections: [
            {
              id: "roles",
              title: "角色",
              blocks: [
                { type: "table", head: ["角色", "是谁", "在哪里工作"], rows: [
                  ["访客", "未登录的人", ["客服应用（", c("/"), "），前提是组织允许匿名聊天"]],
                  ["已登录用户", "你的平台的用户，由你的后端引导到客服", "客服应用、Web SDK，或 Android 和 iOS SDK"],
                  ["商家成员", "多店铺平台中，代表店铺联系平台的店铺成员", "客服应用，或商家工作台中的“联系平台客服”"],
                  ["坐席", "组织中负责答复会话的员工", "坐席工作台（Web 或桌面版）"],
                  ["组织管理员", "组织的管理员", "工作台（员工、队列、班次、并发容量）以及本组织的运营控制台"],
                  ["平台运营人员", "运营方组织的管理员", "覆盖所有组织的运营控制台、平台总览和运行时设置"],
                ] },
              ],
            },
            {
              id: "tenants",
              title: "组织（租户）",
              blocks: [
                { type: "p", text: "每个会话、坐席、队列和设置都属于一个组织，也称为租户，以简短的 ID 区分，例如 shop-7。组织构成一棵层级不限的树：平台、商家、代理、物业管理处，或你命名的任何类型。" },
                { type: "p", text: "单一组织的企业只需要一个组织。以电商平台为例，通常这样划分：" },
                { type: "list", items: [
                  [b("平台组织"), "：由平台自己的团队值守。用户和商家在这里咨询平台。"],
                  [b("店铺组织"), "：每个商家一个。向店铺咨询的用户在这里与店铺自己的坐席沟通。"],
                ] },
                { type: "p", text: "你的后端签发的断言第一次提到某个组织时，该组织会自动创建。上级组织可以看到其直接下级的统计数据，但永远看不到它们的会话；停用上级组织会停止其下的全部组织。" },
              ],
            },
          ],
        },
        {
          id: "how-it-works",
          title: "工作原理",
          intro: [
            { type: "p", text: "参与的有三方：使用客户端的人（访客、用户或坐席）、你的业务后端，以及 IM 服务端。你的后端从不与 IM 共享密码或密钥：它用自己的私钥签发一个短时断言，IM 用你的公钥校验。" },
          ],
          sections: [
            {
              id: "flow-customer",
              title: "用户寻求帮助",
              blocks: [
                { type: "flow", label: "用户流程", steps: [
                  { title: "登录", detail: "用户登录你的平台" },
                  { title: "你的后端", detail: "签发断言并提交给 IM" },
                  { title: "IM", detail: "按需创建组织、队列和人员；返回会话和一次性交接码" },
                  { title: "客户端", detail: "用 #handoff=<code> 打开客服页面，或把会话交给 SDK" },
                  { title: "队列", detail: "会话排队等待；机器人回复排队位置和预计等待时间" },
                  { title: "坐席", detail: "在工作台中接起并实时回复" },
                ] },
              ],
            },
            {
              id: "flow-agent",
              title: "坐席开始工作",
              blocks: [
                { type: "flow", label: "坐席流程", steps: [
                  { title: "登录", detail: "通过你的平台登录（无需 IM 密码），或使用 IM 账号" },
                  { title: "工作台", detail: "开始接待" },
                  { title: "分配", detail: "最早等待的会话分配给仍有剩余并发容量的在线坐席" },
                  { title: "会话", detail: "回复、发送附件、通话、转接、创建工单" },
                  { title: "结束", detail: "统计数据显示在控制台中" },
                ] },
              ],
            },
            {
              id: "clients-matrix",
              title: "各端一览",
              blocks: [
                { type: "table", head: ["客户端", "谁用", "怎么接入", "离线提醒"], rows: [
                  ["客服页面（Web、H5）", "访客、用户、商家、坐席", ["打开服务地址；你的平台用 ", c("#handoff=<code>"), " 打开"], "—"],
                  ["Web SDK", "用户、商家", ["在你自己的界面中使用 ", c("@sevenlink/support-sdk"), "（TypeScript）"], "—"],
                  ["Android SDK", "用户、商家、坐席", "Kotlin 库（AAR）", "FCM"],
                  ["iOS SDK", "用户、商家、坐席", ["Swift Package ", c("SevenLinkSupport")], "APNs、PushKit 来电"],
                  ["桌面版", "坐席", "封装 Web 工作台的 Electron 应用（Windows、macOS、Linux）", "—"],
                  ["你的后端", "—", "REST + 签名断言", "—"],
                ] },
              ],
            },
          ],
        },
        {
          id: "quick-start",
          title: "快速开始",
          intro: [
            { type: "p", text: "大约十分钟即可在自己的电脑上试用本服务。需要 Go 1.26、Node.js 22 和一个空的 MySQL 8.4 数据库；Redis 为可选。" },
          ],
          sections: [
            {
              id: "quick-run",
              title: "运行",
              blocks: [
                { type: "code", sample: s.quickStart },
                { type: "p", text: "服务端启动时会创建数据表，并在日志中打印一次性初始化码。" },
              ],
            },
            {
              id: "quick-first-chat",
              title: "第一个会话",
              blocks: [
                { type: "steps", items: [
                  ["在 Vite 打印的 Web 地址上打开 ", c("/console"), "，输入初始化码、你的组织和第一位管理员。"],
                  "在一个窗口中打开客服应用，以该管理员身份登录，选择“开始接待”。",
                  ["如果接入了平台，请在控制台的队列设置中开启“匿名访客”；未接入平台时任何人都可以聊天。"],
                  ["在隐私窗口中打开 ", c("/?tenant=<你的组织 ID>"), "，以访客身份进入并发起会话。会话会出现在工作台中。"],
                ] },
                { type: "p", text: ["下一步：生产环境请参阅 ", a("启动服务端", "#server-start"), "，接入平台请参阅 ", a("接入原理", "#integration-principle"), "。"] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "deployment",
      title: "部署",
      articles: [
        {
          id: "server-start",
          title: "启动服务端",
          sections: [
            {
              id: "release-downloads",
              title: "当前版本与下载",
              blocks: [{ type: "release" }],
            },
            {
              id: "start-images",
              title: "预构建镜像",
              blocks: [
                { type: "p", text: [c("ghcr.io/7link-team/mercury-server"), " 包含 API、WebSocket、数据库迁移、后台任务和内嵌 Web 页面。该公开镜像支持 Linux amd64 和 arm64。请使用 ", a("GitHub Releases", "https://github.com/7link-team/mercury/releases"), " 列出的具体版本标签。"] },
                { type: "p", text: ["从同一版本解压 ", c("mercury-compose.tar.gz"), "，创建 ", c("deploy/im.env"), " 并填入外部 MySQL 和 Redis 的连接配置。Compose 使用 ", c("nginx:1.28-alpine"), " 向 ", c("im-a"), " 和 ", c("im-b"), " 两个副本转发流量，副本共享 MySQL 和 Redis。本地快速体验用一个服务端即可。"] },
                { type: "code", sample: s.composeStart },
              ],
            },
            {
              id: "start-binary",
              title: "从源码运行",
              blocks: [
                { type: "code", sample: s.runLocally },
                { type: "p", text: ["本地开发时，可在启动 Go 服务后进入 ", c("web"), " 运行 ", c("npm run dev"), "。服务端设置 ", c("IM_WEB=off"), " 可关闭内嵌页面。"] },
              ],
            },
            {
              id: "admin-bootstrap",
              title: "首位管理员",
              blocks: [
                { type: "p", text: "接入平台时，管理员来自平台：发送 role 为 admin 的员工断言即可。不接平台时：" },
                { type: "steps", items: [
                  ["打开 ", c("/console"), "。在还没有管理员时，它会提供一次性初始化表单。"],
                  "输入服务器日志中的初始化码（每个副本打印的初始化码相同）、组织名称和 ID，以及管理员的用户名和密码。",
                  "该组织成为运营方组织。管理员创建后，初始化码即失效。",
                ] },
                { type: "p", text: ["脚本化安装时，将 ", c("IM_BOOTSTRAP_PASSWORD"), " 设为至少 12 字节，并执行："] },
                { type: "code", sample: s.bootstrapAdmin },
              ],
            },
            {
              id: "start-health",
              title: "检查运行状态",
              blocks: [
                { type: "list", items: [
                  [c("/livez"), "：进程正在运行。"],
                  [c("/readyz"), "：MySQL 可以响应，否则返回 503。负载均衡器应使用这个接口。"],
                  [c("/docs"), "：API 参考（可用 ", c("IM_API_DOCS=off"), " 关闭）。"],
                ] },
              ],
            },
          ],
        },
        {
          id: "server-deploy",
          title: "部署与升级",
          sections: [
            {
              id: "deploy-layout",
              title: "生产部署结构",
              blocks: [
                { type: "code", sample: s.productionLayout("zh-CN") },
                { type: "list", items: [
                  ["在入口处终止 HTTPS，并在同一源上转发 ", c("/v1"), " 和 ", c("/connection"), "，为 WebSocket 保留 ", c("Host"), " 和 ", c("Origin"), "。"],
                  ["把入口和网关的地址段加入 ", c("IM_TRUSTED_PROXY_CIDRS"), "。"],
                  "同一环境的所有副本使用相同的 Redis 前缀，不同环境使用不同的前缀。",
                  ["网关会发送安全响应头（内容安全策略、禁止嵌入框架、禁止 MIME 嗅探）并隐藏版本号。容器以只读方式运行，不带额外权限。"],
                ] },
              ],
            },
            {
              id: "deploy-database",
              title: "数据库账号与 TLS",
              blocks: [
                { type: "list", items: [
                  ["服务账号（", c("IM_MYSQL_DSN"), "）只授予数据读写权限，把可以修改数据表的账号放在 ", c("IM_MIGRATE_DSN"), " 中。迁移仍会在启动时自动执行。"],
                  ["使用私有 CA 的 RDS 时，设置 ", c("IM_MYSQL_TLS_CA_FILE"), "，并使用证书中的主机名。使用 compose 时，加上 ", c("-f deploy/compose.rds-tls.yml"), "，并在宿主机上设置 ", c("IM_RDS_CA_FILE"), "。"],
                ] },
              ],
            },
            {
              id: "deploy-upgrade",
              title: "升级",
              blocks: [
                { type: "steps", items: [
                  "备份 MySQL。",
                  ["设置新的镜像版本并运行 ", c("docker compose -f deploy/compose.yml up --no-build -d --wait"), "。各副本在数据库锁下轮流执行迁移。"],
                  "回滚时，请先恢复备份，再启动旧版本。",
                ] },
                { type: "code", sample: s.migrate },
                { type: "note", tone: "warning", text: ["数据保留默认开启：已关闭的会话在 24 个月后删除，访客 IP 地址在 90 天后清除。如需全部保留，请设置 ", c("IM_ARCHIVE_RETENTION_MONTHS=0"), "。"] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "integration",
      title: "业务后端接入",
      articles: [
        {
          id: "integration-principle",
          title: "接入原理",
          intro: [
            { type: "p", text: "你的后端为其用户担保身份，方式与单点登录（OpenID Connect）相同：用私钥签发一个短时断言，IM 用你的后端发布的公钥校验。不共享任何密钥，也不需要为店铺、队列或员工逐个配置。" },
          ],
          sections: [
            {
              id: "spring-prerequisites",
              title: "准备",
              blocks: [
                { type: "list", items: [
                  "一对 RSA 密钥（2048 位或以上），或 EC P-256、Ed25519 密钥，保存在密钥管理系统中。只有你的后端持有私钥。",
                  ["后端提供一个公开的 HTTPS 地址，以 JWKS 格式发布公钥；在每个 IM 副本上把 ", c("IM_PLATFORM_JWKS_URL"), " 设为这个地址。IM 端只需要这一项配置。"],
                  "组织 ID：文本形式的雪花 ID 可以直接用。店铺、代理和队列都不需要预先登记。",
                ] },
                { type: "code", sample: s.platformEnv, caption: "IM" },
              ],
            },
            {
              id: "integration-calls",
              title: "后端发起的调用",
              blocks: [
                { type: "table", head: ["时机", "调用", "结果"], rows: [
                  ["用户或商家打开客服", ["携带 ", c("requester"), " 断言调用 ", c("POST /v1/platform/sessions")], "一小时有效的会话和一次性交接码"],
                  ["员工打开工作台", ["携带 ", c("staff"), " 断言调用 ", c("POST /v1/platform/sessions")], "八小时有效的会话和一次性交接码"],
                  ["有人退出登录或失去访问权限", ["携带 ", c("revoke"), " 断言调用 ", c("POST /v1/platform/revocations")], "其会话和连接被结束"],
                  ["组织关闭或重新开放", ["携带 ", c("tenant"), " 断言调用 ", c("POST /v1/platform/tenant-states")], "其下全部内容停止或恢复；数据保留"],
                  ["发生了需要告知某人的事情", ["携带 ", c("notify"), " 断言调用 ", c("POST /v1/platform/notifications")], "推送到此人的每台设备、应用内收件箱、短信、邮件或 WhatsApp，可依次降级"],
                ] },
              ],
            },
            {
              id: "operator",
              title: "运营方组织",
              blocks: [
                { type: "p", text: ["断言中第一个以 ", c("type"), " ", c("platform"), " 声明的顶级组织成为运营方组织；其管理员可以在控制台中看到所有组织。只有一个组织拥有该角色。如需显式指定，请把 ", c("IM_OPERATOR_TENANT"), " 设为该组织的 ID。"] },
              ],
            },
          ],
        },
        {
          id: "spring-boot",
          title: "Spring Boot 示例",
          intro: [
            { type: "p", text: ["完整的 Spring Boot 3（Java 17+）接入示例。完整接口约定见 ", a("API 参考", "/docs"), "。"] },
          ],
          sections: [
            {
              id: "spring-config",
              title: "配置与密钥",
              blocks: [
                { type: "p", text: ["下面的依赖带来 Nimbus JOSE + JWT，Spring Security 的 OAuth2 也用它。", c("SupportKeys"), " 加载私钥并发布公钥。"] },
                { type: "code", sample: s.pomDependency, caption: "pom.xml" },
                { type: "code", sample: s.applicationYml, caption: "application.yml" },
                { type: "code", sample: s.supportProperties },
                { type: "code", sample: s.supportKeys },
              ],
            },
            {
              id: "spring-client",
              title: "断言客户端",
              blocks: [
                { type: "code", sample: s.supportModels },
                { type: "code", sample: s.supportClient },
              ],
            },
            {
              id: "spring-endpoint",
              title: "会话接口",
              blocks: [
                { type: "steps", items: [
                  "用 Spring Security 认证当前用户。",
                  "确定组织：店铺，或平台本身，并带上它的上级链。",
                  ["商家成员向平台咨询时，先检查其代表该店铺的权限，再把店铺放在 ", c("org"), " 中发送。"],
                  ["店铺员工发送员工断言，带名称、", c("role"), "、", c("position"), " 和 ", c("queues"), "。"],
                  "把一次性交接码和客服地址返回给浏览器；会话令牌保留在服务端，或交给 SDK。",
                ] },
                { type: "code", sample: s.supportController },
              ],
            },
            {
              id: "spring-logout",
              title: "退出时撤销",
              blocks: [
                { type: "code", sample: s.logoutHandler },
              ],
            },
            {
              id: "spring-curl",
              title: "curl 示例",
              blocks: [
                { type: "code", sample: s.curlOpen },
                { type: "code", sample: s.sessionResponse, caption: "响应" },
              ],
            },
          ],
        },
        {
          id: "open-support",
          title: "打开客服与退出登录",
          sections: [
            {
              id: "spring-client-side",
              title: "打开客服页面",
              blocks: [
                { type: "p", text: ["会话响应中带有 ", c("handoff.code"), "。用 ", c("#handoff=<code>"), " 打开客服页面：该码只能使用一次，且须在一分钟内使用，页面会用它换取自己的会话。员工用同样的方式打开工作台，管理员则打开 ", c("/console#handoff=<code>"), "。"] },
                { type: "code", sample: s.frontendOpen },
                { type: "note", tone: "warning", text: "不要把会话令牌放进链接。链接中的令牌可能被从浏览器历史中再次使用，或被发给他人，使其进入错误的会话。" },
              ],
            },
            {
              id: "open-sdk",
              title: "或使用 SDK",
              blocks: [
                { type: "p", text: ["应用和你自己的 Web 界面则把会话令牌交给 SDK；见 ", a("Web SDK", "#web-sdk"), "、", a("Android", "#android"), " 和 ", a("iOS", "#ios"), "。在一小时到期之前，客户端应向你的后端请求新的会话。"] },
              ],
            },
            {
              id: "revoke",
              title: "退出登录与吊销",
              blocks: [
                { type: "p", text: "当用户退出登录、被停用，或成员失去店铺访问权限时，使用相同的 subject 和店铺提交 revoke 断言。它会结束该身份的所有会话，并在所有副本上断开其连接。该调用是幂等的。" },
              ],
            },
          ],
        },
        {
          id: "orgs-queues-context",
          title: "组织、队列与上下文",
          sections: [
            {
              id: "who-talks",
              title: "谁与谁沟通",
              blocks: [
                { type: "table", head: ["请求方", "断言中的组织", "声明"], rows: [
                  ["用户咨询店铺", "该店铺", [c("kind"), " 为 customer，", c("sub"), " = 用户的账号 ID"]],
                  ["用户咨询平台", "平台", [c("kind"), " 为 customer，可选 ", c("queue")]],
                  ["商家成员咨询平台", "平台", [c("sub"), " = 成员 ID，", c("org"), " = 店铺，需先确认该成员有权代表该店铺"]],
                  ["商家坐席咨询平台", "—", "工作台中的“联系平台客服”；无需后端调用"],
                ] },
                { type: "p", text: "只要组织、subject 和店铺相同，身份就保持不变，因此会话历史也保持不变。" },
              ],
            },
            {
              id: "queue-routing",
              title: "队列",
              blocks: [
                { type: "list", items: [
                  [c("queue"), " 指定一个队列，例如“售后”；首次使用时自动创建，该会话之后用它创建新会话。"],
                  ["员工断言中的 ", c("queues"), " 设置此人的队列成员关系；命名队列仅允许成员领取和接收转接。"],
                  "如果用户咨询和商家咨询由不同人员处理，请为它们分别设置队列。",
                ] },
              ],
            },
            {
              id: "item-context",
              title: "已验证属性与商品上下文",
              blocks: [
                { type: "list", items: [
                  [c("name"), " 告诉坐席请求方是谁；", c("attributes"), " 携带最多 12 条已验证信息，例如会员等级（标签最多 32 个字符，值最多 200 个字符）。坐席会将其视为已验证信息。"],
                  ["所咨询的商品来自客服链接：", c("?item_type=&item_id=&item_title=&item_url=&item_price="), "。它由客户端上报，因此坐席看到的是未验证信息。"],
                  ["商品规格（SKU）用会话上下文或 SDK ", c("pageContext({ item })"), " 中的 ", c("item.variant_id"), "（最多 128 个字符）表示，", c("item.variant"), " 是给人看的描述，例如“颜色: 红 / 尺码: L”（最多 120 个字符）。坐席同样看到未验证信息。"],
                ] },
                { type: "code", sample: s.itemLink },
              ],
            },
            {
              id: "product-cards",
              title: "商品卡片",
              blocks: [
                { type: "p", text: "顾客从商品页打开客服时，会继续其未结束的会话，或新建一个以商品命名的会话，输入框上方的“正在咨询”栏会显示商品和已选的规格。顾客选择“发送商品”之前不会发送任何内容。每次访问都会再次显示该栏，直到会话的最后一张卡片就是该商品和规格，或顾客对其选择“不用了”。发送后，双方都会看到带图片、标题、价格、规格和商品链接的卡片。" },
                { type: "list", items: [
                  ["在客服链接中加上 ", c("item_image"), "（https）和最多四个 ", c("item_field=名称:值"), "。卡片需要 ", c("item_title"), "；只有 ", c("item_type=product"), "（或不填类型）会作为卡片询问。"],
                  "标题最多 120 个字符，价格最多 32 个，规格名称最多 32 个、值最多 120 个。图片和链接必须是 https。",
                  "卡片由顾客的浏览器提供，坐席会看到“顾客提供，未经核实”。价格和库存请以你自己的系统为准。",
                  "服务端从不下载图片或页面：浏览器直接从你的 CDN 加载图片，且不发送来源页（Referer）。网关为此允许 https 图片。",
                ] },
                { type: "code", sample: s.cardLink },
                { type: "p", text: ["在自建界面或应用中，调用 ", c("sendCard"), "（Web SDK）、", c("sendCard"), "（Android）或 ", c("sendCard(conversationId:card:requestKey:)"), "（iOS）。"] },
                { type: "code", sample: s.sendCard },
              ],
            },
            {
              id: "quick-replies-sync",
              title: "从商品库同步快捷回复",
              blocks: [
                { type: "p", text: "坐席可以把快捷回复插入消息。组织管理员维护共享回复，每位坐席也可以保存个人回复。你的后端还可以按自己的键，让共享回复与商品库或常见问题保持一致。" },
                { type: "list", items: [
                  ["打开管理员员工会话（", c("act"), " staff，", c("role"), " admin），用它的令牌调用 ", c("PUT /v1/quick-replies/external"), "。每次最多 100 条，全部成功或全部不写入；每个组织每分钟 60 次。"],
                  ["每条包含 ", c("external_key"), "、", c("title"), "（最多 80 个字符）、zh-CN、en-US、ms-MY 的 ", c("texts"), "（每种最多 2,000 个字符，至少一种），以及可选的 ", c("shortcut"), "。"],
                  ["适用范围：", c("item_id"), "（可再加 ", c("variant_id"), "）、", c("queue"), "（队列名称，不存在时创建）或 ", c("queue_id"), "；都不填则适用于整个组织。最多只能给一种。"],
                  ["同一个键会原地更新回复并保留使用次数；再次发送相同内容时结果为 ", c("unchanged"), "。快捷指令已被其他共享回复占用时返回 409。"],
                  ["删除用 ", c("POST /v1/quick-replies/external/deletions"), "，最多 100 个 ", c("external_keys"), "；未知的键会被忽略，所以可以放心重试。"],
                  ["文本可以包含 ", c("{customer_name}"), "、", c("{agent_name}"), "、", c("{product_title}"), " 和 ", c("{organization_name}"), "。坐席的客户端在插入回复时替换它们；其他花括号会被拒绝。"],
                ] },
                { type: "p", text: "坐席打开会话时，先列出客户所选规格的回复，然后是该商品、该队列，最后是整个组织的回复。同一级别内，个人回复排在共享回复之前，再按使用次数从多到少、按标题排序。某个规格的回复不会出现在同一商品的其他规格上。" },
                { type: "code", sample: s.quickReplySync },
              ],
            },
          ],
        },
        {
          id: "product-catalog",
          title: "商品目录",
          intro: [
            { type: "p", text: "坐席实时搜索你的商品，并发送由 IM 根据你的数据生成的商品卡片，包括顾客咨询的规格。IM 不保存商品目录的副本：它用自己的密钥签名，调用你后端的两个只读接口。" },
          ],
          sections: [
            {
              id: "catalog-setup",
              title: "开启",
              blocks: [
                { type: "steps", items: [
                  ["在你的后端提供下面两个接口，只接受 IM 签名的请求。"],
                  ["在每个 IM 副本上把 ", c("IM_PLATFORM_CATALOG_URL"), " 设为它们的基础地址，并配置 ", c("IM_SETTINGS_KEY"), "，然后重启。"],
                  ["客户端会在 ", c("GET /v1/capabilities"), " 中看到 ", c("catalog"), " 为 true。未设置地址时该功能关闭，目录接口返回 404。"],
                ] },
                { type: "code", sample: s.catalogEnv, caption: "IM" },
              ],
            },
            {
              id: "catalog-auth",
              title: "验证 IM 的调用",
              blocks: [
                { type: "p", text: ["每次调用都带有 ", c("Authorization: Bearer <JWT>"), "，由 IM 的 Ed25519 密钥签名（", c("alg"), " 为 EdDSA）。IM 在首次需要时生成密钥，并在 ", c("GET /v1/platform/jwks.json"), " 公开公钥（无需登录，可缓存 5 分钟）。", c("Accept-Language"), " 传递会话或用户的语言。"] },
                { type: "table", head: ["声明", "值"], rows: [
                  [[c("iss")], [c("7link-im")]],
                  [[c("aud")], [c("IM_PLATFORM_CATALOG_URL"), " 的源，例如 ", c("https://platform.example.com")]],
                  [[c("iat"), "、", c("exp")], "签发时间和过期时间，相差 60 秒"],
                  [[c("jti")], "每次调用唯一"],
                  [[c("tenant")], "你在断言中使用的组织 ID；只返回该组织的商品"],
                  [[c("sub")], "坐席或请求方在 IM 中的 actor ID"],
                  [[c("role")], [c("agent"), " 或 ", c("requester")]],
                ] },
                { type: "code", sample: s.catalogToken },
              ],
            },
            {
              id: "catalog-contract",
              title: "IM 调用的接口",
              blocks: [
                { type: "table", head: ["调用", "响应"], rows: [
                  [[c("GET {base}/products?q=&cursor=&limit=")], [c("{items: [product], next_cursor}"), "；", c("limit"), " 为 1 到 50，", c("next_cursor"), " 最多 512 个可打印字符，最后一页不返回。仅坐席调用。"]],
                  [[c("GET {base}/products/{id}")], ["返回一个商品，不存在时返回 404。坐席调用，请求方只能查询自己会话中的商品。"]],
                ] },
                { type: "table", head: ["字段", "规则"], rows: [
                  [[c("id")], "必填，最多 128 个字符"],
                  [[c("title")], "必填，最多 120 个字符"],
                  [[c("price")], "可选的展示文本，最多 32 个字符，例如 RM 59.00"],
                  [[c("image"), "、", c("url")], "可选，只能是 https，不能带用户名或密码"],
                  [[c("options")], ["最多 3 个 ", c("{name, values}"), "：名称最多 32 个字符，1 到 100 个互不相同的值，每个最多 120 个字符"]],
                  [[c("variants")], ["最多 100 个 ", c("{id, title?, options, price?, image?, url?, available}"), "：", c("options"), " 为每个选项指定一个已列出的值；", c("available"), " 为 false 表示缺货"]],
                ] },
                { type: "list", items: [
                  "文本不能包含控制字符或文字方向字符。不符合规则的规格或搜索结果会被 IM 丢弃；全部规格都无效的商品，或不符合规则的单个商品查询，按失败处理。",
                  ["IM 最多等待 3 秒，最多读取 1 MiB，只跟随同源的重定向。失败时向客户端返回 503 ", c("catalog_unavailable"), " 并记录日志；你返回的 404 会原样返回 404。"],
                  "IM 按组织和语言把单个商品缓存最多 30 秒，因此不要按用户返回不同的商品内容。",
                ] },
                { type: "code", sample: s.catalogProduct },
              ],
            },
            {
              id: "catalog-cards",
              title: "带规格的卡片",
              blocks: [
                { type: "list", items: [
                  ["会话的负责坐席调用 ", c("POST /v1/conversations/{id}/catalog-cards"), "，传入 ", c("product_id"), " 和 ", c("variant_id"), "。IM 获取商品并生成卡片：标题、规格的选项值作为字段，规格的价格、图片和链接优先于商品的。卡片带有 ", c("source"), " catalog，客户端显示为已核实。"],
                  ["有规格的商品必须指定规格：未指定时返回 400 ", c("variant_required"), "；商品中不存在的规格返回 400 ", c("unknown_variant"), "。不可购买的规格也可以发送，卡片显示为缺货。"],
                  ["顾客发送的卡片仍由客户端提供，属于未经核实。商品页给出完整规格时，客户端带上 ", c("variant_id"), " 发送；否则先调用 ", c("GET /v1/catalog/products/{id}?conversation_id="), "，请顾客选择后再发送。配置了商品目录时，IM 会核对该规格是否存在。"],
                ] },
                { type: "code", sample: s.catalogSdk },
              ],
            },
            {
              id: "catalog-spring",
              title: "Spring Boot 示例",
              blocks: [
                { type: "p", text: ["资源服务器验证 IM 的令牌；控制器按调用方的语言从你自己的商品服务返回数据。", c("SupportProperties"), " 是会话示例中的配置。"] },
                { type: "code", sample: s.catalogDependency, caption: "pom.xml" },
                { type: "code", sample: s.catalogSecurity },
                { type: "code", sample: s.catalogController },
              ],
            },
          ],
        },
        {
          id: "channels",
          title: "邮件、推送与通话",
          sections: [
            {
              id: "channels-email",
              title: "邮件",
              blocks: [
                { type: "p", text: ["将 ", c("IM_MAIL_CONFIG"), " 设置为 JSON 邮箱数组文件的路径。每个邮箱包含 ", c("id"), "、", c("tenant"), "、可选的 ", c("queue_id"), " 以及至少 32 字节的 ", c("token"), "。"] },
                { type: "list", items: [
                  ["收信：受信任的邮件网关携带 ", c("X-IM-Mail-Token"), " 请求头，将邮件投递到 ", c("/v1/mail/inbound/{mailbox}"), "。"],
                  ["发信：邮箱的 ", c("outbound"), " 对象（", c("url"), "、", c("token"), "、", c("message_id_domain"), "）将坐席回复发送到网关。"],
                ] },
                { type: "code", sample: s.mailConfig },
              ],
            },
            {
              id: "channels-push",
              title: "移动端通知",
              blocks: [
                { type: "p", text: [c("IM_PUSH_CONFIG"), " 是一个 JSON 文件的路径，文件中是每个应用的推送凭据：", c("apps"), " 把应用 ID（小写字母、数字、", c("_"), " 和 ", c("-"), "）对应到它的 ", c("apns"), " 和 ", c("fcm"), " 设置，可以配置 1 到 32 个应用。APNs 使用 ", c("key_file"), "、", c("key_id"), "、", c("team_id"), "、", c("topic"), " 和 ", c("sandbox"), "；如需后台来电，请开启 ", c("pushkit"), "。FCM 使用 ", c("credentials_file"), " 和 ", c("project_id"), "。"] },
                { type: "code", sample: s.pushConfig },
                { type: "note", tone: "note", text: ["以前的单应用文件（", c("apns"), " 和 ", c("fcm"), " 位于顶层）仍然有效，会成为应用 ", c("default"), "。同一个文件不能混用两种写法。短信、邮件和 WhatsApp 也在这个文件中配置：见", a("短信、邮件与 WhatsApp", "#channels-messaging"), "。运营方也可以在控制台配置推送应用，并上传密钥文件：见", a("集成配置", "#console-integrations"), "。"] },
                { type: "p", text: ["设备属于已登录的这个人，每个组织各一份，而不属于注册它的会话。用 ", c("PUT /v1/devices/{installation_id}/{platform}"), "（", c("apns"), "、", c("pushkit"), " 或 ", c("fcm"), "）注册。除 ", c("token"), " 外，请求体还可以带可选的 ", c("app_id"), "（默认 ", c("default"), "；其他应用必须已在配置中）、", c("locale"), "（BCP 47，决定通知文字的语言）和 ", c("time_zone"), "（IANA 时区）。各 SDK 的 ", c("registerDevice"), " 目前只发送令牌，因此这些设备使用应用 ", c("default"), "。"] },
                { type: "code", sample: s.deviceRegistration },
                { type: "list", items: [
                  "注册有效期为 90 天，再次注册即可续期；会话过期后，这个人仍会收到提醒。",
                  "退出登录会删除该会话注册的设备。撤销或停用员工会删除此人的全部设备，APNs 或 FCM 报告无效的令牌也会被删除。",
                  "如果同一组织的另一个人已在同一应用中注册过这个令牌，令牌会转到新的所有者名下。",
                ] },
                { type: "p", text: ["客服提醒使用 IM 为每个组织和应用提供的两个类别：新消息用 ", c("im.message"), "，用户可以关闭；来电用 ", c("im.call"), "，已锁定。只有消息仍未读、来电仍在振铃时才会发送提醒。要发送你自己的通知，请看", a("业务通知", "#notifications"), "。"] },
              ],
            },
            {
              id: "channels-messaging",
              title: "短信、邮件与 WhatsApp",
              blocks: [
                { type: "p", text: ["你的后端发送的通知也可以通过短信、邮件和 WhatsApp 模板消息发出。运营方在运营控制台的", a("集成配置", "#console-integrations"), "中配置服务商，可以先测试，保存后无需重启即应用到所有副本。它们也可以（或改为）放在同一个 ", c("IM_PUSH_CONFIG"), " 文件中，与 ", c("apps"), " 并列，分别是可选的 ", c("sms"), "、", c("email"), " 和 ", c("whatsapp"), " 部分，字段见下文，与控制台相同；文件提供初始值，控制台的值覆盖对应项，“重置”恢复文件中的值。通知要求使用某个没有服务商的渠道时返回 503；某个部分配置无效时，服务端启动失败。"] },
                { type: "code", sample: s.messagingConfig },
                { type: "table", head: ["部分", "字段"], rows: [
                  [[c("sms.providers")], ["1–16 个命名的服务商。", c("type"), " 为 ", c("aliyun"), " 时需要 ", c("access_key_id"), "、", c("access_key_secret"), " 和 ", c("sign_name"), "（已审核的签名）；+86 的号码发送时不带国家代码。", c("type"), " 为 ", c("onewaysms"), " 时需要 ", c("username"), "、", c("password"), " 和 ", c("sender_id"), "，可选的 ", c("prefix"), " 会加在每条短信前面，例如马来西亚的 ", c("RM0.00 "), "。两者都可以另设 ", c("endpoint"), "，以及 32–256 个可打印字符的 ", c("callback_key"), "，它是下文该服务商自己回执地址的一部分。"]],
                  [[c("sms.routes")], ["1–256 条路由，把国际区号前缀（1–8 位数字）对应到服务商。最长匹配的前缀优先，", c("*"), " 接收其余号码；没有路由匹配的号码记为跳过，原因为 ", c("no_route"), "。新增国家或服务商只需修改配置。"]],
                  [[c("sms.callback_key")], ["可选，已弃用：v2.1.0 回执地址中所有服务商共用的密钥。没有自己 ", c("callback_key"), " 的服务商需要它。"]],
                  [[c("email")], ["HTTP 邮件网关的 ", c("url"), " 和 ", c("token"), "（至少 32 个字符），网关使用与 ", c("IM_MAIL_CONFIG"), " 外发相同的协议；另有发件地址 ", c("from"), "、", c("message_id_domain"), "、", c("public_url"), "（本服务的公网 https 地址，用于退订链接）和 ", c("callback_key"), "（至少 32 个字符）。它与客服邮箱相互独立。"]],
                  [[c("whatsapp")], ["WhatsApp Cloud API 的 ", c("phone_number_id"), " 和 ", c("access_token"), "、Meta 的 ", c("app_secret"), "（至少 32 个字符，用于校验回执签名），以及至少 16 个字符的 ", c("verify_token"), "；可选 ", c("api_version"), "（默认 ", c("v21.0"), "）。"]],
                ] },
                { type: "p", text: ["服务商回执把消息从 accepted 变为 delivered 或 rejected，失败时开始下一个降级步骤。请在各服务商处填写以下地址，主机为本服务的公网 https 地址。在控制台保存的短信服务商和邮件网关会在首次保存时生成密钥：从", a("集成配置", "#console-integrations"), "复制完整地址并粘贴到服务商处；“轮换密钥”会替换它，旧地址立即失效。"] },
                { type: "table", head: ["服务商", "填写位置", "回执地址"], rows: [
                  ["阿里云短信", "短信控制台 通用设置 → 回执消息：以 HTTP 批量推送接收 SmsReport", [c("POST /v1/notification-callbacks/sms/{provider}/{callback_key}")]],
                  ["OneWaySMS", ["账号的送达回执地址；OneWaySMS 会附加 ", c("mtid"), " 和 ", c("status")], [c("GET /v1/notification-callbacks/sms/{provider}/{callback_key}")]],
                  ["Meta（WhatsApp）", ["应用面板的 WhatsApp 配置：回调地址和 ", c("verify_token"), "；订阅 messages 字段"], [c("GET"), " 和 ", c("POST /v1/notification-callbacks/whatsapp")]],
                  ["邮件网关", ["提交 ", c("{events: [{message_id, event}]}"), "，event 为 ", c("delivered"), "、", c("bounced"), "、", c("complained"), " 或 ", c("failed"), "，每次最多 500 条"], [c("POST /v1/notification-callbacks/email/{email.callback_key}")]],
                ] },
                { type: "note", tone: "note", text: [c("{provider}"), " 是服务商在 ", c("sms.providers"), " 中的名称。回执只改变该服务商的消息，因此同一服务商的两个账号可以有相同的消息 ID。每种类型只接受自己的请求方法，其他情况返回 404。v2.1.0 的地址 ", c("POST /v1/notification-callbacks/aliyun/{sms.callback_key}"), " 和 ", c("GET /v1/notification-callbacks/onewaysms/{sms.callback_key}"), " 仍然可用但已弃用：它们在所有服务商的消息中匹配回执。"] },
                { type: "note", tone: "note", text: ["OneWaySMS 的状态 0 和 1 视为已送达，100 是中间状态并忽略，其余视为失败；请在正式账号上与 OneWaySMS 确认。邮件退信或被投诉时还会屏蔽该地址：见", a("屏蔽与退订", "#notify-suppressions"), "。"] },
              ],
            },
            {
              id: "channels-calls",
              title: "语音通话",
              blocks: [
                { type: "p", text: ["设置 ", c("IM_AGORA_APP_ID"), " 和 ", c("IM_AGORA_APP_CERTIFICATE"), " 即可为所有组织启用语音。需要多个服务商或版本时，改为设置 ", c("IM_RTC_CONFIG"), "，所有副本使用同一份文件。"] },
                { type: "code", sample: s.rtcConfig },
                { type: "p", text: "来电最多振铃 45 秒，通话最长可持续两小时，加入凭证最长有效两分钟。" },
              ],
            },
          ],
        },
        {
          id: "notifications",
          title: "业务通知",
          intro: [
            { type: "p", text: ["向用户提醒客服消息和来电的模块，也能发送你自己的通知（例如订单已发货）：通过 APNs 和 FCM 推送到用户手机、放进应用内收件箱，或以短信、邮件、WhatsApp 消息发出，并可从一个渠道依次降级到下一个。内容和接收人由你的后端决定，每次调用都和开会话一样用断言签名；IM 会记录每一次发送。请先配置渠道：见", a("邮件、推送与通话", "#channels"), "。"] },
          ],
          sections: [
            {
              id: "notify-categories",
              title: "登记类别",
              blocks: [
                { type: "p", text: ["每条通知都要指定一个类别，用户在通知设置里按类别开关。每个类别用 ", c("act"), " ", c("notify.category"), " 调用 ", c("POST /v1/platform/notification-categories"), " 登记一次；用同一个键再次提交即为修改。"] },
                { type: "table", head: ["字段", "规则"], rows: [
                  [[c("key")], ["小写字母、数字、", c("."), "、", c("_"), " 和 ", c("-"), "，以字母开头，最多 64 个字符。以 ", c("im."), " 开头的键归 IM 使用"]],
                  [[c("kind")], [c("transactional"), "（事务类）或 ", c("marketing"), "（营销类）。用户可以用一个开关关闭所有营销类别"]],
                  [[c("names"), "、", c("descriptions")], "按语言提供的文字，分别最多 60 和 200 个字符，显示在设置列表中"],
                  [[c("default_enabled")], "用户自己选择之前按此处理；省略时为 true"],
                  [[c("locked")], ["不能关闭；要求 ", c("default_enabled"), " 为 true"]],
                  [[c("app"), "、", c("position"), "、", c("disabled")], ["只用于一个应用（默认所有应用）、在列表中的顺序（−1000 到 1000），以及设为 ", c("true"), " 时停用该类别"]],
                  [[c("shared")], ["让所有组织都能使用该类别。只接受", a("运营方组织", "#operator"), "提交，其他组织会收到 403"]],
                ] },
                { type: "p", text: "对同一个键，用户看到的是最具体的版本：本组织的优先于共享的，本应用的优先于适用所有应用的。" },
              ],
            },
            {
              id: "notify-send",
              title: "发送通知",
              blocks: [
                { type: "p", text: ["用 ", c("act"), " ", c("notify"), " 调用 ", c("POST /v1/platform/notifications"), "，一次发给 1–100 人。声明 ", c("notification"), " 包含："] },
                { type: "list", items: [
                  [c("client_ref"), "：你自己的引用号，1–64 个可打印 ASCII 字符，用于保证幂等：再次发送会返回第一次的通知，", c("duplicate"), " 为 true，不会重复发送，所以超时后重试是安全的。"],
                  [c("category"), "（已登记且已启用）和 ", c("app"), "（推送配置中的应用，默认 ", c("default"), "）。"],
                  [c("targets"), "：客户写 ", c("{sub}"), "，代表店铺的人写 ", c("{sub, org}"), "，员工写 ", c("{sub, staff: true}"), "，ID 与会话断言中的相同。事务类类别还可以直接写 ", c("{phone}"), " 或 ", c("{email}"), "：见", a("联系方式与直接地址", "#notify-contacts"), "。"],
                  [c("content"), "：按语言提供的 ", c("title"), " 和 ", c("body"), "（最多 100 和 1000 个字符），或由应用自行翻译的 ", c("loc_key"), " 加 ", c("loc_args"), "；可选 ", c("link"), "、", c("data"), "（最多 20 个字符串）、", c("badge"), "、", c("sound"), " 和 https 的 ", c("image"), "。每台设备先按自己的语言取文字，其次按语种，最后用 en-US。"],
                  [c("ttl_seconds"), " 为 0–604800（默认 86400），", c("priority"), " 为 ", c("normal"), " 或 ", c("high"), "，另有可选的 ", c("collapse_key"), "。"],
                  [c("channels"), "（默认只有 ", c("push"), "）和最多三个 ", c("fallback"), " 渠道，取自 ", c("push"), "、", c("inbox"), "、", c("sms"), "、", c("email"), " 和 ", c("whatsapp"), "，每个只能出现一次：见", a("渠道与降级", "#notify-channels"), "。"],
                  [c("template"), " ", c("{key, vars}"), " 代替 ", c("content"), " 中的文字；短信和 WhatsApp 必须使用模板。", c("link"), "、", c("data"), " 等 ", c("content"), " 的其他附加项仍然有效。", c("locale"), " 是直接地址以及联系方式未设语言的人所用的语言：见", a("模板", "#notify-templates"), "。"],
                  [c("topic"), " 或 ", c("audience"), " 代替 ", c("targets"), "，以及用于延后发送的 ", c("send_at"), "：见", a("主题和广播发送", "#notify-broadcast"), "和", a("定时发送与取消", "#notify-schedule"), "。"],
                ] },
                { type: "code", sample: s.notifyClient },
                { type: "code", sample: s.notifyCurl },
                { type: "p", text: ["响应会立即告诉你结果：", c("queued"), " 是排队的投递数（每台设备或每个地址一次；收件箱条目直接算作已送达），", c("skipped"), " 是未进行的投递数（没有设备或地址、已关闭、已屏蔽或超过按地址限频），", c("unknown"), " 列出 IM 从未见过的接收人（不会发给他们），另有 ", c("duplicate"), "，以及 ", c("scheduled"), "：投递稍后才排队时为 true，此时各计数为 0。"] },
                { type: "code", sample: s.notifySent, caption: "响应" },
              ],
            },
            {
              id: "notify-channels",
              title: "渠道与降级",
              blocks: [
                { type: "p", text: [c("channels"), " 中的每个渠道都会同时发给每个接收人。", c("fallback"), " 渠道按人逐个尝试，条件是到目前为止没有任何投递被接受：此人没有设备或地址、在该渠道关闭了这个类别、地址已被屏蔽或超过限频、服务商拒绝了消息，或送达回执为失败。收件箱永远不算已触达。"] },
                { type: "table", head: ["渠道", "发往", "内容"], rows: [
                  [[c("push")], ["此人在通知的 ", c("app"), " 中注册的每台设备"], "文字或模板"],
                  [[c("inbox")], ["此人在应用内的收件箱：见", a("应用内收件箱", "#notify-inbox")], "文字或模板；没有收件箱模板时使用推送模板"],
                  [[c("sms"), "、", c("whatsapp")], "已知用户的联系手机号，或直接写的手机号", "只能用模板"],
                  [[c("email")], "已知用户的联系邮箱，或直接写的邮箱", "文字或模板；没有主题时用类别名称作主题"],
                ] },
                { type: "code", sample: s.notifyChannels },
                { type: "p", text: ["上例中，已知用户会收到推送和一条收件箱条目；如果推送没有送到任何设备，再依次尝试 WhatsApp、短信和邮件。直接写的手机号跳过推送和收件箱，直接走 WhatsApp，然后是短信。每条短信、邮件和 WhatsApp 消息都在发送前一刻渲染，所以期间修正过的模板会生效；重试规则与推送相同。"] },
              ],
            },
            {
              id: "notify-templates",
              title: "模板",
              blocks: [
                { type: "p", text: ["每个键、渠道和语言的文字用 ", c("act"), " ", c("notify.template"), " 调用 ", c("POST /v1/platform/notification-templates"), " 登记一次；用相同的键、渠道和语言再次提交即为替换。发送时在 ", c("template"), " 中写键名，并用 ", c("vars"), " 填入变量（最多 20 个，每个最多 200 个字符）。"] },
                { type: "table", head: ["字段", "规则"], rows: [
                  [[c("key"), "、", c("channel")], ["键的写法与类别键相同；渠道为 ", c("push"), "、", c("inbox"), "、", c("sms"), "、", c("email"), " 或 ", c("whatsapp")]],
                  [[c("locale")], ["BCP 47 标签，或 ", c("*"), "（默认）表示任意语言"]],
                  [[c("body"), "、", c("subject"), "、", c("html")], ["最多 10000 个字符的文字，可用 ", c("{{name}}"), " 占位符。", c("subject"), "（最多 200 个字符）是推送或收件箱的标题，邮件必填；", c("html"), " 只用于邮件。短信和 WhatsApp 只有 ", c("body")]],
                  [[c("variables")], ["最多 20 个名称；每个占位符都必须列出。在 ", c("html"), " 中，变量值会做 HTML 转义"]],
                  [[c("provider_refs")], ["按服务商名称对应到服务商自己已审核的模板：", c("sms.providers"), " 中的阿里云短信服务商对应它的模板编号（", c("SMS_…"), "），", c("whatsapp"), " 对应已审核的 WhatsApp 模板名称。变量按 ", c("variables"), " 的顺序传入。OneWaySMS 不需要：它发送渲染后的 ", c("body"), "。"]],
                  [[c("disabled"), "、", c("shared")], [c("true"), " 停用该模板；", c("shared"), " 让所有组织都能使用，只接受", a("运营方组织", "#operator"), "提交"]],
                ] },
                { type: "code", sample: s.notifyTemplates },
                { type: "p", text: ["发送时，如果组织自己有这个键的模板就用自己的，否则用共享的；然后依次匹配完整语言、语种、", c("*"), "、en-US，最后任取一个。短信或 WhatsApp 消息的模板没有为所选服务商登记 provider_refs 时以 ", c("template_unmapped"), " 拒绝，完全没有模板时以 ", c("template_missing"), " 拒绝；两者都会开始下一个降级步骤。WhatsApp 模板请按语言分别登记，因为 Meta 对每种语言单独审核。"] },
              ],
            },
            {
              id: "notify-contacts",
              title: "联系方式与直接地址",
              blocks: [
                { type: "p", text: ["IM 只从你的后端获得用户的手机号和邮箱。用 ", c("act"), " ", c("notify.contact"), " 调用 ", c("POST /v1/platform/notification-contacts"), " 设置：", c("contacts"), " 列出最多 100 个 ", c("{target, phone, email, locale}"), "，", c("target"), " 的写法与发送时相同。省略的字段保持不变，空字符串表示删除。手机号使用 E.164 格式（", c("+60123456789"), "；空格、短横线、点和括号会被去掉）。响应中的 ", c("unknown"), " 列出 IM 从未见过的接收人，他们的联系方式不会保存。"] },
                { type: "code", sample: s.notifyContacts },
                { type: "list", items: [
                  ["已知用户的短信和 WhatsApp 发到联系手机号，邮件发到联系邮箱，语言取联系方式中的 ", c("locale"), "，没有时取发送请求的 ", c("locale"), "。"],
                  ["接收人也可以直接写 ", c("{phone}"), " 或 ", c("{email}"), "，用于还没有账号的人，例如注册验证码。只有事务类类别接受直接地址（否则返回 400），语言取发送请求的 ", c("locale"), "，也没有偏好可查；屏蔽名单和按地址限频照样生效。"],
                  "撤销某人时，会连同设备一起删除他的联系方式和收件箱。联系方式的变更会记入审计，地址已脱敏。",
                ] },
              ],
            },
            {
              id: "notify-inbox",
              title: "应用内收件箱",
              blocks: [
                { type: "p", text: [c("channels"), " 中的 ", c("inbox"), " 会把通知保存到每个没有关闭该类别的已知用户的收件箱，即使错过了推送，应用也能显示。应用用此人的会话令牌读取；列出时按读者的 ", c("locale"), "（默认取 Accept-Language）渲染文字。条目保留 ", c("notify.inbox_days"), "（默认 90 天）。"] },
                { type: "table", head: ["接口", "作用"], rows: [
                  [[c("GET /v1/notification-inbox")], ["一个 ", c("app"), "（默认 ", c("default"), "）的条目，最新的在前，附 ", c("unread"), "（未读数）和 ", c("next"), " 游标；", c("unread=true"), " 只列未读；", c("limit"), " 最多 100"]],
                  [[c("POST /v1/notification-inbox/read")], [c("ids"), "（最多 100 个）或 ", c("all"), " 把条目标记为已读；响应说明改了几条"]],
                  [[c("DELETE /v1/notification-inbox/{id}")], "删除一条"],
                ] },
                { type: "code", sample: s.notificationInbox },
              ],
            },
            {
              id: "notify-suppressions",
              title: "屏蔽与退订",
              blocks: [
                { type: "p", text: ["被屏蔽的地址不会在该渠道收到你的组织发出的任何内容；投递记为跳过，原因为 ", c("suppressed"), "。用 ", c("act"), " ", c("notify.suppression"), " 调用 ", c("POST /v1/platform/notification-suppressions"), " 屏蔽或解除屏蔽一个地址：", c("suppression"), " 为 ", c("{channel, address, reason, remove}"), "，", c("channel"), " 为 ", c("sms"), "、", c("email"), " 或 ", c("whatsapp"), "。"] },
                { type: "table", head: ["原因", "来源", "屏蔽范围"], rows: [
                  [[c("manual")], "你的后端（默认）", "所有类别"],
                  [[c("bounced"), "、", c("complained")], "邮件网关回执，或你的后端", "所有类别"],
                  [[c("unsubscribed")], "你的后端", ["只针对营销类别；之后的 ", c("bounced"), "、", c("complained"), " 或 ", c("manual"), " 会取代它"]],
                ] },
                { type: "p", text: ["发给已知用户的营销邮件带有签名的一键退订链接（", c("List-Unsubscribe"), "，RFC 8058），指向邮件配置 ", c("public_url"), " 下的 ", c("/v1/notification-unsubscribe"), "。打开链接会显示读者语言的确认页面；确认后只关闭该类别的邮件，效果与用户在应用中自己关闭相同。链接用由邮件网关令牌派生的密钥签名，因此不需要额外配置。"] },
              ],
            },
            {
              id: "notify-topics",
              title: "主题",
              blocks: [
                { type: "p", text: ["主题是某个应用中一组有名称的人，例如想收到降价提醒的人。主题无需登记，键名规则与类别键相同。用 ", c("act"), " ", c("notify.topic"), " 调用 ", c("POST /v1/platform/notification-topics"), " 添加或移除人员：", c("topic"), " 为 ", c("{app, topic, add, remove}"), "，", c("add"), " 和 ", c("remove"), " 各最多 100 人，写法为 ", c("{sub}"), "、", c("{sub, org}"), " 或 ", c("{sub, staff: true}"), "。已在或已不在主题中的人保持不变。响应给出 ", c("added"), " 和 ", c("removed"), " 的数量，并列出 IM 从未见过的 ", c("unknown"), " 人员；他们不会被加入。"] },
                { type: "code", sample: s.notifyTopics },
                { type: "p", text: ["只有你的后端可以加人。用户用自己的会话令牌列出自己的主题，也可以退出其中一个：", c("GET /v1/notification-topics"), " 按键名顺序返回某个 ", c("app"), "（默认 ", c("default"), "）的 ", c("topics"), " ", c("[{topic, subscribed_at}]"), "，", c("DELETE /v1/notification-topics/{app}/{topic}"), " 退出一个主题（不在其中时返回 404）。Web、Android 和 iOS SDK 中对应的方法为 ", c("notificationTopics"), " 和 ", c("leaveNotificationTopic"), "。每次变更都以实体 ", c("topic"), " 记入审计。"] },
                { type: "code", sample: s.notificationTopics },
              ],
            },
            {
              id: "notify-broadcast",
              title: "主题和广播发送",
              blocks: [
                { type: "p", text: ["一次发送可以不写 ", c("targets"), "，而是写 ", c("topic"), "，发给该通知所属 ", c("app"), " 中这个主题的所有人；或写 ", c("audience"), "：", c("customers"), " 发给通过你的平台以请求方身份登录过该组织的所有人，", c("staff"), " 发给该组织的员工。一次发送必须且只能写 ", c("targets"), "、", c("topic"), " 和 ", c("audience"), " 之一，否则返回 400。已停用的人不会收到。"] },
                { type: "code", sample: s.notifyBroadcast },
                { type: "p", text: ["这类发送立即返回 ", c("scheduled"), " 为 true，", c("queued"), " 和 ", c("skipped"), " 为 0。IM 在后台每步展开 500 人，因此再大的人群也不会占住你的请求。偏好、策略和降级按人生效，与直接发送相同。"] },
              ],
            },
            {
              id: "notify-schedule",
              title: "定时发送与取消",
              blocks: [
                { type: "p", text: [c("send_at"), "（带时区偏移的 RFC 3339，例如 ", c("2026-12-20T09:00:00+08:00"), "）让整次发送等到该时间，最多提前 30 天；更晚的时间返回 400。为空或已过去的 ", c("send_at"), " 表示立即发送。定时发送返回 ", c("scheduled"), " 为 true，各计数为 0；", c("ttl_seconds"), " 从 ", c("send_at"), " 开始计算。"] },
                { type: "p", text: ["用 ", c("act"), " ", c("notify.cancel"), " 调用 ", c("POST /v1/platform/notification-cancellations"), " 取消一条通知：", c("query"), " 为 ", c("{id}"), " 或 ", c("{client_ref}"), "，只能二选一。仍在排队的投递变为 ", c("canceled"), "，尚未开始的定时或后台展开随之停止；响应中的 ", c("canceled"), " 是被停止的投递数。服务商已接受的投递不会撤回，正在发送的那一条仍可能送达。再次取消返回 ", c("already"), " 为 true；通知不存在时返回 404。"] },
                { type: "code", sample: s.notifyCancel },
              ],
            },
            {
              id: "notify-policies",
              title: "发送策略",
              blocks: [
                { type: "p", text: ["策略限制一个组织的发送。用 ", c("act"), " ", c("notify.policy"), " 调用 ", c("POST /v1/platform/notification-policies"), " 设置。每次调用替换该组织的整个策略；未填写的字段继承平台默认值，默认值也未填写的字段不限制。", c("shared"), " 为 true 时改为设置平台默认值，只有", a("运营方组织", "#operator"), "可以这样做（其他组织会收到 403）。没有任何策略时不做限制。每次变更都以实体 ", c("policy"), " 记入审计。"] },
                { type: "table", head: ["字段", "规则", "效果"], rows: [
                  [[c("quiet_start"), "、", c("quiet_end")], ["本地午夜之后的分钟数，0–1439，两者同时填写或同时不填，且不能相等；结束早于开始表示跨越午夜（1320 和 480 表示 22:00 到 08:00）"], ["只作用于营销类别。落在免打扰时段内的投递等到该时段在用户的时区结束（取设备的时区，否则取 ", c("time_zone"), "，否则为 UTC），不消耗尝试次数；如果时段持续到投递过期之后，则以 ", c("quiet_hours"), " 跳过"]],
                  [[c("time_zone")], "IANA 时区，例如 Asia/Kuala_Lumpur", "用于设备没有提供时区的人的免打扰时段"],
                  [[c("marketing_daily")], [c("{push, sms, email, whatsapp}"), "，各为 0–1000；组织的各渠道逐个替换默认值中的同一渠道"], ["每人每个渠道每个 UTC 日的营销通知数；推送到多台设备只算一次。超出后投递以 ", c("capped"), " 跳过并降级"]],
                  [[c("sms_daily")], "0–10,000,000", ["每个组织每个 UTC 日的短信数，包括所有类别。超出后投递以 ", c("tenant_cap"), " 跳过并降级"]],
                  [[c("sends_per_minute")], "0–10,000,000", ["每个组织最近一分钟内的平台发送次数。超出后 ", c("POST /v1/platform/notifications"), " 返回 429 和 ", c("Retry-After: 60"), "，不保存任何内容"]],
                ] },
                { type: "code", sample: s.notifyPolicy },
                { type: "p", text: ["管理员用 ", c("GET /v1/console/notification-policy"), " 查看本组织自己的策略和实际生效的策略（", c("{own, effective}"), "）；运营方可以传 ", c("tenant"), " 查看其他组织。"] },
                { type: "p", text: ["运营方也可以在控制台编辑平台默认策略：在平台自身的组织下打开 通知记录 → 策略，点击“编辑平台默认策略”。留空表示不限制。保存需要填写 1 到 200 个字符的原因并确认，变更记入审计，对象为 ", c("policy"), "，来源为 ", c("console"), "。各组织自己的策略不受影响。对应接口是 ", c("PUT /v1/console/notification-policy"), "，请求体为 ", c("{policy, reason}"), "；", c("GET"), " 还会返回 ", c("default"), "，即平台默认策略本身。"] },
                { type: "code", sample: s.notificationPolicy },
              ],
            },
            {
              id: "notify-status",
              title: "送达状态",
              blocks: [
                { type: "p", text: ["用 ", c("act"), " ", c("notify.read"), " 调用 ", c("POST /v1/platform/notification-queries"), "，", c("query"), " 为 ", c("{client_ref}"), " 或 ", c("{id}"), "，返回通知及其内容、各状态的数量，以及每个接收人的每次投递。"] },
                { type: "table", head: ["状态", "含义"], rows: [
                  [[c("queued")], "等待发送或重试（间隔 3、6、12、24 和 48 秒，最多尝试六次）"],
                  [[c("accepted")], "服务商已接受。推送到此为止；短信、邮件和 WhatsApp 在服务商回执后继续变化"],
                  [[c("delivered")], "服务商回执已送达（短信、邮件、WhatsApp），或条目已进入收件箱"],
                  [[c("rejected"), "、", c("invalid_endpoint")], ["服务商拒绝或回执为失败（没有可用模板时为 ", c("template_missing"), " 和 ", c("template_unmapped"), "），或设备令牌、号码或地址无效（无效的设备随之删除）"]],
                  [[c("expired")], ["在 ", c("ttl_seconds"), " 内未能发出"]],
                  [[c("skipped")], ["原因为 ", c("no_endpoint"), "（没有设备或地址）、", c("opted_out"), "（已关闭）、", c("suppressed"), "（已屏蔽）、", c("rate_limited"), "（超过按地址限频）、", c("no_route"), "（该号码没有短信路由），或 ", c("capped"), "、", c("tenant_cap"), " 和 ", c("quiet_hours"), "（见", a("发送策略", "#notify-policies"), "）"]],
                  [[c("canceled")], ["仍在排队时被", a("取消", "#notify-schedule")]],
                ] },
                { type: "p", text: ["同一个地址在短信、邮件和 WhatsApp 每个渠道上每小时最多收到 ", c("notify.address_hourly"), " 条（默认 10 条，跨所有组织计算）；超出的记为 ", c("rate_limited"), " 跳过并降级。记录保留 ", c("notify.record_days"), "（默认 30 天）；超过之后查询返回 404。"] },
              ],
            },
            {
              id: "notify-usage",
              title: "每日用量",
              blocks: [
                { type: "p", text: ["每个最终投递状态都按 UTC 日、组织、渠道、服务商和号码地区计数，便于与服务商账单核对。短信条数按文本计算：纯 GSM 文本每条 160 个字符，拆分后每条 153 个；其他文本为 70 和 67 个。管理员用 ", c("GET /v1/console/notification-usage"), " 查看本组织（", c("from"), " 和 ", c("to"), " 为 UTC 日期，默认 30 天，最长 400 天；可选 ", c("channel"), "）；运营方可以传 ", c("tenant"), "，或用 ", c("*"), " 查看所有组织。计数保留 ", c("notify.usage_days"), "（默认 400 天）。"] },
                { type: "code", sample: s.notificationUsage },
              ],
            },
            {
              id: "notify-preferences",
              title: "用户的选择",
              blocks: [
                { type: "p", text: "类别锁定时，用户一定会收到；否则看他是否打开了该类别；他没有选择过时，看类别是否默认开启。对营销类别，关闭“全部营销”的开关优先。通知排队时和发送前都会检查选择，所以关闭后，仍在等待的通知也不会再发出。" },
                { type: "p", text: ["应用用当前用户的会话令牌显示和修改他的选择。", c("app"), " 默认为 ", c("default"), "，", c("locale"), " 默认取 Accept-Language 请求头。用 ", c("*"), " 代替类别可以一次开关所有营销类别；", c("channel"), " 为 ", c("push"), "、", c("sms"), "、", c("email"), "、", c("whatsapp"), " 或 ", c("*"), "（默认，所有渠道）。收件箱遵循 ", c("*"), " 的选择。"] },
                { type: "code", sample: s.notificationPreferences },
                { type: "p", text: ["如果设置页面在你自己的应用里，可以用 ", c("act"), " ", c("notify.preference"), " 调用 ", c("POST /v1/platform/notification-preferences"), " 代用户修改：", c("preference"), " 为 ", c("{target, app, category, channel, enabled}"), "，", c("target"), " 的写法与发送时相同。"] },
              ],
            },
            {
              id: "notify-errors",
              title: "限制与错误",
              blocks: [
                { type: "table", head: ["状态码", "含义"], rows: [
                  ["400", ["声明无效：类别未知或已停用、应用未配置、接收人超过 100 个、", c("ttl_seconds"), " 超出范围、内容的 JSON 超过 8000 字节、", c("client_ref"), " 不是可打印 ASCII、短信或 WhatsApp 没有使用模板、同一渠道写了两次、营销类别使用直接手机号或邮箱、没有恰好写 ", c("targets"), "、", c("topic"), " 和 ", c("audience"), " 之一、", c("send_at"), " 超过 30 天之后，或手机号、邮箱、模板、屏蔽内容、主题或策略无效"]],
                  ["403", "共享类别、模板或策略不是由运营方组织提交，或该组织已停用"],
                  ["404", "组织、通知或用户未知（查询状态、取消、修改选择和屏蔽时），或收件箱条目或主题不属于调用者"],
                  ["409", "类别已锁定，不能关闭"],
                  ["429", ["本分钟的发送次数超过组织的 ", c("sends_per_minute"), "；没有保存任何内容。等待 ", c("Retry-After"), "（60 秒）后用同一个 ", c("client_ref"), " 重新发送"]],
                  ["503", "请求的渠道没有配置服务商；配置后再重试"],
                ] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "clients",
      title: "客户端 SDK 与应用",
      articles: [
        {
          id: "web-sdk",
          title: "Web SDK",
          intro: [
            { type: "p", text: "在网页或 H5 应用中构建你自己的聊天界面。SDK 使用 TypeScript 编写，除浏览器外没有其他依赖。" },
          ],
          sections: [
            {
              id: "clients-web",
              title: "安装",
              blocks: [
                { type: "code", sample: s.webInstall },
                { type: "p", text: ["请在客服域名下提供 ", c("/v1"), " 和 ", c("/connection"), "；SDK 以该源作为基础地址。"] },
              ],
            },
            {
              id: "web-init",
              title: "初始化",
              blocks: [
                { type: "p", text: ["向你的后端请求会话（见 ", a("Spring Boot 示例", "#spring-boot"), "），然后用令牌创建客户端。在组织允许的情况下，匿名访客改为用组织标识调用 ", c("openGuest(tenant)"), "。"] },
                { type: "code", sample: s.sdkOpen },
              ],
            },
            {
              id: "clients-rules",
              title: "正确使用",
              blocks: [
                { type: "list", items: [
                  ["实时通道只推送同步信号，不推送内容。收到信号、连接成功或重连后，从最后显示的序号拉取 ", c("history(id, after)"), "，并按序号去重。"],
                  "创建会话、发消息和上传都带请求键（UUID）。重试必须复用同一个键，服务端保证只写一次。",
                  "请求方会话有效期 1 小时。过期前向你的后端请求新的会话；历史记录保持不变。",
                  ["显示新消息后调用 ", c("markRead(id, sequence)"), "，坐席会看到“已读”。"],
                  "附件不超过 10 MiB；语音支持 WebM、Ogg、MP4、MP3、WAV 或 AAC。",
                  ["页面隐藏时停止监听；页面恢复时重新监听并补拉。", c("pageContext()"), " 会为坐席上报页面、语言和时区。"],
                ] },
              ],
            },
          ],
        },
        {
          id: "android",
          title: "Android SDK",
          sections: [
            {
              id: "clients-android",
              title: "接入",
              blocks: [
                { type: "list", items: [
                  ["要求 JDK 17、Android SDK 36。构建 ", c(":sdk:assembleRelease"), " 得到 AAR，同时依赖 ", c("centrifuge-java 0.8.1"), "。"],
                  ["来电和消息提醒需要把 ", c("google-services.json"), "（FCM）放进应用。"],
                ] },
              ],
            },
            {
              id: "android-init",
              title: "初始化与使用",
              blocks: [
                { type: "list", items: [
                  "SDK 调用是阻塞的，放到工作线程执行。watch 回调在实时线程上运行，更新界面要切回主线程。",
                  [c("resumeRequester(token)"), " 校验来自你的后端的会话；", c("authenticated(session)"), " 返回客户端。登录后调用 ", c("registerDevice"), " 以接收推送。"],
                  "在 onStop 中关闭监听，在 onStart 中补拉。",
                ] },
                { type: "code", sample: s.androidClient },
              ],
            },
          ],
        },
        {
          id: "ios",
          title: "iOS SDK",
          sections: [
            {
              id: "clients-ios",
              title: "接入",
              blocks: [
                { type: "list", items: [
                  "要求 Xcode 26.1、Swift 6.2，iOS 16 或 macOS 13 起。添加本地 Swift Package（ios 目录），链接 SevenLinkSupport。",
                  "消息提醒用 APNs，来电用 PushKit + CallKit；服务端 APNs 配置须使用同一 Bundle ID。",
                ] },
              ],
            },
            {
              id: "ios-init",
              title: "初始化与使用",
              blocks: [
                { type: "list", items: [
                  [c("resumeRequester(token:)"), " 校验来自你的后端的会话；", c("authenticated(_:)"), " 返回客户端。登录后调用 ", c("registerDevice"), "。"],
                  [c("watch()"), " 返回一个对象，在前台时持有它；进入后台时调用 ", c("close()"), "，回到前台后补拉。"],
                ] },
                { type: "code", sample: s.iosClient },
              ],
            },
          ],
        },
        {
          id: "desktop",
          title: "桌面版",
          sections: [
            {
              id: "clients-desktop",
              title: "构建与配置",
              blocks: [
                { type: "p", text: ["桌面版是加载 Web 工作台的 Electron 外壳，功能与浏览器一致，并开启沙箱和上下文隔离。设置 ", c("IM_DESKTOP_URL"), " 指向部署地址，在目标系统上运行 ", c("npm run package"), " 生成安装包。"] },
                { type: "code", sample: s.desktopClient },
                { type: "p", text: ["坐席的使用方式与 ", a("坐席工作台", "#workbench"), " 完全相同。"] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "daily-use",
      title: "日常使用",
      articles: [
        {
          id: "visitor",
          title: "访客客服页面",
          sections: [
            {
              id: "visitor-start",
              title: "发起会话",
              blocks: [
                { type: "steps", items: [
                  ["已登录用户通过 ", c("#handoff="), " 链接从你的平台进入，直接看到自己的会话。"],
                  ["在组织允许匿名访客的情况下，匿名访客打开 ", c("/?tenant=<组织 ID>"), " 并选择“以访客进入”。"],
                  "输入主题并选择“新建会话”。会话会在队列中等待，直到有坐席接起。",
                ] },
              ],
            },
            {
              id: "visitor-waiting",
              title: "等待期间",
              blocks: [
                { type: "list", items: [
                  "横幅显示在队列中的位置、正在等待的人数和预计等待时间。",
                  "无人接待时显示“暂无人工客服在线”。",
                  ["机器人会发送欢迎消息，并可能推荐最多 3 篇已发布的知识库文章。机器人消息带有 ", b("机器人"), " 标签。"],
                ] },
              ],
            },
            {
              id: "visitor-leave-message",
              title: "留言",
              blocks: [
                { type: "p", text: "访客无需一直等待，可以留下邮箱或电话并留言。等待较久后（默认 15 分钟），机器人会提示一次留言。会话仍留在原队列中，不会被作为已放弃关闭。" },
              ],
            },
            {
              id: "visitor-end",
              title: "坐席接入与结束会话",
              blocks: [
                { type: "list", items: [
                  "坐席接起会话后，机器人会发送“人工客服已接入”。",
                  "访客或坐席都可以结束会话。如果访客在等待期间离线，会话默认在 10 分钟后作为已放弃关闭。",
                ] },
              ],
            },
            {
              id: "queue-calculations",
              title: "排队数值的计算方式",
              blocks: [
                { type: "list", items: [
                  [b("位置"), "：1 + 同一组织和队列中更早创建的等待中会话数。"],
                  [b("处理时长"), "：过去 24 小时内（关闭时间 − 首次分配时间）的平均值；样本少于 3 个时取 300 秒。"],
                  [b("预计等待时间"), "：ceil(位置 ÷ 接待中的坐席数) × 处理时长，取整到分钟。"],
                ] },
                { type: "code", sample: s.queueStatus, caption: "GET /v1/conversations/{id}/queue" },
              ],
            },
          ],
        },
        {
          id: "workbench",
          title: "坐席工作台",
          sections: [
            {
              id: "workbench-start",
              title: "登录并开始接待",
              blocks: [
                { type: "steps", items: [
                  "通过 #handoff= 链接从你的平台进入，或通过员工登录（组织、用户名和密码）登录。",
                  "选择“开始接待”。关闭标签页 45 秒后，在线状态失效。",
                  "选择“暂停接待”，可以在处理完当前会话前不再接收新会话。",
                ] },
                { type: "p", text: "最早的符合条件的会话会分配给仍有剩余并发容量的在线坐席。你也可以“领取”一个等待中的会话。" },
              ],
            },
            {
              id: "workbench-conversation",
              title: "处理会话",
              blocks: [
                { type: "list", items: [
                  "转接给另一位坐席；在命名队列中，只能转给该队列的成员。",
                  "访客面板：位置、设备、语言、所在页面和商品、登录状态、已验证属性、在线状态以及留言中的联系方式。",
                  "附件最大 10 MiB，语音消息最长 60 秒，可直接预览。",
                  "知识库：搜索已发布的文章，并插入到回复中。",
                  "工单：支持指派、优先级、内部备注和 SLA；已解决的工单可以重新打开。",
                ] },
              ],
            },
            {
              id: "admin-staff",
              title: "员工、队列与班次（管理员）",
              blocks: [
                { type: "list", items: [
                  "员工管理：按用户名邀请（一次性邀请码，24 小时内有效），或停用访问权限。接入平台时，员工来自平台。",
                  "管理队列：创建命名队列，添加或移除成员；设置 SLA 目标和自动升级。",
                  "员工排班：按 UTC 设置每周班次；并发容量：每位坐席的最大进行中会话数。",
                  "报表：按队列和日期范围统计的运营报表。",
                ] },
              ],
            },
            {
              id: "workbench-more",
              title: "联系平台客服",
              blocks: [
                { type: "p", text: "有上级组织的店铺，其坐席可以联系上级：“联系平台客服”会在新窗口中以商家请求方身份打开一个平台会话。请允许客服站点弹出窗口。" },
              ],
            },
          ],
        },
        {
          id: "console",
          title: "运营控制台",
          intro: [
            { type: "p", text: ["位于 ", a("/console", "/console"), " 的控制台展示实时状态和滚动 24 小时数据。管理员通过 ", c("#handoff="), " 从你的平台打开，或直接登录。"] },
          ],
          sections: [
            {
              id: "console-access",
              title: "权限范围",
              blocks: [
                { type: "table", head: ["角色", "访问权限"], rows: [
                  ["组织管理员", "本组织的实时看板和队列设置，以及其直接下级的统计数据"],
                  ["平台运营人员", "所有组织、平台总览、运行时设置和变更历史，以及集成配置"],
                  ["其他员工和请求方", "无权访问"],
                ] },
              ],
            },
            {
              id: "console-live",
              title: "实时看板",
              blocks: [
                { type: "list", items: [
                  "等待中（含最长等待时间）、进行中、接待中的坐席、在线用户和每秒消息数。",
                  "有未结束会话的最繁忙 50 个队列的会话数、过去 24 小时数据、坐席及其负载，以及按角色划分的在线用户。页面每 5 秒刷新一次。",
                  "告警：无坐席接待、等待过长、首次响应超时、负载过高、放弃率和实时服务异常。",
                  "1 小时、6 小时或 24 小时的趋势；图中的空缺表示该分钟未采样。",
                ] },
              ],
            },
            {
              id: "queue-settings",
              title: "队列设置与匿名访客",
              blocks: [
                { type: "p", text: "管理员设置“本组织默认”，并可按队列覆盖：留言提示、已放弃判定、机器人开关和自动回复。设为 0 即关闭对应计时。接入平台时，“匿名访客”开关决定未登录的人能否聊天。" },
                { type: "p", text: "“本组织默认”显示在最上方。下面每个队列占一行，显示名称和它自己设置的项；没有设置时显示“沿用默认设置”。一个组织可能有数千个队列，所以列表每次加载 50 个：可按名称的任意部分搜索，选择“已自定义”只看有自己设置的队列，点“加载更多”查看后 50 个。点“编辑”会在侧边面板中打开该队列（手机上全屏显示），留空的项沿用本组织默认。" },
                { type: "p", text: "欢迎语和无人在线提示可以分别填写中文、英文、马来文。访客收到会话发起时语言对应的回复，其他语言一律用英文。某种语言留空时，依次使用本组织默认、运行时设置中的系统默认、内置文案。应用在发起会话时通过 context.locale 传入语言：用户自己选择的语言，否则为设备语言。" },
                { type: "table", head: ["运行时设置", "默认值", "含义"], rows: [
                  [[c("queue.abandon_minutes")], "10", "请求方离线达到该时长后关闭等待中的会话（0–1440）"],
                  [[c("queue.message_minutes")], "15", "等待达到该时长后提示留言（0–1440）"],
                  [[c("queue.bot")], "true", "开启或关闭机器人"],
                ] },
                { type: "code", sample: s.queuePolicy },
              ],
            },
            {
              id: "console-overview",
              title: "平台总览",
              blocks: [
                { type: "p", text: "运营人员可以看到跨组织的汇总、各副本及其连接数、依赖探测、投递 outbox 以及 GeoIP 数据源，每一项都有对应的告警。" },
              ],
            },
            {
              id: "console-settings",
              title: "运行时设置与变更历史",
              blocks: [
                { type: "list", items: [
                  "运营人员无需重启即可修改各项限制、访客 IP 采集、GeoIP、数据保留和队列默认值；每个副本会在 5 秒内应用变更。",
                  "保存和重置需要填写 1–200 个字符的原因；基于旧版本的保存会被拒绝，因此两位运营人员不会互相覆盖。",
                  ["密钥类设置仅可写入，且需要 ", c("IM_SETTINGS_KEY"), "。"],
                  "变更历史列出每次变更的旧值和新值（密钥已遮盖）、原因、操作人和时间。",
                ] },
              ],
            },
            {
              id: "console-integrations",
              title: "集成配置（通知服务商）",
              blocks: [
                { type: "p", text: ["运营方在 ", a("/console/integrations", "/console/integrations"), " 配置通知服务商，无需修改 ", c("IM_PUSH_CONFIG"), " 再重启。标签页：推送应用、短信、短信路由、邮件、WhatsApp 和变更记录。组织管理员看不到此页面。"] },
                { type: "list", items: [
                  ["推送应用：APNs（密钥 ID、团队 ID、topic、PushKit、沙盒）和 FCM（项目 ID），各有一个开关。上传 ", c(".p8"), " 密钥和服务账号 JSON（最大 64 KB），或粘贴其文本；控制台不接受文件路径。"],
                  ["短信：每个服务商名称对应一个阿里云或 OneWaySMS 账号。短信路由：把 1–8 位国际区号前缀对应到已启用的服务商，并用 ", c("*"), " 接收其余号码。在路由存在之前保存的服务商不发送。"],
                  "邮件：HTTP 邮件网关（地址、令牌、发件地址、Message-ID 域名、公网地址）。WhatsApp：电话号码 ID、访问令牌、应用密钥和验证令牌。",
                  "密钥只写不读：显示“已设置”或“未设置”，输入或上传新值即替换，从不返回。",
                  "“测试”用表单中的值（无论是否已保存）发送一条推送、短信、WhatsApp 消息或邮件。不保存任何内容；测试会被记录。",
                  ["保存、“启用”开关和“重置”都要求填写 1 到 200 个字符的原因并确认；基于旧版本的保存会被拒绝。“变更记录”列出每次保存、停用、重置和测试，包括操作人、原因以及文档（密钥显示为 ", c("***"), "）。"],
                  "保存的修改 5 秒内应用到所有副本，无需重启；进行中的投递使用开始时的服务商完成。",
                ] },
                { type: "steps", items: [
                  "保存短信服务商或邮件网关。它的回执密钥在首次保存时生成。",
                  ["从编辑面板复制“送达回执地址”：", c("/v1/notification-callbacks/sms/{provider}/{key}"), " 或 ", c("/v1/notification-callbacks/email/{key}"), "，前面是控制台的地址，必须是本服务的公网 https 源地址。"],
                  ["把它粘贴到服务商处；填写位置见", a("短信、邮件与 WhatsApp", "#channels-messaging"), "。地址中含有密钥，只提供给该服务商。"],
                  "“轮换密钥”（需要填写原因）会替换密钥。旧地址立即失效，请马上把新地址粘贴到服务商处。",
                ] },
                { type: "table", head: ["变量", "对页面的影响"], rows: [
                  [[c("IM_SETTINGS_KEY")], "保存时必需：用于加密密钥。未设置时页面只读并显示提示，仍可测试。所有副本使用同一个密钥；已保存的密钥无法解密时，该项标记为无法读取，继续使用环境变量的值，需要重新输入所有密钥。"],
                  [[c("IM_PUSH_CONFIG")], ["每一项的初始值（来源为环境变量）。控制台的值覆盖该项；“重置为环境变量的值”删除控制台的值。只存在于控制台的项则会被删除。见", a("邮件、推送与通话", "#channels"), "。"]],
                  [[c("IM_CONSOLE_LOCK")], ["以逗号分隔、保留在环境变量中的类型：", c("push"), "、", c("sms"), "（含其路由）、", c("sms_routes"), "、", c("email"), "、", c("whatsapp"), "。被锁定的类型只读（保存和重置返回 409），已保存的控制台值被忽略；仍可测试。未知的类型会导致服务端启动失败。"]],
                ] },
                { type: "note", tone: "note", text: ["v2.1.0 的回执地址 ", c("/v1/notification-callbacks/aliyun/{key}"), " 和 ", c("/onewaysms/{key}"), "（使用 ", c("IM_PUSH_CONFIG"), " 中共享的 ", c("sms.callback_key"), "）仍然可用但已弃用。请在“集成配置”中保存每个服务商，并把服务商改为使用它自己的地址。"] },
              ],
            },
            {
              id: "console-storage",
              title: "消息存储与保留期",
              blocks: [
                { type: "p", text: "关闭较久的会话会移入对象存储中的压缩文件，因此数据库体积保持稳定；历史记录和搜索会透明地读取归档。" },
                { type: "table", head: ["运行时设置", "默认值", "含义"], rows: [
                  [[c("archive.hot_days")], "90", "会话关闭多少天后移入归档（7–3650）"],
                  [[c("archive.retention_months")], "24", "会话关闭多少个月后彻底删除会话、消息、附件和归档；0 表示永久保留（0–600）"],
                  [[c("archive.client_ip_days")], "90", "会话开始多少天后清除访客 IP 地址，其余访客信息保留；0 表示保留（0–3650）"],
                  [[c("notify.record_days")], "30", "你的后端发送的通知及其投递和服务商尝试，发送多少天后删除；0 表示保留（0–3650）"],
                  [[c("notify.im_record_days")], "7", "客服消息和来电的推送记录，排队多少天后删除；0 表示保留（0–3650）"],
                  [[c("notify.audit_days")], "180", "通知审计事件，变更多少天后删除；0 表示保留（0–3650）"],
                  [[c("notify.inbox_days")], "90", "应用内收件箱条目，收到多少天后删除；0 表示保留（0–3650）"],
                  [[c("notify.usage_days")], "400", "通知每日用量计数，多少天后删除；0 表示保留（0–3650）"],
                  [[c("notify.address_hourly")], "10", "同一地址在短信、邮件、WhatsApp 每个渠道每小时最多收到的条数，跨组织计算（1–1000）；不是保留期"],
                ] },
                { type: "note", tone: "warning", text: "超过保留期的删除无法撤销。" },
              ],
            },
            {
              id: "console-notifications",
              title: "通知记录与审计",
              blocks: [
                { type: "p", text: "每条通知、每次发往设备、地址或收件箱的投递和每次服务商尝试都有记录；对设备、类别、偏好、通知、联系方式、模板、屏蔽名单、主题和策略的每次变更都记入审计，包含变更前后的值、来源和操作人。设备令牌只显示最后四个字符，手机号只显示最后四位，邮箱只显示域名。控制台的“通知记录”页面展示这些内容（业务通知、投递记录、审计、用量和策略）；也可用管理员会话通过控制台 API 读取。" },
                { type: "table", head: ["接口", "内容"], rows: [
                  [[c("GET /v1/console/notifications"), "、", c("/{id}")], ["你的后端发送的通知及各状态数量；单条通知显示内容和每个人的投递。筛选：", c("from"), "、", c("to"), "、", c("category")]],
                  [[c("GET /v1/console/notification-deliveries"), "、", c("/{id}")], ["所有来源（", c("im_message"), "、", c("im_call"), "、", c("business"), "）的投递；单次投递显示每次服务商尝试。筛选：", c("state"), "、", c("channel"), "、", c("source"), "、时间"]],
                  [[c("GET /v1/console/notification-audit")], ["变更记录，可按 ", c("entity"), "、", c("source"), " 和时间筛选"]],
                  [[c("GET /v1/console/notification-usage")], ["按渠道、服务商和地区的每日计数：见", a("每日用量", "#notify-usage")]],
                ] },
                { type: "code", sample: s.notificationRecords },
                { type: "p", text: ["时间使用 RFC 3339。列表最多返回 ", c("limit"), " 条（不超过 100），并附 ", c("next"), " 游标。管理员只能看到本组织的记录，看不到下级组织的，因为记录中有人名和内容；运营人员可以传 ", c("tenant"), "。记录的保留时长在", a("消息存储与保留期", "#console-storage"), "中设置。"] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "maintenance",
      title: "运维与安全",
      articles: [
        {
          id: "monitoring",
          title: "监控",
          sections: [
            {
              id: "monitoring-setup",
              title: "指标端点",
              blocks: [
                { type: "p", text: ["设置 ", c("IM_METRICS_ADDR"), " 后，会在独立的内部监听地址上通过 ", c("/metrics"), " 提供 Prometheus 指标。公网网关不会代理它；请直接抓取每个副本。"] },
                { type: "p", text: [c("deploy/monitoring"), " 中包含 ", c("prometheus.yml"), "（抓取配置）、", c("alerts.yml"), "（附带 promtool 测试的告警规则）和 ", c("dashboard.json"), "（Grafana 看板）。"] },
                { type: "code", sample: s.prometheus },
              ],
            },
            {
              id: "monitoring-metrics",
              title: "指标",
              blocks: [
                { type: "table", head: ["指标", "类型", "标签", "含义"], rows: [
                  [[c("http_server_requests_total")], "counter", "method, route, status", "按路由模式统计的 HTTP 请求数"],
                  [[c("http_server_request_duration_seconds")], "histogram", "method, route, status", "HTTP 请求耗时"],
                  [[c("im_http_request_duration_seconds")], "histogram", "operation, status", "按操作统计的 API 请求耗时"],
                  [[c("im_dependency_up")], "gauge", "dependency", "最近一次依赖探测是否成功"],
                  [[c("im_realtime_outbox_pending")], "gauge", "—", "共享 outbox 的积压量（取各副本最大值）"],
                  [[c("im_realtime_outbox_oldest_seconds")], "gauge", "—", "outbox 中最早条目的存在时长"],
                  [[c("im_websocket_connections")], "gauge", "—", "该副本上已认证的实时连接数"],
                  [[c("im_websocket_limited_total")], "counter", "—", "因限制被拒绝的握手、连接和命令数"],
                  [[c("im_websocket_tenant_connections")], "gauge", "tenant", ["每个组织的连接数，仅在开启 ", c("metrics.tenant_labels"), " 时提供"]],
                ] },
                { type: "p", text: "5xx 错误率：" },
                { type: "code", sample: s.errorRatio },
              ],
            },
          ],
        },
        {
          id: "server-security",
          title: "安全与数据保留",
          sections: [
            {
              id: "security-limits",
              title: "限流与配额",
              blocks: [
                { type: "table", head: ["项目", "每分钟上限"], rows: [
                  ["每个地址的访客会话", "30"],
                  ["员工登录：每个地址 / 同一地址的每个账号 / 每个账号合计", "12 / 10 / 100"],
                  ["匿名访客：每个会话的读 / 写", "240 / 120"],
                  ["匿名访客：每个会话 / 每个地址的新建会话", "10 / 30"],
                  ["匿名访客：每个会话的附件", "10"],
                  ["每个地址、每个副本的 WebSocket 握手", "60（运行时）"],
                ] },
                { type: "p", text: "IPv6 地址按其 /64 网段计数。任何 API 请求在达到上限时都可能收到 HTTP 429 Too Many Requests：请等待 Retry-After 响应头给出的秒数后再重试。" },
              ],
            },
            {
              id: "security-guests",
              title: "匿名访客",
              blocks: [
                { type: "p", text: "接入平台后，用户通过平台登录后进入，因此所有组织默认关闭匿名聊天，直到组织管理员在控制台（队列设置）中开启“匿名访客”。关闭匿名聊天的组织会像不存在的组织一样响应。未接入平台时，匿名聊天始终开放。" },
              ],
            },
            {
              id: "security-retention",
              title: "个人数据保留",
              blocks: [
                { type: "table", head: ["数据", "保留时长", "设置"], rows: [
                  ["已关闭的会话及其消息和附件", "24 个月", [c("archive.retention_months")]],
                  ["访客 IP 地址", "90 天", [c("archive.client_ip_days")]],
                  ["后端发送的通知及其投递", "30 天", [c("notify.record_days")]],
                  ["客服消息和来电的推送记录", "7 天", [c("notify.im_record_days")]],
                  ["通知审计日志", "180 天", [c("notify.audit_days")]],
                  ["应用内收件箱条目", "90 天", [c("notify.inbox_days")]],
                  ["通知每日用量计数", "400 天", [c("notify.usage_days")]],
                  ["你的后端为通知设置的手机号和邮箱", "直到你的后端清除或撤销此人", "—"],
                  ["推送设备", "最后一次注册后 90 天，或直到退出登录", "—"],
                  ["限流计数器", "几分钟", "—"],
                ] },
                { type: "p", text: "保留任务每十分钟在一个副本上运行，未配置对象存储时也会运行。工单未解决的会话永远不会被删除。修改保留期前，请先确认符合你的数据保护义务（PDPA）。" },
              ],
            },
            {
              id: "security-tokens",
              title: "会话与链接",
              blocks: [
                { type: "list", items: [
                  "会话令牌是随机生成的，只以哈希形式存储，也从不放在链接中。页面通过一次性交接码打开，该码只能使用一次，且须在一分钟内使用。",
                  "退出登录或吊销会在所有副本上结束此人的会话和实时连接。",
                  "停用一个组织会结束其下的全部内容。",
                ] },
              ],
            },
          ],
        },
        {
          id: "troubleshooting",
          title: "故障排查",
          sections: [
            {
              id: "troubleshooting-common",
              title: "常见问题",
              blocks: [
                { type: "table", head: ["现象", "原因与解决方法"], rows: [
                  ["启动时因证书错误而退出", ["数据库位于其他主机，且无法校验其证书。请把 ", c("IM_MYSQL_TLS_CA_FILE"), " 设为对应的 CA，或在受信任的内网中设置 ", c("IM_MYSQL_TLS=off"), "。"]],
                  ["启动时 “migrate database” 失败", ["该账号没有改表权限。请把 ", c("IM_MIGRATE_DSN"), " 设为有权限的账号。"]],
                  [[c("platform/sessions"), " 返回 401"], ["签名、密钥 ID、受众或有效期不对，或 jti 已用过。请检查服务器时钟，并确认 ", c("IM_PLATFORM_JWKS_URL"), " 提供的是后端签名所用的密钥。"]],
                  ["“链接已过期或已被使用”", "一次性交接码已超过一分钟，或之前已被打开过。请从平台重新打开客服。"],
                  ["访客访问某个组织时提示“未找到”", "接入平台后，组织管理员开启“匿名访客”之前，匿名聊天处于关闭状态。"],
                  ["429 Too Many Requests", ["触发了限流，请在 Retry-After 响应头给出的秒数后重试。如果所有客户端同时被限流，说明代理地址不在 ", c("IM_TRUSTED_PROXY_CIDRS"), " 中。"]],
                  ["没有实时更新，控制台显示“实时数据不可用”", ["Redis 未配置或无法连接（", c("IM_REDIS_URL"), "）。"]],
                  [[c("/docs"), " 返回 404"], ["API 文档已通过 ", c("IM_API_DOCS=off"), " 关闭。"]],
                  ["刚启动后趋势图为空", "每分钟采样一次；一两分钟后才会出现第一个数据点。"],
                  ["点击“联系平台客服”没有反应", "浏览器拦截了新窗口。请允许客服站点弹出窗口。"],
                ] },
              ],
            },
          ],
        },
      ],
    },
    {
      id: "reference",
      title: "参考",
      articles: [
        {
          id: "server-config",
          title: "配置",
          intro: [
            { type: "p", text: ["配置通过环境变量完成。只有数据库是必填的，其余都有默认值。标记为 ", b("运行时"), " 的设置也可以在控制台中修改而无需重启；控制台中的值优先于环境变量。"] },
          ],
          sections: [
            {
              id: "config-required",
              title: "数据库",
              blocks: [
                { type: "table", head: ["变量", "默认值", "含义"], rows: [
                  [[c("IM_MYSQL_DSN")], "必填", ["MySQL 8.4 连接，例如 ", c("im:password@tcp(db.example:3306)/im")]],
                  [[c("IM_MYSQL_TLS")], [c("verify")], ["连接其他主机上的数据库时使用 TLS 并校验其证书。", c("off"), " 允许明文连接，仅可在受信任的内网中使用。"]],
                  [[c("IM_MYSQL_TLS_CA_FILE")], "系统根证书", "私有 CA 的 PEM 文件，例如 RDS 证书颁发机构"],
                  [[c("IM_MIGRATE_DSN")], [c("IM_MYSQL_DSN")], "用于修改数据表的账号。设置后，IM_MYSQL_DSN 中的账号无需结构变更权限"],
                  [[c("IM_AUTO_MIGRATE")], [c("on")], [c("off"), " 时只通过 ", c("7link-im migrate"), " 执行迁移"]],
                ] },
              ],
            },
            {
              id: "config-recommended",
              title: "推荐配置",
              blocks: [
                { type: "table", head: ["变量", "默认值", "含义"], rows: [
                  [[c("IM_REDIS_URL"), "、", c("IM_REDIS_PREFIX")], "无", ["跨副本的实时更新、在线状态和排队放弃判定（", c("redis://"), "、", c("rediss://"), "、", c("redis+cluster://"), "）"]],
                  [[c("IM_PLATFORM_JWKS_URL")], "无", "你的平台公钥的 HTTPS 地址；设置后开启平台接入"],
                  [[c("IM_S3_ENDPOINT"), "、", c("IM_S3_BUCKET"), "、", c("IM_S3_ACCESS_KEY"), "、", c("IM_S3_SECRET_KEY")], "无", ["附件和消息归档（", c("IM_S3_REGION"), "、", c("IM_S3_SESSION_TOKEN"), " 为可选）"]],
                  [[c("IM_TRUSTED_PROXY_CIDRS")], "无", ["允许发送 ", c("X-Forwarded-For"), " 的代理。请列出所有网关和负载均衡器，否则所有客户端会共用同一个限流额度"]],
                  [[c("IM_SETTINGS_KEY")], "无", ["base64 编码的 32 字节；用于加密密钥类运行时设置以及在", a("集成配置", "#console-integrations"), "中保存的服务商密钥，未设置时无法保存它们"]],
                ] },
              ],
            },
            {
              id: "config-optional",
              title: "可选配置",
              blocks: [
                { type: "table", head: ["变量", "默认值", "含义"], rows: [
                  [[c("IM_HTTP_ADDR")], [c("127.0.0.1:8080")], "监听地址"],
                  [[c("IM_OPERATOR_TENANT")], "初始化或平台组织", "其管理员为运营人员的组织"],
                  [[c("IM_PLATFORM_CATALOG_URL")], "无", ["平台商品目录接口的基础地址；开启后坐席可以搜索商品并发送目录卡片。需要 ", c("IM_SETTINGS_KEY"), "；见", a("商品目录", "#product-catalog")]],
                  [[c("IM_AGORA_APP_ID"), "、", c("IM_AGORA_APP_CERTIFICATE")], "无", "为所有组织启用语音通话"],
                  [[c("IM_RTC_CONFIG"), "、", c("IM_PUSH_CONFIG"), "、", c("IM_MAIL_CONFIG")], "无", ["多个语音服务商、通知（推送应用以及可选的 ", c("sms"), "、", c("email"), "、", c("whatsapp"), " 部分，即每个服务商的初始值，运营方可在", a("集成配置", "#console-integrations"), "中替换）和邮件的配置文件；见 ", a("邮件、推送与通话", "#channels")]],
                  [[c("IM_CONSOLE_LOCK")], "无", ["以逗号分隔的服务商类型，保留在环境变量中、在控制台只读：", c("push"), "、", c("sms"), "（含其路由）、", c("sms_routes"), "、", c("email"), "、", c("whatsapp")]],
                  [[c("IM_ARCHIVE_HOT_DAYS")], "90", "已关闭会话移入归档前的天数，运行时"],
                  [[c("IM_ARCHIVE_RETENTION_MONTHS")], "24", "已关闭会话被删除前的月数；0 表示保留，运行时"],
                  [[c("IM_ARCHIVE_CLIENT_IP_DAYS")], "90", "访客 IP 地址被清除前的天数；0 表示保留，运行时"],
                  [[c("IM_NOTIFY_RECORD_DAYS")], "30", "后端通知记录被删除前的天数；0 表示保留，运行时"],
                  [[c("IM_NOTIFY_IM_RECORD_DAYS")], "7", "客服消息和来电推送记录被删除前的天数；0 表示保留，运行时"],
                  [[c("IM_NOTIFY_AUDIT_DAYS")], "180", "通知审计事件被删除前的天数；0 表示保留，运行时"],
                  [[c("IM_NOTIFY_INBOX_DAYS")], "90", "应用内收件箱条目被删除前的天数；0 表示保留，运行时"],
                  [[c("IM_NOTIFY_USAGE_DAYS")], "400", "通知每日用量计数被删除前的天数；0 表示保留，运行时"],
                  [[c("IM_NOTIFY_ADDRESS_HOURLY")], "10", "同一地址在短信、邮件、WhatsApp 每个渠道每小时最多收到的条数（1–1000），运行时"],
                  [[c("IM_VISITOR_IP")], [c("on")], [c("off"), " 时不记录访客 IP 地址，运行时"]],
                  [[c("IM_GEOIP_DIR"), "、", c("IM_GEOIP_SOURCES"), "、", c("IM_GEOIP_DB")], "无", "访客的大致位置，运行时"],
                  [[c("IM_QUEUE_ABANDON_MINUTES"), "、", c("IM_QUEUE_MESSAGE_MINUTES"), "、", c("IM_QUEUE_BOT")], "10、15、on", "队列默认值，运行时"],
                  [[c("IM_QUEUE_WELCOME_ZH_CN"), "、", c("IM_QUEUE_WELCOME_EN_US"), "、", c("IM_QUEUE_WELCOME_MS_MY"), "、", c("IM_QUEUE_OFFLINE_*")], "空", "按语言的系统自动回复，留空使用内置文案，运行时"],
                  [[c("IM_REALTIME_*")], "见控制台", "按用户和地址的 WebSocket 限制，运行时"],
                  [[c("IM_METRICS_ADDR")], "关闭", "内网地址上的 Prometheus 监听"],
                  [[c("IM_API_DOCS")], [c("on")], [c("/docs"), " 和 ", c("/openapi.json")]],
                ] },
              ],
            },
          ],
        },
        {
          id: "assertion-reference",
          title: "断言参考",
          intro: [
            { type: "p", text: ["每个断言都是用 RS256、ES256 或 EdDSA 签名的 JWT，并带有指明密钥的 ", c("kid"), " 头。通用声明：", c("aud"), " 为 ", c("7link-im"), "、", c("iat"), "、不晚于签发后 5 分钟的 ", c("exp"), "、8 到 128 个字符且唯一的 ", c("jti"), "（只被接受一次），以及 ", c("act"), "。"] },
          ],
          sections: [
            {
              id: "assertion-tenant",
              title: "组织",
              blocks: [
                { type: "p", text: [c("tenant"), " 写明组织及其直到根节点的上级：", c("{id, name, type, parent}"), "。ID 最多 63 个小写字母、数字和连字符；", c("type"), " 是你自己的类型标签，例如 merchant、agency 或 platform。"] },
              ],
            },
            {
              id: "assertion-acts",
              title: "各 act 的声明",
              blocks: [
                { type: "table", head: ["act", "声明", "效果"], rows: [
                  [[c("requester")], [c("sub"), "（你的用户 ID）、", c("kind"), "（customer、resident 等）、", c("name"), "、", c("org"), "（商家成员所代表的店铺）、", c("queue"), "（名称）、", c("attributes"), "（最多 12 条已验证信息）"], "请求方会话，1 小时"],
                  [[c("staff")], [c("sub"), "、", c("name"), "、", c("role"), "（agent 或 admin）、", c("position"), "（职位标签）、", c("queues"), "（名称）"], "员工会话，8 小时；账号、队列和成员关系随之生成"],
                  [[c("revoke")], [c("target"), "（requester 或 staff）、", c("sub"), "、", c("org")], "结束会话和连接"],
                  [[c("tenant")], [c("disabled"), "（true 或 false）"], "关闭或重新开放该组织及其下的全部组织"],
                  [[c("notify")], [c("notification"), " ", c("{client_ref, app, category, priority, collapse_key, ttl_seconds, channels, fallback, targets | topic | audience, content, template, locale, send_at}")], ["发送给最多 100 人、一个主题或所有人；见", a("业务通知", "#notifications")]],
                  [[c("notify.read")], [c("query"), " ", c("{id}"), " 或 ", c("{client_ref}")], "送达状态"],
                  [[c("notify.category")], [c("category"), " ", c("{key, kind, names, descriptions, default_enabled, locked, position, app, disabled, shared}")], "创建、修改或停用类别"],
                  [[c("notify.preference")], [c("preference"), " ", c("{target, app, category, channel, enabled}")], "修改某人的选择"],
                  [[c("notify.contact")], [c("contacts"), " ", c("[{target, phone, email, locale}]"), "（最多 100 个）"], ["设置或清除用户的手机号、邮箱和语言；见", a("联系方式与直接地址", "#notify-contacts")]],
                  [[c("notify.template")], [c("template"), " ", c("{key, channel, locale, subject, body, html, variables, provider_refs, disabled, shared}")], ["创建、替换或停用模板；见", a("模板", "#notify-templates")]],
                  [[c("notify.suppression")], [c("suppression"), " ", c("{channel, address, reason, remove}")], ["屏蔽或解除屏蔽一个地址；见", a("屏蔽与退订", "#notify-suppressions")]],
                  [[c("notify.topic")], [c("topic"), " ", c("{app, topic, add, remove}"), "（各最多 100 人）"], ["在主题中添加或移除人员；见", a("主题", "#notify-topics")]],
                  [[c("notify.cancel")], [c("query"), " ", c("{id}"), " 或 ", c("{client_ref}")], ["取消一条通知；见", a("定时发送与取消", "#notify-schedule")]],
                  [[c("notify.policy")], [c("policy"), " ", c("{quiet_start, quiet_end, time_zone, marketing_daily, sms_daily, sends_per_minute, shared}")], ["设置发送策略；见", a("发送策略", "#notify-policies")]],
                ] },
                { type: "p", text: "被 IM 管理员停用的员工，即使你的平台再次为其登录，也保持停用；被你的平台撤销的员工，会在下一次员工断言时重新启用。" },
              ],
            },
            {
              id: "spring-errors",
              title: "错误与重试",
              blocks: [
                { type: "table", head: ["状态码", "含义", "处理"], rows: [
                  ["400", "声明无效：ID、标签或名称超出范围，队列太多，或上级链成环", "修正声明，不要重试"],
                  ["401", "签名错误、未知密钥、受众错误、已过期，或 jti 已用过", "检查时钟和密钥 ID，重新签发断言"],
                  ["403", "该组织或其上级已停用，或该员工已被 IM 管理员停用", "恢复之前不要重试"],
                  ["503", "IM 取不到你的 JWKS，且没有缓存的公钥", "退避重试，检查 JWKS 地址是否可达"],
                ] },
                { type: "p", text: "同一个人重复开会话是安全的：身份和历史记录保持不变。" },
              ],
            },
            {
              id: "spring-rotation",
              title: "密钥轮换",
              blocks: [
                { type: "steps", items: [
                  ["生成新密钥和新的 ", c("kid"), "，在 JWKS 中同时发布新旧两把公钥。"],
                  ["改用新密钥签名。IM 遇到未知 ", c("kid"), " 会重新获取 JWKS。"],
                  "5 分钟后旧密钥签的断言都已失效，从 JWKS 中删除旧公钥。",
                ] },
                { type: "p", text: "JWKS 地址无法访问时，IM 最多继续使用缓存的公钥一小时。" },
              ],
            },
          ],
        },
      ],
    },
  ],
};

export default content;
