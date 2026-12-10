import Foundation
import XCTest
@testable import SevenLinkSupport

final class SupportClientTests: XCTestCase {
    func testResumesRequesterSession() async throws {
        let client = try client()
        let session = try await client.resumeRequester(token: "guest-token")
        XCTAssertEqual(session.actorId, "visitor")
        XCTAssertEqual(session.expiresAt, "2027-01-02T03:04:05Z")
        do {
            _ = try await client.resumeRequester(token: "agent-token")
            XCTFail("Expected the requester sign-in to reject an agent session")
        } catch SupportError.http(status: 403, detail: _) {}
    }

    func testGuestAndAuthorizedHistory() async throws {
        let client = try client()
        let guest = try await client.openGuest(tenant: "sample")
        XCTAssertEqual(guest.actorId, "visitor")
        let signedIn = try client.authenticated(guest)
        let messages = try await signedIn.history(conversationId: "room", after: 41, limit: 25)
        XCTAssertEqual(messages.map(\.sequence), [42])
        XCTAssertEqual(messages.first?.authorId, "agent")
        let (endpoint, token) = try signedIn.realtimeEndpoint()
        XCTAssertEqual(endpoint.absoluteString, "wss://example.test:8443/connection/websocket")
        XCTAssertEqual(token, "guest-token")
    }

    func testValidatesOriginAndPreservesServerErrors() async throws {
        XCTAssertThrowsError(try SupportClient(origin: URL(string: "http://example.test")!))
        let authorized = try client(token: "guest-token")
        do {
            _ = try await authorized.history(conversationId: "room", limit: 101)
            XCTFail("Expected invalid pagination")
        } catch SupportError.invalidPagination {}
        do {
            _ = try await authorized.history(conversationId: "closed-room")
            XCTFail("Expected forbidden response")
        } catch SupportError.http(status: 403, detail: let detail) {
            XCTAssertEqual(detail, "Forbidden conversation")
        }
    }

    func testIncomingCallCoordinatesCallKitAndServerState() async throws {
        let push = try XCTUnwrap(IncomingCall(payload: [
            "event": "incoming_call", "call_id": "D54RGEK7PT8YCWUGHTSXJMV8UR",
            "conversation_id": "room", "expires_at": "2027-01-02T03:04:05.123456Z"
        ]))
        XCTAssertEqual(push.callKitId.uuidString.lowercased(), "3a1b7c31-8086-88c1-854e-48d772991997")
        let client = try client(token: "guest-token")
        let active = try await push.ringingCall(client: client, actorId: "visitor", now: .distantPast)
        XCTAssertEqual(active?.id, push.id)
        let otherActor = try await push.ringingCall(client: client, actorId: "other-visitor", now: .distantPast)
        XCTAssertNil(otherActor)
        let expired = try await push.ringingCall(client: client, actorId: "visitor", now: .distantFuture)
        XCTAssertNil(expired)
        XCTAssertNil(IncomingCall(payload: ["event": "incoming_call", "call_id": "call"]))
    }

    func testAttachmentsTransferBinaryWithIdempotency() async throws {
        let client = try client(token: "merchant-token")
        let sent = try await client.sendAttachment(conversationId: "room", content: Data("private content".utf8),
                                                   name: "附件 a+b.txt", kind: .file, requestKey: "request-4")
        XCTAssertEqual(sent.attachment, Attachment(name: "附件 a+b.txt", kind: .file, mediaType: "application/octet-stream", size: 15))
        let downloaded = try await client.downloadAttachment(conversationId: "room", sequence: 12)
        XCTAssertEqual(String(decoding: downloaded, as: UTF8.self), "private content")
        do {
            _ = try await client.downloadAttachment(conversationId: "room", sequence: 0)
            XCTFail("Expected an invalid sequence")
        } catch SupportError.invalidPath {}
        let history = try await client.history(conversationId: "voice-room")
        XCTAssertEqual(history.first?.attachment?.preview, AttachmentPreview(kind: .audio, mediaType: "audio/mp4"))
        XCTAssertNil(history.last?.attachment)
    }

