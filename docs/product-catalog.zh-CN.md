# 商品目录与带规格的商品卡片

[English](product-catalog.md)

坐席经常回答商品问题，而多数商品有规格（SKU：颜色、尺码）。坐席实时搜索接入平台的商品目录，并发送由服务端根据平台数据生成、带所选规格的商品卡片。顾客发送正在浏览的商品及其规格。IM 不保存商品目录的副本。

用户于 2026-12-10 确认的决定：

1. **实时目录，不落库。** 坐席实时从平台搜索商品。新增一个基础设施配置 `IM_PLATFORM_CATALOG_URL`（基础地址）。未设置时功能关闭，`GET /v1/capabilities` 返回 `catalog: false`。
2. **IM 自己的密钥。** IM 用一把 Ed25519 密钥向平台证明身份：首次需要时生成，保存在 MySQL 中，私钥用 `IM_SETTINGS_KEY` 加密，多副本共用（唯一键插入，失败方读取胜出方的密钥）。公钥在 `GET /v1/platform/jwks.json`（公开，`Cache-Control` max-age 300）。每次目录请求带 `Authorization: Bearer <JWT>`：`iss` `7link-im`，`aud` 为 `IM_PLATFORM_CATALOG_URL` 的源，`iat`，`exp`（60 秒后），`jti`，`tenant`（租户 slug，即平台使用的组织 ID），`sub`（IM actor ID），`role`（`agent` 或 `requester`），并按会话或用户语言带上 `Accept-Language`。
3. **平台接口约定。** `GET {base}/products?q=&cursor=&limit=` → `{items: [product], next_cursor}`；`GET {base}/products/{id}` → product。product 为 `{id, title, image?, url?, price?, options: [{name, values}]（≤3）, variants: [{id, title?, options: {name: value}, price?, image?, url?, available}]（≤100）}`。IM 校验并规范化（与卡片相同的长度限制、只接受不带凭据的 https 链接、不允许控制字符和文字方向字符），丢弃无效的规格和条目而不是让整个响应失败，最多读取 1 MiB，最多等待 3 秒，不跟随到其他主机的重定向；失败时返回 503 和固定错误码 `catalog_unavailable`（并记录日志），平台返回 404 时返回 404。
4. **IM 接口。** `GET /v1/catalog/products?q=&cursor=` 仅供本组织坐席；`GET /v1/catalog/products/{id}?conversation_id=` 供坐席使用，请求方只能查询自己会话上下文中的商品（其他情况一律 404）。按组织和商品在内存中缓存 30 秒。
5. **带规格的卡片。** `Card` 新增 `variant_id`（≤128）；所选规格的选项值成为卡片字段（名称为选项名，值为选项值）。请求方的卡片仍由客户端提供、未经核实，现在可以带 `variant_id`。坐席发送卡片时提交 `{product_id, variant_id?}`：服务端从平台获取商品并自行生成卡片，标记为来自商品目录（`source: "catalog"`）。与现有卡片接口一样按请求键幂等。商品有规格但未选择时返回明确的校验错误；`available: false` 的规格可以发送，卡片显示缺货（`available` 保存在卡片中）。
6. **顾客侧规则。** 商品页提供了完整的规格选择时直接带上发送；缺失或不完整时，客户端先调用 `GET /v1/catalog/products/{id}?conversation_id=` 请顾客选择后再发送。配置了商品目录时，IM 核对请求方的 `variant_id` 是否属于该商品；未配置时照旧接受。

## 范围

包含：

1. 迁移 `00003_platform_signing_keys.sql`：表 `platform_signing_keys`。
2. `IM_PLATFORM_CATALOG_URL`（需要 `IM_MYSQL_DSN` 和 `IM_SETTINGS_KEY`）、签名密钥和 `GET /v1/platform/jwks.json`。
3. `GET /v1/catalog/products`、`GET /v1/catalog/products/{id}`、`POST /v1/conversations/{id}/catalog-cards`，以及 `GET /v1/capabilities` 中的 `catalog`。
4. `Card.variant_id`、`Card.available`、`Card.source`；配置了商品目录时核对客户端卡片的规格。
5. Web SDK：`catalogProducts`、`catalogProduct`、`sendCatalogCard`，类型 `Capabilities`、`CatalogProduct`、`CatalogVariant`、`CatalogOption`、`CatalogPage`，以及卡片的新字段。
6. OpenAPI（标签“Product catalog”；JWKS 接口在“Integration”下，附平台接口约定和示例）、帮助中心（配置表一行，以及“业务后端接入 → 商品目录”含 Spring Boot 示例，三种语言）、`docs/deployment`、`docs/features`。

