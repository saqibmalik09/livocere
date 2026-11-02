package app.xani.feature.gift

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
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
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.media.ImageLoader
import app.xani.core.net.LiveWelcomeEvent
import app.xani.core.net.MediaConfig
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

private const val WELCOME_HOLD_MS = 3_000L
private const val WELCOME_EXIT_MS = 240L
private const val WELCOME_GAP_MS = 120L
private const val WELCOME_STALE_MS = 20_000L

/**
 * Someone walked into THIS room: a larger chip sits slightly left of center
 * and slides in from the left. The joiner's photo is in the circle; the line
 * is "{name} has joined the room". Opaque navy/blue paints first so the strip
 * is never a blank or orange placeholder.
 */
@Composable
internal fun WelcomeOverlay(roomId: Long, copy: Copy, modifier: Modifier = Modifier) {
    var playing by remember { mutableStateOf<LiveWelcomeEvent?>(null) }
    var leaving by remember { mutableStateOf(false) }
    LaunchedEffect(roomId) {
        val lane = Channel<LiveWelcomeEvent>(capacity = 6, onBufferOverflow = BufferOverflow.DROP_OLDEST)
        val seen = LinkedHashSet<String>()
        launch {
            LiveSession.welcomes.collect { ev ->
                if (roomId != 0L && ev.roomId != roomId) return@collect
                if (ev.receivedAtMs > 0L && System.currentTimeMillis() - ev.receivedAtMs > WELCOME_STALE_MS) return@collect
                val key = "${ev.user.id}-${ev.atMs}"
                if (!seen.add(key)) return@collect
                if (seen.size > 64) {
                    val it = seen.iterator(); it.next(); it.remove()
                }
                val face = MediaConfig.avatarUrl(ev.user.avatarUrl)
                if (face.isNotEmpty()) ImageLoader.prefetch(face, 256)
                lane.trySend(ev)
            }
        }
        for (ev in lane) {
            LiveTopStripLane.hold {
                playing = ev
                leaving = false
                delay(WELCOME_HOLD_MS - WELCOME_EXIT_MS)
                leaving = true
                delay(WELCOME_EXIT_MS)
                playing = null
                delay(WELCOME_GAP_MS)
            }
        }
    }

    val ev = playing ?: return
    val name = ev.user.fullName.ifBlank { ev.user.username }.ifBlank { "…" }
    val shortName = if (name.length > 22) name.take(21) + "…" else name
    val line = copy.t(Copy.LiveWelcomeJoined, "name" to shortName)
    val face = MediaConfig.avatarUrl(ev.user.avatarUrl)
    val progress = rememberBannerProgress(ev, leaving, exitMs = WELCOME_EXIT_MS.toInt())

    Box(
        modifier.fillMaxSize(),
        contentAlignment = Alignment.CenterStart,
    ) {
        LiveSlideChip(
            progress = progress,
            brush = Brush.horizontalGradient(
                listOf(Color(0xFF0F172A), Color(0xFF1D4ED8), Color(0xFF6D28D9)),
            ),
            large = true,
            modifier = Modifier.padding(start = rdp(10), end = rdp(56)),
        ) {
            Box(
                Modifier
                    .size(rdp(58))
                    .border(2.dp, Color.White, CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                PersonAvatar(
                    ev.user.id,
                    name,
                    face,
                    rdp(54),
                    frameUrl = ev.user.frameUrl,
                    frameMime = ev.user.frameMime,
                )
            }
            XaniText(
                line,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 16f,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.widthIn(max = rdp(260)),
            )
        }
    }
}
