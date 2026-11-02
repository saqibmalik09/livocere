package app.xani.feature.gift

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.media.ImageLoader
import app.xani.core.media.RemoteImage
import app.xani.core.net.LiveGameWinEvent
import app.xani.feature.call.LiveSession
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** How long one win strip holds the screen, enter and exit included. */
private const val WIN_HOLD_MS = 3_800L
private const val WIN_EXIT_MS = 240L
private const val WIN_GAP_MS = 150L

/** A win frame older than this on THIS device's clock is history, not news. */
private const val WIN_STALE_MS = 20_000L

/**
 * Somebody on the platform won in a game: a strip on every live screen with
 * the same wording as before ("Name won amount in game"). When Settings →
 * Branding has an active game-win banner, [ToastBanner] slides that frame in
 * from the left (same shape as welcome / lucky); otherwise the plain golden
 * chip. One at a time; a burst queues a handful and sheds the rest. Takes no
 * pointer input — taps fall through like gifts.
 */
@Composable
internal fun GameWinOverlay(roomId: Long, copy: Copy, modifier: Modifier = Modifier) {
    var playing by remember { mutableStateOf<LiveGameWinEvent?>(null) }
    var leaving by remember { mutableStateOf(false) }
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
                if (ev.bannerUrl.isNotEmpty()) {
                    ImageLoader.prefetch(ev.bannerUrl, 1200)
                }
                if (ev.showGameImage && ev.gameImageUrl.isNotEmpty()) {
                    ImageLoader.prefetch(ev.gameImageUrl, 256)
                }
                lane.trySend(ev)
            }
        }
        for (ev in lane) {
            LiveTopStripLane.hold {
                playing = ev
                leaving = false
                delay(WIN_HOLD_MS - WIN_EXIT_MS)
                leaving = true
                delay(WIN_EXIT_MS)
                playing = null
                delay(WIN_GAP_MS)
            }
        }
    }

    val ev = playing ?: return
    val name = ev.user.fullName.ifBlank { ev.user.username }.ifBlank { "…" }
    val shortName = if (name.length > 12) name.take(11) + "…" else name
    val game = ev.game.trim()
    val genericGame = copy.t(Copy.LiveGameWinGame)
    val looksGeneric = game.isEmpty() ||
        game.equals(genericGame, ignoreCase = true) ||
        game.equals("a game", ignoreCase = true) ||
        game.equals("in a game", ignoreCase = true)
    val wonLine = if (ev.showGameName && !looksGeneric) {
        copy.t(Copy.LiveGameWin, "amount" to formatCoins(ev.amount), "game" to game)
    } else {
        copy.t(Copy.LiveGameWinAmount, "amount" to formatCoins(ev.amount))
    }
    val bannerLine = "$shortName $wonLine"
    val gameIcon = if (ev.showGameImage) ev.gameImageUrl else ""
    // Dashboard Active + uploaded PNG: that frame alone, never the golden chip
    // underneath. Off / missing / blank URL: the previous plain chip only.
    val useBanner = ev.bannerUrl.isNotEmpty()
    val progress = rememberBannerProgress(ev, leaving, exitMs = WIN_EXIT_MS.toInt())

    // Top of the live chrome — over the 💎 pill, under the host row.
    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopCenter,
    ) {
        if (useBanner) {
            ToastBanner(
                bannerUrl = ev.bannerUrl,
                userId = ev.user.id,
                name = name,
                avatarUrl = ev.user.avatarUrl,
                message = bannerLine,
                progress = progress,
                frameUrl = ev.user.frameUrl,
                frameMime = ev.user.frameMime,
                heightDp = ToastBannerDefaultH * 0.82f,
                textSizeBoost = 1f,
                textStartOfW = 0.33f,
                showAvatar = false,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(50), start = rdp(10), end = rdp(10)),
            )
        } else {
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
                    .background(Brush.horizontalGradient(listOf(Color(0xE6B45309), Color(0xD9F59E0B), Color(0xCCEC4899))))
                    .border(1.dp, Color(0x66FFFFFF), RoundedCornerShape(rdp(24)))
                    .padding(start = rdp(5), end = rdp(16), top = rdp(5), bottom = rdp(5)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(9)),
            ) {
                if (gameIcon.isNotEmpty()) {
                    RemoteImage(
                        url = gameIcon,
                        modifier = Modifier.size(rdp(40)).clip(RoundedCornerShape(rdp(16))),
                        contentScale = ContentScale.Crop,
                        maxEdge = 256,
                        fallback = Color.Transparent,
                    )
                }
                Column(Modifier.widthIn(max = rdp(200))) {
                    XaniText(
                        name,
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 13f,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    XaniText(
                        wonLine,
                        Type.Caption,
                        color = Color.White.copy(alpha = 0.95f),
                        fontSizeOverride = 12f,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}
