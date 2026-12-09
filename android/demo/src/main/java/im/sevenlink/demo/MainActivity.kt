package im.sevenlink.demo

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.app.NotificationManager
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.text.InputType
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import im.sevenlink.sdk.ApiException
import im.sevenlink.sdk.Call
import im.sevenlink.sdk.CallAction
import im.sevenlink.sdk.ClientContext
import im.sevenlink.sdk.Conversation
import im.sevenlink.sdk.Message
import im.sevenlink.sdk.PushPlatform
import im.sevenlink.sdk.RealtimeState
import im.sevenlink.sdk.SupportClient
import java.util.UUID
import java.util.concurrent.Executors

class MainActivity : Activity() {
    private val worker = Executors.newSingleThreadExecutor()
    private val handler = Handler(Looper.getMainLooper())
    private var client: SupportClient? = null
    private val sessions by lazy { DemoSession(this) }
    private var destination: Pair<String, String?>? = null
    private var actor = ""
    private var room: Conversation? = null
    private var call: Call? = null
    private var busy = false
    private var foreground = false
    private var refreshPending = false
    private var cursor = 0L
    private var watch: AutoCloseable? = null
    private var watchGeneration = 0
    private var realtime = RealtimeState.DISCONNECTED
    private var sendKey: Pair<String, String>? = null
    private var createKey: Pair<String, String>? = null
    private val messages = linkedMapOf<Long, Message>()
    private lateinit var content: LinearLayout
    private lateinit var status: TextView
    private lateinit var history: TextView
    private lateinit var subject: EditText
    private lateinit var reply: EditText
    private lateinit var respond: Button
    private lateinit var decline: Button
    private lateinit var end: Button
    private lateinit var dial: Button
    private lateinit var joinAudio: Button
    private lateinit var muteAudio: Button
    private lateinit var audioStatus: TextView
    private lateinit var connect: Button
    private lateinit var connectRequester: Button
    private lateinit var openConversations: Button
    private lateinit var signOut: Button
    private lateinit var notifications: Button
    private val audio by lazy { CallAudio(this, ::showAudioStatus, ::renewAudio) }
    private var audioCall: String? = null
    private var audioPending = false
    private var audioGeneration = 0
    private var permissionCall: String? = null

