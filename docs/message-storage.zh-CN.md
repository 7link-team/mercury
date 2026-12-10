# 消息存储：冷热分层、SQL 优化、保留期与传输格式

[English](message-storage.md)

`messages` 表目前会无限增长。用户在 2026-12-09 提出：

- 一步到位给出最终设计，不分阶段；
- 全自动处理，无需人工介入，安全、优雅、可靠；
- 极致的 SQL 优化；
- 性能最好的通信协议。

本页定义：

- 消息存放在哪里，以及如何在各层之间自动流转；
- 做了哪些 SQL 改动，每项改动背后的实测数据；
- 数据何时删除；
- API 和实时通道使用哪种传输格式，以及原因。

## 实测依据

测试环境为本地 MySQL 8.4，缓冲池 2 GB。造数如下：

- 1 个租户，40 名坐席，300,000 名访客；
- 400,000 个会话，分布在 365 天内，每名坐席约 10,000 个；
- 6,000,000 条消息，每个会话 15 条；
- 20% 的已关闭会话未分配坐席（访客放弃）。

脚本位于 `deploy/perf/`。

| 查询 | 优化前 | 优化后 | 改动 |
|---|---|---|---|
| 坐席收件箱首页 | 24 ms：`OR` 权限条件读取并排序了该坐席全部 10,098 个会话 | 0.9 ms | 拆成两个按索引顺序读取的分支（`UNION ALL`），每支只取一页；关联查询和未读数只对这一页计算。 |
| 坐席搜索，有结果 | 84 ms | 1.5 ms | 同上：一页取满即停止扫描。 |
| 坐席搜索，无结果 | 145 ms：扫描 150,000 条消息 | 90 天热数据期生效后约 35 ms（估算：耗时与扫描的消息数成正比） | 热数据层限定了扫描范围；用带转义的 `LIKE` 代替 `LOCATE`（快 22%，大小写和重音不敏感的匹配规则不变）；3 秒语句预算耗尽时回退为只搜标题。 |
| 访客收件箱、历史分页、归档扫描 | 0.1–0.6 ms | 不变 | 本来就是索引范围读取。 |
| `messages` 索引 | 1,585 MB，数据 1,194 MB | 865 MB（−45%）；表总占用 −26% | 删除 `message_id`（`id` 上的唯一索引，没有查询使用）以及 `author_id` 外键及其索引（只有该外键使用）。数据全部在缓冲池内时，写入延迟无可测变化；收益在数据超出内存后的内存和 I/O。 |
| 发送消息 | 9 条语句 | 7 条语句 | `created_at` 由应用设置，不再回读；幂等检查只在插入报告重复键或会话已关闭时执行。 |

其他事实：

- **读取本来就有界。** `messages` 主键 `(tenant_id, conversation_id, seq)` 让读取和分页一个会话成为聚簇索引范围读。
- **指向单条消息的行：** `conversation_attachments`、`inbound_email_messages`、`outbound_email_messages` 和 `push_outbox`。邮件串联只匹配未关闭的会话（`inbound_email.go`），因此已关闭会话的邮件 Message-ID 行可以随会话一起归档。
- **排除分区表。** MySQL 分区表不能有外键，且每个唯一键都必须包含分区列。
- **排除消息 FULLTEXT 索引。** 添加第一个 FULLTEXT 索引会重建 `messages`，整个构建期间阻塞写入；删除（包括归档）还会留下只有 `OPTIMIZE TABLE` 才能清除的条目。两者都需要人工操作，违背全自动要求。
- **放弃把 `request_key` 改为 `BINARY(16)`。** 这会复制整张表并阻塞写入。

## 决定

