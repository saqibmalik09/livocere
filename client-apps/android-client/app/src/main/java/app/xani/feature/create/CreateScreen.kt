package app.xani.feature.create

import android.Manifest
import android.content.ContentUris
import android.content.Context
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.MediaStore
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import app.xani.core.isolate.runFeature
import app.xani.feature.inbox.CameraPreview
import app.xani.feature.inbox.ChatIco
import app.xani.feature.inbox.LocalThumb
import app.xani.feature.inbox.TextureHolder
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

private enum class CreateLane { Post, Live }

private enum class ShootMode { TenMin, Sixty, Fifteen, Photo, Text }

private data class LensFilter(val id: Int, val wash: Color)

private val Lens = listOf(
    LensFilter(0, Color.Transparent),
    LensFilter(1, Color(0x66E63946)),
    LensFilter(2, Color(0x55E8944A)),
    LensFilter(3, Color(0x554A7FC1)),
    LensFilter(4, Color(0x44D9AC86)),
)

internal val LiveBlue = Color(0xFF2B6EF2)
internal val LiveBg = Color(0xFF111318)
internal val LiveCard = Color(0xFF1A1D24)
internal val LiveLine = Color(0xFF2C313C)
internal val LiveMute = Color(0xFF8A8F98)

/**
 * TikTok-class capture + Go Live. Camera binds only while this tab is active and
 * Post is showing a camera mode. Filters are GPU washes, never CPU frame copies.
 */
@Composable
fun CreateScreen(
    copy: Copy,
    active: Boolean,
    onClose: () -> Unit,
) {
    var lane by rememberSaveable { mutableStateOf(CreateLane.Post) }
    BackHandler(enabled = active && lane == CreateLane.Post) { onClose() }
    if (lane == CreateLane.Live) {
        GoLivePane(copy = copy, active = active, onClose = onClose, onPost = { lane = CreateLane.Post })
    } else {
        PostStudio(
            copy = copy,
            active = active,
            onClose = onClose,
            onLive = { lane = CreateLane.Live },
        )
    }
}