    private val poll = object : Runnable {
        override fun run() {
            if (!isDestroyed) {
                refresh()
                handler.postDelayed(this, 15000)
            }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val padding = (16 * resources.displayMetrics.density).toInt()
        content = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(padding, padding, padding, padding)
        }
        setContentView(ScrollView(this).apply { addView(content) })
        val server = input("Server origin", "http://10.0.2.2:8080")
        val tenant = input("Tenant", "")
        connect = button("Connect as visitor") {
            if (client != null) return@button
            val origin = server.text.toString().trim()
            val slug = tenant.text.toString().trim()
            perform({
                sessions.save(origin, SupportClient(origin).openGuest(slug))
                requireNotNull(sessions.load())
            }, ::useSession)
        }
        val requesterToken = input(getString(R.string.im_requester_token), "").apply {
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
            isSaveEnabled = false
        }
        connectRequester = button(getString(R.string.im_requester_connect)) {
            if (client != null) return@button
            val origin = server.text.toString().trim()
            val token = requesterToken.text.toString().trim()
            if (token.isEmpty()) return@button
            perform({
                sessions.save(origin, SupportClient(origin).resumeRequester(token))
                requireNotNull(sessions.load())
            }) { session ->
                requesterToken.text.clear()
                useSession(session)
            }
        }
        signOut = button(getString(R.string.im_sign_out)) {
            val api = client ?: return@button
            perform({
                try {
                    api.logout()
                } catch (error: ApiException) {
                    if (error.status != 401) throw error
                }
                sessions.clear()
            }) {
                getSystemService(NotificationManager::class.java).cancelAll()
                useSession(null)
            }
        }
        notifications = button(getString(R.string.im_enable_notifications)) { enableNotifications() }
        status = label("").apply { accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE }
        openConversations = button(getString(R.string.im_open_conversations)) {
            val api = client ?: return@button
            perform({ api.conversations() }) { conversations ->
                if (conversations.isEmpty()) {
                    status.setText(R.string.im_no_conversations)
                } else {
                    AlertDialog.Builder(this)
                        .setTitle(R.string.im_open_conversations)
                        .setItems(conversations.map { it.subject }.toTypedArray()) { _, index ->
                            selectConversation(conversations[index])
                            refresh()
                        }
                        .setNegativeButton(android.R.string.cancel, null)
                        .show()
                }
            }
        }
        subject = input("Conversation subject", "")
        button("Create conversation") {
            val api = client ?: return@button
            val title = subject.text.toString().trim()
            if (title.isEmpty()) return@button
            val key = createKey?.takeIf { it.first == title }?.second ?: UUID.randomUUID().toString()
            createKey = title to key
            val context = ClientContext.app(this)
            perform({ api.createConversation(title, key, context = context) }) { selected ->
                createKey = null
                selectConversation(selected)
            }
        }
        history = label("")
        reply = input("Message", "")
        button("Send") {
            val api = client ?: return@button
            val current = room ?: return@button
            val text = reply.text.toString().trim()
            if (text.isEmpty()) return@button
            val key = sendKey?.takeIf { it.first == text }?.second ?: UUID.randomUUID().toString()
            sendKey = text to key
            perform({ api.send(current.id, text, key) }) {
                sendKey = null
                if (reply.text.toString().trim() == text) reply.text.clear()
                messages[it.sequence] = it
                render()
            }
        }
        dial = button("Start call") {
            val api = client ?: return@button
            val selected = room ?: return@button
            perform({ api.startCall(selected.id, UUID.randomUUID().toString()) }) { call = it; render() }
        }
        respond = button("Accept call") { changeCall(CallAction.ACCEPT) }
        decline = button("Decline") { changeCall(CallAction.DECLINE) }
        end = button("End call") { changeCall(CallAction.END) }
        joinAudio = button("Join audio") { joinAudio() }
        muteAudio = button("Mute microphone") {
            runCatching { audio.toggleMute() }.onFailure { showAudioStatus(it.message ?: "Unable to mute") }
            render()
        }
        audioStatus = label("").apply { accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE }
        button("Refresh") { refresh() }
        useSession(sessions.load())
        openNotification(intent)
    }

    override fun onStart() {
        super.onStart()
        foreground = true
        startWatch()
        handler.post(poll)
    }

    override fun onStop() {
        foreground = false
        releaseAudio()
        refreshPending = false
        stopWatch()
        handler.removeCallbacks(poll)
        super.onStop()
    }

    override fun onDestroy() {
        worker.shutdownNow()
        super.onDestroy()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        openNotification(intent)
    }

    private fun useSession(session: DemoSession.Connection?) {
        client = session?.api
        actor = session?.actor.orEmpty()
        room = null
        call = null
        sendKey = null
        createKey = null
        destination = null
        refreshPending = false
        messages.clear()
        cursor = 0
        startWatch()
        render()
    }

    private fun openNotification(intent: Intent) {
        val session = sessions.load() ?: return
        val uri = intent.data
        if (uri != null) {
            val parts = uri.pathSegments
            if (uri.scheme != "sevenlink" || uri.authority != "support" || parts.firstOrNull() != session.installation) return
            destination = (parts.getOrNull(1) ?: return) to parts.getOrNull(2)
        } else {
            destination = (intent.getStringExtra("conversation_id") ?: return) to null
        }
        openDestination()
    }

    private fun openDestination() {
        val (conversation, callId) = destination ?: return
        val api = client ?: return
        if (busy) return
        destination = null
        perform({
            val selected = api.conversations().find { it.id == conversation }
            val ringing = callId == null || api.activeCalls().any {
                it.id == callId && it.conversationId == conversation && it.calleeId == actor && it.state == "ringing"
            }
            selected to ringing
        }) { (selected, ringing) ->
            if (selected == null) {
                status.setText(R.string.im_conversation_unavailable)
            } else {
                selectConversation(selected)
                if (!ringing) audioStatus.setText(R.string.im_call_unavailable)
                refresh()
            }
        }
    }