    func testProductCardsSendOnlySetFieldsAndDecodeLeniently() async throws {
        let client = try client(token: "merchant-token")
        let card = Card(title: "Rain Jacket 雨衣", id: "sku-77", price: "RM 199", image: "",
                        url: "https://shop.example/p/77", fields: [CardField(label: "Size", value: "M")])
        let sent = try await client.sendCard(conversationId: "room/1", card: card, requestKey: "card-id")
        XCTAssertEqual(sent.kind, "card")
        XCTAssertEqual(sent.card, Card(title: "Rain Jacket 雨衣", id: "sku-77", price: "RM 199",
                                       url: "https://shop.example/p/77", fields: [CardField(label: "Size", value: "M")]))
        let history = try await client.history(conversationId: "card-room")
        XCTAssertEqual(history.count, 3)
        XCTAssertNil(history[0].card)
        XCTAssertNil(history[0].kind)
        XCTAssertEqual(history[1].card, Card(title: "Gift", template: "bundle"))
        XCTAssertNil(history[2].card)
        XCTAssertEqual(history[2].body, "?")
    }

    func testAttachmentPreviewsFollowVerifiedVoiceTypesAndExtensions() {
        XCTAssertEqual(attachmentPreview(name: "voice-1.webm", kind: .voice, mediaType: "audio/webm"),
                       AttachmentPreview(kind: .audio, mediaType: "audio/webm"))
        XCTAssertEqual(attachmentPreview(name: "录音.MP3", kind: .voice, mediaType: "audio/mpeg"),
                       AttachmentPreview(kind: .audio, mediaType: "audio/mpeg"))
        let previews: [(String, AttachmentPreviewKind, String)] = [
            ("Photo.JPG", .image, "image/jpeg"), ("scan.png", .image, "image/png"), ("a.b.webp", .image, "image/webp"),
            ("note.mp3", .audio, "audio/mpeg"), ("note.wav", .audio, "audio/wav"), ("memo.m4a", .audio, "audio/mp4"),
            ("clip.mp4", .video, "video/mp4"), ("IMG_0001.MOV", .video, "video/quicktime"), ("invoice.pdf", .pdf, "application/pdf")
        ]
        for (name, kind, type) in previews {
            XCTAssertEqual(attachmentPreview(name: name, kind: .file, mediaType: "application/octet-stream"),
                           AttachmentPreview(kind: kind, mediaType: type), name)
        }
        for name in ["report.docx", "archive.zip", "noextension", "image.svg", "page.html", ".pdf.exe", "x.pdfx"] {
            XCTAssertNil(attachmentPreview(name: name, kind: .file, mediaType: "application/octet-stream"), name)
        }
    }

    func testPlatformSupportIdentityAndInboxRequesters() async throws {
        let client = try client(token: "merchant-token")
        let capabilities = try await client.capabilities()
        XCTAssertTrue(capabilities.platformSupport)
        XCTAssertFalse(capabilities.attachments)
        let platform = try await client.openPlatformSupport()
        XCTAssertEqual(platform.token, "platform-token")
        let identity = try await client.identity()
        XCTAssertEqual(identity.queueId, "queue/1")
        XCTAssertEqual(identity.tenant.name, "Platform 平台")
        let page = try await client.inbox(query: "new + old", cursor: "cursor/1", limit: 10)
        XCTAssertEqual(page.nextCursor, "cursor/2")
        XCTAssertEqual(page.items.first?.requester, RequesterProfile(kind: "merchant", shop: "Shop A", name: "Shop A · ops"))
        XCTAssertEqual(page.items.first?.readSequence, 1)
        XCTAssertEqual(page.items.last?.conversation.subject, "Invoice")
        XCTAssertNil(page.items.last?.requester)
        do {
            _ = try await client.inbox(limit: 0)
            XCTFail("Expected invalid pagination")
        } catch SupportError.invalidPagination {}
    }

    func testConversationsCarryClientContextAndAgentsReadIt() async throws {
        let context = ClientContext.app(
            name: " Shop\u{7}App " + String(repeating: "x", count: 80), version: "2.4.1", platform: "iOS 18.1",
            locale: "ms-MY", timeZone: "Asia/Kuala_Lumpur",
            item: ContextItem(type: .product, id: "sku-77", title: "Rain Jacket", url: "data:text/html,x", price: "RM 199"))
        XCTAssertEqual(context.channel, .app)
        XCTAssertEqual(context.appName?.unicodeScalars.count, 64)
        XCTAssertEqual(context.appName?.contains("\u{7}"), false)
        XCTAssertEqual(context.item, ContextItem(type: .product, id: "sku-77", title: "Rain Jacket", price: "RM 199"))
        let bare = ClientContext.app(name: nil, version: " ", platform: "iOS 18.1", locale: "und", timeZone: "GMT+08:00",
                                     item: ContextItem(title: " "))
        XCTAssertEqual(bare, ClientContext(channel: .app, appPlatform: "iOS 18.1"))

        let client = try client(token: "merchant-token")
        let created = try await client.createConversation(subject: "Jacket", requestKey: "create-id", context: context)
        XCTAssertEqual(created.id, "room")

        let seen = try await client.conversationContext(conversationId: "A/B")
        XCTAssertEqual(seen.clientIp, "203.0.113.9")
        XCTAssertEqual(seen.location, VisitorLocation(countryCode: "MY", region: nil, city: "Kuala Lumpur"))
        XCTAssertEqual(seen.reported.channel, .app)
        XCTAssertEqual(seen.reported.timeZone, "Asia/Kuala_Lumpur")
        XCTAssertEqual(seen.reported.item, ContextItem(type: .order, id: "A-1"))
        XCTAssertEqual(seen.requester, RequesterProfile(kind: "customer", shop: nil, name: "Aminah"))
        XCTAssertEqual(seen.attributes, ["member_level": "Gold"])
    }

