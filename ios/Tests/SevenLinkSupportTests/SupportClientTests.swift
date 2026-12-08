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
        default:
            status = 500
            json = #"{"detail":"Unexpected contract request"}"#
        }
        client?.urlProtocol(self, didReceive: HTTPURLResponse(url: url, statusCode: status, httpVersion: nil,
                                                             headerFields: ["Content-Type": "application/json"])!, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(json.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}