    private fun selectConversation(selected: Conversation) {
        room = selected
        call = null
        sendKey = null
        reply.text.clear()
        messages.clear()
        cursor = 0
        render()
    }

    private fun enableNotifications() {
        val session = sessions.load() ?: return
        if (FirebaseApp.getApps(this).isEmpty()) {
            status.setText(R.string.im_firebase_unavailable)
            return
        }
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), notificationPermission)
            return
        }
        FirebaseMessaging.getInstance().token.addOnCompleteListener(this) { task ->
            if (sessions.load()?.installation != session.installation) return@addOnCompleteListener
            if (!task.isSuccessful) {
                status.setText(R.string.im_notifications_failed)
                return@addOnCompleteListener
            }
            val token = task.result
            worker.execute {
                if (sessions.load()?.installation != session.installation) return@execute
                val registered = runCatching {
                    session.api.registerDevice(session.installation, PushPlatform.FCM, token)
                    sessions.enablePush(session.installation)
                }.isSuccess
                handler.post {
                    if (!isDestroyed && sessions.load()?.installation == session.installation) {
                        status.setText(if (registered) R.string.im_notifications_enabled else R.string.im_notifications_failed)
                    }
                }
            }
        }
    }

    private fun changeCall(action: CallAction) {
        val api = client ?: return
        val selected = call ?: return
        perform({ api.changeCall(selected, action) }) { call = it; render() }
    }

    private fun joinAudio() {
        val selected = call?.takeIf { foreground && it.state == "accepted" } ?: return
        if (checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            permissionCall = selected.id
            requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO), microphonePermission)
            return
        }
        fetchAudioCredentials(selected, renew = false)
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == notificationPermission) {
            if (grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED) enableNotifications()
            else status.setText(R.string.im_notifications_denied)
            return
        }
        if (requestCode != microphonePermission) return
        val requestedCall = permissionCall
        permissionCall = null
        if (grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED) {
            if (requestedCall == call?.id) joinAudio()
        } else {
            showAudioStatus("Microphone permission is required to join audio")
        }
    }

    private fun renewAudio() {
        val selected = call?.takeIf { foreground && it.id == audioCall && it.state == "accepted" } ?: return
        fetchAudioCredentials(selected, renew = true)
    }

    private fun fetchAudioCredentials(selected: Call, renew: Boolean) {
        val api = client ?: return
        if (audioPending) return
        val generation = ++audioGeneration
        audioPending = true
        render()
        worker.execute {
            val result = runCatching { api.callCredentials(selected) }
            handler.post {
                if (generation != audioGeneration || isDestroyed) return@post
                audioPending = false
                if (!foreground || client !== api || call?.id != selected.id || call?.state != "accepted") {
                    render()
                    return@post
                }
                result.mapCatching { credentials ->
                    if (renew) audio.renew(credentials) else {
                        audioCall = selected.id
                        audio.join(credentials)
                    }
                }.onFailure {
                    releaseAudio()
                    showAudioStatus(it.message ?: "Unable to connect audio")
                }
                render()
            }
        }
    }

    private fun showAudioStatus(message: String) {
        audioStatus.text = message
        render()
    }

    private fun releaseAudio() {
        audioGeneration++
        audioPending = false
        if (audioCall != null) audio.close()
        audioCall = null
        audioStatus.text = ""
    }

    private companion object {
        const val microphonePermission = 12
        const val notificationPermission = 13
    }

    private fun stopWatch() {
        watchGeneration++
        watch?.close()
        watch = null
        realtime = RealtimeState.DISCONNECTED
    }

    private fun startWatch() {
        stopWatch()
        val api = client ?: return
        if (!foreground) return
        val generation = watchGeneration
        watch = api.watch(
            onSync = { handler.post { if (generation == watchGeneration) refresh() } },
            onState = { state -> handler.post {
                if (generation == watchGeneration) {
                    realtime = state
                    render()
                }
            } },
        )
    }

    private fun refresh() {
        val api = client ?: return
        val selected = room ?: return
        if (busy) { refreshPending = true; return }
        val after = cursor
        perform({
            val latest = api.conversations().find { it.id == selected.id } ?: selected
            val page = mutableListOf<Message>()
            var next = after
            // Bound each fetch so a long history does not starve interactive requests.
            for (batchIndex in 0 until 5) {
                val batch = api.history(selected.id, next)
                page.addAll(batch)
                if (batch.size < 100) break
                next = batch.last().sequence
            }
            page.lastOrNull()?.let { api.markRead(selected.id, it.sequence) }
            Triple(latest, page, api.activeCalls().find { it.conversationId == selected.id })
        }) { (latest, page, active) ->
            room = latest
            page.forEach { messages[it.sequence] = it }
            page.lastOrNull()?.let { cursor = it.sequence }
            if (page.size == 500) refreshPending = true
            call = active
            render()
        }
    }

    private fun render() {
        connect.isEnabled = client == null
        connectRequester.isEnabled = client == null
        openConversations.isEnabled = client != null
        signOut.isEnabled = client != null
        notifications.isEnabled = client != null
        val selected = room
        val active = call
        if (audioCall != null && (active == null || active.id != audioCall || active.state != "accepted")) releaseAudio()
        status.text = when {
            selected == null && client != null -> "Connected"
            selected == null -> ""
            active != null -> selected.subject + " · " + active.state
            else -> selected.subject
        }
        if (client != null) status.append(" · " + when (realtime) {
            RealtimeState.CONNECTED -> "Realtime online"
            RealtimeState.CONNECTING -> "Connecting realtime"
            RealtimeState.DISCONNECTED -> "History sync"
        })
        history.text = messages.toSortedMap().values.joinToString("\n\n") {
            val speaker = if (it.authorId == actor) "You" else "Support"
            "$speaker\n${it.body}"
        }
        val ringing = active?.state == "ringing"
        val incoming = ringing && active?.calleeId == actor
        respond.visibility = if (incoming) View.VISIBLE else View.GONE
        decline.visibility = respond.visibility
        end.visibility = if (active?.state == "accepted" || ringing && !incoming) View.VISIBLE else View.GONE
        joinAudio.visibility = if (active?.state == "accepted" && !audio.joined) View.VISIBLE else View.GONE
        joinAudio.isEnabled = !audioPending
        muteAudio.visibility = if (audio.joined) View.VISIBLE else View.GONE
        muteAudio.text = if (audio.muted) "Unmute microphone" else "Mute microphone"
        dial.isEnabled = selected != null && !selected.closed && selected.agentId.isNotEmpty() && active == null
    }

    private fun <T> perform(operation: () -> T, success: (T) -> Unit) {
        if (busy) return
        busy = true
        worker.execute {
            val outcome = runCatching(operation)
            runOnUiThread {
                busy = false
                if (!isDestroyed) {
                    outcome.onSuccess(success).onFailure { status.text = it.message ?: "Request failed" }
                    openDestination()
                    if (foreground && refreshPending) {
                        refreshPending = false
                        refresh()
                    }
                }
            }
        }
    }

    private fun label(value: String) = TextView(this).apply {
        text = value
        textSize = 16f
        content.addView(this)
    }

    private fun input(name: String, value: String) = EditText(this).apply {
        val inputId = View.generateViewId()
        id = inputId
        label(name).labelFor = inputId
        setText(value)
        content.addView(this)
    }

    private fun button(title: String, action: () -> Unit) = Button(this).apply {
        text = title
        minHeight = (48 * resources.displayMetrics.density).toInt()
        setOnClickListener { action() }
        content.addView(this)
    }
}
