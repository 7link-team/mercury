package im.sevenlink.sdk

import io.github.centrifugal.centrifuge.Client
import io.github.centrifugal.centrifuge.ConnectedEvent
import io.github.centrifugal.centrifuge.ConnectingEvent
import io.github.centrifugal.centrifuge.ConnectionTokenEvent
import io.github.centrifugal.centrifuge.ConnectionTokenGetter
import io.github.centrifugal.centrifuge.DisconnectedEvent
import io.github.centrifugal.centrifuge.EventListener
import io.github.centrifugal.centrifuge.Options
import io.github.centrifugal.centrifuge.ServerPublicationEvent
import io.github.centrifugal.centrifuge.TokenCallback
import org.json.JSONObject
import java.util.concurrent.atomic.AtomicBoolean

enum class RealtimeState { CONNECTING, CONNECTED, DISCONNECTED }

/** Callbacks run on the Centrifuge client thread. Fetch history upon every sync signal. */
internal fun connectRealtime(
    endpoint: String, token: String, onSync: () -> Unit, onState: (RealtimeState) -> Unit,
): AutoCloseable {
    val closed = AtomicBoolean()
    val options = Options().apply {
        setToken(token)
        tokenGetter = object : ConnectionTokenGetter() {
            override fun getConnectionToken(event: ConnectionTokenEvent, callback: TokenCallback) {
                callback.Done(null, token)
            }
        }
    }
    val client = Client(endpoint, options, object : EventListener() {
        override fun onConnecting(client: Client, event: ConnectingEvent) {
            if (!closed.get()) onState(RealtimeState.CONNECTING)
        }

        override fun onConnected(client: Client, event: ConnectedEvent) {
            if (!closed.get()) {
                onState(RealtimeState.CONNECTED)
                onSync()
            }
        }

        override fun onDisconnected(client: Client, event: DisconnectedEvent) {
            if (!closed.get()) onState(RealtimeState.DISCONNECTED)
        }

        override fun onPublication(client: Client, event: ServerPublicationEvent) {
            if (closed.get()) return
            val type = runCatching { JSONObject(event.data.toString(Charsets.UTF_8)).optString("type") }.getOrNull()
            if (type == "sync") onSync()
        }
    })
    client.connect()
    return AutoCloseable {
        if (closed.compareAndSet(false, true)) {
            try {
                client.close(0)
            } catch (_: InterruptedException) {
                Thread.currentThread().interrupt()
            }
        }
    }
}
