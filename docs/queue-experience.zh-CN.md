# 排队体验

[English](queue-experience.md)

等待人工客服的访客应该知道自己排在哪里、等待期间能得到帮助，而且在访客已经离开后，会话不应一直开着。本文定义访客侧的排队状态、等待期间的机器人接待、留言，以及放弃排队的自动结束。

用户在 2026-12-09 的决定：

- 访客离线 N 分钟后结束排队中的会话，结束原因为“访客放弃”。
- 排队 X 分钟后提示访客留言，会话随后转为非实时处理。
- 两个时长都可以按队列配置，平台设置默认值。
- 人工接入前，机器人发送欢迎语和排队情况，并推荐知识库文章。机器人消息有明显标识。不接入外部大模型。

## 范围

包含：

1. **访客侧排队状态。** `GET /v1/conversations/{id}/queue` 返回状态、排队位置、排队人数、预计等待时长，以及是否有坐席在接待。网页端在会话等待期间于消息上方显示排队横幅。
2. **机器人。** 每个租户有一个机器人账号（`actors.role = 'bot'`）。机器人消息的 `kind` 为 `"bot"`，客户端在旁边显示“机器人”标签。
   - **欢迎语。** 创建排队中的会话时，机器人发送欢迎语、排队位置和预计等待时长。
   - **文章推荐。** 访客在等待期间发消息时，机器人搜索租户已发布的文章，最多推荐 3 篇标题。没有匹配时不回复。
   - **人工接入。** 会话分配给坐席时，机器人发送“人工客服已接入”。
   - **留言提示。** 排队时间达到队列的留言时长后，机器人发送一次留言提示，带 `leave_message` 操作。
3. **留言。** `POST /v1/conversations/{id}/leave-message` 保存联系方式（称呼、邮箱、电话、问题说明），并把会话标记为留言（`left_message_at`）。会话留在原队列，照常分配，不会因访客放弃而被结束。坐席会看到“留言”标记，并在访客信息里看到联系方式。
4. **放弃排队。** 定时任务结束访客离线时间达到队列放弃时长的排队会话。注册了推送设备的访客除外，因为坐席回复时他们会收到通知。结束原因为 `abandoned`，机器人发送一条结束说明。
5. **队列策略。** `queue_policies` 保存每个组织的覆盖值：放弃时长、留言时长、机器人开关和自动回复。`default` 行是“本组织默认”，对未分配队列的会话生效，也作为各队列未填写项的取值。组织未填写的项使用运行时设置里的系统默认值。租户管理员在控制台“排队设置”页面编辑。
6. **多语言自动回复。** 欢迎语和“无人工客服在线”提示（无人在线时附在欢迎语后）可以分别填写中文、英文、马来文。每种语言依次取第一个有内容的：队列、本组织默认、系统默认（运行时设置中的 `queue.welcome.*` 和 `queue.offline.*`）、内置文案。其他机器人提示（排队位置、客服已接入、留言提示、结束说明）始终使用内置文案。
7. **会话语言。** 会话语言在发起时确定。客户端在 `context.locale` 中传入：用户自己选择的语言，否则为应用或设备语言。未传入时使用 `Accept-Language` 的第一个语言。不是中文（`zh*`）或马来文（`ms*`），或没有任何语言时，一律按英文。访客页传入页面上选中的语言，初始值依次取链接参数 `lang`、上次的选择、浏览器语言，最后为英文。
8. **控制台指标。** 实时看板新增最近 24 小时访客放弃数、放弃率和留言数。

不包含：

- 外部大模型，以及根据文章生成的自由回答。机器人只列出文章标题和链接。
- 通过邮件回复留言。访客留了邮箱时，坐席可以看到并跟进。把会话关联到邮件渠道需要租户邮箱，后续再做。
- Android 和 iOS SDK 的界面。SDK 的新字段和方法后续补充。在此之前，旧客户端把机器人消息显示为其他作者的普通文本。
- 接待时间。它属于访客通道（事项 16），会复用这里的留言流程。

## 上线

