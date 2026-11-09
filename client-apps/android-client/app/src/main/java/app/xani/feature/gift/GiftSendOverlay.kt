package app.xani.feature.gift

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import app.xani.core.media.ImageLoader
import app.xani.core.net.LiveGiftEvent
import app.xani.core.net.LivePersonData
import app.xani.core.net.MediaConfig
import app.xani.feature.call.LiveSession
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.util.concurrent.atomic.AtomicInteger
import kotlin.math.abs

/**
 * Normal gifts, as the dashboard's artwork: one strip across the top of the
 * room carrying the sender's photo, the receiver's photo and the gift's
 * listing picture composited into the uploaded animation, with each name in
 * its own slot and a short line above.
 *
 * This REPLACES today's gift banner for the gifts it plays — never both, so a
 * gift is announced once. Whenever it cannot play (no frame, switched off, a
 * file that will not decode, artwork whose two face slots cannot be told
 * apart, or photos still on the wire when the strip's turn comes) the plain
 * banner runs exactly as it always has, so a gift is never invisible. The
 * hand-off both ways is [GiftSendStrip].
 *
 * A gift that also won the random draw is a lucky win: it keeps
 * [GiftLuckyWinOverlay] and never reaches here (the server omits the frame on
 * it, and [GiftSendStrip.claims] refuses it anyway).
 */

/** How many strips may wait. Six × ~5 s is already half a minute behind. */
private const val STRIP_QUEUE_CAP = 6

/** A repeat inside this window is the same streak — one strip, counting up. */
private const val STRIP_COMBO_MS = 3_000L

/** The hold is the artwork's own length, clamped so no upload owns the lane. */
private const val STRIP_MIN_MS = 2_500L
private const val STRIP_MAX_MS = 8_000L
private const val STRIP_EXIT_MS = 240L
private const val STRIP_GAP_MS = 150L

/**
 * An animation that has not decoded by now has missed its moment: the plain
 * gift banner runs instead and the next gift in the room animates.
 */
private const val STRIP_DECODE_MS = 1_200L

/**
 * How long the three pictures may take. All three were prefetched when the
 * gift arrived, so this is almost always a cache read; a phone still waiting
 * shows the plain banner rather than a strip with holes in it.
 */
private const val STRIP_SLOT_READY_MS = 1_500L

/** Injected pictures are square. The slots are ~110 px on a 1080 phone. */
private const val STRIP_SLOT_PX = 256

/** Faces are round; the gift keeps the artwork's soft corners. */
private const val STRIP_FACE_CORNER = 0.5f
private const val STRIP_GIFT_CORNER = 0.22f

/** Names are short by design — the artwork's slots are narrow. */
private const val STRIP_NAME_MAX = 10

/** Sprite keys to look for when the dashboard has not mapped the slots. */
private val STRIP_FACE_WORDS = arrayOf("avatar", "head", "face", "photo", "profile")
private val STRIP_GIFT_WORDS = arrayOf("gift", "icon", "listing", "item")
private val STRIP_NAME_WORDS = arrayOf("name", "nama", "nick")

/**
 * How the artwork names its two sides. A word anywhere, or the designer's
 * A/B suffix (`…-2A` is the sender, `…-2B` the receiver). Both faces must
 * resolve to different sprites or nothing is drawn: putting the sender's
 * photo where the receiver belongs is worse than showing the plain banner.
 */
private val STRIP_SENDER_WORDS = arrayOf("sender", "_from", "-from")
private val STRIP_SENDER_SUFFIX = arrayOf("2a", "-a", "_a")
private val STRIP_RECEIVER_WORDS = arrayOf("receiver", "recv", "_to", "-to")
private val STRIP_RECEIVER_SUFFIX = arrayOf("2b", "-b", "_b")

/**
 * Who announces a normal gift: this strip, or the banner that always did.
 *
 * Both surfaces ask [claims] about the same frame, so exactly one of them
 * renders and neither has to know the other's timing. When the strip claims a
 * gift and then cannot play it, [release] hands it back and the banner runs.
 *
 * Everything held here is a single value or a capped set: one app has one
 * dashboard frame at a time.
 */
