# SevenLinkSupport Swift SDK

[English](README.md)

使用 Xcode 26.1 或更新版本，Swift 6.2，iOS 16 或 macOS 13 起。通过 Xcode 的本地 Swift Package 入口添加此目录，链接 `SevenLinkSupport`。生产部署使用 HTTPS。

```swift
import Foundation
import SevenLinkSupport

let api = try SupportClient(origin: URL(string: "https://support.example.com")!)
let session = try await api.openGuest(tenant: "example-shop")
let client = try api.authenticated(session)
let conversation = try await client.createConversation(
    subject: "Shipping update", requestKey: UUID().uuidString
)
let messages = try await client.history(conversationId: conversation.id)
```

发送或创建会话重试时复用原请求键。实时监听通过 `client.watch()`，前台持有返回的监听对象，后台调用 `close()`，重新进入前台后创建监听。连接成功、重连或收到推送时，`events` 会发出 `.sync`。应用用最后一条已处理的消息序号补拉历史，并按序号去重。SDK 也提供设备令牌绑定、来电状态和 RTC 凭证接口。

### 附件、访客信息与联系平台

```swift
let context = ClientContext.app(item: ContextItem(type: .product, id: "sku-77", title: "Rain jacket", price: "RM 199"))
let room = try await client.createConversation(subject: "Order question", requestKey: key, context: context)
let sent = try await client.sendAttachment(conversationId: room.id, content: data, name: "receipt.pdf",
                                           kind: .file, requestKey: attachmentKey)
let bytes = try await client.downloadAttachment(conversationId: room.id, sequence: sent.sequence)
let preview = sent.attachment?.preview // nil 表示仅提供下载
```

- `sendAttachment` 以 `application/octet-stream` 上传不超过 `maxAttachmentBytes`（10 MiB）的内容，请求键作为 `Idempotency-Key`，重试时复用。语音须为 WebM、Ogg、MP4（M4A）、MP3、WAV 或 AAC，由服务端校验格式。`downloadAttachment` 返回文件内容。`Message.attachment` 包含文件名、类型、媒体类型和大小。会话的单次请求上限为 30 秒，大文件需要较快的网络。
- `attachmentPreview(name:kind:mediaType:)` 与 `Attachment.preview` 和 Web SDK 规则一致：语音按服务端校验的媒体类型播放；文件按扩展名预览图片、音频、视频或 PDF。SVG、HTML 和其他类型返回 nil。
- `ClientContext.app(item:bundle:)` 上报渠道 `app`、设备语言（BCP 47）、IANA 时区、Bundle 显示名称和版本号，以及 `iOS 18.1` 形式的系统版本。服务端会拒绝的值不会上报。坐席看到的这些值标记为未核实。已核实的 `attributes` 由集成方后端设置，SDK 不提供。
- 坐席调用 `conversationContext(conversationId:)` 查看服务端记录与客户端上报的信息，调用 `inbox(query:cursor:limit:)` 获取带发起人身份（`kind`、`shop`、`name`）的收件箱。
- 商家坐席检查 `capabilities().platformSupport`，调用 `openPlatformSupport()` 获得平台访客会话，再传给 `authenticated(_:)`。`identity()` 返回租户名称和访客会话绑定的队列。

### 商品卡片

```swift
let card = Card(title: "Rain jacket", id: "sku-77", price: "RM 199", image: "https://shop.example/77.jpg",
                url: "https://shop.example/p/77", fields: [CardField(label: "Size", value: "M")])
let message = try await client.sendCard(conversationId: room.id, card: card, requestKey: cardKey)
// 收到消息时：模板为 Card.product 时显示 message.card，否则显示 message.body
```

- `sendCard(conversationId:card:requestKey:)` 调用 `/v1/conversations/{id}/cards`，重试时复用请求键。标题必填（不超过 120 字符）；`price` 为展示文本（不超过 32 字符），`image` 与 `url` 须为完整 HTTPS 地址，`fields` 最多 4 组标签/值。空的可选字段不会发送。
- 卡片消息的 `kind` 为 `"card"`，内容在 `Message.card`；`body` 是纯文本形式，`card` 为 nil 或模板未知时显示 `body`。

### 推送通知

