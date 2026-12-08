package im.sevenlink.demo

import android.content.Intent
import android.os.SystemClock
import android.view.View
import android.view.ViewGroup
import android.view.accessibility.AccessibilityNodeInfo
import android.widget.Button
import android.widget.EditText
import android.widget.TextView
import androidx.test.platform.app.InstrumentationRegistry
import java.net.InetAddress
import java.net.ServerSocket
import kotlin.concurrent.thread
import org.junit.Assert.fail
import org.junit.Test

class RequesterHistoryTest {
    @Test
    fun requesterTokenOpensAnExistingConversation() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val sessions = DemoSession(context)
        sessions.clear()
        ServerSocket(0, 20, InetAddress.getByName("127.0.0.1")).use { server ->
            val fixture = thread(name = "requester-fixture", isDaemon = true) {
                while (!server.isClosed) {
                    val socket = try {
                        server.accept()
                    } catch (error: java.net.SocketException) {
                        if (server.isClosed) break
                        throw error
                    }
                    socket.use {
                        it.soTimeout = 2000
                        val reader = it.getInputStream().bufferedReader()
                        val target = reader.readLine()?.split(' ')?.getOrNull(1).orEmpty()
                        val headers = generateSequence(reader::readLine).takeWhile(String::isNotEmpty).toList()
                        val authorized = headers.any { header ->
                            header.equals("Authorization: Bearer requester-test-token", ignoreCase = true)
                        }
                        val response = if (!authorized) null else when (target.substringBefore('?')) {
                            "/v1/session" -> """{"actor_id":"visitor","role":"guest","expires_at":"2099-01-01T00:00:00Z"}"""
                            "/v1/conversations" -> """[{"id":"existing","subject":"Existing delivery conversation","agent_id":"agent"}]"""
                            "/v1/conversations/existing/messages" -> """[{"sequence":1,"author_id":"agent","body":"Your parcel is in transit."}]"""
                            "/v1/conversations/existing/read" -> """{"completed":true}"""
                            "/v1/calls" -> "[]"
                            else -> null
                        }
                        val status = if (response == null) "404 Not Found" else "200 OK"
                        val body = (response ?: "{}").toByteArray()
                        val head = "HTTP/1.1 $status\r\nContent-Type: application/json\r\nContent-Length: ${body.size}\r\nConnection: close\r\n\r\n"
                        it.getOutputStream().apply {
                            write(head.toByteArray())
                            write(body)
                            flush()
                        }
                    }
                }
            }
            val activity = instrumentation.startActivitySync(
                Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
            )
            try {
                instrumentation.runOnMainSync {
                    val inputs = descendants(activity.window.decorView).filterIsInstance<EditText>().toList()
                    inputs[0].setText("http://127.0.0.1:${server.localPort}")
                    inputs[2].setText("requester-test-token")
                    descendants(activity.window.decorView).filterIsInstance<Button>()
                        .first { it.text == context.getString(R.string.im_requester_connect) }.performClick()
                }
                await("authenticated requester can view conversations") {
                    var clicked = false
                    instrumentation.runOnMainSync {
                        val button = descendants(activity.window.decorView).filterIsInstance<Button>()
                            .first { it.text == context.getString(R.string.im_open_conversations) }
                        clicked = button.isEnabled && button.performClick()
                    }
                    clicked
                }
                await("existing conversation appears") {
                    val item = instrumentation.uiAutomation.rootInActiveWindow
                        ?.findAccessibilityNodeInfosByText("Existing delivery conversation")?.firstOrNull()
                    item?.performAction(AccessibilityNodeInfo.ACTION_CLICK) == true ||
                        item?.parent?.performAction(AccessibilityNodeInfo.ACTION_CLICK) == true
                }
                await("stored history appears") {
                    var visible = false
                    instrumentation.runOnMainSync {
                        visible = descendants(activity.window.decorView).filterIsInstance<TextView>()
                            .any { it.text.contains("Your parcel is in transit.") }
                    }
                    visible
                }
            } finally {
                instrumentation.runOnMainSync { activity.finish() }
                sessions.clear()
                server.close()
                fixture.join(3000)
            }
        }
    }

    private fun descendants(view: View): Sequence<View> = sequence {
        yield(view)
        if (view is ViewGroup) {
            for (index in 0 until view.childCount) yieldAll(descendants(view.getChildAt(index)))
        }
    }

    private fun await(description: String, condition: () -> Boolean) {
        val deadline = SystemClock.elapsedRealtime() + 8000
        while (SystemClock.elapsedRealtime() < deadline) {
            if (condition()) return
            SystemClock.sleep(50)
        }
        fail(description)
    }
}