- 基线架构（`00001_schema.sql`）包含列和表。在定时任务运行前，现有未结束的会话不受影响。
- 平台默认值：离线 10 分钟后结束排队，排队 15 分钟后提示留言，机器人开启。运营人员可在运行时设置中修改。放弃时长或留言时长设为 0 即关闭该功能。
- `support` 包的默认值是全部关闭（`QueueDefaults{}`）。服务启动时总会用运行时设置，或 `IM_QUEUE_ABANDON_MINUTES`、`IM_QUEUE_MESSAGE_MINUTES`、`IM_QUEUE_BOT` 环境变量，以及系统自动回复 `IM_QUEUE_WELCOME_ZH_CN`、`IM_QUEUE_WELCOME_EN_US`、`IM_QUEUE_WELCOME_MS_MY`、`IM_QUEUE_OFFLINE_ZH_CN`、`IM_QUEUE_OFFLINE_EN_US`、`IM_QUEUE_OFFLINE_MS_MY`（留空使用内置文案）调用 `ConfigureQueueDefaults`。嵌入该包但不调用它的代码行为不变。
- 放弃排队依赖实时在线状态（Redis）。没有 Redis 时任务不运行，控制台也没有放弃数据。
- 现有的排队会话（例如演示数据里已等待 15 小时的会话），在访客离线且没有推送设备时，会在任务第一次运行时被结束为访客放弃。这是预期行为，并会记录日志。

## 流程

会话状态由各列推导：

| 状态 | 条件 |
|---|---|
| 排队中 | `agent_id IS NULL AND closed_at IS NULL AND left_message_at IS NULL` |
| 留言 | `agent_id IS NULL AND closed_at IS NULL AND left_message_at IS NOT NULL` |
| 已分配 | `agent_id IS NOT NULL AND closed_at IS NULL` |
| 已结束 | `closed_at IS NOT NULL`，`close_reason` 为 `closed` 或 `abandoned` |

允许的转换：

- 排队中 → 留言：访客留言。排队期间任何时候都可以，不限于收到提示之后。
- 排队中 → 已分配、留言 → 已分配：自动分配、转接或领取，与原来一样。
- 排队中 → 已结束（放弃）：由定时任务执行。
- 任何未结束状态 → 已结束（正常）：由访客或坐席结束，与原来一样。

拒绝的转换：

- 对已分配或已结束的会话留言，或重复留言，返回 409“会话不在排队中”。
- 已结束会话的排队状态返回 `state: "closed"`，不带位置。
- 坐席不能以机器人身份发消息。机器人消息只由服务端写入。

## 计算口径

- **排队位置。** 1 + 同一租户、同一队列（`queue_id` 相等，NULL 与 NULL 视为相同）中更早创建的排队或留言会话数，按 `(created_at, id)` 排序。这与队列内的分配顺序一致。
- **排队人数。** 该队列中排队和留言的会话数。
- **可接待坐席。** 已启用、在班、在线（与分配规则相同）且属于该队列的坐席（默认队列为任意坐席）。已满容量的坐席也计入，因为会话结束后他们会空出容量；处理时长已经覆盖这一点。
- **预计等待时长。**
  - 处理时长取该队列最近 24 小时已结束会话的 `closed_at − first_assigned_at` 平均值。少于 3 个样本时取 300 秒。
  - 预计等待 = `ceil(位置 ÷ max(1, 可接待坐席数)) × 处理时长`，向上取整到分钟。
  - 没有可接待坐席时不给出预计时长，`agents_available` 为 false。客户端仍显示位置和人数，并提示“暂无人工客服在线”。
  - 超过 120 分钟的预计显示为“超过 2 小时”。
- **离线时长。** 跨副本在线检查认为访客未连接时，访客视为离线。离线时长 = `now − actors.last_seen_at`；连接建立和断开时都会更新 `last_seen_at`。没有 `last_seen_at` 时取 `now − created_at`。
- **放弃率。** 最近 24 小时被结束为放弃的会话数 ÷ 最近 24 小时结束的全部会话数。两者都按 `closed_at` 统计，因此不会超过 100%。没有结束的会话时不显示。
- **机器人回复限制。** 推荐回复每 30 秒最多 1 条，每个会话的机器人消息最多 10 条。欢迎语、人工接入、留言提示和结束说明不受 30 秒限制。

## 文章搜索

