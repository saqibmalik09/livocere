package app.xani.feature.gift

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.media.ImageLoader
import app.xani.core.media.RemoteImage
import app.xani.core.net.LiveGameWinEvent
import app.xani.core.net.MediaConfig
import app.xani.feature.call.LiveSession
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.math.abs

/** How long one win strip holds the screen, enter and exit included. */
private const val WIN_HOLD_MS = 3_800L
private const val WIN_EXIT_MS = 240L
private const val WIN_GAP_MS = 150L

/** A win frame older than this on THIS device's clock is history, not news. */
private const val WIN_STALE_MS = 20_000L

/**
 * An animation that has not decoded by now has missed its moment: the plain
 * chip plays instead and the next win in the room animates.
 */
private const val WIN_SVGA_READY_MS = 1_200L

/** One long upload must never own the top strip: the lane is capped here. */
private const val WIN_SVGA_MAX_MS = 8_000L

/**
 * How long the photos may take. The winner's face was prefetched when the win
 * arrived, so this is almost always a cache read; a phone that is still
 * waiting plays the chip rather than a strip with holes in it.
 */
private const val WIN_SLOT_READY_MS = 1_500L

/**
 * Pictures injected into the animation are square. The avatar slot is ~120 px
 * on a 1080 phone, so this covers every device without decoding a full photo.
 */
private const val WIN_SLOT_PX = 256

/**
 * The edge a still frame is decoded at. Must stay equal to the `maxEdge` the
 * chip asks [LiveSlideChip] for: the loader caches per (url, edge), so a
 * different number here would download once and decode twice.
 */
private const val WIN_BANNER_PX = 800

/**
 * A still frame that has not decoded by now has missed its moment, exactly
 * like an animated one: the plain chip plays and the strip is never a bar
 * with a hole in it.
 */
private const val WIN_BANNER_READY_MS = 1_200L

/** The winner's face is round; the game's picture keeps the artwork's corners. */
private const val WIN_AVATAR_CORNER = 0.5f
private const val WIN_GAME_CORNER = 0.22f

/**
 * Sprite keys to look for when the dashboard has not mapped the slots itself.
 * Artwork keys are vendor-chosen, so a mapping in Settings wins; this only
 * keeps a freshly uploaded file working before anyone picks.
 */
private val WIN_AVATAR_WORDS = arrayOf("avatar", "head", "profile", "face", "photo")
private val WIN_GAME_WORDS = arrayOf("game", "icon", "logo")

/** Transparent placeholders in the artwork that mark where the copy belongs. */
private val WIN_TEXT_WORDS = arrayOf("nama", "name", "text", "title", "msg", "label")

/**
 * The win line is coloured by what is behind it, never by which branch drew
 * it. Over the dashboard's artwork — animated or still — it is black: the
 * designer leaves a light, clear area for the copy. Over the bare gradient it
 * stays white, because black on that chip would disappear. See [winTextColor].
 */
private val WIN_BANNER_TEXT = Color.Black
private val WIN_CHIP_TEXT = Color.White

/**
 * A platform game win: the strip every open LIVE shows when someone wins.
 *
 * Two surfaces, one lane. When Settings → Branding holds an **SVGA** frame and
 * it is active, the animation plays with the winner's photo composited into
 * its avatar slot and the game's listing picture in its game slot. A **still**
 * frame (PNG / JPEG / WebP / GIF) tints the chip instead, the same way the
 * lucky-win strip carries its own frame. No frame, an inactive frame, a file
 * that will not decode, or artwork with no avatar slot all keep the chip
 * exactly as it has always been: the circle is the game's listing image (never
 * the winner's face). The line is "{name} has won {amount} in {game}", or
 * "{name} has won {amount}" when Settings → Branding turns the game name off.
 */
