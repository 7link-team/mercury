# Android SDK and demo

[简体中文](README.zh-CN.md)

Use JDK 17, Android SDK 36, and the included Gradle wrapper. Run from the repository root.

~~~powershell
.\android\gradlew.bat -p android :sdk:assembleRelease :demo:assembleDebug
~~~

When consuming the local AAR, declare `io.github.centrifugal:centrifuge-java:0.8.1` and the Kotlin standard library in your application. Call the synchronous SDK methods from a worker thread. Use HTTPS for deployed services. The emulator can reach a host development server at `10.0.2.2`.

Launch the demo with a test tenant and create a conversation as a guest. Claim it in the Web workbench and exchange messages. The demo listens for Centrifuge sync events, fills history gaps by sequence after reconnecting, and refreshes history every 15 seconds. It reports read cursors and reuses the request key when retrying a send.

The SDK exposes `watch` for connection status and sync events. Callbacks run on the Centrifuge client thread. Dispatch UI updates to the main thread and close the returned `AutoCloseable` when finished. The SDK also handles conversations, history, read cursors, device registration, call signaling, and RTC credentials.

### Attachments, visitor context, and platform support

~~~kotlin
val context = ClientContext.app(applicationContext,
    ContextItem(ContextItemType.PRODUCT, id = "sku-77", title = "Rain jacket", price = "RM 199"))
val room = client.createConversation("Order question", requestKey, context = context)
val sent = client.sendAttachment(room.id, bytes, "receipt.pdf", AttachmentKind.FILE, attachmentKey)
val bytes = client.downloadAttachment(room.id, sent.sequence)
when (sent.attachment?.preview?.kind) { AttachmentPreviewKind.PDF -> showPdf(bytes); null -> offerDownload(bytes); else -> play(bytes) }
~~~

- `sendAttachment(conversationId, content, name, kind, requestKey)` uploads at most `MAX_ATTACHMENT_BYTES` (10 MiB) as `application/octet-stream` with the request key as `Idempotency-Key`. Reuse the key when retrying. Voice notes must be WebM, Ogg, MP4 (M4A), MP3, WAV, or AAC; the server verifies the type. `downloadAttachment(conversationId, sequence)` returns the bytes. `Message.attachment` carries the name, kind, media type, and size.
- `attachmentPreview(name, kind, mediaType)` and `Attachment.preview` match the Web SDK: voice notes play with the verified media type; files preview as image, audio, video, or PDF by extension. SVG, HTML, and other types return `null`, so offer a download instead.
- `ClientContext.app(context, item)` reports channel `app`, the device locale (BCP 47) and IANA time zone, the app label and version, and the Android release such as `Android 14`. Values the server would reject are left out. Agents see these values as unverified. Backend-verified requester `attributes` are set by the integrating backend, not the SDK.
- Agents call `conversationContext(conversationId)` for what the server observed and the client reported, and `inbox(query, cursor, limit)` for inbox items with the requester profile (`kind`, `shop`, `name`).
- Merchant staff check `capabilities().platformSupport` and call `openPlatformSupport()` to get a platform requester session; pass it to `authenticated`. `identity()` returns the tenant name and the queue a requester session is bound to.

### Product cards

~~~kotlin
val card = Card("Rain jacket", id = "sku-77", price = "RM 199", image = "https://shop.example/77.jpg",
    url = "https://shop.example/p/77", fields = listOf(CardField("Size", "M")))
val message = client.sendCard(room.id, card, cardKey)
history.forEach { if (it.card?.template == PRODUCT_CARD) showCard(it.card) else showText(it.body) }
~~~

- `sendCard(conversationId, card, requestKey)` posts to `/v1/conversations/{id}/cards`; reuse the key when retrying. The title is required (up to 120 characters); `price` is display text (up to 32), `image` and `url` must be absolute HTTPS, and `fields` holds up to 4 label/value pairs. Empty optional values are not sent.
- Card messages have `kind == "card"` and `Message.card`; `body` holds the plain-text form, so show it when `card` is null or its template is unknown.

