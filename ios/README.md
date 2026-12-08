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
