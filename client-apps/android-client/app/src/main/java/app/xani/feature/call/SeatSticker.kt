package app.xani.feature.call

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.semantics.clearAndSetSemantics
import app.xani.core.net.LiveChatData
import app.xani.core.net.StageData
import app.xani.core.net.StickerData
import app.xani.feature.social.AssetAnimation
import app.xani.ui.theme.rdp

/**
 * Stickers aimed at one person, landing on that person's audio seat.
 *
 * A sticker sent "to @ali" already produces a comment line everywhere
 * ([LiveChatLine] draws it); this plays the same picture on ali's seat for
 * three seconds so the room sees *who* it was for. Nothing new goes on the
 * wire: the trigger is the `sticker` + `to` a `live_chat` line already
 * carries.
 *
 * The grid must not pay for it. [AudioStage] publishes each seat's place
 * through [SeatBounds] in the layout phase — plain fields, no snapshot
 * state — and [SeatStickerLayer] reads them back inside a [graphicsLayer]
 * block, so a scroll moves the sticker with the seat without recomposing a
 * single seat. The whole effect is one [Animatable] per sticker and at most
 * [SeatHitCap] at a time.
 */

/** Three seconds on the seat, the same beat as a gift banner and a stage notice. */
private const val SeatHitMs = 3_000

/** Scale/fade in, then lift away as it fades — deliberate at both ends, never a pop. */
private const val SeatHitInMs = 220
private const val SeatHitOutMs = 320
private val SeatHitInFrac = SeatHitInMs / SeatHitMs.toFloat()
private val SeatHitOutFrac = SeatHitOutMs / SeatHitMs.toFloat()
private const val SeatHitEnterScale = 0.6f
private const val SeatHitExitScale = 1.1f

/**
 * How wide the sticker draws, in seat cells. Nearly two cells across: well
 * past the 72 dp it gets in a comment bubble, and still a third of a
 * six-column grid, so it reads as "this landed on *that* person".
 */
private const val SeatHitSpan = 1.8f

/** Nudged up off the cell's centre, onto the avatar ring rather than the name. */
private const val SeatHitLift = 0.14f

/** The widest a sticker ever draws; the layer scales down to the real cell. */
private const val SeatHitBox = 120

/** At most three seats lit at once, however hard the room taps. */
private const val SeatHitCap = 3

/** Sticker lines already handled, oldest evicted first. Well past the chat cap. */
private const val SeatHitSeenCap = 128

// ─── where the seats are ─────────────────────────────────────────────────────

/**
 * Seat rectangles in root coordinates: written by [AudioStage] every time it
 * is laid out, read by [SeatStickerLayer] in the draw phase.
 *
 * Deliberately *not* snapshot state. A scroll moves all 45 seats on every
 * frame; a snapshot write per seat per frame would invalidate whatever read
 * it and recompose the grid at 60 Hz. Each seat keeps one reused slot, so
 * scrolling allocates nothing, and the array is sized by
 * [StageData.AudioSeatMax] so the registry can never grow.
 */
@Stable
internal class SeatBounds {
    private class Slot {
        var left = 0f
        var top = 0f
        var width = 0f
        var height = 0f
    }

    private val slots = arrayOfNulls<Slot>(StageData.AudioSeatMax)

    // The window the stickers draw in — the overlay's own box, in root space.
    private var frameLeft = 0f
    private var frameTop = 0f
    private var frameWidth = 0f
    private var frameHeight = 0f

    /** Layout phase: seat [seat] now covers this rectangle of the root. */
    fun place(seat: Int, left: Float, top: Float, width: Int, height: Int) {
        if (seat < 0 || seat >= slots.size) return
        val slot = slots[seat] ?: Slot().also { slots[seat] = it }
        slot.left = left
        slot.top = top
        slot.width = width.toFloat()
        slot.height = height.toFloat()
    }

    /** Layout phase: where the overlay itself sits, so seats can be made local to it. */
    fun frame(left: Float, top: Float, width: Int, height: Int) {
        frameLeft = left
        frameTop = top
        frameWidth = width.toFloat()
        frameHeight = height.toFloat()
    }

    /**
     * Seat [seat]'s cell width in pixels, or 0 when the seat was never laid
     * out or its centre has scrolled out of the window. 0 means "draw
     * nothing" — which is also the answer for a stale coordinate, so the
     * caller never has to know the difference.
     */
    fun spanOf(seat: Int): Float {
        val s = slot(seat) ?: return 0f
        if (frameWidth <= 0f || frameHeight <= 0f) return 0f
        val cx = s.left + s.width / 2f - frameLeft
        val cy = s.top + s.height / 2f - frameTop
        if (cx < 0f || cx > frameWidth) return 0f
        if (cy < 0f || cy > frameHeight) return 0f
        return s.width
    }