### Push notifications

~~~kotlin
val client = SupportClient(origin, session.token, appId = "shop.app") // omit appId for the server's default app
client.registerDevice(installationId, PushPlatform.FCM, fcmToken)
val preferences = client.notificationPreferences()
client.setNotificationPreference(preferences.app, "promo.flash", enabled = false)
~~~

- `registerDevice` sends the token with the client's `appId` (the server uses `default` when it is null; another ID must be in the server's push configuration) and the device locale (BCP 47) and IANA time zone. Values the server would reject are left out. Register again on every launch.
- `notificationPreferences(app, locale)` lists categories with a localized `name`, `kind`, `enabled`, `locked`, `defaultEnabled`, and `channels` (push, SMS, email and WhatsApp switches). `app` defaults to the client's `appId` and `locale` to the device locale.
- `setNotificationPreference(app, category, enabled, channel)` switches one category, or every marketing category with `*`. `channel` is `PUSH`, `SMS`, `EMAIL` or `WHATSAPP` of `NotificationChannel`, or, when null, every channel. A locked category fails with `ApiException` status 409.

### In-app inbox

~~~kotlin
val page = client.notificationInbox(cursor = "", limit = 30, unread = false)
client.markNotificationsRead(page.items.filter { it.readAt == null }.map { it.id })
~~~

- `notificationInbox(cursor, limit, unread, app, locale)` returns one page, newest first, with `title`, `body`, `link`, `image`, `data`, and `readAt` for each item, `unread` for the whole app, and `nextCursor` for the next page. `limit` is 1–100; `app` and `locale` default as above.
- `markNotificationsRead(ids)` marks up to 100 items and `markAllNotificationsRead()` everything; both return how many were unread. `deleteInboxNotification(id)` removes one item; an unknown item fails with `ApiException` status 404.

### Notification topics

~~~kotlin
val topics = client.notificationTopics()
client.leaveNotificationTopic(topics.first().topic)
~~~

- `notificationTopics(app)` lists the topics the person is in, in key order, with `subscribedAt`. Only the business server adds people to a topic; `app` defaults as above.
- `leaveNotificationTopic(topic, app)` leaves one topic; `app` defaults to the client's `appId`, else `default`. A topic the person is not in fails with `ApiException` status 404.

With Agora enabled, choose **Join audio** in an accepted call and grant microphone access. The demo supports muting and releases audio on hangup or backgrounding.

## Test and verify notifications

~~~powershell
.\android\gradlew.bat -p android :sdk:createDebugUnitTestCoverageReport
.\android\gradlew.bat -p android :demo:assembleDebug :demo:assembleDebugAndroidTest
adb install -r android/demo/build/outputs/apk/debug/demo-debug.apk
adb install -r -t android/demo/build/outputs/apk/androidTest/debug/demo-debug-androidTest.apk
adb shell am instrument -w -r im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner
~~~

The SDK coverage report is at `android/sdk/build/reports/coverage/test/debug/index.html`. The JVM tests exercise the HTTP and WebSocket contracts. Emulator tests cover incoming-call notification registration, expiry, and duplicates.

To validate device delivery, configure FCM on the server and place the same Firebase project's `google-services.json` for `im.sevenlink.demo` in `android/demo/`. Rebuild, sign in, and select **Enable notifications**. Tapping a call notification opens its conversation. The demo checks that the call is still ringing before showing accept and decline actions.

To run the live messaging instrumentation test, provision a tenant on a test
Mercury server with guest sessions enabled. Pass the server origin and tenant
slug to the runner. On the standard emulator, use `10.0.2.2` for the host.

~~~sh
adb shell am instrument -w -r \
  -e mercuryEndpoint http://10.0.2.2:24960 \
  -e mercuryTenant android-test \
  im.sevenlink.demo.test/androidx.test.runner.AndroidJUnitRunner
~~~
