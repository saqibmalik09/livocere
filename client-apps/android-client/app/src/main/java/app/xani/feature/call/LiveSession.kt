package app.xani.feature.call

import android.content.Context
import android.os.SystemClock
import android.view.View
import androidx.compose.runtime.Immutable
import app.xani.core.isolate.runFeature
import app.xani.core.net.CallEvent
import app.xani.core.net.LiveChatData
import app.xani.core.net.LiveFeed
import app.xani.core.net.LivePersonData
import app.xani.core.net.LiveRoomData
import app.xani.core.net.LiveSummaryData
import app.xani.core.net.RoomJoinData
import app.xani.core.net.Xani
import app.xani.feature.call.rtc.RtcEngineFactory
import app.xani.feature.profile.ProfileStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.UUID

enum class LiveRole { Host, Guest, Viewer }

enum class LivePhase { Connecting, Live, Reconnecting, Ending, Ended }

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
    val peakViewers: Long = 0,
    val muted: Boolean = false,
    val cameraOff: Boolean = false,
    /**
     * host_ended · host_lost · lost · max_length · live_ended · live_unavailable ·
     * password_required · wrong_password · failed
     */
    val endReason: String = "",
    /** The server's sentence for a refused start/join (copy, not a code); empty otherwise. */
    val error: String = "",
    /** Server-side seconds live at the last sync, and the monotonic clock then. */
    val syncDurationSeconds: Long = 0L,
    val syncAtMs: Long = 0L,
    /** The host's end card, from the server; null until End is acknowledged. */
    val summary: LiveSummaryData? = null,
    /** Bumped when the media session behind the renderers is replaced; a remember key. */
    val mediaRev: Int = 0,
    /**
     * Host missed a heartbeat: their picture is frozen. Distinct from this
     * device's own Reconnecting — the viewer is fine, the host is not.
     */
    val hostAway: Boolean = false,
    /** Bounded room chat; newest last. Never grows past [ChatCap]. */
    val chat: List<LiveChatData> = emptyList(),
) {
    val over: Boolean get() = phase == LivePhase.Ended || phase == LivePhase.Ending

    /** The door needs (a different) password; the viewer should be asked again, not told "ended". */
    val needsPassword: Boolean
        get() = phase == LivePhase.Ended && (endReason == "password_required" || endReason == "wrong_password")

    /**
     * Seconds live by the server's clock, advanced locally between syncs. A
     * phone whose clock drifts, sleeps or reboots mid-broadcast still shows
     * the same number the summary will.
     */
    fun elapsedSeconds(nowMs: Long = SystemClock.elapsedRealtime()): Long {
        if (syncAtMs == 0L) return 0L
        return syncDurationSeconds + ((nowMs - syncAtMs) / 1000L).coerceAtLeast(0L)
    }

    companion object {
        const val ChatCap = 40
    }
}

