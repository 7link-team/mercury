# 消息存储：冷热分层、搜索与保留期限

[English](message-storage.md)

`messages` 表目前会无限增长。用户在 2026-12-09 要求一步到位给出最终设计，而不是分阶段。本页定义消息在整个生命周期里存放在哪里、在那里怎么读取和搜索，以及什么时候删除。

## 依据

- **主键。** `messages` 的主键是 `(tenant_id, conversation_id, seq)`。
- **读取开销低。** 打开会话和翻页（`seq > ? ORDER BY seq LIMIT ?`）是聚簇索引范围读，不会随表变大而变慢。
- **每行都带的二级索引：**
  - `message_request (tenant_id, conversation_id, author_id, request_key)`，用于幂等；
  - `message_id (id)`；
  - `(tenant_id, author_id)`，供 actor 外键使用。
- **搜索会扫描正文。** 收件箱搜索对坐席可见的所有会话的所有消息执行 `LOCATE(?, hit.body)`，这是唯一随数据量线性变慢的部分。
- **指向单条消息的行**（`message_seq` 外键）：`conversation_attachments`、`inbound_email_messages`、`outbound_email_messages`、`push_outbox`。另外还有很多表指向 `conversations`。
- **分区表不可行。** MySQL 分区表不支持外键，并且每个唯一键都必须包含分区列。要给 `messages` 分区，就得删掉外键，并重新定义主键和两个唯一键。
- **没有保留策略。** 目前没有任何任务删除或归档数据。
- **容量估算（未实测）。** 正文 100–300 字节的消息加上三个二级索引，在 InnoDB 中约占 0.6–1 KB。按每天 100 万条计，约每天 0.6–1 GB、每年 220–365 GB。上线前用灌数压测的实测数据替换这些数字，见「可测试性」。

## 结论：消息放在哪里

```mermaid
flowchart LR
  subgraph Hot["热层：MySQL（RDS）"]
    O["进行中的会话"] --- C1["热窗口内关闭的会话<br/>（默认 90 天）"]
    FT["热消息正文的<br/>FULLTEXT ngram 索引"]
  end
  subgraph Cold["冷层：对象存储（OSS，私有）"]
    A["每个会话一个 gzip JSON 对象<br/>archive/{tenant}/{yyyy}/{mm}/{conversation}.json.gz"]
  end
  subgraph Meta["始终在 MySQL"]
    CV["会话行、工单、上下文、<br/>联系人、转接、报表"]
    IX["conversation_archives 索引行"]
  end
  C1 -- "超过热窗口后归档任务处理" --> A
  A -. "按需读取并缓存" .-> R["相同的 API 响应"]
  CV --- IX
  A -- "保留期到期" --> D["随会话一起删除"]
```

| 数据 | 存放位置 | 保留多久 |
|---|---|---|
| 进行中会话的消息 | MySQL `messages` | 会话进行期间 |
| 关闭不满 `hot_days` 的会话的消息 | MySQL `messages` | `hot_days`（默认 90，平台设置） |
| 更早关闭的会话的消息 | 私有存储桶里每个会话一个压缩对象，MySQL 里一行索引 | 直到租户保留期结束 |
| 会话元数据（主题、访客、队列、坐席、时间、关闭原因、工单、上下文、联系人） | 始终在 MySQL | 直到租户保留期结束 |
| 附件 | 存储桶（与现在相同），元数据并入归档对象 | 直到租户保留期结束 |
| 超过租户 `retention_months` 的会话的全部数据 | 物理删除 | —（0 = 永久保留，默认值） |

为什么这样设计：

- **MySQL 只保留工作数据。** 它的大小由「流量 × 热窗口」决定，而不是由业务运行了多少年决定。备份、主备切换、DDL 和 buffer pool 都保持在小规模。
- **冷数据读取依然便宜。** 一个会话就是一个对象，读取旧会话只需一次 GET，外加缓存。
- **不引入新的基础设施。** 附件已经在用这个存储桶，OSS 自带存储类型的生命周期规则。
- **API 不变。** 客户端和坐席通过同样的接口读取已归档的会话。

## 范围

包含：

1. **搜索。** 迁移脚本在 `messages` 上新增 `FULLTEXT INDEX message_search (body) WITH PARSER ngram`，在 `conversations` 上新增 `FULLTEXT INDEX conversation_subject_search (subject) WITH PARSER ngram`。
   - 收件箱搜索对两者都改为 `MATCH … AGAINST (? IN BOOLEAN MODE)`。
   - 少于 2 个字符的查询只匹配主题。
   - 已归档会话可以按主题、访客、ID 和筛选条件找到，但不能按消息正文搜索。界面提示「较早的会话按主题搜索」。
