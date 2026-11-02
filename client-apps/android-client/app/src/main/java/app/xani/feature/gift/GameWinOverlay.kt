package app.xani.feature.gift

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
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
 * A platform game win: same left-slot chip as lucky. The circle is the game's
 * listing image (never the winner's face). Line is always
 * "{name} has won {amount} in {game}".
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
    val gameLabel = when {
        game.isEmpty() -> genericGame
        game.equals(genericGame, ignoreCase = true) -> genericGame
        game.equals("a game", ignoreCase = true) -> genericGame
        game.equals("in a game", ignoreCase = true) -> genericGame
        else -> game
    }
    val message = copy.t(
        Copy.LiveGameWinHas,
        "name" to shortName,
        "amount" to formatCoins(ev.amount),
        "game" to gameLabel,
    )
    val gameIcon = ev.gameImageUrl
    val progress = rememberBannerProgress(ev, leaving, exitMs = WIN_EXIT_MS.toInt())

    Box(
        modifier.fillMaxSize().statusBarsPadding(),
        contentAlignment = Alignment.TopStart,
    ) {
        LiveSlideChip(
            progress = progress,
            brush = Brush.horizontalGradient(
                listOf(Color(0xFF1C1917), Color(0xFFB45309), Color(0xFF9D174D)),
            ),
            large = true,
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
                color = Color.White,
                fontSizeOverride = 15f,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = rdp(240)),
            )
        }
    }
}
