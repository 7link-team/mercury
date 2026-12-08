package im.sevenlink.sdk

import com.google.protobuf.ByteString
import io.github.centrifugal.centrifuge.internal.protocol.Protocol
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okio.ByteString.Companion.toByteString
import java.io.ByteArrayOutputStream
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger

class RealtimeTest {
    @Test
    fun watchAuthenticatesAndFiltersPublications() {
        MockWebServer().use { server ->
            val received = LinkedBlockingQueue<Protocol.Command>()
            val states = LinkedBlockingQueue<RealtimeState>()
            val signals = AtomicInteger()
            val serverSockets = LinkedBlockingQueue<WebSocket>()
            server.enqueue(MockResponse().withWebSocketUpgrade(object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    serverSockets.add(webSocket)
                }

                override fun onMessage(webSocket: WebSocket, bytes: okio.ByteString) {
                    val command = Protocol.Command.parseDelimitedFrom(bytes.toByteArray().inputStream())
                    received.add(command)
                    val result = Protocol.ConnectResult.newBuilder().setClient("visitor")
                        .putSubs("room", Protocol.SubscribeResult.getDefaultInstance())
                    webSocket.send(reply(Protocol.Reply.newBuilder().setId(command.id).setConnect(result).build()))
                }

                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                    webSocket.close(code, reason)
                }
            }))
            val client = SupportClient("http://127.0.0.1:${server.port}", "test-session")
            client.watch({ signals.incrementAndGet() }, { states.add(it) }).use {
                val upgrade = checkNotNull(server.takeRequest(5, TimeUnit.SECONDS))
                assertEquals("/connection/websocket", upgrade.path)
                val socket = checkNotNull(serverSockets.poll(5, TimeUnit.SECONDS))
                val connect = checkNotNull(received.poll(5, TimeUnit.SECONDS))
                assertEquals("test-session", connect.connect.token)
                assertEquals(RealtimeState.CONNECTING, states.poll(5, TimeUnit.SECONDS))
                assertEquals(RealtimeState.CONNECTED, states.poll(5, TimeUnit.SECONDS))

                for (data in listOf("not JSON", """{"type":"ignored"}""", """{"type":"sync"}""")) {
                    val publication = Protocol.Publication.newBuilder().setData(ByteString.copyFromUtf8(data))
                    val push = Protocol.Push.newBuilder().setChannel("room").setPub(publication)
                    assertTrue(socket.send(reply(Protocol.Reply.newBuilder().setPush(push).build())))
                }
                assertTrue(socket.close(3500, "test finished"))
                assertEquals(RealtimeState.DISCONNECTED, states.poll(5, TimeUnit.SECONDS))
                assertEquals(2, signals.get())
            }
        }
    }

    private fun reply(message: Protocol.Reply): okio.ByteString {
        val buffer = ByteArrayOutputStream()
        message.writeDelimitedTo(buffer)
        return buffer.toByteArray().toByteString()
    }
}
