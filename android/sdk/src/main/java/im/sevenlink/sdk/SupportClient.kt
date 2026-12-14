package im.sevenlink.sdk

import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import java.nio.charset.StandardCharsets.UTF_8
import java.time.ZoneId
import java.util.Locale

data class Session(val token: String, val actorId: String, val expiresAt: String)
data class Conversation(val id: String, val subject: String, val agentId: String, val closed: Boolean)
data class Message(
    val sequence: Long, val authorId: String, val body: String, val id: String? = null,
    val attachment: Attachment? = null,
    /** "chat", "bot" or "card"; older servers omit it. */
    val kind: String? = null,
    /** The structured content of a card message; [body] holds its plain-text form. */
    val card: Card? = null,
)
data class Capabilities(val voice: Boolean, val attachments: Boolean, val platformSupport: Boolean)
data class SessionTenant(val slug: String, val name: String)
/** The signed-in actor. [queueId] is set when a requester session is bound to one queue. */
data class SessionInfo(
    val actorId: String, val role: String, val admin: Boolean, val expiresAt: String,
    val queueId: String?, val tenant: SessionTenant,
)
/** A conversation in an agent's inbox. [requester] is set for chat conversations. */
data class InboxItem(
    val conversation: Conversation, val channel: String, val unread: Long, val readSequence: Long,
    val peerReadSequence: Long, val requester: RequesterProfile?,
)
data class InboxPage(val items: List<InboxItem>, val nextCursor: String?)
data class Call(
    val id: String, val conversationId: String, val callerId: String, val calleeId: String,
    val state: String, val deadline: String,
)
data class CallCredentials(val provider: String, val room: String, val participant: String, val token: String,
    val appId: String?, val expiresAt: String)
enum class CallAction(val wire: String) { ACCEPT("accept"), DECLINE("decline"), END("end") }
enum class PushPlatform(val wire: String) { APNS("apns"), PUSHKIT("pushkit"), FCM("fcm") }
enum class NotificationKind(val wire: String) { TRANSACTIONAL("transactional"), MARKETING("marketing") }
/** A preference applies to every channel ([ALL], the server default) or to one channel. */
enum class NotificationChannel(val wire: String) { ALL("*"), PUSH("push"), SMS("sms"), EMAIL("email"), WHATSAPP("whatsapp") }
/** Whether each channel is on for a category; a channel without its own choice follows the category. */
data class NotificationChannels(val push: Boolean, val sms: Boolean, val email: Boolean, val whatsapp: Boolean)
/** One notification category and the signed-in person's choice. Changing a [locked] category fails with 409. */
data class NotificationCategory(
    val key: String, val kind: NotificationKind, val name: String, val description: String?,
    val enabled: Boolean, val locked: Boolean, val defaultEnabled: Boolean, val channels: NotificationChannels,
)
/** [marketing] tells whether marketing notifications are on as a whole. */
data class NotificationPreferences(val app: String, val marketing: Boolean, val categories: List<NotificationCategory>)
/** One notification in the in-app inbox, rendered in the requested locale. [readAt] is null while unread. */
data class InboxNotification(
    val id: String, val category: String, val title: String?, val body: String?, val locKey: String?, val locArgs: List<String>,
    val link: String?, val image: String?, val data: Map<String, String>, val createdAt: String, val readAt: String?,
)
/** A page of the inbox, newest first; pass [nextCursor] back as `cursor`. [unread] counts every unread item of the app. */
data class NotificationInbox(val items: List<InboxNotification>, val nextCursor: String?, val unread: Long)
/** One topic the signed-in person is in; the business server adds members and the person may leave. */
data class NotificationTopic(val topic: String, val subscribedAt: String)
class ApiException(val status: Int, detail: String) : IOException(detail)

/**
 * Synchronous client. Call it from a background thread or a coroutine on Dispatchers.IO.
 * [appId] names the app in the server's push configuration; without it the server uses `default`.
 */
