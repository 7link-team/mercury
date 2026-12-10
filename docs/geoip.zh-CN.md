# 多定位库 GeoIP

[English](geoip.md)

创建聊天会话时，Mercury 用所有已配置的 GeoIP 库查询客户端 IP，取各库支持度最高的结果，并按计划自动更新定位库，无需发版。

## 范围

- 库类型：MaxMind GeoLite2 City（`.mmdb`）、IP2Location LITE DB11（`.bin`）、DB-IP City Lite（`.mmdb`）、ip2region（`.xdb`，分 IPv4 和 IPv6 两个文件）。
- 静态文件：`IM_GEOIP_DB`，逗号分隔。按扩展名判断库类型，`.mmdb` 还读取文件元数据。静态文件不会被替换。
- 自动下载：`IM_GEOIP_SOURCES` 中的库下载到 `IM_GEOIP_DIR`。每个副本按 `IM_GEOIP_UPDATE_INTERVAL` 检查一次（默认 `24h`，范围 1h–744h），并原地替换。
- 访客面板显示选定的位置、国家结果一致的库数量，以及各库要求的署名。
- 不包含：付费版、ISP/ASN、经纬度、副本间共享下载缓存。

## 选择规则

1. 每个查到该地址的库按权重为国家投票。
   - 中国大陆（CN）：ip2region 6，IP2Location 4，DB-IP 3，GeoLite2 2。
   - 其他地区：GeoLite2 5，DB-IP 4，IP2Location 3，ip2region 1。
   - 无法识别类型的文件权重为 2。
   - 总分最高的国家胜出；平票时配置在前的库胜出。
   - 权重依据 2026 年 BigDataCloud 中国、马来西亚准确率报告和公开的城市覆盖率对比。
2. 在国家一致的库中选省份：得分为权重 × 10，每多一个库给出相同省份加 20，得分最高者胜出。
3. 再选城市：只考虑与选定省份一致的结果。得分为权重 × 10，每多一个库给出相同城市加 30，同时带省份的再加 10。GeoLite2 的 `accuracy_radius` 超过 100 km 时，其城市须有其他库佐证才采用。
4. 比较地名时忽略大小写、空格、标点、括号内的补充，以及"City""省""市"等后缀。
5. 其他数据处理：
   - ip2region 把香港、澳门、台湾标为 `CN`，这几处结果分别改为 HK、MO、TW。
   - `0`、`-`、`unknown` 以及 IP2Location 库返回的提示文字都视为空值。
   - 私有地址、回环地址和链路本地地址不做定位。

保存位置时同时记录 `geo_sources`（国家结果一致的库，可信度高的在前）和 `geo_checked`（给出结果的库数量）。

## 下载

| 库 | 来源 | 凭证 | 格式 | 检查方式 |
|---|---|---|---|---|
| `geolite2` | `download.maxmind.com` GeoLite2-City 固定链接 | `IM_GEOIP_MAXMIND_ACCOUNT_ID`、`IM_GEOIP_MAXMIND_LICENSE_KEY` | tar.gz | 先发 HEAD 请求。HEAD 不计入 MaxMind 每日 30 次下载限额。 |
| `ip2location` | `www.ip2location.com/download`，`DB11LITEBINIPV6`（同时覆盖 IPv4） | `IM_GEOIP_IP2LOCATION_TOKEN` | zip | 只在每月 1 日、15 日发布之后（UTC 01:15 起）下载，因为配额很小。 |
| `dbip` | `download.db-ip.com/free/dbip-city-lite-YYYY-MM.mmdb.gz`（先本月，再上月），最后用 jsDelivr 的 `dbip-city-lite` 镜像 | 无 | gzip | 条件请求（ETag、Last-Modified） |
| `ip2region` | GitHub raw `data/ip2region_v4.xdb`、`data/ip2region_v6.xdb` | 无 | 原始文件 | 条件请求 |

`IM_GEOIP_URL_<NAME>` 可替换默认地址，例如在 GitHub 或 db-ip.com 无法访问时改用内部镜像。NAME 可取 `GEOLITE2`、`IP2LOCATION`、`DBIP`、`IP2REGION_V4`、`IP2REGION_V6`。镜像必须提供相同格式的文件。

更新流程：
- 每次下载写入新文件 `<feed>-<时间><扩展名>`，打开后用 8.8.8.8 试查（IPv6 文件用 `2001:4860:4860::8888`）。
- 试查必须返回有效国家代码，才会替换旧库并删除旧文件。
- `<feed>.json` 记录文件名、ETag、Last-Modified，以及检查和更新时间。
- 启动时先加载已保存的副本，再发起网络请求，离线时也能定位。
- 检查失败时保留现有库，一小时内重试。
- 日志不包含凭证和查询参数。

## 评审维度

