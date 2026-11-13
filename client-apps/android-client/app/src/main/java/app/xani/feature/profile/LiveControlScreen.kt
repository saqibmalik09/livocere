package app.xani.feature.profile

import androidx.activity.compose.BackHandler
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.isolate.runFeature
import app.xani.core.net.ApiResponse
import app.xani.core.net.LiveRoomData
import app.xani.core.net.Perm
import app.xani.core.net.Xani
import app.xani.feature.home.compactCount
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * Platform live control from the phone: find any open broadcast, pin it to
 * the top of everyone's Live tab (`live.pin`), or end it with a reason the
 * host is told (`live.end_any`).
 *
 * This is not the host's own room moderation (mute / kick / block a viewer,
 * in the live itself) — it is the console's Live page for a role that works
 * from the app. It is the Live lane of [ModerationScreen], which owns the
 * header and the back arrow; which buttons show follows the caller's
 * permissions, and the server re-checks both on every call regardless of
 * what this pane draws.
 */
@Composable
internal fun LiveControlPane(copy: Copy) {
    val scope = rememberCoroutineScope()
    val canPin = Xani.session.can(Perm.PinLive)
    val canEnd = Xani.session.can(Perm.EndAnyLive)

    var query by remember { mutableStateOf("") }
    var rooms by remember { mutableStateOf<List<LiveRoomData>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var busyRoom by remember { mutableStateOf(0L) }
    var ending by remember { mutableStateOf<LiveRoomData?>(null) }
    var toast by remember { mutableStateOf("") }
    // Why the list is empty, when the reason is not "nobody matched": no
    // permission, an old server without the endpoint, no connection. Saying
    // "no live matches" for those sends a moderator hunting a phantom host.
    var error by remember { mutableStateOf("") }

    // One request 350ms after the last keystroke; the empty query is the
    // "who is live right now" page, so the screen is never blank on open.
    // A leading @ is how people write a username — the search takes it either way.
    LaunchedEffect(query) {
        if (query.isNotEmpty()) delay(350)
        loading = true
        val r = runFeature<ApiResponse<List<LiveRoomData>>?>(null) {
            Xani.calls.modRooms(query.trim().removePrefix("@"))
        }
        rooms = r?.value ?: emptyList()
        error = when {
            r == null -> copy.t(Copy.LiveCtrlFailed)
            r.ok -> ""
            else -> r.message
        }
        loading = false
    }
    LaunchedEffect(toast) {
        if (toast.isEmpty()) return@LaunchedEffect
        delay(1800)
        toast = ""
    }

    // Only the reason sheet takes back here; the screen's own arrow and the
    // tab switch stay with ModerationScreen.
    BackHandler(enabled = ending != null) { ending = null }

    Box(Modifier.fillMaxSize()) {
        Column(Modifier.fillMaxSize().background(ProfileTokens.Bg2)) {
            LiveCtrlSearchField(copy, query) { query = it }

            LazyColumn(Modifier.fillMaxSize()) {
                if (loading && rooms.isEmpty()) {
                    item(key = "busy") {
                        Box(Modifier.fillMaxWidth().padding(rdp(24)), contentAlignment = Alignment.Center) {
                            Spinner(rdp(20), ProfileTokens.Accent)
                        }
                    }
                } else if (!loading && rooms.isEmpty()) {
                    item(key = "empty") {
                        XaniText(
                            error.ifBlank { copy.t(Copy.LiveCtrlEmpty) },
                            Type.Caption,
                            color = if (error.isBlank()) ProfileTokens.Muted else ProfileTokens.Danger,
                            fontSizeOverride = 14f,
                            modifier = Modifier.fillMaxWidth().padding(rdp(32)),
                            align = TextAlign.Center,
                        )
                    }
                }
                items(rooms.size, key = { rooms[it].id }) { i ->
                    val room = rooms[i]
                    LiveCtrlRow(
                        copy = copy,
                        room = room,
                        canPin = canPin,
                        canEnd = canEnd,
                        busy = busyRoom == room.id,
                        onPin = {
                            if (busyRoom != 0L) return@LiveCtrlRow
                            busyRoom = room.id
                            scope.launch {
                                val r = Xani.calls.livePin(room.id, !room.pinned)
                                busyRoom = 0L
                                val updated = r.data
                                if (r.ok && updated != null) {
                                    // Patch the row in place and keep pinned rooms on
                                    // top, the same order the Live tab will show.
                                    rooms = (rooms.filter { it.id != room.id } + updated)
                                        .sortedWith(liveCtrlOrder)
                                    toast = copy.t(
                                        if (updated.pinned) Copy.LiveCtrlPinnedDone else Copy.LiveCtrlUnpinnedDone,
                                    )
                                } else {
                                    toast = r.message
                                }
                            }
                        },
                        onEnd = { ending = room },
                    )
                    Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))
                }
            }
        }

        ending?.let { room ->
            LiveCtrlEndSheet(
                copy = copy,
                room = room,
                busy = busyRoom == room.id,
                onCancel = { ending = null },
                onConfirm = { reason ->
                    if (busyRoom != 0L) return@LiveCtrlEndSheet
                    if (reason.isBlank()) {
                        toast = copy.t(Copy.LiveCtrlReasonRequired)
                        return@LiveCtrlEndSheet
                    }
                    busyRoom = room.id
                    scope.launch {
                        val r = Xani.calls.liveForceEnd(room.id, reason.trim())
                        busyRoom = 0L
                        if (r.ok) {
                            ending = null
                            rooms = rooms.filter { it.id != room.id }
                            toast = copy.t(Copy.LiveCtrlEnded)
                        } else {
                            toast = r.message
                        }
                    }
                },
            )
        }

        if (toast.isNotEmpty()) {
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = rdp(28))
                    .clip(RoundedCornerShape(rdp(18)))
                    .background(Color(0xCC111111))
                    .padding(horizontal = rdp(16), vertical = rdp(9)),
            ) {
                XaniText(toast, Type.Label, color = Color.White, fontSizeOverride = 13f)
            }
        }
    }
}