class SupportClient(baseUrl: String, private val token: String? = null, private val appId: String? = null) {
    private val base = URI(baseUrl).also {
        require(it.host != null && it.rawUserInfo == null && it.rawQuery == null && it.rawFragment == null)
        require(it.rawPath.isNullOrEmpty() || it.rawPath == "/")
        require(it.scheme == "https" || it.scheme == "http" && it.host in setOf("127.0.0.1", "localhost", "10.0.2.2"))
    }

    fun watch(onSync: () -> Unit, onState: (RealtimeState) -> Unit = {}): AutoCloseable {
        val sessionToken = requireNotNull(token) { "Realtime requires an authenticated session" }
        val scheme = if (base.scheme == "https") "wss" else "ws"
        val url = URI(scheme, base.authority, "/connection/websocket", null, null)
        return connectRealtime(url.toString(), sessionToken, onSync, onState)
    }

    fun authenticated(session: Session) = SupportClient(base.toString(), session.token, appId)

    fun resumeRequester(token: String): Session {
        val identity = SupportClient(base.toString(), token, appId).objectRequest("GET", "/v1/session")
        if (identity.getString("role") != "guest") throw ApiException(403, "Customer session required")
        return Session(token, identity.getString("actor_id"), identity.getString("expires_at"))
    }

    fun openGuest(tenant: String): Session = session(objectRequest("POST", "/v1/tenants/${encode(tenant)}/guest-sessions"))

    fun identity(): SessionInfo {
        val value = objectRequest("GET", "/v1/session")
        val tenant = value.getJSONObject("tenant")
        return SessionInfo(value.getString("actor_id"), value.getString("role"), value.optBoolean("admin"),
            value.getString("expires_at"), value.text("queue_id"), SessionTenant(tenant.getString("slug"), tenant.getString("name")))
    }

    fun capabilities(): Capabilities {
        val value = objectRequest("GET", "/v1/capabilities")
        return Capabilities(value.optBoolean("voice"), value.optBoolean("attachments"), value.optBoolean("platform_support"))
    }

    /**
     * Opens a platform support session for an agent of a linked merchant tenant.
     * Offer it when [Capabilities.platformSupport] is true, then pass the result
     * to [authenticated] to contact the platform as a merchant requester.
     */
    fun openPlatformSupport(): Session = session(objectRequest("POST", "/v1/platform-support/sessions"))

    /** Creates a conversation. Pass [context], for example [ClientContext.app], to describe the app and item. */
    fun createConversation(subject: String, requestKey: String, queueId: String = "", context: ClientContext? = null): Conversation {
        val content = body("subject" to subject, "request_key" to requestKey, "queue_id" to queueId)
        context?.let { content.put("context", it.toJson()) }
        return conversation(objectRequest("POST", "/v1/conversations", content))
    }

    fun conversations(): List<Conversation> =
        arrayRequest("/v1/conversations").map(::conversation)

    /** Lists an agent's inbox. */
    fun inbox(query: String = "", cursor: String = "", limit: Int = 30): InboxPage {
        require(limit in 1..100)
        val page = objectRequest("GET", "/v1/conversations/page?q=${encode(query)}&cursor=${encode(cursor)}&limit=$limit")
        val items = page.optJSONArray("items") ?: JSONArray()
        return InboxPage(List(items.length()) { index ->
            val item = items.getJSONObject(index)
            InboxItem(conversation(item), item.getString("channel"), item.optLong("unread"), item.optLong("read_sequence"),
                item.optLong("peer_read_sequence"), item.optJSONObject("requester")?.let(::requesterProfile))
        }, page.text("next_cursor"))
    }

    /** Returns what an agent may see about the requester of a chat conversation. */
    fun conversationContext(conversationId: String): ConversationContext =
        conversationContext(objectRequest("GET", room(conversationId) + "/context"))

    fun send(conversationId: String, text: String, requestKey: String): Message =
        message(objectRequest("POST", room(conversationId) + "/messages",
            body("body" to text, "request_key" to requestKey)))