@Composable
internal fun GameWinOverlay(roomId: Long, copy: Copy, modifier: Modifier = Modifier) {
    var playing by remember { mutableStateOf<LiveGameWinEvent?>(null) }
    var leaving by remember { mutableStateOf(false) }
    var animation by remember { mutableStateOf<SvgaMovie?>(null) }
    /** The decoded still frame behind the chip; "" = bare gradient. */
    var banner by remember { mutableStateOf("") }
    val player = remember(roomId) { SvgaPlayerState() }
    DisposableEffect(player) {
        onDispose { player.stop() }
    }
    LaunchedEffect(roomId) {
        val lane = Channel<LiveGameWinEvent>(capacity = 4, onBufferOverflow = BufferOverflow.DROP_OLDEST)
        val seen = LinkedHashSet<String>()
        launch {
            LiveSession.gameWins.collect { ev ->
                if (roomId != 0L && ev.roomId != roomId) return@collect
                if (ev.receivedAtMs > 0L && System.currentTimeMillis() - ev.receivedAtMs > WIN_STALE_MS) return@collect
                val key = "${ev.user.id}-${ev.atMs}"
                if (!seen.add(key)) return@collect
                if (seen.size > 64) {
                    val it = seen.iterator(); it.next(); it.remove()
                }
                if (ev.gameImageUrl.isNotEmpty()) {
                    ImageLoader.prefetch(ev.gameImageUrl, 256)
                }
                // An animated frame needs its file and the winner's photo in
                // hand before the lane reaches this win, or it plays as a chip.
                if (isWinSvga(ev)) {
                    SvgaLoader.prefetch(ev.bannerUrl)
                    val face = MediaConfig.avatarUrl(ev.user.avatarUrl)
                    if (face.isNotEmpty()) ImageLoader.prefetch(face, WIN_SLOT_PX)
                } else if (ev.bannerUrl.isNotEmpty()) {
                    // Same warm-up the lucky strip gives its own frame, so the
                    // chip paints the artwork on its first frame.
                    ImageLoader.prefetch(ev.bannerUrl, WIN_BANNER_PX)
                }
                lane.trySend(ev)
            }
        }
        for (ev in lane) {
            // Decoding the frame and fetching the photo happen BEFORE the lane
            // is taken: a slow file or a weak network must never sit on the top
            // strip that welcome and lucky toasts also queue behind.
            val movie = winMovie(ev)
            // A still frame is settled here for the same reason: either it has
            // decoded and the chip carries the artwork, or the chip is plain.
            val still = winStillBanner(ev)
            val avatarKey = if (movie == null) "" else slotKey(movie, ev.avatarSlotKey, WIN_AVATAR_WORDS)
            val injection = if (movie == null || avatarKey.isEmpty()) {
                SvgaInjection.None
            } else {
                withTimeoutOrNull(WIN_SLOT_READY_MS) {
                    SvgaInjection.of(winSlots(ev, movie, avatarKey))
                } ?: SvgaInjection.None
            }
            LiveTopStripLane.hold {
                if (injection.bitmaps.isEmpty() || movie == null) {
                    // Chip path, byte for byte what it has always been, plus
                    // the uploaded still when one decoded in time. Set before
                    // the strip appears so the artwork never swaps mid-hold.
                    banner = still
                    playing = ev
                    leaving = false
                    delay(WIN_HOLD_MS - WIN_EXIT_MS)
                    leaving = true
                    delay(WIN_EXIT_MS)
                    playing = null
                    banner = ""
                    delay(WIN_GAP_MS)
                } else {
                    // Loops until the hold is up, so the exit fade still has
                    // something to fade; the lane owns the timing either way.
                    val draw = launch { player.play(movie, loops = 0, inject = injection.bitmaps) }
                    try {
                        playing = ev
                        leaving = false
                        animation = movie
                        delay(movie.durationMs.coerceIn(WIN_HOLD_MS, WIN_SVGA_MAX_MS))
                        leaving = true
                        delay(WIN_EXIT_MS)
                    } finally {
                        draw.cancel()
                        player.stop()
                        animation = null
                        playing = null
                        injection.close()
                    }
                    delay(WIN_GAP_MS)
                }
            }
        }
    }

    val ev = playing ?: return
    val name = ev.user.fullName.ifBlank { ev.user.username }.ifBlank { "…" }
    val shortName = if (name.length > 14) name.take(13) + "…" else name
    val game = ev.game.trim()
    val genericGame = copy.t(Copy.LiveGameWinGame)
    val gameLabel = when {
        game.isEmpty() -> genericGame
        game.equals(genericGame, ignoreCase = true) -> genericGame
        game.equals("a game", ignoreCase = true) -> genericGame
        game.equals("in a game", ignoreCase = true) -> genericGame
        else -> game
    }
    // Settings → Branding "Show game name in message" (live.game_win_show_name).
    // When the admin turns it off the server sends show_game_name=false and the
    // line drops the "in {game}" clause on both surfaces (animation and chip);
    // an old backend never sends the field, showGameName defaults true, so the
    // name keeps showing exactly as it always has.
    val message = if (ev.showGameName) {
        copy.t(
            Copy.LiveGameWinHas,
            "name" to shortName,
            "amount" to formatCoins(ev.amount),
            "game" to gameLabel,
        )
    } else {
        copy.t(
            Copy.LiveGameWinHasAmount,
            "name" to shortName,
            "amount" to formatCoins(ev.amount),
        )
    }
    val gameIcon = ev.gameImageUrl
    val progress = rememberBannerProgress(ev, leaving, exitMs = WIN_EXIT_MS.toInt())
    val movie = animation

    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopStart,
    ) {
        if (movie != null) {
            GameWinAnimation(player, movie, message, progress)
        } else {
            LiveSlideChip(
                progress = progress,
                brush = Brush.horizontalGradient(
                    listOf(Color(0xFF1C1917), Color(0xFFB45309), Color(0xFF9D174D)),
                ),
                bannerUrl = banner,
                large = true,
                // The win line is black over the artwork (see [winTextColor]),
                // so a dark scrim would hide it and muddy the upload. The
                // dashboard's frame is the designed background, unaltered.
                bannerScrim = Color.Transparent,
                modifier = Modifier.padding(top = rdp(50), start = rdp(10), end = rdp(48)),
            ) {
                Box(
                    Modifier
                        .size(rdp(52))
                        .clip(CircleShape)
                        .background(Color(0xFF292524))
                        .border(2.dp, Color.White, CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    if (gameIcon.isNotEmpty()) {
                        RemoteImage(
                            url = gameIcon,
                            modifier = Modifier.size(rdp(52)).clip(CircleShape),
                            contentScale = ContentScale.Crop,
                            maxEdge = 256,
                            fallback = Color(0xFF292524),
                        )
                    } else {
                        XaniText(
                            gameLabel.take(1).uppercase(),
                            Type.LabelBold,
                            color = Color.White,
                            fontSizeOverride = 18f,
                            maxLines = 1,
                        )
                    }
                }
                XaniText(
                    message,
                    Type.LabelBold,
                    color = winTextColor(hasArtwork = banner.isNotEmpty()),
                    fontSizeOverride = 15f,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = rdp(240)),
                )
            }
        }
    }
}