    /** Seat centre in the overlay's own coordinates. Only meaningful once [spanOf] is > 0. */
    fun centerXOf(seat: Int): Float = slot(seat)?.let { it.left + it.width / 2f - frameLeft } ?: 0f

    fun centerYOf(seat: Int): Float = slot(seat)?.let { it.top + it.height / 2f - frameTop } ?: 0f

    /** The screen is going away: nothing here outlives it. */
    fun forget() {
        slots.fill(null)
        frameWidth = 0f
        frameHeight = 0f
    }

    private fun slot(seat: Int): Slot? {
        if (seat < 0 || seat >= slots.size) return null
        val s = slots[seat] ?: return null
        return if (s.width > 0f && s.height > 0f) s else null
    }
}

/**
 * Publishes this seat cell's place into [to]. A layout-phase callback that
 * writes plain fields: the grid never recomposes for it, and a room with no
 * overlay (null) pays nothing.
 */
internal fun Modifier.publishSeatBounds(to: SeatBounds?, seat: Int): Modifier =
    if (to == null) this else onGloballyPositioned { c ->
        val p = c.positionInRoot()
        to.place(seat, p.x, p.y, c.size.width, c.size.height)
    }

// ─── what is playing ─────────────────────────────────────────────────────────

/** One sticker on its way to one seat. [playId] is what Compose keys the animation on. */
internal class SeatStickerHit(
    val playId: Int,
    val seat: Int,
    val url: String,
    val mime: String,
)

/**
 * Which seats are lit, and the registry they are drawn against.
 *
 * Follows [LiveSession] itself, so neither screen holds a queue. Three
 * things are guarded here:
 *
 *  - **No replay.** The first snapshot of a room only primes [seen]: opening
 *    the screen, rotating it, or coming back from the background finds a
 *    comment list full of old stickers and plays none of them.
 *  - **No double-fire.** A sender's own sticker is an optimistic row
 *    (`id = 0`) that the REST echo later replaces with a real id;
 *    `clientId` is the same on both, so the sender sees exactly one
 *    animation — and so does everyone else, whose streamed copy carries the
 *    same `clientId`.
 *  - **Bounds.** At most [SeatHitCap] animations, one per seat, [seen]
 *    evicting its oldest past [SeatHitSeenCap]. A spam-tapping user or a
 *    reconnect storm replaces instead of stacking.
 */
@Stable
internal class SeatStickerState {
    val bounds = SeatBounds()
    val playing = mutableStateListOf<SeatStickerHit>()

    private val seen = LinkedHashSet<String>()
    private var lastChat: List<LiveChatData>? = null
    private var roomId = 0L
    private var seq = 0

    /** Every room snapshot passes here; null (or another room) stands everything down. */
    fun onRoom(ui: LiveUi?) {
        if (ui == null || ui.roomId == 0L) {
            if (roomId != 0L || playing.isNotEmpty()) reset(0L)
            return
        }
        if (ui.roomId != roomId) {
            // New room: everything already in the comment list is history.
            reset(ui.roomId)
            ui.chat.forEach { line -> if (aimedSticker(line) != null) mark(line) }
            lastChat = ui.chat
            return
        }
        val chat = ui.chat
        // The list is replaced wholesale when it changes, so the same
        // reference means nothing was said since the last snapshot — and a
        // room emits plenty of snapshots that are not chat.
        if (chat === lastChat) return
        lastChat = chat
        for (line in chat) {
            val sticker = aimedSticker(line) ?: continue
            val to = line.to ?: continue
            if (!mark(line)) continue
            // Not on a seat (a viewer, or a room that is not audio): the
            // comment line is the whole of it. Marked all the same, so it
            // cannot fire later if they sit down.
            val seat = ui.stage.member(to.id)?.seat ?: continue
            land(seat, sticker)
        }
    }

    /** The animation finished (or was replaced): let its [Animatable] go. */
    fun finish(hit: SeatStickerHit) {
        playing.remove(hit)
    }

    /** The screen is closing: no list, no coroutine, no registry left behind. */
    fun clear() {
        reset(0L)
        bounds.forget()
    }

    private fun land(seat: Int, sticker: StickerData) {
        // A second sticker on the same seat replaces the one playing there —
        // two animations on one 50 dp circle is noise, not emphasis.
        val same = playing.indexOfFirst { it.seat == seat }
        if (same >= 0) playing.removeAt(same)
        // Still too many seats lit: the oldest yields. Its comment line has
        // already been seen, and the room would rather stay at 60 fps.
        while (playing.size >= SeatHitCap) playing.removeAt(0)
        seq += 1
        playing.add(SeatStickerHit(seq, seat, sticker.imageUrl, sticker.imageMime))
    }