/** Pinned first (newest pin highest), then busiest — the listing's own order. */
private val liveCtrlOrder = compareByDescending<LiveRoomData> { it.pinned }
    .thenByDescending { it.pinnedAtMs }
    .thenByDescending { it.viewers }
    .thenByDescending { it.startedAtMs }

@Composable
private fun LiveCtrlSearchField(copy: Copy, value: String, onChange: (String) -> Unit) {
    val shape = RoundedCornerShape(rdp(12))
    BasicTextField(
        value = value,
        onValueChange = { onChange(it.take(64)) },
        singleLine = true,
        textStyle = Type.Label.copy(color = ProfileTokens.Text),
        cursorBrush = SolidColor(ProfileTokens.Accent),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(16), vertical = rdp(12)),
        decorationBox = { field ->
            Box(
                Modifier
                    .fillMaxWidth()
                    .clip(shape)
                    .background(Color.White)
                    .border(rdp(1), ProfileTokens.Hairline, shape)
                    .padding(horizontal = rdp(14), vertical = rdp(12)),
            ) {
                if (value.isEmpty()) {
                    XaniText(copy.t(Copy.LiveCtrlSearchHint), Type.Label, color = ProfileTokens.Muted)
                }
                field()
            }
        },
    )
}

@Composable
private fun LiveCtrlRow(
    copy: Copy,
    room: LiveRoomData,
    canPin: Boolean,
    canEnd: Boolean,
    busy: Boolean,
    onPin: () -> Unit,
    onEnd: () -> Unit,
) {
    val name = room.host.fullName.ifBlank { room.host.username }.ifBlank { room.title }
    Column(
        Modifier
            .fillMaxWidth()
            .background(Color.White)
            .padding(horizontal = rdp(18), vertical = rdp(12)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            PersonAvatar(room.hostId, name, room.host.avatarUrl, rdp(44))
            Spacer(Modifier.width(rdp(12)))
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    XaniText(
                        name,
                        Type.LabelBold,
                        color = ProfileTokens.Text,
                        fontSizeOverride = 14f,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (room.pinned) {
                        Spacer(Modifier.width(rdp(6)))
                        LiveCtrlPill(copy.t(Copy.LiveCtrlPinned), ProfileTokens.Accent)
                    }
                }
                XaniText(
                    listOf(
                        copy.t(Copy.LiveCtrlWatching, "n" to compactCount(room.viewers)),
                        room.title.ifBlank { if (room.kind == "audio") "audio" else "video" },
                    ).joinToString(" · "),
                    Type.Micro,
                    color = ProfileTokens.Muted,
                    fontSizeOverride = 11f,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            if (busy) {
                Spacer(Modifier.width(rdp(8)))
                Spinner(rdp(16), ProfileTokens.Accent)
            }
        }
        if (canPin || canEnd) {
            Row(
                Modifier.fillMaxWidth().padding(top = rdp(10)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                if (canPin) {
                    LiveCtrlAction(
                        label = copy.t(if (room.pinned) Copy.LiveCtrlUnpin else Copy.LiveCtrlPin),
                        danger = false,
                        modifier = Modifier.weight(1f),
                        onClick = onPin,
                    )
                }
                if (canEnd) {
                    LiveCtrlAction(
                        label = copy.t(Copy.LiveCtrlEnd),
                        danger = true,
                        modifier = Modifier.weight(1f),
                        onClick = onEnd,
                    )
                }
            }
        }
    }
}

/** The reason is mandatory: nobody's live ends without the host being told why. */
@Composable
private fun LiveCtrlEndSheet(
    copy: Copy,
    room: LiveRoomData,
    busy: Boolean,
    onCancel: () -> Unit,
    onConfirm: (String) -> Unit,
) {
    var reason by remember(room.id) { mutableStateOf("") }
    val name = room.host.fullName.ifBlank { room.host.username }.ifBlank { room.title }
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.55f))
            .pressable(onClick = onCancel),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            Modifier
                .padding(horizontal = rdp(24))
                .fillMaxWidth()
                .clip(RoundedCornerShape(rdp(18)))
                .background(Color.White)
                .pressable(onClick = { })
                .padding(rdp(18)),
        ) {
            XaniText(
                copy.t(Copy.LiveCtrlEndTitle, "name" to name),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 16f,
            )
            XaniText(
                copy.t(Copy.LiveCtrlEndNote),
                Type.Caption,
                color = ProfileTokens.Muted,
                fontSizeOverride = 12f,
                modifier = Modifier.padding(top = rdp(6)),
            )
            val shape = RoundedCornerShape(rdp(10))
            BasicTextField(
                value = reason,
                onValueChange = { reason = it.take(180) },
                textStyle = Type.Label.copy(color = ProfileTokens.Text),
                cursorBrush = SolidColor(ProfileTokens.Accent),
                modifier = Modifier.fillMaxWidth().padding(top = rdp(12)),
                decorationBox = { field ->
                    Box(
                        Modifier
                            .fillMaxWidth()
                            .clip(shape)
                            .background(ProfileTokens.Bg2)
                            .border(rdp(1), ProfileTokens.Hairline, shape)
                            .padding(horizontal = rdp(12), vertical = rdp(10)),
                    ) {
                        if (reason.isEmpty()) {
                            XaniText(copy.t(Copy.LiveCtrlReasonHint), Type.Label, color = ProfileTokens.Muted)
                        }
                        field()
                    }
                },
            )
            Row(
                Modifier.fillMaxWidth().padding(top = rdp(14)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                LiveCtrlAction(
                    label = copy.t(Copy.LiveCtrlBack),
                    danger = false,
                    modifier = Modifier.weight(1f),
                    onClick = onCancel,
                )
                Box(Modifier.weight(1f)) {
                    if (busy) {
                        Box(
                            Modifier
                                .fillMaxWidth()
                                .height(rdp(40))
                                .clip(RoundedCornerShape(rdp(12)))
                                .background(ProfileTokens.DangerSoft),
                            contentAlignment = Alignment.Center,
                        ) { Spinner(rdp(16), ProfileTokens.Danger) }
                    } else {
                        LiveCtrlAction(
                            label = copy.t(Copy.LiveCtrlEnd),
                            danger = true,
                            modifier = Modifier.fillMaxWidth(),
                            onClick = { onConfirm(reason) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun LiveCtrlPill(label: String, color: Color) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(10)))
            .background(color.copy(alpha = 0.12f))
            .padding(horizontal = rdp(8), vertical = rdp(3)),
    ) { XaniText(label, Type.LabelBold, color = color, fontSizeOverride = 11f) }
}

@Composable
private fun LiveCtrlAction(label: String, danger: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val shape = RoundedCornerShape(rdp(12))
    val bg = if (danger) ProfileTokens.DangerSoft else ProfileTokens.AccentSoft
    val fg = if (danger) ProfileTokens.Danger else ProfileTokens.AccentDeep
    Box(
        modifier
            .height(rdp(40))
            .clip(shape)
            .background(bg)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = fg, fontSizeOverride = 14f, maxLines = 1)
    }
}
