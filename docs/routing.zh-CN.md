# 页面地址与导航

[English](routing.md)

三个 Web 页面中的每个视图、选中的条目、编辑器和抽屉都有自己的路径地址，由 History API 维护。前进和后退逐一经过这些地址，链接可以在新标签页打开，刷新后回到同一位置和同一滚动位置。产品尚未发布，旧的文件地址和哈希地址不做兼容代码。唯一的例外是服务端把 `/console.html` 301 到 `/console`、把 `/help.html` 301 到 `/help`。

## 范围

包含：

- 客服页面与工作台（`index.html`）、运营控制台（`console.html`）和帮助中心（`help.html`）的路径地址，见下方地址表。
- 进入与恢复规则、带滚动位置恢复的前进后退、文档标题和未找到状态。
- 服务方式：Go 服务内嵌网页、Vite 开发服务器和 `vite preview`、Electron 桌面应用。
- `GET /v1/conversations/{id}`，使指向单个会话的深链接无需先加载收件箱即可打开。

不包含：

- 旧哈希地址（`#conversation=…` 等）和 `index.html` 子路径的兼容。只有上述两个 301 跳转。
- API、`/docs`、`/openapi.*`、`/connection/websocket` 或 `/readyz` 的地址变化。
- 服务端渲染。每个页面地址返回同一个 HTML 文件，由浏览器渲染视图。

## 地址表

`{id}` 是 API 返回的十进制 ID。改写地址时会丢弃未列出的查询参数。

### 客服页面与工作台（`index.html`）

| 路径 | 查询参数 | 谁 | 视图 |
|---|---|---|---|
| `/`、`/index.html` | `tenant`、`lang`、`item_type`、`item_id`、`item_title`、`item_url`、`item_price`、`item_variant_id`、`item_variant`、`item_image`、`item_field`；片段 `#handoff=<code>` | 任何人 | 入口：登录或访客表单，然后进入起始视图（见“进入与恢复”） |
| `/inbox` | `q`（搜索） | 员工 | 会话列表 |
| `/inbox/conversations/{id}` | — | 员工 | 单个会话 |
| `/tickets` | `status` = `open`、`pending` 或 `resolved` | 员工 | 工单列表 |
| `/tickets/{id}` | — | 员工 | 单个工单 |
| `/knowledge` | — | 员工 | 替换为 `/knowledge/articles` |
| `/knowledge/articles` | `q` | 员工 | 文章列表 |
| `/knowledge/articles/{id}` | — | 员工 | 单篇文章 |
| `/knowledge/articles/new` | — | 管理员 | 新建文章编辑器 |
| `/knowledge/quick-replies` | `q`、`owner` = `personal` 或 `shared` | 员工 | 快捷回复列表 |
| `/knowledge/quick-replies/{id}` | — | 员工 | 单条快捷回复 |
| `/knowledge/quick-replies/new` | — | 员工 | 新建快捷回复编辑器 |
| `/reports` | — | 管理员 | 替换为 `/reports/operations` |
| `/reports/operations` | `from`、`to`（`YYYY-MM-DD`）、`queue` | 管理员 | 运营报表 |
| `/admin` | — | 管理员 | 替换为 `/admin/staff` |
| `/admin/staff` | — | 管理员 | 管理抽屉：员工 |
| `/admin/queues` | — | 管理员 | 管理抽屉：队列 |
| `/admin/queues/{queueId}` | — | 管理员 | 管理抽屉：单个队列 |
| `/admin/schedule` | — | 管理员 | 管理抽屉：排班 |
| `/admin/capacity` | — | 管理员 | 管理抽屉：容量 |
| `/conversations` | `q` | 用户、访客 | 自己的会话 |
| `/conversations/{id}` | — | 用户、访客 | 单个会话 |
| `/conversations/new` | — | 用户、访客 | 新建会话对话框 |

- 员工打开 `/conversations/{id}` 时转到 `/inbox/conversations/{id}`；用户或访客打开 `/inbox/conversations/{id}` 时转到 `/conversations/{id}`（替换，不新增历史记录）。
- “替换为”指 `history.replaceState`，后退不会回到父路径。

### 运营控制台（`console.html`）