internal object GiftSendStrip {
    /** Rooms with the overlay on screen. Nothing is claimed when none are. */
    private val mounted = AtomicInteger(0)

    /**
     * The frame the server last named. The sender's own optimistic preview
     * carries no frame (the device built it), so without this memo their own
     * gift would always fall to the banner.
     */
    @Volatile
    private var lastBanner: String = ""

    /**
     * The frame whose slots this app cannot use — artwork with no pair of
     * face placeholders it can tell apart. A property of the file, so it is
     * settled once and the banner takes every gift until another is uploaded.
     * A frame that merely failed to download is NOT recorded here:
     * [SvgaLoader] already backs that off and retries.
     */
    @Volatile
    private var unplayable: String = ""

    /**
     * Gifts the banner has already announced, by the sender's idempotency
     * key: the first gift after launch is claimed by nobody (the memo is
     * still empty) and must not be shown twice when the server's frame lands.
     */
    private val announced = LinkedHashSet<String>()

    private val _released = MutableSharedFlow<LiveGiftEvent>(
        replay = 0,
        extraBufferCapacity = 8,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )

    /** Gifts the strip claimed but could not play: the banner shows them. */
    val released: SharedFlow<LiveGiftEvent> = _released

    fun mount() {
        mounted.incrementAndGet()
    }

    fun unmount() {
        mounted.decrementAndGet()
    }

    /**
     * Remembers what the server says, for the memo. A lucky win never carries
     * a frame, so it must not be read as "the dashboard turned the strip off".
     */
    fun note(ev: LiveGiftEvent) {
        if (ev.id == 0L || ev.randomWinCoins > 0L) return
        lastBanner = ev.giftSendBanner
    }

    /**
     * True when the strip is the surface for this gift: a few string
     * comparisons and one atomic read, once per gift and never per frame.
     */
    fun claims(ev: LiveGiftEvent): Boolean {
        if (mounted.get() <= 0) return false
        // A lucky win is a different strip and a different message.
        if (ev.randomWinCoins > 0L) return false
        val url = ev.giftSendBanner.ifEmpty { lastBanner }
        if (url.isEmpty() || !url.endsWith(".svga", ignoreCase = true)) return false
        if (url == unplayable) return false
        return !wasAnnounced(ev.clientId)
    }

    /**
     * Records that the plain banner is taking this gift, so the strip skips
     * it. False when it was already recorded — the banner has it, and nobody
     * should draw it a second time.
     */
    fun noteAnnounced(clientId: String): Boolean {
        if (clientId.isEmpty()) return true
        return synchronized(announced) {
            val fresh = announced.add(clientId)
            if (fresh && announced.size > 128) {
                val it = announced.iterator(); it.next(); it.remove()
            }
            fresh
        }
    }

    private fun wasAnnounced(clientId: String): Boolean {
        if (clientId.isEmpty()) return false
        return synchronized(announced) { announced.contains(clientId) }
    }

    /** This file is not playable on this device; stop claiming gifts for it. */
    fun markUnplayable(url: String) {
        if (url.isNotEmpty()) unplayable = url
    }

    /**
     * Hands one claimed gift back to the plain banner. Silent when the banner
     * already drew it: one gift is announced once, whichever surface got there
     * first.
     */
    fun release(ev: LiveGiftEvent) {
        if (!noteAnnounced(ev.clientId)) return
        _released.tryEmit(ev)
    }
}

/**
 * The strip itself. Mounted in the viewer and in the host's own room, so both
 * sides of a live see the same thing.
 *
 * Decoding the artwork and fetching the three pictures happen BEFORE the top
 * strip is taken, so a slow file or a weak network can never park the lane
 * that welcome, lucky and game-win queue behind.
 */