```mermaid
flowchart LR
  subgraph Hot["Hot tier: MySQL"]
    O["Open conversations"] --- C1["Closed within hot_days<br/>(default 90)"]
  end
  subgraph Cold["Cold tier: private bucket"]
    A["archive/{tenant}/{conversation}.json.gz<br/>one object per conversation"]
  end
  subgraph Meta["Always in MySQL"]
    CV["conversations, tickets, contexts,<br/>contacts, transfers, reads"]
    IX["conversation_archives row<br/>(key, size, SHA-256)"]
  end
  C1 -- "archive job, every minute" --> A
  A -. "read on demand, verified, cached" .-> R["Same API response"]
  CV --- IX
  A -- "retention_months reached (default 24)" --> D["Purge job deletes everything"]
```

| 数据 | 位置 | 保留多久 |
|---|---|---|
| 未关闭会话的消息 | MySQL `messages` | 会话未关闭期间 |
| 关闭不足 `hot_days` 天的会话的消息 | MySQL `messages` | `hot_days`，默认 90（运行时设置 `archive.hot_days`） |
| 更早的消息、附件元数据和邮件 Message-ID | 现有私有存储桶中每个会话一个 gzip JSON 对象，外加一行 `conversation_archives` | 直到保留期结束 |
| 会话元数据、工单、上下文、联系人、转接、已读记录 | MySQL | 直到保留期结束 |
| 附件文件 | 存储桶，不变 | 直到保留期结束 |
| 关闭超过 `retention_months` 个月的会话的全部数据 | 删除 | `archive.retention_months`，默认 24（0 为永久保留） |
| 开始超过 `client_ip_days` 天的会话中的访客 IP 地址 | 清除 | `archive.client_ip_days`，默认 90（0 为保留） |

无需任何人工操作：

- 任务随服务启动。
- 默认值：90 天后归档，已关闭的会话 24 个月后删除，访客 IP 地址 90 天后清除。个人数据的保存时间不超过客服所需。设为 0 即保留相应数据。
- 每个副本都可以运行任务；MySQL 命名锁保证同一时间只有一个副本工作。
- 未配置存储桶时归档任务不运行，所有消息都留在 MySQL。

## 范围

包含：

1. **迁移 46，只做在线变更。**
   - 每条语句要么新建表，要么使用 `ALGORITHM=INPLACE, LOCK=NONE`；MySQL 宁可拒绝该语句也不会阻塞写入。不复制表。
   - `messages` 上：删除 `message_id`，删除 `author_id` 外键及其索引。
   - 新表：`conversation_archives`、`retention_runs` 和 `object_deletions`。
2. **收件箱与搜索 SQL。**
   - 坐席收件箱即“实测依据”中的延迟关联 `UNION ALL`：坐席自己的会话，加上坐席所在队列中等待的会话。第二个分支通过优化器提示读取 `conversation_waiting` 索引。
   - 访客收件箱使用同样的延迟关联。
   - 搜索使用 `LIKE … ESCAPE '!'`，转义 `!`、`%` 和 `_`（与 SQL 模式无关），并在 `MAX_EXECUTION_TIME(3000)` 预算内执行。
   - 预算耗尽时，同一页改为只匹配标题重新执行，响应带 `"partial": true`。收件箱随即提示“搜索耗时过长，仅匹配了标题。请换一个更具体的词。”
3. **发送路径。**
   - `created_at` 由应用提供；各副本使用带微秒的 UTC 时间。
   - 先执行插入。`message_request` 上的重复键错误（MySQL 1062）触发原有的幂等查找和比对。
   - 已关闭会话先检查：已存储消息的重试仍返回该消息，新消息仍被拒绝。会话归档后消息行已移出，重试与其他写入一样返回 409。
   - 机器人路径做同样的 `created_at` 改动。
