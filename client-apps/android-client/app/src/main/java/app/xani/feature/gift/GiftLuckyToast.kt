package app.xani.feature.gift

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.net.GiftingUserEvent
import app.xani.core.net.LiveFeed
import app.xani.core.net.LiveGiftEvent
import app.xani.feature.call.LiveSession
import app.xani.feature.profile.ProfileStore
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * One top-of-live strip at a time (lucky + game-win share this slot).
 * The next strip waits until the current one has left.
 */
internal object LiveTopStripLane {
    private val lock = Mutex()
    suspend fun hold(block: suspend () -> Unit) = lock.withLock { block() }
}

/**
 * The random-reward win toast: an admin-configured, weighted chance on
 * selected gift categories pays part of a gift's value back to the sender.
 * Sourced from the same per-user `gift_sent` stream the cashback figure
 * already rides (see GiftingPanel's "+{n} back"), so it reaches the sender
 * wherever they sent the gift from (live room, profile, stage). Dedupes on
 * gift id across reconnect replays; a second win within the display window
 * queues behind the first.
 */
@Composable
internal fun rememberGiftLuckyToasts(): GiftingUserEvent? {
    var current by remember { mutableStateOf<GiftingUserEvent?>(null) }
    LaunchedEffect(Unit) {
        val seen = HashSet<Long>()
        val lane = Channel<GiftingUserEvent>(capacity = 8, onBufferOverflow = BufferOverflow.DROP_OLDEST)
        launch {
            LiveFeed.gifting.collect { ev ->
                if (ev.kind != "gift_sent" || ev.randomWinCoins <= 0L) return@collect
                if (!seen.add(ev.giftId)) return@collect
                if (seen.size > 512) {
                    seen.clear()
                    seen.add(ev.giftId)
                }
                lane.trySend(ev)
            }
        }
        for (ev in lane) {
            LiveTopStripLane.hold {
                current = ev
                delay(if (ev.randomWinBanner.isNotEmpty()) 3_200L else 2_500L)
                current = null
                delay(LUCKY_GAP_MS)
            }
        }
    }
    return current
}

/** How long one room-wide win strip holds the screen, enter and exit included. */
private const val LUCKY_HOLD_MS = 3_200L
private const val LUCKY_EXIT_MS = 240L
private const val LUCKY_GAP_MS = 150L

/**
 * Somebody else in THIS room just drew a random-reward win: a short golden
 * strip naming them and what came back, so a lucky gift is a moment the whole
 * broadcast sees and not a private toast on the sender's phone. Sourced from
 * the room's own gift frames — the same stream the animation rides, so it
 * costs no extra fan-out and reaches a stadium from one publish.
 *
 * My own win is skipped here: [rememberGiftLuckyToasts] already tells me on
 * the per-user stream, which also reaches me when I sent from outside a room.
 * One strip at a time; a burst queues a few and sheds the rest.
 *
 * When the winning policy has an active banner URL, the admin frame slides in
 * from the left with the winner's face in the circle; otherwise the plain
 * strip (unchanged) is used.
 */
