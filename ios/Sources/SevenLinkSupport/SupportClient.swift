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
    private let transport: URLSession

    public init(origin: URL, token: String? = nil) throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.timeoutIntervalForRequest = 15
        configuration.timeoutIntervalForResource = 30
        let transport = URLSession(configuration: configuration, delegate: RejectRedirects(), delegateQueue: nil)
        try self.init(origin: origin, token: token, transport: transport)
    }

    init(origin: URL, token: String?, transport: URLSession) throws {
        guard let components = URLComponents(url: origin, resolvingAgainstBaseURL: false),
              let host = components.host?.lowercased(), !host.isEmpty,
              components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              ["", "/"].contains(components.percentEncodedPath),
              components.scheme == "https" || (components.scheme == "http" && ["localhost", "127.0.0.1"].contains(host))
        else { throw SupportError.invalidOrigin }
        self.origin = origin
        self.token = token
        self.transport = transport
    }

    public func authenticated(_ session: SupportSession) throws -> SupportClient {
        try SupportClient(origin: origin, token: session.token, transport: transport)
    }

    public func resumeRequester(token: String) async throws -> SupportSession {
        struct Identity: Decodable {
            let actorId: String
            let role: String
            let expiresAt: String
        }
        let client = try SupportClient(origin: origin, token: token, transport: transport)
        let identity: Identity = try await client.decode("GET", ["v1", "session"])
        guard identity.role == "guest" else {
            throw SupportError.http(status: 403, detail: "Customer session required")
        }
        return SupportSession(token: token, actorId: identity.actorId, expiresAt: identity.expiresAt)
    }

    public func openGuest(tenant: String) async throws -> SupportSession {
        try await decode("POST", ["v1", "tenants", tenant, "guest-sessions"], authenticated: false)
    }

    public func createConversation(subject: String, requestKey: String, queueId: String = "") async throws -> Conversation {
        try await decode("POST", ["v1", "conversations"], body: ["subject": subject, "request_key": requestKey, "queue_id": queueId])
    }

    public func conversations() async throws -> [Conversation] {
        try await decode("GET", ["v1", "conversations"])
    }

    public func send(conversationId: String, text: String, requestKey: String) async throws -> Message {
        try await decode("POST", room(conversationId) + ["messages"], body: ["body": text, "request_key": requestKey])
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

    public func registerDevice(installationId: String, platform: PushPlatform, token: String) async throws {
        _ = try await request("PUT", ["v1", "devices", installationId, platform.rawValue], body: ["token": token])
    }

    public func unregisterDevice(installationId: String, platform: PushPlatform) async throws {
        _ = try await request("DELETE", ["v1", "devices", installationId, platform.rawValue])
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

    private func decode<T: Decodable>(_ method: String, _ path: [String], body: [String: any Sendable]? = nil,
                                     query: [URLQueryItem] = [], authenticated: Bool = true) async throws -> T {
        let bytes = try await request(method, path, body: body, query: query, authenticated: authenticated)
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(T.self, from: bytes)
    }

    private func request(_ method: String, _ path: [String], body: [String: any Sendable]? = nil,
                         query: [URLQueryItem] = [], authenticated: Bool = true) async throws -> Data {
        guard var components = URLComponents(url: origin, resolvingAgainstBaseURL: false) else { throw SupportError.invalidOrigin }
        let allowed = CharacterSet(charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-~.")
        let segments = try path.map { segment in
            guard !segment.isEmpty, segment != ".", segment != "..",
                  let encoded = segment.addingPercentEncoding(withAllowedCharacters: allowed)
            else { throw SupportError.invalidPath }
            return encoded
        }
        components.percentEncodedPath = "/" + segments.joined(separator: "/")
        if !query.isEmpty { components.queryItems = query }
        guard let url = components.url else { throw SupportError.invalidPath }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if authenticated {
            guard let token, !token.isEmpty else { throw SupportError.missingSession }
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if let body {
            request.httpBody = try JSONSerialization.data(withJSONObject: body)
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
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
