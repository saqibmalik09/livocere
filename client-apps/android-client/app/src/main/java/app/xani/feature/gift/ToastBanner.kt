package app.xani.feature.gift

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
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
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.unit.dp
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
 * game). Sized from **screen width** first so the strip stays large on phones;
 * height follows the frame aspect. No profile pic — the PNG's ornate left
 * art is the visual. Text starts after the LUCKY badge (~27% of width) and
 * ends before the right gem (~91%).
 */
private const val BANNER_ASPECT = 3.55f
private const val TEXT_START_OF_W = 0.27f
private const val TEXT_END_OF_W = 0.91f
private const val TEXT_BAND_OF_H = 0.44f
internal const val ToastBannerDefaultH = 168f
private const val WIDTH_OF_PARENT = 0.96f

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
        val ok = withContext(Dispatchers.IO) { ImageLoader.load(url, 1200) != null }
        ready = ok
    }
    return ready
}

/**
 * One styled toast: admin frame + win message in the bar. Slides in from the
 * left. [userId]/[name]/[avatarUrl]/[frameUrl] are kept for call-site
 * compatibility; the face is not drawn (the asset already owns the left art).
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
    heightDp: Float = ToastBannerDefaultH,
    /** Extra points on top of the height-based size (welcome wants a bit larger type). */
    textSizeBoost: Float = 0f,
    /**
     * Where the message starts as a fraction of banner width (default ~0.27
     * clears the left badge art). Bump slightly to nudge copy right.
     */
    textStartOfW: Float = TEXT_START_OF_W,
    /** Optional square icon (game listing / toast) drawn at the start of the bar. */
    leadingImageUrl: String = "",
    /** Optional square icon pinned to the far right of the frame (game listing). */
    trailingImageUrl: String = "",
    /** Extra inset from the right edge for [trailingImageUrl] (0 = flush-right pad). */
    trailingInsetOfW: Float = 0f,
    /** Draw the winner's face left of the message. Off for lucky / welcome. */
    showAvatar: Boolean = false,
) {
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val maxW = maxWidth
        val w = (maxW * WIDTH_OF_PARENT).coerceAtLeast(rdp(200f))
        val hFromWidth = w / BANNER_ASPECT
        val hWanted = rdp(heightDp)
        val h = maxOf(hFromWidth, hWanted * 0.85f).coerceAtMost(rdp(200f))
        val finalW = (h * BANNER_ASPECT).coerceAtMost(maxW)

        val startFrac = textStartOfW.coerceIn(0.06f, 0.55f)
        val textStart = finalW * startFrac
        val trailInset = trailingInsetOfW.coerceIn(0f, 0.35f)
        val textEndPad = if (trailingImageUrl.isNotEmpty()) {
            finalW * (0.16f + trailInset)
        } else {
            finalW * (1f - TEXT_END_OF_W)
        }
        val density = LocalDensity.current
        val slidePx = with(density) { (finalW + rdp(32)).toPx() }
        // Base size from banner height, then shrink for long copy / big amounts
        // so the bar never overflows (ellipsis is the last resort).
        val base = when {
            with(density) { h.toPx() } >= with(density) { rdp(150f).toPx() } -> 15f
            with(density) { h.toPx() } >= with(density) { rdp(120f).toPx() } -> 13f
            else -> 12f
        } + textSizeBoost
        val textSize = when {
            message.length > 52 -> (base - 3f).coerceAtLeast(10f)
            message.length > 40 -> (base - 2f).coerceAtLeast(10f)
            message.length > 30 -> (base - 1f).coerceAtLeast(11f)
            else -> base
        }

        Box(
            Modifier
                .align(Alignment.CenterStart)
                .offset(x = rdp(4))
                .width(finalW)
                .height(h)
                .clipToBounds()
                .graphicsLayer {
                    alpha = progress.coerceIn(0f, 1f)
                    translationX = (1f - progress) * -slidePx
                },
        ) {
            RemoteImage(
                url = bannerUrl,
                modifier = Modifier.matchParentSize(),
                contentScale = ContentScale.FillBounds,
                maxEdge = 1200,
                fallback = Color.Transparent,
            )
            Box(
                Modifier
                    .align(Alignment.CenterStart)
                    .fillMaxWidth()
                    .height(h * TEXT_BAND_OF_H)
                    .padding(start = textStart, end = textEndPad)
                    .clipToBounds(),
                contentAlignment = Alignment.CenterStart,
            ) {
                Row(
                    Modifier.fillMaxWidth().clipToBounds(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                ) {
                    if (showAvatar) {
                        Box(Modifier.offset(x = -rdp(3), y = rdp(3))) {
                            PersonAvatar(
                                userId,
                                name,
                                avatarUrl,
                                h * 0.46f,
                                frameUrl = frameUrl,
                                frameMime = frameMime,
                            )
                        }
                    }
                    if (leadingImageUrl.isNotEmpty()) {
                        RemoteImage(
                            url = leadingImageUrl,
                            modifier = Modifier
                                .offset(x = -rdp(3), y = rdp(3))
                                .size(h * 0.50f)
                                .clip(RoundedCornerShape(rdp(16))),
                            contentScale = ContentScale.Crop,
                            maxEdge = 256,
                            fallback = Color.Transparent,
                        )
                    }
                    XaniText(
                        message,
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = textSize,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        align = TextAlign.Start,
                        modifier = Modifier.weight(1f).clipToBounds(),
                    )
                }
            }
            if (trailingImageUrl.isNotEmpty()) {
                RemoteImage(
                    url = trailingImageUrl,
                    modifier = Modifier
                        .align(Alignment.CenterEnd)
                        .padding(end = rdp(9) + finalW * trailInset)
                        .size(h * 0.50f)
                        .clip(RoundedCornerShape(rdp(16))),
                    contentScale = ContentScale.Crop,
                    maxEdge = 256,
                    fallback = Color.Transparent,
                )
            }
        }
    }
}

/**
 * Compact live chip: opaque gradient paints on the first frame (never a blank
 * strip). An optional PNG tints the chip, then [bannerScrim] keeps light copy
 * over it readable — callers that draw dark copy pass [Color.Transparent] so
 * the artwork shows at full strength. The scrim only paints when there is a
 * banner. Slide is the same left-in / left-out as [ToastBanner].
 */
@Composable
internal fun LiveSlideChip(
    progress: Float,
    brush: Brush,
    modifier: Modifier = Modifier,
    bannerUrl: String = "",
    large: Boolean = false,
    bannerScrim: Color = Color(0x99021127),
    content: @Composable RowScope.() -> Unit,
) {
    val shape = RoundedCornerShape(rdp(if (large) 28 else 24))
    val pad = if (large) rdp(10) else rdp(8)
    Box(
        modifier
            .graphicsLayer {
                val p = progress.coerceIn(0f, 1f)
                alpha = p
                translationX = (1f - p) * -56f
                scaleX = 0.94f + 0.06f * p
                scaleY = 0.94f + 0.06f * p
            }
            .clip(shape)
            .background(brush)
            .border(1.5.dp, Color.White.copy(alpha = 0.7f), shape),
    ) {
        if (bannerUrl.isNotEmpty()) {
            RemoteImage(
                url = bannerUrl,
                modifier = Modifier.matchParentSize(),
                contentScale = ContentScale.Crop,
                maxEdge = 800,
                fallback = Color.Transparent,
            )
            if (bannerScrim.alpha > 0f) {
                Box(Modifier.matchParentSize().background(bannerScrim))
            }
        }
        Row(
            Modifier.padding(start = pad, end = pad + rdp(8), top = pad, bottom = pad),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            content = content,
        )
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
