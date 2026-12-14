# Swift SDK and iOS demo

[简体中文](README.zh-CN.md)

Use Xcode 26.1 or later and Swift 6.2. The SDK targets iOS 16 and macOS 13 or later. Add this directory as a local Swift package and link `SevenLinkSupport`.

~~~swift
import Foundation
import SevenLinkSupport

let api = try SupportClient(origin: URL(string: "https://support.example.com")!)
let session = try await api.openGuest(tenant: "example-shop")
let client = try api.authenticated(session)
let conversation = try await client.createConversation(
    subject: "Shipping update", requestKey: UUID().uuidString
)
let messages = try await client.history(conversationId: conversation.id)
~~~

Reuse the original request key when retrying a send or conversation creation. Retain the listener returned by `client.watch()` in the foreground. Close it in the background and create a new listener on return. On sync, fetch history after the last processed sequence and deduplicate by sequence.

### Attachments, visitor context, and platform support

~~~swift
let context = ClientContext.app(item: ContextItem(type: .product, id: "sku-77", title: "Rain jacket", price: "RM 199"))
let room = try await client.createConversation(subject: "Order question", requestKey: key, context: context)
let sent = try await client.sendAttachment(conversationId: room.id, content: data, name: "receipt.pdf",
                                           kind: .file, requestKey: attachmentKey)
let bytes = try await client.downloadAttachment(conversationId: room.id, sequence: sent.sequence)
let preview = sent.attachment?.preview // nil: offer a download
~~~

- `sendAttachment` uploads at most `maxAttachmentBytes` (10 MiB) as `application/octet-stream` with the request key as `Idempotency-Key`. Reuse the key when retrying. Voice notes must be WebM, Ogg, MP4 (M4A), MP3, WAV, or AAC; the server verifies the type. `downloadAttachment` returns the bytes. `Message.attachment` carries the name, kind, media type, and size. The session allows 30 seconds per request, so large uploads need a fast connection.
- `attachmentPreview(name:kind:mediaType:)` and `Attachment.preview` match the Web SDK: voice notes play with the verified media type; files preview as image, audio, video, or PDF by extension. SVG, HTML, and other types return nil.
- `ClientContext.app(item:bundle:)` reports channel `app`, the device locale (BCP 47) and IANA time zone, the bundle display name and short version, and the OS version such as `iOS 18.1`. Values the server would reject are left out. Agents see these values as unverified. Backend-verified requester `attributes` are set by the integrating backend, not the SDK.
- Agents call `conversationContext(conversationId:)` for what the server observed and the client reported, and `inbox(query:cursor:limit:)` for inbox items with the requester profile (`kind`, `shop`, `name`).
- Merchant staff check `capabilities().platformSupport` and call `openPlatformSupport()` to get a platform requester session; pass it to `authenticated(_:)`. `identity()` returns the tenant name and the queue a requester session is bound to.

### Product cards

~~~swift
let card = Card(title: "Rain jacket", id: "sku-77", price: "RM 199", image: "https://shop.example/77.jpg",
                url: "https://shop.example/p/77", fields: [CardField(label: "Size", value: "M")])
let message = try await client.sendCard(conversationId: room.id, card: card, requestKey: cardKey)
// For received messages: show `message.card` when its template is Card.product, otherwise `message.body`.
~~~

- `sendCard(conversationId:card:requestKey:)` posts to `/v1/conversations/{id}/cards`; reuse the key when retrying. The title is required (up to 120 characters); `price` is display text (up to 32), `image` and `url` must be absolute HTTPS, and `fields` holds up to 4 label/value pairs. Empty optional values are not sent.
- Card messages have `kind == "card"` and `Message.card`; `body` holds the plain-text form, so show it when `card` is nil or its template is unknown.

### Push notifications

~~~swift
let client = try SupportClient(origin: origin, token: session.token, appId: "shop.app") // omit appId for the server's default app
try await client.registerDevice(installationId: installationId, platform: .apns, token: apnsToken)
let preferences = try await client.notificationPreferences()
try await client.setNotificationPreference(app: preferences.app, category: "promo.flash", enabled: false)
~~~

- `registerDevice(installationId:platform:token:)` sends the token with the client's `appId` (the server uses `default` when it is nil; another ID must be in the server's push configuration) and the device locale (BCP 47) and IANA time zone. Values the server would reject are left out. Register again on every launch.
- `notificationPreferences(app:locale:)` lists categories with a localized `name`, `kind`, `enabled`, `locked`, `defaultEnabled`, and `channels` (push, SMS, email and WhatsApp switches). `app` defaults to the client's `appId` and `locale` to the device locale.
- `setNotificationPreference(app:category:enabled:channel:)` switches one category, or every marketing category with `*`. `channel` is `.push`, `.sms`, `.email` or `.whatsapp`, or, when nil, every channel. A locked category fails with `SupportError.http(status: 409, ...)`.

### In-app inbox

~~~swift
let page = try await client.notificationInbox(cursor: "", limit: 30, unread: false)
_ = try await client.markNotificationsRead(ids: page.items.filter { $0.readAt == nil }.map(\.id))
~~~

- `notificationInbox(cursor:limit:unread:app:locale:)` returns one page, newest first, with `title`, `body`, `link`, `image`, `data`, and `readAt` for each item, `unread` for the whole app, and `nextCursor` for the next page. `limit` is 1–100; `app` and `locale` default as above.
- `markNotificationsRead(ids:app:)` marks up to 100 items and `markAllNotificationsRead(app:)` everything; both return how many were unread. `deleteInboxNotification(id:)` removes one item; an unknown item fails with `SupportError.http(status: 404, ...)`.

### Notification topics

~~~swift
let topics = try await client.notificationTopics()
try await client.leaveNotificationTopic(topic: topics[0].topic)
~~~

- `notificationTopics(app:)` lists the topics the person is in, in key order, with `subscribedAt`. Only the business server adds people to a topic; `app` defaults as above.
- `leaveNotificationTopic(topic:app:)` leaves one topic; `app` defaults to the client's `appId`, else `default`. A topic the person is not in fails with `SupportError.http(status: 404, ...)`.

`IncomingCall` maps each PushKit call ID to a stable CallKit UUID. Use `ringingCall` to verify the conversation, recipient, and expiry before presenting actions.

## Build and run

~~~sh
swift test --package-path ios
cd ios
xcodebuild -scheme SevenLinkSupport -destination 'generic/platform=iOS Simulator' build
xcodegen generate
xcodebuild -project SupportDemo.xcodeproj -scheme SupportDemo -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO build
~~~

Open the generated project in Xcode. Enter the HTTPS service URL and a test tenant. Create a conversation and exchange messages with a Web agent. Confirm that the demo resumes history after returning from the background.

For device acceptance, sign `im.sevenlink.iosdemo` with the Push Notifications capability. Enable PushKit in the server configuration and match the bundle ID and APNs environment. Enable the demo's microphone before testing. Verify CallKit presentation, accept and decline, and audio join after CallKit activates its audio session.

The demo uses Agora `RtcBasic` 4.6.2. Verify two-way audio with Web, mute, credential renewal after two minutes, and audio release on hangup.