/**
 * The animated strip: the artwork at its own aspect, the win line laid over
 * the empty band its designer left for copy. The player draws in the draw
 * phase only — nothing here recomposes per frame.
 */
@Composable
private fun GameWinAnimation(
    player: SvgaPlayerState,
    movie: SvgaMovie,
    message: String,
    progress: Float,
) {
    val band = remember(movie) { textBand(movie) }
    // Same shrink ladder the PNG toast uses: ellipsis is the last resort.
    val textSize = when {
        message.length > 52 -> 11f
        message.length > 40 -> 12f
        message.length > 30 -> 13f
        else -> 15f
    }
    BoxWithConstraints(Modifier.padding(top = rdp(44), start = rdp(6), end = rdp(28))) {
        val w = maxWidth
        val h = w * (movie.height / movie.width)
        Box(
            Modifier
                .width(w)
                .height(h)
                .graphicsLayer { alpha = progress.coerceIn(0f, 1f) },
        ) {
            // The box carries the movie's aspect, so the player's fit is exact
            // and view-box fractions land where the designer put them.
            SvgaPlayer(player, Modifier.matchParentSize())
            Box(
                Modifier
                    .offset(x = w * band.left, y = h * band.top)
                    .width(w * band.width)
                    .height(h * band.height)
                    .clipToBounds(),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    message,
                    Type.LabelBold,
                    color = winTextColor(hasArtwork = true),
                    fontSizeOverride = textSize,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    align = TextAlign.Center,
                )
            }
        }
    }
}

/**
 * The win line's colour, decided by the background and nothing else: there is
 * artwork behind the copy (an animation, or a still tinting the chip) or there
 * is the bare dark gradient. Both branches ask this, so the two surfaces can
 * never drift apart.
 */
private fun winTextColor(hasArtwork: Boolean): Color =
    if (hasArtwork) WIN_BANNER_TEXT else WIN_CHIP_TEXT

/** True when this win carries an active SVGA frame rather than a PNG. */
private fun isWinSvga(ev: LiveGameWinEvent): Boolean =
    ev.bannerUrl.endsWith(".svga", ignoreCase = true)

/** The decoded frame, or null for a PNG / missing / inactive / slow file. */
private suspend fun winMovie(ev: LiveGameWinEvent): SvgaMovie? {
    if (!isWinSvga(ev)) return null
    SvgaLoader.cached(ev.bannerUrl)?.let { return it }
    return withTimeoutOrNull(WIN_SVGA_READY_MS) { SvgaLoader.load(ev.bannerUrl) }
}

