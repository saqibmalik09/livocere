package app.xani.feature.create

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.net.MusicTrackData
import app.xani.feature.call.LiveSession
import app.xani.feature.call.LiveUi
import app.xani.i18n.Copy
import app.xani.ui.components.LiveSheet
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/** Compact chip on the host HUD while a track is mixed into the live. */
@Composable
internal fun LiveMusicChip(
    live: LiveUi,
    copy: Copy,
    ink: Color,
    pill: Color,
    pillBorder: Color,
    onClick: () -> Unit,
) {
    if (!live.musicOn) return
    Row(
        Modifier
            .padding(start = rdp(6))
            .clip(RoundedCornerShape(rdp(14)))
            .background(pill)
            .border(1.dp, pillBorder, RoundedCornerShape(rdp(14)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(10), vertical = rdp(5)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        CreateIco.Music(ink, rdp(12))
        Spacer(Modifier.width(rdp(4)))
        XaniText(
            live.musicTitle.ifBlank { copy.t(Copy.LiveMusic) },
            Type.LabelBold,
            color = ink,
            fontSizeOverride = 10f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.width(rdp(72)),
        )
    }
}

/** Where the host's background music comes from. */
private enum class MusicSource { Local, Library }

@Composable
internal fun LiveMusicSheet(
    live: LiveUi,
    copy: Copy,
    onPick: () -> Unit,
    onClose: () -> Unit,
) {
    // "This phone" (the original local pick) or "Library" (shared server
    // tracks). Both feed the same player/mixer — Library is an added source,
    // never a replacement for the local file flow.
    var source by remember { mutableStateOf(MusicSource.Local) }
    LiveSheet(onClose = onClose) { close ->
        Column(
            Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(8)),
            verticalArrangement = Arrangement.spacedBy(rdp(12)),
        ) {
            XaniText(copy.t(Copy.LiveMusic), Type.H2, color = Color.White, fontSizeOverride = 18f)
            XaniText(
                if (live.musicOn) live.musicTitle else copy.t(Copy.LiveMusicPick),
                Type.Caption,
                color = Color.White.copy(alpha = 0.7f),
                fontSizeOverride = 13f,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Row(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                MusicTab(
                    label = copy.t(Copy.LiveMusicLocal),
                    on = source == MusicSource.Local,
                    modifier = Modifier.weight(1f),
                    onClick = { source = MusicSource.Local },
                )
                MusicTab(
                    label = copy.t(Copy.LiveMusicLibrary),
                    on = source == MusicSource.Library,
                    modifier = Modifier.weight(1f),
                    onClick = { source = MusicSource.Library },
                )
            }
            if (source == MusicSource.Local) {
                Box(
                    Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(14)))
                        .background(Color.White.copy(alpha = 0.08f))
                        .pressable(onClick = onPick)
                        .padding(horizontal = rdp(14), vertical = rdp(12)),
                ) {
                    XaniText(copy.t(Copy.LiveMusicPick), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                }
            } else {
                LiveMusicLibraryList(
                    copy = copy,
                    activeTitle = if (live.musicOn) live.musicTitle else "",
                    onPickTrack = { track ->
                        // Same entry point local files use — one player, one
                        // mixing path. The https URL streams through the mixer.
                        LiveSession.setLiveMusic(Uri.parse(track.url), track.title)
                    },
                )
            }
            if (live.musicOn) {
                MusicGainSlider(
                    label = copy.t(Copy.LiveMusicVolume),
                    gain = live.musicGain,
                    onChange = { LiveSession.setLiveMusicGain(it) },
                )
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                ) {
                    MusicAction(
                        label = copy.t(if (live.musicPaused) Copy.LiveMusicResume else Copy.LiveMusicPause),
                        modifier = Modifier.weight(1f),
                        onClick = { LiveSession.setLiveMusicPaused(!live.musicPaused) },
                    )
                    MusicAction(
                        label = copy.t(Copy.LiveMusicLoop),
                        on = live.musicLoop,
                        modifier = Modifier.weight(1f),
                        onClick = { LiveSession.setLiveMusicLoop(!live.musicLoop) },
                    )
                }
                MusicAction(
                    label = copy.t(Copy.LiveMusicStop),
                    danger = true,
                    modifier = Modifier.fillMaxWidth(),
                    onClick = { LiveSession.clearLiveMusic(); close() },
                )
            }
        }
    }
}

@Composable
private fun MusicTab(
    label: String,
    on: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Box(
        modifier
            .clip(RoundedCornerShape(rdp(14)))
            .background(if (on) Color(0x338B5CF6) else Color.White.copy(alpha = 0.08f))
            .pressable(onClick = onClick)
            .padding(vertical = rdp(10)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = Color.White, fontSizeOverride = 13f, maxLines = 1)
    }
}