@Composable
internal fun GiftSendOverlay(roomId: Long, copy: Copy, modifier: Modifier = Modifier) {
    var playing by remember { mutableStateOf<StripItem?>(null) }
    var layout by remember { mutableStateOf<StripLayout?>(null) }
    var animation by remember { mutableStateOf<SvgaMovie?>(null) }
    var leaving by remember { mutableStateOf(false) }
    val player = remember(roomId) { SvgaPlayerState() }
    DisposableEffect(player) {
        GiftSendStrip.mount()
        onDispose {
            player.stop()
            GiftSendStrip.unmount()
        }
    }
    LaunchedEffect(roomId) {
        // Bounded by hand rather than by a channel: a repeat has to find and
        // count up the entry that is already waiting, which a channel cannot do.
        val queue = ArrayDeque<StripItem>(STRIP_QUEUE_CAP)
        val wake = Channel<Unit>(Channel.CONFLATED)
        val seen = LinkedHashSet<Long>()
        var current: StripItem? = null
        launch {
            LiveSession.gifts.collect { ev ->
                GiftSendStrip.note(ev)
                if (roomId != 0L && ev.roomId != roomId) return@collect
                // The sender's optimistic preview carries no frame: it is the
                // server's settled frame that plays, a beat later. Only the
                // banner may act on the memo, and only to stay out of the way.
                if (ev.giftSendBanner.isEmpty()) return@collect
                if (!GiftSendStrip.claims(ev)) return@collect
                if (ev.id != 0L) {
                    if (!seen.add(ev.id)) return@collect
                    if (seen.size > 64) {
                        val it = seen.iterator(); it.next(); it.remove()
                    }
                }
                // Twelve taps are one strip counting up, not twelve strips.
                val now = System.currentTimeMillis()
                val open = current?.takeIf { sameStreak(it.ev, ev) }
                    ?: queue.firstOrNull { sameStreak(it.ev, ev) }
                if (open != null && now - open.lastAt <= STRIP_COMBO_MS) {
                    open.bump(ev)
                    return@collect
                }
                // The artwork and all three pictures, warmed while the gift is
                // still queued: the strip's own turn is then a cache read.
                SvgaLoader.prefetch(ev.giftSendBanner)
                for (url in stripPictureUrls(ev)) {
                    if (url.isNotEmpty()) ImageLoader.prefetch(url, STRIP_SLOT_PX)
                }
                if (queue.size >= STRIP_QUEUE_CAP) {
                    // The oldest waiting gift has been waiting half a minute;
                    // the room would rather see what is happening now.
                    GiftSendStrip.release(queue.removeFirst().ev)
                }
                queue.addLast(StripItem(ev))
                wake.trySend(Unit)
            }
        }
        while (true) {
            val item = queue.removeFirstOrNull()
            if (item == null) {
                wake.receive()
                continue
            }
            current = item
            try {
                val url = item.ev.giftSendBanner
                val movie = stripMovie(url)
                if (movie == null) {
                    // Missing, undecodable or still downloading. SvgaLoader
                    // owns the backoff, so the next gift tries again cheaply;
                    // this one is announced by the plain banner.
                    GiftSendStrip.release(item.ev)
                    continue
                }
                val slots = stripSlots(movie, item.ev)
                if (slots == null) {
                    // This artwork has no pair of face slots this app can
                    // tell apart. That will not change: stop claiming gifts
                    // for it until the dashboard serves another file.
                    GiftSendStrip.markUnplayable(url)
                    GiftSendStrip.release(item.ev)
                    continue
                }
                val injection = withTimeoutOrNull(STRIP_SLOT_READY_MS) {
                    SvgaInjection.of(stripInjection(item.ev, slots))
                } ?: SvgaInjection.None
                if (injection.bitmaps.isEmpty()) {
                    // Slow network this once. The file is fine, so the next
                    // gift tries again; this one shows as the plain banner.
                    injection.close()
                    GiftSendStrip.release(item.ev)
                    continue
                }
                val band = stripLayout(movie, slots)
                LiveTopStripLane.hold {
                    // Loops until the hold is up so the exit fade still has
                    // something to fade; the lane owns the timing either way.
                    val draw = launch { player.play(movie, loops = 0, inject = injection.bitmaps) }
                    try {
                        layout = band
                        animation = movie
                        leaving = false
                        playing = item
                        delay(movie.durationMs.coerceIn(STRIP_MIN_MS, STRIP_MAX_MS))
                        leaving = true
                        delay(STRIP_EXIT_MS)
                    } finally {
                        draw.cancel()
                        player.stop()
                        animation = null
                        playing = null
                        layout = null
                        injection.close()
                    }
                    delay(STRIP_GAP_MS)
                }
            } finally {
                current = null
            }
        }
    }

    val item = playing ?: return
    val movie = animation ?: return
    val band = layout ?: return
    val ev = item.ev
    val progress = rememberBannerProgress(item, leaving, exitMs = STRIP_EXIT_MS.toInt())
    val senderName = stripShortName(ev.sender, copy)
    val first = stripShortName(ev.receiver, copy)
    val extra = (ev.receivers.size - 1).coerceAtLeast(0)
    val receiverName = if (extra > 0) {
        copy.t(Copy.LiveGiftToOthers, "to" to first, "n" to extra.toString())
    } else {
        first
    }

    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopStart,
    ) {
        BoxWithConstraints(Modifier.padding(top = rdp(44), start = rdp(6), end = rdp(6))) {
            val w = maxWidth
            val h = w * (movie.height / movie.width)
            Box(
                Modifier
                    .width(w)
                    .height(h)
                    .graphicsLayer { alpha = progress.coerceIn(0f, 1f) },
            ) {
                // The box carries the movie's aspect, so the player's fit is
                // exact and view-box fractions land where the designer put them.
                SvgaPlayer(player, Modifier.matchParentSize())
                StripSlotText(band.line, w, h) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                    ) {
                        XaniText(
                            copy.t(Copy.LiveGiftStripLine),
                            Type.LabelBold,
                            color = Color.White,
                            fontSizeOverride = 12f,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            align = TextAlign.Center,
                        )
                        if (item.count > 1) {
                            XaniText(
                                "×${item.count}",
                                Type.LabelBold,
                                brush = Brush.linearGradient(listOf(Color(0xFFFDE68A), Color(0xFFF59E0B))),
                                fontSizeOverride = 13f,
                                maxLines = 1,
                            )
                        }
                    }
                }
                StripSlotText(band.senderName, w, h) {
                    StripName(senderName)
                }
                StripSlotText(band.receiverName, w, h) {
                    StripName(receiverName)
                }
            }
        }
    }
}

