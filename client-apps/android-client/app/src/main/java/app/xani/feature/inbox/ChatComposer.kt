package app.xani.feature.inbox

import android.net.Uri
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.device.DeviceClass
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

@Composable
fun ChatComposer(
    copy: Copy,
    vanish: Boolean,
    reply: ChatMessage?,
    onClearReply: () -> Unit,
    onSend: (String) -> Unit,
    onMedia: (Uri, MsgKind) -> Unit,
    onAttachKind: (MsgKind, String) -> Unit,
    device: DeviceClass,
    modifier: Modifier = Modifier,
) {
    val ctx = LocalContext.current
    var draft by remember { mutableStateOf("") }
    var attach by remember { mutableStateOf(false) }
    var recording by remember { mutableStateOf(false) }
    var paused by remember { mutableStateOf(false) }
    var secs by remember { mutableIntStateOf(0) }
    val voice = remember { VoiceCapture(ctx) }
    val capture = rememberCaptureLaunchers(
        onPhoto = { onMedia(it, MsgKind.Image) },
        onMedia = { uri ->
            val kind = if (uri.toString().contains("video", ignoreCase = true)) MsgKind.Video else MsgKind.Image
            onMedia(uri, kind)
        },
        onDocument = { onMedia(it, MsgKind.Document) },
    )

    DisposableEffect(Unit) {
        onDispose { voice.cancel() }
    }

    LaunchedEffect(recording, paused) {
        if (!recording || paused) return@LaunchedEffect
        while (true) {
            delay(1_000)
            secs += 1
        }
    }

    val bg = if (vanish) Color(0xFF0D0D12) else Color.White
    val field = if (vanish) Color.White.copy(alpha = 0.06f) else Color(0xFFF0F0F0)
    val border = if (vanish) Color.White.copy(alpha = 0.1f) else Color(0xFFEBEBEB)
    val textColor = if (vanish) Color.White else Color(0xFF111111)
    val hint = if (vanish) Color.White.copy(alpha = 0.3f) else Color(0xFFAAAAAA)
    val icon = if (vanish) Color.White.copy(alpha = 0.5f) else Color(0xFF888888)

    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(bg)
            .border(rdp(1), border, RoundedCornerShape(0)),
    ) {
        if (reply != null) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(12), vertical = rdp(8)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .width(rdp(3))
                        .height(rdp(28))
                        .clip(RoundedCornerShape(rdp(2)))
                        .background(Brush.verticalGradient(listOf(Dark.Primary, Dark.Accent))),
                )
                Column(Modifier.weight(1f).padding(horizontal = rdp(10))) {
                    XaniText(copy.t(Copy.InboxReply), Type.LabelBold, color = Dark.Primary, fontSizeOverride = 11f)
                    XaniText(
                        reply.text.ifBlank { previewOf(reply) },
                        Type.Caption,
                        color = if (vanish) Color.White.copy(alpha = 0.7f) else Color(0xFF555555),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
                Box(
                    Modifier
                        .size(rdp(28))
                        .pressable { onClearReply() },
                    contentAlignment = Alignment.Center,
                ) {
                    ChatIco.Close(icon, rdp(14))
                }
            }
        }

        if (recording) {
            VoiceBar(
                copy = copy,
                secs = secs,
                paused = paused,
                vanish = vanish,
                animate = device != DeviceClass.Low,
                onPause = { paused = !paused },
                onCancel = {
                    voice.cancel()
                    recording = false
                    paused = false
                    secs = 0
                },
                onSend = {
                    val file = voice.stop()
                    recording = false
                    paused = false
                    val label = "%02d:%02d".format(secs / 60, secs % 60)
                    secs = 0
                    if (file != null) onMedia(Uri.fromFile(file), MsgKind.Voice)
                    else onAttachKind(MsgKind.Voice, copy.t(Copy.InboxVoiceHint) + " · " + label)
                },
            )
        } else {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = rdp(10), end = rdp(10), top = rdp(8), bottom = rdp(10)),
                verticalAlignment = Alignment.Bottom,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                Row(
                    modifier = Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(rdp(26)))
                        .background(field)
                        .padding(start = rdp(12), end = rdp(10), top = rdp(8), bottom = rdp(8)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    Box(
                        Modifier
                            .size(rdp(28))
                            .pressable { },
                        contentAlignment = Alignment.Center,
                    ) { ChatIco.Emoji(icon) }
                    BasicTextField(
                        value = draft,
                        onValueChange = { if (it.length <= 4000) draft = it },
                        modifier = Modifier.weight(1f),
                        textStyle = Type.Label.copy(color = textColor),
                        cursorBrush = SolidColor(Dark.Primary),
                        keyboardOptions = KeyboardOptions(
                            capitalization = KeyboardCapitalization.Sentences,
                            imeAction = ImeAction.Send,
                        ),
                        keyboardActions = KeyboardActions(onSend = {
                            if (draft.isNotBlank()) {
                                onSend(draft)
                                draft = ""
                                attach = false
                            }
                        }),
                        singleLine = false,
                        maxLines = 5,
                        decorationBox = { inner ->
                            Box {
                                if (draft.isEmpty()) {
                                    XaniText(copy.t(Copy.InboxTypeMessage), Type.Label, color = hint)
                                }
                                inner()
                            }
                        },
                    )
                    Box(
                        Modifier
                            .size(rdp(28))
                            .pressable { attach = !attach },
                        contentAlignment = Alignment.Center,
                    ) {
                        ChatIco.Paperclip(if (attach) Dark.Primary else icon)
                    }
                    if (draft.isBlank()) {
                        Box(
                            Modifier
                                .size(rdp(28))
                                .pressable {
                                    capture.requestCamera { capture.takePhoto() }
                                    attach = false
                                },
                            contentAlignment = Alignment.Center,
                        ) { ChatIco.Camera(icon) }
                    }
                }
                Box(
                    modifier = Modifier
                        .size(rdp(46))
                        .clip(CircleShape)
                        .background(Brush.linearGradient(listOf(Dark.Primary, Dark.Accent)))
                        .pressable(pressedScale = 0.9f) {
                            if (draft.isBlank()) {
                                capture.requestMic {
                                    if (voice.start()) {
                                        recording = true
                                        paused = false
                                        secs = 0
                                        attach = false
                                    }
                                }
                            } else {
                                onSend(draft)
                                draft = ""
                                attach = false
                            }
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    if (draft.isBlank()) ChatIco.Mic(Color.White, rdp(22))
                    else ChatIco.Send(Color.White, rdp(18))
                }
            }
        }

        if (attach && !recording) {
            AttachSheet(
                copy = copy,
                vanish = vanish,
                onGallery = { capture.pickMedia(); attach = false },
                onCamera = {
                    capture.requestCamera { capture.takePhoto() }
                    attach = false
                },
                onContact = { onAttachKind(MsgKind.Contact, "Contact card"); attach = false },
                onLocation = { onAttachKind(MsgKind.Location, "Shared location"); attach = false },
                onDocument = { capture.pickDocument(); attach = false },
                onPoll = { onAttachKind(MsgKind.Poll, "Weekend practice?"); attach = false },
                onEvent = { onAttachKind(MsgKind.Event, "Collab shoot · Sat 3pm"); attach = false },
                onAi = { onAttachKind(MsgKind.Ai, "AI image"); attach = false },
            )
        }
    }
}