| 维度 | 结论 |
|---|---|
| 依据 | 2026-12-09 核对了以下资料：MaxMind 更新指南与 GeoLite EULA、IP2Location LITE 条款与 FAQ、ip2region 仓库、DB-IP Lite 许可、jsDelivr 响应头。ip2region v4/v6 和 DB-IP 的真实下载已通过 `TestDownloadPublicFeeds`。GeoLite2 和 IP2Location 需要用户账号，尚未对线上服务测试。 |
| 范围 | 见上文。 |
| 上线 | 默认关闭，静态文件照常可用。同时设置 `IM_GEOIP_DIR` 和 `IM_GEOIP_SOURCES` 后开始下载。未设 `IM_GEOIP_SOURCES` 时，只加载目录中已保存的副本。 |
| 流程 | 每个库：缺失 → 下载 → 已安装；已安装 → 检查 → 未变或替换。下载或试查失败时保留现有库。 |
| 异常 | 以下情况记日志并重试：无法连接、HTTP 错误、响应超过 1 GiB、压缩包损坏、返回 `NO PERMISSION` 文本而不是 zip、试查失败、磁盘错误。没有可用的库时不显示位置。基线迁移 之前记录的位置没有来源信息。 |
| 审计 | 每次更新记一条 Info 日志（库名、去掉参数的 URL），每次失败记一条警告。`<feed>.json` 记录时间。 |
| 删除与保留 | 替换成功后删除旧文件。GeoLite EULA 要求新版发布后 30 天内停用旧数据，只有更新持续成功才满足，请关注警告日志。已保存的位置随会话上下文一起保留。 |
| 权限 | 只有服务进程读取库文件。坐席可见范围见[访客信息](visitor-context.zh-CN.md)。 |
| 计算 | 按"选择规则"打分，全部为整数运算。 |
| 模式 | 没有界面编辑，由运维通过环境变量配置。 |
| 字段依赖 | 下载需要同时设置 `IM_GEOIP_DIR` 和 `IM_GEOIP_SOURCES`。`geolite2` 缺少任一 MaxMind 凭证、`ip2location` 缺少 Token 时跳过并告警。`IM_VISITOR_IP=off` 关闭全部定位。 |
| 状态动作 | 替换库时等待进行中的查询完成，再关闭旧库。 |
| 校验 | 来源取值为 `geolite2`、`ip2location`、`dbip`、`ip2region`，重复项忽略。URL 必须是 http 或 https。间隔范围 1h–744h。国家代码为两个 ASCII 字母。省份、城市最多 128 字节，按字符边界截断。`geo_sources` 最多 64 字节。 |
| 数据模型 | `conversation_contexts` 新增 `geo_sources VARCHAR(64) ascii NULL` 和 `geo_checked TINYINT UNSIGNED NOT NULL DEFAULT 0`。没有新的时间字段。 |
| 时间审计 | 没有新的 `xx_at` 字段。 |
| 索引 | 无。 |
| DDL | 基线架构（`00001_schema.sql`）包含上述两列。 |
| 多语言 | 一致性文案：zh-CN "{agree}/{checked} 个定位库一致"，en-US "{agree} of {checked} databases agree"，ms-MY "{agree} daripada {checked} pangkalan data sepadan"。署名保留各家要求的英文原文。ip2region 对中国地址返回中文地名，其他库返回英文。 |
| 配置 | 通过环境变量配置，由运维管理，很少变动。取值见"校验"。 |
| 状态 | 未知类型的库权重为 2。所有库都查不到时不显示位置行。各库不一致时取加权胜出者，并用一致数量提示不确定性。 |
| 核心流程影响 | 创建会话时照常做内存查询。 |
| 存量数据影响 | 基线架构（`00001_schema.sql`）包含可空列，旧数据不显示一致性文案。 |
| 外部依赖 | MaxMind（需账号，受 EULA 约束）、IP2Location（需账号，DB11 LITE 为 CC BY-SA 4.0）、DB-IP（CC BY 4.0）、ip2region（代码为 Apache-2.0，数据无单独许可）、GitHub、jsDelivr。显示位置的地方都附有要求的署名。 |
| 兼容性 | 兼容。`IM_GEOIP_DB` 照常可用，现在也接受 `.bin` 和 `.xdb`。 |
| 冲突 | 多个副本不能共用同一个 `IM_GEOIP_DIR`，Compose 为每个副本单独挂卷。 |
| 可测试性 | `internal/geoip` 覆盖：选择规则、地名比较、ip2region 解析、更新器（下载、条件请求、HEAD、发布节奏、回退、压缩格式、坏文件、重启）、下载源配置。`TestOpenFiles` 和 `TestDownloadPublicFeeds` 使用真实文件。`cmd/7link-im` 覆盖配置解析。HTTP 集成测试检查保存的来源。 |
| 验收追踪 | 访客面板显示一致性和署名。马来西亚演示会话显示"2 个定位库一致"（DB-IP 与 ip2region）。没有 Figma 稿，沿用现有访客面板。 |
| 响应式 | 署名占面板整行，手机宽度下自动换行。 |
| 精确性 | 准确率数据来自第三方报告。移动网络和东南亚的地址常被定位到首都，因此面板显示一致程度，不把位置当成确定事实。 |