/** One name, sized for the narrow slot the artwork leaves for it. */
@Composable
private fun StripName(name: String) {
    XaniText(
        name,
        Type.LabelBold,
        color = Color.White,
        fontSizeOverride = 10f,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        align = TextAlign.Center,
    )
}

/** Places [content] in one of the artwork's placeholder boxes. */
@Composable
private fun StripSlotText(
    box: StripBox,
    w: Dp,
    h: Dp,
    content: @Composable () -> Unit,
) {
    Box(
        Modifier
            .offset(x = w * box.left, y = h * box.top)
            .width(w * box.width)
            .height(h * box.height)
            .clipToBounds(),
        contentAlignment = Alignment.Center,
    ) {
        content()
    }
}

/**
 * One strip on screen or waiting for its turn. [count] is observable so a
 * repeat lands on the strip that is already playing instead of queueing a
 * second one — the same thing the plain banner's "×12" has always done.
 */
private class StripItem(val ev: LiveGiftEvent) {
    var count by mutableIntStateOf(ev.combo.coerceAtLeast(ev.count).coerceAtLeast(1))
        private set
    var lastAt: Long = System.currentTimeMillis()
        private set

    fun bump(next: LiveGiftEvent) {
        val hit = next.count.coerceAtLeast(1)
        count = if (next.combo > count) next.combo else count + hit
        lastAt = System.currentTimeMillis()
    }
}

/** Same sender, same receiver, same gift: one streak. */
private fun sameStreak(a: LiveGiftEvent, b: LiveGiftEvent): Boolean =
    a.sender.id == b.sender.id && a.receiver.id == b.receiver.id && a.gift.id == b.gift.id