@Composable
private fun PostStudio(
    copy: Copy,
    active: Boolean,
    onClose: () -> Unit,
    onLive: () -> Unit,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val holder = remember { TextureHolder() }
    var front by rememberSaveable { mutableStateOf(false) }
    var flash by rememberSaveable { mutableStateOf(false) }
    var mode by rememberSaveable { mutableStateOf(ShootMode.Photo) }
    var lens by rememberSaveable { mutableIntStateOf(0) }
    var more by rememberSaveable { mutableStateOf(false) }
    var text by rememberSaveable { mutableStateOf("") }
    var camOk by remember {
        mutableStateOf(
            context.checkSelfPermission(Manifest.permission.CAMERA) ==
                android.content.pm.PackageManager.PERMISSION_GRANTED,
        )
    }
    var thumb by remember { mutableStateOf<Uri?>(null) }
    var captured by remember { mutableStateOf<Uri?>(null) }
    var recording by remember { mutableStateOf(false) }
    var elapsed by remember { mutableIntStateOf(0) }
    var gallery by remember { mutableStateOf(false) }
    val cameraNeed = active && mode != ShootMode.Text
    val camPerm = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        camOk = granted
    }
    LaunchedEffect(cameraNeed) {
        if (!cameraNeed) return@LaunchedEffect
        val ok = context.checkSelfPermission(Manifest.permission.CAMERA) == android.content.pm.PackageManager.PERMISSION_GRANTED
        if (ok) camOk = true else camPerm.launch(Manifest.permission.CAMERA)
    }
    LaunchedEffect(active) {
        if (active) thumb = withContext(Dispatchers.IO) { lastGallery(context) }
    }
    val capSec = when (mode) {
        ShootMode.TenMin -> 600
        ShootMode.Sixty -> 60
        ShootMode.Fifteen -> 15
        else -> 0
    }
    LaunchedEffect(recording, capSec) {
        if (!recording) return@LaunchedEffect
        val start = SystemClock.elapsedRealtime()
        while (recording) {
            delay(100)
            elapsed = ((SystemClock.elapsedRealtime() - start) / 1000L).toInt()
            if (capSec > 0 && elapsed >= capSec) {
                recording = false
                snap(holder, context, scope) { captured = it }
            }
        }
    }
    fun shutter() {
        when {
            mode == ShootMode.Text -> captured = null
            mode == ShootMode.Photo -> snap(holder, context, scope) { captured = it }
            recording -> {
                recording = false
                snap(holder, context, scope) { captured = it }
            }
            else -> {
                elapsed = 0
                recording = true
            }
        }
    }
    if (gallery) {
        DeviceGallery(
            copy = copy,
            onPick = { uri ->
                thumb = uri
                captured = uri
                gallery = false
            },
            onClose = { gallery = false },
        )
        return
    }
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        if (mode == ShootMode.Text) {
            Box(Modifier.fillMaxSize().background(Color(0xFF0A0A0C)), contentAlignment = Alignment.Center) {
                BasicTextField(
                    value = text,
                    onValueChange = { text = it.take(220) },
                    textStyle = Type.H2.copy(color = Color.White, textAlign = TextAlign.Center),
                    cursorBrush = SolidColor(Color.White),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = rdp(28)),
                    decorationBox = { inner ->
                        Box(contentAlignment = Alignment.Center) {
                            if (text.isEmpty()) {
                                XaniText(copy.t(Copy.CreateTextHint), Type.H2, color = Color.White.copy(alpha = 0.35f), align = TextAlign.Center)
                            }
                            inner()
                        }
                    },
                )
            }
        } else {
            CameraPreview(
                modifier = Modifier.fillMaxSize(),
                front = front,
                enabled = cameraNeed && camOk,
                holder = holder,
                fallback = Color(0xFF111111),
            )
            if (mode != ShootMode.Photo) {
                val wash = Lens.getOrElse(lens) { Lens[0] }.wash
                if (wash.alpha > 0f) Box(Modifier.fillMaxSize().background(wash))
            }
            if (more) GridOverlay()
        }
        if (flash) Box(Modifier.fillMaxSize().background(Color.White.copy(alpha = 0.08f)))
        Column(
            Modifier
                .fillMaxWidth()
                .statusBarsPadding()
                .padding(horizontal = rdp(14), vertical = rdp(10)),
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                ToolHit(onClose) { ChatIco.Close(Color.White, rdp(18)) }
                Spacer(Modifier.weight(1f))
                Row(
                    Modifier
                        .clip(RoundedCornerShape(rdp(20)))
                        .background(Color.White.copy(alpha = 0.16f))
                        .pressable { }
                        .padding(horizontal = rdp(14), vertical = rdp(7)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    CreateIco.Music(Color.White, rdp(14))
                    Spacer(Modifier.width(rdp(6)))
                    XaniText(copy.t(Copy.CreateAddSound), Type.Label, color = Color.White, fontSizeOverride = 12f)
                }
                Spacer(Modifier.weight(1f))
                ToolHit({ front = !front }) { ChatIco.FlipCam(Color.White, rdp(20)) }
            }
        }
        if (mode != ShootMode.Text) {
            Column(
                Modifier
                    .align(Alignment.TopEnd)
                    .statusBarsPadding()
                    .padding(top = rdp(56), end = rdp(10)),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(rdp(18)),
            ) {
                ToolHit({ flash = !flash }) { CreateIco.Flash(Color.White, rdp(20), off = !flash) }
                Box(Modifier.width(rdp(16)).height(1.dp).background(Color.White.copy(alpha = 0.4f)))
                ToolHit { ChatIco.Clock(Color.White, rdp(20)) }
                ToolHit { CreateIco.Grid(Color.White, rdp(20)) }
                ToolHit { CreateIco.Speed(Color.White, rdp(20)) }
                ToolHit { ChatIco.Emoji(Color.White, rdp(20)) }
                ToolHit({ more = !more }) { ChatIco.MoreH(Color.White, rdp(18)) }
            }
        }
        if (recording) {
            XaniText(
                formatClock(elapsed),
                Type.LabelBold,
                color = Color(0xFFFE2C55),
                fontSizeOverride = 16f,
                modifier = Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = rdp(52)),
            )
        }
        captured?.let {
            Box(
                Modifier
                    .align(Alignment.TopCenter)
                    .statusBarsPadding()
                    .padding(top = rdp(52))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color.Black.copy(alpha = 0.55f))
                    .padding(horizontal = rdp(12), vertical = rdp(6)),
            ) {
                XaniText(copy.t(Copy.CreateSaved), Type.Label, color = Color.White, fontSizeOverride = 12f)
            }
        }
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.78f))))
                .navigationBarsPadding()
                .padding(bottom = rdp(10)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            ModeRail(copy, mode) { mode = it; recording = false; if (it == ShootMode.Photo) lens = 0 }
            Spacer(Modifier.height(rdp(12)))
            if (mode != ShootMode.Photo && mode != ShootMode.Text) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(14)),
                ) {
                    Lens.forEach { f ->
                        val on = lens == f.id
                        Box(
                            Modifier
                                .size(if (on) rdp(52) else rdp(34))
                                .clip(CircleShape)
                                .then(if (on) Modifier.border(rdp(3), Color.White, CircleShape) else Modifier)
                                .background(if (f.id == 0) Color(0xFFEEEEEE) else f.wash.copy(alpha = 1f))
                                .pressable { lens = f.id },
                        )
                    }
                }
                Spacer(Modifier.height(rdp(14)))
            }
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(20)))
                    .pressable(onClick = onLive)
                    .padding(horizontal = rdp(28), vertical = rdp(10)),
            ) {
                XaniText(copy.t(Copy.CreateGoLive), Type.LabelBold, color = Color.White, fontSizeOverride = 20f)
            }
            Spacer(Modifier.height(rdp(8)))
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(28)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Box(
                    Modifier
                        .size(rdp(36))
                        .clip(RoundedCornerShape(rdp(8)))
                        .border(rdp(1), Color(0xFF555555), RoundedCornerShape(rdp(8)))
                        .background(Color(0xFF333333))
                        .pressable { gallery = true },
                ) {
                    if (thumb != null) {
                        LocalThumb(uri = thumb.toString(), modifier = Modifier.fillMaxSize(), fallback = Color(0xFF333333), maxEdge = 96)
                    }
                }
                Box(
                    Modifier
                        .size(rdp(74))
                        .clip(CircleShape)
                        .border(rdp(4), Color.White, CircleShape)
                        .pressable(pressedScale = 0.92f, onClick = { shutter() }),
                    contentAlignment = Alignment.Center,
                ) {
                    val inner = if (recording) rdp(28) else rdp(58)
                    Box(
                        Modifier
                            .size(inner)
                            .clip(if (recording) RoundedCornerShape(rdp(6)) else CircleShape)
                            .background(if (recording || mode != ShootMode.Photo && mode != ShootMode.Text) Color(0xFFFE2C55) else Color.White),
                    )
                }
                Box(Modifier.size(rdp(36)))
            }
            Spacer(Modifier.height(rdp(10)))
            XaniText(copy.t(Copy.CreatePost), Type.Label, color = Color.White.copy(alpha = 0.45f), fontSizeOverride = 13f)
        }
    }
}

