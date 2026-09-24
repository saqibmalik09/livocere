package app.xani.ui.components

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectVerticalDragGestures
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
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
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
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch

/**
 * The bottom sheet used over a broadcast: springs up from the bottom edge,
 * dims the room behind it, follows the finger on the handle (or a pull-down
 * on its list once at the top) and slides away before it unmounts, so closing
 * never pops. Motion is a single `translationY` on a graphics layer — no
 * layout pass per frame — and the scrim is drawn, not composed.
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
    // 1 = fully below the screen, 0 = resting. Dragging writes it directly.
    val offset = remember { Animatable(1f) }
    val state = remember { SheetMotion() }

    fun close() {
        if (state.closing) return
        state.closing = true
        scope.launch {
            offset.animateTo(1f, tween(220))
            onClose()
        }
    }
    fun settle(velocityPxPerSec: Float) {
        state.dragging = false
        val flingDown = velocityPxPerSec > 1400f
        if (offset.value > 0.32f || (flingDown && offset.value > 0.08f)) close()
        else scope.launch { offset.animateTo(0f, spring(dampingRatio = 0.85f, stiffness = Spring.StiffnessMediumLow)) }
    }
    fun dragBy(dyPx: Float) {
        val h = state.heightPx
        if (h <= 0f) return
        val next = (offset.value + dyPx / h).coerceIn(0f, 1f)
        scope.launch { offset.snapTo(next) }
    }

    LaunchedEffect(Unit) {
        offset.animateTo(0f, spring(dampingRatio = 0.86f, stiffness = 320f))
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
                if (available.y < 0f && offset.value > 0f && source == NestedScrollSource.UserInput) {
                    dragBy(available.y)
                    return Offset(0f, available.y)
                }
                return Offset.Zero
            }
            override suspend fun onPostFling(consumed: Velocity, available: Velocity): Velocity {
                if (state.dragging) settle(available.y)
                return Velocity.Zero
            }
        }
    }
    val handleDrag = Modifier.pointerInput(Unit) {
        var velocity = 0f
        detectVerticalDragGestures(
            onDragStart = { state.dragging = true; velocity = 0f },
            onDragEnd = { settle(velocity) },
            onDragCancel = { settle(0f) },
            onVerticalDrag = { change, amount ->
                change.consume()
                val dt = (change.uptimeMillis - change.previousUptimeMillis).coerceAtLeast(1L)
                velocity = amount / dt * 1000f
                dragBy(amount)
            },
        )
    }

    val shape = RoundedCornerShape(topStart = rdp(24), topEnd = rdp(24))
    Box(modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .drawBehind { drawRect(Color.Black.copy(alpha = 0.45f * (1f - offset.value.coerceIn(0f, 1f)))) }
                .pressable(pressedScale = 1f, onClick = { close() }),
        )
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .onSizeChanged { state.heightPx = it.height.toFloat() }
                .graphicsLayer { translationY = offset.value * size.height }
                .clip(shape)
                .background(background)
                .border(1.dp, Color(0x408B5CF6), shape)
                .navigationBarsPadding()
                .nestedScroll(nested),
        ) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(22))
                    .then(handleDrag),
                contentAlignment = Alignment.Center,
            ) {
                Box(
                    Modifier
                        .size(width = rdp(36), height = rdp(4))
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.22f)),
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
