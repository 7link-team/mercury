import Foundation
import SwiftCentrifuge

public enum RealtimeEvent: Sendable {
    case connecting
    case disconnected
    case sync
}

extension SupportClient {
    /// Treat every sync event as a signal to refresh from the HTTP API.
    public func watch() throws -> RealtimeWatch {
        let (endpoint, token) = try realtimeEndpoint()
        return RealtimeWatch(endpoint: endpoint, token: token)
    }
}

/// Retain the watch while the app is in the foreground and close it on backgrounding.
public final class RealtimeWatch: Sendable {
    public let events: AsyncStream<RealtimeEvent>
    private let client: CentrifugeClient
    private let delegate: RealtimeDelegate

    fileprivate init(endpoint: URL, token: String) {
        let (events, continuation) = AsyncStream.makeStream(of: RealtimeEvent.self, bufferingPolicy: .bufferingNewest(8))
        let delegate = RealtimeDelegate(continuation: continuation)
        let config = CentrifugeClientConfig(token: token, useNativeWebSocket: true)
        let client = CentrifugeClient(endpoint: endpoint.absoluteString, config: config, delegate: delegate)
        self.events = events
        self.delegate = delegate
        self.client = client
        continuation.onTermination = { [weak client] _ in client?.disconnect() }
        client.connect()
    }

    public func close() { delegate.continuation.finish() }

    deinit { close() }
}

private final class RealtimeDelegate: CentrifugeClientDelegate, Sendable {
    let continuation: AsyncStream<RealtimeEvent>.Continuation

    init(continuation: AsyncStream<RealtimeEvent>.Continuation) { self.continuation = continuation }

    func onConnecting(_ client: CentrifugeClient, _ event: CentrifugeConnectingEvent) {
        continuation.yield(.connecting)
    }

    func onDisconnected(_ client: CentrifugeClient, _ event: CentrifugeDisconnectedEvent) {
        continuation.yield(.disconnected)
    }

    func onConnected(_ client: CentrifugeClient, _ event: CentrifugeConnectedEvent) {
        continuation.yield(.sync)
    }

    func onPublication(_ client: CentrifugeClient, _ event: CentrifugeServerPublicationEvent) {
        continuation.yield(.sync)
    }
}
