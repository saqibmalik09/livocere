package app.xani.feature.gift

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.media.ImageLoader
import app.xani.core.media.RemoteImage
import app.xani.feature.social.PersonAvatar
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Layout slots for admin-designed toast frames (lucky win, later welcome /
 * game). Assets are PNGs with a transparent circle on the left for the face
 * and an empty bar for the message — designed to these fractions of the
 * painted size so one compositor serves every kind.
 *
 *  · Avatar: diameter ≈ 78% of height, left inset ≈ 6% of height
 *  · Text: from ~ avatar centre+radius to 88% of width, vertically centred
 *  · Aspect: ~4.1:1 (matches the gift / welcome / games reference frames)
 */
private const val BANNER_ASPECT = 4.1f
private const val AVATAR_OF_H = 0.78f
private const val AVATAR_LEFT_OF_H = 0.06f
private const val TEXT_END_OF_W = 0.88f
private const val TEXT_TOP_OF_H = 0.28f
private const val TEXT_BOTTOM_OF_H = 0.72f

/**
 * True when [url] decoded into a bitmap. False when empty or unloadable —
 * callers fall back to the plain toast so a bad upload never blanks the win.
 */
@Composable
internal fun rememberBannerReady(url: String): Boolean? {
    if (url.isEmpty()) return false
    var ready by remember(url) { mutableStateOf<Boolean?>(null) }
    LaunchedEffect(url) {
        ready = null
        val ok = withContext(Dispatchers.IO) { ImageLoader.load(url, 720) != null }
        ready = ok
    }
    return ready
}

/**
 * One styled toast: admin frame + face in the left circle + message in the
 * bar. Slides in from the left and out the same way. Reusable for lucky gift
 * wins now; welcome and game wins plug the same slots later.
 *
 * [progress] 0 = fully off-left / faded, 1 = settled. The parent owns the
 * Animatable so enter and exit share one clock with the hold timer.
 */
@Composable
internal fun ToastBanner(
    bannerUrl: String,
    userId: Long,
    name: String,
    avatarUrl: String,
    message: String,
    progress: Float,
    modifier: Modifier = Modifier,
    frameUrl: String = "",
    frameMime: String = "",
    heightDp: Float = 72f,
) {
    val h = rdp(heightDp)
    val w = rdp(heightDp * BANNER_ASPECT)
    val avatar = h * AVATAR_OF_H
    val avatarLeft = h * AVATAR_LEFT_OF_H
    val density = LocalDensity.current
    val slidePx = with(density) { (w + rdp(24)).toPx() }
    Box(
        modifier
            .width(w)
            .height(h)
            .graphicsLayer {
                alpha = progress.coerceIn(0f, 1f)
                translationX = (1f - progress) * -slidePx
            },
    ) {
        RemoteImage(
            url = bannerUrl,
            modifier = Modifier.matchParentSize(),
            contentScale = ContentScale.FillBounds,
            maxEdge = 720,
            fallback = Color.Transparent,
        )
        Box(
            Modifier
                .align(Alignment.CenterStart)
                .padding(start = avatarLeft),
            contentAlignment = Alignment.Center,
        ) {
            PersonAvatar(userId, name, avatarUrl, avatar, frameUrl = frameUrl, frameMime = frameMime)
        }
        Box(
            Modifier
                .fillMaxHeight()
                .fillMaxWidth(TEXT_END_OF_W)
                .padding(
                    start = avatarLeft + avatar * 0.92f,
                    top = h * TEXT_TOP_OF_H,
                    bottom = h * (1f - TEXT_BOTTOM_OF_H),
                    end = rdp(8),
                ),
            contentAlignment = Alignment.CenterStart,
        ) {
            XaniText(
                message,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 12f,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                align = TextAlign.Start,
            )
        }
    }
}

/** Enter / exit helper shared by lucky / welcome / game overlays. */
@Composable
internal fun rememberBannerProgress(key: Any?, leaving: Boolean, enterMs: Int = 360, exitMs: Int = 240): Float {
    val x = remember(key) { Animatable(0f) }
    LaunchedEffect(key, leaving) {
        if (leaving) {
            x.animateTo(0f, tween(exitMs, easing = FastOutLinearInEasing))
        } else {
            x.snapTo(0f)
            x.animateTo(1f, tween(enterMs, easing = FastOutSlowInEasing))
        }
    }
    return x.value
}
