package app.xani.feature.create

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

private data class SeatSpot(val id: Int, val x: Float, val y: Float)

/**
 * UpdatedFigma Arrange Room — drag seats, tap to claim host, Start Audio Room CTA.
 */
@Composable
internal fun CreateSeatArrange(
    copy: Copy,
    seatCount: Int,
    hostSeat: Int,
    onHost: (Int) -> Unit,
    onBack: () -> Unit,
    onStart: () -> Unit,
) {
    val n = seatCount.coerceIn(1, 35)
    BoxWithConstraints(
        Modifier
            .fillMaxSize()
            .background(Color(0xFF0B0818)),
    ) {
        val density = LocalDensity.current
        val wPx = with(density) { maxWidth.toPx() }
        val spots = remember(n, wPx) {
            mutableStateOf(layoutRows(n, wPx))
        }
        var dragId by remember { mutableIntStateOf(-1) }
        var dragOrigin by remember { mutableStateOf(Offset.Zero) }
        var dragDelta by remember { mutableStateOf(Offset.Zero) }
        val seatR = with(density) { rdp(27).toPx() }

        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(18), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .size(rdp(40))
                        .pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { CreateIco.Chevron(Color.White, rdp(18)) }
                Spacer(Modifier.weight(1f))
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    XaniText(copy.t(Copy.CreateArrangeRoom), Type.LabelBold, color = Color.White, fontSizeOverride = 17f)
                    XaniText(
                        copy.t(Copy.CreateArrangeHint, "n" to "$n"),
                        Type.Micro,
                        color = Color.White.copy(alpha = 0.35f),
                        fontSizeOverride = 12f,
                    )
                }
                Spacer(Modifier.weight(1f))
                Spacer(Modifier.size(rdp(40)))
            }

            Box(
                Modifier
                    .weight(1f)
                    .fillMaxWidth()
                    .verticalScroll(rememberScrollState()),
            ) {
                val canvasH = (spots.value.maxOfOrNull { it.y } ?: 200f) + seatR * 2 + 48f
                Box(
                    Modifier
                        .fillMaxWidth()
                        .height(with(density) { canvasH.toDp() }),
                ) {
                    spots.value.forEach { seat ->
                        val isHost = seat.id == hostSeat
                        val dragging = dragId == seat.id
                        val ox = if (dragging) seat.x + dragDelta.x else seat.x
                        val oy = if (dragging) seat.y + dragDelta.y else seat.y
                        Box(
                            Modifier
                                .zIndex(if (dragging) 10f else 1f)
                                .padding(
                                    start = with(density) { (ox - seatR).coerceAtLeast(0f).toDp() },
                                    top = with(density) { (oy - seatR).coerceAtLeast(0f).toDp() },
                                )
                                .size(rdp(54))
                                .border(
                                    rdp(2),
                                    if (isHost) CreateTokens.LiveAccent else Color.White.copy(alpha = 0.2f),
                                    CircleShape,
                                )
                                .background(
                                    if (isHost) CreateTokens.LiveAccent.copy(alpha = 0.22f)
                                    else Color.White.copy(alpha = 0.05f),
                                    CircleShape,
                                )
                                .pointerInput(seat.id) {
                                    detectDragGestures(
                                        onDragStart = {
                                            dragId = seat.id
                                            dragOrigin = Offset(seat.x, seat.y)
                                            dragDelta = Offset.Zero
                                        },
                                        onDragEnd = {
                                            if (dragDelta.getDistance() < 8f) onHost(seat.id)
                                            else {
                                                val list = spots.value.toMutableList()
                                                val i = list.indexOfFirst { it.id == seat.id }
                                                if (i >= 0) {
                                                    list[i] = list[i].copy(
                                                        x = (dragOrigin.x + dragDelta.x).coerceIn(seatR, wPx - seatR),
                                                        y = (dragOrigin.y + dragDelta.y).coerceAtLeast(seatR),
                                                    )
                                                    spots.value = list
                                                }
                                            }
                                            dragId = -1
                                            dragDelta = Offset.Zero
                                        },
                                        onDragCancel = {
                                            dragId = -1
                                            dragDelta = Offset.Zero
                                        },
                                        onDrag = { _, amount -> dragDelta += amount },
                                    )
                                },
                            contentAlignment = Alignment.Center,
                        ) {
                            CreateIco.Users(
                                if (isHost) Color(0xFFA78BFA) else Color.White.copy(alpha = 0.28f),
                                rdp(20),
                            )
                        }
                    }
                }
            }

            Box(
                Modifier
                    .padding(horizontal = rdp(18), vertical = rdp(14))
                    .fillMaxWidth()
                    .height(rdp(54))
                    .background(CreateTokens.LiveCta, RoundedCornerShape(rdp(27)))
                    .pressable(onClick = onStart),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.CreateStartAudioRoom), Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
            }
        }
    }
}

private fun layoutRows(count: Int, canvasW: Float): List<SeatSpot> {
    val cols = when {
        count <= 3 -> count.coerceAtLeast(1)
        count <= 24 -> 4
        else -> 5
    }
    val pad = 16f
    val usable = canvasW - pad * 2
    val cell = usable / cols
    val rowH = 70f
    val startY = 48f
    return List(count) { i ->
        SeatSpot(
            id = i,
            x = pad + (i % cols) * cell + cell / 2f,
            y = startY + (i / cols) * rowH,
        )
    }
}

/** Keep for older callers; prefer [CreateSeatArrange]. */
@Deprecated("Use CreateSeatArrange")
@Composable
internal fun SeatLayoutScreen(
    copy: Copy,
    count: Int,
    onBack: () -> Unit,
) {
    CreateSeatArrange(
        copy = copy,
        seatCount = count,
        hostSeat = 0,
        onHost = {},
        onBack = onBack,
        onStart = onBack,
    )
}

internal fun liveSeatCount(preset: Int, custom: String): Int {
    val typed = custom.toIntOrNull()
    return (typed ?: preset).coerceIn(1, 35)
}