@Composable
private fun GoLivePane(
    copy: Copy,
    active: Boolean,
    onClose: () -> Unit,
    onPost: () -> Unit,
) {
    var title by rememberSaveable { mutableStateOf("") }
    var audio by rememberSaveable { mutableStateOf(true) }
    var seats by rememberSaveable { mutableIntStateOf(8) }
    var custom by rememberSaveable { mutableStateOf("") }
    var cover by remember { mutableStateOf<Uri?>(null) }
    var live by remember { mutableStateOf(false) }
    var layout by remember { mutableStateOf(false) }
    var coverGallery by remember { mutableStateOf(false) }
    val chips = remember {
        listOf(Copy.CreateChipCode, Copy.CreateChipAma, Copy.CreateChipStudy)
    }
    val total = liveSeatCount(seats, custom)
    BackHandler(enabled = coverGallery) { coverGallery = false }
    BackHandler(enabled = layout) { layout = false }
    BackHandler(enabled = live && !layout && !coverGallery) { live = false }
    BackHandler(enabled = !live && !layout && !coverGallery) { onClose() }
    if (coverGallery) {
        DeviceGallery(
            copy = copy,
            onPick = { uri ->
                cover = uri
                coverGallery = false
            },
            onClose = { coverGallery = false },
        )
        return
    }
    if (layout) {
        SeatLayoutScreen(copy = copy, count = total, onBack = { layout = false })
        return
    }
    if (live) {
        Box(Modifier.fillMaxSize().background(Color.Black)) {
            CameraPreview(
                modifier = Modifier.fillMaxSize(),
                front = true,
                enabled = active && !audio,
                fallback = Color(0xFF0D0D12),
            )
            if (audio) Box(Modifier.fillMaxSize().background(LiveBg), contentAlignment = Alignment.Center) {
                CreateIco.Users(Color.White, rdp(48))
            }
            Row(
                Modifier.fillMaxWidth().statusBarsPadding().padding(rdp(16)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ToolHit({ live = false }) { ChatIco.Close(Color.White, rdp(18)) }
                Spacer(Modifier.weight(1f))
                Box(
                    Modifier.clip(RoundedCornerShape(rdp(6))).background(Color(0xFFFE2C55)).padding(horizontal = rdp(8), vertical = rdp(4)),
                ) {
                    XaniText(copy.t(Copy.LiveBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
                }
            }
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .padding(rdp(20))
                    .fillMaxWidth()
                    .height(rdp(48))
                    .clip(RoundedCornerShape(rdp(24)))
                    .background(Color(0xFFFE2C55))
                    .pressable { live = false },
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.CreateEndLive), Type.LabelBold, color = Color.White, fontSizeOverride = 15f)
            }
        }
        return
    }
    Column(
        Modifier
            .fillMaxSize()
            .background(LiveBg)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(12)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ToolHit(onClose) { ChatIco.Close(Color.White, rdp(18)) }
            Spacer(Modifier.weight(1f))
            XaniText(copy.t(Copy.CreateGoLiveTitle), Type.LabelStrong, color = Color.White, fontSizeOverride = 16f)
            Spacer(Modifier.weight(1f))
            ChatIco.MoreH(Color.White, rdp(20))
        }
        Column(Modifier.weight(1f).padding(horizontal = rdp(16))) {
            Row(Modifier.padding(top = rdp(8), bottom = rdp(14)), verticalAlignment = Alignment.CenterVertically) {
                Box(
                    Modifier
                        .size(rdp(56))
                        .clip(RoundedCornerShape(rdp(12)))
                        .border(rdp(1), LiveLine, RoundedCornerShape(rdp(12)))
                        .background(Brush.linearGradient(listOf(Color(0xFF3A4A63), Color(0xFF12151C))))
                        .pressable { coverGallery = true },
                    contentAlignment = Alignment.Center,
                ) {
                    if (cover != null) {
                        LocalThumb(uri = cover.toString(), modifier = Modifier.fillMaxSize(), fallback = Color(0xFF232A38), maxEdge = 160)
                    } else {
                        CreateIco.Photo(Color.White.copy(alpha = 0.85f), rdp(18))
                    }
                    Box(
                        Modifier
                            .align(Alignment.BottomEnd)
                            .size(rdp(18))
                            .clip(CircleShape)
                            .background(LiveBlue)
                            .border(rdp(2), LiveBg, CircleShape),
                        contentAlignment = Alignment.Center,
                    ) {
                        ChatIco.Pencil(Color.White, rdp(9))
                    }
                }
                Spacer(Modifier.width(rdp(12)))
                Column {
                    XaniText(copy.t(Copy.CreateCover), Type.Label, color = Color.White, fontSizeOverride = 13f)
                    XaniText(copy.t(Copy.CreateCoverHint), Type.Micro, color = LiveMute, fontSizeOverride = 11f)
                }
            }
            Box(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(10)))
                    .border(rdp(1), LiveLine, RoundedCornerShape(rdp(10)))
                    .background(LiveCard)
                    .padding(horizontal = rdp(12), vertical = rdp(12)),
            ) {
                BasicTextField(
                    value = title,
                    onValueChange = { title = it.take(80) },
                    textStyle = Type.Label.copy(color = Color.White),
                    cursorBrush = SolidColor(Color.White),
                    modifier = Modifier.fillMaxWidth(),
                    decorationBox = { inner ->
                        Box {
                            if (title.isEmpty()) XaniText(copy.t(Copy.CreateLiveHint), Type.Label, color = Color.White.copy(alpha = 0.45f), fontSizeOverride = 13f)
                            inner()
                        }
                    },
                )
            }
            Spacer(Modifier.height(rdp(10)))
            Row(horizontalArrangement = Arrangement.spacedBy(rdp(6))) {
                chips.forEach { key ->
                    val label = copy.t(key)
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .border(rdp(1), LiveLine, RoundedCornerShape(rdp(14)))
                            .background(Color(0xFF1E222B))
                            .pressable { if (title.isBlank()) title = label }
                            .padding(horizontal = rdp(10), vertical = rdp(6)),
                    ) {
                        XaniText(label, Type.Micro, color = Color(0xFF9FB4E8), fontSizeOverride = 11f)
                    }
                }
            }
            Spacer(Modifier.height(rdp(16)))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(10)))
                    .border(rdp(1), LiveLine, RoundedCornerShape(rdp(10)))
                    .background(LiveCard)
                    .padding(rdp(3)),
            ) {
                listOf(false, true).forEach { audioOnly ->
                    val on = audio == audioOnly
                    Box(
                        Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(rdp(8)))
                            .background(if (on) LiveBlue else Color.Transparent)
                            .pressable { audio = audioOnly }
                            .padding(vertical = rdp(8)),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(
                            copy.t(if (audioOnly) Copy.CreateAudioOnly else Copy.CreateVideo),
                            Type.Label,
                            color = if (on) Color.White else LiveMute,
                            fontSizeOverride = 13f,
                        )
                    }
                }
            }
            Spacer(Modifier.height(rdp(16)))
            XaniText(copy.t(Copy.CreateRoomSize), Type.Micro, color = LiveMute, fontSizeOverride = 12f)
            Spacer(Modifier.height(rdp(8)))
            Row(horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                listOf(4, 6, 8, 10).forEach { n ->
                    val on = seats == n && custom.isBlank()
                    Box(
                        Modifier
                            .weight(1f)
                            .clip(RoundedCornerShape(rdp(8)))
                            .border(rdp(if (on) 1.5f else 1f), if (on) LiveBlue else LiveLine, RoundedCornerShape(rdp(8)))
                            .background(if (on) Color(0xFF1E2C4D) else LiveCard)
                            .pressable {
                                seats = n
                                custom = ""
                            }
                            .padding(vertical = rdp(10)),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText("$n", Type.LabelStrong, color = Color.White, fontSizeOverride = 13f)
                    }
                }
            }
            Spacer(Modifier.height(rdp(8)))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(8)))
                    .border(rdp(1), LiveLine, RoundedCornerShape(rdp(8)))
                    .background(LiveCard)
                    .padding(horizontal = rdp(12), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CreateIco.Users(LiveMute, rdp(16))
                Spacer(Modifier.width(rdp(8)))
                XaniText(copy.t(Copy.CreateSeats), Type.Caption, color = LiveMute, fontSizeOverride = 13f, modifier = Modifier.weight(1f))
                BasicTextField(
                    value = custom,
                    onValueChange = { v -> custom = v.filter { it.isDigit() }.take(3) },
                    textStyle = Type.Caption.copy(color = Color(0xFF5B6270), textAlign = TextAlign.End),
                    cursorBrush = SolidColor(LiveMute),
                    singleLine = true,
                    modifier = Modifier.width(rdp(56)),
                    decorationBox = { inner ->
                        Box(contentAlignment = Alignment.CenterEnd) {
                            if (custom.isEmpty()) XaniText(copy.t(Copy.CreateSeatsHint), Type.Micro, color = Color(0xFF5B6270), fontSizeOverride = 12f)
                            inner()
                        }
                    },
                )
            }
            Spacer(Modifier.height(rdp(8)))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(8)))
                    .border(rdp(1), LiveBlue.copy(alpha = 0.55f), RoundedCornerShape(rdp(8)))
                    .background(Color(0xFF1E2C4D))
                    .pressable { layout = true }
                    .padding(horizontal = rdp(12), vertical = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CreateIco.Users(Color.White, rdp(16))
                Spacer(Modifier.width(rdp(8)))
                Column(Modifier.weight(1f)) {
                    XaniText(copy.t(Copy.CreateSeatLayout), Type.Label, color = Color.White, fontSizeOverride = 13f)
                    XaniText(copy.t(Copy.CreateSeatCount, "n" to "$total"), Type.Micro, color = LiveMute, fontSizeOverride = 11f)
                }
                ChatIco.Chevron(Color.White.copy(alpha = 0.85f), rdp(16))
            }
        }
        Column(Modifier.padding(horizontal = rdp(16), vertical = rdp(14))) {
            Row(
                Modifier.fillMaxWidth().padding(bottom = rdp(12)),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                XaniText(
                    copy.t(Copy.CreatePost),
                    Type.Label,
                    color = Color.White.copy(alpha = 0.5f),
                    fontSizeOverride = 14f,
                    modifier = Modifier.pressable(onClick = onPost),
                )
                Spacer(Modifier.width(rdp(26)))
                XaniText(copy.t(Copy.CreateGoLive), Type.LabelStrong, color = Color.White, fontSizeOverride = 14f)
            }
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(48))
                    .clip(RoundedCornerShape(rdp(24)))
                    .background(LiveBlue)
                    .pressable { live = true },
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.CreateGoLiveBtn), Type.LabelBold, color = Color.White, fontSizeOverride = 15f)
            }
        }
    }
}