不包含：

- Web 工作台和访客页以外的客户端；界面见[界面](#界面)。
- Android 和 iOS SDK（后续补充）。
- 签名密钥轮换和控制台中的密钥查看。表结构可以保存已退役的密钥（`active` 为 NULL），JWKS 发布所有已保存的密钥，因此以后增加轮换不需要改表。
- 发送时核对请求方卡片的库存或价格（它们仍未经核实）、数值价格、币种、购物车或订单。
- 平台侧对 IM 令牌的防重放（平台可以把 `jti` 记住 60 秒；示例没有这样做）。

## 上线

- 迁移 `00003` 只新增一张表。上一版本的程序会忽略它，可以滚动升级。
- 在每个副本都设置 `IM_PLATFORM_CATALOG_URL` 之前功能保持关闭；请在平台提供两个接口之后再设置。未设置的副本对目录接口返回 404、`catalog: false`，所以应在一次部署中为所有副本设置。
- 已有的卡片消息没有 `variant_id`、`available`、`source`，客户端照旧显示（未经核实）。

## 流程

坐席卡片：

| 步骤 | 条件 | 结果 |
|---|---|---|
| 搜索 | 已配置商品目录，调用方是坐席 | 一页商品；请求方 403；未配置 404 |
| 选择商品 | — | 调用 `GET /v1/catalog/products/{id}?conversation_id=` 获取最新规格和库存 |
| 发送 | 调用方是会话的负责坐席，会话未关闭 | 一条 `source: "catalog"` 的卡片消息 |
| 未选规格就发送 | 商品有规格 | 400 `variant_required`，不保存 |
| 发送未知规格 | 规格不在列表中（或因无效被丢弃） | 400 `unknown_variant` |
| 同一请求键、同一商品和规格重试 | — | 返回已保存的消息，不再调用平台 |
| 同一请求键、不同商品或规格 | — | 409 |
| 向已关闭会话发送 | 没有已保存的请求 | 409 |
| 非负责坐席、其他组织 | — | 404 |

顾客卡片：

| 页面选择 | 客户端动作 | 服务端检查 |
|---|---|---|
| 规格完整 | 带 `variant_id` 调用 `POST /v1/conversations/{id}/cards` | 已配置商品目录：规格必须属于 `id`（否则 400 `unknown_variant`）；未配置：接受 |
| 缺失或不完整 | 调用 `GET /v1/catalog/products/{id}?conversation_id=`，顾客选择后发送 | 同上 |
| 商品没有规格 | 不带 `variant_id` 发送 | 无 |

`source` 和 `available` 由服务端设置，客户端传入的值会被忽略。卡片的 `variant_id` 需要同时有 `id`（否则 400）。卡片就是消息，没有其他状态。

## 计算

不涉及金额计算：价格是平台提供的展示文本，最多 32 个字符。卡片的价格、图片和链接在规格有值时取规格的，否则取商品的。字段按平台给出的选项顺序排列，每项取规格的值；最多 3 个，在卡片 4 个字段的限制之内。令牌的 `exp` 为 `iat` + 60 秒。

## 接口

```http
GET  /v1/platform/jwks.json                                     getPlatformJWKS        （公开）
GET  /v1/catalog/products?q=&cursor=&limit=20                   searchCatalogProducts  （坐席）
GET  /v1/catalog/products/{id}?conversation_id=                 getCatalogProduct      （坐席；请求方：自己会话上下文中的商品）
POST /v1/conversations/{id}/catalog-cards                       sendCatalogCard        （负责坐席）
POST /v1/conversations/{id}/cards                               sendCard               （不变；卡片新增 variant_id）
GET  /v1/capabilities                                           getCapabilities        （新增 catalog）
```

请求和响应示例见[英文版](product-catalog.md#api)。对客户端需要区分处理的情况，错误详情是固定错误码：`catalog_unavailable`（503）、`variant_required`（400）、`unknown_variant`（400）。

## 界面

已在 Web 工作台和访客页实现（`web/src/catalog.ts`、`web/src/cards.ts`、`web/src/main.ts`；没有 Figma 稿）：

- **坐席商品选择。** 输入框工具栏的“商品”（购物袋）按钮，在 `capabilities.catalog` 为 true 时对分配给自己且未结束的在线会话显示。宽屏为输入框上方的弹出面板，手机为底部面板。搜索框（防抖 300 毫秒，回车立即搜索）列出商品的图片、标题、价格和编号；“加载更多”使用 `next_cursor`。未输入关键词时，会话上下文中的商品（类型为 `product` 或未填、目录中存在的编号）列在最前，标题“当前咨询商品”。没有规格的商品点选即发送（行上显示“发送”）；有规格的商品（行上显示“选择规格”）带 `conversation_id` 重新获取后进入规格选择。面板显示加载中、没有找到商品，以及失败（`catalog_unavailable` 等）并可重试。Esc 和关闭按钮把焦点还给按钮。
- **规格标签。** 每个选项一个单选组（方向键、Home、End 移动并选择；每组一个 Tab 停靠点）。在其他已选值下没有有货规格的值以文字“缺货”标出并划线，但仍可选择，因为缺货规格也可以发送。选择的值与其他已选值组合不出规格时，保留新值并去掉冲突的选择。所有选项都选定后显示该规格的价格、图片和库存。有规格的商品在选定之前“发送商品卡片”不可用。每次发送尝试保留同一个请求键，直到成功或商品、规格改变，重试不会重复发送。`variant_required` 和 `unknown_variant` 会重新获取商品并在发送按钮上方提示。
- **顾客规格选择。** 访客页与其他 `item_*` 参数一起读取 `?item_variant_id=` 和 `?item_variant=`，作为 `context.item.variant_id` 和 `variant` 上报。目录开启且有商品编号时，点“正在咨询”栏的“发送商品”会按会话获取商品：已知的 `item_variant_id` 直接发送；没有规格的商品不带规格发送；否则弹出对话框（手机为底部面板）显示同样的规格标签，按 `item_variant` 文本（如“颜色: 黑色 / 尺码: L”）预选，发送所选规格（取消则不发送）。卡片使用规格的价格、图片和链接，选项值作为字段。目录中不存在的商品（404）按页面描述发送，不带规格。目录关闭时照旧发送页面的卡片。该栏也读取同一商品，在页面未提供时显示其图片和价格，并显示规格状态：规格完整时为“白色 / L”，部分选择时为“黑色 · 尺码待选”，商品有规格而页面未选时为“请选择规格”。
- **卡片。** 目录卡片显示“商家已核实”；客户端卡片仍对坐席显示“顾客提供，未经核实”。`available: false` 在价格旁显示“缺货”标记，双方都可见。

### 规划文案

三种语言的文案见[英文版的规划文案表](product-catalog.md#planned-copy)（zh-CN、en-US、ms-MY 同一张表）。

## 评审维度

| 维度 | 结论 |
|---|---|
| 依据 | 上述用户决定。项目来源：`internal/support/card.go` 中的 `Card` 和 `httpsURL`（标题 120、价格 32、最多 4 个字段，名称 32、值 120，https 且不带凭据）；`identity.go` 中的 `singleLine` 和 `unsafeRune`（控制字符和文字方向字符）；`visitor_context.go` 中的 `ContextItem.variant_id`；`internal/platformauth` 中的平台 JWT 处理（`ParseJWKS`、Ed25519 验签、JWKS 地址只允许回环主机用 HTTP）；`internal/settings/store.go` 中用 `IM_SETTINGS_KEY` 做 AES-GCM 加密的密文保存；`chat.go` 中按 `request_key` 幂等发送；`conversationContext` 中坐席可见会话的条件；`isDuplicateKey` 处理唯一键竞争。 |
| 范围 | 见[范围](#范围)。 |
| 上线 | 见[上线](#上线)。 |
| 流程 | 见[流程](#流程)。 |
| 异常 | 未配置：目录接口和 JWKS 返回 404，`catalog: false`。搜索无结果：`{"items": []}`。平台不可达、超过 3 秒、返回 404 以外的非 200、响应超过 1 MiB、JSON 格式错误、重定向到其他源或超过 3 次、单个商品查询结果无效、搜索返回 404：503 `catalog_unavailable`，并记录组织和路径。商品 404：404。无效的搜索条目或规格：丢弃并在警告日志中计数。全部规格都无效的商品：搜索中丢弃，单个查询返回 503。超过 3 个选项或 100 个规格：商品无效。搜索条目多于 `limit`：取前 `limit` 个。不是 1–512 个可打印 ASCII 字符的游标：丢弃（没有下一页）。签名密钥无法解密（例如更换了 `IM_SETTINGS_KEY`）：目录调用和 JWKS 返回 503，记录错误日志。超长文本：按卡片限制拒绝，从不截断。 |
| 审计 | 目录卡片就是消息：作者、时间、请求键和完整卡片 JSON 与其他消息一样保存和归档。签名密钥记录 `created_at`/`created_by`（0，表示系统）。平台失败写入日志（`catalog request failed`、`catalog products dropped`、`catalog product is invalid`），带组织 slug、路径和状态码。成功的目录调用不逐条记录；平台能看到每次的 `jti`、`tenant`、`sub`、`role`。 |
| 删除与保留 | 除已发送卡片中的内容外不保存任何目录数据，卡片遵循消息的保留和归档规则。签名密钥无期限保留；删除该记录（运维操作）后，下次需要时会生成新密钥，平台缓存的 JWKS 在 5 分钟内刷新。商品缓存只在进程内存中保留最多 30 秒、最多 2,048 条。 |
| 权限 | 客户端：任何持有令牌的会话。搜索：会话所属组织的坐席；请求方 403。查询：坐席（带 `conversation_id` 时只能是自己在收件箱中可见的会话，否则 404）；请求方必须带自己会话的 `conversation_id`，且只能查询该会话上下文中的商品（类型为 `product` 或为空），否则 404。目录卡片：会话的负责坐席；其他坐席和其他组织 404；请求方 403。租户：来自会话；平台通过 `tenant` 收到会话所属组织的 slug，必须据此限定商品范围。JWKS：公开。 |
| 计算 | 见[计算](#计算)。 |
| 模式 | 搜索（列表）：关键词、游标、条数。查看：单个商品及其规格。新建：目录卡片（坐席）或客户端卡片（请求方）。没有编辑和删除：卡片就是消息。 |
| 字段依赖 | 客户端卡片的 `variant_id` 需要 `id`。目录卡片的 `variant_id` 在商品有规格时必填，商品没有规格时必须为空（否则 400 `unknown_variant`）。请求方查询必须带 `conversation_id`，坐席可选（用于确定语言）。价格、图片和链接从规格回退到商品。`available` 和 `source` 只由服务端设置。`Accept-Language`：与会话相关的调用取会话语言，否则取调用方 `Accept-Language` 的第一个标签，都没有则不带。 |
| 状态操作 | 发送卡片：不另外确认（规划面板中的“发送”即确认）；失败时显示对应提示；已发送的卡片不能撤回。用同一请求键重试是安全的。搜索和查询除缓存和首次生成密钥外对 IM 没有副作用。 |
| 校验 | `q` 最多 100 个字符、单行（否则 400）；`cursor` 最多 512 个字符（更长 422），只能是可打印 ASCII（否则 400）；`limit` 1–50（默认 20，超出 422）；商品 ID 1–128 个字符、单行；`request_key` 为 `^[A-Za-z0-9_-]{1,36}$`。平台数据：商品 `id` 1–128，`title` 1–120，`price` 最多 32，`image`/`url` 为不带凭据的 https，最多 2,048，不含空格、引号、尖括号和反斜杠；选项 0–3 个，名称互不相同、1–32 个字符，值 1–100 个、互不相同、每个 1–120 个字符；规格 0–100 个，ID 互不相同、1–128 个字符，`title` 最多 120，`options` 为每个选项指定恰好一个已列出的值，`available` 为布尔值（缺省视为 false）。文本会去除首尾空白，不得包含控制字符或文字方向字符（U+202A–U+202E、U+2066–U+2069、U+200E、U+200F、U+061C）。卡片 `variant_id` 最多 128。 |
| 数据模型 | 见 [DDL](#ddl)。`kid` 是公钥的 RFC 7638 指纹。`public_key` 是 32 字节的 Ed25519 公钥。`private_key` 为 `{"sealed": base64(nonce ‖ AES-256-GCM(seed))}`，附加数据为 `platform_signing_key:<kid>`。`active` 为 1 表示签名密钥，NULL 表示已退役。`messages.card` 中的卡片 JSON 新增 `variant_id`、`available`、`source`（不改列）。 |
| 时间审计 | `created_at` 配 `created_by BIGINT NOT NULL DEFAULT 0`（0 表示系统）。没有其他时间字段。卡片消息使用已有的 `messages.created_at` 和作者。 |
| 索引 | 主键 `kid`。唯一键 `platform_signing_key_active (active)`：MySQL 唯一索引允许多个 NULL，所以“只有一把启用的密钥”用普通唯一键即可实现；并发插入的失败方收到重复键错误后读取胜出方的记录（PostgreSQL 会用部分唯一索引 `WHERE active`，本项目不用）。读取为 `WHERE active = 1`（走唯一索引），JWKS 对只有一条或几条记录的表做全表扫描。 |
| DDL | 见 [DDL](#ddl)。 |
| 本地化 | 目录文本由平台按 IM 发送的 `Accept-Language` 提供。接口错误详情是固定错误码；规划界面将其映射为[规划文案](#规划文案)（zh-CN、en-US、ms-MY；马来文最长，标签和按钮需要换行）。帮助中心三种语言内容齐全，章节 ID 相同。没有缺失的源文案。 |
| 配置 | `IM_PLATFORM_CATALOG_URL`：只来自环境变量，由部署运维设置，很少变更，重启生效；HTTPS，回环主机可用 HTTP；不能带凭据、查询参数或片段；需要 `IM_MYSQL_DSN` 和 `IM_SETTINGS_KEY`（否则启动失败）。代码中固定：超时 3 秒、响应 1 MiB、最多 3 次同源重定向、缓存 30 秒最多 2,048 条、令牌 60 秒、JWKS `Cache-Control` 5 分钟、每个副本复用 JWKS 1 分钟。枚举：`role` 为 `agent`、`requester`；`source` 为 `catalog`。 |
| 状态 | 默认：功能关闭。未定义：没有 `source` 的卡片由客户端提供（未经核实）；没有 `available` 的卡片没有库存信息。有歧义：规格缺少 `available` 时视为不可购买；缓存可能返回最多 30 秒前的数据。 |
| 核心流程影响 | 发送卡片：配置了商品目录时，带 `variant_id` 的客户端卡片会向平台核对一次（有缓存），并可能返回 400 `unknown_variant` 或 503。会话、派单、归档和保留的其他部分不变。 |
| 存量数据影响 | 升级：新增空表 `platform_signing_keys`。回退：删除该表，即删除 IM 的签名密钥；之后再升级时会在首次需要时生成新密钥。已有消息不变。 |
| 外部依赖 | 接入平台的商品目录接口（两个 GET 接口）以及验证 EdDSA JWT 的能力（Spring Boot 示例使用 Nimbus JOSE + JWT 和 Tink）。密钥依赖 MySQL。没有其他服务。 |
| 兼容性 | 兼容升级。新增接口和可选字段；`Capabilities.catalog` 是新的必返字段，旧客户端会忽略。配置了商品目录时，规格不存在的请求方卡片由原来的接受改为拒绝（按决定 6）。 |
| 冲突 | 两个副本同时生成密钥时在唯一键 `active` 上竞争，一方胜出，另一方读取它。同一会话不会有两个坐席同时发送（只有负责坐席可以发送）。同一请求键换了商品或规格：409。重试期间商品发生变化也不会产生两条消息（请求键在会话和作者范围内唯一）。 |
| 可测试性 | Go，`internal/httpserver/catalog_test.go`（`TestProductCatalogMySQL`，MySQL，用 httptest 模拟平台，每次请求都用 IM 的 `/v1/platform/jwks.json` 验签）：不安全的地址和缺少 `IM_SETTINGS_KEY` 时拒绝配置；两个服务的 16 个并发请求只生成一把密钥，私钥在 MySQL 中加密；JWKS 的 `Cache-Control`；声明（`iss`、`aud`、`tenant`、`sub`、`role`、60 秒有效期、唯一 `jti`）以及来自请求头和会话的 `Accept-Language`；搜索规范化（http 图片、文字方向字符标题、101 个规格、非对象条目被丢弃；无效规格被丢弃）；`limit` 和游标透传；格式错误的分页、重定向、101 个规格的查询、3 秒超时 → 503 `catalog_unavailable`；平台 404 → 404；请求方搜索 403；请求方只能查询自己会话上下文中的商品；30 秒缓存；目录卡片（规格字段，价格、图片、链接回退，`available` 为 false 和 true，`source`，纯文本正文，`variant_required`，包括被丢弃规格在内的 `unknown_variant`，无规格商品，重试返回同一条消息，同一请求键换规格 409，非负责坐席和其他组织 404，请求方 403）；请求方卡片 `variant_id` 核对，`source`/`available` 被忽略；功能关闭（capabilities、404、规格照旧接受）。`internal/support/catalog_test.go`：规范化规则和卡片生成。`card_test.go`：规格校验和 `sameCard`。Web：`web/test/sdk.mjs` 覆盖新增 SDK 调用和错误码。 |
| 验收追溯 | 决定 1 → 功能关闭和 capabilities 测试。决定 2 → 并发生成密钥、JWKS 和声明测试。决定 3 → 规范化、超时、503 和 404 测试。决定 4 → 权限测试和缓存测试。决定 5 → 目录卡片测试。决定 6 → 请求方卡片测试。规划界面尚无 Figma 稿，属于工作台改版的缺失项。 |
| 响应式交付 | 随工作台改版规划：桌面（1200 px 及以上）商品面板显示在会话旁，宽 420 px，结果在面板内滚动；平板（768–1199 px）以抽屉形式覆盖在会话上，行和标签 44 px；手机（320–767 px）为全高底部面板，位于屏幕键盘安全区之上，标题两行，标签换行，“发送”固定在底部。顾客规格选择在手机上是底部面板，在平板和桌面上是对话框。本次未实现界面，因此暂无截图。 |
| 精确性 | 上述所有限制均由服务端强制并有测试覆盖，界面部分为规划。“实时”指每次搜索和每次未命中缓存的查询都调用平台。 |

## DDL

```sql
CREATE TABLE `platform_signing_keys` (
  `kid` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `public_key` varbinary(32) NOT NULL,
  `private_key` json NOT NULL,
  `active` tinyint DEFAULT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`kid`),
  UNIQUE KEY `platform_signing_key_active` (`active`),
  CONSTRAINT `platform_signing_key_active_flag` CHECK ((`active` is null) or (`active` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
```

回退：`DROP TABLE IF EXISTS platform_signing_keys`。

## 与模型规范的差异

- 密钥表没有 `tenant_id`：IM 是平台的一个客户端，一把密钥服务所有组织，组织通过 `tenant` 声明传递。
- `kid` 使用 RFC 7638 指纹，每个副本都能从密钥推导出相同的 ID。
- 三种目录情况的错误详情是错误码（`catalog_unavailable`、`variant_required`、`unknown_variant`）而不是句子，方便客户端匹配。
- 平台省略规格的 `available` 时视为 false。
- 违反约定的单个商品查询返回 503 而不是 404，因为商品存在、问题在平台。
- 搜索接口新增 `limit`（1–50，默认 20）并透传给平台。

## 待决问题

1. 尚未实现签名密钥轮换（新密钥先发布再使用，旧密钥 5 分钟后退役）。建议：在部署要求定期轮换时再加；表结构已支持退役密钥。
2. 平台不可用时，带 `variant_id` 的请求方卡片返回 503。建议：保持失败即拒绝，因为规则要求 IM 校验规格；客户端可以不带规格发送。
3. 请求方卡片不核对上下文商品和价格。建议：按决定保持未经核实；坐席依赖目录卡片获得核实数据。
