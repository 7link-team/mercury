import AVFoundation
import SevenLinkSupport
import SwiftUI
import UIKit
import UserNotifications

@main
struct SupportDemo: App {
    @UIApplicationDelegateAdaptor(DemoDelegate.self) private var delegate

    var body: some Scene {
        WindowGroup { VisitorView(delegate: delegate, audio: delegate.calls.audio) }
    }
}

@MainActor
final class DemoDelegate: NSObject, UIApplicationDelegate {
    let calls = SystemCalls()

    func application(_ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        if DemoSession.load() != nil { calls.register() }
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        guard let session = DemoSession.load() else { return }
        let token = deviceToken.map { String(format: "%02x", $0) }.joined()
        Task {
            try await session.client.registerDevice(installationId: session.installationId, platform: .apns, token: token)
        }
    }
}

private struct VisitorView: View {
    let delegate: DemoDelegate
    @ObservedObject var audio: CallAudio
    @Environment(\.scenePhase) private var scenePhase
    @State private var session = DemoSession.load()
    @State private var origin = ""
    @State private var tenant = ""
    @State private var requesterToken = ""
    @State private var subject = ""
    @State private var reply = ""
    @State private var status: LocalizedStringKey?
    @State private var busy = false
    @State private var conversations: [Conversation] = []
    @State private var room: Conversation?
    @State private var messages: [Int64: Message] = [:]
    @State private var cursor: Int64 = 0
    @State private var calls: [SupportCall] = []
    @State private var sendKey = UUID()
    @State private var createKey = UUID()
    @State private var refreshInProgress = false
    @State private var needsRefresh = false