@Composable
private fun VoiceBar(
    copy: Copy,
    secs: Int,
    paused: Boolean,
    vanish: Boolean,
    animate: Boolean,
    onPause: () -> Unit,
    onCancel: () -> Unit,
    onSend: () -> Unit,
) {
    val pulse by rememberInfiniteTransition(label = "voice").animateFloat(
        initialValue = 0.45f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(700, easing = LinearEasing), RepeatMode.Reverse),
        label = "pulse",
    )
    val bars = remember { intArrayOf(10, 18, 8, 22, 14, 26, 10, 20, 16, 12, 24, 8, 18, 28, 12, 16, 22, 9, 14, 20) }
    Column(Modifier.fillMaxWidth().padding(top = rdp(8), bottom = rdp(12))) {
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(16), vertical = rdp(6)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
        ) {
            Box(
                Modifier
                    .size(rdp(8))
                    .clip(CircleShape)
                    .background(Color(0xFFEF4444).copy(alpha = if (paused || !animate) 1f else pulse)),
            )
            XaniText("%02d:%02d".format(secs / 60, secs % 60), Type.LabelBold, color = if (vanish) Color.White else Color(0xFF111111))
            Row(
                Modifier.weight(1f),
                horizontalArrangement = Arrangement.spacedBy(rdp(2)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                bars.forEachIndexed { i, h ->
                    val scale = if (animate && !paused) (0.4f + ((secs + i) % 5) * 0.12f) else 0.55f
                    Box(
                        Modifier
                            .width(rdp(3))
                            .height(rdp((h * scale).toInt().coerceAtLeast(6)))
                            .clip(RoundedCornerShape(rdp(2)))
                            .background(Dark.Primary.copy(alpha = 0.7f)),
                    )
                }
            }
        }
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(16), vertical = rdp(4)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(12)),
        ) {
            Box(
                Modifier
                    .size(rdp(52))
                    .clip(CircleShape)
                    .background(Color(0xFFFEE2E2))
                    .pressable { onCancel() },
                contentAlignment = Alignment.Center,
            ) { ChatIco.Trash(Color(0xFFEF4444)) }
            Box(
                Modifier
                    .weight(1f)
                    .height(rdp(46))
                    .clip(RoundedCornerShape(rdp(23)))
                    .background(if (vanish) Color.White.copy(alpha = 0.08f) else Color(0xFFF5F5F5))
                    .pressable { onPause() },
                contentAlignment = Alignment.Center,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                    if (paused) ChatIco.Mic(if (vanish) Color.White else Color(0xFF111111), rdp(18))
                    else ChatIco.Pause(if (vanish) Color.White else Color(0xFF111111), rdp(16))
                    XaniText(
                        if (paused) copy.t(Copy.InboxResume) else copy.t(Copy.InboxPause),
                        Type.LabelBold,
                        fontSizeOverride = 15f,
                        color = if (vanish) Color.White else Color(0xFF111111),
                    )
                }
            }
            Box(
                Modifier
                    .size(rdp(52))
                    .clip(CircleShape)
                    .background(Color(0xFF111111))
                    .pressable { onSend() },
                contentAlignment = Alignment.Center,
            ) { ChatIco.SendTri(Color.White, rdp(18)) }
        }
    }
}