/**
 * The shared server library: the host taps a song to stream it through the
 * same mixer local files use. The list comes from a cached store, so on a slow
 * network it shows the last good catalog instead of an error; a track that
 * can't be reached fails on its own (onBgmFailed) without ending the room.
 */
@Composable
private fun LiveMusicLibraryList(
    copy: Copy,
    activeTitle: String,
    onPickTrack: (MusicTrackData) -> Unit,
) {
    val catalog by LiveMusicLibraryStore.state.collectAsState()
    LaunchedEffect(Unit) { LiveMusicLibraryStore.load() }
    val tracks = catalog.tracks
    if (tracks.isEmpty()) {
        Box(
            Modifier.fillMaxWidth().padding(vertical = rdp(18)),
            contentAlignment = Alignment.Center,
        ) {
            XaniText(
                copy.t(Copy.LiveMusicLibraryEmpty),
                Type.Caption,
                color = Color.White.copy(alpha = 0.6f),
                fontSizeOverride = 13f,
                maxLines = 2,
            )
        }
        return
    }
    LazyColumn(
        Modifier.fillMaxWidth().heightIn(max = rdp(220)),
        verticalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        items(tracks, key = { it.id }) { track ->
            val selected = activeTitle.isNotBlank() && activeTitle == track.title
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(if (selected) Color(0x338B5CF6) else Color.White.copy(alpha = 0.06f))
                    .pressable(onClick = { onPickTrack(track) })
                    .padding(horizontal = rdp(12), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CreateIco.Music(Color.White, rdp(14))
                Spacer(Modifier.width(rdp(8)))
                XaniText(
                    track.title.ifBlank { copy.t(Copy.LiveMusic) },
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 13f,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
private fun MusicAction(
    label: String,
    modifier: Modifier = Modifier,
    on: Boolean? = null,
    danger: Boolean = false,
    onClick: () -> Unit,
) {
    val bg = when {
        danger -> Color(0x33EF4444)
        on == true -> Color(0x338B5CF6)
        else -> Color.White.copy(alpha = 0.08f)
    }
    Box(
        modifier
            .clip(RoundedCornerShape(rdp(14)))
            .background(bg)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(12)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = Color.White, fontSizeOverride = 13f, maxLines = 1)
    }
}

@Composable
private fun MusicGainSlider(label: String, gain: Float, onChange: (Float) -> Unit) {
    val pct = ((gain - 0.05f) / 0.65f).coerceIn(0f, 1f)
    var trackPx by remember { mutableIntStateOf(0) }
    val density = LocalDensity.current
    val thumbPad = with(density) { ((trackPx * pct) - 8.dp.toPx()).coerceAtLeast(0f).toDp() }
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(rdp(6))) {
        XaniText(label, Type.Caption, color = Color.White.copy(alpha = 0.7f), fontSizeOverride = 12f)
        Box(
            Modifier
                .fillMaxWidth()
                .height(rdp(28))
                .onSizeChanged { trackPx = it.width }
                .pointerInput(Unit) {
                    detectTapGestures { p ->
                        if (size.width > 0) onChange(0.05f + 0.65f * (p.x / size.width).coerceIn(0f, 1f))
                    }
                }
                .pointerInput(Unit) {
                    detectHorizontalDragGestures(
                        onDragStart = { p ->
                            if (size.width > 0) onChange(0.05f + 0.65f * (p.x / size.width).coerceIn(0f, 1f))
                        },
                    ) { change, _ ->
                        change.consume()
                        if (size.width > 0) {
                            onChange(0.05f + 0.65f * (change.position.x / size.width).coerceIn(0f, 1f))
                        }
                    }
                },
            contentAlignment = Alignment.CenterStart,
        ) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(4))
                    .clip(RoundedCornerShape(rdp(2)))
                    .background(Color.White.copy(alpha = 0.16f)),
            )
            Box(
                Modifier
                    .fillMaxWidth(pct)
                    .height(rdp(4))
                    .clip(RoundedCornerShape(rdp(2)))
                    .background(Color(0xFFA78BFA)),
            )
            Box(
                Modifier
                    .padding(start = thumbPad)
                    .size(rdp(16))
                    .clip(CircleShape)
                    .background(Color.White),
            )
        }
    }
}

internal fun liveMusicTitle(ctx: Context, uri: Uri): String {
    var name = ""
    try {
        ctx.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
            if (c.moveToFirst()) name = c.getString(0).orEmpty()
        }
    } catch (_: Throwable) {
        name = ""
    }
    return name.substringBeforeLast('.').ifBlank { "…" }
}
