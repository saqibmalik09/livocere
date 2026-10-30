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
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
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
    val seen = remember { HashSet<Long>() }
    val queue = remember { ArrayDeque<GiftingUserEvent>() }
    LaunchedEffect(Unit) {
        LiveFeed.gifting.collect { ev ->
            if (ev.kind != "gift_sent" || ev.randomWinCoins <= 0L) return@collect
            if (!seen.add(ev.giftId)) return@collect
            if (seen.size > 512) {
                seen.clear()
                seen.add(ev.giftId)
            }
            if (current == null) current = ev else if (queue.size < 8) queue.addLast(ev)
        }
    }
    LaunchedEffect(current) {
        current ?: return@LaunchedEffect
        // Styled banners hold a beat longer so the slide-in can finish and be read.
        delay(if (current!!.randomWinBanner.isNotEmpty()) 3_200L else 2_500L)
        current = queue.removeFirstOrNull()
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
            playing = ev
            leaving = false
            delay(LUCKY_HOLD_MS - LUCKY_EXIT_MS)
            leaving = true
            delay(LUCKY_EXIT_MS)
            playing = null
            delay(LUCKY_GAP_MS)
        }
    }

    val ev = playing ?: return
    val name = ev.sender.fullName.ifBlank { ev.sender.username }.ifBlank { "…" }
    val line = copy.t(Copy.GiftingLuckyWonLine, "n" to formatCoins(ev.randomWinCoins))
    val bannerReady = rememberBannerReady(ev.randomWinBanner)
    val useBanner = bannerReady == true
    val progress = rememberBannerProgress(ev, leaving, exitMs = LUCKY_EXIT_MS.toInt())

    Box(modifier.fillMaxSize(), contentAlignment = Alignment.CenterStart) {
        if (useBanner) {
            ToastBanner(
                bannerUrl = ev.randomWinBanner,
                userId = ev.sender.id,
                name = name,
                avatarUrl = ev.sender.avatarUrl,
                message = "$name $line",
                progress = progress,
                frameUrl = ev.sender.frameUrl,
                frameMime = ev.sender.frameMime,
                modifier = Modifier
                    .padding(start = rdp(12))
                    .offset(y = -rdp(18)),
            )
        } else if (bannerReady == false) {
            // Plain strip — same look as before the banner feature existed.
            Row(
                Modifier
                    .align(Alignment.Center)
                    .offset(y = -rdp(18))
                    .graphicsLayer {
                        alpha = progress
                        translationY = (1f - progress) * -48f
                        scaleX = 0.92f + 0.08f * progress
                        scaleY = 0.92f + 0.08f * progress
                    }
                    .clip(RoundedCornerShape(rdp(24)))
                    .background(Brush.horizontalGradient(listOf(Color(0xE6B45309), Color(0xD9F59E0B), Color(0xCC10B981))))
                    .border(1.dp, Color(0x66FFFFFF), RoundedCornerShape(rdp(24)))
                    .padding(start = rdp(5), end = rdp(16), top = rdp(5), bottom = rdp(5)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(9)),
            ) {
                PersonAvatar(ev.sender.id, name, ev.sender.avatarUrl, rdp(36), frameUrl = ev.sender.frameUrl, frameMime = ev.sender.frameMime)
                Column {
                    XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    XaniText(line, Type.Caption, color = Color.White.copy(alpha = 0.95f), fontSizeOverride = 12f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}

@Composable
internal fun GiftLuckyToastView(copy: Copy, ev: GiftingUserEvent, modifier: Modifier = Modifier) {
    val line = ev.randomWinMessage.ifBlank { copy.t(Copy.GiftingLuckyWon, "n" to ev.randomWinCoins.toString()) }
    val me by ProfileStore.state.collectAsState()
    val bannerReady = rememberBannerReady(ev.randomWinBanner)
    val progress = rememberBannerProgress(ev.giftId, leaving = false)

    // Banner slides from the left edge; the plain pill stays centred like before.
    Box(
        modifier.fillMaxWidth().padding(horizontal = rdp(12)),
        contentAlignment = if (bannerReady == true) Alignment.CenterStart else Alignment.Center,
    ) {
        when (bannerReady) {
            true -> ToastBanner(
                bannerUrl = ev.randomWinBanner,
                userId = ProfileStore.currentUserId,
                name = me.displayName.ifBlank { me.username },
                avatarUrl = me.avatarUrl,
                message = line,
                progress = progress,
            )
            false -> Row(
                Modifier.clip(RoundedCornerShape(rdp(16))).background(Color(0xE6111111)).padding(horizontal = rdp(14), vertical = rdp(10)),
            ) {
                Box(Modifier.size(rdp(28)).clip(CircleShape).background(Color(0xFFF59E0B)))
                Spacer(Modifier.width(rdp(10)))
                XaniText(line, Type.LabelBold, color = Color.White, fontSizeOverride = 13f, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            null -> Unit // still probing the frame; avoid flashing the plain toast then swapping
        }
    }
}
