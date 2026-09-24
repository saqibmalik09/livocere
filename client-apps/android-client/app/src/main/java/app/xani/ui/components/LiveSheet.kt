package app.xani.ui.components

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutLinearInEasing
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitVerticalTouchSlopOrCancellation
import androidx.compose.foundation.gestures.verticalDrag
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch

/**
 * The bottom sheet used over a broadcast: springs up from the bottom edge,
 * dims the room behind it, follows the finger anywhere on its surface (the
 * handle, the header, the bar — and its list once that is at the top) and
 * slides away before it unmounts, so closing never pops.
 *
 * Motion is a single `translationY` on a graphics layer, read from two
 * states: the resting/animated [Animatable] and the finger's live drag. The
 * drag writes a plain float per move event — no coroutine per frame, no
 * layout pass — and the scrim is drawn, not composed.
 *
 * [content] receives `close`, which animates out and then calls [onClose].
 */
@Composable
fun LiveSheet(
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
    background: Brush = Brush.verticalGradient(listOf(Color(0xFF1B1430), Color(0xFF110C21))),
    content: @Composable ColumnScope.(close: () -> Unit) -> Unit,
) {
    val scope = rememberCoroutineScope()
    // 1 = fully below the screen, 0 = resting. Fraction of the sheet's height.
    val offset = remember { Animatable(1f) }
    val state = remember { SheetMotion() }
    // The finger's live displacement, in px, on top of [offset].
    var dragPx by remember { mutableFloatStateOf(0f) }

    fun fraction(): Float {
        val h = state.heightPx
        return if (h <= 0f) offset.value else (offset.value + dragPx / h).coerceIn(0f, 1f)
    }
    fun close() {
        if (state.closing) return
        state.closing = true
        scope.launch {
            offset.snapTo(fraction()); dragPx = 0f
            offset.animateTo(1f, tween(170, easing = FastOutLinearInEasing))
            onClose()
        }
    }
    fun settle(velocityPxPerSec: Float) {
        state.dragging = false
        val at = fraction()
        // Generous close: a quarter of the sheet's height, or any real
        // downward fling, dismisses. Closing must never feel like a fight.
        val flingDown = velocityPxPerSec > 800f
        val flingUp = velocityPxPerSec < -900f
        if (!flingUp && (at > 0.25f || (flingDown && at > 0.04f))) {
            close()
        } else {
            scope.launch {
                offset.snapTo(at); dragPx = 0f
                offset.animateTo(
                    0f,
                    spring(dampingRatio = 0.82f, stiffness = Spring.StiffnessMediumLow),
                    initialVelocity = if (velocityPxPerSec < 0f && state.heightPx > 0f) velocityPxPerSec / state.heightPx else 0f,
                )
            }
        }
    }
    fun dragBy(dyPx: Float) {
        if (state.closing) return
        val h = state.heightPx
        if (h <= 0f) return
        // Resist above the resting position so an upward pull feels anchored.
        val raw = dragPx + dyPx
        dragPx = if (offset.value * h + raw < 0f) raw * 0.25f else raw
    }

    LaunchedEffect(Unit) {
        offset.animateTo(0f, spring(dampingRatio = 0.86f, stiffness = 340f))
    }
    BackHandler { close() }

    val nested = remember {
        object : NestedScrollConnection {
            override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset {
                // List is at its top and the finger keeps pulling down: the sheet follows.
                if (available.y > 0f && source == NestedScrollSource.UserInput) {
                    state.dragging = true
                    dragBy(available.y)
                    return Offset(0f, available.y)
                }
                return Offset.Zero
            }
            override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
                // Sheet is pulled down and the finger goes back up: retract first.
                if (available.y < 0f && dragPx > 0f && source == NestedScrollSource.UserInput) {
                    val take = maxOf(available.y, -dragPx)
                    dragBy(take)
                    return Offset(0f, take)
                }
                return Offset.Zero
            }
            override suspend fun onPreFling(available: Velocity): Velocity {
                if (state.dragging) { settle(available.y); return available }
                return Velocity.Zero
            }
            override suspend fun onPostFling(consumed: Velocity, available: Velocity): Velocity {
                if (state.dragging) settle(available.y)
                return Velocity.Zero
            }
        }
    }
    // Whole-surface drag. Children that scroll vertically win their own
    // gesture (they consume first); everything else — handle, header rows,
    // horizontal lists, the bottom bar — hands the vertical pull to the sheet.
    val surfaceDrag = Modifier.pointerInput(Unit) {
        val tracker = VelocityTracker()
        awaitEachGesture {
            val down = awaitFirstDown(requireUnconsumed = false, pass = PointerEventPass.Initial)
            tracker.resetTracking()
            var pointer = down.id
            val start = awaitVerticalTouchSlopOrCancellation(pointer) { change, over ->
                change.consume()
                state.dragging = true
                tracker.addPosition(change.uptimeMillis, change.position)
                dragBy(over)
            } ?: return@awaitEachGesture
            pointer = start.id
            val done = verticalDrag(pointer) { change ->
                change.consume()
                tracker.addPosition(change.uptimeMillis, change.position)
                dragBy(change.positionChange().y)
            }
            settle(if (done) tracker.calculateVelocity().y else 0f)
        }
    }

    val shape = RoundedCornerShape(topStart = rdp(24), topEnd = rdp(24))
    Box(modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .drawBehind { drawRect(Color.Black.copy(alpha = 0.45f * (1f - fraction()))) }
                .pressable(pressedScale = 1f, onClick = { close() }),
        )
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .onSizeChanged { state.heightPx = it.height.toFloat() }
                .graphicsLayer { translationY = fraction() * size.height }
                .clip(shape)
                .background(background)
                .border(1.dp, Color(0x408B5CF6), shape)
                .navigationBarsPadding()
                .then(surfaceDrag)
                .nestedScroll(nested),
        ) {
            // A tall grab strip: the whole band is drag surface, not just the
            // painted pill, so a thumb landing anywhere near the top works.
            Box(
                Modifier.fillMaxWidth().height(rdp(30)),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    Modifier
                        .size(width = rdp(44), height = rdp(5))
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.28f)),
                )
            }
            content(::close)
        }
    }
}

private class SheetMotion {
    var heightPx = 0f
    var dragging = false
    var closing = false
}