```swift
let client = try SupportClient(origin: origin, token: session.token, appId: "shop.app") // 省略 appId 时使用服务端默认应用
try await client.registerDevice(installationId: installationId, platform: .apns, token: apnsToken)
let preferences = try await client.notificationPreferences()
try await client.setNotificationPreference(app: preferences.app, category: "promo.flash", enabled: false)
```

- `registerDevice(installationId:platform:token:)` 上报令牌、客户端的 `appId`（为 nil 时服务端使用 `default`；其他值须在服务端推送配置中存在），以及设备语言（BCP 47）和 IANA 时区。服务端会拒绝的值不会上报。应用每次启动都应重新注册。
- `notificationPreferences(app:locale:)` 返回通知类别，包含本地化 `name`、`kind`、`enabled`、`locked`、`defaultEnabled` 和 `channels`（推送、短信、邮件和 WhatsApp 的开关）。`app` 默认为客户端的 `appId`，`locale` 默认为设备语言。
- `setNotificationPreference(app:category:enabled:channel:)` 开关单个类别，`*` 表示全部营销类别。`channel` 为 `.push`、`.sms`、`.email` 或 `.whatsapp`，为 nil 时作用于全部渠道。锁定的类别返回 `SupportError.http(status: 409, ...)`。

### 应用内收件箱

```swift
let page = try await client.notificationInbox(cursor: "", limit: 30, unread: false)
_ = try await client.markNotificationsRead(ids: page.items.filter { $0.readAt == nil }.map(\.id))
```

- `notificationInbox(cursor:limit:unread:app:locale:)` 按时间倒序返回一页，每项包含 `title`、`body`、`link`、`image`、`data` 和 `readAt`，另有整个应用的未读数 `unread` 和下一页游标 `nextCursor`。`limit` 为 1–100；`app` 和 `locale` 的默认值同上。
- `markNotificationsRead(ids:app:)` 标记最多 100 项已读，`markAllNotificationsRead(app:)` 标记全部已读，二者都返回原本未读的数量。`deleteInboxNotification(id:)` 删除一项；不存在的项返回 `SupportError.http(status: 404, ...)`。

### 通知主题

```swift
let topics = try await client.notificationTopics()
try await client.leaveNotificationTopic(topic: topics[0].topic)
```

- `notificationTopics(app:)` 按键名顺序返回当前用户所在的主题，包含加入时间 `subscribedAt`。只有业务服务端可以把用户加入主题；`app` 的默认值同上。
- `leaveNotificationTopic(topic:app:)` 退出一个主题；`app` 默认为客户端的 `appId`，为 nil 时为 `default`。用户不在该主题时返回 `SupportError.http(status: 404, ...)`。

`IncomingCall` 可读取 PushKit 事件，使用服务端呼叫 ID 生成稳定的 CallKit UUID。`ringingCall` 查询服务端状态，校验会话、接听者及有效期。

在 macOS 运行测试与 iOS Simulator 构建。

```sh
swift test --package-path ios
cd ios
xcodebuild -scheme SevenLinkSupport -destination 'generic/platform=iOS Simulator' build
```

## iOS 原生示例

在本目录运行 `xcodegen generate`，打开生成的 `SupportDemo.xcodeproj`。使用 Xcode 在模拟器运行，填入客服服务的 HTTPS 地址和测试租户。访客创建会话后，由 Web 坐席领取并互发消息。示例在前台通过 WebSocket 接收刷新信号，进入后台时关闭连接，回到前台按序号补拉。

在真机验证来电时，为 `im.sevenlink.iosdemo` 配置 Apple 开发签名和 Push Notifications capability，服务端 APNs 配置使用同一 Bundle ID，启用 `pushkit` 并匹配签名的 APNs 环境。原生示例登录后注册 PushKit。先在示例启用通话麦克风。坐席发起呼叫时，CallKit 显示系统来电界面，接听、拒绝和挂断通过客服服务端写入状态。CallKit 激活音频会话后，示例获取凭证并加入语音。应用内接听后可点「加入语音」。

Demo 采用 Agora `RtcBasic` 4.6.2，按凭证返回的 provider 选用媒体适配器。实际联调需启用该租户的 Agora 配置，验证 iOS 与 Web 双向音频、静音、超过两分钟的续签及挂断后音频释放。Swift 单测、模拟器构建和真机来电仍待在 Apple 环境验收。
