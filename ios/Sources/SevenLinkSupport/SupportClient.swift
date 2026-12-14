import Foundation

public struct SupportSession: Decodable, Sendable {
    public let token: String
    public let actorId: String
    public let expiresAt: String
}

public struct Conversation: Decodable, Identifiable, Sendable {
    public let id: String
    public let subject: String
    public let agentId: String
    public let closedAt: String?
}

public struct Message: Decodable, Sendable {
    public let id: String?
    public let sequence: Int64
    public let authorId: String
    public let body: String
    public let attachment: Attachment?
    /// "chat", "bot" or "card"; older servers omit it.
    public let kind: String?
    /// The structured content of a card message; `body` holds its plain-text form.
    public let card: Card?

    private enum CodingKeys: String, CodingKey { case id, sequence, authorId, body, attachment, kind, card }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decodeIfPresent(String.self, forKey: .id)
        sequence = try container.decode(Int64.self, forKey: .sequence)
        authorId = try container.decode(String.self, forKey: .authorId)
        body = try container.decode(String.self, forKey: .body)
        attachment = try container.decodeIfPresent(Attachment.self, forKey: .attachment)
        kind = try container.decodeIfPresent(String.self, forKey: .kind)
        // A malformed card leaves the message readable through its plain-text body.
        card = try? container.decodeIfPresent(Card.self, forKey: .card)
    }
}

public struct Capabilities: Decodable, Sendable {
    public let voice: Bool
    public let attachments: Bool
    /// Whether agents of this tenant can contact the linked platform tenant.
    public let platformSupport: Bool

    private enum CodingKeys: String, CodingKey { case voice, attachments, platformSupport }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        voice = try container.decodeIfPresent(Bool.self, forKey: .voice) ?? false
        attachments = try container.decodeIfPresent(Bool.self, forKey: .attachments) ?? false
        platformSupport = try container.decodeIfPresent(Bool.self, forKey: .platformSupport) ?? false
    }
}

public struct SessionTenant: Decodable, Sendable {
    public let slug: String
    public let name: String
}

/// The signed-in actor. `queueId` is set when a requester session is bound to one queue.
public struct SessionInfo: Decodable, Sendable {
    public let actorId: String
    public let role: String
    public let admin: Bool
    public let expiresAt: String
    public let queueId: String?
    public let tenant: SessionTenant
}

/// A conversation in an agent's inbox. `requester` is set for chat conversations.
public struct InboxItem: Decodable, Identifiable, Sendable {
    public let conversation: Conversation
    public let channel: String
    public let unread: Int64
    public let readSequence: Int64
    public let peerReadSequence: Int64
    public let requester: RequesterProfile?
    public var id: String { conversation.id }

    private enum CodingKeys: String, CodingKey { case channel, unread, readSequence, peerReadSequence, requester }

    public init(from decoder: any Decoder) throws {
        conversation = try Conversation(from: decoder)
        let container = try decoder.container(keyedBy: CodingKeys.self)
        channel = try container.decode(String.self, forKey: .channel)
        unread = try container.decodeIfPresent(Int64.self, forKey: .unread) ?? 0
        readSequence = try container.decodeIfPresent(Int64.self, forKey: .readSequence) ?? 0
        peerReadSequence = try container.decodeIfPresent(Int64.self, forKey: .peerReadSequence) ?? 0
        requester = try container.decodeIfPresent(RequesterProfile.self, forKey: .requester)
    }
}

public struct InboxPage: Decodable, Sendable {
    public let items: [InboxItem]
    public let nextCursor: String?
}

public struct SupportCall: Decodable, Identifiable, Sendable {
    public let id: String
    public let conversationId: String
    public let callerId: String
    public let calleeId: String
    public let state: String
    public let deadline: String
}

public struct CallCredentials: Decodable, Sendable {
    public let provider: String
    public let room: String
    public let participant: String
    public let token: String
    public let expiresAt: String
    public let appId: String?
}

public enum NotificationKind: String, Decodable, Sendable { case transactional, marketing }

/// A preference applies to every channel (`all`, the server default) or to one channel.
public enum NotificationChannel: String, Sendable {
    case all = "*"
    case push, sms, email, whatsapp
}

