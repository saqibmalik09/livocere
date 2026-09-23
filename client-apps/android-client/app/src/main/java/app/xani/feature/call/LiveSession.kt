package app.xani.feature.call

import android.content.Context
import android.view.View
import androidx.compose.runtime.Immutable
import app.xani.core.isolate.runFeature
import app.xani.core.net.CallEvent
import app.xani.core.net.LiveFeed
import app.xani.core.net.LiveRoomData
import app.xani.core.net.RoomJoinData
import app.xani.core.net.Xani
import app.xani.feature.call.rtc.RtcEngineFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch

enum class LiveRole { Host, Guest, Viewer }

enum class LivePhase { Connecting, Live, Reconnecting, Ended }

@Immutable
data class LiveUi(
    val roomId: Long,
    val role: LiveRole,
    val phase: LivePhase,
    val room: LiveRoomData,
    /** sfu | hls — how this device receives (viewers) or sends (host/guest). */
    val transport: String,
    /** CDN playlist for HLS viewers; empty on the SFU path. */
    val hlsUrl: String = "",
    val viewers: Long = 0,
    val muted: Boolean = false,
    val cameraOff: Boolean = false,
    val endReason: String = "",
    val error: String = "",
)

/**
 * One live room at a time on this device: hosting, sitting as a guest, or
 * watching. The host and the first N viewers ride the SFU; the crowd rides
 * LL-HLS from the CDN, which is how a million people watch without a million
 * media sessions. Viewer counts and guest invites arrive on the user stream.
 */
object LiveSession {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val _state = MutableStateFlow<LiveUi?>(null)
    val state: StateFlow<LiveUi?> = _state

    private lateinit var app: Context
    private var attached = false
    private var engine: RtcEngine? = null
    private var room: RtcRoom? = null
    private var hold: Job? = null
    private var session = 0

    fun attach(context: Context) {
        if (attached) return
        attached = true
        app = context.applicationContext
        scope.launch { LiveFeed.call.collect { runFeature(Unit) { onEvent(it) } } }
    }

    /** Start broadcasting. Fails closed with an explicit error instead of a dead camera. */
    fun goLive(video: Boolean, title: String) {
        if (_state.value != null && _state.value?.phase != LivePhase.Ended) return
        val mine = ++session
        _state.value = LiveUi(0L, LiveRole.Host, LivePhase.Connecting, LiveRoomData(0, 0, if (video) "video" else "audio", title, 0, true), "sfu")
        hold = scope.launch { LiveFeed.hold() }
        scope.launch {
            val r = Xani.calls.liveStart(if (video) "video" else "audio", title)
            if (mine != session) return@launch
            val data = r.value
            if (!r.ok || data == null) {
                // Already live elsewhere: the server names the room so the host can resume it.
                fail(if (r.code == "already_live") "already_live" else r.code.ifBlank { "failed" }); return@launch
            }
            update { it.copy(roomId = data.room.id, room = data.room, hlsUrl = data.hlsUrl) }
            join(data.sfu, publish = true, video = video)
        }
    }

    /** Watch. The server picks SFU or HLS; the UI renders whichever it got. */
    fun watch(roomId: Long) {
        if (_state.value?.roomId == roomId && _state.value?.phase != LivePhase.Ended) return
        leave()
        val mine = ++session
        _state.value = LiveUi(roomId, LiveRole.Viewer, LivePhase.Connecting, LiveRoomData(roomId, 0, "video", "", 0, true), "hls")
        hold = scope.launch { LiveFeed.hold() }
        scope.launch {
            val r = Xani.calls.liveJoin(roomId)
            if (mine != session) return@launch
            val data = r.value
            if (!r.ok || data == null) {
                fail(if (r.statusCode == 410) "live_ended" else r.code.ifBlank { "failed" }); return@launch
            }
            update { it.copy(room = data.room, viewers = data.room.viewers, transport = data.mode, hlsUrl = data.hlsUrl) }
            val sfu = data.sfu
            if (data.mode == "sfu" && sfu != null) {
                join(sfu, publish = false, video = true)
            } else {
                // HLS: the player view owns playback; the session is live once the URL is known.
                update { it.copy(phase = if (data.hlsUrl.isBlank()) LivePhase.Ended else LivePhase.Live, endReason = if (data.hlsUrl.isBlank()) "live_unavailable" else "") }
            }
        }
    }

