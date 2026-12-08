package im.sevenlink.demo

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.util.Log
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import im.sevenlink.sdk.PushPlatform
import im.sevenlink.sdk.Session
import im.sevenlink.sdk.SupportClient
import java.time.Instant
import java.util.UUID

internal class DemoSession(context: Context) {
    private val prefs = context.getSharedPreferences("support-session", Context.MODE_PRIVATE)

    fun save(origin: String, session: Session) {
        prefs.edit().putString("origin", origin).putString("token", session.token)
            .putString("actor", session.actorId).putString("expires", session.expiresAt)
            .putString("installation", UUID.randomUUID().toString()).commit()
    }

    fun load(): Connection? {
        val origin = prefs.getString("origin", null) ?: return null
        val token = prefs.getString("token", null) ?: return null
        val actor = prefs.getString("actor", null) ?: return null
        val expires = prefs.getString("expires", null) ?: return null
        val installation = prefs.getString("installation", null) ?: return null
        if (!Instant.parse(expires).isAfter(Instant.now())) return null
        return Connection(SupportClient(origin, token), actor, installation, prefs.getBoolean("push", false))
    }

    fun enablePush(installation: String) {
        if (prefs.getString("installation", null) == installation) prefs.edit().putBoolean("push", true).apply()
    }

    fun clear() { prefs.edit().clear().commit() }

    data class Connection(val api: SupportClient, val actor: String, val installation: String, val push: Boolean)
}

class DemoMessaging : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        val session = DemoSession(this).load()?.takeIf { it.push } ?: return
        runCatching { session.api.registerDevice(session.installation, PushPlatform.FCM, token) }
            .onFailure { Log.w("7link-IM", "Push token refresh failed") }
    }

    override fun onMessageReceived(message: RemoteMessage) = showSupportNotification(this, message.data)
}

internal fun showSupportNotification(context: Context, data: Map<String, String>) {
    with(context) {
        val session = DemoSession(this).load()?.takeIf { it.push } ?: return
        val conversation = data["conversation_id"]?.takeIf { it.isNotBlank() } ?: return
        val manager = getSystemService(NotificationManager::class.java)
        if (!manager.areNotificationsEnabled()) return
        val call = data["event"] == "incoming_call"
        val callId = data["call_id"].orEmpty()
        val timeout = if (call) {
            if (callId.isBlank()) return
            val expires = runCatching { Instant.parse(data["expires_at"]) }.getOrNull() ?: return
            val remaining = expires.toEpochMilli() - System.currentTimeMillis()
            if (remaining <= 0) return
            remaining
        } else 0L
        val channel = if (call) "support-calls" else "support-messages"
        val title = getString(if (call) R.string.im_incoming_call else R.string.im_new_message)
        manager.createNotificationChannel(NotificationChannel(channel,
            getString(if (call) R.string.im_call_channel else R.string.im_message_channel),
            if (call) NotificationManager.IMPORTANCE_HIGH else NotificationManager.IMPORTANCE_DEFAULT))
        val destination = Intent(this, MainActivity::class.java)
            .setData(Uri.Builder().scheme("sevenlink").authority("support").appendPath(session.installation)
                .appendPath(conversation).appendPath(callId).build())
            .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val open = PendingIntent.getActivity(this, 0, destination,
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val notice = Notification.Builder(this, channel)
            .setSmallIcon(if (call) android.R.drawable.ic_menu_call else android.R.drawable.ic_dialog_email)
            .setContentTitle(title).setContentIntent(open).setAutoCancel(true)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setCategory(if (call) Notification.CATEGORY_CALL else Notification.CATEGORY_MESSAGE)
            .setTimeoutAfter(timeout).build()
        manager.notify(if (call) callId else conversation, if (call) 1 else 2, notice)
    }
}
