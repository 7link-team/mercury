# 快捷回复

[English](quick-replies.md)

坐席每天要多次回答相同的问题。快捷回复是坐席插入输入框、不必重复输入的文本。组织维护一套共享回复，每位坐席也可以保存自己的回复。回复可以针对某个商品规格、某个商品、某个队列或整个组织；打开会话时，最贴近的回复排在最前。接入平台可以让共享回复与自己的商品库或常见问题保持一致。

用户于 2026-12-10 确认的决定：

1. **归属。** 共享回复属于组织，由组织管理员维护。任何坐席都可以保存只有自己能看到的个人回复。坐席不能修改共享回复。
2. **适用范围与排序。** 回复适用于某个商品（按客户端在会话上下文中上报的商品 ID 匹配）、某个队列或整个组织。打开会话时依次列出商品回复、队列回复、通用回复；同一级别内个人回复在前，再按使用次数从多到少，再按标题。
3. **平台同步。** 平台按自己的外部键幂等地新增或更新共享回复，并可按键删除。授权使用现有断言获得的管理员员工会话（`POST /v1/platform/sessions`，`act` 为 `staff`，`role` 为 `admin`）。每次最多 100 条。
4. **从会话保存与使用记录。** 坐席可用客户端提供的文本（客户端从已发送消息预填）创建个人回复，管理员可创建共享回复。`POST /v1/quick-replies/{id}/use` 记录一次插入以及时间和操作人；用于排序，并保留为日后的学习信号。本次不做 AI。
5. **规格（同日追加）。** 商品有规格（SKU，例如颜色、尺码）。回复也可以针对某商品的一个规格：适用范围恰好是以下之一：规格（`item_id` + `variant_id`）、商品（`item_id`）、队列、组织。会话上下文携带客户咨询的规格（`item.variant_id`、`item.variant`）。排序为规格、商品、队列、通用。某规格的回复绝不出现在同一商品的其他规格上；商品级回复对该商品所有规格都显示。商品卡片和商品目录是另一个尚未决定的事项，不在本次范围内。

## 范围

包含：