2. **归档任务。** 每 5 分钟在一个副本上运行一次，用 MySQL 命名锁 `GET_LOCK('im_archive', 0)` 保证只有一个实例在跑。对每个关闭超过 `hot_days`、没有待发推送、没有进行中通话的聊天或邮件会话，它会：
   1. 读取会话的消息、附件元数据和邮件 Message-ID 行；
   2. 带服务端校验写入对象，然后核对对象大小；
   3. 在一个事务里：插入 `conversation_archives`，删除 `push_outbox`、`conversation_attachments`、`outbound_email_messages` 和 `messages` 行，并把 `inbound_email_messages` 改为会话级引用（见数据模型）。

   每次最多处理 200 个会话，最旧的优先。任务可以断点续跑：没有对应索引行的对象会在重试时被覆盖。
3. **读取已归档会话。**
   - 当会话已关闭且没有热数据行时，`GET /v1/conversations/{id}/messages` 和附件下载会查询 `conversation_archives`。
   - 取回对象后用保存的 SHA-256 校验，并在每个副本上缓存（LRU，64 MB，10 分钟）。分页沿用相同的 `after` 和 `limit` 语义。
   - 已归档会话只读。它们本来就已关闭，向已关闭会话发送消息现在就会被拒绝。
   - 已归档会话的未读数为 0。
4. **保留期限。** `tenant_retention(tenant_id, retention_months, updated_at, updated_by)` 保存每个租户的保留期，0 表示永久，由平台运营在控制台管理。
   - 清理任务每天在命名锁下运行一次，删除在 `now − retention_months` 之前关闭的会话，包括所有子表行、归档对象和附件对象。
   - 每批最多 500 个会话，每次运行最长 15 分钟。
   - 每次运行在 `retention_runs` 记录一行，包含各项数量。
5. **缩小行。** `request_key` 从 `CHAR(36)` 改为 `BINARY(16)`（UUID 字节），缩小数据行和 `message_request` 索引。
6. **可观测性。** 指标 `im_archive_conversations_total{result}`、`im_archive_lag_seconds`（已超过热窗口但尚未归档的最旧关闭会话）、`im_archive_read_seconds`、`im_retention_deleted_total{kind}`。归档积压超过 1 天，或归档任务连续失败 3 次时告警。
7. **控制台。** 运行时设置里新增「数据保留」分区，配置 `archive.hot_days`（7–3650，默认 90）。每个租户的保留期在平台总览的租户行上设置（仅运营）。

不包含：

- 外部搜索引擎（OpenSearch 或 Elasticsearch）。如果以后需要对归档数据做全文搜索，可以再加。
- MySQL 分库分表，以及更换数据库引擎。
- 归档进行中的会话，无论多旧。
- 向租户导出归档（以后的功能）。

## 状态流转

| 状态 | 条件 | 流转 |
|---|---|---|
| hot（热） | 存在 messages 行 | → archiving：关闭超过 `hot_days`，无待发推送或通话 |
| archiving（归档中） | 对象已写入，尚无索引行 | → archived：事务提交。→ hot：失败；重试时覆盖对象 |
| archived（已归档） | 存在 `conversation_archives` 行，无 messages 行 | → purged：保留期结束 |
| purged（已清除） | 会话和所有对象已删除 | 终态 |

非法流转：

- **归档进行中的会话：** 跳过。
- **向已归档会话写入：** 返回 409「会话已关闭」，与现在对已关闭会话的处理一致。
- **读取时归档对象缺失或校验和不符：** 返回 503，错误为「归档消息暂不可用」，同时记录错误日志和指标 `im_archive_read_errors_total`。数据绝不静默丢弃。

## 评审维度