/** The display name for a slot, cut to what the artwork's box can hold. */
private fun stripShortName(p: LivePersonData, copy: Copy): String {
    val raw = when {
        p.fullName.isNotBlank() -> p.fullName
        p.username.isNotBlank() -> p.username
        p.role == "host" -> copy.t(Copy.LiveGiftHost)
        else -> "…"
    }
    return if (raw.length > STRIP_NAME_MAX) raw.take(STRIP_NAME_MAX - 1) + "…" else raw
}

/** The three pictures this gift composites, for the warm-up pass. */
private fun stripPictureUrls(ev: LiveGiftEvent): Array<String> = arrayOf(
    MediaConfig.avatarUrl(ev.sender.avatarUrl),
    MediaConfig.avatarUrl(ev.receiver.avatarUrl),
    giftImageUrl(ev.gift.listingUrl),
)

/** The decoded artwork, or null for a file that is missing or too slow. */
private suspend fun stripMovie(url: String): SvgaMovie? {
    if (url.isEmpty()) return null
    SvgaLoader.cached(url)?.let { return it }
    return withTimeoutOrNull(STRIP_DECODE_MS) { SvgaLoader.load(url) }
}

/** Which sprite each picture replaces, for one file. */
private class StripSlots(val gift: String, val receiver: String, val sender: String)

/** Where the words go, as fractions of the movie's view box. */
private class StripBox(val left: Float, val top: Float, val width: Float, val height: Float)

private class StripLayout(val senderName: StripBox, val receiverName: StripBox, val line: StripBox)

/**
 * The sprite keys the three pictures replace: what the dashboard picked out of
 * this very file, else what the artwork named for them. Null when the two
 * faces cannot be told apart — the caller then shows the plain banner rather
 * than risk drawing the sender where the receiver belongs. Runs once per
 * strip over one sprite list, never per frame.
 */
private fun stripSlots(movie: SvgaMovie, ev: LiveGiftEvent): StripSlots? {
    val sender = stripKey(movie, ev.giftSendSenderKey) { isFace(it) && isSenderSide(it) }
    val receiver = stripKey(movie, ev.giftSendReceiverKey) { isFace(it) && isReceiverSide(it) }
    if (sender.isEmpty() || receiver.isEmpty() || sender == receiver) return null
    var gift = stripKey(movie, ev.giftSendGiftKey) { isGiftPicture(it) }
    if (gift == sender || gift == receiver) gift = ""
    return StripSlots(gift = gift, receiver = receiver, sender = sender)
}

/** What the injection draws in place of the placeholders, for this one gift. */
private fun stripInjection(ev: LiveGiftEvent, slots: StripSlots): List<SvgaInjection.Slot> {
    val out = ArrayList<SvgaInjection.Slot>(3)
    out.add(
        SvgaInjection.Slot(
            key = slots.sender,
            url = MediaConfig.avatarUrl(ev.sender.avatarUrl),
            edgePx = STRIP_SLOT_PX,
            corner = STRIP_FACE_CORNER,
        ),
    )
    out.add(
        SvgaInjection.Slot(
            key = slots.receiver,
            url = MediaConfig.avatarUrl(ev.receiver.avatarUrl),
            edgePx = STRIP_SLOT_PX,
            corner = STRIP_FACE_CORNER,
        ),
    )
    if (slots.gift.isNotEmpty()) {
        out.add(
            SvgaInjection.Slot(
                key = slots.gift,
                url = giftImageUrl(ev.gift.listingUrl),
                edgePx = STRIP_SLOT_PX,
                corner = STRIP_GIFT_CORNER,
            ),
        )
    }
    return out
}

/** The dashboard's key when this file has it, else the first match. */
private fun stripKey(movie: SvgaMovie, configured: String, match: (String) -> Boolean): String {
    val sprites = movie.sprites
    if (configured.isNotEmpty()) {
        for (i in sprites.indices) if (sprites[i].imageKey == configured) return configured
    }
    for (i in sprites.indices) {
        val key = sprites[i].imageKey
        if (match(key)) return key
    }
    return ""
}

private fun isFace(key: String): Boolean = STRIP_FACE_WORDS.any { key.contains(it, ignoreCase = true) }