@Composable
internal fun GiftLuckyWinOverlay(roomId: Long, copy: Copy, modifier: Modifier = Modifier) {
    var playing by remember { mutableStateOf<LiveGiftEvent?>(null) }
    var leaving by remember { mutableStateOf(false) }
    LaunchedEffect(roomId) {
        val lane = Channel<LiveGiftEvent>(capacity = 4, onBufferOverflow = BufferOverflow.DROP_OLDEST)
        val seen = LinkedHashSet<Long>()
        launch {
            LiveSession.gifts.collect { ev ->
                if (ev.randomWinCoins <= 0L) return@collect
                if (roomId != 0L && ev.roomId != roomId) return@collect
                if (ev.sender.id == ProfileStore.currentUserId) return@collect
                if (!seen.add(ev.id)) return@collect
                if (seen.size > 64) {
                    val i = seen.iterator(); i.next(); i.remove()
                }
                lane.trySend(ev)
            }
        }
        for (ev in lane) {
            LiveTopStripLane.hold {
                playing = ev
                leaving = false
                delay(LUCKY_HOLD_MS - LUCKY_EXIT_MS)
                leaving = true
                delay(LUCKY_EXIT_MS)
                playing = null
                delay(LUCKY_GAP_MS)
            }
        }
    }

    val ev = playing ?: return
    val name = ev.sender.fullName.ifBlank { ev.sender.username }.ifBlank { "…" }
    val line = copy.t(Copy.GiftingLuckyWonLine, "n" to formatCoins(ev.randomWinCoins))
    val bannerReady = rememberBannerReady(ev.randomWinBanner)
    val useBanner = bannerReady == true
    val progress = rememberBannerProgress(ev, leaving, exitMs = LUCKY_EXIT_MS.toInt())
    // Short name + compact coins so a big win never blows the bar.
    val shortName = if (name.length > 12) name.take(11) + "…" else name
    val bannerLine = "$shortName $line"

    // Same top slot as the game-win strip — over the 💎 pill.
    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopCenter,
    ) {
        if (useBanner) {
            ToastBanner(
                bannerUrl = ev.randomWinBanner,
                userId = ev.sender.id,
                name = name,
                avatarUrl = ev.sender.avatarUrl,
                message = bannerLine,
                progress = progress,
                frameUrl = ev.sender.frameUrl,
                frameMime = ev.sender.frameMime,
                heightDp = ToastBannerDefaultH,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(50), start = rdp(6), end = rdp(6)),
            )
        } else if (bannerReady == false) {
            Row(
                Modifier
                    .padding(top = rdp(50))
                    .graphicsLayer {
                        alpha = progress
                        translationX = (1f - progress) * -48f
                        scaleX = 0.92f + 0.08f * progress
                        scaleY = 0.92f + 0.08f * progress
                    }
                    .clip(RoundedCornerShape(rdp(24)))
                    .background(Brush.horizontalGradient(listOf(Color(0xE6B45309), Color(0xD9F59E0B), Color(0xCC10B981))))
                    .border(1.dp, Color(0x66FFFFFF), RoundedCornerShape(rdp(24)))
                    .padding(start = rdp(6), end = rdp(18), top = rdp(6), bottom = rdp(6)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                PersonAvatar(ev.sender.id, name, ev.sender.avatarUrl, rdp(42), frameUrl = ev.sender.frameUrl, frameMime = ev.sender.frameMime)
                Column(Modifier.widthIn(max = rdp(200))) {
                    XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 14f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    XaniText(line, Type.Caption, color = Color.White.copy(alpha = 0.95f), fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}

/**
 * Sender's own win. Same top slot as [GiftLuckyWinOverlay] / game-win.
 */
@Composable
internal fun GiftLuckyToastView(copy: Copy, ev: GiftingUserEvent, modifier: Modifier = Modifier) {
    // Compact coins (1.2K / 3.5M) so a huge win still fits the bar; raw
    // server message keeps the full digits for the plain toast fallback.
    val compact = formatCoins(ev.randomWinCoins)
    val bannerLine = compactWinMessage(ev.randomWinMessage, ev.randomWinCoins, compact)
        .ifBlank { copy.t(Copy.GiftingLuckyWon, "n" to compact) }
    val plainLine = ev.randomWinMessage.ifBlank { copy.t(Copy.GiftingLuckyWon, "n" to compact) }
    val me by ProfileStore.state.collectAsState()
    val bannerReady = rememberBannerReady(ev.randomWinBanner)
    val progress = rememberBannerProgress(ev.giftId, leaving = false)

    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopCenter,
    ) {
        when (bannerReady) {
            true -> ToastBanner(
                bannerUrl = ev.randomWinBanner,
                userId = ProfileStore.currentUserId,
                name = me.displayName.ifBlank { me.username },
                avatarUrl = me.avatarUrl,
                message = bannerLine,
                progress = progress,
                heightDp = ToastBannerDefaultH,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(50), start = rdp(6), end = rdp(6)),
            )
            false -> Row(
                Modifier
                    .padding(top = rdp(50), start = rdp(16), end = rdp(16))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xE6111111))
                    .padding(horizontal = rdp(14), vertical = rdp(10))
                    .widthIn(max = rdp(320)),
            ) {
                Box(Modifier.size(rdp(28)).clip(CircleShape).background(Color(0xFFF59E0B)))
                Spacer(Modifier.width(rdp(10)))
                XaniText(plainLine, Type.LabelBold, color = Color.White, fontSizeOverride = 13f, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            null -> Unit
        }
    }
}

/**
 * Swap the raw digit amount in the server win text for a compact form
 * (e.g. 1,250,000 → 1.3M) so the styled bar does not overflow. If the
 * amount is not found in the string, fall back to a short built-in line.
 */
private fun compactWinMessage(raw: String, coins: Long, compact: String): String {
    if (raw.isBlank() || coins <= 0L) return raw
    val digits = coins.toString()
    if (raw.contains(digits)) return raw.replace(digits, compact)
    return ""
}