    /** Sends a card such as the product the requester was viewing. Reuse [requestKey] when retrying. */
    fun sendCard(conversationId: String, card: Card, requestKey: String): Message =
        message(objectRequest("POST", room(conversationId) + "/cards",
            body("request_key" to requestKey, "card" to card.toJson())))

    fun history(conversationId: String, after: Long = 0, limit: Int = 100): List<Message> {
        require(after >= 0 && limit in 1..100)
        return arrayRequest(room(conversationId) + "/messages?after=$after&limit=$limit").map(::message)
    }

    /**
     * Sends a file or voice note of at most [MAX_ATTACHMENT_BYTES]. Reuse [requestKey] when retrying.
     * The server accepts voice notes in WebM, Ogg, MP4 (M4A), MP3, WAV, or AAC and verifies the type.
     */
    fun sendAttachment(conversationId: String, content: ByteArray, name: String, kind: AttachmentKind,
                       requestKey: String): Message {
        val path = room(conversationId) + "/attachments?name=${encode(name)}&kind=${kind.wire}"
        val reply = transfer("POST", path, content to "application/octet-stream", requestKey, json = true, ATTACHMENT_TIMEOUT)
        return message(JSONObject(String(reply, UTF_8)))
    }

    /** Downloads the attachment of the message at [sequence]. */
    fun downloadAttachment(conversationId: String, sequence: Long): ByteArray {
        require(sequence >= 1)
        return transfer("GET", room(conversationId) + "/attachments/$sequence", null, null, json = false, ATTACHMENT_TIMEOUT)
    }

    fun markRead(conversationId: String, sequence: Long) {
        objectRequest("PUT", room(conversationId) + "/read", body("sequence" to sequence))
    }

    fun logout() { objectRequest("POST", "/v1/session/logout") }

    /**
     * Registers a push token with the configured app ID and the device locale
     * (BCP 47) and IANA time zone. Values the server would reject are left out.
     */
    fun registerDevice(id: String, platform: PushPlatform, token: String) =
        registerDevice(id, platform, token, Locale.getDefault(), ZoneId.systemDefault())

    internal fun registerDevice(id: String, platform: PushPlatform, token: String, locale: Locale, zone: ZoneId) {
        val content = body("token" to token).putOpt("app_id", appId)
            .putOpt("locale", localeTag(locale, deviceLocalePattern)).putOpt("time_zone", zoneName(zone))
        objectRequest("PUT", "/v1/devices/${encode(id)}/${platform.wire}", content)
    }

    fun unregisterDevice(id: String, platform: PushPlatform) {
        objectRequest("DELETE", "/v1/devices/${encode(id)}/${platform.wire}")
    }

    /**
     * Lists notification categories with the signed-in person's choices, named in
     * [locale] (default: the device locale). [app] defaults to the configured app ID.
     */
    fun notificationPreferences(app: String? = appId, locale: String? = localeTag(Locale.getDefault(), deviceLocalePattern)):
        NotificationPreferences {
        val query = listOfNotNull(app?.let { "app=${encode(it)}" }, locale?.let { "locale=${encode(it)}" })
        val value = objectRequest("GET", "/v1/notification-preferences" +
            if (query.isEmpty()) "" else query.joinToString("&", "?"))
        val items = value.optJSONArray("categories") ?: JSONArray()
        return NotificationPreferences(value.getString("app"), value.getBoolean("marketing"), List(items.length()) { index ->
            val item = items.getJSONObject(index)
            val enabled = item.getBoolean("enabled")
            // Channels this SDK does not know are ignored; one the server leaves out follows the category.
            val channels = item.optJSONObject("channels") ?: JSONObject()
            fun channel(name: String) = channels.optBoolean(name, enabled)
            NotificationCategory(item.getString("key"),
                if (item.getString("kind") == NotificationKind.MARKETING.wire) NotificationKind.MARKETING else NotificationKind.TRANSACTIONAL,
                item.getString("name"), item.text("description"), enabled, item.getBoolean("locked"),
                item.getBoolean("default_enabled"),
                NotificationChannels(channel("push"), channel("sms"), channel("email"), channel("whatsapp")))
        })
    }

