package app.xani.feature.inbox

import android.media.AudioManager
import android.os.SystemClock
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
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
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
import androidx.compose.ui.draw.scale
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import app.xani.core.device.DeviceClass
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.system.systemContentInsets
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke
import kotlinx.coroutines.delay

@Composable
fun AudioCallScreen(
    chat: InboxChat,
    copy: Copy,
    device: DeviceClass,
    onEnd: () -> Unit,
    onVideo: () -> Unit,
) {
    val ctx = LocalContext.current
    var muted by remember { mutableStateOf(false) }
    var speaker by remember { mutableStateOf(false) }
    var secs by remember { mutableIntStateOf(0) }
    val am = remember { ctx.getSystemService(AudioManager::class.java) }

    DisposableEffect(speaker, muted) {
        am?.mode = AudioManager.MODE_IN_COMMUNICATION
        am?.isSpeakerphoneOn = speaker
        am?.isMicrophoneMute = muted
        onDispose {
            am?.isSpeakerphoneOn = false
            am?.isMicrophoneMute = false
            am?.mode = AudioManager.MODE_NORMAL
        }
    }

    LaunchedEffect(Unit) {
        val start = SystemClock.elapsedRealtime()
        while (true) {
            delay(1_000)
            secs = ((SystemClock.elapsedRealtime() - start) / 1000).toInt()
        }
    }

    val pulse by rememberInfiniteTransition(label = "ring").animateFloat(
        initialValue = 0.96f,
        targetValue = 1.06f,
        animationSpec = infiniteRepeatable(tween(1400, easing = LinearEasing), RepeatMode.Reverse),
        label = "p",
    )

    Box(
        Modifier
            .fillMaxSize()
            .background(Color(0xFF1A1F2E)),
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .systemContentInsets(),
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CallRound(onClick = onEnd) {
                    VectorCanvas(
                        shapes = listOf(VShape.D("M14 4L7 11l7 7", stroke(Color.White, 1.8f))),
                        viewport = 22f,
                        modifier = Modifier.size(rdp(18)),
                    )
                }
                Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) {
                    XaniText(chat.name, Type.LabelBold, color = Color.White, fontSizeOverride = 17f)
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        VectorCanvas(
                            shapes = listOf(VShape.D("M5.5 1L6.8 4H10L7.4 5.9 8.4 9 5.5 7 2.6 9 3.6 5.9 1 4H4.2L5.5 1Z", fill(Color.White.copy(alpha = 0.45f)))),
                            viewport = 11f,
                            modifier = Modifier.size(rdp(11)),
                        )
                        XaniText(copy.t(Copy.InboxEncrypted), Type.Micro, color = Color.White.copy(alpha = 0.45f), fontSizeOverride = 11f)
                    }
                }
                CallRound { ChatIco.AddPerson(Color.White) }
            }
            Box(
                Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                contentAlignment = Alignment.Center,
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Box(contentAlignment = Alignment.Center) {
                        if (device != DeviceClass.Low) {
                            Box(
                                Modifier
                                    .size(rdp(220))
                                    .scale(pulse)
                                    .clip(CircleShape)
                                    .background(Color.White.copy(alpha = 0.04f)),
                            )
                        }
                        Box(
                            Modifier
                                .size(rdp(140))
                                .clip(CircleShape)
                                .background(chat.tint),
                            contentAlignment = Alignment.Center,
                        ) {
                            XaniText(chat.initials, Type.H1, color = Color.White, fontSizeOverride = 48f)
                        }
                    }
                    Spacer(Modifier.height(rdp(16)))
                    XaniText(
                        if (secs < 2) copy.t(Copy.InboxCalling) else "%02d:%02d".format(secs / 60, secs % 60),
                        Type.Label,
                        color = Color.White.copy(alpha = 0.55f),
                    )
                }
            }
            Column(
                modifier = Modifier
                    .padding(horizontal = rdp(12), vertical = rdp(16))
                    .clip(RoundedCornerShape(rdp(28)))
                    .background(Color.White.copy(alpha = 0.07f))
                    .border(rdp(1), Color.White.copy(alpha = 0.1f), RoundedCornerShape(rdp(28)))
                    .padding(vertical = rdp(20)),
            ) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                    CallCtl(copy.t(Copy.InboxSpeaker), speaker, { speaker = !speaker }) {
                        ChatIco.Speaker(Color.White, rdp(26), dim = !speaker)
                    }
                    CallCtl(copy.t(Copy.InboxVideo), false, onVideo) {
                        ChatIco.Video(Color.White, rdp(26))
                    }
                    CallCtl(if (muted) copy.t(Copy.InboxUnmute) else copy.t(Copy.InboxMute), muted, { muted = !muted }) {
                        ChatIco.Mute(Color.White, rdp(26), muted = muted)
                    }
                }
                Spacer(Modifier.height(rdp(16)))
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                    CallCtl(copy.t(Copy.InboxMore), false, { }) {
                        ChatIco.MoreH(Color.White, rdp(26))
                    }
                    CallCtl(copy.t(Copy.InboxShare), false, { }) {
                        ChatIco.Share(Color.White, rdp(26))
                    }
                    CallCtl(copy.t(Copy.InboxEnd), false, onEnd, red = true) {
                        ChatIco.Hangup(Color.White, rdp(28))
                    }
                }
            }
        }
    }
}