/// Whether each channel is on for a category; a channel without its own choice follows the category.
public struct NotificationChannels: Equatable, Sendable {
    public let push: Bool
    public let sms: Bool
    public let email: Bool
    public let whatsapp: Bool

    public init(push: Bool, sms: Bool, email: Bool, whatsapp: Bool) {
        self.push = push
        self.sms = sms
        self.email = email
        self.whatsapp = whatsapp
    }
}

/// One notification category and the signed-in person's choice. Changing a `locked` category fails with 409.
public struct NotificationCategory: Decodable, Equatable, Sendable {
    public let key: String
    public let kind: NotificationKind
    /// The localized name.
    public let name: String
    public let description: String?
    public let enabled: Bool
    public let locked: Bool
    public let defaultEnabled: Bool
    public let channels: NotificationChannels

    private enum CodingKeys: String, CodingKey { case key, kind, name, description, enabled, locked, defaultEnabled, channels }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        key = try container.decode(String.self, forKey: .key)
        // A kind added by a newer server reads as transactional.
        kind = try NotificationKind(rawValue: container.decode(String.self, forKey: .kind)) ?? .transactional
        name = try container.decode(String.self, forKey: .name)
        description = try container.decodeIfPresent(String.self, forKey: .description)
        let enabled = try container.decode(Bool.self, forKey: .enabled)
        self.enabled = enabled
        locked = try container.decode(Bool.self, forKey: .locked)
        defaultEnabled = try container.decode(Bool.self, forKey: .defaultEnabled)
        // Channels this SDK does not know are ignored; one the server leaves out follows the category.
        let switches = try container.decodeIfPresent([String: Bool].self, forKey: .channels) ?? [:]
        channels = NotificationChannels(push: switches["push"] ?? enabled, sms: switches["sms"] ?? enabled,
                                        email: switches["email"] ?? enabled, whatsapp: switches["whatsapp"] ?? enabled)
    }
}

/// `marketing` tells whether marketing notifications are on as a whole.
public struct NotificationPreferences: Decodable, Equatable, Sendable {
    public let app: String
    public let marketing: Bool
    public let categories: [NotificationCategory]

    private enum CodingKeys: String, CodingKey { case app, marketing, categories }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        app = try container.decode(String.self, forKey: .app)
        marketing = try container.decode(Bool.self, forKey: .marketing)
        categories = try container.decodeIfPresent([NotificationCategory].self, forKey: .categories) ?? []
    }
}

/// One notification in the in-app inbox, rendered in the requested locale. `readAt` is nil while unread.
public struct InboxNotification: Decodable, Identifiable, Equatable, Sendable {
    public let id: String
    public let category: String
    public let title: String?
    public let body: String?
    public let locKey: String?
    public let locArgs: [String]
    public let link: String?
    public let image: String?
    /// Business data, with keys exactly as sent.
    public let data: [String: String]
    public let createdAt: String
    public let readAt: String?

    private enum CodingKeys: String, CodingKey {
        case id, category, title, body, link, image, data
        case locKey = "loc_key", locArgs = "loc_args", createdAt = "created_at", readAt = "read_at"
    }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        category = try container.decode(String.self, forKey: .category)
        title = try container.decodeIfPresent(String.self, forKey: .title)
        body = try container.decodeIfPresent(String.self, forKey: .body)
        locKey = try container.decodeIfPresent(String.self, forKey: .locKey)
        locArgs = try container.decodeIfPresent([String].self, forKey: .locArgs) ?? []
        link = try container.decodeIfPresent(String.self, forKey: .link)
        image = try container.decodeIfPresent(String.self, forKey: .image)
        data = try container.decodeIfPresent([String: String].self, forKey: .data) ?? [:]
        createdAt = try container.decode(String.self, forKey: .createdAt)
        readAt = try container.decodeIfPresent(String.self, forKey: .readAt)
    }
}

/// A page of the inbox, newest first; pass `nextCursor` back as `cursor`. `unread` counts every unread item of the app.
public struct NotificationInbox: Decodable, Equatable, Sendable {
    public let items: [InboxNotification]
    public let nextCursor: String?
    public let unread: Int64

