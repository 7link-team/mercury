@preconcurrency import CallKit
@preconcurrency import PushKit
import AVFoundation
import SevenLinkSupport
import UIKit

@MainActor
final class SystemCalls: NSObject, @preconcurrency CXProviderDelegate, @preconcurrency PKPushRegistryDelegate {
    private let provider: CXProvider = {
        let configuration = CXProviderConfiguration()
        configuration.maximumCallGroups = 1
        configuration.maximumCallsPerCallGroup = 1
        return CXProvider(configuration: configuration)
    }()
    private let registry = PKPushRegistry(queue: .main)
    private var incoming: [UUID: IncomingCall] = [:]
    private var accepted: [UUID: SupportCall] = [:]
    let audio = CallAudio()
    private var systemAudioTask: Task<Void, Never>?
    var onChange: (() -> Void)?

    override init() {
        super.init()
        provider.setDelegate(self, queue: .main)
        registry.delegate = self
    }

    func register() {
        #if !targetEnvironment(simulator)
        registry.desiredPushTypes = [.voIP]
        if let token = registry.pushToken(for: .voIP) { bind(token) }
        #endif
    }

    func reset() {
        stopSystemAudio()
        audio.leave()
        for id in Set(incoming.keys).union(accepted.keys) { finish(id, reason: .failed) }
    }

    func pushRegistry(_ registry: PKPushRegistry, didUpdate pushCredentials: PKPushCredentials, for type: PKPushType) {
        if type == .voIP { bind(pushCredentials.token) }
    }

    func pushRegistry(_ registry: PKPushRegistry, didInvalidatePushTokenFor type: PKPushType) {
        guard type == .voIP, let session = DemoSession.load() else { return }
        Task {
            try? await session.client.unregisterDevice(installationId: session.installationId, platform: .pushkit)
        }
    }

    private func bind(_ token: Data) {
        guard let session = DemoSession.load() else { return }
        let value = token.map { String(format: "%02x", $0) }.joined()
        Task {
            try? await session.client.registerDevice(installationId: session.installationId, platform: .pushkit, token: value)
        }
    }

    func pushRegistry(_ registry: PKPushRegistry, didReceiveIncomingPushWith payload: PKPushPayload,
                      for type: PKPushType, completion: @escaping () -> Void) {
        guard type == .voIP else { completion(); return }
        let call = IncomingCall(payload: payload.dictionaryPayload)
        let id = call?.callKitId ?? UUID()
        let update = CXCallUpdate()
        update.localizedCallerName = String(localized: "Support call")
        update.supportsHolding = false
        update.supportsGrouping = false
        if let call, accepted[id] == nil { incoming[id] = call }
        // PushKit requires reporting before returning from the incoming-push callback.
        provider.reportNewIncomingCall(with: id, update: update) { error in
            completion()
            Task { @MainActor in
                guard error == nil else { return }
                guard let call, DemoSession.load() != nil, call.expiresAt > .now else {
                    self.finish(id, reason: .failed)
                    return
                }
                let delay = max(0, min(45, call.expiresAt.timeIntervalSinceNow))
                try? await Task.sleep(for: .seconds(delay))
                if self.incoming[id] != nil { self.finish(id, reason: .unanswered) }
            }
        }
    }

    func provider(_ provider: CXProvider, perform action: CXAnswerCallAction) {
        let id = action.callUUID
        Task {
            do {
                guard let session = DemoSession.load(), let push = incoming[id],
                      AVAudioSession.sharedInstance().recordPermission == .granted,
                      let call = try await push.ringingCall(client: session.client, actorId: session.actorId)
                else { throw SupportError.invalidResponse }
                try audio.prepareAudioSession()
                let result = try await session.client.changeCall(call, action: .accept)
                guard incoming.removeValue(forKey: id) != nil else {
                    _ = try? await session.client.changeCall(result, action: .end)
                    throw SupportError.invalidResponse
                }
                accepted[id] = result
                action.fulfill()
                onChange?()
            } catch {
                action.fail()
                finish(id, reason: .failed)
            }
        }
    }

    func provider(_ provider: CXProvider, perform action: CXEndCallAction) {
        let id = action.callUUID
        let answered = accepted.removeValue(forKey: id)
        if answered != nil { stopSystemAudio() }
        let push = incoming.removeValue(forKey: id)
        Task {
            do {
                if let session = DemoSession.load() {
                    if let answered {
                        _ = try await session.client.changeCall(answered, action: .end)
                    } else if let push, let call = try await push.ringingCall(client: session.client, actorId: session.actorId) {
                        _ = try await session.client.changeCall(call, action: .decline)
                    }
                }
                action.fulfill()
            } catch {
                action.fail()
                finish(id, reason: .failed)
            }
            onChange?()
        }
    }

    func providerDidReset(_ provider: CXProvider) {
        stopSystemAudio()
        incoming.removeAll()
        accepted.removeAll()
        onChange?()
    }

    func provider(_ provider: CXProvider, didActivate audioSession: AVAudioSession) {
        guard let (id, call) = accepted.first, let session = DemoSession.load() else { return }
        systemAudioTask?.cancel()
        systemAudioTask = Task {
            do {
                try await audio.join(call, client: session.client, systemManaged: true) { [weak self] in
                    self?.failMedia(id, call: call, session: session)
                }
            } catch {
                if !Task.isCancelled { failMedia(id, call: call, session: session) }
            }
        }
    }

    func provider(_ provider: CXProvider, didDeactivate audioSession: AVAudioSession) {
        stopSystemAudio()
    }

    func provider(_ provider: CXProvider, perform action: CXSetMutedCallAction) {
        guard let call = accepted[action.callUUID], audio.callId == call.id else { action.fail(); return }
        do {
            try audio.setMuted(action.isMuted)
            action.fulfill()
        } catch { action.fail() }
    }

    func managesAudio(for call: SupportCall) -> Bool { accepted.values.contains { $0.id == call.id } }

    private func failMedia(_ id: UUID, call: SupportCall, session: DemoSession) {
        finish(id, reason: .failed)
        Task {
            _ = try? await session.client.changeCall(call, action: .end)
            onChange?()
        }
    }

    private func stopSystemAudio() {
        guard systemAudioTask != nil else { return }
        systemAudioTask?.cancel()
        systemAudioTask = nil
        audio.leave()
    }

    func reconcile(_ calls: [SupportCall]) {
        let activeIds = Set(calls.map(\.id))
        for (id, call) in accepted where !activeIds.contains(call.id) { finish(id, reason: .remoteEnded) }
        for (id, call) in incoming {
            guard let state = calls.first(where: { $0.id == call.id })?.state else {
                finish(id, reason: .remoteEnded)
                continue
            }
            if state == "accepted" { finish(id, reason: .answeredElsewhere) }
        }
    }

    private func finish(_ id: UUID, reason: CXCallEndedReason) {
        incoming.removeValue(forKey: id)
        if accepted.removeValue(forKey: id) != nil { stopSystemAudio() }
        provider.reportCall(with: id, endedAt: .now, reason: reason)
    }
}