/**
 * The dashboard's still frame for this win, but only once its bytes have
 * actually turned into a bitmap — "" for no upload, an inactive one, an
 * animated one (that is [winMovie]'s job), a file the loader cannot turn
 * into a bitmap, or one still on the wire when the strip's turn comes.
 *
 * Resolved off the strip like the animation is, so the chip either slides in
 * with the artwork already painted or stays the plain gradient it has always
 * been. It never appears empty and never fills in half-way through the hold.
 */
private suspend fun winStillBanner(ev: LiveGameWinEvent): String {
    if (ev.bannerUrl.isEmpty() || isWinSvga(ev)) return ""
    if (ImageLoader.cached(ev.bannerUrl, WIN_BANNER_PX) != null) return ev.bannerUrl
    val decoded = withTimeoutOrNull(WIN_BANNER_READY_MS) {
        ImageLoader.load(ev.bannerUrl, WIN_BANNER_PX) != null
    }
    return if (decoded == true) ev.bannerUrl else ""
}

/** What the animation draws in place of its placeholders, for this one win. */
private fun winSlots(ev: LiveGameWinEvent, movie: SvgaMovie, avatarKey: String): List<SvgaInjection.Slot> {
    val slots = ArrayList<SvgaInjection.Slot>(2)
    slots.add(
        SvgaInjection.Slot(
            key = avatarKey,
            url = MediaConfig.avatarUrl(ev.user.avatarUrl),
            edgePx = WIN_SLOT_PX,
            corner = WIN_AVATAR_CORNER,
        ),
    )
    val gameKey = slotKey(movie, ev.gameSlotKey, WIN_GAME_WORDS)
    if (gameKey.isNotEmpty()) {
        // Same switch the chip obeys: Settings → "Show game image on strip".
        val url = if (ev.showGameImage) ev.gameImageUrl else ""
        slots.add(SvgaInjection.Slot(gameKey, url, WIN_SLOT_PX, WIN_GAME_CORNER))
    }
    return slots
}

/**
 * Which sprite a slot replaces: the key the dashboard picked from this very
 * file, else one the artwork named for it. Empty when neither matches — the
 * caller then plays the chip rather than a strip with a hole in it. Runs once
 * per win over one movie's sprite list, never per frame.
 */
private fun slotKey(movie: SvgaMovie, configured: String, words: Array<String>): String {
    val sprites = movie.sprites
    if (configured.isNotEmpty()) {
        for (i in sprites.indices) if (sprites[i].imageKey == configured) return configured
    }
    for (w in words) {
        for (i in sprites.indices) {
            val key = sprites[i].imageKey
            if (key.contains(w, ignoreCase = true)) return key
        }
    }
    return ""
}

/** Where the win line goes, as fractions of the movie's view box. */
private class TextBand(val left: Float, val top: Float, val width: Float, val height: Float)

/**
 * The empty band the artwork left for copy: the union of its transparent text
 * placeholders. Files without one get the middle-right of the bar, which is
 * where every frame of this shape keeps its clear area.
 */
private fun textBand(m: SvgaMovie): TextBand {
    if (m.width <= 0f || m.height <= 0f) return TextBand(0.42f, 0.30f, 0.50f, 0.44f)
    var left = Float.MAX_VALUE
    var top = Float.MAX_VALUE
    var right = -Float.MAX_VALUE
    var bottom = -Float.MAX_VALUE
    for (s in m.sprites) {
        if (WIN_TEXT_WORDS.none { s.imageKey.contains(it, ignoreCase = true) }) continue
        // A slot that holds a picture is not a place to put words on top of.
        if (WIN_AVATAR_WORDS.any { s.imageKey.contains(it, ignoreCase = true) }) continue
        if (WIN_GAME_WORDS.any { s.imageKey.contains(it, ignoreCase = true) }) continue
        val f = firstVisible(s)
        val w = s.w(f) * abs(s.a(f))
        val h = s.h(f) * abs(s.d(f))
        if (w <= 0f || h <= 0f) continue
        val x = s.tx(f)
        val y = s.ty(f)
        if (x < left) left = x
        if (y < top) top = y
        if (x + w > right) right = x + w
        if (y + h > bottom) bottom = y + h
    }
    if (right <= left || bottom <= top) return TextBand(0.42f, 0.30f, 0.50f, 0.44f)
    return TextBand(
        left = left / m.width,
        top = top / m.height,
        width = (right - left) / m.width,
        height = (bottom - top) / m.height,
    )
}

/** First frame this sprite is drawn on; 0 when it is never visible. */
private fun firstVisible(s: SvgaSprite): Int {
    for (f in 0 until s.frames) if (s.alpha(f) > 0.001f) return f
    return 0
}