    var body: some View {
        NavigationStack {
            List {
                if session == nil {
                    Section("Connect to support") {
                        TextField("Server URL", text: $origin).keyboardType(.URL).textContentType(.URL)
                        TextField("Tenant", text: $tenant).textContentType(.organizationName)
                        Button("Connect as visitor") { run(connect) }.disabled(origin.isEmpty || tenant.isEmpty)
                        SecureField("Customer session token", text: $requesterToken)
                        Button("Open support conversations") { run(connectRequester) }
                            .disabled(origin.isEmpty || requesterToken.isEmpty)
                    }.textInputAutocapitalization(.never).autocorrectionDisabled()
                } else {
                    Section("Conversations") {
                        ForEach(conversations) { conversation in
                            Button { select(conversation) } label: {
                                Text(conversation.subject).frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                            }.accessibilityAddTraits(room?.id == conversation.id ? .isSelected : [])
                        }
                        TextField("New conversation subject", text: $subject)
                            .onChange(of: subject) { _ in createKey = UUID() }
                        Button("Create conversation") { run(createConversation) }.disabled(subject.isEmpty)
                    }
                    if let room {
                        Section { conversationView(room) } header: { Text(room.subject) }
                    }
                    Section {
                        Button("Enable message notifications") { run(enableNotifications) }
                        Button("Enable microphone for calls") { run(requestMicrophone) }
                        Button("Sign out", role: .destructive) { run(signOut) }
                    }
                }
                if let status { Text(status).foregroundStyle(.secondary) }
            }
            .controlSize(.large)
            .disabled(busy)
            .overlay { if busy { ProgressView().allowsHitTesting(false) } }
            .navigationTitle("7link-IM")
            .refreshable { await refresh() }
        }
        .task(id: scenePhase) {
            guard scenePhase == .active else { return }
            delegate.calls.onChange = { Task { await refresh() } }
            await refresh()
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(15))
                if !Task.isCancelled { await refresh() }
            }
        }
        .task(id: scenePhase == .active ? session?.installationId : nil) {
            guard scenePhase == .active, let session,
                  let watch = try? session.client.watch() else { return }
            defer { watch.close() }
            for await event in watch.events {
                if case .sync = event { await refresh() }
            }
        }
    }

    @ViewBuilder
    private func conversationView(_ room: Conversation) -> some View {
        ForEach(messages.values.sorted { $0.sequence < $1.sequence }, id: \.sequence) { message in
            VStack(alignment: .leading, spacing: 4) {
                Text(LocalizedStringKey(message.authorId == session?.actorId ? "You" : "Support")).font(.caption)
                Text(message.body).textSelection(.enabled)
            }
        }
        if room.closedAt == nil {
            TextField("Message", text: $reply, axis: .vertical).lineLimit(1...5)
                .onChange(of: reply) { _ in sendKey = UUID() }
            Button("Send") { run { try await send(room) } }.disabled(reply.isEmpty)
            if let call = calls.first(where: { $0.conversationId == room.id }) {
                if call.state == "ringing" && call.calleeId == session?.actorId {
                    Button("Accept call") { run { try await changeCall(call, .accept) } }
                    Button("Decline call", role: .destructive) { run { try await changeCall(call, .decline) } }
                } else {
                    Text(LocalizedStringKey(call.state == "ringing" ? "Ringing" : "Call accepted"))
                    if call.state == "accepted" && !delegate.calls.managesAudio(for: call) {
                        if audio.callId == call.id {
                            Button(audio.muted ? LocalizedStringKey("Unmute microphone") : LocalizedStringKey("Mute microphone")) {
                                run { try audio.setMuted(!audio.muted) }
                            }
                        } else {
                            Button("Join audio") { run { try await joinAudio(call) } }
                            if audio.failed { Text("Audio disconnected") }
                        }
                    }
                    Button("End call", role: .destructive) { run { try await changeCall(call, .end) } }
                }
            } else if !room.agentId.isEmpty {
                Button("Start call") { run { try await startCall(room) } }
            }
        }
    }

    private func run(_ operation: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        status = nil
        Task { @MainActor in
            defer { busy = false }
            do { try await operation() } catch { status = "Request failed. Try again." }
        }
    }

    private func connect() async throws {
        guard let url = URL(string: origin.trimmingCharacters(in: .whitespacesAndNewlines)) else { throw SupportError.invalidOrigin }
        let guest = try await SupportClient(origin: url).openGuest(tenant: tenant.trimmingCharacters(in: .whitespacesAndNewlines))
        try await activate(guest, at: url)
    }

    private func connectRequester() async throws {
        guard let url = URL(string: origin.trimmingCharacters(in: .whitespacesAndNewlines)) else { throw SupportError.invalidOrigin }
        let token = requesterToken.trimmingCharacters(in: .whitespacesAndNewlines)
        let requester = try await SupportClient(origin: url).resumeRequester(token: token)
        try await activate(requester, at: url)
        requesterToken = ""
    }

    private func activate(_ requester: SupportSession, at url: URL) async throws {
        let connected = DemoSession(origin: url, token: requester.token, actorId: requester.actorId, installationId: UUID().uuidString)
        try connected.save()
        session = connected
        delegate.calls.register()
        await refresh()
    }

    private func createConversation() async throws {
        guard let session else { return }
        let created = try await session.client.createConversation(subject: subject, requestKey: createKey.uuidString,
                                                                  context: .app())
        subject = ""
        select(created)
    }

    private func select(_ conversation: Conversation) {
        if room?.id != conversation.id {
            room = conversation
            messages = [:]
            cursor = 0
            reply = ""
        }
        Task { await refresh() }
    }

    private func send(_ room: Conversation) async throws {
        guard let session else { return }
        let sent = try await session.client.send(conversationId: room.id, text: reply, requestKey: sendKey.uuidString)
        messages[sent.sequence] = sent
        reply = ""
        await refresh()
    }

    private func startCall(_ room: Conversation) async throws {
        guard let session else { return }
        _ = try await session.client.startCall(conversationId: room.id, requestKey: UUID().uuidString)
        await refresh()
    }

    private func changeCall(_ call: SupportCall, _ action: CallAction) async throws {
        guard let session else { return }
        _ = try await session.client.changeCall(call, action: action)
        if action == .end, audio.callId == call.id { audio.leave() }
        await refresh()
    }

    private func requestMicrophone() async throws {
        if !(await microphoneAllowed()) { status = "Allow microphone access in Settings." }
    }

    private func microphoneAllowed() async -> Bool {
        await withCheckedContinuation { continuation in
            AVAudioSession.sharedInstance().requestRecordPermission { allowed in continuation.resume(returning: allowed) }
        }
    }

    private func joinAudio(_ call: SupportCall) async throws {
        guard let session else { return }
        guard await microphoneAllowed() else { status = "Allow microphone access in Settings."; return }
        try await audio.join(call, client: session.client, systemManaged: false)
    }

    private func enableNotifications() async throws {
        if try await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge]) {
            UIApplication.shared.registerForRemoteNotifications()
        } else {
            status = "Allow notifications in Settings."
        }
    }

    private func signOut() async throws {
        guard let session else { return }
        do { try await session.client.logout() } catch SupportError.http(status: 401, detail: _) {}
        try DemoSession.clear()
        self.session = nil
        room = nil
        cursor = 0
        messages = [:]
        conversations = []
        calls = []
        delegate.calls.reset()
        UNUserNotificationCenter.current().removeAllDeliveredNotifications()
    }

    private func refresh() async {
        guard let session else { return }
        if refreshInProgress { needsRefresh = true; return }
        refreshInProgress = true
        defer { refreshInProgress = false }
        repeat {
            needsRefresh = false
            do {
                let client = try session.client
                let list = try await client.conversations()
                let active = try await client.activeCalls()
                guard self.session?.installationId == session.installationId, !Task.isCancelled else { return }
                conversations = list
                calls = active
                delegate.calls.reconcile(active)
                if let id = audio.callId, !active.contains(where: { $0.id == id }) { audio.leave() }
                guard let id = room?.id else { continue }
                guard let latest = list.first(where: { $0.id == id }) else {
                    room = nil
                    messages = [:]
                    cursor = 0
                    continue
                }
                room = latest
                let page = try await client.history(conversationId: id, after: cursor)
                guard self.session?.installationId == session.installationId, room?.id == id, !Task.isCancelled else { continue }
                for message in page { messages[message.sequence] = message }
                if let last = page.last {
                    cursor = last.sequence
                    try await client.markRead(conversationId: id, sequence: last.sequence)
                }
                if page.count == 100 { needsRefresh = true }
            } catch is CancellationError {
                return
            } catch {
                status = "Could not refresh conversations."
            }
        } while needsRefresh && !Task.isCancelled
    }
}
