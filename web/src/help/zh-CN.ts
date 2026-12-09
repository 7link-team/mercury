import * as s from "./samples";
import { a, b, c, type HelpContent } from "./types";

const content: HelpContent = {
  locale: "zh-CN",
  ui: {
    title: "帮助中心",
    tagline: "介绍访客、已登录用户、商家、坐席、管理员和平台运营人员如何使用 7link 客服，以及如何从 Spring Boot 后端接入。",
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
  },
  chapters: [
    {
      id: "overview",
      title: "概览与角色",
      intro: [
        { type: "p", text: "7link 客服（Mercury）是面向电商平台和 SaaS 应用的多租户客服服务。它提供带坐席队列的在线聊天、带 SLA 跟踪的工单、知识库、邮件会话、移动端通知以及可选的语音通话。Go 服务以多个副本运行，后端依赖 MySQL 和 Redis。" },
      ],
      sections: [
        {
          id: "roles",
          title: "角色",
          blocks: [
            { type: "table", head: ["角色", "是谁", "在哪里工作"], rows: [
              ["访客", "未登录、以访客身份进入某个租户的人", ["客服应用（", c("/"), "）"]],
              ["已登录用户", "你的平台的用户，已登录你的平台，并通过请求方会话被引导到客服", "客服应用、嵌入的 Web SDK，或 Android 和 iOS SDK"],
              ["商家成员", "代表店铺联系平台的店铺成员", "使用商家请求方会话的客服应用，或商家工作台中的“联系平台客服”"],
              ["坐席", "租户中负责答复会话的员工", "客服应用中的坐席工作台"],
              ["租户管理员", "租户的管理员", "工作台（员工、队列、班次、并发容量）以及本租户的运营控制台"],
              ["平台运营人员", ["平台创建的顶级组织的管理员（或 ", c("IM_OPERATOR_TENANT"), " 所指定租户的管理员）"], "覆盖所有租户的运营控制台、平台总览和运行时设置"],
            ] },
          ],
        },
        {
          id: "tenants",
          title: "租户",
          blocks: [
            { type: "p", text: "每个会话、坐席、队列和设置都属于一个租户，租户以简短的标识（slug）区分，例如 demo 或 shop-7。B2B2C 平台通常运行两类租户：" },
            { type: "list", items: [
              [b("平台租户"), "——由平台自己的团队值守。用户和商家在这里咨询平台。"],
              [b("店铺（商家）客服租户"), "——每个商家一个。向店铺咨询的用户在这里与店铺自己的坐席沟通。"],
            ] },
            { type: "note", tone: "note", text: "组织构成一棵层级不限的树：平台、商家、代理、物业管理处，或你命名的任何类型。平台签发的断言第一次提到它们时自动创建；有上级的组织，其坐席可以在工作台中联系上级。" },
          ],
        },
      ],
    },
    {
      id: "visitor",
      title: "访客使用流程",
      sections: [
        {
          id: "visitor-start",
          title: "发起会话",
          blocks: [
            { type: "steps", items: [
              ["打开客服应用。带有 ", c("?tenant=<slug>"), " 的链接会预填租户；否则请输入租户 ID。"],
              "选择“以访客进入”。",
              "输入主题并选择“新建会话”。会话会在队列中等待，直到有坐席接起。",
            ] },
            { type: "p", text: ["链接还可以通过 ", c("item_type"), "、", c("item_id"), "、", c("item_title"), "、", c("item_url"), " 和 ", c("item_price"), " 描述所咨询的商品。坐席会在访客面板中看到这些信息。"] },
            { type: "code", sample: s.itemLink },
            { type: "note", tone: "note", text: ["只有接受匿名请求的租户才提供访客入口。配置了 ", c("require_routed_requesters"), " 的租户不会签发访客会话。"] },
          ],
        },
        {
          id: "visitor-waiting",
          title: "等待期间",
          blocks: [
            { type: "p", text: "消息上方的横幅会显示访客当前的排队情况：" },
            { type: "list", items: [
              "在队列中的位置和正在等待的人数；",
              "预计等待时间，标注为“约”，等待较长时显示“预计超过 2 小时”；",
              "无人接待时显示“暂无人工客服在线”；位置和人数仍会显示。",
            ] },
            { type: "p", text: ["机器人会发送一条欢迎消息，告知位置和预计等待时间。机器人消息带有 ", b("机器人"), " 标签，并以 ", c("[Auto-reply]"), " 开头（中文为 ", c("【自动回复】"), "，马来语为 ", c("[Balasan automatik]"), "）。"] },
            { type: "p", text: "访客在等待期间发送消息时，机器人可能会推荐最多 3 篇与消息匹配的已发布知识库文章。访客可以在会话中打开推荐的文章。没有匹配内容时，机器人不会回复。" },
          ],
        },
        {
          id: "visitor-leave-message",
          title: "留言",
          blocks: [
            { type: "p", text: "访客无需一直等待，可以随时通过“改为留言”链接留言。等待较久后（默认 15 分钟），机器人也会提示一次留言。" },
            { type: "list", items: [
              "邮箱或电话至少填写一项。姓名和备注为选填。",
              "会话仍留在原队列中，坐席照常接起；留言的会话不会被作为已放弃关闭。",
              "坐席会在访客面板中看到留言标记和联系方式。",
            ] },
          ],
        },
        {
          id: "visitor-end",
          title: "坐席接入与结束会话",
          blocks: [
            { type: "list", items: [
              "坐席接起会话后，机器人会发送“人工客服已接入”，横幅随之消失。",
              "访客或坐席都可以结束会话。",
              "如果访客在等待期间离线，会话默认在 10 分钟后作为已放弃关闭，机器人会发送一条关闭说明。已注册移动推送设备的请求方不受此限制。",
            ] },
          ],
        },
      ],
    },
    {
      id: "b2b2c",
      title: "已登录用户与商家使用流程（B2B2C）",
      intro: [
        { type: "p", text: "已登录用户永远不会看到客服密码。你的平台后端通过请求方会话为他们担保身份。" },
        { type: "flow", label: "请求方会话流程", steps: [
          { title: "平台用户", detail: "登录你的平台" },
          { title: "Spring Boot 后端", detail: "完成认证并校验目标租户的权限" },
          { title: "POST platform/sessions", detail: "携带签名断言" },
          { title: "令牌", detail: "有效期一小时" },
          { title: "客户端", detail: "#requester=<token> 或 SDK" },
          { title: "会话", detail: "位于店铺租户或平台租户中" },
        ] },
      ],
      sections: [
        {
          id: "b2b2c-destinations",
          title: "谁与谁沟通",
          blocks: [
            { type: "table", head: ["请求方", "目标", "会话请求体"], rows: [
              ["用户咨询店铺", "店铺的客服租户", ["kind 为 ", c("customer"), "，subject = 用户的账号 ID"]],
              ["用户咨询平台", "平台租户", ["kind 为 ", c("customer"), "，可选指定用户 ", c("queue_id")]],
              ["商家成员咨询平台", "平台租户", ["kind 为 ", c("merchant"), "，subject = 成员 ID，", c("shop"), " = 店铺，需先确认该成员有权代表该店铺"]],
              ["商家坐席咨询平台", "关联的平台租户", "工作台中的“联系平台客服”（无需后端调用）"],
            ] },
            { type: "p", text: "只要租户、kind、subject 和 shop 相同，身份就保持不变，因此会话历史也保持不变。" },
          ],
        },
        {
          id: "b2b2c-queues",
          title: "队列绑定",
          blocks: [
            { type: "list", items: [
              ["当你的后端选择了某个命名队列时，传入 ", c("queue_id"), "。Mercury 会校验该队列属于该租户，之后即使客户端未指定，该会话也会用这个队列创建新会话。"],
              "使用该会话在其他队列中创建会话会返回 HTTP 403。",
              ["在租户条目中设置 ", c("\"require_routed_requesters\": true"), " 后，", c("queue_id"), " 为必填，且该租户禁用访客会话。"],
              "如果平台的用户咨询和商家咨询由不同人员处理，请为它们分别设置命名队列。",
            ] },
          ],
        },
        {
          id: "b2b2c-context",
          title: "已验证属性与商品上下文",
          blocks: [
            { type: "list", items: [
              [c("display_name"), "（最多 160 个字符）告诉坐席请求方是谁。之后的会话如果不带该字段，会保留已存储的名称。"],
              [c("attributes"), "：最多 12 条已验证信息，例如会员等级；每个标签最多 32 个字符，每个值最多 200 个字符。坐席会将其视为已验证信息。发送 attributes 会替换已存储的集合；不发送则保留。"],
              ["所咨询的商品来自客服链接：", c("?item_type=&item_id=&item_title=&item_url=&item_price="), "。它由客户端上报，因此坐席看到的是未验证信息。"],
            ] },
          ],
        },
        {
          id: "b2b2c-revoke",
          title: "退出登录与吊销",
          blocks: [
            { type: "p", text: ["当用户退出登录、被停用，或成员失去店铺访问权限时，使用相同的 kind、subject 和 shop 调用 ", c("POST /v1/tenants/{slug}/requester-sessions/revoke"), "。它会使该身份所有未过期的令牌失效，并在所有副本上断开其实时连接。该调用是幂等的。"] },
            { type: "p", text: "在一小时到期之前，客户端应向你的后端请求新的会话。" },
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
              "打开客服应用，通过员工登录（租户、用户名和密码）登录。",
              "选择“开始接待”。工作台每 15 秒刷新一次你的在线状态；如果刷新停止（例如关闭了标签页），你的在线状态会在 45 秒后失效。",
              "选择“暂停接待”，可以在处理完当前会话前不再接收新会话。",
            ] },
            { type: "p", text: "自动分配会把坐席所属队列中最早的符合条件的会话分配给仍有剩余并发容量的在线坐席。你也可以选择一个等待中的会话并“领取”。手动领取和转接同样遵守并发容量。" },
          ],
        },
        {
          id: "workbench-conversation",
          title: "处理会话",
          blocks: [
            { type: "list", items: [
              "转接：把会话交给另一位坐席。在命名队列中，只有该队列的成员可以接收。",
              "访客面板：IP 地址和大致位置、设备和渠道、语言和时区、所在页面和所咨询的商品、登录状态、已验证属性、在线状态和最后在线时间，以及留言中的联系方式。",
              "附件最大 10 MiB，语音消息最长 60 秒。图片和 PDF 文件可预览；音频和视频可直接播放。",
              "知识库：搜索已发布的文章，并插入到回复中。",
              "工单：将会话转为工单，支持指派、优先级、内部备注和处理历史；已解决的工单可以重新打开。",
              "处理完毕后结束会话。",
            ] },
          ],
        },
        {
          id: "workbench-more",
          title: "报表与平台客服",
          blocks: [
            { type: "list", items: [
              "报表：运营报表按队列统计指定日期范围内的人员配置和客服数据。",
              "SLA：队列策略设置首次响应和解决目标、工作时间以及自动升级。",
              "商家坐席：当商家租户关联到平台租户时，“联系平台客服”会在新窗口中以关联店铺的商家请求方身份打开一个一小时有效的平台会话。请允许客服站点弹出窗口。",
            ] },
          ],
        },
      ],
    },
    {
      id: "queue-experience",
      title: "排队体验",
      sections: [
        {
          id: "queue-states",
          title: "会话状态",
          blocks: [
            { type: "table", head: ["状态", "含义"], rows: [
              ["waiting", "未分配、未关闭、未留言"],
              ["message", "未分配、未关闭，请求方已留言"],
              ["assigned", "已由坐席接起"],
              ["closed", ["已关闭，原因为 ", c("closed"), " 或 ", c("abandoned")]],
            ] },
            { type: "p", text: "只有等待中的会话才能留言；对已分配或已关闭的会话留言，或重复留言，会返回 409 “The conversation is not waiting”。" },
          ],
        },
        {
          id: "queue-calculations",
          title: "数值的计算方式",
          blocks: [
            { type: "list", items: [
              [b("位置"), "：1 + 同一租户和队列中按路由顺序更早创建的等待中和已留言会话数。"],
              [b("等待人数"), "：该队列中等待中和已留言的会话数。"],
              [b("处理时长"), "：该队列过去 24 小时内关闭的会话的（关闭时间 − 首次分配时间）平均值；样本少于 3 个时取 300 秒。"],
              [b("预计等待时间"), "：ceil(位置 ÷ max(1, 接待中的坐席数)) × 处理时长，向上取整到分钟。接待中的坐席指已启用、在班次中、在线且属于该队列的坐席（默认队列则为任意坐席）。"],
              "没有接待中的坐席时不提供预计时间，请求方会看到“暂无人工客服在线”。",
            ] },
            { type: "code", sample: s.queueStatus, caption: "GET /v1/conversations/{id}/queue" },
          ],
        },
        {
          id: "queue-bot",
          title: "机器人规则",
          blocks: [
            { type: "list", items: [
              "机器人不使用外部语言模型。它会发送欢迎消息、文章推荐、坐席接入提示、留言提示和已放弃说明。",
              "每个会话最多 10 条机器人消息，每 30 秒最多 1 条推荐回复。",
              "推荐最多列出 3 篇已发布文章的标题。少于 2 个字符的消息不会触发搜索。",
            ] },
          ],
        },
        {
          id: "queue-settings",
          title: "设置",
          blocks: [
            { type: "table", head: ["运行时设置", "默认值", "含义"], rows: [
              [[c("queue.abandon_minutes")], "10", "请求方离线达到该时长后关闭等待中的会话（0–1440）"],
              [[c("queue.message_minutes")], "15", "等待达到该时长后提示留言（0–1440）"],
              [[c("queue.bot")], "true", "开启或关闭机器人"],
            ] },
            { type: "p", text: ["平台运营人员在控制台的运行时设置中修改默认值。租户管理员可在控制台的队列设置页面按队列（包括默认队列）覆盖这些值，并可设置最多 500 个字符的欢迎语。将时长设为 ", b("0"), " 即关闭对应功能。修改会在 30 秒内生效。"] },
            { type: "code", sample: s.queuePolicy },
            { type: "note", tone: "warning", text: "已放弃判定依赖实时在线状态（Redis）。没有 Redis 时，该任务不会运行，控制台也不会显示已放弃数据。" },
          ],
        },
      ],
    },
    {
      id: "administration",
      title: "管理",
      sections: [
        {
          id: "admin-bootstrap",
          title: "首位管理员",
          blocks: [
            { type: "p", text: ["接入平台时，管理员来自平台：发送 role 为 admin 的员工断言即可。不接平台时，首次启动后打开控制台，会出现一次性表单，用来创建组织和第一位管理员，需要填写服务器日志里的初始化码。脚本化安装可将 ", c("IM_BOOTSTRAP_PASSWORD"), " 设为至少 12 字节的初始密码，并执行下面的命令。"] },
            { type: "code", sample: s.bootstrapAdmin },
          ],
        },
        {
          id: "admin-staff",
          title: "员工账号",
          blocks: [
            { type: "steps", items: [
              "在员工管理中输入要邀请的用户名，然后选择生成邀请。",
              "把一次性邀请码交给新坐席。邀请码有效期为 24 小时。",
              "坐席选择接受邀请，输入邀请码并设置密码，然后登录。",
            ] },
            { type: "p", text: "停用会移除员工的访问权限并吊销其登录会话；其已打开的实时连接会在所有副本上关闭。" },
          ],
        },
        {
          id: "admin-queues",
          title: "队列、班次与并发容量",
          blocks: [
            { type: "list", items: [
              "管理队列：创建命名队列，添加或移除坐席。命名队列仅允许成员领取和接收转接；默认队列对所有已启用的坐席开放。移除坐席前，请先解决或转接其在该队列中的进行中会话。",
              "每个队列可以设置 SLA 目标（首次响应和解决时间，单位为分钟；0 表示关闭），以及对超时会话和工单的自动升级。",
              "员工排班：按 UTC 设置每周班次。开启“按班次自动派单”后，只会分配给在班次中的坐席。",
              "并发容量：每位坐席的最大进行中会话数。自动分配、领取和转接都遵守该上限。",
            ] },
          ],
        },
      ],
    },
    {
      id: "console",
      title: "运营控制台",
      intro: [
        { type: "p", text: ["位于 ", a("console.html", "./console.html"), " 的控制台展示实时状态和滚动 24 小时数据。按日期范围的报表仍在工作台中。"] },
      ],
      sections: [
        {
          id: "console-access",
          title: "权限范围",
          blocks: [
            { type: "table", head: ["角色", "访问权限"], rows: [
              ["租户管理员", "本租户的实时看板和队列设置"],
              [["平台运营人员（顶级组织或 ", c("IM_OPERATOR_TENANT"), " 的管理员）"], "任一租户或全部租户、平台总览、运行时设置和变更历史"],
              ["其他员工和请求方", "无权访问"],
            ] },
          ],
        },
        {
          id: "console-live",
          title: "实时看板",
          blocks: [
            { type: "list", items: [
              "实时数据带：等待中（含最长等待时间）、进行中、接待中的坐席、在线用户，以及每秒消息数和 60 分钟迷你趋势图。",
              "各队列的会话数、等待和处理时长、过去 24 小时数据（新建、关闭、平均时长、首次响应、超时、已放弃和留言）、坐席及其负载，以及按角色划分的在线用户。",
              "页面可见时每 5 秒轮询一次。",
            ] },
            { type: "p", text: "告警根据实时数据得出：" },
            { type: "table", head: ["告警", "级别", "规则"], rows: [
              ["无坐席接待", "严重", "有等待中的会话但没有坐席在接待"],
              ["等待过长", "警告", "最长等待时间超过 5 分钟"],
              ["首次响应超时", "警告", "过去 24 小时内出现任何超时"],
              ["负载过高", "警告", "进行中会话达到并发容量的 90% 或以上"],
              ["放弃率", "警告", "已放弃会话占 24 小时内关闭会话的 20% 或以上"],
              ["实时", "警告", "实时服务不可用或统计不完整"],
            ] },
            { type: "p", text: "趋势图展示 1 小时、6 小时或 24 小时内的等待中、进行中、在线用户、坐席和消息数。图中的空缺表示该分钟未采样（例如当时没有副本在运行），而不是零。" },
          ],
        },
        {
          id: "console-overview",
          title: "平台总览",
          blocks: [
            { type: "p", text: "运营人员可以看到跨租户的汇总、最多 100 个可按标识筛选的租户、各副本及其连接数、依赖探测、outbox 以及 GeoIP 数据源。其告警如下：" },
            { type: "table", head: ["告警", "级别", "规则"], rows: [
              ["依赖异常", "严重", "某个依赖探测失败"],
              ["无人值守的租户", "警告", "有访客等待但没有坐席连接的租户"],
              ["实时", "警告", "跨副本统计失败"],
              ["Outbox", "警告", "最早的实时投递已超过 60 秒"],
              ["GeoIP", "提示", "某个 GeoIP 数据源未加载"],
            ] },
          ],
        },
        {
          id: "console-settings",
          title: "运行时设置与变更历史",
          blocks: [
            { type: "list", items: [
              "运营人员无需重启即可修改实时连接限制、访客 IP 采集、GeoIP 下载、按租户的指标标签以及队列默认值。每个副本会在 5 秒内应用变更。",
              "保存和重置需要填写原因（1–200 个字符）。每一行都显示其来源：控制台、环境变量或默认值。",
              "基于旧版本的保存会被以 409 拒绝，并重新加载该行，因此两位运营人员不会互相覆盖。",
              ["密钥类设置仅可写入，且需要 ", c("IM_SETTINGS_KEY"), "（32 字节，base64）。"],
              "变更历史列出每次变更的旧值和新值（密钥已遮盖）、原因、操作人和时间。",
            ] },
          ],
        },
        {
          id: "console-storage",
          title: "消息存储与保留期",
          blocks: [
            { type: "p", text: "近期会话的消息存放在数据库中。关闭较久的会话会自动移入对象存储（附件存储桶），每个会话一个压缩文件，因此无论平台运行多久，数据库体积都保持稳定。坐席和访客无感知：历史记录、搜索结果和附件下载都会透明地读取归档。" },
            { type: "table", head: ["运行时设置", "默认值", "含义"], rows: [
              [[c("archive.hot_days")], "90", "会话关闭多少天后移入归档（7–3650）"],
              [[c("archive.retention_months")], "0", "会话关闭多少个月后彻底删除会话、消息、附件和归档；0 表示永久保留（0–600）"],
            ] },
            { type: "list", items: [
              "归档每分钟在一个副本上运行，从最早的会话开始。先写入副本、读回并校验，校验通过后才删除数据库中的行。",
              "推送过期且通话结束后，会话才会归档。工单未解决的会话永远不会被删除。",
              "搜索覆盖全部会话标题，以及热数据期内的消息正文。超过 3 秒的搜索只返回标题匹配的结果，并会提示。",
              ["归档需要对象存储（", c("IM_S3_ENDPOINT"), "）。未配置时，所有消息都保留在数据库中。"],
            ] },
            { type: "note", tone: "warning", text: "超过保留期的删除无法撤销。设置前请先与各租户确认其数据保护要求。" },
          ],
        },
      ],
    },
    {
      id: "spring-boot",
      title: "Spring Boot 接入指南",
      intro: [
        { type: "p", text: ["本指南把 Spring Boot 3 后端（Java 17+）接入 Mercury。后端每次调用都用自己的私钥签一个短时断言，Mercury 用你的公钥验证。商家、队列、员工都不需要逐个登记：断言第一次提到它们时自动创建。完整接口见 ", a("API 参考", "/docs"), "。"] },
      ],
      sections: [
        {
          id: "spring-prerequisites",
          title: "准备",
          blocks: [
            { type: "list", items: [
              "一对 RSA 密钥（2048 位或以上），保存在密钥管理系统中。只有你的后端持有私钥。",
              ["后端提供一个公开地址，以 JWKS 格式发布公钥；在每个 Mercury 副本上把 ", c("IM_PLATFORM_JWKS_URL"), " 设为这个地址。服务端只需要这一项。"],
              "组织 ID：文本形式的雪花 ID 可以直接用。商家、代理、物业管理处和队列都不需要预先登记。",
            ] },
            { type: "code", sample: s.platformEnv, caption: "Mercury" },
          ],
        },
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
            { type: "p", text: ["每次调用都签一个新断言：", c("aud"), " 为 ", c("7link-im"), "，有效期不超过 5 分钟，", c("jti"), " 唯一且只被接受一次。", c("tenant"), " 写明组织及其上级，层级不限；", c("type"), " 是你自己的类型标签。"] },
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
              "确定组织：商家，或平台本身，并带上它的上级链。",
              ["商家成员向平台咨询时，先检查其代表该商家的权限，再把商家放在 ", c("org"), " 中发送。"],
              ["商家员工发送员工断言，带名称、", c("role"), "（", c("agent"), " 或 ", c("admin"), "）、", c("position"), " 和 ", c("queues"), "。账号、队列和成员关系随之生成。"],
              "只返回令牌、过期时间和客服地址。",
            ] },
            { type: "code", sample: s.supportController },
          ],
        },
        {
          id: "spring-logout",
          title: "退出时撤销",
          blocks: [
            { type: "code", sample: s.logoutHandler },
            { type: "note", tone: "note", text: ["", c("revoke"), " 断言带 ", c("target"), "（", c("requester"), " 或 ", c("staff"), "）、", c("sub"), "，商家成员代表商家时再带 ", c("org"), "。它会结束所有副本上的会话和连接。被撤销的员工保持停用，直到下一次 ", c("staff"), " 断言。商家退出时，发送 ", c("disabled"), " 为 true 的 ", c("tenant"), " 断言；它下面的组织一并停止，数据保留。"] },
          ],
        },
        {
          id: "spring-errors",
          title: "错误与重试",
          blocks: [
            { type: "table", head: ["状态码", "含义", "处理"], rows: [
              ["400", "声明无效：ID、标签或名称超出范围，队列太多，或上级链成环", "修正声明，不要重试"],
              ["401", "签名错误、未知密钥、受众错误、已过期，或 jti 已用过", "检查时钟和密钥 ID，重新签发断言"],
              ["403", "该组织或其上级已停用", "恢复之前不要重试"],
              ["503", "Mercury 取不到你的 JWKS，且没有缓存的公钥", "退避重试，检查 JWKS 地址是否可达"],
              ["5xx", "服务不可用", "最多重试 3 次，每次签发新断言"],
            ] },
            { type: "p", text: "同一个人重复开会话是安全的：身份和历史记录保持不变。" },
          ],
        },
        {
          id: "spring-rotation",
          title: "密钥轮换",
          blocks: [
            { type: "p", text: "轮换不需要重启任何一方。" },
            { type: "steps", items: [
              ["生成新密钥和新的 ", c("kid"), "，在 JWKS 中同时发布新旧两把公钥。"],
              ["改用新密钥签名。Mercury 遇到未知 ", c("kid"), " 会重新获取 JWKS。"],
              "5 分钟后旧密钥签的断言都已失效，从 JWKS 中删除旧公钥。",
            ] },
          ],
        },
        {
          id: "spring-client-side",
          title: "从客户端打开客服",
          blocks: [
            { type: "p", text: ["最简单的方式是把令牌放在地址的片段里打开客服页面。片段不会发给服务器，页面会把它从地址栏移除。员工用 ", c("#staff="), " 打开工作台，管理员用 ", c("/console.html#staff="), " 打开控制台。"] },
            { type: "code", sample: s.frontendOpen },
            { type: "p", text: ["也可以嵌入 Web SDK 自行驱动会话。请通过网关在客服域名下提供 ", c("/v1"), " 和 ", c("/connection"), "。"] },
            { type: "code", sample: s.sdkOpen },
            { type: "p", text: "Android 和 iOS 客户端把会话传给 SDK 的认证方法，或用 resumeRequester 校验令牌。" },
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
        {
          id: "spring-legacy",
          title: "旧的租户密钥",
          blocks: [
            { type: "p", text: ["使用 ", c("IM_REQUESTER_CONFIG"), " 和 ", c("POST /v1/tenants/{slug}/requester-sessions"), " 的部署继续可用，两种方式可以服务同一个租户。新的接入请使用断言：没有逐个商家的密钥、文件或重启。"] },
          ],
        },
      ],
    },
    {
      id: "clients",
      title: "各端接入",
      intro: [
        { type: "p", text: "所有客户端都用同一个服务地址和同一套令牌。访客令牌由你的后端换取（见 Spring Boot 接入指南），匿名访客用租户标识直接开启。各端只负责界面，消息、排队、机器人、通话信令和附件规则都在服务端统一执行。" },
      ],
      sections: [
        {
          id: "clients-matrix",
          title: "各端一览",
          blocks: [
            { type: "table", head: ["端", "谁用", "怎么接入", "实时", "离线提醒"], rows: [
              ["Web 工作台", "坐席、管理员", ["浏览器打开服务地址，账号登录"], "WebSocket（JSON）", "—"],
              ["Web / H5 访客页", "顾客、商家", ["打开 ", c("support_url#requester=令牌"), "，无需开发"], "WebSocket（JSON）", "—"],
              ["自研 Web / H5 界面", "顾客、商家", [c("@sevenlink/support-sdk"), "（TypeScript）"], "WebSocket（JSON）", "—"],
              ["Android", "顾客、商家、坐席", ["Kotlin SDK（AAR）"], "WebSocket（Protobuf）", "FCM"],
              ["iOS", "顾客、商家、坐席", ["Swift Package ", c("SevenLinkSupport")], "WebSocket（Protobuf）", "APNs、PushKit 来电"],
              ["桌面（Windows、macOS、Linux）", "坐席", ["Electron 外壳加载 Web 工作台"], "同 Web", "—"],
              ["你的后端", "—", ["REST + 签名断言，见 Spring Boot 接入指南"], "—", "—"],
            ] },
          ],
        },
        {
          id: "clients-rules",
          title: "各端共同的规则",
          blocks: [
            { type: "list", items: [
              ["实时通道只推 ", c("{\"type\":\"sync\"}"), " 信号，不推内容。收到信号、连接成功或重连后，用最后处理的序号拉取 ", c("history(after = 序号)"), "，按序号去重。"],
              "创建会话、发消息、传附件都带请求键（UUID）。网络重试必须复用同一个键，服务端保证只写一次。",
              ["访客令牌有效期 1 小时。过期前由你的后端重新换取；同一租户 + kind + subject + shop 得到同一访客和全部历史。"],
              "处理完新消息后上报已读序号，对方会看到“已读”。",
              "附件单个不超过 10 MiB；语音支持 WebM、Ogg、MP4、MP3、WAV、AAC。",
              "应用进入后台时关闭实时监听，回到前台重新监听并补拉；推送只负责唤醒提醒。",
            ] },
          ],
        },
        {
          id: "clients-web",
          title: "Web 与 H5",
          blocks: [
            { type: "list", items: [
              ["最快方式：后端换到令牌后打开 ", c("support_url"), "，把令牌放在 URL 的 ", c("#requester="), " 片段里（片段不会发到服务器日志）。商品信息用 ", c("item_*"), " 参数带上。"],
              ["自研界面：用 TypeScript SDK。在 ", c("web"), " 目录运行 ", c("npm run build:sdk"), "，再在 ", c("web/sdk"), " 运行 ", c("npm pack"), "，前端安装生成的 .tgz。"],
              ["SDK 的 ", c("pageContext()"), " 自动上报页面、来源、语言和时区，坐席在访客面板看到。"],
            ] },
            { type: "p", text: ["代码示例见 ", a("从客户端打开客服", "#spring-client-side"), "。"] },
          ],
        },
        {
          id: "clients-android",
          title: "Android",
          blocks: [
            { type: "list", items: [
              ["要求 JDK 17、Android SDK 36。构建 ", c(":sdk:assembleRelease"), " 得到 AAR，应用同时依赖 ", c("centrifuge-java 0.8.1"), "。"],
              "SDK 调用是同步的，放到工作线程执行；watch 回调在 Centrifuge 线程，更新界面要切回主线程。",
              ["来电和消息提醒用 FCM：把 ", c("google-services.json"), " 放进应用，登录后调用 ", c("registerDevice"), "。"],
            ] },
            { type: "code", sample: s.androidClient },
          ],
        },
        {
          id: "clients-ios",
          title: "iOS",
          blocks: [
            { type: "list", items: [
              "要求 Xcode 26.1、Swift 6.2，iOS 16 或 macOS 13 起。在 Xcode 添加本地 Swift Package（ios 目录），链接 SevenLinkSupport。",
              "前台持有 watch() 返回的对象，进入后台调用 close()，回到前台重新 watch 并补拉。",
              ["消息提醒用 APNs，来电用 PushKit + CallKit：登录后调用 ", c("registerDevice"), "，服务端 APNs 配置使用同一 Bundle ID。"],
            ] },
            { type: "code", sample: s.iosClient },
          ],
        },
        {
          id: "clients-desktop",
          title: "桌面",
          blocks: [
            { type: "p", text: ["桌面版是加载 Web 工作台的 Electron 外壳，和浏览器功能一致，开启沙箱和上下文隔离。设置 ", c("IM_DESKTOP_URL"), " 指向部署地址，在目标系统上运行 ", c("npm run package"), " 生成安装包。"] },
            { type: "code", sample: s.desktopClient },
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
              ["发信：邮箱的 ", c("outbound"), " 对象（", c("url"), "、", c("token"), "、", c("message_id_domain"), "）将坐席回复发送到网关。工作台显示已排队、网关已接收或投递失败；最终投递和退信由网关处理。"],
            ] },
            { type: "code", sample: s.mailConfig },
          ],
        },
        {
          id: "channels-push",
          title: "移动端通知",
          blocks: [
            { type: "p", text: ["将 ", c("IM_PUSH_CONFIG"), " 设置为推送服务配置文件的路径。APNs 使用 ", c("key_file"), "、", c("key_id"), "、", c("team_id"), "、", c("topic"), " 和 ", c("sandbox"), "；如需后台来电，请开启 ", c("pushkit"), "。FCM 使用 ", c("credentials_file"), " 和 ", c("project_id"), "。客户端使用已登录会话注册设备令牌。"] },
            { type: "code", sample: s.pushConfig },
          ],
        },
        {
          id: "channels-calls",
          title: "语音通话",
          blocks: [
            { type: "p", text: ["设置 ", c("IM_AGORA_APP_ID"), " 和 ", c("IM_AGORA_APP_CERTIFICATE"), " 即可为所有租户启用语音。需要多个服务商或版本时，改为把 ", c("IM_RTC_CONFIG"), " 设为 RTC 配置文件的路径；所有副本使用同一份文件，并保留旧的服务商版本，直到其通话结束。"] },
            { type: "code", sample: s.rtcConfig },
            { type: "p", text: "来电最多振铃 45 秒，接通的通话最长可持续两小时，加入凭证最长有效两分钟。没有语音时，文字聊天和工单照常可用。" },
          ],
        },
      ],
    },
    {
      id: "monitoring",
      title: "监控与指标",
      sections: [
        {
          id: "monitoring-setup",
          title: "指标端点",
          blocks: [
            { type: "p", text: ["设置 ", c("IM_METRICS_ADDR"), " 后，会在独立的内部监听地址上通过 ", c("/metrics"), " 提供 Prometheus 指标。公网网关不会代理它；请直接抓取每个副本。", c("/livez"), " 和 ", c("/readyz"), " 是健康检查接口。"] },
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
              [[c("http_server_response_size_bytes")], "histogram", "method, route, status", "响应大小（分桶为 128 × 2ⁿ）"],
              [[c("im_http_request_duration_seconds")], "histogram", "operation, status", "按 OpenAPI 操作统计的 API 请求耗时"],
              [[c("im_dependency_up")], "gauge", "dependency", "最近一次依赖探测是否成功"],
              [[c("im_realtime_outbox_pending")], "gauge", "—", "共享 outbox 的积压量（取各副本最大值）"],
              [[c("im_realtime_outbox_oldest_seconds")], "gauge", "—", "outbox 中最早条目的存在时长"],
              [[c("im_realtime_outbox_sample_up")], "gauge", "—", "最近一次 outbox 采样是否成功"],
              [[c("im_websocket_connections")], "gauge", "—", "该副本上已认证的实时连接数"],
              [[c("im_websocket_limited_total")], "counter", "—", "因限制被拒绝的握手、连接和命令数"],
              [[c("im_websocket_disconnects_total")], "counter", "code", "按协议代码统计的实时断开次数"],
              [[c("im_websocket_tenant_connections")], "gauge", "tenant", ["每个租户的连接数，仅在开启 ", c("metrics.tenant_labels"), " 时提供"]],
            ] },
            { type: "p", text: [c("route"), " 标签是路由模式，例如 ", c("/v1/conversations/{id}"), "，或 ", c("unmatched"), "；绝不会是原始路径。同时还会导出 Go 运行时、进程和 MySQL 连接池指标。5xx 错误率："] },
            { type: "code", sample: s.errorRatio },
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
              ["启动时 “migrate database” 失败", ["每个副本启动时会执行待处理的迁移。如果数据库账号没有改表权限，请设置 ", c("IM_AUTO_MIGRATE=off"), "，并用有权限的账号执行 ", c("7link-im migrate"), "。"]],
              [[c("platform/sessions"), " 返回 401"], ["签名、密钥 ID、受众或有效期不对，或 jti 已用过。请检查服务器时钟，并确认 ", c("IM_PLATFORM_JWKS_URL"), " 提供的是后端签名所用的密钥。"]],
              ["创建会话时返回 403", ["会话已绑定某个队列，而请求指定了另一个 ", c("queue_id"), "。请省略该字段或使用已绑定的队列。"]],
              ["没有实时更新，控制台显示“实时数据不可用”", ["Redis 未配置或无法连接（", c("IM_REDIS_URL"), "）。没有 Redis 就没有实时、在线状态、已放弃判定和在线用户数据。"]],
              [[c("/docs"), " 返回 404"], ["API 文档已通过 ", c("IM_API_DOCS=off"), " 关闭。"]],
              ["刚启动后趋势图为空", "每分钟采样一次；一两分钟后才会出现第一个数据点。更早的分钟显示为空缺。"],
              ["点击“联系平台客服”没有反应", "浏览器拦截了新窗口。请允许客服站点弹出窗口。"],
            ] },
          ],
        },
      ],
    },
  ],
};

export default content;
