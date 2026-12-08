package im.sevenlink.demo

import android.app.Notification
import android.app.NotificationManager
import android.os.SystemClock
import androidx.test.platform.app.InstrumentationRegistry
import im.sevenlink.sdk.Session
import java.time.Instant
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class CallNotificationTest {
    @Test
    fun onlyLiveCallsProduceOneNotificationAfterOptIn() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val manager = context.getSystemService(NotificationManager::class.java)
        val sessions = DemoSession(context)
        val now = Instant.now()
        val payload = mapOf("event" to "incoming_call", "call_id" to "demo-call",
            "conversation_id" to "demo-conversation", "expires_at" to now.plusSeconds(20).toString())
        instrumentation.uiAutomation.grantRuntimePermission(context.packageName, "android.permission.POST_NOTIFICATIONS")
        assertTrue(manager.areNotificationsEnabled())
        sessions.save("https://example.test", Session("demo-token", "demo-actor", now.plusSeconds(60).toString()))
        try {
            showSupportNotification(context, payload)
            assertFalse(manager.activeNotifications.any { it.tag == "demo-call" })
            sessions.enablePush(requireNotNull(sessions.load()).installation)
            showSupportNotification(context, payload + ("expires_at" to now.minusSeconds(1).toString()))
            showSupportNotification(context, payload - "call_id")
            assertFalse(manager.activeNotifications.any { it.id == 1 })
            repeat(2) { showSupportNotification(context, payload) }
            val deadline = SystemClock.elapsedRealtime() + 5000
            while (manager.activeNotifications.none { it.tag == "demo-call" } && SystemClock.elapsedRealtime() < deadline) {
                SystemClock.sleep(50)
            }
            val call = manager.activeNotifications.single { it.tag == "demo-call" }.notification
            assertEquals(Notification.CATEGORY_CALL, call.category)
            assertEquals("support-calls", call.channelId)
            assertTrue(call.timeoutAfter in 1..20000)
        } finally {
            manager.cancel("demo-call", 1)
            sessions.clear()
        }
    }
}
