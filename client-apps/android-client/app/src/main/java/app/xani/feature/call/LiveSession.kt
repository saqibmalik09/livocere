package app.xani.feature.call

import android.content.Context
import android.net.Uri
import android.os.SystemClock
import android.view.View
import androidx.compose.runtime.Immutable
import app.xani.core.isolate.runFeature
import app.xani.core.net.AppForeground
import app.xani.core.net.AuthState
import app.xani.core.net.CallEvent
import app.xani.core.net.GiftData
import app.xani.core.net.LiveChatData
import app.xani.core.net.LiveFeed
import app.xani.core.net.LiveEnterEvent
import app.xani.core.net.LiveGameWinEvent
import app.xani.core.net.LiveGiftEvent
import app.xani.core.net.LiveBannedData
import app.xani.core.net.LiveModeratorData
import app.xani.core.net.MediaConfig
import app.xani.core.net.bool
import app.xani.core.net.id
import app.xani.core.net.int
import app.xani.core.net.long
import app.xani.core.net.obj
import app.xani.core.net.str
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import app.xani.core.net.LivePersonData
import app.xani.core.net.LiveRoomData
import app.xani.core.net.LiveSummaryData
import app.xani.core.net.LiveTimeView
import app.xani.core.net.PkData
import app.xani.core.net.PkInviteData
import app.xani.core.net.PkStartData
import app.xani.core.net.RoomJoinData
import app.xani.core.net.StageData
import app.xani.core.net.StageRequestData
import app.xani.core.net.StickerData
import app.xani.core.net.Xani
import app.xani.feature.call.rtc.RtcEngineFactory
import app.xani.feature.home.LiveJoinHistory
import app.xani.feature.profile.ProfileStore
import app.xani.feature.profile.wire
import app.xani.feature.social.FrameStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.yield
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
    /**
     * Local deafen only: this device silences every remote voice. Never sent
     * to the server — others still hear me and each other.
     */
    val deafened: Boolean = false,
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
    /**
     * The host repainted the room mid-broadcast (`live_style`). Until then
     * the host's own audio room keeps the setup wash it started on — the
     * default look never moves under them; a pick swaps it for the tinted
     * premium wash in [room].tint.
     */
    val styled: Boolean = false,
    /**
     * Who is audibly speaking right now (SFU-measured, local voice included).
     * The audio stage pulses waves around these seats. Bounded by the stage
     * size; replaced wholesale on every active-speakers event.
     */
    val speaking: Set<Long> = emptySet(),
    /** Bounded room chat; newest last. Never grows past [ChatCap]. */
    val chat: List<LiveChatData> = emptyList(),
    /** Coins gifted into this room so far (the senders' spend). */
    val roomCoins: Long = 0L,
    /**
     * Diamonds actually credited to receivers here after the gift split —
     * the room's 💎 pill and the host's earnings. Never [roomCoins]: a 70%
     * policy must show 70 for a 100-coin gift.
     */
    val roomDiamonds: Long = 0L,
    /** The stage: seats, policy, who is up. Replaced wholesale on every `live_stage`. */
    val stage: StageData = StageData.Empty,
    /** My seat when on stage (guest); 0 otherwise. */
    val seat: Int = 0,
    /** Viewer: my co-host request is with the host. */
    val requested: Boolean = false,
    /** Host: who is asking to co-host, oldest first. Bounded to [RequestCap]. */
    val requests: List<StageRequestData> = emptyList(),
    /** A sit / stand is in flight: the seat taps ignore a second finger. */
    val stageBusy: Boolean = false,
    /** Active PK battle; null when this room is not fighting. */
    val pk: PkData? = null,
    /** Incoming PK invite for me as a live host (null when none). */
    val pkInvite: PkInviteData? = null,
    /** Hearts tapped in this room so far, by everyone (server total). */
    val likes: Long = 0L,
    /** My chat is muted by a moderator until this moment (unix ms); 0 = free. */
    val mutedUntilMs: Long = 0L,
    /** The host's moderators in this room, by user id. */
    val mods: Set<Long> = emptySet(),
    /**
     * Host / co-host: the server's verified-time figure from the last ack,
     * and the monotonic instant it landed. Null for viewers and before the
     * first ack. The HUD shows [verifiedMs], never the wall clock.
     */
    val time: LiveTimeView? = null,
    val timeAtMs: Long = 0L,
    /** Host-only: a local MP3 mixed into the live audio. Empty title = none. */
    val musicTitle: String = "",
    val musicOn: Boolean = false,
    val musicPaused: Boolean = false,
    val musicLoop: Boolean = false,
    val musicGain: Float = 0.30f,
    /** Host: three-dot “don’t close my room”. Server-enforced against dashboard roles. */
    val keepOpen: Boolean = false,
    val keepOpenAllowed: Boolean = false,
) {
    /** Am I publishing (host or on stage)? */
    val onStage: Boolean get() = role != LiveRole.Viewer
    /** Can I mute / block / kick here — the host, or one of their moderators. */
    val canModerate: Boolean get() = role == LiveRole.Host || ProfileStore.currentUserId in mods
    val chatMuted: Boolean get() = mutedUntilMs > System.currentTimeMillis()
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

    /**
     * Verified milliseconds in this room — the ledger's figure. Between acks
     * it advances on the monotonic clock while the server is counting, and
     * stops by itself once the last ack is older than the allowance: that is
     * the exact moment the server stops crediting, so the host never watches
     * a number the record will not back. Before the first ack: 0.
     */
    fun verifiedMs(nowMs: Long = SystemClock.elapsedRealtime()): Long {
        val t = time ?: return 0L
        if (!t.counting) return t.verifiedMs
        val since = (nowMs - timeAtMs).coerceAtLeast(0L)
        return t.verifiedMs + minOf(since, t.allowanceSeconds * 1000L)
    }

    /** Is verified time moving right now (last ack fresh, server counting)? */
    fun timeCounting(nowMs: Long = SystemClock.elapsedRealtime()): Boolean {
        val t = time ?: return false
        return t.counting && nowMs - timeAtMs <= t.allowanceSeconds * 1000L
    }

    /** Silence inside this room the server did not count, so far. */
    val pausedMs: Long get() = time?.pausedMs ?: 0L

    companion object {
        const val ChatCap = 40
        const val RequestCap = 50
    }
}