4. **归档任务**（`RunArchive`）。配置了存储桶时每分钟启动一次。
   1. 在一个连接上获取 `GET_LOCK('im_archive', 0)`；若其他副本持有，跳过本轮。
   2. 从最早的开始，最多选 100 个到期会话。到期指关闭超过 `hot_days` 天，且没有未过期的消息推送行，也没有响铃中或进行中的通话。`closed_at` 水位线只在会话归档成功后才越过它，每天还会从头扫描一次，因此需要等待的会话之后会被补上。
   3. 对每个会话读取消息、附件元数据和邮件行，构建对象。
   4. 写入对象，读回，并将其 SHA-256 与计算值比对。
   5. 在一个事务内：锁定会话行，确认 `last_seq` 未变，插入 `conversation_archives`，删除子行和 `messages`。删除按主键限定范围。
   6. 任何失败都不改动 MySQL；下次重试时覆盖对象。

   每轮 50 秒后停止。每分钟 100 个会话，即每天可消化 144,000 个会话的积压，不会出现突发负载。
5. **读取已归档会话。**
   - 会话有归档行时，`history` 和附件下载回退到归档。
   - 按预期大小获取对象，并与存储的 SHA-256 校验。
   - 每个副本缓存已解码对象，总量上限 64 MB，有效期 10 分钟；超过 8 MB 的对象不缓存。
   - 分页保持 `after` 和 `limit` 语义。
   - 对象缺失或校验不符时返回 503 并记录错误日志，同时计入 `im_archive_reads_total{result="error"}`；绝不静默丢数据。
   - 已归档会话本就已关闭，写入照常被拒绝。
6. **保留期清理**（`RunRetention`）。在 `GET_LOCK('im_retention', 0)` 下每 10 分钟启动一次，仅当 `archive.retention_months` > 0 时工作。有无对象存储都会运行。同一轮中，只要 `archive.client_ip_days` > 0，就清除 `conversation_contexts` 中超过该天数的 `client_ip`。
   - 从最早的开始删除关闭时间早于 `now − retention_months` 的会话：每轮最多 200 个，最长 5 分钟。
   - 有未解决工单或进行中通话的会话不进入扫描，永不删除。
   - 每个会话一个事务：锁定会话行（`FOR UPDATE SKIP LOCKED`），再次确认已过期且没有未解决工单，把归档对象和全部附件对象（来自数据库行和归档）登记到 `object_deletions`，然后先子后父删除所有子行和会话行。
   - 事务提交后，从存储桶删除登记的对象并移除登记行。删除失败的保持登记，下一轮重试；删除不存在的对象视为完成。任何数据行都不会指向已删除的对象，也不会遗留对象。
   - 访客身份保留：其他会话和工单可能引用。
   - 每轮有工作时写一行 `retention_runs`，记录数量。
7. **可观测性。**
   - 新指标：
     - `im_archive_conversations_total{result="archived|failed"}`；
     - `im_archive_backlog`（已到期未归档的数量，由持锁副本每轮采样；采样前不输出）；
     - `im_archive_reads_total{result="hit|miss|error"}`；
     - `im_retention_deleted_total{kind="conversation|object"}`。
   - `IMArchiveBacklog` 告警：积压超过 10,000 并持续 6 小时，附 promtool 测试。
8. **运行时设置。**
   - `archive.hot_days`：整数，7–3650，默认 90。
   - `archive.retention_months`：整数，0–600，默认 24。
   - `archive.client_ip_days`：整数，0–3650，默认 90。
   - 这些设置都在现有设置页的新分组“消息存储”下。帮助中心章节“消息存储与保留期”以三种语言说明。

不包含：

- 按租户设置保留期。全平台统一一个期限，任务才能全自动；以后可以加租户级覆盖。
- 已归档会话的消息正文全文搜索。已归档会话可按标题、访客和筛选条件查找。
- 外部搜索引擎、分库分表和分区。

## 流程

| 状态 | 条件 | 转换 |
|---|---|---|
| 热 | 存在 `messages` 行 | → 已归档：关闭超过 `hot_days` 天，无待发推送或通话，且对象校验通过 |
| 已归档 | 存在 `conversation_archives` 行，且没有 `messages` 行 | → 已清除：关闭超过 `retention_months` 个月 |
| 已清除 | 会话、数据行和对象均已删除 | 终态 |