    /** True the first time this line is offered; false for its echo or a rescan. */
    private fun mark(line: LiveChatData): Boolean {
        val key = if (line.clientId.isNotEmpty()) line.clientId else "#${line.id}"
        if (!seen.add(key)) return false
        if (seen.size > SeatHitSeenCap) {
            val oldest = seen.iterator()
            oldest.next()
            oldest.remove()
        }
        return true
    }

    private fun reset(id: Long) {
        roomId = id
        playing.clear()
        seen.clear()
        lastChat = null
    }

    /** A plain sticker aimed at somebody — never a gift or an enter/leave line. */
    private fun aimedSticker(line: LiveChatData): StickerData? {
        if (line.event.isNotEmpty() || line.to == null) return null
        return line.sticker?.takeIf { it.imageUrl.isNotEmpty() }
    }
}

/**
 * Seat-sticker state for an audio room. [roomId] keeps a screen that is
 * composed but not watching this room (a neighbour in the viewer pager)
 * from reacting to it; 0 means "whichever room the session is in", which is
 * what the host's own screen wants.
 */
@Composable
internal fun rememberSeatStickers(roomId: Long = 0L): SeatStickerState {
    val state = remember { SeatStickerState() }
    LaunchedEffect(state, roomId) {
        LiveSession.state.collect { ui ->
            state.onRoom(ui?.takeIf { roomId == 0L || it.roomId == roomId })
        }
    }
    DisposableEffect(state) { onDispose { state.clear() } }
    return state
}

// ─── the layer ───────────────────────────────────────────────────────────────

/**
 * The stickers themselves, over the seat grid. Put it in the same `Box` as
 * [AudioStage] with `Modifier.matchParentSize()` and hand both the same
 * [SeatStickerState], so the registry and the drawing share one coordinate
 * space.
 *
 * Takes no pointer input — a tap still reaches the seat underneath — and is
 * decorative to a screen reader: the comment line the same sticker produced
 * is what gets read out.
 */
@Composable
internal fun SeatStickerLayer(state: SeatStickerState, modifier: Modifier = Modifier) {
    val bounds = state.bounds
    Box(
        modifier
            .onGloballyPositioned { c ->
                val p = c.positionInRoot()
                bounds.frame(p.x, p.y, c.size.width, c.size.height)
            }
            .clearAndSetSemantics { },
    ) {
        state.playing.forEach { hit ->
            key(hit.playId) {
                SeatStickerPlay(hit, bounds, onDone = { state.finish(hit) })
            }
        }
    }
}

/**
 * One sticker, three seconds, one [Animatable] — the same shape as a
 * floating heart. The clock runs linearly over the whole life and is read
 * only inside [graphicsLayer], which is why the sticker can follow a
 * scrolling seat every frame without the grid (or this composable)
 * recomposing once. Scale and fade are eased off that clock; the easing is
 * [FastOutSlowInEasing], as everywhere else in the room.
 */
@Composable
private fun SeatStickerPlay(hit: SeatStickerHit, bounds: SeatBounds, onDone: () -> Unit) {
    val clock = remember(hit.playId) { Animatable(0f) }
    LaunchedEffect(hit.playId) {
        clock.animateTo(1f, tween(SeatHitMs, easing = LinearEasing))
        onDone()
    }
    Box(
        Modifier
            .size(rdp(SeatHitBox))
            .graphicsLayer {
                // The clock is read first, always: it is the only animated
                // state this block observes, and skipping the read would
                // stop the layer being invalidated — a seat that scrolled
                // back into view would never come back.
                val p = clock.value
                // Where the seat is *this frame*: the grid scrolls under us,
                // and a seat that scrolled out of the window (or was never
                // laid out) reports 0 — nothing is drawn, and never at a
                // stale coordinate.
                val span = bounds.spanOf(hit.seat)
                if (span <= 0f || size.width <= 0f || size.height <= 0f) {
                    alpha = 0f
                    return@graphicsLayer
                }
                val entered = FastOutSlowInEasing.transform((p / SeatHitInFrac).coerceIn(0f, 1f))
                val leaving = FastOutSlowInEasing.transform(
                    ((p - 1f + SeatHitOutFrac) / SeatHitOutFrac).coerceIn(0f, 1f),
                )
                // Grows in, holds at 1, lifts away as it fades.
                val life = SeatHitEnterScale +
                    (1f - SeatHitEnterScale) * entered +
                    (SeatHitExitScale - 1f) * leaving
                // Draw at the cell's size whatever the column count or the
                // screen: the box is the widest case, scaled down to fit.
                val fit = span * SeatHitSpan / size.width
                translationX = bounds.centerXOf(hit.seat) - size.width / 2f
                translationY = bounds.centerYOf(hit.seat) - size.height / 2f - span * SeatHitLift
                scaleX = fit * life
                scaleY = fit * life
                alpha = entered * (1f - leaving)
            },
    ) {
        AssetAnimation(hit.url, hit.mime, Modifier.fillMaxSize(), maxEdge = 480)
    }
}