/**
 * One live room at a time on this device: hosting, sitting as a guest, or
 * watching. The host and the first N viewers ride the SFU; the crowd rides
 * LL-HLS from the CDN, which is how a million people watch without a million
 * media sessions.
 *
 * Liveness is a heartbeat, not a socket: every [heartbeatSeconds] the device
 * tells the server it is still here and gets the room's clock and audience
 * back. A dropped link puts the session in Reconnecting and rejoins with the
 * same seat for up to the server's grace window; only the server ends a room,
 * and it tells everyone with `live_ended`.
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
    private var heartbeat: Job? = null
    private var rejoin: Job? = null
    private var session = 0

    // The seat we hold, so a rejoin never needs another round-trip to the API.
    private var seat: RoomJoinData? = null
    private var publish = false
    private var video = false
    private var heartbeatSeconds = 20
    private var graceSeconds = 150
    private var lostAtMs = 0L

    fun attach(context: Context) {
        if (attached) return
        attached = true
        app = context.applicationContext
        scope.launch { LiveFeed.call.collect { runFeature(Unit) { onEvent(it) } } }
    }

    /**
     * Start broadcasting. A room the host never ended (crash, battery) is
     * closed by the server on this call, so "already live" cannot block a
     * host from going live again.
     */
    fun goLive(
        video: Boolean,
        title: String,
        tint: String = "",
        coverUrl: String = "",
        audience: String = "public",
        password: String = "",
    ) {
        if (_state.value != null && _state.value?.over != true) return
        val mine = ++session
        val kind = if (video) "video" else "audio"
        _state.value = LiveUi(0L, LiveRole.Host, LivePhase.Connecting, LiveRoomData(0, 0, kind, title, 0, true), "sfu")
        hold = scope.launch { LiveFeed.hold() }
        warmEngine()
        scope.launch {
            val r = Xani.calls.liveStart(kind, title, tint, coverUrl = coverUrl, audience = audience, password = password)
            val data = r.value
            if (mine != session) {
                // The host left before the server answered: the room it just
                // opened has nobody behind it, so close it now, not at grace end.
                if (r.ok && data != null) Xani.calls.liveEnd(data.room.id, "host_ended")
                return@launch
            }
            if (!r.ok || data == null) {
                fail(r.code.ifBlank { "failed" }, r.message); return@launch
            }
            heartbeatSeconds = data.heartbeatSeconds.coerceIn(5, 60)
            graceSeconds = data.reconnectGraceSeconds.coerceIn(30, 600)
            update { it.copy(roomId = data.room.id, room = data.room, hlsUrl = data.hlsUrl).synced(data.room) }
            join(data.sfu, publish = true, video = video)
            startHeartbeat(mine, "sfu")
        }
    }

    /** Watch. The server picks SFU or HLS; the UI renders whichever it got. */
    fun watch(roomId: Long, password: String = "") {
        if (_state.value?.roomId == roomId && _state.value?.over != true) return
        leave()
        val mine = ++session
        _state.value = LiveUi(roomId, LiveRole.Viewer, LivePhase.Connecting, LiveRoomData(roomId, 0, "video", "", 0, true), "hls")
        hold = scope.launch { LiveFeed.hold() }
        warmEngine()
        scope.launch {
            val r = Xani.calls.liveJoin(roomId, password)
            if (mine != session) return@launch
            val data = r.value
            if (!r.ok || data == null) {
                fail(if (r.statusCode == 410 || r.code == "not_found") "live_ended" else r.code.ifBlank { "failed" }, r.message)
                return@launch
            }
            heartbeatSeconds = data.heartbeatSeconds.coerceIn(5, 60)
            graceSeconds = data.reconnectGraceSeconds.coerceIn(30, 600)
            update { it.copy(room = data.room, transport = data.mode, hlsUrl = data.hlsUrl).synced(data.room) }
            val sfu = data.sfu
            if (data.mode == "sfu" && sfu != null) {
                join(sfu, publish = false, video = true)
            } else {
                // HLS: the player view owns playback; the session is live once the URL is known.
                if (data.hlsUrl.isBlank()) fail("live_unavailable") else update { it.copy(phase = LivePhase.Live) }
            }
            startHeartbeat(mine, data.mode)
        }
    }

    /**
     * Host ends for everyone. Media stops now; the state stays until the
     * server's summary lands so the end card shows the server's clock.
     */
    fun endLive(reason: String = "host_ended") {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.over) return
        stopMedia()
        update { it.copy(phase = LivePhase.Ending, endReason = reason) }
        if (ui.roomId == 0L) {
            // Start still in flight: bumping the session makes its reply close
            // the room instead of joining it (see goLive).
            teardown()
            update { it.copy(phase = LivePhase.Ended) }
            return
        }
        val mine = session
        scope.launch {
            var r = Xani.calls.liveEnd(ui.roomId, reason)
            if (!r.ok && r.isTransport) {
                delay(600)
                r = Xani.calls.liveEnd(ui.roomId, reason)
            }
            if (mine != session) return@launch
            val sum = r.value?.takeIf { r.ok }
            update {
                it.copy(
                    phase = LivePhase.Ended,
                    // Offline at the very end: the card still shows what we know; the
                    // server's sweeper closes the room and records the same duration.
                    summary = sum ?: LiveSummaryData(
                        roomId = it.roomId,
                        durationSeconds = it.elapsedSeconds().toInt(),
                        peakViewers = it.peakViewers.toInt(),
                        totalJoins = 0,
                        uniqueViewers = 0,
                        reason = reason,
                    ),
                )
            }
        }
    }

    /**
     * Leave the surface. A host who has not ended yet ends (a screen going
     * away must never leave a ghost room); a viewer releases the seat; a
     * session already over is simply dismissed.
     */
    fun leave() {
        val ui = _state.value ?: return
        if (ui.over) { dismiss(); return }
        if (ui.role == LiveRole.Host) { endLive(); return }
        val mine = session
        teardown()
        _state.value = null
        if (ui.roomId == 0L) return
        scope.launch {
            Xani.calls.liveLeave(ui.roomId, ui.transport)
            if (mine != session) return@launch
        }
    }

    /** Drop a finished session (after the end card / host-ended dialog was acknowledged). */
    fun dismiss() {
        teardown()
        _state.value = null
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

    /**
     * Send a chat line. Optimistic: the bubble appears now and settles when
     * the server echoes the same [clientId]. Empty / over-cap text is ignored.
     */
    fun sendChat(text: String) {
        val ui = _state.value ?: return
        if (ui.over || ui.roomId == 0L) return
        val body = text.trim().take(200)
        if (body.isEmpty()) return
        val clientId = UUID.randomUUID().toString()
        val me = ProfileStore.state.value
        val optimistic = LiveChatData(
            id = 0L,
            roomId = ui.roomId,
            clientId = clientId,
            user = LivePersonData(
                id = ProfileStore.currentUserId,
                username = me.username,
                fullName = me.displayName,
                avatarUrl = me.avatarUrl,
                role = when (ui.role) {
                    LiveRole.Host -> "host"
                    LiveRole.Guest -> "guest"
                    LiveRole.Viewer -> "viewer"
                },
            ),
            text = body,
            atMs = System.currentTimeMillis(),
        )
        update { it.copy(chat = (it.chat + optimistic).takeLast(LiveUi.ChatCap)) }
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            val r = Xani.calls.liveChat(roomId, body, clientId)
            if (mine != session) return@launch
            val line = r.value
            if (r.ok && line != null) {
                update { it.copy(chat = it.chat.settle(line)) }
            } else if (!r.ok) {
                // Drop the optimistic bubble so a refused send does not linger.
                update { it.copy(chat = it.chat.filterNot { m -> m.clientId == clientId && m.id == 0L }) }
            }
        }
    }

    fun localView(context: Context): View? = runFeature(null) { room?.localView(context) }

    /** Host's stream for SFU viewers/guests; null on the HLS path. */
    fun hostView(context: Context): View? = runFeature(null) {
        val hostId = _state.value?.room?.hostId ?: return@runFeature null
        if (hostId == 0L) return@runFeature null
        room?.remoteView(context, hostId)
    }

    // ─── internals ───────────────────────────────────────────────────────────

    private fun onEvent(e: CallEvent) {
        val ui = _state.value ?: return
        when (e) {
            is CallEvent.LiveViewers -> if (e.roomId == ui.roomId) update {
                it.copy(viewers = e.viewers, peakViewers = maxOf(it.peakViewers, e.viewers))
            }
            is CallEvent.LiveHost -> if (e.roomId == ui.roomId && ui.role != LiveRole.Host) {
                update { it.copy(hostAway = e.away, room = it.room.copy(hostAway = e.away)) }
            }
            is CallEvent.LiveChat -> if (e.message.roomId == ui.roomId) {
                update { it.copy(chat = it.chat.settle(e.message)) }
            }
            is CallEvent.LiveEnded -> if (e.roomId == ui.roomId && ui.phase != LivePhase.Ended) {
                stopMedia()
                update {
                    it.copy(
                        phase = LivePhase.Ended,
                        endReason = e.reason.ifBlank { "host_ended" },
                        summary = e.summary ?: it.summary,
                        hostAway = false,
                    )
                }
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

    /**
     * Build the media engine (factory + GPU context, ~150 ms) off Main while
     * the start/join request is in flight, so join() finds it ready and the
     * frame that shows the room never waits on it.
     */
    private fun warmEngine() {
        if (engine != null || !RtcEngineFactory.AVAILABLE) return
        scope.launch {
            val e = withContext(Dispatchers.Default) { RtcEngineFactory.create(app) } ?: return@launch
            if (engine == null) engine = e else runFeature(Unit) { e.release() }
        }
    }

    private fun join(sfu: RoomJoinData, publish: Boolean, video: Boolean) {
        val eng = engine ?: RtcEngineFactory.create(app)?.also { engine = it }
        if (eng == null) { fail("live_unavailable"); return }
        seat = sfu
        this.publish = publish
        this.video = video
        val mine = session
        room = runFeature(null) {
            eng.joinRoom(sfu.url, sfu.token, video, publish, object : RtcRoom.Listener {
                // Qualified on purpose: an unqualified `onLink` here is this listener's
                // own override, and post{} would recurse on Main until the ANR dialog.
                override fun onLink(link: RtcLink): Unit = post(mine) { this@LiveSession.onLink(link) }
                override fun onParticipants(userIds: List<Long>) = Unit
                override fun onRemoteVideo(userId: Long, present: Boolean): Unit = post(mine) {
                    if (userId == _state.value?.room?.hostId) update { it.copy(mediaRev = it.mediaRev + 1) }
                }
            })
        }
        if (room == null) { fail("failed"); return }
        update { it.copy(mediaRev = it.mediaRev + 1) }
    }

    private fun onLink(link: RtcLink) {
        val ui = _state.value ?: return
        if (ui.over) return
        when (link) {
            RtcLink.Connected -> {
                lostAtMs = 0L
                rejoin?.cancel(); rejoin = null
                update { it.copy(phase = LivePhase.Live) }
            }
            RtcLink.Disconnected, RtcLink.Failed -> {
                // The room client resumes on its own; we only show it and start the clock.
                if (lostAtMs == 0L) lostAtMs = SystemClock.elapsedRealtime()
                update { it.copy(phase = LivePhase.Reconnecting) }
            }
            RtcLink.Closed -> {
                // The client gave up: rebuild the session on the same seat, backing off,
                // until the server's grace window closes. Weak Wi-Fi is not an ending.
                if (lostAtMs == 0L) lostAtMs = SystemClock.elapsedRealtime()
                update { it.copy(phase = LivePhase.Reconnecting) }
                scheduleRejoin()
            }
            RtcLink.New, RtcLink.Connecting -> Unit
        }
    }

    private fun scheduleRejoin() {
        if (rejoin?.isActive == true) return
        val mine = session
        rejoin = scope.launch {
            var wait = 1_000L
            while (mine == session) {
                val ui = _state.value ?: return@launch
                if (ui.over) return@launch
                val down = SystemClock.elapsedRealtime() - lostAtMs
                if (down > graceSeconds * 1000L) {
                    if (ui.role == LiveRole.Host) endLive("lost") else {
                        stopMedia()
                        update { it.copy(phase = LivePhase.Ended, endReason = "lost") }
                    }
                    return@launch
                }
                delay(wait)
                if (mine != session) return@launch
                val s = seat ?: return@launch
                room?.let { runFeature(Unit) { it.close() } }
                room = null
                join(s, publish, video)
                // join() fires Connected (which cancels us) or Closed (which lets the loop continue).
                wait = (wait * 2).coerceAtMost(10_000L)
                delay(8_000L) // give the attempt time to settle before another
            }
        }
    }

    /**
     * Presence + clock sync. A missed beat is the network, not the end; the
     * server's grace decides that and says so with `live=false`.
     */
    private fun startHeartbeat(mine: Int, mode: String) {
        heartbeat?.cancel()
        heartbeat = scope.launch {
            while (mine == session) {
                delay(heartbeatSeconds * 1000L)
                val ui = _state.value ?: return@launch
                if (mine != session || ui.over || ui.roomId == 0L) return@launch
                val r = Xani.calls.liveHeartbeat(ui.roomId, if (ui.role == LiveRole.Viewer) mode else "sfu")
                if (mine != session) return@launch
                val data = r.value
                when {
                    r.ok && data != null && !data.live -> {
                        stopMedia()
                        // Prefer the server's summary when the stream carries one;
                        // otherwise keep the clock we already synced so the end card
                        // still shows how long the live ran.
                        update {
                            it.copy(
                                phase = LivePhase.Ended,
                                endReason = if (it.role == LiveRole.Host) "lost" else "host_ended",
                                summary = it.summary ?: LiveSummaryData(
                                    roomId = it.roomId,
                                    durationSeconds = it.elapsedSeconds().toInt(),
                                    peakViewers = it.peakViewers.toInt(),
                                    totalJoins = 0,
                                    uniqueViewers = 0,
                                    reason = if (it.role == LiveRole.Host) "lost" else "host_ended",
                                ),
                                hostAway = false,
                            )
                        }
                        return@launch
                    }
                    r.ok && data != null -> update { it.synced(data.room) }
                    r.statusCode == 404 || r.statusCode == 410 -> {
                        stopMedia()
                        update {
                            it.copy(
                                phase = LivePhase.Ended,
                                endReason = "host_ended",
                                summary = it.summary ?: LiveSummaryData(
                                    roomId = it.roomId,
                                    durationSeconds = it.elapsedSeconds().toInt(),
                                    peakViewers = it.peakViewers.toInt(),
                                    totalJoins = 0,
                                    uniqueViewers = 0,
                                    reason = "host_ended",
                                ),
                                hostAway = false,
                            )
                        }
                        return@launch
                    }
                    else -> Unit // transport blip: keep the media session, try again next beat
                }
            }
        }
    }

    private fun LiveUi.synced(room: LiveRoomData): LiveUi = copy(
        room = if (room.id != 0L) room else this.room,
        viewers = room.viewers,
        peakViewers = maxOf(peakViewers, room.viewers, room.peakViewers),
        syncDurationSeconds = room.durationSeconds,
        syncAtMs = SystemClock.elapsedRealtime(),
        // Heartbeat carries host_away so a mid-gap join learns the same truth.
        hostAway = if (role == LiveRole.Host) false else room.hostAway,
    )

    private fun fail(reason: String, message: String = "") {
        teardown()
        update { it.copy(phase = LivePhase.Ended, endReason = reason, error = message, hostAway = false) }
    }

    /** Media and timers stop; the state stays so the surface can show why. */
    private fun stopMedia() {
        heartbeat?.cancel(); heartbeat = null
        rejoin?.cancel(); rejoin = null
        room?.let { runFeature(Unit) { it.close() } }
        room = null
        seat = null
        lostAtMs = 0L
    }

    private fun teardown() {
        session++
        stopMedia()
        hold?.cancel(); hold = null
    }

    private inline fun update(f: (LiveUi) -> LiveUi) {
        _state.value = _state.value?.let(f)
    }

    private fun post(mine: Int, f: () -> Unit) {
        scope.launch { if (mine == session) runFeature(Unit, f) }
    }
}

/** Replace an optimistic bubble (same clientId, id=0) or append; never grow past the cap. */
private fun List<LiveChatData>.settle(line: LiveChatData): List<LiveChatData> {
    val i = indexOfFirst { it.clientId.isNotEmpty() && it.clientId == line.clientId }
    val next = if (i >= 0) toMutableList().also { it[i] = line } else {
        if (any { it.id != 0L && it.id == line.id }) this else this + line
    }
    return next.takeLast(LiveUi.ChatCap)
}
