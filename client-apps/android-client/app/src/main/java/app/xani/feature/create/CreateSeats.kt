package app.xani.feature.create

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.zIndex
import app.xani.feature.inbox.ChatIco
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlin.math.roundToInt

private const val SeatCols = 4
private const val SeatRows = 4
private const val SeatSlots = SeatCols * SeatRows

internal fun liveSeatCount(preset: Int, custom: String): Int {
    val typed = custom.toIntOrNull()
    return (typed ?: preset).coerceIn(1, SeatSlots)
}

@Composable
internal fun SeatLayoutScreen(
    copy: Copy,
    count: Int,
    onBack: () -> Unit,
) {
    val occ = remember { mutableStateListOf<Int>().also { it.addAll(List(SeatSlots) { 0 }) } }
    var lift by remember { mutableIntStateOf(-1) }
    var dragX by remember { mutableFloatStateOf(0f) }
    var dragY by remember { mutableFloatStateOf(0f) }
    LaunchedEffect(count) {
        val n = count.coerceIn(1, SeatSlots)
        for (i in 0 until SeatSlots) occ[i] = if (i < n) i + 1 else 0
        lift = -1
        dragX = 0f
        dragY = 0f
    }
    Column(
        Modifier
            .fillMaxSize()
            .background(LiveBg)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = rdp(12), vertical = rdp(10)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier.size(rdp(36)).pressable(onClick = onBack),
                contentAlignment = Alignment.Center,
            ) { ChatIco.Close(Color.White, rdp(18)) }
            Spacer(Modifier.weight(1f))
            XaniText(copy.t(Copy.CreateOrderSeats), Type.LabelStrong, color = Color.White, fontSizeOverride = 16f)
            Spacer(Modifier.weight(1f))
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(LiveBlue)
                    .pressable(onClick = onBack)
                    .padding(horizontal = rdp(14), vertical = rdp(6)),
            ) {
                XaniText(copy.t(Copy.CreateDone), Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
            }
        }
        XaniText(
            copy.t(Copy.CreateOrderSeatsHint),
            Type.Micro,
            color = LiveMute,
            fontSizeOverride = 12f,
            modifier = Modifier.padding(horizontal = rdp(20), vertical = rdp(4)),
        )
        BoxWithConstraints(
            Modifier
                .weight(1f)
                .fillMaxWidth()
                .padding(rdp(16))
                .clip(RoundedCornerShape(rdp(20)))
                .border(rdp(1), LiveLine, RoundedCornerShape(rdp(20)))
                .background(LiveCard)
                .padding(rdp(14)),
        ) {
            val density = LocalDensity.current
            val gap = with(density) { rdp(12).toPx() }
            val cell = ((constraints.maxWidth - gap * (SeatCols - 1)) / SeatCols.toFloat())
                .coerceAtLeast(with(density) { rdp(48).toPx() })
            Column(
                Modifier.fillMaxSize(),
                verticalArrangement = Arrangement.spacedBy(rdp(12)),
            ) {
                repeat(SeatRows) { row ->
                    Row(
                        Modifier.weight(1f).fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(rdp(12)),
                    ) {
                        repeat(SeatCols) { col ->
                            val slot = row * SeatCols + col
                            val seat = occ.getOrElse(slot) { 0 }
                            val dragging = lift == slot && seat != 0
                            Box(
                                Modifier
                                    .weight(1f)
                                    .fillMaxSize()
                                    .zIndex(if (dragging) 8f else 1f),
                                contentAlignment = Alignment.Center,
                            ) {
                                Box(
                                    Modifier
                                        .size(rdp(56))
                                        .clip(CircleShape)
                                        .background(if (seat == 0) Color(0xFF161A22) else if (seat == 1) LiveBlue else Color(0xFF2A3140))
                                        .border(rdp(1.5f), if (seat == 0) LiveLine else if (seat == 1) Color.White else Color(0xFF3A4250), CircleShape)
                                        .then(
                                            if (seat == 0) Modifier
                                            else Modifier
                                                .graphicsLayer {
                                                    translationX = if (dragging) dragX else 0f
                                                    translationY = if (dragging) dragY else 0f
                                                    scaleX = if (dragging) 1.08f else 1f
                                                    scaleY = if (dragging) 1.08f else 1f
                                                }
                                                .pointerInput(slot, seat, cell) {
                                                    detectDragGestures(
                                                        onDragStart = {
                                                            lift = slot
                                                            dragX = 0f
                                                            dragY = 0f
                                                        },
                                                        onDragEnd = {
                                                            val dc = (dragX / (cell + gap)).roundToInt()
                                                            val dr = (dragY / (cell + gap)).roundToInt()
                                                            val dest = (slot + dc + dr * SeatCols).coerceIn(0, SeatSlots - 1)
                                                            if (dest != slot) {
                                                                val a = occ[slot]
                                                                occ[slot] = occ[dest]
                                                                occ[dest] = a
                                                            }
                                                            lift = -1
                                                            dragX = 0f
                                                            dragY = 0f
                                                        },
                                                        onDragCancel = {
                                                            lift = -1
                                                            dragX = 0f
                                                            dragY = 0f
                                                        },
                                                        onDrag = { change, amount ->
                                                            change.consume()
                                                            dragX += amount.x
                                                            dragY += amount.y
                                                        },
                                                    )
                                                },
                                        ),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    if (seat != 0) {
                                        XaniText(
                                            if (seat == 1) copy.t(Copy.CreateSeatHost) else "$seat",
                                            Type.LabelBold,
                                            color = Color.White,
                                            fontSizeOverride = if (seat == 1) 10f else 15f,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        XaniText(
            copy.t(Copy.CreateSeatCount, "n" to "$count"),
            Type.Caption,
            color = LiveMute,
            fontSizeOverride = 13f,
            modifier = Modifier.padding(bottom = rdp(12)).align(Alignment.CenterHorizontally),
        )
    }
}