@Composable
private fun ModeRail(copy: Copy, mode: ShootMode, onPick: (ShootMode) -> Unit) {
    Row(
        Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = rdp(12)),
        horizontalArrangement = Arrangement.spacedBy(rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ShootMode.entries.forEach { m ->
            val on = mode == m
            val label = when (m) {
                ShootMode.TenMin -> copy.t(Copy.Create10m)
                ShootMode.Sixty -> copy.t(Copy.Create60s)
                ShootMode.Fifteen -> copy.t(Copy.Create15s)
                ShootMode.Photo -> copy.t(Copy.CreatePhoto)
                ShootMode.Text -> copy.t(Copy.CreateText)
            }
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(if (on) Color.White else Color.Transparent)
                    .pressable { onPick(m) }
                    .padding(horizontal = rdp(10), vertical = rdp(4)),
            ) {
                XaniText(label, Type.Label, color = if (on) Color.Black else Color.White.copy(alpha = 0.55f), fontSizeOverride = 12f)
            }
        }
    }
}

@Composable
private fun GridOverlay() {
    Column(Modifier.fillMaxSize()) {
        repeat(3) {
            Row(Modifier.weight(1f).fillMaxWidth()) {
                repeat(3) {
                    Box(
                        Modifier
                            .weight(1f)
                            .fillMaxSize()
                            .border(0.5.dp, Color.White.copy(alpha = 0.28f)),
                    )
                }
            }
        }
    }
}

