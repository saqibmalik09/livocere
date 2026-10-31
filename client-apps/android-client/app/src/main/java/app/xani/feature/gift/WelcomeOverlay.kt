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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.net.LiveWelcomeEvent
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
 * Someone walked into THIS room: a strip naming them slides in from the left
 * for **everyone in the broadcast** — host, other viewers, and the person who
 * just joined (their own arrival is not skipped). When Settings → Branding has
 * an active welcome banner, [ToastBanner] draws that frame; otherwise the plain
 * chip. Chat still gets the enter line — this is the moment, not a second comment.
 *
 * One strip at a time; a burst queues a few and sheds the rest. Replayed or
 * stale frames are dropped so each arrival plays once.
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
                if (ev.bannerUrl.isNotEmpty()) {
                    app.xani.core.media.AssetCache.prefetch(ev.bannerUrl)
                }
                lane.trySend(ev)
            }
        }
        for (ev in lane) {
            playing = ev
            leaving = false
            delay(WELCOME_HOLD_MS - WELCOME_EXIT_MS)
            leaving = true
            delay(WELCOME_EXIT_MS)
            playing = null
            delay(WELCOME_GAP_MS)
        }
    }

    val ev = playing ?: return
    val name = ev.user.fullName.ifBlank { ev.user.username }.ifBlank { "…" }
    val shortName = if (name.length > 14) name.take(13) + "…" else name
    val line = copy.t(Copy.LiveWelcomeJoined, "name" to shortName)
    val bannerReady = rememberBannerReady(ev.bannerUrl)
    val useBanner = bannerReady == true
    val progress = rememberBannerProgress(ev, leaving, exitMs = WELCOME_EXIT_MS.toInt())

    Box(modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        if (useBanner) {
            ToastBanner(
                bannerUrl = ev.bannerUrl,
                userId = ev.user.id,
                name = name,
                avatarUrl = ev.user.avatarUrl,
                message = line,
                progress = progress,
                frameUrl = ev.user.frameUrl,
                frameMime = ev.user.frameMime,
                // Slightly smaller frame than lucky; modest type bump (kept
                // small enough that long names stay inside the bar).
                heightDp = ToastBannerDefaultH * 0.82f,
                textSizeBoost = 1f,
                textStartOfW = 0.33f,
                modifier = Modifier.fillMaxWidth().padding(horizontal = rdp(10)),
            )
        } else if (bannerReady == false) {
            Row(
                Modifier
                    .graphicsLayer {
                        alpha = progress
                        translationX = (1f - progress) * -48f
                        scaleX = 0.92f + 0.08f * progress
                        scaleY = 0.92f + 0.08f * progress
                    }
                    .clip(RoundedCornerShape(rdp(22)))
                    .background(Brush.horizontalGradient(listOf(Color(0xCC0EA5E9), Color(0x998B5CF6))))
                    .border(1.dp, Color(0x66FFFFFF), RoundedCornerShape(rdp(22)))
                    .padding(start = rdp(5), end = rdp(14), top = rdp(5), bottom = rdp(5)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                PersonAvatar(ev.user.id, name, ev.user.avatarUrl, rdp(36), frameUrl = ev.user.frameUrl, frameMime = ev.user.frameMime)
                Column(Modifier.widthIn(max = rdp(200))) {
                    XaniText(
                        line,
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
}