1. `quick_replies` 表，以及上下文列 `conversation_contexts.item_variant_id` 和 `item_variant`（迁移 `00002_quick_replies.sql`）。
2. `/v1/quick-replies` 下的接口（见[接口](#接口)）：带排序、搜索、所有者筛选和游标分页的列表；读取单条；新建；按修订号编辑；删除；记录使用；按外部键批量同步与删除。
3. `ContextItem.variant_id`（最多 128 个字符）和 `ContextItem.variant`（最多 120 个字符），与其他上下文字段一起保存，坐席看到的是未验证信息。
4. Web SDK 类型与方法（`quickReplies`、`quickReply`、`createQuickReply`、`updateQuickReply`、`deleteQuickReply`、`useQuickReply`、`syncQuickReplies`、`deleteSyncedQuickReplies`），辅助函数 `quickReplyText` 与 `fillQuickReply`，`pageContext` 保留规格字段。
5. OpenAPI（标签“Quick replies”；同步操作归入“Integration”，附 Spring Boot 与 curl 示例）、帮助中心（业务后端 → 组织、队列与上下文 → 从商品库同步快捷回复，三种语言）、`docs/features`。

不包含：

- Web 工作台以外的客户端。Web 工作台界面见[界面](#界面)。
- Android 与 iOS SDK，后续补充规格字段和快捷回复调用。
- AI 推荐或基于使用次数的学习、规格商品卡片、商品目录、导入导出文件、文件夹或标签、把个人回复共享出去（改由管理员创建共享副本）、回复中的附件。

## 上线

- 迁移 `00002_quick_replies.sql` 只新增一张表和两个可空列。服务启动时自动执行（或运行 `7link-im migrate`）；上一版本的程序会忽略新列，滚动升级可行。
- 无设置、无开关。服务运行新版本后所有组织即可使用该接口。
- 现有会话没有规格（`NULL`），只匹配商品、队列和通用回复。

## 流程

回复没有状态字段，其生命周期如下：

| 从 | 操作 | 到 | 操作人 |
|---|---|---|---|
| — | 新建（`POST /v1/quick-replies`） | 存在，修订号 1 | 任意坐席（个人）；管理员（`shared: true`） |
| — | 用新键同步 | 存在，修订号 1，设置 `external_key` | 管理员会话 |
| 存在 | 编辑（`PATCH`，当前修订号） | 存在，修订号 + 1 | 所有者（个人）；管理员（共享） |
| 存在 | 同一键、内容不同的同步 | 存在，修订号 + 1 | 管理员会话 |
| 存在 | 同一键、内容相同的同步 | 不变，修订号不变 | 管理员会话 |
| 存在 | 使用（`POST .../use`） | 存在，`use_count` + 1，修订号不变 | 能看到它的任何人 |
| 存在 | 删除或按键删除 | 消失（物理删除） | 所有者（个人）；管理员（共享） |

拒绝的转换：

- 用过期修订号编辑：409。客户端重新读取（`GET /v1/quick-replies/{id}`）后重试。
- 坐席编辑或删除共享回复：403。操作其他坐席的个人回复或其他组织的回复：404，视同不存在。
- 修改所有者，或把个人回复变为共享：接口不支持。由管理员用相同文本创建共享回复。
- 请求方（客户、访客、商家成员）调用任何快捷回复操作：403。

## 计算

针对会话的排序，在调用者可见（共享回复和自己的回复）且适用于该会话的回复上，从前到后：

1. 级别：规格（0）、商品（1）、队列（2）、组织（3）。
2. 个人在共享之前。
3. `use_count` 从多到少。
4. `title`，按列的排序规则（`utf8mb4_0900_ai_ci`：忽略大小写和重音）。
5. `id` 从小到大，使顺序完全确定，分页不会重复或遗漏。

回复适用于会话的条件：`queue_id` 为空或等于会话的队列，并且 `item_id` 为空，或等于上下文商品 ID 且 `variant_id` 为空或等于上下文规格 ID。上下文咨询对象的 `type` 为 `product` 或未填写时才算商品；订单、服务或其他对象不匹配任何商品回复。商品 ID 与规格 ID 按客户端上报的原样精确比较（二进制排序规则）。

不带 `conversation_id` 时，按同样顺序列出所有可见回复。

`use_count` 每次调用加 1，到 4,294,967,295（`INT UNSIGNED`）后保持不变。

不涉及金额或税费。

## 接口

```http
GET    /v1/quick-replies?conversation_id=&q=&owner=personal|shared&cursor=&limit=30   listQuickReplies
GET    /v1/quick-replies/{id}                                                         getQuickReply
POST   /v1/quick-replies                                                              createQuickReply
PATCH  /v1/quick-replies/{id}                                                         updateQuickReply
DELETE /v1/quick-replies/{id}                                                         deleteQuickReply
POST   /v1/quick-replies/{id}/use                                                     useQuickReply
PUT    /v1/quick-replies/external                                                     syncQuickReplies
POST   /v1/quick-replies/external/deletions                                           deleteSyncedQuickReplies
```

请求与响应示例见英文版[接口](quick-replies.md#api)。`PATCH` 和 `use` 返回回复本身，`DELETE` 返回 `{"completed": true}`，同步返回每条的 `external_key`、`id` 和 `outcome`（`created`、`updated`、`unchanged`），按键删除返回 `{"deleted": n}`。

### 占位符

文本可以包含 `{customer_name}`、`{agent_name}`、`{product_title}` 和 `{organization_name}`。服务端原样保存，只检查每个花括号都属于这四个之一。客户端在坐席把回复插入输入框时，用界面上已有的信息替换：访客面板中的请求方姓名、坐席自己的显示名、上下文商品标题、`GET /v1/session` 中的组织名称。没有值的占位符保留在文本中，坐席发送前能看到并修改。Web SDK 的 `fillQuickReply(text, values)` 完成替换；`quickReplyText(reply, locale)` 按会话语言取文本，其次英文，再其次第一个已填写的语言。

## 界面

已在 Web 工作台实现（`web/src/quick-replies.ts`；没有 Figma 设计稿）：

- **输入框。** 输入框工具栏中的闪电按钮，或在空消息开头输入 `/`，打开按当前会话排序的回复面板（`GET /v1/quick-replies?conversation_id=…&limit=100`）。宽屏为输入框上方的弹出面板，手机为底部面板；只对分配给自己且未结束的在线会话显示。输入（`/` 之后或面板搜索框）按标题、指令和内容筛选；第一页不是全部时，200 毫秒后以 `q` 交给服务端搜索。方向键移动，回车插入，Esc 关闭并把焦点还给输入框。每行显示标题、级别标记（此规格、此商品、队列名、通用）、自己的回复另标“个人”、指令和两行预览。面板中显示加载中、出错（可重试）、没有回复（管理员可前往管理）和没有匹配。
- **插入。** 按会话语言取文本（`quickReplyText`）并替换占位符：`{customer_name}` 取会话上下文或请求方姓名，`{agent_name}` 取 `GET /v1/session` 的 `name`（坐席显示名，未设置时为登录名），`{product_title}` 取上下文商品标题（仅商品），`{organization_name}` 取会话所属组织名称。没有值的占位符被去掉。文本插入光标处（或替换 `/查询`），不会自动发送；插入后超过 4000 个字符时拒绝插入。消息发送后再为每条插入的回复调用 `use`。
- **知识库视图。** 与“文章”并列的“快捷回复”页签列出可见回复，支持归属筛选（全部、个人、共享）、搜索和加载更多，可新建、编辑、删除标记为 `editable` 的回复（删除需确认）。同步的回复提示下次同步会覆盖修改；坐席只读查看共享回复。修订号过期（409）时载入最新内容并请坐席重新修改。
- **已发送消息。** 坐席自己发送的文字消息上有“存为快捷回复”，打开含文本、语言和当前会话可选范围（整个组织、此队列、此商品、此规格）的表单。坐席保存个人回复；管理员还可以共享。

## 评审维度

| 维度 | 结论 |
|---|---|
| 依据 | 上述用户决定。项目来源：`internal/support/visitor_context.go` 中的 `ContextItem`（ID 最多 128 个字符，用 `plainText` 过滤）；`internal/support/queue_experience.go` 中的 `ReplyText`（每种语言 500 个字符，因此另建键相同、上限 2,000 的类型）；`knowledge.go` 与 `shifts.go` 在修订号过期时返回 409；`inbox.go` 的游标分页；`platform.go` 中的 `ensureQueue` 按名称首次使用时创建队列；员工断言可签发 `role` 为 `admin` 的会话；`rate.go` 中的 `countRequest` 是共用的每分钟限流；`http.go` 中的 `secured` 把请求体限制为 32 KiB。 |
| 范围 | 见[范围](#范围)。 |
| 上线 | 见[上线](#上线)。 |
| 流程 | 见[流程](#流程)。 |
| 异常 | 没有回复：`{"items": []}`。会话没有咨询对象，或对象是订单、服务、其他：只有队列回复和通用回复。会话没有队列：没有队列回复。坐席看不到的会话（其他坐席的、从未分配给自己的已关闭会话、自己不在的队列、其他组织的）：404。未知队列 ID 或其他组织的队列：404。会话语言没有文本：客户端回退到英文，再到任一已填写的语言。大列表：每页 1–100 条（默认 30），游标不透明；格式错误的游标返回 400。最长值：标题 80，每段文本 2,000，因此 100 条、每条三段 2,000 个 4 字节字符的批量（2.4 MB）在 3 MiB 同步请求体之内。使用次数到上限后保持不变。达到限流：429 并带 `Retry-After`。 |
| 审计 | 每行记录 `created_at`/`created_by`、`updated_at`/`updated_by`（内容编辑和同步更新）、`last_used_at`/`last_used_by`，以及 `revision`（内容变化）。同步写入记录平台会话中的管理员 actor，其平台 subject 标识集成方。删除为物理删除，不留行；请求出现在 HTTP 访问日志和指标中（操作 `deleteQuickReply` 或 `deleteSyncedQuickReplies`）。 |
| 删除与保留 | 由所有者（个人）或管理员（共享）物理删除，或按外部键删除。不会自动过期。坐席被停用或撤销后其个人回复保留，人员恢复后重新可见。回复不进入会话归档，也不参与保留期清理。产品中无法删除队列，因此队列外键不会阻塞。 |
| 访问控制 | 客户端：任何持有 Bearer 会话的员工客户端；请求方返回 403。角色：坐席可列出、读取和使用共享回复与自己的回复，并新建、编辑、删除自己的回复；管理员还可新建、编辑、删除共享回复并调用同步操作。租户：组织取自会话；其他组织的回复、会话和队列返回 404。数据：个人回复只有所有者可见，管理员也看不到（404）。店铺：每个店铺是独立组织，回复互相隔离。 |
| 计算 | 见[计算](#计算)。 |
| 模式 | 列表：输入框面板（按会话排序）和管理页签（所有者筛选、搜索、分页）。新建：标题、文本、指令、适用范围，管理员另有“共享”。编辑：相同字段；所有者和外部键不可改。查看：`GET /v1/quick-replies/{id}`，用于 409 之后重新读取。限制：`editable` 为 false 时界面隐藏编辑和删除；服务端始终强制校验。 |
| 字段依赖 | `shared` 需要管理员。`queue_id` 与 `item_id` 最多一个；`variant_id` 需要 `item_id`；都没有则适用于整个组织。同步条目可用 `queue`（名称，不存在时创建）代替 `queue_id`，不能同时给。`queue_id` 必须是调用者组织的队列。编辑：未给的字段保持原值；空的 `shortcut`、`queue_id`、`item_id` 或 `variant_id` 表示清除，结果仍须满足上述规则（清除 `item_id` 但保留规格返回 400）。编辑中的 `texts` 整体替换三种语言。 |
| 状态操作 | 删除：计划界面会要求确认；不可撤销（同步的回复在下次同步该键时恢复）。使用：在文本插入后调用，而不是发送时；界面忽略失败。从消息保存：打开预填的新建表单，坐席确认前不保存。失败时在表单旁显示服务端信息；409 提示重新载入。 |
| 校验 | 标题：去除首尾空白后 1–80 个字符，单行，不含控制字符和文字方向字符。文本：每种语言去除首尾空白后最多 2,000 个字符，CR LF 存为 LF，允许换行，不含其他控制字符和文字方向字符（U+202A–U+202E、U+2066–U+2069、U+200E、U+200F、U+061C），至少一种语言非空，花括号只能是 `{customer_name}`、`{agent_name}`、`{product_title}` 或 `{organization_name}`。指令：可选，`^[a-z0-9][a-z0-9-]{0,31}$`，在同一组织同一所有者内唯一（共享回复共用一个命名空间）。`item_id`、`variant_id`：最多 128 个字符，单行，规则同 `ContextItem.id`。`external_key`：`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`，组织内唯一，区分大小写。搜索 `q`：最多 100 个字符，按字面子串匹配标题、指令和各语言文本。批量：1–100 条，同一批内键不重复。上下文规格：`variant_id` 最多 128、`variant` 最多 120 个字符，单行。违反结构约束（长度、条数、`limit`）返回 422；违反规则返回 400；指令重复返回 409。 |
| 数据模型 | 见 [DDL](#ddl)。`owner_id` 为 0 表示共享，否则为坐席的 actor ID（无外键，因为 0 不是 actor）。`texts` 是键为 `zh-CN`、`en-US`、`ms-MY` 的 JSON 对象。`revision` 从 1 开始，`use_count` 从 0 开始。`conversation_contexts` 新增 `item_variant_id VARCHAR(128) NULL` 和 `item_variant VARCHAR(120) NULL`。 |
| 时间审计 | `created_at`/`created_by`、`updated_at`/`updated_by`（`updated_at` 在首次修改前为 NULL，同 `tenants.updated_at`）、`last_used_at`/`last_used_by`；所有 `_by` 均为 `BIGINT NOT NULL DEFAULT 0`（0 表示系统）。上下文新列由已有的 `conversation_contexts.created_at`/`created_by` 覆盖。 |
| 索引 | 主键 `(tenant_id, id)`。`quick_reply_shortcut (tenant_id, owner_id, shortcut)` 唯一；MySQL 唯一索引允许多个 NULL，因此无需条件索引即可实现“填写时唯一”（PostgreSQL 需要 `WHERE shortcut IS NOT NULL`，此处不用）。`quick_reply_external_key (tenant_id, external_key)` 唯一，未同步的回复同样为 NULL。自迁移 00004 起，排序直接读取已按排序规则排好的索引，组织有十条还是十万条回复，一页的开销相同：存储列 `scope_level`（0 变体、1 商品、2 队列、3 组织）与 `quick_reply_rank (tenant_id, owner_id, scope_level, use_count DESC, title)` 用于不带会话的列表和通用层级；`quick_reply_item_rank (tenant_id, item_id, variant_id, owner_id, use_count DESC, title)` 用于会话的变体和商品；`quick_reply_queue_rank (tenant_id, queue_id, owner_id, use_count DESC, title)` 用于会话的队列及指向 `support_queues` 的外键。每个层级与归属（个人、共享）是一段索引区间，从游标处最多读取一页；只合并这最多八段短区间。搜索读取相同区间，某段凑满一页即停止；几乎无匹配的搜索词会读完调用者的这些区间。 |
| DDL | 见 [DDL](#ddl)。 |
| 本地化 | 回复文本按语言保存（zh-CN、en-US、ms-MY）。接口错误详情与其他接口一样为英文 problem details。计划界面文案见[计划文案](#计划文案)，三种语言齐全；马来文最长，按钮和标记须能换行或截断并显示提示。没有缺失的源翻译。 |
| 配置 | 无运行时配置。代码中的固定上限：每批 100 条，每个组织每分钟 60 次同步或按键删除，同步请求体 3 MiB，其他请求 32 KiB，每页 1–100（默认 30）。回复是由管理员、坐席和平台随时维护的内容。枚举：`scope` 为 `variant`、`product`、`queue`、`organization`；`owner` 为 `personal`、`shared`；同步 `outcome` 为 `created`、`updated`、`unchanged`。 |
| 状态 | 默认：没有回复。未定义：某语言没有文本时按 `quickReplyText` 回退。歧义：同指令的个人回复和共享回复同时出现，个人在前；管理员对同步回复的修改保留到平台再次同步该键。 |
| 核心流程影响 | 创建会话时多保存两个可空上下文列。坐席访客面板多出 `item.variant_id` 和 `item.variant`。发送、派单、归档、保留期清理均不变。 |
| 存量数据影响 | 升级：新增 `quick_replies` 和两个可空上下文列，现有行为 NULL。回退：删除 `quick_replies` 和两列，会删除所有快捷回复和已记录的规格。 |
| 外部依赖 | MySQL 8.0.16 及以上（强制 `CHECK` 约束和 `->>` JSON 运算符；项目要求 MySQL 8.4）。无外部服务。 |
| 兼容性 | 兼容升级。只新增操作和可选字段，现有客户端不受影响。 |
| 冲突 | 两次同步同时创建同一新键会在唯一键上竞争；失败的一方整批重试（最多 3 次），之后返回 409。一批内可以在自己的回复之间移动指令（先释放要变更的指令）。管理员对同步回复的修改会被该键的下一次同步覆盖。并发编辑通过修订号返回 409。多个坐席的使用计数是单行自增，不会冲突。 |
| 可测试性 | Go：`internal/httpserver/quick_replies_test.go`（`TestQuickRepliesMySQL`，需要 MySQL）：隔离（其他组织读取、编辑、删除、使用、列表、会话均 404；其他坐席的个人回复 404；坐席编辑或删除共享回复 403；请求方 403；无令牌 401）、同一商品两个规格及另一坐席的排序、所有者筛选、对标题指令文本的忽略大小写搜索且通配符按字面处理、游标分页拼接等于完整排序、校验（长度 422、空白标题、空文本、未知占位符、多余花括号、文字方向字符、控制字符、队列与商品同时给、无商品的规格、指令格式、未知与他组织队列 404、指令重复 409）、编辑（过期修订号 409、范围移动与清除、修订号与 `updated_at`）、使用计数、同步（仅管理员、先 created 后 unchanged 且 ID 不变、按键更新保留使用次数、按名称创建队列、批内移动指令、指令冲突时全部不写入、重复与非法键、条数上限、100 条 2,000 字文本的满批）、按键删除（仅管理员、他组织删除 0 条、重复删除 0 条、100 个键）、所有者与管理员删除。`internal/support/quick_replies_test.go`：占位符、文本规则、游标编码。`visitor_context_test.go`：规格校验。Web：`web/test/sdk.mjs` 覆盖每个 SDK 调用和文本辅助函数。 |
| 验收追溯 | 决定 1 → 隔离与编辑测试。决定 2、5 → 红色和蓝色规格以及坐席 B 的排序测试。决定 3 → 同步与按键删除测试。决定 4 → 新建（个人与共享）和使用测试。计划界面没有 Figma 设计稿，属于工作台改版，标记为缺失。 |
| 响应式交付 | 随工作台改版计划：桌面（1200 px 及以上）面板贴在输入框上方，最多 8 行，列表在面板内滚动；平板（768–1199 px）同一面板与输入框等宽，行高 44 px；手机（320–767 px）为位于屏幕键盘安全区之上的底部弹层，行高 44 px，标题单行截断、内容预览两行。管理页签在桌面为表格，在平板和手机为卡片。本次未实现界面，因此没有截图。 |
| 精确性 | 上述所有上限均由服务端强制并有测试覆盖，界面部分除外（为计划）。“排序”指[计算](#计算)中的确切顺序。 |

## DDL

```sql
ALTER TABLE `conversation_contexts`
  ADD COLUMN `item_variant_id` varchar(128) DEFAULT NULL,
  ADD COLUMN `item_variant` varchar(120) DEFAULT NULL;

CREATE TABLE `quick_replies` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `owner_id` bigint NOT NULL DEFAULT '0',
  `title` varchar(80) NOT NULL,
  `shortcut` varchar(32) DEFAULT NULL,
  `texts` json NOT NULL,
  `queue_id` bigint DEFAULT NULL,
  `item_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `variant_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `external_key` varchar(128) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `revision` bigint NOT NULL DEFAULT '1',
  `use_count` int unsigned NOT NULL DEFAULT '0',
  `last_used_at` datetime(6) DEFAULT NULL,
  `last_used_by` bigint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) DEFAULT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `quick_reply_shortcut` (`tenant_id`,`owner_id`,`shortcut`),
  UNIQUE KEY `quick_reply_external_key` (`tenant_id`,`external_key`),
  KEY `quick_reply_owner` (`tenant_id`,`owner_id`,`use_count`),
  KEY `quick_reply_queue` (`tenant_id`,`queue_id`),
  KEY `quick_reply_item` (`tenant_id`,`item_id`,`variant_id`),
  CONSTRAINT `quick_reply_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `quick_reply_queue` FOREIGN KEY (`tenant_id`, `queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`),
  CONSTRAINT `quick_reply_one_scope` CHECK ((`queue_id` is null) or (`item_id` is null)),
  CONSTRAINT `quick_reply_variant_needs_item` CHECK ((`variant_id` is null) or (`item_id` is not null)),
  CONSTRAINT `quick_reply_synced_shared` CHECK ((`external_key` is null) or (`owner_id` = 0))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

回退删除该表和两列。

迁移 00004 新增 `scope_level tinyint GENERATED ALWAYS AS (CASE WHEN variant_id IS NOT NULL THEN 0 WHEN item_id IS NOT NULL THEN 1 WHEN queue_id IS NOT NULL THEN 2 ELSE 3 END) STORED`，并以上述三个排序索引替换 `quick_reply_owner`、`quick_reply_queue` 和 `quick_reply_item`；其回退恢复原索引。

## 计划文案

| 位置 | zh-CN | en-US | ms-MY |
|---|---|---|---|
| 输入框按钮 | 快捷回复 | Quick replies | Balasan pantas |
| 搜索占位 | 输入 / 后搜索标题、指令或内容 | Search title, shortcut or text | Cari tajuk, pintasan atau teks |
| 空列表 | 还没有快捷回复 | No quick replies yet | Belum ada balasan pantas |
| 无匹配 | 没有匹配的快捷回复 | No matching quick replies | Tiada balasan pantas yang sepadan |
| 级别标记 | 规格 / 商品 / 队列 / 全部 | Variant / Product / Queue / All | Varian / Produk / Baris gilir / Semua |
| 所有者筛选 | 全部 / 我的 / 共享 | All / Mine / Shared | Semua / Saya / Dikongsi |
| 个人标记 | 我的 | Mine | Saya |
| 同步提示 | 由平台维护，下次同步会覆盖修改 | Managed by the platform; the next sync replaces edits | Diurus oleh platform; penyegerakan seterusnya menggantikan suntingan |
| 从消息保存 | 存为快捷回复 | Save as quick reply | Simpan sebagai balasan pantas |
| 共享选项 | 共享给组织 | Share with the organization | Kongsi dengan organisasi |
| 删除确认 | 删除这条快捷回复？此操作无法撤销。 | Delete this quick reply? This cannot be undone. | Padam balasan pantas ini? Tindakan ini tidak boleh dibuat asal. |
| 编辑冲突 | 这条回复已被修改，请重新载入后再编辑。 | This reply was changed. Reload it and edit again. | Balasan ini telah diubah. Muat semula dan sunting lagi. |

## 与模型建议的差异

- `texts` 使用与 `ReplyText` 键相同的 `QuickReplyTexts`，因为 `ReplyText` 每种语言只允许 500 个字符，而快捷回复允许 2,000。
- 增加 `revision`，与知识库文章和员工排班一致，并发编辑返回 409。
- `updated_at` 在首次修改前为 NULL，同 `tenants.updated_at`；`created_at` 默认为当前时间。
- `item_id`、`variant_id`、`external_key` 精确比较（二进制排序规则），因为商品和平台的键是区分大小写的标识符。指令沿用表的排序规则；校验已限定为小写。
- 管理筛选参数命名为 `owner`（`personal`、`shared`），因为 `scope` 表示回复的适用范围。
- 增加 `GET /v1/quick-replies/{id}`，便于客户端在 409 后重新读取。
- 同步操作位于 `PUT /v1/quick-replies/external` 和 `POST /v1/quick-replies/external/deletions`，与平台后端调用的其他接口一样归入 Integration 标签并附示例。
- 同步条目除 `queue_id` 外还可以用 `queue` 指定队列名称；不存在时创建，与请求方和员工断言的现有行为一致。

## 待定问题

1. 被停用或撤销的坐席的个人回复会保留。是否需要在一段时间后删除？建议保留，因为平台撤销是常规操作（每次退出登录都会发生），人员通常会回来。
2. 是否禁止管理员编辑同步的回复？建议允许并显示同步提示，因为修正可能很紧急，而平台仍是数据来源。
3. 访客页应读取 `?item_variant_id=` 和 `?item_variant=`；这属于拥有 `web/src/main.ts` 的工作台与访客页改版。
