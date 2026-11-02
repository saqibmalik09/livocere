package app.xani.feature.gift

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.media.ImageLoader
import app.xani.core.media.RemoteImage
import app.xani.core.net.LiveGameWinEvent
import app.xani.feature.call.LiveSession
import app.xani.feature.social.PersonAvatar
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
 * Somebody on the platform won in a game: a gold chip slides in from the left
 * on every live screen. Left circle is the game listing image (winner face
 * if the catalog has none). Line is "{name} has won {amount} in {game}". A
 * dashboard PNG, if Active, tints the chip on top of the gold so it is never
 * blank. Lucky/gift toasts stay on [ToastBanner].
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
                    ImageLoader.prefetch(ev.bannerUrl, 800)
                }
                if (ev.gameImageUrl.isNotEmpty()) {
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
    val shortName = if (name.length > 14) name.take(13) + "…" else name
    val game = ev.game.trim()
    val genericGame = copy.t(Copy.LiveGameWinGame)
    val looksGeneric = game.isEmpty() ||
        game.equals(genericGame, ignoreCase = true) ||
        game.equals("a game", ignoreCase = true) ||
        game.equals("in a game", ignoreCase = true)
    val amount = formatCoins(ev.amount)
    val message = if (ev.showGameName && !looksGeneric) {
        copy.t(Copy.LiveGameWinHas, "name" to shortName, "amount" to amount, "game" to game)
    } else {
        copy.t(Copy.LiveGameWinHasAmount, "name" to shortName, "amount" to amount)
    }
    val gameIcon = ev.gameImageUrl
    val progress = rememberBannerProgress(ev, leaving, exitMs = WIN_EXIT_MS.toInt())

    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopCenter,
    ) {
        LiveSlideChip(
            progress = progress,
            brush = Brush.horizontalGradient(
                listOf(Color(0xF0782E11), Color(0xF0D97706), Color(0xF0BE185D)),
            ),
            bannerUrl = ev.bannerUrl,
            modifier = Modifier.padding(top = rdp(50), start = rdp(12), end = rdp(12)),
        ) {
            Box(
                Modifier
                    .size(rdp(42))
                    .clip(CircleShape)
                    .background(Color(0x33FFFFFF))
                    .border(1.5.dp, Color.White.copy(alpha = 0.75f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                if (gameIcon.isNotEmpty()) {
                    RemoteImage(
                        url = gameIcon,
                        modifier = Modifier.size(rdp(42)).clip(CircleShape),
                        contentScale = ContentScale.Crop,
                        maxEdge = 256,
                        fallback = Color.Transparent,
                    )
                } else {
                    PersonAvatar(
                        ev.user.id,
                        name,
                        ev.user.avatarUrl,
                        rdp(42),
                        frameUrl = ev.user.frameUrl,
                        frameMime = ev.user.frameMime,
                    )
                }
            }
            Column(Modifier.widthIn(max = rdp(240))) {
                XaniText(
                    message,
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 13f,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}
