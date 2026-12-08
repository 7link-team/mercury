import CryptoKit
import Foundation

public struct IncomingCall: Sendable {
    public let id: String
    public let conversationId: String
    public let expiresAt: Date

    public init?(payload: [AnyHashable: Any]) {
        guard payload["event"] as? String == "incoming_call",
              let id = payload["call_id"] as? String, !id.isEmpty,
              let conversationId = payload["conversation_id"] as? String, !conversationId.isEmpty,
              let deadline = payload["expires_at"] as? String else { return nil }
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        var date = formatter.date(from: deadline)
        if date == nil {
            formatter.formatOptions = [.withInternetDateTime]
            date = formatter.date(from: deadline)
        }
        guard let date else { return nil }
        self.id = id
        self.conversationId = conversationId
        self.expiresAt = date
    }

    /// The service uses opaque call IDs. CallKit requires a stable UUID for each ID.
    public var callKitId: UUID {
        var bytes = Array(SHA256.hash(data: Data(id.utf8)).prefix(16))
        bytes[6] = (bytes[6] & 0x0f) | 0x80
        bytes[8] = (bytes[8] & 0x3f) | 0x80
        return UUID(uuid: (bytes[0], bytes[1], bytes[2], bytes[3], bytes[4], bytes[5], bytes[6], bytes[7],
                           bytes[8], bytes[9], bytes[10], bytes[11], bytes[12], bytes[13], bytes[14], bytes[15]))
    }

    /// Fetch current server state before accepting a call presented by PushKit.
    public func ringingCall(client: SupportClient, actorId: String, now: Date = .now) async throws -> SupportCall? {
        guard expiresAt > now else { return nil }
        return try await client.activeCalls().first { call in
            call.id == id && call.conversationId == conversationId &&
                call.calleeId == actorId && call.state == "ringing"
        }
    }
}
