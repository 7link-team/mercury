# 访客信息

[English](visitor-context.md)

坐席可看到聊天会话的来源：IP 地址与大致位置、登录状态、渠道与页面或应用、咨询的商品/订单/服务，以及集成后端核实的属性。访客和坐席都能看到当前所在的租户。

## 范围

包含：

- 创建会话时服务端记录客户端 IP、User-Agent 和 Accept-Language。IP 遵循 `IM_TRUSTED_PROXY_CIDRS`。客户端未上报语言时取 Accept-Language 的首个语言标签，格式不合法则忽略。
- 可选位置：使用一个或多个 GeoIP 库，可以是静态文件（`IM_GEOIP_DB`），也可以自动下载并保持更新（`IM_GEOIP_DIR`、`IM_GEOIP_SOURCES`），见[多定位库 GeoIP](geoip.zh-CN.md)。未配置时只显示 IP。
- 客户端在 `POST /v1/conversations` 的 `context` 中上报：渠道、页面地址与标题、来源页、语言、时区、应用名称/版本/平台，以及咨询对象（类型、ID、标题、链接、价格文本，以及随[快捷回复](quick-replies.zh-CN.md)加入的商品规格：`variant_id` 和描述 `variant`）。
- 请求方会话的 `attributes` 由集成后端核实，例如会员等级。再次签发时传入则整体替换，不传则保留。
- 坐席接口 `GET /v1/conversations/{id}/context` 和 Web 工作台的访客信息面板。
- 请求方接口 `PUT /v1/conversations/{id}/context/item`（Web SDK 的 `changeConversationItem`）：请求方从另一个商品回到其未结束的会话时，用它替换商品（替换全部商品字段，未提供的字段清空），其余上下文保持不变。见[路由](routing.zh-CN.md#商品进入)。
- Android 与 iOS SDK：`ClientContext.app` 上报渠道 `app`、设备语言与时区、应用名称与版本和系统版本；`conversationContext` 读取坐席视图。
- `GET /v1/session` 返回租户名称，界面始终显示当前租户。访客表单不再预填租户，可用 `?tenant=` 预填，Web demo 可用 `?item_type=`、`?item_id=`、`?item_title=`、`?item_url=`、`?item_price=` 指定咨询对象。

不包含：实时在线状态、会话开始后的浏览轨迹、商品图片（加载客户端提供的图片会向第三方暴露坐席地址）、邮件会话。

## 规则

| 维度 | 规则 |
|---|---|
| 依据 | 服务端值来自 HTTP 请求。客户端值未经核实，界面标注为客户端上报。属性由集成后端核实，并在其签名断言中提交。 |
| 流程 | 上下文在创建会话的同一事务中写入。相同 `request_key` 的重复请求保留原上下文。之后唯一的变更是商品：会话未结束时请求方可以替换它；已结束的会话返回 409。 |
| 权限 | 坐席可读取其收件箱可见的会话：分配给自己的，或未分配、未结束且属于其所在队列或默认队列的会话。请求方和其他租户返回 404。只有会话的请求方可以替换其商品：坐席返回 403，其他请求方和其他租户返回 404。 |
| 校验 | `channel` 取 `web`、`h5`、`app`、`desktop`、`mini_program`。URL 为绝对 http/https，最多 2048 字符。页面与商品标题最多 200 字符。语言最多 35 个字母、数字或连字符。时区为有效 IANA 名称，最多 64 字符。应用名称 64、版本 32、平台 32 字符。商品类型 `product`、`order`、`service`、`other`，ID 128，价格文本 32 字符，规格 ID 128 字符，规格描述 120 字符且为单行。属性最多 12 项，名称 1–32、值 1–200 字符。文本须为有效 UTF-8 且不含控制字符。无效值返回 400 且不创建会话；替换的商品按同样规则校验。User-Agent 截断为 512 字节。 |
| 数据模型 | `conversation_contexts` 以租户和会话为主键，各值为可空列，含 `created_at` 与 `created_by`（请求方）。`requester_identities.attributes` 为可空 JSON 对象。 |
| 删除与保留 | 随会话删除（外键级联）。 |
| 隐私 | IP 与位置属于个人信息，仅本租户坐席可读，接口返回 `Cache-Control: no-store`。不得保存 IP 时设置 `IM_VISITOR_IP=off`，同时停用位置。 |
| 多语言 | 标签提供 zh-CN、en-US、ms-MY。国家名称用浏览器 `Intl.DisplayNames` 按界面语言显示，省市名称为英文。 |
| 布局 | 面板位于会话标题下方，可折叠。手机上标签与值换行，长 URL 任意断行。 |
| 存量数据 | 基线架构（`00001_schema.sql`）包含表和属性列。旧会话显示“未记录”。 |
| 兼容性 | 兼容升级，新增字段均为可选。 |
| 外部依赖 | 运营方提供的可选 MaxMind DB 格式文件。 |
| 可测试性 | Go 集成测试覆盖记录、校验、权限、属性与会话租户。SDK 测试覆盖页面上下文与 User-Agent 摘要。浏览器测试检查面板和租户标签。 |
