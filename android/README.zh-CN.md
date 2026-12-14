# Android SDK 与示例

[English](README.md)

使用 JDK 17、Android SDK 36 和项目附带的 Gradle Wrapper。在仓库根目录运行：

```powershell
.\android\gradlew.bat -p android :sdk:assembleRelease :demo:assembleDebug
```

SDK 模块可构建 AAR。直接使用本地 AAR 时，应用需同时声明 `io.github.centrifugal:centrifuge-java:0.8.1` 和 Kotlin 标准库依赖。示例模块生成可安装的调试 APK。SDK 的网络调用为同步操作，应用应从工作线程调用。部署地址使用 HTTPS。调试示例可以通过模拟器的 `10.0.2.2` 连接本机服务。

启动 Go 服务并准备一个测试租户。打开示例，填写服务地址和租户标识，以访客身份连接并创建会话。在 Web 工作台领取会话，使用两端分别发送消息。示例在前台通过 Centrifuge WebSocket 接收同步信号，连接或重连后按消息序号补拉，保留每 15 秒一次的历史同步。收到消息后上报已读。发送文本的重试复用原请求键。

SDK 提供 `watch` 监听实时状态和同步信号。回调运行在 Centrifuge 客户端线程，应用应将界面更新分派到主线程，并在停止监听时关闭返回的 `AutoCloseable`。SDK 还提供会话、文本消息、历史补拉、已读、设备令牌注册、来电信令和 RTC 凭证接口。示例可以发起、接听、拒绝和挂断通话信令。

### 附件、访客信息与联系平台

```kotlin
val context = ClientContext.app(applicationContext,
    ContextItem(ContextItemType.PRODUCT, id = "sku-77", title = "Rain jacket", price = "RM 199"))
val room = client.createConversation("Order question", requestKey, context = context)
val sent = client.sendAttachment(room.id, bytes, "receipt.pdf", AttachmentKind.FILE, attachmentKey)
val bytes = client.downloadAttachment(room.id, sent.sequence)
when (sent.attachment?.preview?.kind) { AttachmentPreviewKind.PDF -> showPdf(bytes); null -> offerDownload(bytes); else -> play(bytes) }
```

- `sendAttachment(conversationId, content, name, kind, requestKey)` 以 `application/octet-stream` 上传不超过 `MAX_ATTACHMENT_BYTES`（10 MiB）的内容，请求键作为 `Idempotency-Key`，重试时复用。语音须为 WebM、Ogg、MP4（M4A）、MP3、WAV 或 AAC，由服务端校验格式。`downloadAttachment(conversationId, sequence)` 返回文件内容。`Message.attachment` 包含文件名、类型、媒体类型和大小。
- `attachmentPreview(name, kind, mediaType)` 与 `Attachment.preview` 和 Web SDK 规则一致：语音按服务端校验的媒体类型播放；文件按扩展名预览图片、音频、视频或 PDF。SVG、HTML 和其他类型返回 `null`，应提供下载。
- `ClientContext.app(context, item)` 上报渠道 `app`、设备语言（BCP 47）、IANA 时区、应用名称和版本，以及 `Android 14` 形式的系统版本。服务端会拒绝的值不会上报。坐席看到的这些值标记为未核实。已核实的 `attributes` 由集成方后端设置，SDK 不提供。
- 坐席调用 `conversationContext(conversationId)` 查看服务端记录与客户端上报的信息，调用 `inbox(query, cursor, limit)` 获取带发起人身份（`kind`、`shop`、`name`）的收件箱。
- 商家坐席检查 `capabilities().platformSupport`，调用 `openPlatformSupport()` 获得平台访客会话，再传给 `authenticated`。`identity()` 返回租户名称和访客会话绑定的队列。

### 商品卡片

```kotlin
val card = Card("Rain jacket", id = "sku-77", price = "RM 199", image = "https://shop.example/77.jpg",
    url = "https://shop.example/p/77", fields = listOf(CardField("Size", "M")))
val message = client.sendCard(room.id, card, cardKey)
history.forEach { if (it.card?.template == PRODUCT_CARD) showCard(it.card) else showText(it.body) }
```

- `sendCard(conversationId, card, requestKey)` 调用 `/v1/conversations/{id}/cards`，重试时复用请求键。标题必填（不超过 120 字符）；`price` 为展示文本（不超过 32 字符），`image` 与 `url` 须为完整 HTTPS 地址，`fields` 最多 4 组标签/值。空的可选字段不会发送。
- 卡片消息的 `kind` 为 `"card"`，内容在 `Message.card`；`body` 是纯文本形式，`card` 为空或模板未知时显示 `body`。