    /** Switches one category, or every marketing category with `*`, for [channel] or, when null, every channel. */
    fun setNotificationPreference(app: String, category: String, enabled: Boolean, channel: NotificationChannel? = null) {
        objectRequest("PUT", "/v1/notification-preferences/${encode(app)}/${encode(category)}",
            body("enabled" to enabled).putOpt("channel", channel?.wire))
    }

    /**
     * Lists one page of the in-app inbox, newest first, with text in [locale] (default: the device locale).
     * [app] defaults to the configured app ID; [unread] lists unread items only.
     */
    fun notificationInbox(cursor: String = "", limit: Int = 30, unread: Boolean = false, app: String? = appId,
                          locale: String? = localeTag(Locale.getDefault(), deviceLocalePattern)): NotificationInbox {
        require(limit in 1..100)
        val query = listOfNotNull(app?.let { "app=${encode(it)}" }, locale?.let { "locale=${encode(it)}" },
            cursor.takeIf { it.isNotEmpty() }?.let { "cursor=${encode(it)}" }, "limit=$limit", "unread=true".takeIf { unread })
        val page = objectRequest("GET", "/v1/notification-inbox" + query.joinToString("&", "?"))
        val items = page.optJSONArray("items") ?: JSONArray()
        return NotificationInbox(List(items.length()) { index ->
            val item = items.getJSONObject(index)
            val args = item.optJSONArray("loc_args") ?: JSONArray()
            val data = item.optJSONObject("data") ?: JSONObject()
            InboxNotification(item.getString("id"), item.getString("category"), item.text("title"), item.text("body"),
                item.text("loc_key"), List(args.length()) { args.getString(it) }, item.text("link"), item.text("image"),
                data.keys().asSequence().associateWith { data.getString(it) }, item.getString("created_at"), item.text("read_at"))
        }, page.text("next"), page.optLong("unread"))
    }

    /** Marks up to 100 inbox items read and returns how many were unread. */
    fun markNotificationsRead(ids: List<String>, app: String? = appId): Long =
        objectRequest("POST", "/v1/notification-inbox/read", JSONObject().putOpt("app", app).put("ids", JSONArray(ids)))
            .getLong("updated")

    /** Marks every inbox item of [app] read and returns how many were unread. */
    fun markAllNotificationsRead(app: String? = appId): Long =
        objectRequest("POST", "/v1/notification-inbox/read", JSONObject().putOpt("app", app).put("all", true)).getLong("updated")

    /** Removes one inbox item; an unknown item fails with [ApiException] status 404. */
    fun deleteInboxNotification(id: String) {
        objectRequest("DELETE", "/v1/notification-inbox/${encode(id)}")
    }

    /** Lists the topics the signed-in person is in for [app] (default: the configured app ID), in key order. */
    fun notificationTopics(app: String? = appId): List<NotificationTopic> {
        val topics = objectRequest("GET", "/v1/notification-topics" + (app?.let { "?app=${encode(it)}" } ?: ""))
            .optJSONArray("topics") ?: JSONArray()
        return List(topics.length()) { index ->
            val item = topics.getJSONObject(index)
            NotificationTopic(item.getString("topic"), item.getString("subscribed_at"))
        }
    }

    /**
     * Leaves one topic of [app] (default: the configured app ID, else `default`);
     * a topic the person is not in fails with [ApiException] status 404.
     */
    fun leaveNotificationTopic(topic: String, app: String = appId ?: "default") {
        objectRequest("DELETE", "/v1/notification-topics/${encode(app)}/${encode(topic)}")
    }

    fun activeCalls(): List<Call> = arrayRequest("/v1/calls").map(::callInfo)

    fun startCall(conversationId: String, requestKey: String): Call =
        callInfo(objectRequest("POST", room(conversationId) + "/calls", body("request_key" to requestKey)))

