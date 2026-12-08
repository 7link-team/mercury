package im.sevenlink.sdk

import org.json.JSONArray
import org.json.JSONObject
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import java.nio.charset.StandardCharsets.UTF_8

data class Session(val token: String, val actorId: String, val expiresAt: String)
data class Conversation(val id: String, val subject: String, val agentId: String, val closed: Boolean)
data class Message(val sequence: Long, val authorId: String, val body: String, val id: String? = null)
data class Call(
    val id: String, val conversationId: String, val callerId: String, val calleeId: String,
    val state: String, val deadline: String,
)
data class CallCredentials(val provider: String, val room: String, val participant: String, val token: String,
    val appId: String?, val expiresAt: String)
enum class CallAction(val wire: String) { ACCEPT("accept"), DECLINE("decline"), END("end") }
enum class PushPlatform(val wire: String) { APNS("apns"), PUSHKIT("pushkit"), FCM("fcm") }
class ApiException(val status: Int, detail: String) : IOException(detail)

/** Synchronous client. Call it from a background thread or a coroutine on Dispatchers.IO. */
class SupportClient(baseUrl: String, private val token: String? = null) {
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

    fun authenticated(session: Session) = SupportClient(base.toString(), session.token)

    fun resumeRequester(token: String): Session {
        val identity = SupportClient(base.toString(), token).objectRequest("GET", "/v1/session")
        if (identity.getString("role") != "guest") throw ApiException(403, "Customer session required")
        return Session(token, identity.getString("actor_id"), identity.getString("expires_at"))
    }

    fun openGuest(tenant: String): Session {
        val result = objectRequest("POST", "/v1/tenants/${encode(tenant)}/guest-sessions")
        return Session(result.getString("token"), result.getString("actor_id"), result.getString("expires_at"))
    }

    fun createConversation(subject: String, requestKey: String, queueId: String = ""): Conversation =
        conversation(objectRequest("POST", "/v1/conversations",
            body("subject" to subject, "request_key" to requestKey, "queue_id" to queueId)))

    fun conversations(): List<Conversation> =
        arrayRequest("/v1/conversations").map(::conversation)

    fun send(conversationId: String, text: String, requestKey: String): Message =
        message(objectRequest("POST", room(conversationId) + "/messages",
            body("body" to text, "request_key" to requestKey)))

    fun history(conversationId: String, after: Long = 0, limit: Int = 100): List<Message> {
        require(after >= 0 && limit in 1..100)
        return arrayRequest(room(conversationId) + "/messages?after=$after&limit=$limit").map(::message)
    }

    fun markRead(conversationId: String, sequence: Long) {
        objectRequest("PUT", room(conversationId) + "/read", body("sequence" to sequence))
    }

    fun logout() { objectRequest("POST", "/v1/session/logout") }

    fun registerDevice(id: String, platform: PushPlatform, token: String) {
        objectRequest("PUT", "/v1/devices/${encode(id)}/${platform.wire}", body("token" to token))
    }

    fun unregisterDevice(id: String, platform: PushPlatform) {
        objectRequest("DELETE", "/v1/devices/${encode(id)}/${platform.wire}")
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
    private fun message(value: JSONObject) = Message(value.getLong("sequence"), value.getString("author_id"), value.getString("body"),
        value.optString("id").takeUnless { value.isNull("id") })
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
        val connection = base.resolve(path).toURL().openConnection() as HttpURLConnection
        try {
            connection.requestMethod = method
            connection.instanceFollowRedirects = false
            connection.connectTimeout = 5000
            connection.readTimeout = 10000
            connection.setRequestProperty("Accept", "application/json")
            token?.let { connection.setRequestProperty("Authorization", "Bearer $it") }
            if (body != null) {
                val content = body.toString().toByteArray(UTF_8)
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json")
                connection.setFixedLengthStreamingMode(content.size)
                connection.outputStream.use { it.write(content) }
            }
            val status = connection.responseCode
            if (status !in 200..299) {
                val detail = connection.errorStream?.bufferedReader(UTF_8)?.use { it.readText() }
                val problem = runCatching { JSONObject(detail.orEmpty()).optString("detail") }.getOrNull().orEmpty()
                throw ApiException(status, problem.ifEmpty { "HTTP $status" })
            }
            return connection.inputStream.bufferedReader(UTF_8).use { it.readText() }
        } finally {
            connection.disconnect()
        }
    }
}
