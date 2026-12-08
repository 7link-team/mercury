package im.sevenlink.demo

import android.content.Context
import android.os.Handler
import android.os.Looper
import im.sevenlink.sdk.CallCredentials
import io.agora.rtc2.ChannelMediaOptions
import io.agora.rtc2.Constants
import io.agora.rtc2.IRtcEngineEventHandler
import io.agora.rtc2.RtcEngine

internal class CallAudio(
    private val context: Context,
    private val state: (String) -> Unit,
    private val renew: () -> Unit,
) : AutoCloseable {
    private val handler = Handler(Looper.getMainLooper())
    private var engine: RtcEngine? = null
    private var generation = 0
    var muted = false
        private set
    val joined: Boolean get() = engine != null

    fun join(credentials: CallCredentials) {
        check(engine == null)
        require(credentials.provider == "agora") { "Audio provider unavailable" }
        val appId = requireNotNull(credentials.appId) { "Missing Agora App ID" }
        val current = ++generation
        fun post(action: () -> Unit) {
            handler.post { if (current == generation) action() }
        }
        engine = RtcEngine.create(context.applicationContext, appId, object : IRtcEngineEventHandler() {
            override fun onJoinChannelSuccess(channel: String, uid: Int, elapsed: Int) {
                post { state("Audio connected") }
            }

            override fun onConnectionStateChanged(connection: Int, reason: Int) {
                post {
                    when (connection) {
                        Constants.CONNECTION_STATE_RECONNECTING -> state("Reconnecting audio")
                        Constants.CONNECTION_STATE_FAILED -> {
                            close()
                            state("Audio connection failed")
                        }
                    }
                }
            }

            override fun onError(err: Int) {
                post { state("Agora audio error ($err)") }
            }

            override fun onTokenPrivilegeWillExpire(token: String) { post(renew) }
            override fun onRequestToken() { post(renew) }
        })
        try {
            val sdk = requireNotNull(engine)
            checkResult(sdk.enableAudio())
            val options = ChannelMediaOptions().apply {
                channelProfile = Constants.CHANNEL_PROFILE_COMMUNICATION
                publishMicrophoneTrack = true
                autoSubscribeAudio = true
            }
            checkResult(sdk.joinChannelWithUserAccount(credentials.token, credentials.room, credentials.participant, options))
            state("Connecting audio")
        } catch (error: Exception) {
            close()
            throw error
        }
    }

    fun toggleMute() {
        val sdk = engine ?: return
        checkResult(sdk.muteLocalAudioStream(!muted))
        muted = !muted
    }

    fun renew(credentials: CallCredentials) {
        engine?.let { checkResult(it.renewToken(credentials.token)) }
    }

    override fun close() {
        generation++
        val sdk = engine ?: return
        engine = null
        muted = false
        try {
            sdk.leaveChannel()
        } finally {
            RtcEngine.destroy()
        }
    }

    private fun checkResult(result: Int) {
        check(result == 0) { "Agora audio error ($result)" }
    }
}