    fun changeCall(call: Call, action: CallAction): Call =
        callInfo(objectRequest("POST", callPath(call) + "/state", body("action" to action.wire)))

    fun callCredentials(call: Call): CallCredentials {
        val value = objectRequest("POST", callPath(call) + "/credentials")
        return CallCredentials(value.getString("provider"), value.getString("room"),
            value.getString("participant"), value.getString("token"), value.optString("app_id").ifEmpty { null },
            value.getString("expires_at"))
    }

    private fun callInfo(value: JSONObject) = Call(value.getString("id"), value.getString("conversation_id"),
        value.getString("caller_id"), value.getString("callee_id"), value.getString("state"), value.getString("deadline"))
    private fun conversation(value: JSONObject) = Conversation(value.getString("id"), value.getString("subject"),
        value.optString("agent_id"), !value.isNull("closed_at"))
    private fun session(value: JSONObject) =
        Session(value.getString("token"), value.getString("actor_id"), value.getString("expires_at"))
    private fun message(value: JSONObject) = Message(value.getLong("sequence"), value.getString("author_id"), value.getString("body"),
        value.optString("id").takeUnless { value.isNull("id") }, value.optJSONObject("attachment")?.let(::attachment),
        value.text("kind"), value.optJSONObject("card")?.let { Card.from(it) })
    private fun attachment(value: JSONObject) = Attachment(value.getString("name"),
        if (value.getString("kind") == AttachmentKind.VOICE.wire) AttachmentKind.VOICE else AttachmentKind.FILE,
        value.getString("media_type"), value.getLong("size"))
    private fun room(id: String) = "/v1/conversations/${encode(id)}"
    private fun callPath(call: Call) = room(call.conversationId) + "/calls/${encode(call.id)}"
    private fun encode(value: String) = URLEncoder.encode(value, "UTF-8").replace("+", "%20")
    private fun body(vararg entries: Pair<String, Any>) = JSONObject(entries.toMap())
    private fun objectRequest(method: String, path: String, body: JSONObject? = null) = JSONObject(request(method, path, body))
    private fun arrayRequest(path: String): List<JSONObject> {
        val list = JSONArray(request("GET", path))
        return List(list.length()) { list.getJSONObject(it) }
    }

    private fun request(method: String, path: String, body: JSONObject? = null): String {
        val payload = body?.let { it.toString().toByteArray(UTF_8) to "application/json" }
        return String(transfer(method, path, payload, null, json = true, readTimeout = 10000), UTF_8)
    }

    private fun transfer(method: String, path: String, payload: Pair<ByteArray, String>?, idempotencyKey: String?,
                         json: Boolean, readTimeout: Int): ByteArray {
        val connection = base.resolve(path).toURL().openConnection() as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.instanceFollowRedirects = false
            connection.connectTimeout = 5000
            connection.readTimeout = readTimeout
            if (json) connection.setRequestProperty("Accept", "application/json")
            token?.let { connection.setRequestProperty("Authorization", "Bearer $it") }
            idempotencyKey?.let { connection.setRequestProperty("Idempotency-Key", it) }
            if (payload != null) {
                val (content, type) = payload
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", type)
                connection.setFixedLengthStreamingMode(content.size)
                connection.outputStream.use { it.write(content) }
            }
            val status = connection.responseCode
            if (status !in 200..299) {
                val detail = connection.errorStream?.bufferedReader(UTF_8)?.use { it.readText() }
                val problem = runCatching { JSONObject(detail.orEmpty()).optString("detail") }.getOrNull().orEmpty()
                throw ApiException(status, problem.ifEmpty { "HTTP $status" })
            }
            return connection.inputStream.use { it.readBytes() }
        } finally {
            connection.disconnect()
        }
    }

    private companion object {
        /** The server allows 30 seconds to store an attachment. */
        const val ATTACHMENT_TIMEOUT = 35000
    }
}