/** A one-line notice for the room surface (declined, dropped, seat taken…). */
@Immutable
data class LiveNotice(val code: String, val message: String = "")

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
     *
     * A short replay buffer carries the race at the door: the enterer's own
     * frame (and the host's, on go-live) often lands on the per-user stream
     * BEFORE the live screen has composed its overlay. With replay, the
     * overlay collects it the moment it exists; it drops anything stale or
     * already played by [LiveEnterEvent.receivedAtMs] and a seen-set.
     */
    private val _entrances = MutableSharedFlow<LiveEnterEvent>(
        replay = 8,
        extraBufferCapacity = 16,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val entrances: SharedFlow<LiveEnterEvent> = _entrances

    /**
     * Someone, somewhere, won in a game: a short centered strip on every live
     * screen. Small replay for the compose race; stale frames are dropped by
     * [LiveGameWinEvent.receivedAtMs] in the overlay.
     */
    private val _gameWins = MutableSharedFlow<LiveGameWinEvent>(
        replay = 4,
        extraBufferCapacity = 16,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val gameWins: SharedFlow<LiveGameWinEvent> = _gameWins

    /** Stage notices for the surface to toast: declined, dropped, seat taken. */
    private val _notices = MutableSharedFlow<LiveNotice>(
        replay = 0,
        extraBufferCapacity = 8,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val notices: SharedFlow<LiveNotice> = _notices

    /** Hearts other people tapped: how many to float this frame. */
    private val _hearts = MutableSharedFlow<Int>(
        replay = 0,
        extraBufferCapacity = 32,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    val hearts: SharedFlow<Int> = _hearts

    data class GiftFailure(val clientId: String, val code: String, val message: String)

    private lateinit var app: Context
    private var attached = false
    private var engine: RtcEngine? = null
    private var room: RtcRoom? = null
    /** Second SFU seat: subscribe-only, the opponent's room during PK. */
    private var pkRoom: RtcRoom? = null
    /** A watch-seat request is out; the next frame must not ask again. */
    private var pkWatchPending = false
    /** Bumped when the watch seat is dropped, so a reply in flight is stale. */
    private var pkWatchGen = 0
    /**
     * Who is publishing video in each room, read on the UI thread where the
     * listeners write it. A renderer exists whether or not a track does, so
     * without this the PK's remote half is a black rectangle instead of the
     * opponent's HLS or their avatar.
     */
    private val mainVideo = HashSet<Long>()
    private val pkVideo = HashSet<Long>()
    /**
     * The host's last frame across a connection swap (viewer → co-host and
     * back). The swap closes one SFU room and opens another, and the new
     * room's renderer paints nothing until its first decoded frame — a
     * second or more on a slow link — during which the viewer saw the wash
     * and read it as the host's camera going off. The old renderer is taken
     * out of the closing room instead and stays on screen (see
     * [frozenHostView]) while the new one is built underneath it, live
     * already so it can decode; [RtcRoom.Listener.onRemoteFirstFrame] on the
     * new room is the real signal to let go, [FrozenHostMaxMs] the backstop
     * for a host whose camera really is off or a swap that never completes.
     */
    private var frozenHost: RtcRoom.FrozenView? = null
    private var frozenHostJob: Job? = null
    private var frozenAtMs = 0L
    /**
     * Whose voice the PK watch room is playing. The arena's HLS fallback asks
     * before unmuting: the CDN copy of the opponent runs seconds behind the
     * SFU audio, and both at once is the "voice is wrong in PK" report.
     */
    private val pkAudio = HashSet<Long>()
    /** Result card folded by hand: (fight id, round) that must stay closed. */
    private var pkDismissed: Pair<Long, Int>? = null
    /** Holds the arena open after the opponent left, then folds it away. */
    private var pkLeftHold: Job? = null
    private var hold: Job? = null
    private var roomStream: Job? = null
    private var heartbeat: Job? = null
    private var rejoin: Job? = null
    /** Ends the live if the SDK stays on Reconnecting without a Closed/Failed. */
    private var graceWatch: Job? = null
    private var session = 0

    /** Room whose own entry already played this session, so a recompose does not replay it. */
    private var ownEntranceRoom = 0L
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
    private val diamondsSeen = java.util.concurrent.atomic.AtomicLong(0L)
    private var coinsFlush: Job? = null

    init {
        // A viewer who backgrounds the app keeps their seat — chat, hearts and
        // the reconnect clock all survive a quick app switch — but the room
        // goes silent until they come back. Hosts and on-stage guests are a
        // call: their audio is kept alive on purpose by the foreground service,
        // so only off-stage playback is gated here. Double Mute (deafen) also
        // silences remote audio, and must win over a foreground return.
        scope.launch {
            AppForeground.visible.collect { applyPlaybackSilence() }
        }
    }

    /**
     * Silence remote playback on this device only. Combines Double Mute with
     * the viewer-background gate — never touches [RtcRoom.setMuted] / stage mute.
     */
    private fun applyPlaybackSilence() {
        val ui = _state.value ?: return
        val silence = ui.deafened || (!ui.onStage && !AppForeground.visible.value)
        room?.setPlaybackMuted(silence)
        pkRoom?.setPlaybackMuted(silence)
    }

    private fun noteRoomCoins(total: Long, diamonds: Long = -1L) {
        if (total <= 0L && diamonds <= 0L) return
        var cur = coinsSeen.get()
        while (total > cur) {
            if (coinsSeen.compareAndSet(cur, total)) break
            cur = coinsSeen.get()
        }
        var curD = diamondsSeen.get()
        while (diamonds > curD) {
            if (diamondsSeen.compareAndSet(curD, diamonds)) break
            curD = diamondsSeen.get()
        }
        if (coinsFlush?.isActive == true) return
        coinsFlush = scope.launch {
            delay(COINS_TICK_MS)
            val v = coinsSeen.get()
            val d = diamondsSeen.get()
            update {
                var ui = it
                if (v > ui.roomCoins) ui = ui.copy(roomCoins = v)
                if (d > ui.roomDiamonds) ui = ui.copy(roomDiamonds = d)
                ui
            }
        }
    }

    private const val COINS_TICK_MS = 250L

    // The seat we hold; rejoins remint from the server when possible so an
    // expired LiveKit JWT is not reused forever under "Reconnecting…".
    private var seat: RoomJoinData? = null
    /**
     * A co-host door minted under a newer camera rule, held until the camera
     * is actually turned on. Swapping connections the moment the host flips
     * the rule closed the whole room — on every co-host's screen the host's
     * video went dark behind a "connecting" flash, for a camera they may
     * never open. The swap happens at the co-host's own camera tap instead.
     */
    private var pendingDoor: RoomJoinData? = null
    /** Whether the token behind the current guest connection may publish the camera. */
    private var doorCam = false
    private var publish = false
    private var video = false
    private var heartbeatSeconds = 20
    private var graceSeconds = 150
    private var lostAtMs = 0L
    /** When I last sat down (monotonic), so a stale snapshot cannot unseat me. */
    private var satAtMs = 0L
    /** Who sat down — captured at goUp so a later store miss cannot unseat me. */
    private var satUserId = 0L
    /** I tapped leave: the snapshot that frees my seat must not read as a host drop. */
    private var leavingStage = false

    fun attach(context: Context) {
        if (attached) return
        attached = true
        app = context.applicationContext
        LiveJoinHistory.install(app)
        scope.launch { LiveFeed.call.collect { runFeature(Unit) { onEvent(it) } } }
        // Sticky host: a kill / swipe must not end the room. After sign-in,
        // resume the same client_id so heartbeats and media return; My /
        // Recent already show the entry from join history + sticky prefs.
        scope.launch {
            Xani.session.state.first { it is AuthState.SignedIn }
            val sticky = LiveHostService.peekSticky(app)
            if (sticky.present) resumeHost(sticky)
        }
    }

    /**
     * Start broadcasting. A sticky host session with the same [clientId]
     * resumes the open room; a different go-live closes any prior room the
     * server still holds for this host.
     */
    fun goLive(
        video: Boolean,
        title: String,
        tint: String = "",
        coverUrl: String = "",
        audience: String = "public",
        password: String = "",
        /** Audio: seats including the host (2..45). */
        seats: Int = 0,
        /** Video: viewers may ask to co-host. */
        requests: Boolean = true,
    ) {
        // A finished end card left on screen must not block the next go-live.
        if (_state.value?.over == true) dismiss()
        if (_state.value != null && _state.value?.over != true) return
        // Sticky resume from My / Recent / attach already rebuilt the host
        // session — Create's DisposableEffect still calls goLive; no-op.
        val sticky = if (attached) LiveHostService.peekSticky(app) else LiveHostService.StickyHost()
        if (sticky.present) {
            resumeHost(sticky)
            return
        }
        val mine = ++session
        val kind = if (video) "video" else "audio"
        _state.value = LiveUi(0L, LiveRole.Host, LivePhase.Connecting, LiveRoomData(0, 0, kind, title, 0, true), "sfu")
        hold = scope.launch { LiveFeed.hold() }
        warmEngine()
        // One key per go-live. If the reply is lost on the way back, the retry
        // carries the same key and the server returns the room it already
        // opened — the seconds verified in between are kept, not restarted.
        val clientId = UUID.randomUUID().toString()
        startAsHost(
            mine = mine,
            clientId = clientId,
            video = video,
            kind = kind,
            title = title,
            tint = tint,
            coverUrl = coverUrl,
            audience = audience,
            password = password,
            seats = seats,
            requests = requests,
            cancelIfAbandoned = true,
        )
    }

    /**
     * Rejoin an open broadcast as the host after minimize / kill. Uses the
     * persisted client_id so the server hands back the same room (seats,
     * chat, viewers intact). No-op when already hosting that room.
     */
    fun resumeHost(sticky: LiveHostService.StickyHost = if (attached) LiveHostService.peekSticky(app) else LiveHostService.StickyHost()) {
        if (!sticky.present) return
        val cur = _state.value
        if (cur != null && cur.role == LiveRole.Host && !cur.over && cur.roomId == sticky.roomId) return
        if (cur != null && cur.role == LiveRole.Host && !cur.over) return
        if (cur?.over == true) dismiss()
        if (_state.value != null && _state.value?.over != true) return
        val mine = ++session
        val kind = sticky.kind.ifBlank { if (sticky.video) "video" else "audio" }
        _state.value = LiveUi(
            sticky.roomId, LiveRole.Host, LivePhase.Connecting,
            LiveRoomData(sticky.roomId, 0, kind, sticky.title, 0, true), "sfu",
        )
        hold = scope.launch { LiveFeed.hold() }
        warmEngine()
        startAsHost(
            mine = mine,
            clientId = sticky.clientId,
            video = sticky.video || kind != "audio",
            kind = kind,
            title = sticky.title,
            tint = sticky.tint,
            coverUrl = sticky.coverUrl,
            audience = sticky.audience,
            password = sticky.password,
            seats = sticky.seats,
            requests = sticky.requests,
            cancelIfAbandoned = false,
        )
    }

    private fun startAsHost(
        mine: Int,
        clientId: String,
        video: Boolean,
        kind: String,
        title: String,
        tint: String,
        coverUrl: String,
        audience: String,
        password: String,
        seats: Int,
        requests: Boolean,
        cancelIfAbandoned: Boolean,
    ) {
        scope.launch {
            var r = Xani.calls.liveStart(
                kind, title, tint, coverUrl = coverUrl, audience = audience, password = password,
                seats = if (video) 0 else seats, requests = requests, clientId = clientId,
            )
            if (!r.ok && r.isTransport && mine == session) {
                delay(1_500)
                if (mine == session) {
                    r = Xani.calls.liveStart(
                        kind, title, tint, coverUrl = coverUrl, audience = audience, password = password,
                        seats = if (video) 0 else seats, requests = requests, clientId = clientId,
                    )
                }
            }
            val data = r.value
            if (mine != session) {
                // Host left the surface before the server answered on a fresh
                // go-live: close the room that just opened. Resume after kill
                // must not do that — the sticky session still owns the room.
                if (cancelIfAbandoned && r.ok && data != null) Xani.calls.liveEnd(data.room.id, "host_ended")
                return@launch
            }
            if (!r.ok || data == null) {
                // Resume miss (grace elapsed / ended elsewhere): drop sticky.
                if (!cancelIfAbandoned) LiveHostService.clearHostingRoom(app)
                fail(r.code.ifBlank { "failed" }, r.message); return@launch
            }
            heartbeatSeconds = data.heartbeatSeconds.coerceIn(5, 60)
            // Server hostGrace can be hours (sticky host); do not clamp to 10m.
            graceSeconds = data.reconnectGraceSeconds.coerceIn(30, 12 * 3600)
            update {
                it.copy(
                    role = LiveRole.Host,
                    roomId = data.room.id, room = data.room, hlsUrl = data.hlsUrl, stage = data.stage, pk = data.room.pk,
                    keepOpen = data.room.keepOpen,
                    keepOpenAllowed = data.keepOpenAllowed || keepOpenAllowedFrom(data.keepOpenRoleIds, fallback = true),
                )
                    .synced(data.room)
                    .timed(data.time)
            }
            LiveJoinHistory.note(data.room, asHost = true)
            if (!data.resumed) {
                // Fresh open: first chat line is the host's own arrival.
                update { it.copy(chat = (it.chat + selfEnterLine(data.room.id, role = "host")).takeLast(LiveUi.ChatCap)) }
            }
            LiveHostService.ensureRunning(
                app,
                data.room.id,
                LiveHostService.StickyHost(
                    roomId = data.room.id,
                    clientId = clientId,
                    kind = kind,
                    title = data.room.title.ifBlank { title },
                    video = video,
                    seats = seats,
                    audience = audience,
                    coverUrl = coverUrl,
                    tint = tint,
                    requests = requests,
                    password = password,
                ),
            )
            join(data.sfu, publish = true, video = video)
            startHeartbeat(mine, "sfu")
            openRoomStream(mine, data.room.id)
        }
    }

    /** Watch. The server picks SFU or HLS; the UI renders whichever it got. */
    fun watch(roomId: Long, password: String = "") {
        if (_state.value?.roomId == roomId && _state.value?.over != true) return
        // A host who minimized their broadcast can browse the app now: a tap
        // on someone else's tile must not fall through leave() → endLive()
        // and quietly take their own room down. Hosting is exclusive; ending
        // it is only ever the exit sheet's explicit act.
        val cur = _state.value
        if (cur != null && cur.role == LiveRole.Host && !cur.over) return
        // Keep-open host returning to their own room: resume as host so
        // live-time counts again without End + Start.
        val sticky = if (attached) LiveHostService.peekSticky(app) else LiveHostService.StickyHost()
        if (sticky.present && sticky.roomId == roomId) {
            resumeHost(sticky)
            return
        }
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
            // Joined my own parked keep-open room without sticky: reclaim via Start.
            if (data.room.hostId == ProfileStore.currentUserId && data.room.hostParked) {
                val kind = data.room.kind.ifBlank { "video" }
                startAsHost(
                    mine = mine,
                    clientId = UUID.randomUUID().toString(),
                    video = kind != "audio",
                    kind = kind,
                    title = data.room.title,
                    tint = data.room.tint,
                    coverUrl = data.room.coverUrl,
                    audience = data.room.audience,
                    password = password,
                    seats = data.room.seats,
                    requests = data.room.requests,
                    cancelIfAbandoned = false,
                )
                return@launch
            }
            LiveJoinHistory.note(data.room)
            heartbeatSeconds = data.heartbeatSeconds.coerceIn(5, 60)
            graceSeconds = data.reconnectGraceSeconds.coerceIn(30, 12 * 3600)
            update {
                it.copy(
                    room = data.room, transport = data.mode, hlsUrl = data.hlsUrl, stage = data.stage, pk = data.room.pk,
                    likes = maxOf(it.likes, data.likes),
                    mods = if (data.mod) it.mods + ProfileStore.currentUserId else it.mods,
                ).synced(data.room)
            }
            // My own arrival, worded on this device: the server's enter line
            // fans out on the room stream, which I may subscribe to a beat too
            // late to catch my own walk-in — so the line everyone else sees is
            // put on my screen here. The streamed copy (which carries my
            // levels) replaces it when it lands.
            update { it.copy(chat = (it.chat + selfEnterLine(roomId)).takeLast(LiveUi.ChatCap)) }
            val sfu = data.sfu
            if (data.mode == "sfu" && sfu != null) {
                join(sfu, publish = false, video = true)
            } else {
                // HLS: the player view owns playback; the session is live once the URL is known.
                if (data.hlsUrl.isBlank()) fail("live_unavailable") else update { it.copy(phase = LivePhase.Live) }
            }
            // After the primary seat, so a PK watch never races the first
            // joinRoom (two LiveKit rooms constructing on the same engine
            // in one frame) and never asks for a renderer before `room` exists.
            if (data.room.pk != null) openPkWatch(roomId)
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
    fun sendGift(gift: GiftData, receiverId: Long, combo: Int = 1, count: Int = 1): String? =
        sendGift(gift, listOf(receiverId), combo, count)

    /**
     * Multi-select send: one request, one clientId, one optimistic preview —
     * however many people were picked. Every receiver gets their own copy on
     * the server (their own ledger row and split); the sender pays
     * price × count × receivers. The server's single frame settles the one
     * preview, so the room never plays the animation per receiver.
     */
    fun sendGift(gift: GiftData, receiverIds: List<Long>, combo: Int = 1, count: Int = 1): String? {
        val ui = _state.value ?: return null
        if (ui.over || ui.roomId == 0L) return null
        val tos = receiverIds.map { if (it > 0L) it else ui.room.hostId }.distinct().ifEmpty { listOf(ui.room.hostId) }
        val to = tos.first()
        val clientId = "g" + ProfileStore.currentUserId + "-" + System.currentTimeMillis() + "-" + (++giftSeq)
        val me = ProfileStore.state.value
        val price = gift.coinPrice * count * tos.size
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
            receivers = if (tos.size > 1) {
                tos.map { LivePersonData(id = it, username = "", fullName = "", avatarUrl = "", role = if (it == ui.room.hostId) "host" else "viewer") }
            } else {
                emptyList()
            },
            count = count,
            combo = combo,
            totalCoins = price,
            roomCoins = ui.roomCoins + price,
            // No optimistic diamonds: the split is server policy; the pill
            // moves on the acked frame, a beat later.
            roomDiamonds = ui.roomDiamonds,
            atMs = System.currentTimeMillis(),
        )
        _gifts.tryEmit(optimistic)
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            var r = Xani.gifts.send(roomId, gift.id, to, clientId, count = count, combo = combo, receiverIds = tos)
            if (!r.ok && r.isTransport) {
                // Same clientId: the server lands it once whichever attempt got through.
                delay(400)
                r = Xani.gifts.send(roomId, gift.id, to, clientId, count = count, combo = combo, receiverIds = tos)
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
        diamondsSeen.set(_state.value?.roomDiamonds ?: 0L)
        roomStream = scope.launch {
            Xani.gifts.stream(roomId) { name, frame ->
                if (mine != session) return@stream
                // Frames are `{kind, rev, data}` envelopes, the same shape as the
                // profile stream; the payload is under `data`.
                val data = frame.obj("data") ?: frame
                when (name) {
                    "live_gift" -> deliverGift(LiveGiftEvent.from(data))
                    // Gift system lines (and any future room-scoped chat) arrive
                    // on the room stream so a stadium live and both PK sides
                    // see the same comment without a per-user fanout.
                    "live_chat" -> {
                        val line = LiveChatData.from(data)
                        if (line.roomId == roomId) {
                            update {
                                val base = if (line.event == "enter") {
                                    it.chat.filterNot { m -> m.event == "enter" && m.user.id == line.user.id }
                                } else it.chat
                                it.copy(chat = base.settle(line))
                            }
                        }
                    }
                    "live_enter" -> {
                        val ev = LiveEnterEvent.from(data)
                        if (ev.roomId == (_state.value?.roomId ?: 0L) && ev.entranceUrl.isNotEmpty()) {
                            _entrances.tryEmit(ev)
                        }
                        // Every walk-in is also a chat line, effect or not —
                        // the whole room (host included) sees who arrived.
                        noteEnter(ev.user, ev.roomId, ev.atMs)
                    }
                    "live_room" -> noteRoomCoins(data.long("gift_coins", -1L), data.long("gift_diamonds", -1L))
                    // A game win somewhere on the platform. My own is dropped:
                    // the game screen already celebrated it.
                    "live_game_win" -> if (data.id("room_id") == roomId) {
                        val ev = LiveGameWinEvent.from(data)
                        if (ev.user.id != ProfileStore.currentUserId && ev.amount > 0) _gameWins.tryEmit(ev)
                    }
                    // Hearts from someone else: float them and move the total.
                    // Mine are already on screen (and counted on the reply).
                    "live_like" -> if (data.id("room_id") == roomId) {
                        val total = data.long("likes")
                        val n = data.int("n").coerceIn(0, 12)
                        val from = data.id("user_id")
                        update { if (total > it.likes) it.copy(likes = total) else it }
                        if (from != ProfileStore.currentUserId && n > 0) _hearts.tryEmit(n)
                    }
                    "live_chat_react" -> if (data.id("room_id") == roomId) {
                        val lineId = data.id("line_id")
                        val emoji = data.str("emoji")
                        val add = data.str("op", "add") == "add"
                        val from = data.id("user_id").let { if (it != 0L) it else data.obj("user")?.id("id") ?: 0L }
                        if (lineId != 0L && emoji.isNotEmpty() && from != ProfileStore.currentUserId) {
                            update { it.copy(chat = it.chat.react(lineId, emoji, add, mine = false)) }
                        }
                    }
                    "live_mods" -> if (data.id("room_id") == roomId) {
                        val who = data.obj("user")?.id("id") ?: 0L
                        val on = data.bool("mod")
                        if (who != 0L) update { it.copy(mods = if (on) it.mods + who else it.mods - who) }
                    }
                    // The host repainted the room: wash, viewer backdrops and
                    // the listing card all move from this one frame.
                    "live_style" -> if (data.id("room_id") == roomId) {
                        val tint = data.str("tint")
                        val hasBg = data.has("bg_url")
                        val bg = data.str("bg_url")
                        if (tint.isNotEmpty() || hasBg) {
                            update {
                                var room = it.room
                                if (tint.isNotEmpty()) room = room.copy(tint = tint)
                                if (hasBg) room = room.copy(bgUrl = bg)
                                it.copy(room = room, styled = true)
                            }
                        }
                    }
                    "live_stage" -> {
                        val st = StageData.from(data)
                        if (st.roomId == roomId) scope.launch { runFeature(Unit) { onStage(st) } }
                    }
                    "live_pk" -> {
                        val phase = data.str("phase")
                        if (phase == "ended") {
                            // This room is still on air either way: the fight
                            // going away never ends a broadcast. When it went
                            // because the opponent closed their own live, the
                            // arena is held briefly to say they left instead of
                            // the split picture vanishing unexplained.
                            //
                            // Fold the picture first, then drop the watch room.
                            // close() releases the opponent's TextureViewRenderer
                            // while PkArena still holds it if the order is the
                            // other way — the crash after tapping End (result
                            // window, then this frame or the result X).
                            if (data.str("reason") == "host_left") holdPkLeft() else {
                                pkLeftHold?.cancel(); pkLeftHold = null
                                update { it.copy(pk = null) }
                            }
                            dropPkWatch()
                        } else {
                            val pk = runFeature(null) { PkData.from(data) }
                            // Only a battle this room is a side of; a frame for
                            // another room (stale stream) cannot repaint ours.
                            // A result card this host folded away stays folded:
                            // late frames for the same finished round (the
                            // opponent's rematch vote) must not reopen the
                            // arena. A new round fighting again always does.
                            val folded = pkDismissed?.let { (id, round) ->
                                pk != null && pk.id == id && pk.round == round && !pk.fighting
                            } == true
                            if (pk != null && pk.id != 0L && !folded && (pk.left.roomId == roomId || pk.right.roomId == roomId)) {
                                if (pk.fighting) pkDismissed = null
                                pkLeftHold?.cancel(); pkLeftHold = null
                                update { it.copy(pk = pk) }
                                // Everyone in the room watches the other half
                                // from the opponent's room, viewers included.
                                openPkWatch(roomId)
                            }
                        }
                    }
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
        val mine = ui.roomId
        val fromHere = ev.roomId == mine
        // PK partner frames (older servers that did not rewrite room_id) still
        // play the animation for everyone who accepted the fight; never adopt
        // the other room's coin totals into this room's pill.
        val fromPkPartner = !fromHere && ui.pk != null && (
            ev.roomId == ui.pk.left.roomId || ev.roomId == ui.pk.right.roomId
        )
        if (!fromHere && !fromPkPartner) return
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
        if (fromHere) noteRoomCoins(ev.roomCoins, ev.roomDiamonds)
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
                        verifiedMs = it.verifiedMs(),
                        pausedMs = it.pausedMs,
                    ),
                )
            }
        }
    }

    /**
     * Leave the surface. A host who is already live keeps the room open —
     * minimize / Create dispose / kill must not equal End Live; only
     * [endLive] closes it. An in-flight go-live (no room id yet) is cancelled.
     * A viewer releases presence; a session already over is dismissed.
     */
    fun leave() {
        val ui = _state.value ?: return
        if (ui.over) { dismiss(); return }
        if (ui.role == LiveRole.Host) {
            if (ui.roomId == 0L) {
                // Start still in flight: abandon so a late reply ends the room.
                endLive()
                return
            }
            // Active host: sticky session survives leaving the Compose surface.
            // Keep-open park is only [parkLeave] from the exit sheet — minimize
            // must not freeze live-time.
            return
        }
        val mine = session
        teardown()
        _state.value = null
        if (ui.roomId == 0L) return
        scope.launch {
            Xani.calls.liveLeave(ui.roomId, ui.transport)
            if (mine != session) return@launch
        }
    }

    /**
     * Host walks out with “don’t close my room”: this device leaves, the
     * room stays live for everyone else. Sticky client_id is kept so return
     * (My / watch / go-live) resumes host live-time without End + Start.
     */
    fun parkLeave() {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.over) return
        if (!ui.keepOpen || !ui.keepOpenAllowed) return
        val roomId = ui.roomId
        val transport = ui.transport
        LiveHostService.markKeepOpen(app, roomId)
        // Cancel timers without clearHostingRoom (that would wipe sticky resume).
        pendingDoor = null
        doorCam = false
        heartbeat?.cancel(); heartbeat = null
        rejoin?.cancel(); rejoin = null
        graceWatch?.cancel(); graceWatch = null
        roomStream?.cancel(); roomStream = null
        coinsFlush?.cancel(); coinsFlush = null
        coinsSeen.set(0L)
        diamondsSeen.set(0L)
        releaseHostFrame()
        pkLeftHold?.cancel(); pkLeftHold = null
        seat = null
        lostAtMs = 0L
        satAtMs = 0L
        satUserId = 0L
        leavingStage = false
        // Drop session state before closing SFU so Closed cannot paint
        // Reconnecting / a network banner on a leave that kept the room open.
        val doomed = room
        val doomedPk = pkRoom
        room = null
        pkRoom = null
        mainVideo.clear()
        pkVideo.clear()
        pkAudio.clear()
        session++
        _state.value = null
        hold?.cancel(); hold = null
        if (roomId == 0L) {
            scope.launch {
                runFeature(Unit) { doomed?.close() }
                runFeature(Unit) { doomedPk?.close() }
            }
            return
        }
        scope.launch {
            runFeature(Unit) { doomed?.close() }
            runFeature(Unit) { doomedPk?.close() }
            Xani.calls.liveLeave(roomId, transport)
        }
    }

    /** Host three-dot: persist “don’t close my room”. */
    fun setKeepOpen(on: Boolean) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.over || !ui.keepOpenAllowed || ui.keepOpen == on) return
        update { it.copy(keepOpen = on) }
        LiveHostService.setKeepOpenFlag(app, on)
        val mine = session
        scope.launch {
            val r = Xani.calls.liveKeepOpen(ui.roomId, on)
            if (mine != session) return@launch
            if (!r.ok) {
                update { it.copy(keepOpen = !on) }
                LiveHostService.setKeepOpenFlag(app, !on)
                if (r.code == "keep_open_forbidden") {
                    _notices.tryEmit(LiveNotice(r.code, r.message))
                }
            }
        }
    }

    /** Drop a finished session (after the end card / host-ended dialog was acknowledged). */
    fun dismiss() {
        teardown()
        _state.value = null
    }

    /**
     * Clear the in-room chat/comments surface on this device only. No server
     * wipe exists; new lines still fan out from the room as usual.
     */
    fun clearChat() {
        val ui = _state.value ?: return
        if (ui.over) return
        if (ui.chat.isEmpty()) return
        update { it.copy(chat = emptyList()) }
    }

    private var musicUri: Uri? = null

    /**
     * Host picks a file already on this phone. Mixed into the published mic
     * so every viewer hears it; guests and viewers cannot call this.
     */
    fun setLiveMusic(uri: Uri, title: String) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.over) return
        musicUri = uri
        update {
            it.copy(
                musicTitle = title.ifBlank { "…" },
                musicOn = true,
                musicPaused = false,
                musicLoop = it.musicLoop,
                musicGain = it.musicGain,
            )
        }
        room?.setBgm(uri, _state.value?.musicLoop == true)
        room?.setBgmGain(_state.value?.musicGain ?: 0.30f)
        room?.setBgmPaused(false)
    }

    fun setLiveMusicPaused(paused: Boolean) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || !ui.musicOn) return
        update { it.copy(musicPaused = paused) }
        room?.setBgmPaused(paused)
    }

    fun setLiveMusicLoop(loop: Boolean) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host) return
        update { it.copy(musicLoop = loop) }
        room?.setBgmLoop(loop)
    }

    fun setLiveMusicGain(gain: Float) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host) return
        val g = gain.coerceIn(0.05f, 0.70f)
        update { it.copy(musicGain = g) }
        room?.setBgmGain(g)
    }

    fun clearLiveMusic() {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host) return
        dropMusic()
    }

    private fun dropMusic() {
        musicUri = null
        room?.setBgm(null)
        update { it.copy(musicOn = false, musicTitle = "", musicPaused = false) }
    }

    private fun applyMusicToRoom() {
        val uri = musicUri ?: return
        val ui = _state.value ?: return
        if (!ui.musicOn) return
        room?.setBgm(uri, ui.musicLoop)
        room?.setBgmGain(ui.musicGain)
        room?.setBgmPaused(ui.musicPaused)
    }

    fun toggleMute() {
        val ui = _state.value ?: return
        if (ui.role == LiveRole.Viewer) return
        val muted = !ui.muted
        update { it.copy(muted = muted) }
        room?.setMuted(muted)
        // My seat box everywhere shows the same mic; a blip here costs only
        // the icon, the track itself is already muted.
        if (ui.roomId != 0L) {
            val mine = session
            scope.launch {
                val r = Xani.calls.stageMute(ui.roomId, muted)
                if (mine != session) return@launch
                // The server can refuse an unmute (a moderator disabled this
                // account's mic). Re-mute the real track and say why — the
                // optimistic icon alone must never leak audio.
                if (!r.ok && !muted) {
                    update { it.copy(muted = true) }
                    room?.setMuted(true)
                    _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
                }
            }
        }
    }

    /**
     * Double Mute: locally deafen every remote voice on this device. Does not
     * change my mic, does not call stage mute, and does not mute anyone else.
     */
    fun toggleDoubleMute() {
        val ui = _state.value ?: return
        if (ui.over) return
        update { it.copy(deafened = !it.deafened) }
        applyPlaybackSilence()
    }

    // ─── stage: co-hosts (video) and seats (audio) ───────────────────────────

    /**
     * Who this device is in the room. The session id is the signed-in account
     * (set at login). [ProfileStore.currentUserId] is only filled after the
     * Profile tab has opened (or a previous profile payload was restored), so
     * a guest who went straight to Live was `0` — matching nobody on the
     * snapshot, which then looked like a host drop.
     */
    private fun selfId(): Long {
        val sid = Xani.session.currentUserId
        if (sid != 0L) return sid
        return ProfileStore.currentUserId
    }

    /** One `live_stage` frame: the whole stage, replaced. */
    private fun onStage(st: StageData) {
        val ui = _state.value ?: return
        if (st.roomId != ui.roomId || st.rev < ui.stage.rev) return
        val me = satUserId.takeIf { it != 0L } ?: selfId()
        val mine = if (me != 0L) st.member(me) else null
        update { cur ->
            if (st.roomId != cur.roomId || st.rev < cur.stage.rev) cur
            else {
                val seated = if (me != 0L) st.member(me) else null
                cur.copy(
                    stage = st,
                    // The owner's chair is whatever the snapshot says. Forcing
                    // seat 0 here is what pinned them to chair 01.
                    seat = seated?.seat ?: cur.seat,
                    // My request is answered the moment I am up, or moot when the door closes.
                    requested = cur.requested && seated == null && st.requests,
                    room = cur.room.copy(seats = if (st.kind == "audio") st.seats else cur.room.seats, requests = st.requests),
                )
            }
        }
        // live_stage_off is the real unseat. This is only a net under a missed
        // off-frame. A snapshot we cannot name ourselves on (id 0 matches
        // nobody) or that does not even list the host is a parse/identity miss,
        // not a kick — and every new sit publishes a live_stage, so that miss
        // was "someone joined and I got dropped".
        val now = _state.value ?: return
        if (now.role != LiveRole.Guest) return
        if (me == 0L || satAtMs == 0L || mine != null) return
        // A real snapshot always names the owner, on whichever chair.
        // One that does not is a parse miss, not a kick.
        if (st.members.none { it.user.role == "host" }) return
        if (SystemClock.elapsedRealtime() - satAtMs <= STAGE_SETTLE_MS) return
        // I already tapped leave: stand() publishes this snapshot. The leave
        // reply will step me down with "left"; this must not read as a kick.
        if (leavingStage) return
        stepDown(null, "host_dropped")
    }

    private const val STAGE_SETTLE_MS = 5_000L

    /** Viewer (video): ask the host to co-host. A second tap withdraws. */
    fun requestStage() {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Viewer || ui.roomId == 0L || ui.over) return
        val cancel = ui.requested
        update { it.copy(requested = !cancel) }
        val mine = session
        scope.launch {
            val r = Xani.calls.stageRequest(ui.roomId, cancel = cancel)
            if (mine != session) return@launch
            if (!r.ok && !cancel) {
                update { it.copy(requested = false) }
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    /** Host: accept | reject | drop one person. Optimistic on the queue. */
    fun decideStage(userId: Long, op: String) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over) return
        if (op == "accept" || op == "reject") {
            update { it.copy(requests = it.requests.filterNot { q -> q.user.id == userId }) }
        }
        val mine = session
        scope.launch {
            val r = Xani.calls.stageDecide(ui.roomId, userId, op)
            if (mine != session) return@launch
            if (!r.ok) _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
        }
    }

    /** Host: open or close co-host requests (video). */
    /**
     * Host picks a new background colour mid-broadcast. Optimistic: the
     * host's own wash moves on the tap; the server's `live_style` frame
     * carries it to every viewer and the Live tab. A colour pick clears a
     * photo backdrop so the wash is what everyone sees. A refusal rolls
     * the host's look back so they see the pick did not land.
     */
    fun setStyle(tint: String) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over || tint.isEmpty()) return
        // Washes and photo backdrops are the audio room look. Video stays on camera.
        if (ui.room.kind != "audio") return
        val beforeTint = ui.room.tint
        val beforeBg = ui.room.bgUrl
        val beforeStyled = ui.styled
        update { it.copy(room = it.room.copy(tint = tint, bgUrl = ""), styled = true) }
        val mine = session
        scope.launch {
            val r = Xani.calls.liveStyle(ui.roomId, tint)
            if (mine != session) return@launch
            if (r.value == null) {
                update { it.copy(room = it.room.copy(tint = beforeTint, bgUrl = beforeBg), styled = beforeStyled) }
            }
        }
    }

    /**
     * Host (audio): JPEG already compressed on a worker, uploaded then set as
     * the room backdrop. Optimistic once the key lands; the live_style frame
     * paints every other device. A refusal rolls this host back.
     */
    fun setRoomBg(jpeg: ByteArray) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over || ui.room.kind != "audio") return
        if (jpeg.isEmpty()) return
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            var up = Xani.calls.liveBg(jpeg)
            if (!up.ok && up.isTransport) up = Xani.calls.liveBg(jpeg)
            if (mine != session) return@launch
            val key = up.value
            if (!up.ok || key.isNullOrEmpty()) {
                _notices.tryEmit(LiveNotice(up.code.ifBlank { "failed" }, up.message))
                return@launch
            }
            val cur = _state.value ?: return@launch
            val beforeBg = cur.room.bgUrl
            val beforeStyled = cur.styled
            update { it.copy(room = it.room.copy(bgUrl = key), styled = true) }
            val r = Xani.calls.liveStyle(roomId, bgUrl = key)
            if (mine != session) return@launch
            if (r.value == null) {
                update { it.copy(room = it.room.copy(bgUrl = beforeBg), styled = beforeStyled) }
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    /**
     * Host or moderator holds a seat (or, all, the whole row) so nobody can
     * sit there. Enforced server-side; the stage frame repaints every device,
     * and the answered view settles this one at once.
     */
    fun setSeatLock(seat: Int, locked: Boolean, all: Boolean = false) {
        val ui = _state.value ?: return
        if (ui.roomId == 0L || ui.over) return
        val allowed = ui.role == LiveRole.Host || ProfileStore.currentUserId in ui.mods
        if (!allowed) return
        val mine = session
        scope.launch {
            val r = Xani.calls.stageLock(ui.roomId, seat = seat, locked = locked, all = all)
            if (mine != session) return@launch
            val v = r.value
            if (v != null) scope.launch { runFeature(Unit) { onStage(v) } }
            else _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
        }
    }

    fun setStageRequests(open: Boolean) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over) return
        update { it.copy(room = it.room.copy(requests = open), stage = it.stage.copy(requests = open)) }
        val mine = session
        scope.launch {
            val r = Xani.calls.stageSettings(ui.roomId, requests = open)
            if (mine != session) return@launch
            r.value?.let { onStage(it) }
        }
    }

    /**
     * Host (video): let co-hosts turn their camera on, or keep them to the mic.
     * The server re-issues every co-host's seat under the new rule.
     */
    fun setGuestCam(on: Boolean) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over || ui.room.kind != "video") return
        update { it.copy(stage = it.stage.copy(guestCam = on)) }
        val mine = session
        scope.launch {
            val r = Xani.calls.stageSettings(ui.roomId, guestCam = on)
            if (mine != session) return@launch
            val st = r.value
            if (r.ok && st != null) onStage(st) else if (!r.ok) {
                update { it.copy(stage = it.stage.copy(guestCam = !on)) }
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    /** Host (audio): grow (or shrink to the last occupied) the seat count. Nobody moves. */
    fun setSeats(n: Int) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over) return
        val want = n.coerceIn(2, StageData.AudioSeatMax)
        if (want == ui.stage.seats) return
        val mine = session
        scope.launch {
            val r = Xani.calls.stageSettings(ui.roomId, seats = want)
            if (mine != session) return@launch
            val st = r.value
            if (r.ok && st != null) onStage(st) else if (!r.ok) _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
        }
    }

    /**
     * Audio: sit on [seat] (0-based; chair 01 is seat 0). A viewer becomes a
     * publisher. Chair 01 is moderator-only for guests (server fail-closed);
     * the client refuses early so the well does not flash busy. The room
     * owner changes chairs and keeps the publish they already have.
     */
    fun takeSeat(seat: Int) {
        val ui = _state.value ?: return
        if (ui.roomId == 0L || ui.over || ui.stageBusy) return
        if (ui.role == LiveRole.Viewer && seat == 0 && ProfileStore.currentUserId !in ui.mods) {
            _notices.tryEmit(LiveNotice("seat_mod_only", ""))
            return
        }
        if (ui.role == LiveRole.Host) {
            if (ui.room.kind != "audio" || seat == ui.seat) return
            update { it.copy(stageBusy = true) }
            val mine = session
            scope.launch {
                val r = Xani.calls.stageTake(ui.roomId, seat)
                if (mine != session) return@launch
                val data = r.value
                if (r.ok && data != null) {
                    val moved = data.seat
                    // Paint the chair now. The live_stage frame confirms it;
                    // the publish session and the mic are left alone.
                    update { cur ->
                        cur.copy(
                            stageBusy = false,
                            seat = moved,
                            stage = cur.stage.copy(
                                members = cur.stage.members
                                    .map { m -> if (m.user.role == "host") m.copy(seat = moved) else m }
                                    .sortedBy { it.seat },
                            ),
                        )
                    }
                } else {
                    update { it.copy(stageBusy = false) }
                    _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
                }
            }
            return
        }
        if (ui.role != LiveRole.Viewer) return
        update { it.copy(stageBusy = true) }
        val mine = session
        scope.launch {
            val r = Xani.calls.stageTake(ui.roomId, seat)
            if (mine != session) return@launch
            val data = r.value
            if (r.ok && data != null) {
                goUp(data.sfu, data.seat)
            } else {
                update { it.copy(stageBusy = false) }
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    /** Guest: step down and keep watching. The seat frees; I stay in the room. */
    fun leaveStage() {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Guest || ui.roomId == 0L || ui.over || ui.stageBusy) return
        leavingStage = true
        update { it.copy(stageBusy = true) }
        val mine = session
        scope.launch {
            val r = Xani.calls.stageLeave(ui.roomId)
            if (mine != session) return@launch
            stepDown(r.value, "left")
        }
    }

    /** Swap my viewer seat for a publishing one at [seat]. */
    private fun goUp(sfu: RoomJoinData, seat: Int, asHost: Boolean = false) {
        val ui = _state.value ?: return
        if (ui.over) return
        freezeHostFrame()
        // Null the seat before close so SFU Closed cannot flash Reconnecting.
        val previous = room
        room = null
        rejoin?.cancel(); rejoin = null
        graceWatch?.cancel(); graceWatch = null
        lostAtMs = 0L
        runFeature(Unit) { previous?.close() }
        satAtMs = SystemClock.elapsedRealtime()
        satUserId = selfId()
        leavingStage = false
        // The seat token's sources follow the rule at mint time (guestGrant).
        pendingDoor = null
        doorCam = ui.stage.guestCam
        val hostReturn = asHost || ui.room.hostId == selfId()
        update {
            it.copy(
                role = if (hostReturn) LiveRole.Host else LiveRole.Guest,
                transport = "sfu", phase = LivePhase.Connecting,
                seat = if (hostReturn) 0 else seat, requested = false, stageBusy = false, muted = false,
                // The camera is opt-in: even when the host allows co-host
                // cameras, mine stays off until I tap the camera button.
                cameraOff = !hostReturn || ui.room.kind == "audio",
                // Host resume reopens counting on the next heartbeat; co-host
                // clock starts at the server's zero on the first ack.
                time = null, timeAtMs = 0L,
                keepOpen = if (hostReturn) it.keepOpen || ui.room.keepOpen else it.keepOpen,
                room = if (hostReturn) it.room.copy(hostParked = false, keepOpen = true) else it.room,
            )
        }
        // On stage I am being counted: keep capture alive off-screen too.
        if (hostReturn) {
            val sticky = LiveHostService.peekSticky(app)
            LiveHostService.ensureRunning(
                app,
                ui.roomId,
                sticky.takeIf { it.present && it.roomId == ui.roomId },
            )
            join(sfu, publish = true, video = ui.room.kind != "audio")
        } else {
            LiveHostService.ensureRunning(app, 0L)
            // Mic only. The host's rule opens the camera *option* (and the seat
            // token's sources); turning it on is my choice via toggleCamera().
            join(sfu, publish = true, video = false)
        }
    }

    /** Still on stage, new door: the host changed the co-host camera rule. */
    private fun regrant(sfu: RoomJoinData, guestCam: Boolean) {
        val ui = _state.value ?: return
        if (ui.over || ui.role != LiveRole.Guest) return
        // The rule is a door, not a switch. Whichever way it moved my camera
        // goes off: losing it is forced, and gaining it only puts the button
        // on screen — turning it on is mine to do, never the host's. The
        // server clears every co-host's camera on the same change, so the
        // tiles other people see agree with this.
        //
        // The connection, though, stays. Rejoining here closed the whole room
        // on every rule flip: each co-host lost the host's video behind a
        // one-second "connecting" flash for a camera they may never open.
        // Losing the camera needs no new token — the track just stops — and
        // gaining one only matters at the co-host's own tap, so the fresh
        // door waits in [pendingDoor] until then (minted for hours, it keeps).
        update { it.copy(cameraOff = true, stage = it.stage.copy(guestCam = guestCam)) }
        room?.setVideoEnabled(false)
        pendingDoor = if (guestCam && !doorCam) sfu else null
    }

    /**
     * Back to the audience: close the publishing session and reopen a
     * subscribe-only one — the door in hand if the server gave one, else a
     * fresh Join. Never an ending: the room is still there to watch.
     */
    private fun stepDown(sfu: RoomJoinData?, reason: String) {
        val ui = _state.value ?: return
        if (ui.over || ui.role != LiveRole.Guest) {
            update { it.copy(stageBusy = false) }
            return
        }
        freezeHostFrame()
        // Room stays live for everyone else. Null before close so the SFU
        // Closed event cannot paint a network / Reconnecting banner.
        val previous = room
        room = null
        rejoin?.cancel(); rejoin = null
        graceWatch?.cancel(); graceWatch = null
        lostAtMs = 0L
        runFeature(Unit) { previous?.close() }
        pendingDoor = null
        doorCam = false
        val me = satUserId.takeIf { it != 0L } ?: selfId()
        satAtMs = 0L
        satUserId = 0L
        leavingStage = false
        update {
            it.copy(
                role = LiveRole.Viewer, phase = LivePhase.Connecting, seat = 0, muted = false, cameraOff = false,
                stageBusy = false, requested = false,
                stage = it.stage.copy(members = it.stage.members.filterNot { m -> me != 0L && m.user.id == me }),
                time = null, timeAtMs = 0L,
            )
        }
        when (reason) {
            "host_dropped" -> _notices.tryEmit(LiveNotice("host_dropped"))
            // Intentional leave-seat: room keeps running; no toast.
            "left" -> Unit
        }
        if (sfu != null) {
            join(sfu, publish = false, video = true)
            return
        }
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            val r = Xani.calls.liveJoin(roomId)
            if (mine != session) return@launch
            val data = r.value
            if (!r.ok || data == null) {
                fail(if (r.statusCode == 410 || r.code == "not_found") "live_ended" else r.code.ifBlank { "failed" }, r.message)
                return@launch
            }
            update { it.copy(transport = data.mode, hlsUrl = data.hlsUrl, stage = data.stage).synced(data.room) }
            val door = data.sfu
            if (data.mode == "sfu" && door != null) join(door, publish = false, video = true)
            else if (data.hlsUrl.isBlank()) fail("live_unavailable") else update { it.copy(phase = LivePhase.Live) }
        }
    }

    /** Take the host's renderer out of the room about to close (see [frozenHost]). */
    private fun freezeHostFrame() {
        val r = room ?: return
        val hostId = _state.value?.room?.hostId ?: return
        if (hostId == 0L) return
        releaseHostFrame()
        frozenHost = runFeature(null) { r.freezeRemoteView(hostId) } ?: return
        frozenAtMs = SystemClock.elapsedRealtime()
        holdHostFrame(FrozenHostMaxMs)
        // stepDown() can still be mid liveJoin() here (no room yet): without
        // this the frozen frame sits unseen until that request resolves.
        update { it.copy(mediaRev = it.mediaRev + 1) }
    }

    /** Let the frozen frame go after [ms], never later than [FrozenHostMaxMs] from the freeze. */
    private fun holdHostFrame(ms: Long) {
        val left = FrozenHostMaxMs - (SystemClock.elapsedRealtime() - frozenAtMs)
        val wait = ms.coerceAtMost(left).coerceAtLeast(0L)
        frozenHostJob?.cancel()
        frozenHostJob = scope.launch {
            delay(wait)
            releaseHostFrame()
        }
    }

    private fun releaseHostFrame() {
        frozenHostJob?.cancel(); frozenHostJob = null
        val held = frozenHost ?: return
        frozenHost = null
        runFeature(Unit) { held.release() }
        // Re-key the canvas: hostView() now answers with the live room's renderer.
        update { it.copy(mediaRev = it.mediaRev + 1) }
    }

    /** A co-host's picture for their tile; null until their track lands. */
    fun remoteView(context: Context, userId: Long): View? = runFeature(null) {
        if (userId == 0L) return@runFeature null
        room?.remoteView(context, userId)
    }

    // ─── PK battles ──────────────────────────────────────────────────────────

    /** Host: invite [userId] for [durationSec] (60..3600). */
    fun invitePk(userId: Long, durationSec: Int) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over) return
        val mine = session
        scope.launch {
            val r = Xani.calls.pkInvite(ui.roomId, userId, durationSec)
            if (mine != session) return@launch
            _notices.tryEmit(if (r.ok) LiveNotice("pk_sent") else LiveNotice(r.code.ifBlank { "failed" }, r.message))
        }
    }

    fun acceptPkInvite() {
        val inv = _state.value?.pkInvite ?: return
        val mine = session
        scope.launch {
            val r = Xani.calls.pkAccept(inv.id)
            if (mine != session) return@launch
            val data = r.value
            if (r.ok && data != null) {
                pkDismissed = null
                update { it.copy(pk = data.pk, pkInvite = null) }
                openPkWatch(_state.value?.roomId ?: 0L)
            } else if (!r.ok) {
                update { it.copy(pkInvite = null) }
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    /**
     * Random PK: one tap, the server pairs the host with an eligible
     * opponent (first accept wins) and kicks off the fixed 5-minute fight
     * that counts for the PK ranking ladder. The HTTP call parks until the
     * server resolves a match or its own deadline hits, so the phone just
     * waits for the ok/err. A cancel is wired separately to hang up the
     * wait if the host changes their mind.
     *
     * The notice code [onStart] fires immediately so the UI can swap the
     * CTA to a "pairing…" state without waiting for the whole round trip.
     */
    fun invitePkRandom(onStart: () -> Unit = {}, onFinish: () -> Unit = {}) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L || ui.over) return
        val mine = session
        onStart()
        scope.launch {
            val r = Xani.calls.pkRandom(ui.roomId)
            if (mine != session) return@launch
            onFinish()
            val data = r.value
            if (r.ok && data != null) {
                pkDismissed = null
                update { it.copy(pk = data.pk, pkInvite = null) }
                openPkWatch(_state.value?.roomId ?: 0L)
            } else if (!r.ok) {
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    fun cancelPkRandom() {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L) return
        val mine = session
        scope.launch {
            val r = Xani.calls.pkRandomCancel(ui.roomId)
            if (mine != session) return@launch
            if (!r.ok) {
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    fun declinePkInvite() {
        val inv = _state.value?.pkInvite ?: return
        update { it.copy(pkInvite = null) }
        scope.launch { Xani.calls.pkDecline(inv.id) }
    }

    /**
     * Stop the fight. Either side may: each host sends their own room id and
     * the server checks they are one of the two, so this works the same for
     * the inviter and the one who accepted. The result still shows for its
     * window afterwards, so this is not an end to the broadcast.
     */
    fun endPk() {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L) return
        val mine = session
        scope.launch {
            val r = Xani.calls.pkEnd(ui.roomId)
            // A refusal used to be silent, which read as a dead button.
            if (mine == session && !r.ok) {
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    fun rematchPk(durationSec: Int = 0) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L) return
        scope.launch {
            val r = Xani.calls.pkRematch(ui.roomId, durationSec)
            if (!r.ok) _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
        }
    }

    /**
     * The host said no to a rematch: fold the result card away and give the
     * broadcast its full frame back now, instead of sitting through the
     * result window. Local only — the server's window runs out on its own,
     * and the frame guard keeps this round's late frames (the opponent's
     * rematch vote, a score replay) from reopening the arena.
     */
    fun dismissPkResult() {
        val ui = _state.value ?: return
        val pk = ui.pk ?: return
        if (!pk.showingResult) return
        pkDismissed = pk.id to pk.round
        update { it.copy(pk = null) }
        dropPkWatch()
    }

    /**
     * Watch the opponent's room for the other half of the arena: a
     * subscribe-only seat the server mints, joined with no mic and no camera.
     *
     * Deliberately not the mirror image — publishing our own camera into their
     * room. That needs a second capture of the one camera on this phone, and
     * Android hands the sensor to the newest opener and takes it from the
     * older one: the host's own broadcast goes black and dies at its next
     * heartbeat, so one host ending the fight took the other's live with it.
     * One extra subscription costs nothing here; the SFU already has the
     * track. Idempotent, and a failure is not fatal — the half falls back to
     * the opponent's HLS, then their avatar.
     */
    private fun openPkWatch(roomId: Long) {
        // Score frames arrive several times a second during a fight and every
        // one of them asks for the seat: the room we already have, and the one
        // request still in flight, are both an answer.
        if (roomId == 0L || pkRoom != null || pkWatchPending) return
        val mine = session
        val gen = pkWatchGen
        pkWatchPending = true
        scope.launch {
            // First-accept crash on some devices: building a second LiveKit Room
            // in the same frame as the primary seat (or as PkArena first
            // composes) races EGL / TextureView init. One yield + a short
            // settle is enough; HLS already paints the other half until the
            // watch track lands. Second connect is warm and rarely hits it.
            yield()
            delay(PkWatchSettleMs)
            if (mine != session || gen != pkWatchGen) {
                pkWatchPending = false
                return@launch
            }
            val r = try { Xani.calls.pkWatchSeat(roomId) } finally { pkWatchPending = false }
            val sfu = r.value
            if (mine != session || gen != pkWatchGen) return@launch
            if (sfu == null || sfu.token.isBlank() || sfu.url.isBlank()) return@launch
            if (pkRoom != null) return@launch
            // A watch seat for *this* room would be a second LiveKit connection
            // under the same identity: the SFU kicks the first, the host's own
            // publisher drops, and the fight reads as "auto ended".
            if (sfu.room.isNotBlank() && sfu.room == seat?.room) return@launch
            // Resolved here, not at the call: a viewer can be told about the
            // fight before the primary seat has built the engine.
            val eng = engine ?: RtcEngineFactory.create(app)?.also { engine = it } ?: return@launch
            val joined = runFeature(null) {
                eng.joinRoom(
                    sfu.url,
                    sfu.token,
                    video = true,
                    publish = false,
                    listener = object : RtcRoom.Listener {
                        override fun onLink(link: RtcLink) = Unit
                        override fun onParticipants(userIds: List<Long>) = Unit
                        // The opponent's track landed (or went): re-key the
                        // arena's remote half. This room has no bearing on our
                        // own link, so nothing here reconnects or ends the live.
                        override fun onRemoteVideo(userId: Long, present: Boolean): Unit = post(mine) {
                            if (present) pkVideo += userId else pkVideo -= userId
                            update { it.copy(mediaRev = it.mediaRev + 1) }
                        }
                        // Their voice landing (or going) re-keys the arena the
                        // same way, so the HLS fallback mutes the moment the
                        // live audio takes over instead of doubling it.
                        override fun onRemoteAudio(userId: Long, present: Boolean): Unit = post(mine) {
                            val changed = if (present) pkAudio.add(userId) else pkAudio.remove(userId)
                            if (changed) update { it.copy(mediaRev = it.mediaRev + 1) }
                        }
                    },
                    secondary = true,
                )
            } ?: return@launch
            // Folded while the seat was connecting: this room was never
            // mounted, so it can close now without waiting for composition.
            if (mine != session || gen != pkWatchGen) {
                runFeature(Unit) { joined.close() }
                return@launch
            }
            pkRoom = joined
            applyPlaybackSilence()
        }
    }

    /**
     * The opponent's picture during a PK; null until their track lands, so the
     * half can fall back to their HLS instead of painting an empty renderer.
     * Their own room first; the primary room covers a peer that still
     * cross-publishes into ours (iOS, web).
     */
    fun pkRemoteView(context: Context, userId: Long): View? = runFeature(null) {
        when {
            userId == 0L -> null
            userId in pkVideo -> pkRoom?.remoteView(context, userId)
            // The arena's other half already mounts this room's host renderer.
            // Handing the same TextureView to a second surface is the viewer
            // join crash ("child already has a parent").
            userId == _state.value?.room?.hostId -> null
            userId in mainVideo -> room?.remoteView(context, userId)
            else -> null
        }
    }

    /** True while the PK watch room is playing [userId]'s live voice. */
    fun pkAudioLive(userId: Long): Boolean = userId in pkAudio

    /**
     * The opponent closed their live. Keep the arena on screen on a local
     * phase for [PkLeftHoldMs] so their half reads "left", then fold it away
     * and give this broadcast the full frame back. This room is untouched —
     * it keeps streaming until its own host ends it.
     */
    private fun holdPkLeft() {
        val pk = _state.value?.pk ?: return
        if (pk.opponentLeft) return
        update { it.copy(pk = pk.copy(phase = PkData.PhaseLeft)) }
        val mine = session
        pkLeftHold?.cancel()
        pkLeftHold = scope.launch {
            delay(PkLeftHoldMs)
            if (mine != session) return@launch
            update { if (it.pk?.opponentLeft == true) it.copy(pk = null) else it }
        }
    }

    /**
     * Drop the opponent watch seat after the arena is gone from composition.
     * [LiveSession.scope] is Main.immediate, so a launch there would close in
     * this frame while PkArena still holds the renderers. Queued Main + a
     * yield lets the next composition detach them first.
     */
    private fun dropPkWatch() {
        pkWatchGen++
        val doomed = pkRoom
        pkRoom = null
        pkVideo.clear()
        pkAudio.clear()
        if (doomed == null) return
        scope.launch(Dispatchers.Main) {
            yield()
            runFeature(Unit) { doomed.close() }
        }
    }

    /** Tear the watch seat down now — the whole live is going, not just the fight. */
    private fun closePkRoom() {
        pkWatchGen++
        pkRoom?.let { runFeature(Unit) { it.close() } }
        pkRoom = null
        pkVideo.clear()
        pkAudio.clear()
    }

    /** How long the arena stays up saying the opponent left. */
    private const val PkLeftHoldMs = 8_000L

    /**
     * How long the host's frozen frame may bridge a connection swap, whatever
     * happens. The normal exit is [onRemoteFirstFrame] firing on the new
     * room; this is the backstop for a host whose camera really is off, or a
     * swap that never completes — the viewer must see the truth eventually.
     */
    private const val FrozenHostMaxMs = 6_000L

    /** Settle before opening the PK watch seat (see [openPkWatch]). */
    private const val PkWatchSettleMs = 80L

    fun toggleCamera() {
        val ui = _state.value ?: return
        if (ui.role == LiveRole.Viewer) return
        if (ui.role == LiveRole.Guest && !ui.stage.guestCam) return
        val on = ui.cameraOff
        update { it.copy(cameraOff = !on) }
        // The host opened the camera rule after I sat down: the token behind
        // this connection cannot publish video, and the camera-capable door
        // from that regrant has been waiting for exactly this tap. Swap
        // connections now — the one moment a reconnect is the user's own ask.
        val held = pendingDoor
        if (on && ui.role == LiveRole.Guest && held != null) {
            pendingDoor = null
            doorCam = true
            room?.let { runFeature(Unit) { it.close() } }
            room = null
            join(held, publish = true, video = true)
        } else {
            room?.setVideoEnabled(on)
        }
        if (ui.roomId == 0L) return
        // Tell the room whose camera is on. Hosts need this so video live-time
        // can freeze while the camera is off. Co-hosts need it so every
        // device draws their tile instead of guessing from the host's rule.
        val mine = session
        scope.launch {
            val r = Xani.calls.stageCam(ui.roomId, on)
            if (mine != session) return@launch
            // A server that predates this endpoint answers 404 not_found
            // ("endpoint doesn't exist"). The camera itself is fine — only
            // the roster's cam dot is a guess there — so the tap must not be
            // rolled back or shouted about over a reconciliation call.
            if (r.statusCode == 404 && r.code == "not_found") return@launch
            // Refused (the host closed the door between the tap and the
            // call): put the real track back off, or the SFU drops it and the
            // tile shows a camera nobody is publishing.
            if (!r.ok && on) {
                update { it.copy(cameraOff = true) }
                room?.setVideoEnabled(false)
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    fun switchCamera() = room?.switchCamera() ?: Unit

    /**
     * Publish mic (and camera in a video room) again to match the UI state.
     * A viewer promoted to guest joins the SFU before the runtime permission
     * prompt has been answered — LiveKit's enable then fails and the seat is
     * a silent, black tile. The screen calls this once the grant lands.
     */
    fun republish() {
        val ui = _state.value ?: return
        if (ui.role == LiveRole.Viewer || ui.over) return
        val r = room ?: return
        r.setMuted(ui.muted)
        val camAllowed = ui.role == LiveRole.Host || ui.stage.guestCam
        if (ui.room.kind == "video" && camAllowed) r.setVideoEnabled(!ui.cameraOff)
    }

    /** Host invites a viewer up as a guest (they get `live_guest` with an SFU seat). */
    fun inviteGuest(userId: Long) {
        val ui = _state.value ?: return
        if (ui.role != LiveRole.Host || ui.roomId == 0L) return
        scope.launch { Xani.calls.liveGuest(ui.roomId, userId) }
    }

    /**
     * Send a chat line. Optimistic: the bubble appears now and settles when
     * the server echoes the same [clientId]. Empty / over-cap text is ignored.
     * [to] is the first person the text @mentions (if any); it rides the same
     * field an aimed sticker uses, so nothing changes on the wire.
     */
    fun sendChat(text: String, to: LivePersonData? = null) = sendLine(text, sticker = null, to = to)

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
        // My worn frame and badge dress the optimistic bubble; the server echo
        // settles the line with the same values, so nothing flickers.
        val myFrame = FrameStore.frames.value[ProfileStore.currentUserId]
        val myBadge = FrameStore.badges.value[ProfileStore.currentUserId]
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
                frameUrl = myFrame?.url.orEmpty(),
                frameMime = myFrame?.mime.orEmpty(),
                badgeUrl = myBadge?.url.orEmpty(),
                badgeMime = myBadge?.mime.orEmpty(),
                gender = me.gender.wire(),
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
                if (r.code == "live_muted") _notices.tryEmit(LiveNotice("chat_muted"))
            }
        }
    }

    /**
     * Someone walked in: one "entered" line in chat for the whole room. Fed by
     * the server's enter chat line AND the live_enter frame (an older server
     * may only send the latter), so the newest copy replaces any earlier line
     * for the same person instead of stacking duplicates.
     */
    private fun noteEnter(user: LivePersonData, roomId: Long, atMs: Long) {
        if (user.id == 0L || roomId == 0L) return
        val ui = _state.value ?: return
        if (ui.roomId != roomId) return
        val at = if (atMs > 0) atMs else System.currentTimeMillis()
        val line = LiveChatData(
            // Negative = provisional (the server's copy replaces it); the user
            // bits keep two same-millisecond arrivals from sharing a list key.
            id = -((at shl 10) or (user.id and 1023L)).coerceAtLeast(1L),
            roomId = roomId,
            clientId = "",
            user = user,
            text = "",
            atMs = at,
            event = "enter",
        )
        update {
            val rest = it.chat.filterNot { m -> m.event == "enter" && m.user.id == user.id }
            it.copy(chat = (rest + line).takeLast(LiveUi.ChatCap))
        }
    }

    /**
     * "I entered the room", built locally at join. Negative id: it can never
     * collide with a server line, and marks it as the provisional copy the
     * streamed one (with my gifting level on it) is allowed to replace.
     */
    private fun selfEnterLine(roomId: Long, role: String = "viewer"): LiveChatData {
        val me = ProfileStore.state.value
        val myFrame = FrameStore.frames.value[ProfileStore.currentUserId]
        val myBadge = FrameStore.badges.value[ProfileStore.currentUserId]
        return LiveChatData(
            id = -System.currentTimeMillis(),
            roomId = roomId,
            clientId = "",
            user = LivePersonData(
                id = ProfileStore.currentUserId,
                username = me.username,
                fullName = me.displayName,
                avatarUrl = me.avatarUrl,
                role = role,
                frameUrl = myFrame?.url.orEmpty(),
                frameMime = myFrame?.mime.orEmpty(),
                badgeUrl = myBadge?.url.orEmpty(),
                badgeMime = myBadge?.mime.orEmpty(),
                gender = me.gender.wire(),
            ),
            text = "",
            atMs = System.currentTimeMillis(),
            event = "enter",
        )
    }

    fun localView(context: Context): View? = runFeature(null) { room?.localView(context) }

    /** Host's stream for SFU viewers/guests; null on the HLS path. */
    fun hostView(context: Context): View? = runFeature(null) {
        val hostId = _state.value?.room?.hostId ?: return@runFeature null
        if (hostId == 0L) return@runFeature null
        room?.remoteView(context, hostId)
    }

    /**
     * The outgoing room's last frame of the host, mid connection-swap (see
     * [frozenHost]). The surface draws this over [hostView] until the new
     * room's renderer has actually painted, instead of the two trading places
     * on a guess — the new renderer must stay attached to decode at all, so
     * both exist on screen at once for that short overlap.
     */
    fun frozenHostView(): View? = frozenHost?.view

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
            is CallEvent.LiveKeepOpen -> if (e.roomId == ui.roomId) {
                val allowed = keepOpenAllowedFrom(e.keepOpenRoleIds)
                update {
                    it.copy(
                        keepOpen = e.keepOpen,
                        keepOpenAllowed = if (it.role == LiveRole.Host) allowed else it.keepOpenAllowed,
                        room = it.room.copy(keepOpen = e.keepOpen, hostParked = e.hostParked),
                    )
                }
                if (e.hostParked && ui.role == LiveRole.Host && !ui.over) {
                    parkLeave()
                }
            }
            is CallEvent.LiveChat -> if (e.message.roomId == ui.roomId) {
                update {
                    // The server's enter line supersedes any provisional copy
                    // (my own worded at join, or one synthesized off the
                    // live_enter frame), so nobody's arrival prints twice.
                    val base = if (e.message.event == "enter") {
                        it.chat.filterNot { m -> m.event == "enter" && m.user.id == e.message.user.id }
                    } else it.chat
                    it.copy(chat = base.settle(e.message))
                }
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
            is CallEvent.LiveGuest -> if (e.roomId == ui.roomId) {
                when {
                    // Keep-open host returned to the host seat (RequestStage path).
                    e.hostResume && (ui.role == LiveRole.Viewer || ui.role == LiveRole.Guest) ->
                        goUp(e.sfu, e.seat, asHost = true)
                    // Promoted (accepted or invited): swap the viewer seat for a publishing one.
                    ui.role == LiveRole.Viewer && !e.regrant -> goUp(e.sfu, e.seat)
                    ui.role == LiveRole.Guest && e.regrant -> regrant(e.sfu, e.guestCam)
                    else -> Unit
                }
            }
            is CallEvent.LiveStageRequest -> if (e.roomId == ui.roomId && ui.role == LiveRole.Host) update {
                val rest = it.requests.filterNot { q -> q.user.id == e.user.id }
                it.copy(
                    requests = if (e.op == "remove") rest else (rest + StageRequestData(e.user, e.atMs)).takeLast(LiveUi.RequestCap),
                )
            }
            is CallEvent.LiveStageDenied -> if (e.roomId == ui.roomId) {
                update { it.copy(requested = false) }
                _notices.tryEmit(LiveNotice("stage_denied"))
            }
            is CallEvent.LiveStageOff -> if (e.roomId == ui.roomId && ui.role == LiveRole.Guest) {
                stepDown(e.sfu, if (leavingStage) "left" else e.reason)
            }
            is CallEvent.LivePkInvite -> {
                when (e.invite.op) {
                    // Invitee side: the inviter withdrew or the clock ran out.
                    "remove" -> update {
                        if (it.pkInvite?.id == e.invite.id) it.copy(pkInvite = null) else it
                    }
                    // Inviter side: the answer (or the lack of one).
                    "declined" -> if (ui.role == LiveRole.Host) _notices.tryEmit(LiveNotice("pk_declined"))
                    "expired" -> if (ui.role == LiveRole.Host) _notices.tryEmit(LiveNotice("pk_expired"))
                    else -> if (!ui.over && ui.pk == null) update { it.copy(pkInvite = e.invite) }
                }
            }
            is CallEvent.LivePkStart -> if (ui.role == LiveRole.Host) {
                pkDismissed = null
                update { it.copy(pk = e.start.pk, pkInvite = null) }
                openPkWatch(ui.roomId)
            }
            // A moderator showed me the door: the room ends for this device
            // with its own reason, so the surface says so instead of "host ended".
            is CallEvent.LiveKicked -> if (e.roomId == ui.roomId && ui.role != LiveRole.Host && !ui.over) {
                stopMedia()
                update { it.copy(phase = LivePhase.Ended, endReason = e.reason.ifBlank { "kicked" }, hostAway = false) }
                _notices.tryEmit(LiveNotice(e.reason.ifBlank { "kicked" }))
            }
            is CallEvent.LiveMuted -> if (e.roomId == ui.roomId) {
                update { it.copy(mutedUntilMs = e.untilMs) }
                _notices.tryEmit(LiveNotice(if (e.untilMs > 0) "chat_muted" else "chat_unmuted"))
            }
            is CallEvent.LiveMods -> if (e.roomId == ui.roomId) {
                update { it.copy(mods = if (e.mod) it.mods + e.user.id else it.mods - e.user.id) }
                if (e.user.id == ProfileStore.currentUserId) _notices.tryEmit(LiveNotice(if (e.mod) "made_mod" else "mod_removed"))
            }
            // Entrances arrive on the per-user stream (the room fanout targets
            // each person's own channel), so this is where everyone — including
            // the person walking in — actually hears about them. A frame for
            // this room OR one landing while the room id is still unknown (the
            // join/start reply in flight — the host's own entrance on go-live
            // races the start reply) is buffered; the overlay filters by room.
            is CallEvent.LiveEnter -> {
                if (e.enter.entranceUrl.isNotEmpty() &&
                    (ui.roomId == 0L || e.enter.roomId == ui.roomId)
                ) {
                    _entrances.tryEmit(e.enter)
                }
                // The same frame also words the arrival in chat; noteEnter
                // replaces any copy the room stream already delivered.
                noteEnter(e.enter.user, e.enter.roomId, e.enter.atMs)
            }
            else -> Unit
        }
    }

    // ─── hearts · reactions · moderation ─────────────────────────────────────

    private var likePending = 0
    private var likeFlush: Job? = null
    private var likeLineRoom = 0L
    private var likeLineAtMs = 0L

    /**
     * One heart tapped. Taps are batched: the first starts a short timer,
     * every tap until it fires adds one, then a single request carries the
     * count. The room sees them as one frame; my own screen already floated
     * each heart the moment the finger landed.
     */
    fun like() {
        val ui = _state.value ?: return
        if (ui.over || ui.roomId == 0L) return
        likePending++
        update { it.copy(likes = it.likes + 1) }
        ownLikeLine(ui)
        if (likeFlush?.isActive == true) return
        val mine = session
        val roomId = ui.roomId
        likeFlush = scope.launch {
            delay(700)
            val n = likePending
            likePending = 0
            if (n <= 0 || mine != session) return@launch
            val r = Xani.calls.like(roomId, n)
            if (mine != session) return@launch
            r.value?.let { total -> update { if (total > it.likes) it.copy(likes = total) else it } }
        }
    }

    /**
     * My own "liked the LIVE" line in the comment lane, drawn the moment the
     * finger lands: the server fans the same system line to everyone else and
     * skips me, so one tap puts one line on every screen without a round-trip.
     * Same one-line-a-minute gap per person as the server keeps, so a tap
     * storm stays a single line.
     */
    private fun ownLikeLine(ui: LiveUi) {
        val now = System.currentTimeMillis()
        if (ui.roomId != likeLineRoom) {
            likeLineRoom = ui.roomId
            likeLineAtMs = 0L
        }
        if (now - likeLineAtMs < 60_000L) return
        likeLineAtMs = now
        val me = ProfileStore.state.value
        val myFrame = FrameStore.frames.value[ProfileStore.currentUserId]
        val myBadge = FrameStore.badges.value[ProfileStore.currentUserId]
        val line = LiveChatData(
            // Local-only line: negative, so it never collides with a server id.
            id = -now,
            roomId = ui.roomId,
            clientId = "",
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
                frameUrl = myFrame?.url.orEmpty(),
                frameMime = myFrame?.mime.orEmpty(),
                badgeUrl = myBadge?.url.orEmpty(),
                badgeMime = myBadge?.mime.orEmpty(),
            ),
            text = "",
            atMs = now,
            event = "like",
        )
        update { it.copy(chat = (it.chat + line).takeLast(LiveUi.ChatCap)) }
    }

    /** Put [emoji] on chat line [line] for everyone (tap the same one again to take it off). */
    fun reactChat(line: LiveChatData, emoji: String) {
        val ui = _state.value ?: return
        if (ui.over || ui.roomId == 0L || line.id == 0L || emoji.isEmpty()) return
        if (ui.chatMuted) { _notices.tryEmit(LiveNotice("chat_muted")); return }
        val remove = line.myReaction == emoji
        update { it.copy(chat = it.chat.react(line.id, emoji, add = !remove, mine = true)) }
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            val r = Xani.calls.reactChat(roomId, line.id, emoji, remove)
            if (mine != session) return@launch
            if (!r.ok) {
                update { it.copy(chat = it.chat.react(line.id, emoji, add = remove, mine = true)) }
                _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            }
        }
    }

    /**
     * Host or moderator: [action] mute | unmute | block | unblock | kick on
     * [userId], [minutes] for the timed ones. The server answers with the
     * moment it lifts; the room learns through its own frames.
     */
    fun moderate(userId: Long, action: String, minutes: Int = 0, then: (ok: Boolean, untilMs: Long) -> Unit = { _, _ -> }) {
        val ui = _state.value ?: return
        if (ui.over || ui.roomId == 0L || !ui.canModerate || userId == 0L) return
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            val r = Xani.calls.moderate(roomId, userId, action, minutes)
            if (mine != session) return@launch
            if (!r.ok) _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            else _notices.tryEmit(LiveNotice("mod_$action"))
            then(r.ok, r.value ?: 0L)
        }
    }

    /** Host: make [userId] a moderator for [days] (≤ 0 removes). */
    fun setModerator(userId: Long, days: Int, then: (ok: Boolean) -> Unit = {}) {
        val ui = _state.value ?: return
        if (ui.over || ui.roomId == 0L || ui.role != LiveRole.Host || userId == 0L) return
        val mine = session
        val roomId = ui.roomId
        scope.launch {
            val r = Xani.calls.setModerator(roomId, userId, days)
            if (mine != session) return@launch
            if (!r.ok) _notices.tryEmit(LiveNotice(r.code.ifBlank { "failed" }, r.message))
            else update { it.copy(mods = if (days > 0) it.mods + userId else it.mods - userId) }
            then(r.ok)
        }
    }

    /** Host / moderator: the current moderator list, or null when refused. */
    suspend fun moderators(): List<LiveModeratorData>? {
        val ui = _state.value ?: return null
        if (ui.roomId == 0L) return null
        val r = Xani.calls.moderators(ui.roomId)
        val items = r.value ?: return null
        update { it.copy(mods = items.map { m -> m.user.id }.toSet()) }
        return items
    }

    /**
     * Host / moderator: who was blocked or removed in this live, or null when
     * refused (or the server predates the endpoint — the sheet shows nothing
     * rather than an error).
     */
    suspend fun sessionBans(): List<LiveBannedData>? {
        val ui = _state.value ?: return null
        if (ui.roomId == 0L) return null
        return Xani.calls.sessionBans(ui.roomId).value
    }

    /**
     * The Live tab is on screen: build the engine now, while the user is
     * still choosing a room. On a cold start the factory, native libraries
     * and GPU context take longer than the join request on a low-end phone,
     * and join() then built them on Main before the first frame could show.
     * The engine lives for the process once built, so this only moves the
     * cost to a moment nobody is waiting on.
     */
    fun prewarm() {
        if (!attached) return
        warmEngine()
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
        // Fold the previous primary seat first: two connections under the same
        // identity in one LiveKit room kick each other, and the kicked room's
        // Closed event used to schedule a rejoin that then kicked the live one
        // — the PK "auto ended" the host never asked for.
        val previous = room
        if (previous != null) {
            room = null
            runFeature(Unit) { previous.close() }
        }
        mainVideo.clear()
        val mine = session
        val holder = arrayOfNulls<RtcRoom>(1)
        val created = runFeature(null) {
            eng.joinRoom(sfu.url, sfu.token, video, publish, object : RtcRoom.Listener {
                // Qualified on purpose: an unqualified `onLink` here is this listener's
                // own override, and post{} would recurse on Main until the ANR dialog.
                // Stale rooms (the one we just closed, a PK watch) must not
                // drive this session's link — their Closed is not our live ending.
                override fun onLink(link: RtcLink): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    this@LiveSession.onLink(link)
                }
                override fun onParticipants(userIds: List<Long>) = Unit
                override fun onRemoteVideo(userId: Long, present: Boolean): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    // Any remote track change re-keys the renderers. The old
                    // host-only filter raced the join: the track event could
                    // land before the room told us who the host is, nothing
                    // bumped afterwards, and the viewer stared at black.
                    if (present) mainVideo += userId else mainVideo -= userId
                    update { it.copy(mediaRev = it.mediaRev + 1) }
                }
                // The swapped-in room has actually painted the host's first
                // frame: the frozen one from the old room has done its job.
                override fun onRemoteFirstFrame(userId: Long): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    if (frozenHost != null && userId == _state.value?.room?.hostId) releaseHostFrame()
                }
                // Our own camera went live. The bridge preview has already given
                // the sensor up by now, so this is the moment the host's renderer
                // exists — re-key or they keep watching the handover gap.
                override fun onLocalVideo(): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    update { it.copy(mediaRev = it.mediaRev + 1) }
                }
                override fun onBgmFailed(): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    dropMusic()
                    _notices.tryEmit(LiveNotice("music_failed"))
                }
                override fun onBgmEnded(): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    dropMusic()
                }
                // Who is talking — the audio room's seat waves, host included.
                override fun onActiveSpeakers(userIds: Set<Long>): Unit = post(mine) {
                    if (room !== holder[0]) return@post
                    update { if (it.speaking == userIds) it else it.copy(speaking = userIds) }
                }
            })
        }
        holder[0] = created
        room = created
        if (room == null) { fail("failed"); return }
        // Fresh SFU seat: re-apply local silence (viewer backgrounded, or
        // Double Mute still on from before the reconnect).
        applyPlaybackSilence()
        applyMusicToRoom()
        update { it.copy(mediaRev = it.mediaRev + 1) }
    }

    private fun onLink(link: RtcLink) {
        val ui = _state.value ?: return
        if (ui.over) return
        when (link) {
            RtcLink.Connected -> {
                lostAtMs = 0L
                rejoin?.cancel(); rejoin = null
                graceWatch?.cancel(); graceWatch = null
                update { it.copy(phase = LivePhase.Live) }
            }
            RtcLink.Disconnected -> {
                // Seat swap / leave-open already set Connecting and cleared the
                // room — do not flash the top network banner over that.
                if (room == null || ui.phase == LivePhase.Connecting) return
                // SDK is resuming itself (LiveKit Reconnecting). Show the banner
                // and arm grace — without a watchdog this hung forever when the
                // vendor never reached Failed/Closed.
                if (lostAtMs == 0L) lostAtMs = SystemClock.elapsedRealtime()
                update { it.copy(phase = LivePhase.Reconnecting) }
                armGraceWatch()
            }
            RtcLink.Failed -> {
                if (room == null || ui.phase == LivePhase.Connecting) return
                // Terminal for this room object: rebuild with a fresh grant.
                if (lostAtMs == 0L) lostAtMs = SystemClock.elapsedRealtime()
                update { it.copy(phase = LivePhase.Reconnecting) }
                armGraceWatch()
                scheduleRejoin()
            }
            RtcLink.Closed -> {
                if (room == null || ui.phase == LivePhase.Connecting) return
                // The client gave up: remint + rebuild until grace closes.
                // Weak Wi-Fi is not an ending.
                if (lostAtMs == 0L) lostAtMs = SystemClock.elapsedRealtime()
                update { it.copy(phase = LivePhase.Reconnecting) }
                armGraceWatch()
                scheduleRejoin()
            }
            RtcLink.New, RtcLink.Connecting -> Unit
        }
    }

    /** Ends Reconnecting if the SDK never recovers and never emits Closed. */
    private fun armGraceWatch() {
        if (graceWatch?.isActive == true) return
        val mine = session
        val started = if (lostAtMs == 0L) {
            SystemClock.elapsedRealtime().also { lostAtMs = it }
        } else {
            lostAtMs
        }
        graceWatch = scope.launch {
            // Media flap budget: cap at 10 minutes even when hostGrace is hours
            // (sticky host). A stuck SDK must not show "Reconnecting…" all day.
            val budgetMs = graceSeconds.coerceIn(30, 600) * 1000L
            val left = budgetMs - (SystemClock.elapsedRealtime() - started)
            if (left > 0L) delay(left)
            if (mine != session) return@launch
            val ui = _state.value ?: return@launch
            if (ui.over || ui.phase != LivePhase.Reconnecting) return@launch
            finishReconnectLost(ui)
        }
    }

    private fun finishReconnectLost(ui: LiveUi) {
        if (ui.role == LiveRole.Host && ui.keepOpen && ui.keepOpenAllowed) parkLeave()
        else if (ui.role == LiveRole.Host) endLive("lost") else {
            stopMedia()
            update { it.copy(phase = LivePhase.Ended, endReason = "lost", hostAway = false) }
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
                // Same 10m media cap as [armGraceWatch]; hostGrace hours are for
                // heartbeat/sticky resume, not an infinite media remint loop.
                val budgetMs = graceSeconds.coerceIn(30, 600) * 1000L
                val down = SystemClock.elapsedRealtime() - lostAtMs
                if (down > budgetMs) {
                    finishReconnectLost(ui)
                    return@launch
                }
                delay(wait)
                if (mine != session) return@launch
                val next = refreshSeatForRejoin()
                if (next == null) {
                    finishReconnectLost(_state.value ?: ui)
                    return@launch
                }
                room?.let { runFeature(Unit) { it.close() } }
                room = null
                join(next, publish, video)
                // join() fires Connected (which cancels us) or Closed (which lets the loop continue).
                wait = (wait * 2).coerceAtMost(10_000L)
                delay(8_000L) // give the attempt time to settle before another
            }
        }
    }

    /**
     * Ask the server for a fresh SFU grant (host resume via sticky client_id,
     * viewer re-join). Falls back to the previous seat on a transport blip;
     * returns null when the live is gone so we stop looping.
     */
    private suspend fun refreshSeatForRejoin(): RoomJoinData? {
        val ui = _state.value ?: return seat
        val prev = seat
        return when (ui.role) {
            LiveRole.Host -> {
                val sticky = if (attached) LiveHostService.peekSticky(app) else LiveHostService.StickyHost()
                if (!sticky.present || sticky.clientId.isBlank()) return prev
                val r = Xani.calls.liveStart(
                    kind = sticky.kind.ifBlank { ui.room.kind },
                    title = sticky.title.ifBlank { ui.room.title },
                    tint = sticky.tint.ifBlank { ui.room.tint },
                    coverUrl = sticky.coverUrl.ifBlank { ui.room.coverUrl },
                    audience = sticky.audience.ifBlank { ui.room.audience },
                    password = sticky.password,
                    seats = sticky.seats,
                    requests = sticky.requests,
                    clientId = sticky.clientId,
                )
                when {
                    r.ok && r.value != null -> r.value!!.sfu
                    else -> prev
                }
            }
            LiveRole.Viewer -> {
                val r = Xani.calls.liveJoin(ui.roomId)
                when {
                    r.ok && r.value?.sfu != null -> r.value!!.sfu
                    r.statusCode == 404 || r.statusCode == 410 ||
                        r.code == "live_ended" || r.code == "not_found" -> null
                    else -> prev
                }
            }
            // Guest seat remint is stage-specific; keep the door we have.
            LiveRole.Guest -> prev
        }
    }

    /**
     * Presence + clock sync. A missed beat is the network, not the end; the
     * server's grace decides that and says so with `live=false`.
     */
    private fun startHeartbeat(mine: Int, mode: String) {
        heartbeat?.cancel()
        heartbeat = scope.launch {
            // A beat the server never saw is silence on the ledger. After a
            // miss the next beat goes out in a few seconds, not a full
            // interval, so one dropped packet on a weak link does not cost
            // the host a split; a dead link backs off to the normal cadence.
            var wait = heartbeatSeconds * 1000L
            var misses = 0
            while (mine == session) {
                delay(wait)
                val ui = _state.value ?: return@launch
                if (mine != session || ui.over || ui.roomId == 0L) return@launch
                val r = Xani.calls.liveHeartbeat(
                    ui.roomId,
                    if (ui.role == LiveRole.Viewer) mode else "sfu",
                    muted = if (ui.role == LiveRole.Viewer) null else ui.muted,
                    cameraOff = if (ui.role == LiveRole.Viewer) null else ui.cameraOff,
                )
                if (mine != session) return@launch
                val data = r.value
                if (r.ok || !r.isTransport) {
                    misses = 0
                    wait = heartbeatSeconds * 1000L
                } else {
                    misses++
                    wait = if (misses <= QUICK_RETRIES) QUICK_RETRY_MS * misses else heartbeatSeconds * 1000L
                }
                when {
                    r.ok && data != null && !data.live -> {
                        stopMedia()
                        // Prefer the server's summary when the stream carries one;
                        // otherwise keep the clock we already synced so the end card
                        // still shows how long the live ran.
                        update {
                            if (it.over) it else {
                                val reason = data.reason.ifBlank {
                                    if (it.role == LiveRole.Host) "lost" else "host_ended"
                                }
                                it.copy(
                                    phase = LivePhase.Ended,
                                    endReason = reason,
                                    summary = it.summary ?: LiveSummaryData(
                                        roomId = it.roomId,
                                        durationSeconds = it.elapsedSeconds().toInt(),
                                        peakViewers = it.peakViewers.toInt(),
                                        totalJoins = 0,
                                        uniqueViewers = 0,
                                        reason = reason,
                                        verifiedMs = it.verifiedMs(),
                                        pausedMs = it.pausedMs,
                                    ),
                                    hostAway = false,
                                )
                            }
                        }
                        return@launch
                    }
                    r.ok && data != null -> update {
                        val allowed = if (it.role == LiveRole.Host) keepOpenAllowedFrom(data.keepOpenRoleIds) else it.keepOpenAllowed
                        it.synced(data.room).timed(data.time).copy(keepOpenAllowed = allowed, keepOpen = data.room.keepOpen)
                    }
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
        roomDiamonds = maxOf(roomDiamonds, room.giftDiamonds),
        peakViewers = maxOf(peakViewers, room.viewers, room.peakViewers),
        syncDurationSeconds = room.durationSeconds,
        syncAtMs = SystemClock.elapsedRealtime(),
        // Heartbeat carries host_away so a mid-gap join learns the same truth.
        hostAway = if (role == LiveRole.Host) false else room.hostAway,
        pk = room.pk ?: pk,
        keepOpen = room.keepOpen,
    )

    private fun keepOpenAllowedFrom(roleIds: List<Int>, fallback: Boolean = false): Boolean {
        val ids = if (fallback && roleIds.isEmpty()) MediaConfig.keepOpenRoleIds else roleIds
        return Xani.session.currentAccess.holdsAnyRole(ids)
    }

    /** A verified-time ack landed (host / co-host); viewers get none and keep null. */
    private fun LiveUi.timed(t: LiveTimeView?): LiveUi =
        if (t == null) this else copy(time = t, timeAtMs = SystemClock.elapsedRealtime())

    private const val QUICK_RETRIES = 3
    private const val QUICK_RETRY_MS = 2_500L

    private fun fail(reason: String, message: String = "") {
        teardown()
        update { it.copy(phase = LivePhase.Ended, endReason = reason, error = message, hostAway = false) }
    }

    /** Media and timers stop; the state stays so the surface can show why. */
    private fun stopMedia() {
        pendingDoor = null
        doorCam = false
        heartbeat?.cancel(); heartbeat = null
        rejoin?.cancel(); rejoin = null
        graceWatch?.cancel(); graceWatch = null
        roomStream?.cancel(); roomStream = null
        coinsFlush?.cancel(); coinsFlush = null
        coinsSeen.set(0L)
        diamondsSeen.set(0L)
        releaseHostFrame()
        musicUri = null
        update { it.copy(musicOn = false, musicTitle = "", musicPaused = false) }
        room?.let { runFeature(Unit) { it.close() } }
        room = null
        mainVideo.clear()
        closePkRoom()
        pkLeftHold?.cancel(); pkLeftHold = null
        seat = null
        lostAtMs = 0L
        satAtMs = 0L
        satUserId = 0L
        leavingStage = false
        // Ending on purpose: the next launch must not report an "app closed".
        if (attached) LiveHostService.clearHostingRoom(app)
    }

    private fun teardown() {
        session++
        ownEntranceRoom = 0L
        stopMedia()
        hold?.cancel(); hold = null
    }

    /**
     * Play this account's active entry once, through the same overlay that
     * plays a room entrance. Kind "entrance" is announced by the server, so
     * this only covers an entry the server stored under another kind (the
     * profile was wearing it as a frame). One shot per room session.
     */
    internal fun playOwnEntrance(roomId: Long) {
        if (roomId == 0L || ownEntranceRoom == roomId) return
        val ui = _state.value ?: return
        if (ui.over || (ui.roomId != 0L && ui.roomId != roomId)) return
        val wear = FrameStore.entranceWear() ?: return
        if (wear.serverAnnounced || wear.url.isEmpty()) return
        ownEntranceRoom = roomId
        val me = ProfileStore.state.value
        val id = ProfileStore.currentUserId
        val frame = FrameStore.frames.value[id]
        val frameUrl = frame?.url?.takeUnless { FrameStore.isEntranceAsset(it) }.orEmpty()
        val badge = FrameStore.badges.value[id]
        val role = when (ui.role) {
            LiveRole.Host -> "host"
            LiveRole.Guest -> "guest"
            LiveRole.Viewer -> "viewer"
        }
        _entrances.tryEmit(
            LiveEnterEvent(
                roomId = roomId,
                user = LivePersonData(
                    id = id,
                    username = me.username,
                    fullName = me.displayName,
                    avatarUrl = me.avatarUrl,
                    role = role,
                    frameUrl = frameUrl,
                    frameMime = if (frameUrl.isEmpty()) "" else frame?.mime.orEmpty(),
                    badgeUrl = badge?.url.orEmpty(),
                    badgeMime = badge?.mime.orEmpty(),
                ),
                entranceUrl = wear.url,
                entranceMime = wear.mime,
                durationMs = wear.durationMs,
                soundUrl = wear.soundKey,
                atMs = System.currentTimeMillis(),
                receivedAtMs = System.currentTimeMillis(),
            ),
        )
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

/**
 * Move one emoji on one line: count up or down, and remember mine. A line
 * this device never had (scrolled off, joined late) is left alone.
 */
private fun List<LiveChatData>.react(lineId: Long, emoji: String, add: Boolean, mine: Boolean): List<LiveChatData> {
    val i = indexOfFirst { it.id == lineId }
    if (i < 0) return this
    val line = this[i]
    val counts = line.reactions.toMutableMap()
    var my = line.myReaction
    if (mine) {
        // One reaction per person: swapping takes the old one off first.
        if (my.isNotEmpty() && my != emoji) counts[my] = ((counts[my] ?: 1) - 1).coerceAtLeast(0)
        my = if (add) emoji else ""
    }
    counts[emoji] = ((counts[emoji] ?: 0) + if (add) 1 else -1).coerceAtLeast(0)
    counts.entries.removeAll { it.value <= 0 }
    return toMutableList().also { it[i] = line.copy(reactions = counts, myReaction = my) }
}