### 推送通知

```kotlin
val client = SupportClient(origin, session.token, appId = "shop.app") // 省略 appId 时使用服务端默认应用
client.registerDevice(installationId, PushPlatform.FCM, fcmToken)
val preferences = client.notificationPreferences()
client.setNotificationPreference(preferences.app, "promo.flash", enabled = false)
```

- `registerDevice` 上报令牌、客户端的 `appId`（为空时服务端使用 `default`；其他值须在服务端推送配置中存在），以及设备语言（BCP 47）和 IANA 时区。服务端会拒绝的值不会上报。应用每次启动都应重新注册。
- `notificationPreferences(app, locale)` 返回通知类别，包含本地化 `name`、`kind`、`enabled`、`locked`、`defaultEnabled` 和 `channels`（推送、短信、邮件和 WhatsApp 的开关）。`app` 默认为客户端的 `appId`，`locale` 默认为设备语言。
- `setNotificationPreference(app, category, enabled, channel)` 开关单个类别，`*` 表示全部营销类别。`channel` 为 `NotificationChannel` 的 `PUSH`、`SMS`、`EMAIL` 或 `WHATSAPP`，为空时作用于全部渠道。锁定的类别返回状态 409 的 `ApiException`。

### 应用内收件箱

```kotlin
val page = client.notificationInbox(cursor = "", limit = 30, unread = false)
client.markNotificationsRead(page.items.filter { it.readAt == null }.map { it.id })
```

- `notificationInbox(cursor, limit, unread, app, locale)` 按时间倒序返回一页，每项包含 `title`、`body`、`link`、`image`、`data` 和 `readAt`，另有整个应用的未读数 `unread` 和下一页游标 `nextCursor`。`limit` 为 1–100；`app` 和 `locale` 的默认值同上。
- `markNotificationsRead(ids)` 标记最多 100 项已读，`markAllNotificationsRead()` 标记全部已读，二者都返回原本未读的数量。`deleteInboxNotification(id)` 删除一项；不存在的项返回状态 404 的 `ApiException`。

### 通知主题

```kotlin
val topics = client.notificationTopics()
client.leaveNotificationTopic(topics.first().topic)
```

- `notificationTopics(app)` 按键名顺序返回当前用户所在的主题，包含加入时间 `subscribedAt`。只有业务服务端可以把用户加入主题；`app` 的默认值同上。
- `leaveNotificationTopic(topic, app)` 退出一个主题；`app` 默认为客户端的 `appId`，为空时为 `default`。用户不在该主题时返回状态 404 的 `ApiException`。

启用服务端 Agora 提供方后，通话接通时可在示例点击 **Join audio** 并授权麦克风。加入后可以静音，挂断或退到后台时释放音频。Agora 依赖在示例应用内。Android 与 Web 的双向音频仍待集成验收。

## SDK 测试

在仓库根目录运行以下命令。报告位于 `android/sdk/build/reports/coverage/test/debug/index.html`。测试使用本地 HTTP 服务核对鉴权、会话、消息分页、通话和设备接口，并使用本地 WebSocket 服务验证 Centrifuge 握手、同步事件过滤和断开通知。

```powershell
.\android\gradlew.bat -p android :sdk:createDebugUnitTestCoverageReport
```

## Android 通知

使用同一个 Firebase 项目为 Go 服务配置 FCM，并为 `im.sevenlink.demo` 下载 `google-services.json` 放到 `android/demo/`。重新构建安装，访客登录后点击 **Enable notifications** 并授予 Android 通知权限。应用用系统通知显示来电。点击通知进入对应会话，服务端确认通话仍在响铃后才显示接听和拒绝。来电通知只包含通用标题，并在来电期限结束时自动消失。退出登录撤销服务端会话并清除本地通知。

在 Android 36 模拟器运行本地来电通知测试，验证通知订阅、过期过滤和重复推送。实际 FCM 到设备的投递需使用已配置的 Firebase 项目单独验证。

```powershell
.\android\gradlew.bat -p android :demo:assembleDebug :demo:assembleDebugAndroidTest
adb install -r android/demo/build/outputs/apk/debug/demo-debug.apk
adb install -r -t android/demo/build/outputs/apk/androidTest/debug/demo-debug-androidTest.apk
adb shell am instrument -w -r im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner
```