| 维度 | 决定 |
|---|---|
| 依据 | 见「依据」。 |
| 范围 | 见「范围」。 |
| 上线 | 迁移 A：FULLTEXT 索引、`conversation_archives`、`tenant_retention`、`retention_runs`、入站邮件外键调整，以及 `request_key` 改为 `BINARY(16)`。索引用 `ALGORITHM=INPLACE` 在线构建；改列会复制整表，大表需在维护窗口执行，或用 gh-ost/pt-online-schema-change。归档任务以 `archive.hot_days` = 90 启动，按每 5 分钟 200 个会话（每天 57,600 个）消化存量。所有租户的保留期初始为 0（永久）。 |
| 状态流转 | 见「状态流转」。 |
| 异常 | 存储桶不可用：归档暂停（有指标），热数据读取不受影响，已归档数据读取返回 503。超大会话（超过 50,000 条消息）：对象以流式写入并压缩；读取时从解压流分页，超过 16 MB 的对象不缓存。副本间时钟偏差：截止时间使用 MySQL `UTC_TIMESTAMP()`。 |
| 审计 | 归档按会话记录 `archived_at`/`archived_by`（0 = 系统）。清理记录 `retention_runs`（开始、结束、各表数量、错误）。保留期修改记录 `updated_at`/`updated_by`，并出现在变更历史中。 |
| 删除与保留 | 按租户 `retention_months` 物理删除，默认永久保留。热窗口只搬移数据，不删除任何东西。 |
| 权限 | 读取已归档数据使用与热数据相同的检查（访客本人或有权限的坐席）。保留期只能由运营设置，租户管理员可以查看。对象在私有存储桶里，从不给客户端生成预签名链接。 |
| 计算 | 到期归档：`closed_at < UTC_TIMESTAMP() − INTERVAL hot_days DAY`。到期清理：`closed_at < UTC_TIMESTAMP() − INTERVAL retention_months MONTH`。归档积压：已到期未归档会话的 `now − min(closed_at)`，没有则为 0。 |
| 模式 | 控制台：编辑 `archive.hot_days`（运行时设置，需填写原因）；编辑租户保留期（运营，需填写原因，并确认下次运行将删除的会话数量）。 |
| 字段依赖 | `retention_months` 为 0，或不小于 `ceil(hot_days / 30)`。更短的保留期会在热数据归档前就将其删除，这是允许的：清理会同时删除两层的数据。 |
| 状态操作 | 修改保留期：弹出确认框，显示受影响的会话数。一旦清理便不可恢复。 |
| 校验 | `hot_days` 7–3650。`retention_months` 0–600。 |
| 数据模型 | `conversation_archives(tenant_id BIGINT, conversation_id BIGINT, object_key VARCHAR(255) NOT NULL, message_count INT NOT NULL, last_seq BIGINT NOT NULL, bytes BIGINT NOT NULL, sha256 BINARY(32) NOT NULL, archived_at DATETIME(6) NOT NULL, archived_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, conversation_id), FK → conversations)`。`tenant_retention(tenant_id BIGINT PK, retention_months SMALLINT UNSIGNED NOT NULL DEFAULT 0, updated_at DATETIME(6) NOT NULL, updated_by BIGINT NOT NULL DEFAULT 0)`。`retention_runs(id BIGINT PK, started_at DATETIME(6) NOT NULL, started_by BIGINT NOT NULL DEFAULT 0, finished_at DATETIME(6) NULL, finished_by BIGINT NOT NULL DEFAULT 0, conversations INT NOT NULL DEFAULT 0, messages BIGINT NOT NULL DEFAULT 0, objects INT NOT NULL DEFAULT 0, error VARCHAR(500) NULL)`。`inbound_email_messages`：`(tenant_id, conversation_id, message_seq)` → messages 的外键改为 → conversations，`message_seq` 保留为普通列，使归档后邮件线程仍能关联。归档对象 JSON：`{version:1, tenant_id, conversation_id, messages:[{seq,id,author_id,kind,body,bot,created_at,attachment?:{…}}], email:{inbound:[…], outbound:[…]}}`。 |
| 时间审计 | `archived_at`/`archived_by`、`updated_at`/`updated_by`、`started_at`/`started_by`、`finished_at`/`finished_by`。 |
| 索引 | `conversations (closed_at)`：到期扫描已由现有的 `conversation_waiting (closed_at, …)` 覆盖。`messages(body)` 和 `conversations(subject)` 上的 FULLTEXT ngram。`conversation_archives` 主键。 |
| DDL | 一个迁移包含上述语句。`conversation_archives` 有数据时，down 迁移拒绝执行，因为这些消息已不在 MySQL 中。 |
| 本地化 | 控制台标签、「较早的会话按主题搜索」提示和错误文案，提供 zh-CN、en-US 和 ms-MY。 |
| 配置 | `archive.hot_days`（运行时设置，运营）、`tenant_retention`（运营按租户设置）。存储桶和前缀复用 `IM_S3_*`。归档依赖存储桶；未配置时任务保持关闭，控制台会提示。 |
| 状态 | 每个会话的状态见「状态流转」。控制台显示保留期为「永久」或「N 个月」。 |
| 对核心流程的影响 | 消息列表和附件下载增加归档分支。收件箱搜索改为 FULLTEXT。入站邮件线程改用会话级引用。 |
| 对存量数据的影响 | 上线后逐步归档关闭超过 90 天的存量会话。`request_key` 的转换是无损的（UUID 文本转字节）。 |
| 外部依赖 | MySQL 8 FULLTEXT ngram（知识库已在使用）和 S3 兼容存储桶。 |
| 兼容性 | 兼容。API 不变；读取已归档会话较慢（缓存未命中时多一次对象 GET）。 |
| 冲突 | 归档与已关闭会话上的迟到事件（推送重试、邮件回复）：有待发推送时不归档；回复已关闭会话的邮件会开启新会话，与现在一致。归档与清理：各自持有命名锁，清理通过行锁加 `SKIP LOCKED` 跳过正在归档的会话。 |
| 可测试性 | Go 测试（MySQL 加存储桶 fake）：归档往返（前后 API 输出逐字节一致）、校验和不符返回 503、从已归档会话下载附件、归档后的入站邮件回复、保留期清理计数、中文/英文/马来文 FULLTEXT 搜索，以及归档积压指标。压测：在预发 RDS 灌入 100 万个会话共 5000 万条消息，测量归档前后的写入 p99、翻页 p99、搜索 p99 和表大小。这些数字将替换上面的估算。 |
| 验收追溯 | 「范围」中每一项都对应上面的一项测试。控制台界面沿用现有的设置页和总览页布局。 |
| 响应式交付 | 只改控制台字段，沿用现有的响应式设置布局。 |
| 精度 | 阈值和大小见上文。容量估算在压测前标注为未实测。 |