@Composable
fun VideoCallScreen(
    chat: InboxChat,
    copy: Copy,
    onEnd: () -> Unit,
) {
    val ctx = LocalContext.current
    var muted by remember { mutableStateOf(false) }
    var camOff by remember { mutableStateOf(false) }
    var speaker by remember { mutableStateOf(true) }
    var front by remember { mutableStateOf(true) }
    var secs by remember { mutableIntStateOf(0) }
    var camReady by remember { mutableStateOf(false) }
    val capture = rememberCaptureLaunchers(onPhoto = {}, onMedia = {}, onDocument = {})
    val am = remember { ctx.getSystemService(AudioManager::class.java) }

    LaunchedEffect(Unit) {
        capture.requestCamera { camReady = true }
        capture.requestMic { }
    }
    DisposableEffect(speaker, muted) {
        am?.mode = AudioManager.MODE_IN_COMMUNICATION
        am?.isSpeakerphoneOn = speaker
        am?.isMicrophoneMute = muted
        onDispose {
            am?.isSpeakerphoneOn = false
            am?.isMicrophoneMute = false
            am?.mode = AudioManager.MODE_NORMAL
        }
    }
    LaunchedEffect(Unit) {
        val start = SystemClock.elapsedRealtime()
        while (true) {
            delay(1_000)
            secs = ((SystemClock.elapsedRealtime() - start) / 1000).toInt()
        }
    }

    Box(Modifier.fillMaxSize().background(Color.Black)) {
        if (camReady && !camOff) {
            CameraPreview(Modifier.fillMaxSize(), front = !front, enabled = true, fallback = Color(0xFF050505))
        } else {
            Box(
                Modifier
                    .fillMaxSize()
                    .background(chat.tint.copy(alpha = 0.18f)),
            )
        }
        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .systemContentInsets(),
        ) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
                verticalAlignment = Alignment.Top,
            ) {
                Column(Modifier.weight(1f)) {
                    if (!muted) {
                        Row(
                            Modifier
                                .clip(RoundedCornerShape(rdp(20)))
                                .background(Color.Black.copy(alpha = 0.5f))
                                .padding(horizontal = rdp(10), vertical = rdp(4)),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Box(Modifier.size(rdp(6)).clip(CircleShape).background(Color(0xFF22C55E)))
                            Spacer(Modifier.width(rdp(6)))
                            XaniText(
                                if (secs < 1) copy.t(Copy.InboxConnecting) else "%02d:%02d".format(secs / 60, secs % 60),
                                Type.LabelBold,
                                color = Color.White,
                                fontSizeOverride = 11f,
                            )
                        }
                    }
                    Spacer(Modifier.height(rdp(10)))
                    XaniText(chat.name, Type.LabelBold, color = Color.White, fontSizeOverride = 17f)
                    XaniText(copy.t(Copy.InboxEncrypted), Type.Micro, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 11f)
                }
                Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(rdp(12))) {
                    CallRound(dark = true, onClick = { front = !front }) {
                        ChatIco.FlipCam(Color.White)
                    }
                    Box(
                        Modifier
                            .width(rdp(80))
                            .height(rdp(112))
                            .clip(RoundedCornerShape(rdp(14)))
                            .border(rdp(2), Color.White.copy(alpha = 0.18f), RoundedCornerShape(rdp(14))),
                    ) {
                        if (camReady && !camOff) {
                            CameraPreview(Modifier.fillMaxSize(), front = front, enabled = true)
                        } else {
                            Box(Modifier.fillMaxSize().background(Color(0xFF1A1A1A)), contentAlignment = Alignment.Center) {
                                XaniText(if (camOff) " " else "ME", Type.LabelBold, color = Color.White)
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.weight(1f))
            Row(
                modifier = Modifier
                    .padding(horizontal = rdp(12), vertical = rdp(12))
                    .clip(RoundedCornerShape(rdp(50)))
                    .background(Color(0xF2232323))
                    .padding(horizontal = rdp(12), vertical = rdp(10))
                    .fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                VideoCtl(onClick = { }) { ChatIco.MoreH(Color.White, rdp(22)) }
                VideoCtl(onClick = { camOff = !camOff }) { ChatIco.Video(Color.White, rdp(22), off = camOff) }
                VideoCtl(active = speaker, onClick = { speaker = !speaker }) {
                    ChatIco.Speaker(if (speaker) Color(0xFF111111) else Color.White, rdp(22), dim = !speaker)
                }
                VideoCtl(onClick = { muted = !muted }) { ChatIco.Mute(Color.White, rdp(22), muted = muted) }
                Box(
                    Modifier
                        .size(rdp(52))
                        .clip(CircleShape)
                        .background(Color(0xFFEF4444))
                        .pressable(role = Role.Button, onClick = onEnd),
                    contentAlignment = Alignment.Center,
                ) {
                    ChatIco.Hangup(Color.White, rdp(22))
                }
            }
        }
    }
}