@Composable
private fun ToolHit(onClick: () -> Unit = {}, icon: @Composable () -> Unit) {
    Box(
        Modifier.size(rdp(36)).pressable(role = Role.Button, pressedScale = 0.92f, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { icon() }
}

private fun formatClock(sec: Int): String {
    val m = sec / 60
    val s = sec % 60
    return "%d:%02d".format(m, s)
}

private fun snap(holder: TextureHolder, context: Context, scope: CoroutineScope, done: (Uri) -> Unit) {
    val view = holder.view
    if (view == null || !view.isAvailable) return
    view.post {
        val bmp = view.bitmap ?: return@post
        scope.launch(Dispatchers.IO) {
            val dir = File(context.cacheDir, "captures").apply { mkdirs() }
            val file = File.createTempFile("cap_", ".jpg", dir)
            val ok = runFeature(false) {
                file.outputStream().use { bmp.compress(android.graphics.Bitmap.CompressFormat.JPEG, 88, it) }
                true
            }
            bmp.recycle()
            if (ok) {
                val uri = FileProvider.getUriForFile(context, "${context.packageName}.files", file)
                Handler(Looper.getMainLooper()).post { done(uri) }
            }
        }
    }
}

private fun lastGallery(context: Context): Uri? = runFeature(null) {
    val uri = MediaStore.Files.getContentUri("external")
    context.contentResolver.query(
        uri,
        arrayOf(MediaStore.Files.FileColumns._ID),
        "${MediaStore.Files.FileColumns.MEDIA_TYPE}=? OR ${MediaStore.Files.FileColumns.MEDIA_TYPE}=?",
        arrayOf(
            MediaStore.Files.FileColumns.MEDIA_TYPE_IMAGE.toString(),
            MediaStore.Files.FileColumns.MEDIA_TYPE_VIDEO.toString(),
        ),
        "${MediaStore.Files.FileColumns.DATE_ADDED} DESC",
    )?.use { c ->
        if (!c.moveToFirst()) return@runFeature null
        ContentUris.withAppendedId(uri, c.getLong(0))
    }
}
