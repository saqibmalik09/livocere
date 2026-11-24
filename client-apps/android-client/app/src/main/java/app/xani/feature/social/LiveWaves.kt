package app.xani.feature.social

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/** Pink used on Live-tab cards and the minimized-host LIVE chip. */
private val LivePink = Color(0xFFEC4899)

/**
 * Expanding rings around a live host's avatar — the same wave language as
 * the audio-stage speaking pulse, tinted for "this person is broadcasting".
 * The animated value is only read in draw, so lists of live rows re-draw
 * without recomposing every person cell.
 */
@Composable
fun LiveWaves(
    modifier: Modifier = Modifier,
    color: Color = LivePink,
) {
    val t by rememberInfiniteTransition(label = "live-waves").animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(durationMillis = 1200, easing = LinearEasing)),
        label = "wave",
    )
    Box(
        modifier.drawBehind {
            val base = size.minDimension / 2f
            val reach = base * 0.38f
            fun ring(p: Float) {
                drawCircle(
                    color = color.copy(alpha = (1f - p) * 0.55f),
                    radius = base + reach * p,
                    style = Stroke(width = 2.dp.toPx()),
                )
            }
            ring(t)
            ring((t + 0.5f) % 1f)
            drawCircle(
                color = color.copy(alpha = 0.9f),
                radius = base + 1.dp.toPx(),
                style = Stroke(width = 1.6.dp.toPx()),
            )
        },
    )
}

/** Compact LIVE chip with a pulsing dot — matches the Live-tab card badge. */
@Composable
fun LiveChip(copy: Copy, modifier: Modifier = Modifier) {
    val pulse by rememberInfiniteTransition(label = "live-chip").animateFloat(
        initialValue = 1f,
        targetValue = 0.35f,
        animationSpec = infiniteRepeatable(tween(850), RepeatMode.Reverse),
        label = "dot",
    )
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(6)))
            .background(Color(0xE6EC4899))
            .padding(horizontal = rdp(6), vertical = rdp(2)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(3)),
    ) {
        Box(
            Modifier
                .size(rdp(5))
                .clip(CircleShape)
                .background(Color.White.copy(alpha = pulse)),
        )
        XaniText(copy.t(Copy.LiveBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
    }
}

/**
 * Avatar slot with live waves + LIVE chip when [live] is true. Tapping the
 * framed area opens the broadcast when [onLiveClick] is set; otherwise the
 * content alone handles clicks.
 */
@Composable
fun LiveAvatarSlot(
    live: Boolean,
    copy: Copy,
    avatarSize: Dp,
    onLiveClick: (() -> Unit)? = null,
    content: @Composable () -> Unit,
) {
    val frame = if (live) avatarSize * 1.28f else avatarSize
    Box(
        Modifier
            .size(frame)
            .then(
                if (live && onLiveClick != null) {
                    Modifier.pressable(pressedScale = 0.94f, onClick = onLiveClick)
                } else {
                    Modifier
                },
            ),
        contentAlignment = Alignment.Center,
    ) {
        if (live) LiveWaves(Modifier.size(avatarSize * 1.18f))
        content()
        if (live) {
            LiveChip(
                copy = copy,
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = rdp(0)),
            )
        }
    }
}