| 路径 | 查询参数 | 谁 | 视图 |
|---|---|---|---|
| `/console`、`/console.html`（Go 服务 301） | 片段 `#handoff=<code>` | 管理员 | 入口，然后进入上次的控制台地址或 `/console/live` |
| `/console/live` | `tenant` = slug 或 `*`，`range` = `1h`、`6h` 或 `24h` | 管理员 | 实时看板 |
| `/console/queues` | `q`、`customized=1` | 管理员 | 队列设置列表 |
| `/console/queues/{queue}` | — | 管理员 | 单个队列的编辑抽屉；`default` 表示组织默认值 |
| `/console/notifications` | `tenant`（运营方：slug 或 `*`）、`from`、`to`（`YYYY-MM-DD`）、`category` | 管理员 | 业务通知记录 |
| `/console/notifications/{id}` | 同上 | 管理员 | 单条业务通知及其目标的抽屉 |
| `/console/notifications/deliveries` | `tenant`、`from`、`to`、`state`、`channel`、`source`、`notification`、`actor`（ID） | 管理员 | 投递记录 |
| `/console/notifications/deliveries/{id}` | 同上 | 管理员 | 单条投递及其服务商尝试的抽屉 |
| `/console/notifications/audit` | `tenant`、`from`、`to`、`source`、`entity` | 管理员 | 通知审计记录 |
| `/console/notifications/usage` | `tenant`、`from`、`to`（UTC 日期）、`channel` | 管理员 | 按渠道和服务商统计的每日通知用量 |
| `/console/notifications/policy` | `tenant`（slug；为 `*` 时提示选择组织） | 管理员 | 只读展示生效的通知发送策略及其继承来源 |
| `/console/notifications/policy/edit` | — | 运营 | 在平台自身组织下编辑平台默认发送策略 |
| `/console/overview` | `q` | 运营 | 平台总览 |
| `/console/settings` | — | 运营 | 运行时设置 |
| `/console/settings/{name}` | — | 运营 | 单个运行时设置的编辑器 |
| `/console/history` | `setting`、`q` | 运营 | 设置变更历史 |
| `/console/integrations` | — | 运营 | 通知服务商配置，推送应用标签页 |
| `/console/integrations/{sms\|routes\|email\|whatsapp}` | — | 运营 | 其他服务商标签页 |
| `/console/integrations/{tab}/{name}` | — | 运营 | 单项编辑抽屉；`new` 添加推送应用或短信服务商；单例类型只有 `default` |
| `/console/integrations/{tab}/{name}/test` | — | 运营 | 编辑器上方的测试对话框 |
| `/console/integrations/changes` | `kind` | 运营 | 服务商配置的变更和测试记录 |

### 帮助中心（`help.html`）

| 路径 | 查询参数 | 谁 | 视图 |
|---|---|---|---|
| `/help`、`/help.html`（Go 服务 301） | `lang`；旧的 `#id` 片段 | 任何人 | 上次的帮助地址，否则为 `lang` 或浏览器语言的第一篇文章；`#id` 打开包含该文章或章节 ID 的文章 |
| `/help/{locale}` | — | 任何人 | 第一篇文章 |
| `/help/{locale}/{article}` | 片段 `#section` | 任何人 | 单篇文章，滚动到该章节标题 |

`{locale}` 为 `zh-CN`、`en-US` 或 `ms-MY`。文章和章节 ID 是 `web/src/help/*.ts` 中的 `id` 字段，三种语言相同；例如 `/help/en-US/integration-principle` 和 `/help/zh-CN/spring-boot`。正文中写成 `#id` 的链接在渲染文章时解析为这些路径。

## 进入与恢复

1. 先兑换 `#handoff=<code>`，并从地址中移除（`replaceState`）。交接码只能用一次，一分钟内有效。
2. 明确的深链接（入口以外的任何路径）在登录后保留。
3. 带 `item_*` 上下文的入口不会被上次的位置覆盖：用户进入商品会话（见“商品进入”）。
4. 否则打开上次的位置。该位置按组织和人员保存在 `localStorage` 中，且仅当该路径对此人的角色仍然有效时使用。
5. 否则进入默认视图：员工为 `/inbox`，用户和访客为 `/conversations`，控制台为 `/console/live`。
6. 退出登录后回到 `/`。记住的位置从不在人员或组织之间共享。

## 商品进入

用户从商品页打开客服（`/?item_type=product&item_id=…&item_title=…`，可带 `item_variant_id` 和 `item_variant`）时，按商品而不是上次的位置进入：

