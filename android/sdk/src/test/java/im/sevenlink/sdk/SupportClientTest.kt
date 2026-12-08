package im.sevenlink.sdk

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class SupportClientTest {
    @Test
    fun resumesOnlyRequesterSessions() = withServer {
        val expiry = "2030-01-01T00:00:00Z"
        replies.add(200 to """{"actor_id":"visitor","role":"guest","expires_at":"$expiry"}""")
        assertEquals(Session("test-token", "visitor", expiry), client.resumeRequester("test-token"))
        request("GET", "/v1/session")
        replies.add(200 to """{"actor_id":"agent","role":"agent","expires_at":"$expiry"}""")
        assertEquals(403, assertThrows(ApiException::class.java) { client.resumeRequester("test-token") }.status)
        request("GET", "/v1/session")
        replies.add(401 to """{"detail":"invalid or expired session"}""")
        assertEquals(401, assertThrows(ApiException::class.java) { client.resumeRequester("test-token") }.status)
        request("GET", "/v1/session")
    }

    @Test
    fun guestSessionAuthAndMessageHistory() = withServer {
        replies.add(200 to """{"token":"test-token","actor_id":"visitor","expires_at":"2030-01-01T00:00:00Z"}""")
        val visitor = client.openGuest("shop /1")
        assertEquals("visitor", visitor.actorId)
        request("POST", "/v1/tenants/shop%20%2F1/guest-sessions", authenticated = false)
        val signedIn = client.authenticated(visitor)

        replies.add(200 to """{"id":"room","subject":"Delivery","agent_id":""}""")
        assertFalse(signedIn.createConversation("Delivery", "create-id").closed)
        assertEquals("create-id", request("POST", "/v1/conversations").getString("request_key"))
        replies.add(200 to """[{"id":"room","subject":"Delivery","closed_at":"2030-01-01T00:00:00Z"}]""")
        assertTrue(signedIn.conversations().single().closed)
        request("GET", "/v1/conversations")

        val message = """{"sequence":42,"author_id":"visitor","body":"你好"}"""
        replies.add(200 to message)
        assertEquals(42L, signedIn.send("room/1", "你好", "send-id").sequence)
        val sent = request("POST", "/v1/conversations/room%2F1/messages")
        assertEquals("你好", sent.getString("body"))
        assertEquals("send-id", sent.getString("request_key"))
        replies.add(200 to "[$message]")
        assertEquals("visitor", signedIn.history("room/1", 41, 2).single().authorId)
        request("GET", "/v1/conversations/room%2F1/messages?after=41&limit=2")
        replies.add(200 to """{"completed":true}""")
        signedIn.markRead("room/1", 42)
        assertEquals(42L, request("PUT", "/v1/conversations/room%2F1/read").getLong("sequence"))
        assertThrows(IllegalArgumentException::class.java) { signedIn.history("room", after = -1) }
        assertThrows(IllegalArgumentException::class.java) { signedIn.history("room", limit = 101) }
    }

    @Test
    fun callsAndDeviceRegistrationUseServerContract() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        val call = """{"id":"call/1","conversation_id":"room/1","caller_id":"agent","callee_id":"visitor","state":"ringing","deadline":"2030-01-01T00:00:00Z"}"""
        replies.add(200 to "[$call]")
        val incoming = signedIn.activeCalls().single()
        assertEquals("visitor", incoming.calleeId)
        request("GET", "/v1/calls")
        replies.add(200 to call)
        assertEquals("ringing", signedIn.startCall("room/1", "start-id").state)
        assertEquals("start-id", request("POST", "/v1/conversations/room%2F1/calls").getString("request_key"))
        replies.add(200 to call.replace("ringing", "accepted"))
        assertEquals("accepted", signedIn.changeCall(incoming, CallAction.ACCEPT).state)
        assertEquals("accept", request("POST", "/v1/conversations/room%2F1/calls/call%2F1/state").getString("action"))
        replies.add(200 to """{"provider":"other","room":"media","participant":"visitor","token":"media-token","expires_at":"2030-01-01T00:00:00Z"}""")
        val credentials = signedIn.callCredentials(incoming)
        assertEquals("media-token", credentials.token)
        assertNull(credentials.appId)
        request("POST", "/v1/conversations/room%2F1/calls/call%2F1/credentials")

        replies.add(200 to """{"completed":true}""")
        signedIn.registerDevice("installation/1", PushPlatform.FCM, "push-token")
        assertEquals("push-token", request("PUT", "/v1/devices/installation%2F1/fcm").getString("token"))
        replies.add(200 to """{"completed":true}""")
        signedIn.unregisterDevice("installation/1", PushPlatform.FCM)
        request("DELETE", "/v1/devices/installation%2F1/fcm")
        replies.add(200 to """{"completed":true}""")
        signedIn.logout()
        request("POST", "/v1/session/logout")
    }

    @Test
    fun transportReportsProblemsAndRejectsRedirects() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        replies.add(409 to """{"detail":"revision conflict"}""")
        val conflict = assertThrows(ApiException::class.java) { signedIn.conversations() }
        assertEquals(409, conflict.status)
        assertEquals("revision conflict", conflict.message)
        request("GET", "/v1/conversations")
        replies.add(503 to "unavailable")
        assertEquals("HTTP 503", assertThrows(ApiException::class.java) { signedIn.conversations() }.message)
        request("GET", "/v1/conversations")
        replies.add(302 to "")
        assertEquals(302, assertThrows(ApiException::class.java) { signedIn.conversations() }.status)
        request("GET", "/v1/conversations")
        assertTrue(requests.isEmpty())
        assertThrows(IllegalArgumentException::class.java) { SupportClient("http://example.test") }
        assertThrows(IllegalArgumentException::class.java) { SupportClient("https://example.test/path") }
        assertThrows(IllegalArgumentException::class.java) { client.watch({}) }
    }

    private fun withServer(test: Fixture.() -> Unit) {
        Fixture().use { it.test() }
    }

    private class Fixture : AutoCloseable {
        private data class Request(val method: String, val target: String, val authorization: String?, val body: String)

        val replies = LinkedBlockingQueue<Pair<Int, String>>()
        private val received = LinkedBlockingQueue<Request>()
        val requests: Collection<*> get() = received
        private val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val origin = "http://127.0.0.1:${server.address.port}"
        val client = SupportClient(origin)

        init {
            server.createContext("/") { exchange ->
                exchange.use {
                    received.add(Request(exchange.requestMethod, exchange.requestURI.toString(),
                        exchange.requestHeaders.getFirst("Authorization"),
                        exchange.requestBody.bufferedReader(Charsets.UTF_8).use { it.readText() }))
                    val (status, response) = replies.poll() ?: (500 to "Unexpected request")
                    if (status == 302) exchange.responseHeaders.set("Location", "$origin/unexpected")
                    val content = response.toByteArray(Charsets.UTF_8)
                    exchange.sendResponseHeaders(status, content.size.toLong())
                    exchange.responseBody.use { it.write(content) }
                }
            }
            server.start()
        }

        fun request(method: String, target: String, authenticated: Boolean = true): JSONObject {
            val captured = checkNotNull(received.poll(2, TimeUnit.SECONDS))
            assertEquals(method, captured.method)
            assertEquals(target, captured.target)
            assertEquals(if (authenticated) "Bearer test-token" else null, captured.authorization)
            return JSONObject(captured.body.ifEmpty { "{}" })
        }

        override fun close() = server.stop(0)
    }
}
