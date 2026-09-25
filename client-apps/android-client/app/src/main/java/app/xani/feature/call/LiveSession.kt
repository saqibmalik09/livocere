package app.xani.feature.call

import android.content.Context
import android.os.SystemClock
import android.view.View
import androidx.compose.runtime.Immutable
import app.xani.core.isolate.runFeature
import app.xani.core.net.CallEvent
import app.xani.core.net.GiftData
import app.xani.core.net.LiveChatData
import app.xani.core.net.LiveFeed
import app.xani.core.net.LiveEnterEvent
import app.xani.core.net.LiveGiftEvent
import app.xani.core.net.id
import app.xani.core.net.long
import app.xani.core.net.obj
import app.xani.core.net.str
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import app.xani.core.net.LivePersonData
import app.xani.core.net.LiveRoomData
import app.xani.core.net.LiveSummaryData
import app.xani.core.net.RoomJoinData
import app.xani.core.net.StickerData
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
    /** Coins gifted into this room so far — the room's 💎 pill, the host's earnings. */
    val roomCoins: Long = 0L,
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

    /**
     * Gifts landing in the room this device is in — the sender's own optimistic
     * preview, the server's settled frame, and everyone else's. The overlay
     * collects this; nothing is stored, so a stadium room costs no memory here.
     * Bounded: a burst past 256 undrained frames sheds the oldest, and the
     * overlay's own queue coalesces combos before anything is drawn.
     */
    private val _gifts = MutableSharedFlow<LiveGiftEvent>(
        replay = 0,
        extraBufferCapacity = 256,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val gifts: SharedFlow<LiveGiftEvent> = _gifts

    /** A refused send, for the sheet to say why (insufficient_funds, …). */
    private val _giftErrors = MutableSharedFlow<GiftFailure>(
        replay = 0,
        extraBufferCapacity = 8,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val giftErrors: SharedFlow<GiftFailure> = _giftErrors

    /**
     * Someone with an entrance effect walking into this room. The overlay
     * plays each for a few seconds; a burst of arrivals sheds the oldest —
     * an entrance is a moment, not history.
     */
    private val _entrances = MutableSharedFlow<LiveEnterEvent>(
        replay = 0,
        extraBufferCapacity = 16,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val entrances: SharedFlow<LiveEnterEvent> = _entrances

    data class GiftFailure(val clientId: String, val code: String, val message: String)

    private lateinit var app: Context
    private var attached = false
    private var engine: RtcEngine? = null
    private var room: RtcRoom? = null
    private var hold: Job? = null
    private var roomStream: Job? = null
    private var heartbeat: Job? = null
    private var rejoin: Job? = null
    private var session = 0
    /** Room-stream gift ids already delivered; bounded so a long live never grows it. */
    private val seenGifts = LinkedHashSet<Long>()
    private var giftSeq = 0L

    /**
     * The room total is written to [state] at most every [COINS_TICK_MS]: a
     * lucky combo lands dozens of frames a second, and each write here
     * recomposes the whole broadcast screen. The overlay reads the frames
     * themselves; the pill reads this.
     */
    private val coinsSeen = java.util.concurrent.atomic.AtomicLong(0L)
    private var coinsFlush: Job? = null

    private fun noteRoomCoins(total: Long) {
        if (total <= 0L) return
        var cur = coinsSeen.get()
        while (total > cur) {
            if (coinsSeen.compareAndSet(cur, total)) break
            cur = coinsSeen.get()
        }
        if (coinsFlush?.isActive == true) return
        coinsFlush = scope.launch {
            delay(COINS_TICK_MS)
            val v = coinsSeen.get()
            update { if (v > it.roomCoins) it.copy(roomCoins = v) else it }
        }
    }

    private const val COINS_TICK_MS = 250L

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
            openRoomStream(mine, data.room.id)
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
            openRoomStream(mine, roomId)
        }
    }

    // ─── gifts ───────────────────────────────────────────────────────────────

    /**
     * Send [gift] to [receiverId] (0 = host). Optimistic: the sender's overlay
     * plays now under [clientId]; the server's frame settles it (same clientId)
     * and the balance in the reply is applied at once. A refused send emits on
     * [giftErrors] and the overlay is told to drop the preview.
     *
     * [combo] is the position in a lucky streak; the server records it and
     * everyone's banner counts up with it.
     */
    fun sendGift(gift: GiftData, receiverId: Long, combo: Int = 1, count: Int = 1): String? {
        val ui = _state.value ?: return null
        if (ui.over || ui.roomId == 0L) return null
        val to = if (receiverId > 0L) receiverId else ui.room.hostId
        val clientId = "g" + ProfileStore.currentUserId + "-" + System.currentTimeMillis() + "-" + (++giftSeq)
        val me = ProfileStore.state.value
        val price = gift.coinPrice * count
        // Local truth first: the coins pill drops now; the server's number
        // replaces it on reply (or the wallet frame, whichever is first).
        val optimistic = LiveGiftEvent(
            id = 0L,
            roomId = ui.roomId,
            clientId = clientId,
            gift = gift,
            sender = LivePersonData(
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
            receiver = LivePersonData(id = to, username = "", fullName = "", avatarUrl = "", role = if (to == ui.room.hostId) "host" else "viewer"),
            count = count,
            combo = combo,
            totalCoins = price,
            roomCoins = ui.roomCoins + price,
            atMs = System.currentTimeMillis(),
        )
        _gifts.tryEmit(optimistic)
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            var r = Xani.gifts.send(roomId, gift.id, to, clientId, count = count, combo = combo)
            if (!r.ok && r.isTransport) {
                // Same clientId: the server lands it once whichever attempt got through.
                delay(400)
                r = Xani.gifts.send(roomId, gift.id, to, clientId, count = count, combo = combo)
            }
            if (mine != session) return@launch
            val data = r.value
            if (r.ok && data != null) {
                ProfileStore.setBalance(data.balance)
                deliverGift(data.gift)
            } else if (!r.ok) {
                _giftErrors.tryEmit(GiftFailure(clientId, r.code, r.message))
            }
        }
        return clientId
    }

    /**
     * The room's own stream: gift frames for everyone inside, one publish per
     * gift however large the room. Held for as long as this device is in the
     * room; reconnects on its own and resyncs the room total on each connect.
     */
    private fun openRoomStream(mine: Int, roomId: Long) {
        roomStream?.cancel()
        seenGifts.clear()
        coinsFlush?.cancel(); coinsFlush = null
        coinsSeen.set(_state.value?.roomCoins ?: 0L)
        roomStream = scope.launch {
            Xani.gifts.stream(roomId) { name, frame ->
                if (mine != session) return@stream
                // Frames are `{kind, rev, data}` envelopes, the same shape as the
                // profile stream; the payload is under `data`.
                val data = frame.obj("data") ?: frame
                when (name) {
                    "live_gift" -> deliverGift(LiveGiftEvent.from(data))
                    "live_enter" -> {
                        val ev = LiveEnterEvent.from(data)
                        if (ev.roomId == (_state.value?.roomId ?: 0L) && ev.entranceUrl.isNotEmpty()) {
                            _entrances.tryEmit(ev)
                        }
                    }
                    "live_room" -> noteRoomCoins(data.long("gift_coins", -1L))
                    "live_ended" -> scope.launch {
                        runFeature(Unit) {
                            onEvent(
                                CallEvent.LiveEnded(
                                    data.id("room_id"),
                                    data.str("reason"),
                                    data.obj("summary")?.let(LiveSummaryData::from),
                                ),
                            )
                        }
                    }
                }
            }
        }
    }

    /** One settled gift frame from any path: dedupe by id, then fan out and count. */
    private fun deliverGift(ev: LiveGiftEvent) {
        val ui = _state.value ?: return
        if (ev.roomId != ui.roomId) return
        if (ev.id != 0L) {
            synchronized(seenGifts) {
                if (!seenGifts.add(ev.id)) return
                if (seenGifts.size > SEEN_CAP) {
                    val iter = seenGifts.iterator()
                    var n = SEEN_CAP / 4
                    while (n > 0 && iter.hasNext()) { iter.next(); iter.remove(); n-- }
                }
            }
        }
        _gifts.tryEmit(ev)
        noteRoomCoins(ev.roomCoins)
    }

    private const val SEEN_CAP = 2048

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
    fun sendChat(text: String) = sendLine(text, sticker = null, to = null)

    /**
     * Send a [sticker] from the tray as a chat line, optionally aimed at [to]
     * (a person in the room; the line reads "@name" with the sticker under
     * it). Optimistic like text: the picture shows now, settles on the echo.
     */
    fun sendSticker(sticker: StickerData, to: LivePersonData? = null) = sendLine("", sticker, to)

    private fun sendLine(text: String, sticker: StickerData?, to: LivePersonData?) {
        val ui = _state.value ?: return
        if (ui.over || ui.roomId == 0L) return
        val body = text.trim().take(200)
        if (body.isEmpty() && sticker == null) return
        val target = to?.takeIf { it.id != 0L && it.id != ProfileStore.currentUserId }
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
            sticker = sticker,
            to = target,
        )
        update { it.copy(chat = (it.chat + optimistic).takeLast(LiveUi.ChatCap)) }
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            val r = Xani.calls.liveChat(roomId, body, clientId, stickerId = sticker?.id ?: 0L, toUserId = target?.id ?: 0L)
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
                    // Any remote track change re-keys the renderers. The old
                    // host-only filter raced the join: the track event could
                    // land before the room told us who the host is, nothing
                    // bumped afterwards, and the viewer stared at black.
                    update { it.copy(mediaRev = it.mediaRev + 1) }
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
        roomCoins = maxOf(roomCoins, room.giftCoins),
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
        roomStream?.cancel(); roomStream = null
        coinsFlush?.cancel(); coinsFlush = null
        coinsSeen.set(0L)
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