1. 页面列出用户的会话，打开会话所绑定队列中（未绑定时为任意队列）最近的未结束聊天会话 `/conversations/{id}`。没有时打开 `/conversations/new`，主题设为商品标题；创建后打开新会话，并把商品记录为其上下文。
2. 继续的未结束会话会通过 `PUT /v1/conversations/{id}/context/item` 指向该商品，每次页面加载一次，坐席因此能看到用户回来时所看的商品。
3. 输入框上方的“正在咨询”栏显示商品的图片、标题、价格和规格状态：规格完整时为已选的值（“白色 / L”），部分选择时为已选的值和待选的选项（“黑色 · 尺码待选”），商品目录显示该商品有规格而页面未选时为“请选择规格”。页面未提供图片和价格时由商品目录补全。
4. 每次带商品上下文加载页面都会显示该栏。只有会话的最后一张卡片就是同一商品和规格时，或用户选择“不用了”后才隐藏；“不用了”记在 `localStorage` 中，只针对该会话、商品和规格。换一个商品或规格会再次显示。
5. “发送商品”沿用[商品目录](product-catalog.zh-CN.md)的卡片规则：规格完整时直接发送；规格不完整或没有规格时打开规格选择；目录关闭时按页面卡片原样发送。

启动参数按标签页保存在 `sessionStorage` 中，刷新 `/conversations/{id}` 时商品仍在。

## 前进、后退与滚动

- 打开视图、条目、编辑器、抽屉或对话框时新增一条历史记录；关闭时回到上一条记录。手机上列表和详情是两条记录，从会话后退会显示列表。
- 选择筛选条件或标签页、提交搜索时新增一条记录，后退回到之前的筛选。在边输入边搜索的框中输入（控制台的队列和历史）以及清除搜索时替换当前记录。
- `history.scrollRestoration` 为 `manual`。离开当前记录前，列表、消息记录和帮助文章的滚动位置保存在该记录的 `history.state` 中；前进、后退和刷新时，在数据显示后恢复。
- 链接是真正的 `<a href>` 元素。普通左键点击由页面处理；中键、Ctrl、Cmd 或 Shift 点击以及“在新标签页中打开”使用浏览器自身的导航。

## 标题

`document.title` 为 `<条目> · <视图> · <品牌>`，没有打开的条目时为 `<视图> · <品牌>`。条目是会话的显示名称、工单或文章标题、快捷回复标题、队列或设置名称，或帮助文章标题。`<品牌>` 是部署配置的产品名称。

## 未找到

- `index.html` 或控制台中的未知路径显示未找到页面，带一个指向 `/`（控制台为 `/console/live`）的链接。
- 此人看不到或不存在的条目，在其视图中显示现有的“不存在或已无法访问”状态；API 对两者都返回 404，因此无法区分。
- 属于其他角色的路径（例如坐席打开 `/admin/staff`）显示未找到页面。
- 未知的帮助语言或文章显示未找到状态，带一个指向帮助首页的链接。

## 服务方式

| 位置 | 规则 |
|---|---|
| 内嵌 Web 服务（`internal/httpserver/web.go`） | `/console/*` 和 `/help/*` 返回对应页面。Go 服务负责旧地址的 301 跳转、静态资源和工作台路径。Compose 中的 Nginx 将请求转发给服务端。 |
| Vite 开发服务器和 `vite preview`（`web/vite.config.js`） | 一个小插件实现同样的回退，开发时深链接同样可用。 |
| Electron 桌面应用 | 加载配置的 http 或 https 源，深链接经由同一服务器。 |

## API

`GET /v1/conversations/{id}`（operationId `getConversation`）返回单个会话的收件箱条目，字段和可见范围与调用者会话的收件箱列表相同。调用者看不到的会话或其他组织的会话返回 404。

`PUT /v1/conversations/{id}/context/item`（operationId `changeConversationItem`，Web SDK `changeConversationItem`）替换请求方自己未结束会话的商品，校验规则与 `POST /v1/conversations` 中的商品相同。坐席返回 403，其他请求方和组织返回 404，已结束的会话返回 409。见[访客上下文](visitor-context.zh-CN.md)。

## 评审维度

