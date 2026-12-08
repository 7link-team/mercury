@preconcurrency import AgoraRtcKit
import AVFoundation
import SevenLinkSupport
import SwiftUI

@MainActor
protocol CallMedia: AnyObject {
    func join(_ credentials: CallCredentials) throws
    func renew(_ token: String) throws
    func mute(_ muted: Bool) throws
    func leave()
}

@MainActor
final class AgoraCallMedia: NSObject, CallMedia, AgoraRtcEngineDelegate {
    private var engine: AgoraRtcEngineKit?
    private let onFailure: @MainActor () -> Void

    init(onFailure: @escaping @MainActor () -> Void) { self.onFailure = onFailure }

    func join(_ credentials: CallCredentials) throws {
        guard let appId = credentials.appId else { throw SupportError.invalidResponse }
        let engine = AgoraRtcEngineKit.sharedEngine(withAppId: appId, delegate: self)
        self.engine = engine
        // The app or CallKit owns AVAudioSession activation and routing.
        engine.setAudioSessionOperationRestriction(AgoraAudioSessionOperationRestriction(rawValue: 1 << 7))
        try check(engine.disableVideo())
        try check(engine.enableAudio())
        let options = AgoraRtcChannelMediaOptions()
        options.channelProfile = .communication
        options.publishMicrophoneTrack = true
        options.autoSubscribeAudio = true
        try check(engine.joinChannel(byToken: credentials.token, channelId: credentials.room,
                                     userAccount: credentials.participant, mediaOptions: options, joinSuccess: nil))
    }

    nonisolated func rtcEngine(_ engine: AgoraRtcEngineKit, connectionChangedTo state: AgoraConnectionState,
                              reason: AgoraConnectionChangedReason) {
        guard state == .failed else { return }
        Task { @MainActor [weak self] in self?.onFailure() }
    }

    func renew(_ token: String) throws { if let engine { try check(engine.renewToken(token)) } }
    func mute(_ muted: Bool) throws { if let engine { try check(engine.muteLocalAudioStream(muted)) } }

    func leave() {
        guard let engine else { return }
        self.engine = nil
        _ = engine.leaveChannel(nil)
        AgoraRtcEngineKit.destroy()
    }

    private func check(_ result: Int32) throws {
        guard result == 0 else { throw NSError(domain: "AgoraRtcKit", code: Int(result)) }
    }
}

@MainActor
final class CallAudio: ObservableObject {
    @Published private(set) var callId: String?
    @Published private(set) var muted = false
    @Published private(set) var failed = false
    private var media: (any CallMedia)?
    private var renewal: Task<Void, Never>?
    private var generation = UUID()
    private var appOwnsAudioSession = false

    func prepareAudioSession() throws {
        try AVAudioSession.sharedInstance().setCategory(.playAndRecord, mode: .voiceChat, options: [.allowBluetooth])
    }

    func join(_ call: SupportCall, client: SupportClient, systemManaged: Bool,
              onFailure: (@MainActor () -> Void)? = nil) async throws {
        guard callId != call.id else { return }
        guard call.state == "accepted" else { throw SupportError.invalidResponse }
        leave()
        let attempt = generation
        let credentials = try await client.callCredentials(call)
        guard generation == attempt, !Task.isCancelled else { throw CancellationError() }
        guard credentials.provider == "agora" else { throw SupportError.invalidResponse }
        if !systemManaged {
            try prepareAudioSession()
            try AVAudioSession.sharedInstance().setActive(true)
            appOwnsAudioSession = true
        }
        let adapter = AgoraCallMedia { [weak self] in
            guard let self, generation == attempt else { return }
            leave()
            failed = true
            onFailure?()
        }
        media = adapter
        do { try adapter.join(credentials) } catch {
            leave()
            throw error
        }
        callId = call.id
        renewal = Task { [weak self] in
            while !Task.isCancelled {
                do {
                    try await Task.sleep(for: .seconds(75))
                    let refreshed = try await client.callCredentials(call)
                    guard let self, generation == attempt, !Task.isCancelled else { return }
                    try media?.renew(refreshed.token)
                } catch {
                    guard let self, generation == attempt, !Task.isCancelled else { return }
                    leave()
                    failed = true
                    onFailure?()
                    return
                }
            }
        }
    }

    func setMuted(_ value: Bool) throws {
        guard let media else { return }
        try media.mute(value)
        muted = value
    }

    func leave() {
        generation = UUID()
        renewal?.cancel()
        renewal = nil
        media?.leave()
        media = nil
        callId = nil
        muted = false
        failed = false
        if appOwnsAudioSession {
            try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
            appOwnsAudioSession = false
        }
    }
}
