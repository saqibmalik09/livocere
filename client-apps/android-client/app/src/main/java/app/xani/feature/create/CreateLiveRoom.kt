package app.xani.feature.create

import android.os.SystemClock
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.unit.dp
import app.xani.feature.inbox.CameraPreview
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

private data class LiveChatLine(
    val id: Int,
    val user: String,
    val text: String,
    val tint: Color,
)

/**
 * UpdatedFigma live room. Camera is a stable sibling — timer/viewer ticks never
 * remount the TextureView. Mic/Cam use Create icons (no emoji placeholders).
 */
@Composable
internal fun CreateLiveRoom(
    copy: Copy,
    active: Boolean,
    config: LiveRoomConfig,
    onEnd: () -> Unit,
) {
    var elapsed by remember { mutableIntStateOf(0) }
    var viewers by remember { mutableIntStateOf(143) }
    var micOn by remember { mutableStateOf(true) }
    var camOn by remember { mutableStateOf(true) }
    var draft by remember { mutableStateOf("") }
    val messages = remember {
        mutableStateListOf(
            LiveChatLine(1, "alex_v", "Hey! Just joined", Color(0xFFA78BFA)),
            LiveChatLine(2, "moon_r", "This is fire", Color(0xFFF472B6)),
            LiveChatLine(3, "jey", "Love the vibe!", Color(0xFF34D399)),
        )
    }
    val listState = rememberLazyListState()
    var msgSeq by remember { mutableIntStateOf(100) }

    LaunchedEffect(Unit) {
        val start = SystemClock.elapsedRealtime()
        while (true) {
            delay(1000)
            elapsed = ((SystemClock.elapsedRealtime() - start) / 1000L).toInt()
        }
    }
    LaunchedEffect(Unit) {
        while (true) {
            delay(8000)
            viewers = (viewers + (-2..4).random()).coerceAtLeast(10)
        }
    }
    LaunchedEffect(messages.size) {
        if (messages.isNotEmpty()) listState.animateScrollToItem(messages.lastIndex)
    }

    Box(
        Modifier
            .fillMaxSize()
            .then(
                if (config.isVideo) Modifier.background(Color.Black)
                else Modifier.background(CreateTokens.LiveSetupWash),
            ),
    ) {
        if (config.isVideo && camOn) {
            CameraPreview(
                modifier = Modifier.fillMaxSize(),
                front = config.frontCamera,
                enabled = active,
                fallback = Color(0xFF0D0D12),
            )
        } else if (!config.isVideo) {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Box(
                        Modifier
                            .size(rdp(88))
                            .clip(CircleShape)
                            .background(CreateTokens.LiveCta),
                        contentAlignment = Alignment.Center,
                    ) { CreateIco.SoftMic(Color.White, rdp(36)) }
                    Spacer(Modifier.height(rdp(12)))
                    XaniText(config.title, Type.LabelBold, color = CreateTokens.LiveInk, fontSizeOverride = 18f)
                    XaniText(
                        copy.t(Copy.CreateSeatCount, "n" to "${config.seats}"),
                        Type.Caption,
                        color = CreateTokens.LiveSub,
                        fontSizeOverride = 13f,
                    )
                }
            }
        } else {
            Box(Modifier.fillMaxSize().background(Color(0xFF0D0D12)), contentAlignment = Alignment.Center) {
                CreateIco.Cam(Color.White.copy(alpha = 0.4f), rdp(40), off = true)
            }
        }

        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(14), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(20)))
                        .background(CreateTokens.LivePill)
                        .pressable(onClick = onEnd)
                        .padding(horizontal = rdp(12), vertical = rdp(8)),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CreateIco.Close(Color.White, rdp(14))
                        Spacer(Modifier.width(rdp(6)))
                        XaniText(copy.t(Copy.CreateEndLive), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                    }
                }
                Spacer(Modifier.weight(1f))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(6)))
                        .background(Color(0xFFFE2C55))
                        .padding(horizontal = rdp(8), vertical = rdp(4)),
                ) {
                    XaniText(copy.t(Copy.LiveBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
                }
                Spacer(Modifier.width(rdp(8)))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(16)))
                        .background(CreateTokens.LivePill)
                        .padding(horizontal = rdp(10), vertical = rdp(6)),
                ) {
                    XaniText(formatLiveClock(elapsed), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                }
                Spacer(Modifier.width(rdp(8)))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(16)))
                        .background(CreateTokens.LivePill)
                        .padding(horizontal = rdp(10), vertical = rdp(6)),
                ) {
                    XaniText("$viewers", Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                }
            }

            Spacer(Modifier.weight(1f))

            LazyColumn(
                state = listState,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(rdp(160))
                    .padding(horizontal = rdp(12)),
                verticalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                items(messages, key = { it.id }) { m ->
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(CreateTokens.LivePill)
                            .padding(horizontal = rdp(10), vertical = rdp(6)),
                    ) {
                        XaniText(m.user, Type.LabelBold, color = m.tint, fontSizeOverride = 12f)
                        Spacer(Modifier.width(rdp(6)))
                        XaniText(m.text, Type.Caption, color = Color.White.copy(alpha = 0.92f), fontSizeOverride = 12f)
                    }
                }
            }

            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(12), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                Box(
                    Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(rdp(22)))
                        .background(CreateTokens.LivePill)
                        .padding(horizontal = rdp(14), vertical = rdp(10)),
                ) {
                    BasicTextField(
                        value = draft,
                        onValueChange = { draft = it.take(120) },
                        textStyle = Type.Caption.copy(color = Color.White),
                        cursorBrush = SolidColor(Color.White),
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                        decorationBox = { inner ->
                            Box {
                                if (draft.isEmpty()) {
                                    XaniText(
                                        copy.t(Copy.CreateLiveChatHint),
                                        Type.Caption,
                                        color = Color.White.copy(alpha = 0.45f),
                                        fontSizeOverride = 13f,
                                    )
                                }
                                inner()
                            }
                        },
                    )
                }
                LiveTool(active = micOn, onClick = { micOn = !micOn }) {
                    CreateIco.Mic(if (micOn) Color.White else Color.White.copy(alpha = 0.35f), rdp(18), off = !micOn)
                }
                if (config.isVideo) {
                    LiveTool(active = camOn, onClick = { camOn = !camOn }) {
                        CreateIco.Cam(if (camOn) Color.White else Color.White.copy(alpha = 0.35f), rdp(18), off = !camOn)
                    }
                }
                LiveTool(active = true, onClick = {
                    val t = draft.trim()
                    if (t.isEmpty()) return@LiveTool
                    msgSeq += 1
                    messages.add(LiveChatLine(msgSeq, "You", t, Color(0xFFA78BFA)))
                    if (messages.size > 40) messages.removeAt(0)
                    draft = ""
                }) {
                    CreateIco.Music(Color.White, rdp(16))
                }
            }
        }
    }
}

@Composable
private fun LiveTool(active: Boolean, onClick: () -> Unit, icon: @Composable () -> Unit) {
    Box(
        Modifier
            .size(rdp(42))
            .clip(CircleShape)
            .background(if (active) CreateTokens.LivePill else Color.Black.copy(alpha = 0.35f))
            .border(1.dp, Color.White.copy(alpha = 0.18f), CircleShape)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { icon() }
}

private fun formatLiveClock(sec: Int): String {
    val h = sec / 3600
    val m = (sec % 3600) / 60
    val s = sec % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%02d:%02d".format(m, s)
}