| 维度 | 结论 |
|---|---|
| 依据 | `web/src/main.ts`、`web/src/console.ts` 和 `web/src/help.ts` 中现有的视图及其状态；`web/src/main.ts` 中的交接码兑换；`GET /v1/session` 返回的角色；`internal/support` 中的收件箱可见规则；`web/src/help/*.ts` 中的文章和章节 ID。 |
| 范围 | 见“范围”。 |
| 上线 | 随 Web 客户端和网关镜像一起发布。没有开关。 |
| 流程 | 转换即各视图的链接和操作；每次按上文新增或替换一条记录。对角色无效或未知的路径显示未找到；无法加载的条目显示不存在状态。改写路径的守卫（父路径、员工与用户的会话路径）使用替换，后退不会循环。 |
| 异常 | 交接码过期或已使用：现有的登录错误，然后显示入口表单。在深链接上未登录：显示登录表单，登录后进入深链接。记住的位置已失效：进入默认视图。过长的查询值截断到其上限。`localStorage` 不可读：没有记住的位置。 |
| 审计 | 无。导航不做记录。 |
| 删除与保留 | 记住的位置保存在浏览器 `localStorage` 中，直到被覆盖或站点数据被清除。服务端不保存任何内容。 |
| 访问控制 | 地址从不授予访问权限。API 按会话的组织和角色判断每个条目，否则返回 404。记住的位置按组织和人员区分。 |
| 计算 | 无。 |
| 模式 | 列表、查看、新建和编辑模式各有地址表中列出的路径。 |
| 字段依赖 | `from` 和 `to` 必须是有效的 `YYYY-MM-DD` 日期；无效值被丢弃，使用报表的默认值。`owner` 默认显示全部快捷回复。`range` 默认 `1h`。控制台的 `tenant` 默认为本人所在组织。 |
| 状态操作 | 除导航外无。离开有未保存修改的编辑器时沿用该编辑器现有的行为。 |
| 校验 | 路径段最多 100 个字符且为有效的百分号编码，否则或段数过多时视为未找到。不存在的 `{id}` 显示不存在状态。查询文本会去除首尾空白并截断到上限（`q` 和 `queue` 64 个字符，`tenant` 100 个字符）。`status`、`owner`、`range` 和 `customized` 只接受列出的值，其他值被丢弃。`{locale}` 为三种语言之一。`{queue}` 为 `default` 或 ID；`{name}` 为设置目录中的设置名称。 |
| 数据模型 | 无。 |
| 时间审计 | 无。 |
| 索引 | 无。`GET /v1/conversations/{id}` 按主键读取。 |
| DDL | 无。 |
| 本地化 | 未找到文案和标题提供 zh-CN、en-US 和 ms-MY。路径和查询参数名不翻译。 |
| 配置 | 无。标题中的品牌使用现有的部署配置。 |
| 状态 | 正在加载深链接条目；未找到；不存在或已无法访问；未登录。 |
| 对核心流程的影响 | 三个页面的导航。登录后继续进入请求的地址。 |
| 对现有数据的影响 | 无。 |
| 外部依赖 | 无。 |
| 兼容性 | 页面地址强制升级：不再读取旧哈希地址。`/console.html` 和 `/help.html` 通过 301 继续可用。集成方继续打开 `/#handoff=<code>` 和 `/console#handoff=<code>`。 |
| 冲突 | 记住的位置从不覆盖深链接或带商品上下文的入口。 |
| 可测试性 | `web/test/routes.mjs` 解析并序列化地址表中的每个路径，包括父路径替换、角色互换、无效 ID 和被丢弃的查询值。Go：`getConversation` 对可见会话返回收件箱条目，对其他组织或调用者可见范围以外的会话返回 404。浏览器：登录后进入深链接、在列表、条目和抽屉间前进后退、刷新后恢复滚动位置、在新标签页打开，以及经 Nginx 的 301 跳转。 |
| 验收追溯 | 地址表的每一行对应一个 `web/test/routes.mjs` 用例；进入、滚动和未找到规则对应上述浏览器检查。没有 Figma 设计稿；除未找到状态外没有新界面。 |
| 响应式交付 | 桌面和平板上列表与详情并排显示，每个选中条目一个地址。手机上一次只显示其中之一，列表和详情是两条历史记录。未找到页面在所有宽度下都是单列。 |
| 精度 | 内容渲染后，滚动位置恢复到保存的像素偏移：列表和文章从顶部计算，消息记录从底部计算；内容较短时停在末尾。 |