    private enum CodingKeys: String, CodingKey { case items, nextCursor = "next", unread }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        items = try container.decodeIfPresent([InboxNotification].self, forKey: .items) ?? []
        nextCursor = try container.decodeIfPresent(String.self, forKey: .nextCursor)
        unread = try container.decode(Int64.self, forKey: .unread)
    }
}

/// One topic the signed-in person is in; the business server adds members and the person may leave.
public struct NotificationTopic: Decodable, Equatable, Sendable {
    public let topic: String
    public let subscribedAt: String
}

public enum CallAction: String, Sendable { case accept, decline, end }
public enum PushPlatform: String, Sendable { case apns, pushkit }

public enum SupportError: Error, Sendable {
    case invalidOrigin
    case invalidPath
    case invalidPagination
    case missingSession
    case invalidResponse
    case http(status: Int, detail: String?)
}

public struct SupportClient: Sendable {
    private let origin: URL
    private let token: String?
    private let appId: String?
    private let transport: URLSession

    /// `appId` names the app in the server's push configuration; without it the server uses `default`.
    public init(origin: URL, token: String? = nil, appId: String? = nil) throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 15
        configuration.timeoutIntervalForResource = 30
        let transport = URLSession(configuration: configuration, delegate: RejectRedirects(), delegateQueue: nil)
        try self.init(origin: origin, token: token, appId: appId, transport: transport)
    }

    init(origin: URL, token: String?, appId: String? = nil, transport: URLSession) throws {
        guard let components = URLComponents(url: origin, resolvingAgainstBaseURL: false),
              let host = components.host?.lowercased(), !host.isEmpty,
              components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              ["", "/"].contains(components.percentEncodedPath),
              components.scheme == "https" || (components.scheme == "http" && ["localhost", "127.0.0.1"].contains(host))
        else { throw SupportError.invalidOrigin }
        self.origin = origin
        self.token = token
        self.appId = appId
        self.transport = transport
    }

    public func authenticated(_ session: SupportSession) throws -> SupportClient {
        try SupportClient(origin: origin, token: session.token, appId: appId, transport: transport)
    }

    public func resumeRequester(token: String) async throws -> SupportSession {
        struct Identity: Decodable {
            let actorId: String
            let role: String
            let expiresAt: String
        }
        let client = try SupportClient(origin: origin, token: token, appId: appId, transport: transport)
        let identity: Identity = try await client.decode("GET", ["v1", "session"])
        guard identity.role == "guest" else {
            throw SupportError.http(status: 403, detail: "Customer session required")
        }
        return SupportSession(token: token, actorId: identity.actorId, expiresAt: identity.expiresAt)
    }

    public func openGuest(tenant: String) async throws -> SupportSession {
        try await decode("POST", ["v1", "tenants", tenant, "guest-sessions"], authenticated: false)
    }

    public func identity() async throws -> SessionInfo { try await decode("GET", ["v1", "session"]) }

    public func capabilities() async throws -> Capabilities { try await decode("GET", ["v1", "capabilities"]) }

    /// Opens a platform support session for an agent of a linked merchant tenant.
    /// Offer it when `Capabilities.platformSupport` is true, then pass the result
    /// to `authenticated(_:)` to contact the platform as a merchant requester.
    public func openPlatformSupport() async throws -> SupportSession {
        try await decode("POST", ["v1", "platform-support", "sessions"])
    }

    /// Creates a conversation. Pass `context`, for example `ClientContext.app()`, to describe the app and item.
    public func createConversation(subject: String, requestKey: String, queueId: String = "",
                                   context: ClientContext? = nil) async throws -> Conversation {
        var body: [String: any Sendable] = ["subject": subject, "request_key": requestKey, "queue_id": queueId]
        if let context { body["context"] = context.json }
        return try await decode("POST", ["v1", "conversations"], body: body)
    }

    public func conversations() async throws -> [Conversation] {
        try await decode("GET", ["v1", "conversations"])
    }

    /// Lists an agent's inbox.
    public func inbox(query: String = "", cursor: String = "", limit: Int = 30) async throws -> InboxPage {
        guard (1...100).contains(limit) else { throw SupportError.invalidPagination }
        return try await decode("GET", ["v1", "conversations", "page"], query: [
            URLQueryItem(name: "q", value: query), URLQueryItem(name: "cursor", value: cursor),
            URLQueryItem(name: "limit", value: String(limit))
        ])
    }

    /// Returns what an agent may see about the requester of a chat conversation.
    public func conversationContext(conversationId: String) async throws -> ConversationContext {
        try await decode("GET", room(conversationId) + ["context"], snakeCase: false)
    }

    /// Sends a file or voice note of at most `maxAttachmentBytes`. Reuse `requestKey` when retrying.
    /// The server accepts voice notes in WebM, Ogg, MP4 (M4A), MP3, WAV, or AAC and verifies the type.
    public func sendAttachment(conversationId: String, content: Data, name: String, kind: AttachmentKind,
                               requestKey: String) async throws -> Message {
        let query = [URLQueryItem(name: "name", value: name), URLQueryItem(name: "kind", value: kind.rawValue)]
        let bytes = try await request("POST", room(conversationId) + ["attachments"], payload: (content, "application/octet-stream"),
                                      query: query, headers: ["Idempotency-Key": requestKey])
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(Message.self, from: bytes)
    }

    /// Downloads the attachment of the message at `sequence`.
    public func downloadAttachment(conversationId: String, sequence: Int64) async throws -> Data {
        guard sequence >= 1 else { throw SupportError.invalidPath }
        return try await request("GET", room(conversationId) + ["attachments", String(sequence)], accept: nil)
    }

    public func send(conversationId: String, text: String, requestKey: String) async throws -> Message {
        try await decode("POST", room(conversationId) + ["messages"], body: ["body": text, "request_key": requestKey])
    }

    /// Sends a card such as the product the requester was viewing. Reuse `requestKey` when retrying.
    public func sendCard(conversationId: String, card: Card, requestKey: String) async throws -> Message {
        try await decode("POST", room(conversationId) + ["cards"], body: ["card": card.json, "request_key": requestKey])
    }

    public func history(conversationId: String, after: Int64 = 0, limit: Int = 100) async throws -> [Message] {
        guard after >= 0, (1...100).contains(limit) else { throw SupportError.invalidPagination }
        return try await decode("GET", room(conversationId) + ["messages"], query: [
            URLQueryItem(name: "after", value: String(after)), URLQueryItem(name: "limit", value: String(limit))
        ])
    }

    public func markRead(conversationId: String, sequence: Int64) async throws {
        _ = try await request("PUT", room(conversationId) + ["read"], body: ["sequence": sequence])
    }

    public func logout() async throws { _ = try await request("POST", ["v1", "session", "logout"]) }

    /// Registers a push token with the configured app ID and the device locale (BCP 47)
    /// and IANA time zone. Values the server would reject are left out.
    public func registerDevice(installationId: String, platform: PushPlatform, token: String) async throws {
        try await registerDevice(installationId: installationId, platform: platform, token: token,
                                 locale: Locale.current.identifier(.bcp47), timeZone: TimeZone.current.identifier)
    }

    func registerDevice(installationId: String, platform: PushPlatform, token: String,
                        locale: String, timeZone: String) async throws {
        var body: [String: any Sendable] = ["token": token]
        body["app_id"] = appId
        body["locale"] = localeTag(locale, pattern: deviceLocalePattern)
        body["time_zone"] = zoneName(timeZone)
        _ = try await request("PUT", ["v1", "devices", installationId, platform.rawValue], body: body)
    }

    public func unregisterDevice(installationId: String, platform: PushPlatform) async throws {
        _ = try await request("DELETE", ["v1", "devices", installationId, platform.rawValue])
    }

    /// Lists notification categories with the signed-in person's choices, named in `locale`
    /// (default: the device locale). `app` defaults to the configured app ID.
    public func notificationPreferences(app: String? = nil, locale: String? = nil) async throws -> NotificationPreferences {
        var query: [URLQueryItem] = []
        if let app = app ?? appId { query.append(URLQueryItem(name: "app", value: app)) }
        if let locale = locale ?? localeTag(Locale.current.identifier(.bcp47), pattern: deviceLocalePattern) {
            query.append(URLQueryItem(name: "locale", value: locale))
        }
        return try await decode("GET", ["v1", "notification-preferences"], query: query)
    }

    /// Switches one category, or every marketing category with `*`, for `channel` or, when nil, every channel.
    public func setNotificationPreference(app: String, category: String, enabled: Bool,
                                          channel: NotificationChannel? = nil) async throws {
        var body: [String: any Sendable] = ["enabled": enabled]
        body["channel"] = channel?.rawValue
        _ = try await request("PUT", ["v1", "notification-preferences", app, category], body: body)
    }

    /// Lists one page of the in-app inbox, newest first, with text in `locale` (default: the device locale).
    /// `app` defaults to the configured app ID; `unread` lists unread items only.
    public func notificationInbox(cursor: String = "", limit: Int = 30, unread: Bool = false,
                                  app: String? = nil, locale: String? = nil) async throws -> NotificationInbox {
        guard (1...100).contains(limit) else { throw SupportError.invalidPagination }
        var query: [URLQueryItem] = []
        if let app = app ?? appId { query.append(URLQueryItem(name: "app", value: app)) }
        if let locale = locale ?? localeTag(Locale.current.identifier(.bcp47), pattern: deviceLocalePattern) {
            query.append(URLQueryItem(name: "locale", value: locale))
        }
        if !cursor.isEmpty { query.append(URLQueryItem(name: "cursor", value: cursor)) }
        query.append(URLQueryItem(name: "limit", value: String(limit)))
        if unread { query.append(URLQueryItem(name: "unread", value: "true")) }
        // Business data keeps its keys as sent, so the inbox is decoded without key conversion.
        return try await decode("GET", ["v1", "notification-inbox"], query: query, snakeCase: false)
    }

    /// Marks up to 100 inbox items read and returns how many were unread.
    public func markNotificationsRead(ids: [String], app: String? = nil) async throws -> Int64 {
        var body: [String: any Sendable] = ["ids": ids]
        body["app"] = app ?? appId
        let result: InboxReadResult = try await decode("POST", ["v1", "notification-inbox", "read"], body: body)
        return result.updated
    }

    /// Marks every inbox item of `app` read and returns how many were unread.
    public func markAllNotificationsRead(app: String? = nil) async throws -> Int64 {
        var body: [String: any Sendable] = ["all": true]
        body["app"] = app ?? appId
        let result: InboxReadResult = try await decode("POST", ["v1", "notification-inbox", "read"], body: body)
        return result.updated
    }

    /// Removes one inbox item; an unknown item fails with `SupportError.http(status: 404, ...)`.
    public func deleteInboxNotification(id: String) async throws {
        _ = try await request("DELETE", ["v1", "notification-inbox", id])
    }

    /// Lists the topics the signed-in person is in for `app` (default: the configured app ID), in key order.
    public func notificationTopics(app: String? = nil) async throws -> [NotificationTopic] {
        var query: [URLQueryItem] = []
        if let app = app ?? appId { query.append(URLQueryItem(name: "app", value: app)) }
        let list: TopicList = try await decode("GET", ["v1", "notification-topics"], query: query)
        return list.topics ?? []
    }

    /// Leaves one topic of `app` (default: the configured app ID, else `default`);
    /// a topic the person is not in fails with `SupportError.http(status: 404, ...)`.
    public func leaveNotificationTopic(topic: String, app: String? = nil) async throws {
        _ = try await request("DELETE", ["v1", "notification-topics", app ?? appId ?? "default", topic])
    }

    public func activeCalls() async throws -> [SupportCall] { try await decode("GET", ["v1", "calls"]) }

    public func startCall(conversationId: String, requestKey: String) async throws -> SupportCall {
        try await decode("POST", room(conversationId) + ["calls"], body: ["request_key": requestKey])
    }

    public func changeCall(_ call: SupportCall, action: CallAction) async throws -> SupportCall {
        try await decode("POST", room(call.conversationId) + ["calls", call.id, "state"], body: ["action": action.rawValue])
    }

    public func callCredentials(_ call: SupportCall) async throws -> CallCredentials {
        try await decode("POST", room(call.conversationId) + ["calls", call.id, "credentials"])
    }

    func realtimeEndpoint() throws -> (URL, String) {
        guard let token, !token.isEmpty else { throw SupportError.missingSession }
        var components = URLComponents()
        guard let originParts = URLComponents(url: origin, resolvingAgainstBaseURL: false) else { throw SupportError.invalidOrigin }
        components.scheme = originParts.scheme == "https" ? "wss" : "ws"
        components.host = originParts.host
        components.port = originParts.port
        components.path = "/connection/websocket"
        guard let endpoint = components.url else { throw SupportError.invalidOrigin }
        return (endpoint, token)
    }

    private func room(_ id: String) -> [String] { ["v1", "conversations", id] }

    private struct InboxReadResult: Decodable { let updated: Int64 }
    private struct TopicList: Decodable { let topics: [NotificationTopic]? }

    private func decode<T: Decodable>(_ method: String, _ path: [String], body: [String: any Sendable]? = nil,
                                     query: [URLQueryItem] = [], authenticated: Bool = true,
                                     snakeCase: Bool = true) async throws -> T {
        let payload = try body.map { (try JSONSerialization.data(withJSONObject: $0), "application/json") }
        let bytes = try await request(method, path, payload: payload, query: query, authenticated: authenticated)
        let decoder = JSONDecoder()
        // The context response keeps attribute labels as sent, so it is decoded without key conversion.
        if snakeCase { decoder.keyDecodingStrategy = .convertFromSnakeCase }
        return try decoder.decode(T.self, from: bytes)
    }

    private func request(_ method: String, _ path: [String], body: [String: any Sendable]) async throws -> Data {
        try await request(method, path, payload: (try JSONSerialization.data(withJSONObject: body), "application/json"))
    }

    private func request(_ method: String, _ path: [String], payload: (Data, String)? = nil,
                         query: [URLQueryItem] = [], headers: [String: String] = [:],
                         accept: String? = "application/json", authenticated: Bool = true) async throws -> Data {
        guard var components = URLComponents(url: origin, resolvingAgainstBaseURL: false) else { throw SupportError.invalidOrigin }
        let allowed = CharacterSet(charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-~.")
        let segments = try path.map { segment in
            guard !segment.isEmpty, segment != ".", segment != "..",
                  let encoded = segment.addingPercentEncoding(withAllowedCharacters: allowed)
            else { throw SupportError.invalidPath }
            return encoded
        }
        components.percentEncodedPath = "/" + segments.joined(separator: "/")
        if !query.isEmpty {
            // Percent-encode "+" and other reserved characters so the server reads values literally.
            components.percentEncodedQuery = query.map { item in
                [item.name, item.value ?? ""].map { $0.addingPercentEncoding(withAllowedCharacters: allowed) ?? "" }
                    .joined(separator: "=")
            }.joined(separator: "&")
        }
        guard let url = components.url else { throw SupportError.invalidPath }
        var request = URLRequest(url: url)
        request.httpMethod = method
        if let accept { request.setValue(accept, forHTTPHeaderField: "Accept") }
        for (name, value) in headers { request.setValue(value, forHTTPHeaderField: name) }
        if authenticated {
            guard let token, !token.isEmpty else { throw SupportError.missingSession }
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if let payload {
            request.httpBody = payload.0
            request.setValue(payload.1, forHTTPHeaderField: "Content-Type")
        }
        let (data, result) = try await transport.data(for: request)
        guard let response = result as? HTTPURLResponse else { throw SupportError.invalidResponse }
        guard (200..<300).contains(response.statusCode) else {
            struct Problem: Decodable { let detail: String? }
            let problem = try? JSONDecoder().decode(Problem.self, from: data)
            throw SupportError.http(status: response.statusCode, detail: problem?.detail)
        }
        return data
    }
}

private final class RejectRedirects: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest, completionHandler: @escaping @Sendable (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}