private fun isGiftPicture(key: String): Boolean =
    !isFace(key) && STRIP_GIFT_WORDS.any { key.contains(it, ignoreCase = true) }

private fun isSenderSide(key: String): Boolean {
    val k = key.lowercase()
    return STRIP_SENDER_WORDS.any { k.contains(it) } || STRIP_SENDER_SUFFIX.any { k.endsWith(it) }
}

private fun isReceiverSide(key: String): Boolean {
    val k = key.lowercase()
    return STRIP_RECEIVER_WORDS.any { k.contains(it) } || STRIP_RECEIVER_SUFFIX.any { k.endsWith(it) }
}

/**
 * Where the two names and the short line go.
 *
 * Each name takes the artwork's own placeholder on its side when the file
 * names one; otherwise it sits under its face, which is where a strip of this
 * shape always puts it. The line takes the clear band the artwork leaves
 * above the faces. Computed once per strip, never per frame.
 */
private fun stripLayout(movie: SvgaMovie, slots: StripSlots): StripLayout {
    val senderFace = boxOf(movie, slots.sender)
    val receiverFace = boxOf(movie, slots.receiver)
    val senderName = nameBox(movie, slots, sender = true) ?: underFace(senderFace)
    val receiverName = nameBox(movie, slots, sender = false) ?: underFace(receiverFace)
    val facesTop = minOf(senderFace?.top ?: 0.44f, receiverFace?.top ?: 0.44f)
    val line = StripBox(
        left = 0.08f,
        top = 0.04f,
        width = 0.84f,
        height = (facesTop - 0.06f).coerceIn(0.14f, 0.46f),
    )
    return StripLayout(senderName = senderName, receiverName = receiverName, line = line)
}

/** The artwork's name placeholder for one side, when it has one. */
private fun nameBox(movie: SvgaMovie, slots: StripSlots, sender: Boolean): StripBox? {
    val sprites = movie.sprites
    for (i in sprites.indices) {
        val key = sprites[i].imageKey
        if (key == slots.sender || key == slots.receiver || key == slots.gift) continue
        if (STRIP_NAME_WORDS.none { key.contains(it, ignoreCase = true) }) continue
        val fromSender = isSenderSide(key)
        val forReceiver = isReceiverSide(key)
        // The side must be named, and named once: an ambiguous key is no key.
        if (sender && (!fromSender || forReceiver)) continue
        if (!sender && (!forReceiver || fromSender)) continue
        boxOf(movie, sprites[i])?.let { return it }
    }
    return null
}

/** Fallback name slot: centred under the face, never over the other side. */
private fun underFace(face: StripBox?): StripBox {
    if (face == null) return StripBox(0.35f, 0.78f, 0.30f, 0.18f)
    val width = (face.width * 2.2f).coerceAtMost(0.30f)
    val left = (face.left + face.width / 2f - width / 2f).coerceIn(0f, 1f - width)
    val top = (face.top + face.height + 0.01f).coerceAtMost(0.82f)
    return StripBox(left, top, width, (1f - top).coerceAtMost(0.18f))
}

private fun boxOf(movie: SvgaMovie, key: String): StripBox? {
    if (key.isEmpty()) return null
    val sprites = movie.sprites
    for (i in sprites.indices) if (sprites[i].imageKey == key) return boxOf(movie, sprites[i])
    return null
}

private fun boxOf(movie: SvgaMovie, sprite: SvgaSprite): StripBox? {
    if (movie.width <= 0f || movie.height <= 0f) return null
    val f = firstDrawnFrame(sprite)
    val w = sprite.w(f) * abs(sprite.a(f))
    val h = sprite.h(f) * abs(sprite.d(f))
    if (w <= 0f || h <= 0f) return null
    return StripBox(
        left = sprite.tx(f) / movie.width,
        top = sprite.ty(f) / movie.height,
        width = w / movie.width,
        height = h / movie.height,
    )
}

/** First frame this sprite is drawn on; 0 when it is never visible. */
private fun firstDrawnFrame(s: SvgaSprite): Int {
    for (f in 0 until s.frames) if (s.alpha(f) > 0.001f) return f
    return 0
}