@Composable
private fun CallRound(dark: Boolean = false, onClick: () -> Unit = {}, icon: @Composable () -> Unit) {
    Box(
        Modifier
            .size(rdp(44))
            .clip(CircleShape)
            .background(if (dark) Color(0xD9282828) else Color.White.copy(alpha = 0.12f))
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { icon() }
}

@Composable
private fun CallCtl(
    label: String,
    active: Boolean,
    onClick: () -> Unit,
    red: Boolean = false,
    icon: @Composable () -> Unit,
) {
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(rdp(8))) {
        Box(
            Modifier
                .size(rdp(64))
                .clip(CircleShape)
                .background(when {
                    red -> Color(0xFFEF4444)
                    active -> Color.White.copy(alpha = 0.25f)
                    else -> Color.White.copy(alpha = 0.12f)
                })
                .pressable(role = Role.Button, onClick = onClick),
            contentAlignment = Alignment.Center,
        ) { icon() }
        XaniText(label, Type.Caption, color = Color.White.copy(alpha = 0.75f), fontSizeOverride = 12f)
    }
}

@Composable
private fun VideoCtl(active: Boolean = false, onClick: () -> Unit, icon: @Composable () -> Unit) {
    Box(
        Modifier
            .size(rdp(52))
            .clip(CircleShape)
            .background(if (active) Color.White else Color.White.copy(alpha = 0.1f))
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { icon() }
}