    /** Host ends for everyone; guest/viewer just leaves. */
    fun leave() {
        val ui = _state.value ?: return
        val mine = session
        teardown()
        _state.value = null
        if (ui.roomId == 0L) return
        scope.launch {
            when (ui.role) {
                LiveRole.Host -> Xani.calls.liveEnd(ui.roomId)
                else -> Xani.calls.liveLeave(ui.roomId, ui.transport)
            }
            if (mine != session) return@launch
        }
    }

    fun toggleMute() {
        val ui = _state.value ?: return
        if (ui.role == LiveRole.Viewer) return
        update { it.copy(muted = !ui.muted) }
        room?.setMuted(!ui.muted)
    }

    fun toggleCamera() {
        val ui = _state.value ?: return
        if (ui.role == LiveRole.Viewer) return
        update { it.copy(cameraOff = !ui.cameraOff) }
        room?.setVideoEnabled(ui.cameraOff)
    }

    fun switchCamera() = room?.switchCamera() ?: Unit

    /** Host invites a viewer up as a guest (they get `live_guest` with an SFU seat). */
    fun inviteGuest(userId: Long) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L) return
        scope.launch { Xani.calls.liveGuest(ui.roomId, userId) }
    }

    fun localView(context: Context): View? = runFeature(null) { room?.localView(context) }

    /** Host's stream for SFU viewers/guests; null on the HLS path. */
    fun hostView(context: Context): View? = runFeature(null) {
        val hostId = _state.value?.room?.hostId ?: return@runFeature null
        room?.remoteView(context, hostId)
    }

    // ─── internals ───────────────────────────────────────────────────────────

    private fun onEvent(e: CallEvent) {
        val ui = _state.value ?: return
        when (e) {
            is CallEvent.LiveViewers -> if (e.roomId == ui.roomId) update { it.copy(viewers = e.viewers) }
            is CallEvent.LiveEnded -> if (e.roomId == ui.roomId) {
                teardown()
                update { it.copy(phase = LivePhase.Ended, endReason = e.reason.ifBlank { "ended" }) }
            }
            is CallEvent.LiveGuest -> if (e.roomId == ui.roomId && ui.role == LiveRole.Viewer) {
                // Promoted: swap the viewer seat for a publishing one.
                room?.let { runFeature(Unit) { it.close() } }
                room = null
                update { it.copy(role = LiveRole.Guest, transport = "sfu", phase = LivePhase.Connecting) }
                join(e.sfu, publish = true, video = ui.room.kind == "video")
            }
            else -> Unit
        }
    }

    private fun join(sfu: RoomJoinData, publish: Boolean, video: Boolean) {
        val eng = engine ?: RtcEngineFactory.create(app)?.also { engine = it }
        if (eng == null) { fail("live_unavailable"); return }
        val mine = session
        room = runFeature(null) {
            eng.joinRoom(sfu.url, sfu.token, video, publish, object : RtcRoom.Listener {
                override fun onLink(link: RtcLink): Unit = post(mine) {
                    when (link) {
                        RtcLink.Connected -> update { it.copy(phase = LivePhase.Live) }
                        RtcLink.Disconnected, RtcLink.Failed -> update { it.copy(phase = LivePhase.Reconnecting) }
                        RtcLink.Closed -> if (_state.value?.phase != LivePhase.Ended) {
                            update { it.copy(phase = LivePhase.Ended, endReason = "lost") }
                        }
                        RtcLink.New, RtcLink.Connecting -> Unit
                    }
                }
                override fun onParticipants(userIds: List<Long>) = Unit
                override fun onRemoteVideo(userId: Long, present: Boolean) = Unit
            })
        }
        if (room == null) fail("failed")
    }

    private fun fail(reason: String) {
        teardown()
        update { it.copy(phase = LivePhase.Ended, endReason = reason, error = reason) }
    }

    private fun teardown() {
        session++
        hold?.cancel(); hold = null
        room?.let { runFeature(Unit) { it.close() } }
        room = null
    }

    private inline fun update(f: (LiveUi) -> LiveUi) {
        _state.value = _state.value?.let(f)
    }

    private fun post(mine: Int, f: () -> Unit) {
        scope.launch { if (mine == session) runFeature(Unit, f) }
    }
}