@Composable
private fun AttachSheet(
    copy: Copy,
    vanish: Boolean,
    onGallery: () -> Unit,
    onCamera: () -> Unit,
    onContact: () -> Unit,
    onLocation: () -> Unit,
    onDocument: () -> Unit,
    onPoll: () -> Unit,
    onEvent: () -> Unit,
    onAi: () -> Unit,
) {
    val items = listOf(
        Triple(copy.t(Copy.InboxGallery), 0, onGallery),
        Triple(copy.t(Copy.InboxCamera), 1, onCamera),
        Triple(copy.t(Copy.InboxContact), 2, onContact),
        Triple(copy.t(Copy.InboxLocation), 3, onLocation),
        Triple(copy.t(Copy.InboxDocument), 4, onDocument),
        Triple(copy.t(Copy.InboxPoll), 5, onPoll),
        Triple(copy.t(Copy.InboxEvent), 6, onEvent),
        Triple(copy.t(Copy.InboxAi), 7, onAi),
    )
    val bg = if (vanish) Color(0xFF0D0D12) else Color.White
    val tile = if (vanish) Color.White.copy(alpha = 0.08f) else Color(0xFFF5F5F5)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .background(bg)
            .padding(bottom = rdp(8)),
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .padding(top = rdp(8), bottom = rdp(4)),
            contentAlignment = Alignment.Center,
        ) {
            Box(
                Modifier
                    .width(rdp(36))
                    .height(rdp(4))
                    .clip(RoundedCornerShape(rdp(2)))
                    .background(Color(0xFFE0E0E0)),
            )
        }
        val rows = items.chunked(4)
        rows.forEach { row ->
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = rdp(8), vertical = rdp(4)),
                horizontalArrangement = Arrangement.SpaceEvenly,
            ) {
                row.forEach { (label, kind, action) ->
                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .pressable(role = Role.Button, onClick = action),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Box(
                            Modifier
                                .size(rdp(52))
                                .clip(CircleShape)
                                .background(tile),
                            contentAlignment = Alignment.Center,
                        ) {
                            when (kind) {
                                0 -> ChatIco.AttachGallery()
                                1 -> ChatIco.AttachCamera()
                                2 -> ChatIco.AttachContact()
                                3 -> ChatIco.AttachLocation()
                                4 -> ChatIco.AttachDocument()
                                5 -> ChatIco.AttachPoll()
                                6 -> ChatIco.AttachEvent()
                                else -> ChatIco.AttachAi()
                            }
                        }
                        Spacer(Modifier.height(rdp(6)))
                        XaniText(label, Type.Micro, color = if (vanish) Color.White.copy(alpha = 0.75f) else Color(0xFF444444), fontSizeOverride = 11f)
                    }
                }
                repeat(4 - row.size) { Spacer(Modifier.weight(1f)) }
            }
        }
        Row(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(16), vertical = rdp(8)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            XaniText(copy.t(Copy.InboxRecents), Type.LabelBold, color = if (vanish) Color.White.copy(alpha = 0.7f) else Color(0xFF555555), fontSizeOverride = 12f, modifier = Modifier.weight(1f))
            XaniText(
                copy.t(Copy.InboxSeeAll),
                Type.LabelBold,
                color = Dark.Primary,
                fontSizeOverride = 12f,
                modifier = Modifier.pressable(onClick = onGallery),
            )
        }
    }
}