非法转换：

- **未关闭的会话**永远不会被选中。
- **归档过程中发生变化的会话**（`last_seq` 变了）：事务回滚，下一轮覆盖对象，不丢任何数据。
- **向已归档会话写入：** 409，与其他已关闭会话相同。

## 传输格式

| 通道 | 当前格式 | 决定 |
|---|---|---|
| REST API（`/v1/…`） | JSON，由 OpenAPI 3.1 描述 | 保持 JSON，网关加 gzip |
| 实时通道，Android（centrifuge-java）和 iOS（centrifuge-swift） | Protobuf | 保持 |
| 实时通道，Web（centrifuge-js） | JSON | 保持 |

原因：

- **延迟由数据库决定，不是编码。** 收件箱和历史查询耗时 0.2–1.5 ms；用 `encoding/json` 编码一页 30 条实测约 20 µs。REST 改用 Protobuf 收益很小，却会破坏 OpenAPI 文档、生成的 Spring Boot 客户端、浏览器调试和所有现有集成。
- **值得优化的是体积，gzip 就能拿下。** `deploy/nginx.conf` 以 5 级压缩超过 1 KB 的 JSON、JavaScript、CSS、SVG 和 YAML 响应。5 级实测：合成的 30 条收件箱页从 17,136 字节降到 1,275 字节，`/openapi.json` 从 301,568 字节降到 16,147 字节。真实页面文本更多样，压缩率会低一些，但重复的键名本身就占了页面的大部分。响应中没有跨响应重复的密钥，因此压缩不会泄露（BREACH）。
- **实时帧很小。** 服务端只发布 `{"type":"sync"}` 信号，客户端通过 REST 拉取内容。移动端已使用更紧凑的 Protobuf。Web 端改用 Protobuf 客户端会增加包体积，只为每个信号省几个字节，因此保持 JSON。
- **不开 WebSocket 压缩。** permessage-deflate 为每个连接保留数十 KB 的压缩窗口，而帧本身只有几个字节。
- **网关不开上游长连接。** 长连接能在内网省一次 TCP 握手，但指向刚停止副本的连接会在 POST 发出后才失败，nginx 不会重试；副本故障切换更重要。

## 评审维度