- 基线架构（`00001_schema.sql`）包含 `FULLTEXT INDEX knowledge_search (live_title, live_body) WITH PARSER ngram`，支持中文、英文和马来文。迁移 00004 在不使用停用词表的情况下重建该索引（使用停用词表时，ngram 会丢弃所有包含 “a”、“i” 等停用词的双字符词元，导致 “main”、“email” 之类的词永远搜不到），并新增 `knowledge_draft_search (draft_title, draft_body)`。
- 知识库列表（`GET /v1/knowledge/articles?q=`）先用 `MATCH … AGAINST (… IN BOOLEAN MODE)` 找候选，要求查询中每段两个及以上字母或数字作为短语出现，再保留标题或正文包含完整查询（不区分大小写）的文章，按 ID 每页 50 篇。没有这样一段的查询（单个字符或只有标点）按 ID 顺序读取本组织的文章，直到凑满一页。
- 查询为 `MATCH(live_title, live_body) AGAINST (? IN NATURAL LANGUAGE MODE)`，范围是该租户已发布的文章（`live_title IS NOT NULL`），返回得分大于 0 的前 3 篇。
- 搜索前把消息截断到 200 个字符。短于 2 个字符的消息不搜索。
- 推荐内容包含文章 ID 和标题。访客通过新增的 `GET /v1/conversations/{id}/articles/{article}` 阅读文章，该接口只对机器人在本会话中推荐过的文章返回已发布的标题和正文。

## 接口

```http
GET /v1/conversations/{id}/queue            （会话的访客）
→ {"state": "waiting", "position": 3, "waiting": 7, "agents_available": true,
   "estimated_wait_seconds": 600, "left_message": false, "leave_message_offered": true}

POST /v1/conversations/{id}/leave-message   （访客）
{"name": "Aisyah", "email": "aisyah@example.my", "phone": "+60 12-345 6789", "note": "请在下午 6 点后联系"}
→ 200 {"state": "message"}

GET /v1/conversations/{id}/articles/{article}   （访客；仅限机器人在本会话推荐过的文章）
→ {"id": "…", "title": "…", "body": "…"}

GET  /v1/console/queue-policies?q=&customized=&cursor=&limit=   （租户管理员）
→ {"items": [{"queue": "…", "name": "售前", "abandon_minutes": null, "message_minutes": 5,
             "bot": null, "replies": {"welcome": {}, "offline": {}}}], "next_cursor": "…"}
GET  /v1/console/queue-policies/{queue}      （租户管理员；queue 为 "default" 或队列 ID）
→ 同上字段，另含 "effective" 和 "inherited"
PUT  /v1/console/queue-policies/{queue}      （租户管理员；queue 为 "default" 或队列 ID）
{"abandon_minutes": 10, "message_minutes": null, "bot": true,
 "replies": {"welcome": {"zh-CN": "…", "en-US": "…"}, "offline": {"en-US": "…"}}}
```

平台按名称创建队列，一个组织可能有数万个队列，所以列表按名称分页返回：`limit` 为 1–100（默认 50），`next_cursor` 取下一页，最后一页没有该字段；`q` 只保留名称包含该文字的队列（不区分大小写）；`customized=true` 只保留自己设置了至少一项的队列。每页从游标处读取 `queue_name (tenant_id, name)` 索引的一段；同一组织内名称唯一，新增队列时顺序保持稳定。搜索只读取该组织在这个索引里的条目，凑满一页即停止。`customized=true` 从该组织的 `queue_policies` 行出发，这些行只存在于管理员编辑过的队列。本组织默认单独读取（`/default`）。

消息新增两个字段：

- `kind`：`"chat"` 或 `"bot"`。
- `bot`：机器人消息才有，例如 `{"type": "suggestions", "articles": [{"id": "…", "title": "…"}]}`。其他类型为 `welcome`、`joined`、`offer`（`actions` 字段为 `["leave_message"]`）和 `abandoned`。

`body` 始终是可读文本，并带有本地化的前缀（【自动回复】、[Auto-reply]、[Balasan automatik]），旧客户端也能清楚地看出是自动回复。

## 评审维度