    private func client(token: String? = nil) throws -> SupportClient {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [ContractFixture.self]
        return try SupportClient(origin: URL(string: "https://example.test:8443")!, token: token,
                                 transport: URLSession(configuration: config))
    }
}

private final class ContractFixture: URLProtocol, @unchecked Sendable {
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        let url = request.url!
        let authorization = request.value(forHTTPHeaderField: "Authorization")
        let components = URLComponents(url: url, resolvingAgainstBaseURL: false)
        let rawPath = components?.percentEncodedPath
        let query = components?.percentEncodedQuery
        let body = Self.body(of: request)
        let status: Int
        let json: String
        switch (request.httpMethod, url.path, authorization) {
        case ("GET", "/v1/session", "Bearer guest-token"):
            status = 200
            json = #"{"actor_id":"visitor","role":"guest","expires_at":"2027-01-02T03:04:05Z"}"#
        case ("GET", "/v1/session", "Bearer agent-token"):
            status = 200
            json = #"{"actor_id":"agent","role":"agent","expires_at":"2027-01-02T03:04:05Z"}"#
        case ("POST", "/v1/tenants/sample/guest-sessions", nil):
            status = 200
            json = #"{"token":"guest-token","actor_id":"visitor","expires_at":"2027-01-02T03:04:05Z"}"#
        case ("GET", "/v1/conversations/room/messages", "Bearer guest-token") where url.query == "after=41&limit=25":
            status = 200
            json = #"[{"sequence":42,"author_id":"agent","body":"Hello"}]"#
        case ("GET", "/v1/conversations/closed-room/messages", "Bearer guest-token"):
            status = 403
            json = #"{"detail":"Forbidden conversation"}"#
        case ("GET", "/v1/calls", "Bearer guest-token"):
            status = 200
            json = #"[{"id":"D54RGEK7PT8YCWUGHTSXJMV8UR","conversation_id":"room","caller_id":"agent","callee_id":"visitor","state":"ringing","deadline":"2027-01-02T03:04:05Z"}]"#
        case ("GET", "/v1/capabilities", "Bearer merchant-token"):
            status = 200
            json = #"{"voice":true,"attachments":false,"platform_support":true}"#
        case ("POST", "/v1/platform-support/sessions", "Bearer merchant-token"):
            status = 200
            json = #"{"token":"platform-token","actor_id":"merchant","expires_at":"2027-01-02T03:04:05Z"}"#
        case ("GET", "/v1/session", "Bearer merchant-token"):
            status = 200
            json = #"{"actor_id":"merchant","role":"guest","admin":false,"expires_at":"2027-01-02T03:04:05Z","queue_id":"queue/1","tenant":{"slug":"platform","name":"Platform 平台"}}"#
        case ("GET", "/v1/conversations/page", "Bearer merchant-token") where query == "q=new%20%2B%20old&cursor=cursor%2F1&limit=10":
            status = 200
            json = #"""
            {"items":[
              {"id":"room","subject":"Refund","agent_id":"","channel":"chat","unread":2,"read_sequence":1,"peer_read_sequence":3,"requester":{"kind":"merchant","shop":"Shop A","name":"Shop A · ops"}},
              {"id":"mail","subject":"Invoice","agent_id":"agent","channel":"email","unread":0,"read_sequence":4,"peer_read_sequence":0}],
             "next_cursor":"cursor/2"}
            """#
        case ("POST", "/v1/conversations/room/attachments", "Bearer merchant-token")
            where query == "name=%E9%99%84%E4%BB%B6%20a%2Bb.txt&kind=file"
                && request.value(forHTTPHeaderField: "Content-Type") == "application/octet-stream"
                && request.value(forHTTPHeaderField: "Idempotency-Key") == "request-4"
                && body == Data("private content".utf8):
            status = 200
            json = #"{"sequence":12,"author_id":"merchant","body":"","attachment":{"name":"附件 a+b.txt","kind":"file","media_type":"application/octet-stream","size":15}}"#
        case ("GET", "/v1/conversations/room/attachments/12", "Bearer merchant-token")
            where request.value(forHTTPHeaderField: "Accept") != "application/json":
            status = 200
            json = "private content"
        case ("GET", "/v1/conversations/voice-room/messages", "Bearer merchant-token"):
            status = 200
            json = #"[{"sequence":3,"author_id":"agent","body":"","attachment":{"name":"voice-1.m4a","kind":"voice","media_type":"audio/mp4","size":9}},{"sequence":4,"author_id":"agent","body":"Hi"}]"#
        case ("POST", _, "Bearer merchant-token") where rawPath == "/v1/conversations/room%2F1/cards" && Self.sendsCard(body):
            status = 200
            json = #"""
            {"sequence":7,"author_id":"merchant","kind":"card","body":"Rain Jacket 雨衣\nRM 199\nSize: M\nhttps://shop.example/p/77",
             "card":{"template":"product","id":"sku-77","title":"Rain Jacket 雨衣","price":"RM 199","url":"https://shop.example/p/77","fields":[{"label":"Size","value":"M"}]}}
            """#
        case ("GET", "/v1/conversations/card-room/messages", "Bearer merchant-token"):
            status = 200
            json = #"""
            [{"sequence":1,"author_id":"agent","body":"Hi"},
             {"sequence":2,"author_id":"merchant","kind":"card","body":"Gift","card":{"template":"bundle","title":"Gift"}},
             {"sequence":3,"author_id":"merchant","kind":"card","body":"?","card":{"template":"product","fields":"bad"}}]
            """#
        case ("POST", "/v1/conversations", "Bearer merchant-token") where Self.reportsContext(body):
            status = 200
            json = #"{"id":"room","subject":"Jacket","agent_id":""}"#
        case ("GET", _, "Bearer merchant-token") where rawPath == "/v1/conversations/A%2FB/context":
            status = 200
            json = #"""
            {"client_ip":"203.0.113.9","location":{"country_code":"MY","city":"Kuala Lumpur"},"user_agent":"CFNetwork","channel":"app",
             "app_name":"Shop","locale":"ms-MY","time_zone":"Asia/Kuala_Lumpur","item":{"type":"order","id":"A-1"},
             "requester":{"kind":"customer","name":"Aminah","attributes":{"member_level":"Gold"}},"created_at":"2027-01-02T03:04:05Z"}
            """#
        default:
            status = 500
            json = #"{"detail":"Unexpected contract request"}"#
        }
        client?.urlProtocol(self, didReceive: HTTPURLResponse(url: url, statusCode: status, httpVersion: nil,
                                                             headerFields: ["Content-Type": "application/json"])!, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(json.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    /// URLSession hands the body to URLProtocol as a stream.
    private static func body(of request: URLRequest) -> Data {
        if let data = request.httpBody { return data }
        guard let stream = request.httpBodyStream else { return Data() }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while stream.hasBytesAvailable {
            let count = stream.read(&buffer, maxLength: buffer.count)
            if count <= 0 { break }
            data.append(buffer, count: count)
        }
        return data
    }

    private static func sendsCard(_ body: Data) -> Bool {
        guard let request = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any],
              request["request_key"] as? String == "card-id",
              let card = request["card"] as? [String: Any],
              let fields = card["fields"] as? [[String: String]]
        else { return false }
        return Set(card.keys) == ["template", "id", "title", "price", "url", "fields"]
            && card["template"] as? String == "product" && card["title"] as? String == "Rain Jacket 雨衣"
            && fields == [["label": "Size", "value": "M"]]
    }

    private static func reportsContext(_ body: Data) -> Bool {
        guard let request = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any],
              request["request_key"] as? String == "create-id",
              let context = request["context"] as? [String: Any],
              let item = context["item"] as? [String: Any]
        else { return false }
        return context["channel"] as? String == "app" && context["locale"] as? String == "ms-MY"
            && context["time_zone"] as? String == "Asia/Kuala_Lumpur" && context["app_version"] as? String == "2.4.1"
            && context["app_platform"] as? String == "iOS 18.1" && context["page_url"] == nil
            && item["type"] as? String == "product" && item["url"] == nil && item["price"] as? String == "RM 199"
    }
}