| 维度 | 决定 |
|---|---|
| 实测依据 | 见“实测依据”。 |
| 范围 | 见“范围”。 |
| 上线 | 迁移 46 为在线变更，无需维护窗口。归档任务在部署后第一分钟启动，以每分钟 100 个会话消化积压。除非运营人员修改，清除按默认的 24 个月执行；删除无法恢复，如需全部保留，请在升级前设置 `IM_ARCHIVE_RETENTION_MONTHS=0`。 |
| 流程 | 见“流程”。 |
| 异常 | 存储桶不可用：归档暂停并计为失败；热数据读取正常；归档读取返回 503；恢复后自动继续。MySQL 锁丢失（连接断开）：本轮结束，下一分钟由其他副本接手。搜索超出预算：返回只匹配标题的结果并带 `partial`。超大会话：一个对象；超过 8 MB 不缓存。 |
| 审计 | 每个会话的 `archived_at`/`archived_by`（0 = 系统）。`retention_runs` 记录 `started_at`/`started_by`、`finished_at`/`finished_by` 和数量。设置变更照常带原因审计。 |
| 删除与保留 | 只有保留期清理会物理删除，在 `retention_months` 之后；默认 24 个月。热数据窗口只搬移数据，未先存储并校验的数据一概不删。 |
| 访问控制 | 归档读取与热数据读取使用同样的检查。设置仅运营人员可改。对象为私有，从不预签名。 |
| 计算 | 归档到期：`closed_at < UTC_TIMESTAMP(6) − INTERVAL hot_days DAY`。清除到期：`closed_at < UTC_TIMESTAMP(6) − INTERVAL retention_months MONTH`。 |
| 模式 | 设置页编辑两个值并需填写原因，下一轮生效。 |
| 字段依赖 | 无。允许保留期短于 `hot_days`：清理会同时删除两层数据。 |
| 状态操作 | 保留期设置的标签和帮助中心都提示：超过期限的删除不可撤销。 |
| 校验 | `hot_days` 7–3650；`retention_months` 0–600；`client_ip_days` 0–3650。 |
| 数据模型 | `object_deletions(id BIGINT PK, kind VARCHAR(16), object_key VARCHAR(255), attempts INT, created_at, created_by)`：清理提交后待删对象的发件箱。`conversation_archives(tenant_id, conversation_id, object_key VARCHAR(255), message_count INT, last_seq BIGINT, bytes BIGINT, sha256 BINARY(32), archived_at DATETIME(6), archived_by BIGINT NOT NULL DEFAULT 0, PK (tenant_id, conversation_id), FK → conversations)`。`retention_runs(id BIGINT PK, started_at, started_by, finished_at NULL, finished_by, conversations INT, objects INT, error VARCHAR(500) NULL)`。对象：gzip JSON `{"version":1,"tenant_id","conversation_id","last_seq","messages":[…],"attachments":[…],"inbound_email":[…],"outbound_email":[…]}`。 |
| 时间审计 | `archived_at`/`archived_by`、`started_at`/`started_by`、`finished_at`/`finished_by`。 |
| 索引 | `messages` 上删除：`message_id`，以及 `messages_ibfk_2` 及其外键。使用：`conversation_queue`（坐席分支）和 `conversation_waiting`（等待分支和到期扫描）。新增：`conversation_archives` 主键和 `retention_runs` 主键。 |
| DDL | 只用在线语句（见范围第 1 项）。回滚迁移：重新添加索引和外键；`conversation_archives` 有数据时拒绝回滚。 |
| 本地化 | 部分搜索提示、设置分组、标签和说明，覆盖 zh-CN、en-US 和 ms-MY。 |
| 配置 | `archive.hot_days`、`archive.retention_months` 和 `archive.client_ip_days` 为运行时设置，环境变量默认值为 `IM_ARCHIVE_HOT_DAYS`、`IM_ARCHIVE_RETENTION_MONTHS` 和 `IM_ARCHIVE_CLIENT_IP_DAYS`。存储桶复用 `IM_S3_*`。 |
| 状态 | 见“流程”。 |
| 核心流程影响 | 消息历史和附件下载增加归档分支。收件箱 SQL 重写，结果不变。发送路径少两条语句。 |
| 存量数据影响 | 部署后逐步归档关闭超过 90 天的会话。消息内容不变。 |
| 外部依赖 | 附件已在使用的 S3 兼容存储桶。 |
| 兼容性 | API 不变，仅收件箱分页新增可选字段 `partial`；忽略它的客户端照常工作。 |
| 冲突 | 归档与迟到写入：行锁加 `last_seq` 检查。归档与清理：各自的命名锁，清理以 `SKIP LOCKED` 锁定会话行，并在事务内复核读到的归档校验和。清理与对象删除失败：`object_deletions` 发件箱。归档与推送重试：有推送行的会话等待。 |
| 可测试性 | `TestArchiveMySQL`（Go、MySQL、内存存储桶）：访客和坐席的历史分页在归档前后逐字节一致；附件可从归档下载；写入被拒绝；损坏副本返回 503；保留期 0 保留全部；保留期 1 个月删除会话、其归档和附件对象，清空发件箱并记录一轮运行。现有收件箱、搜索、游标、队列和幂等测试在重写后的 SQL 上原样通过。`IMArchiveBacklog` 规则在 `alerts.test.yml` 中有 promtool 用例。 |
| 验收追溯 | 范围中的每一项都对应一个测试。 |
| 响应式交付 | 设置分组和收件箱提示复用现有响应式组件。 |
| 精度 | 阈值如上。归档后搜索无结果的耗时是按线性比例估算的，已注明。 |