| 维度 | 决定 |
|---|---|
| 依据 | 项目数据：`conversations` 没有结束原因，也没有排队超时。`routing.go` 按 `(created_at, id)` 分配，并检查队列成员、排班、在线和容量。连接建立和断开时调用 `MarkSeen`（`realtime.go`）。`RealtimeStatus.Online` 跨副本检查在线。`knowledge_articles` 没有搜索。`messages.author_id` 必须引用 actor，`actors.role` 只有 `guest` 和 `agent`。演示库中有从 2026-12-08 22:01 一直排队的会话，且没有 `first_response_due_at`，所以超时数为 0。以及上面的用户决定。 |
| 范围 | 见“范围”。 |
| 上线 | 见“上线”。 |
| 流程 | 见“流程”。 |
| 异常 | 没有可接待坐席：不给预计时长，客户端说明原因。队列没有历史：处理时长取 300 秒。没有匹配文章：机器人不回复。在线状态不可用：跳过放弃检查，每次运行记录一条 debug 日志。队列不能删除，所以不存在已删除队列。欢迎语最长 500 个字符。大队列：位置查询走队列索引，最多计数 10,000 行，达到上限时显示“10,000+”。 |
| 审计 | 放弃结束会记录租户、会话和离线分钟数，并体现在 `close_reason`。留言记录 `left_message_at`/`left_message_by`。策略修改记录 `updated_at`/`updated_by`。机器人消息是 `messages` 中的普通行。 |
| 删除与保留 | 不删除。联系方式随会话保存，适用现有保留策略。策略可按字段清空，清空后回到默认值。 |
| 权限 | 排队状态、留言和文章：只有该会话的访客（guest 角色且为会话的 `requester_id`）。坐席按现有规则在访客信息中看到联系方式。策略：租户管理员管理本租户。默认值：运营人员在运行时设置中管理。机器人账号不能登录：没有凭据、会话和身份记录。 |
| 计算 | 见“计算口径”。 |
| 模式 | 访客：查看横幅并留言（称呼、邮箱、电话、问题说明）。坐席：只读（标记和联系方式）。管理员：顶部是本组织默认；下方按名称列出队列的紧凑行（名称和一行摘要，说明该队列自己设置了哪些项，未设置时显示“沿用默认设置”），带名称搜索、“全部 / 已自定义”筛选和“加载更多”（每页 50 个）。点“编辑”在抽屉中打开单个队列（手机上为全屏面板），字段仍是“留空沿用上级、填写即覆盖”。 |
| 字段依赖 | 留言至少填写邮箱或电话之一。称呼可选，最长 80 个字符。`message_minutes` 只在排队中生效。欢迎语未设置时，按访客语言（`conversation_contexts.locale`，否则 `en-US`）使用内置文本。 |
| 状态操作 | 留言：收到提示后横幅里出现按钮，一开始也可以通过“改为留言”链接进入。提交后会话中显示确认。访客不能撤回；坐席回复后照常变为已分配。策略保存：就地保存，错误显示在字段旁。 |
| 校验 | 邮箱：最长 254 个字符且包含 `@`。电话：6–32 个字符，只允许数字、空格和 `+-()`。问题说明：最长 500 个字符。称呼：最长 80 个字符。不允许控制字符。`abandon_minutes`：0–1440。`message_minutes`：0–1440。欢迎语：1–500 个字符或 null。 |
| 数据模型 | `conversations`：新增 `close_reason ENUM('closed','abandoned') NULL`、`left_message_at DATETIME(6) NULL`、`left_message_by BIGINT NOT NULL DEFAULT 0`、`offered_message_at DATETIME(6) NULL`、`offered_message_by BIGINT NOT NULL DEFAULT 0`。`messages`：新增 `kind ENUM('chat','bot') NOT NULL DEFAULT 'chat'` 和 `bot JSON NULL`。`actors.role` 新增 `'bot'`。新表 `conversation_contacts(tenant_id BIGINT, conversation_id BIGINT, name VARCHAR(80) NOT NULL DEFAULT '', email VARCHAR(254) NULL, phone VARCHAR(32) NULL, note VARCHAR(500) NOT NULL DEFAULT '', created_at DATETIME(6) NOT NULL, created_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, conversation_id))`。新表 `queue_policies(tenant_id BIGINT, queue_id BIGINT NOT NULL DEFAULT 0 — 0 为默认队列, abandon_minutes SMALLINT UNSIGNED NULL, message_minutes SMALLINT UNSIGNED NULL, bot BOOLEAN NULL, welcome VARCHAR(500) NULL, updated_at DATETIME(6) NOT NULL, updated_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, queue_id))`。 |
| 时间审计 | `left_message_at`/`left_message_by`、`offered_message_at`/`offered_message_by`（0 表示系统）、`created_at`/`created_by` 和 `updated_at`/`updated_by`。`closed_at`/`closed_by` 已存在；放弃结束时 `closed_by` 为机器人账号。 |
| 索引 | 放弃任务：`conversation_waiting (closed_at, agent_id, left_message_at, created_at)`，用于跨租户查找排队会话。位置和人数：现有的 `conversation_named_queue (tenant_id, queue_id, agent_id, closed_at, created_at)`。文章搜索：ngram FULLTEXT 索引。机器人账号查找：`actor_role (tenant_id, role)`。队列列表：现有的 `queue_name (tenant_id, name)` 用于排序、游标和搜索，`queue_policies` 主键用于读取每个队列的策略；不新增索引。 |
| DDL | 基线架构（`00001_schema.sql`）包含上述列、表和索引。 |
| 本地化 | 机器人文本、横幅、表单和控制台页面支持 zh-CN、en-US 和 ms-MY。机器人按 `conversation_contexts.locale` 使用访客语言（zh*、ms*，其余为 en）。 |
| 配置 | 运行时设置（运营人员）：`queue.abandon_minutes`（默认 10，0–1440）、`queue.message_minutes`（默认 15，0–1440）和 `queue.bot`（默认开启）。按队列（租户管理员）：同样三项加欢迎语。修改在下一次任务运行时生效（30 秒内）。 |
| 状态 | 横幅：排队中（位置、人数、预计时长）、暂无坐席、已留言、人工已接入（隐藏横幅）、已结束。策略页：加载中（骨架行）、还没有队列、搜索无结果、没有已自定义的队列、加载失败（可重试）、加载更多中、抽屉里保存中、已保存（显示在该行）、抽屉里出错。 |
| 核心流程影响 | 创建会话时在同一事务中发送欢迎语。访客排队期间的消息在提交后可能在后台触发推荐。分配时在分配事务中发送人工接入提示。结束会话增加原因。会话列表和访客信息显示留言标记和联系方式。 |
| 现有数据影响 | 现有会话的 `close_reason` 为 NULL（显示为已结束），没有留言状态，所有消息 `kind = 'chat'`。不回填。 |
| 外部依赖 | MySQL（FULLTEXT ngram，8.0 起可用）和 Redis 在线状态（已有）。 |
| 兼容性 | 兼容。新字段均为新增；旧客户端把机器人消息显示为普通文本。 |
| 冲突 | 分配和放弃任务可能争抢同一会话：两者都用 `FOR UPDATE SKIP LOCKED` 锁行，任务结束前会再次检查 `agent_id IS NULL`。访客留言与任务结束同时发生：行锁使两者串行，后到者得到 409 或跳过。 |
| 可测试性 | Go：带队列和坐席数据的位置与预计时长；欢迎语、推荐（有匹配和无匹配）、回复限制、人工接入提示、到时提示留言、留言校验与状态转换、在线/离线/有推送设备访客的放弃处理、策略默认值与覆盖、权限；队列列表（预置 3000 个队列）：新增队列时游标稳定、名称搜索、已自定义筛选、limit 边界、其他组织隔离，以及查询计划（索引范围扫描，无排序）。SDK：新接口。浏览器：横幅显示位置，机器人回复有标签，留言后横幅切换。 |
| 验收追溯 | 每个范围条目对应上面的测试。没有 Figma 设计；以下布局即为约定。 |
| 响应式 | 横幅：桌面一行（位置 · 人数 · 预计时长 · 留言链接），手机分行，按钮占满宽度。机器人标签在所有宽度下都是作者名前的小徽章。留言表单在所有宽度下单列，并保持在软键盘上方。策略页在各宽度下都是紧凑行；手机上搜索、筛选和计数换行。编辑器在桌面和平板上是从右侧滑出的 560px 抽屉，在手机上是全屏面板，“保存”和“取消”固定在底部可见。 |
| 精度 | 预计时长是根据近期处理时长的估算。放弃检查每 30 秒运行一次，所以实际结束最多比阈值晚 30 秒。访客在任一副本上有任一连接时都视为在线。 |
