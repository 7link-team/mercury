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
