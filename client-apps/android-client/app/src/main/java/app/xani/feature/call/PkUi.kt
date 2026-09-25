package app.xani.feature.call

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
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
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import app.xani.core.isolate.runFeature
import app.xani.core.net.PkData
import app.xani.core.net.PkHostHitData
import app.xani.core.net.PkInviteData
import app.xani.core.net.PkSideData
import app.xani.core.net.Xani
import app.xani.feature.gift.formatCoins
import app.xani.feature.social.LevelMark
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.LiveSheet
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

private val PkPurple = Color(0xFF8B5CF6)
private val PkPink = Color(0xFFEC4899)
private val PkGold = Color(0xFFF59E0B)

/**
 * Host sheet: pick a duration, search a live host, tap to invite.
 * Sits over the broadcast; chat / gifts stay underneath when closed.
 */
@Composable
internal fun PkInviteSheet(
    roomId: Long,
    copy: Copy,
    onClose: () -> Unit,
) {
    var durationSec by remember { mutableIntStateOf(300) }
    var custom by remember { mutableStateOf("") }
    var query by remember { mutableStateOf("") }
    var hits by remember { mutableStateOf<List<PkHostHitData>>(emptyList()) }
    var searching by remember { mutableStateOf(false) }
    var sentTo by remember { mutableStateOf(0L) }

    LaunchedEffect(query, roomId) {
        delay(280)
        searching = true
        val r = withContext(Dispatchers.IO) {
            runFeature(null) { Xani.calls.pkHosts(roomId, query.trim(), 20) }
        }
        searching = false
        hits = r?.value.orEmpty()
    }

    LiveSheet(onClose = onClose, background = SolidColor(Color(0xFF17112B))) { close ->
        Column(
            Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(18))
                .padding(bottom = rdp(28)),
        ) {
            XaniText(copy.t(Copy.PkTitle), Type.LabelBold, color = Color.White, fontSizeOverride = 17f)
            XaniText(
                copy.t(Copy.PkHint),
                Type.Caption,
                color = Color.White.copy(alpha = 0.55f),
                fontSizeOverride = 12f,
                modifier = Modifier.padding(top = rdp(4), bottom = rdp(14)),
            )

            XaniText(copy.t(Copy.PkDuration), Type.LabelBold, color = Color.White.copy(alpha = 0.7f), fontSizeOverride = 11f)
            Row(
                Modifier.padding(top = rdp(8)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                listOf(120 to "2m", 300 to "5m", 600 to "10m").forEach { (sec, label) ->
                    val on = durationSec == sec && custom.isBlank()
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .then(
                                if (on) Modifier.background(Brush.linearGradient(listOf(PkPurple, PkPink)))
                                else Modifier.background(Color.White.copy(alpha = 0.08f)),
                            )
                            .pressable(pressedScale = 0.92f, onClick = { durationSec = sec; custom = "" })
                            .padding(horizontal = rdp(14), vertical = rdp(8)),
                    ) { XaniText(label, Type.LabelBold, color = Color.White, fontSizeOverride = 13f) }
                }
                Box(
                    Modifier
                        .width(rdp(72))
                        .clip(RoundedCornerShape(rdp(14)))
                        .background(if (custom.isNotBlank()) Color(0x338B5CF6) else Color.White.copy(alpha = 0.08f))
                        .border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(rdp(14)))
                        .padding(horizontal = rdp(10), vertical = rdp(8)),
                ) {
                    BasicTextField(
                        value = custom,
                        onValueChange = {
                            custom = it.filter(Char::isDigit).take(2)
                            custom.toIntOrNull()?.coerceIn(1, 60)?.let { m -> durationSec = m * 60 }
                        },
                        textStyle = Type.LabelBold.copy(color = Color.White),
                        singleLine = true,
                        cursorBrush = SolidColor(Color.White),
                        decorationBox = { inner ->
                            Box {
                                if (custom.isEmpty()) {
                                    XaniText(copy.t(Copy.PkCustomMin), Type.Caption, color = Color.White.copy(alpha = 0.4f), fontSizeOverride = 11f)
                                }
                                inner()
                            }
                        },
                    )
                }
            }

            Spacer(Modifier.height(rdp(16)))
            XaniText(copy.t(Copy.PkSearch), Type.LabelBold, color = Color.White.copy(alpha = 0.7f), fontSizeOverride = 11f)
            Box(
                Modifier
                    .padding(top = rdp(8))
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color.White.copy(alpha = 0.08f))
                    .border(1.dp, Color.White.copy(alpha = 0.12f), RoundedCornerShape(rdp(16)))
                    .padding(horizontal = rdp(14), vertical = rdp(11)),
            ) {
                BasicTextField(
                    value = query,
                    onValueChange = { query = it.take(40) },
                    textStyle = Type.Caption.copy(color = Color.White),
                    singleLine = true,
                    cursorBrush = SolidColor(Color.White),
                    modifier = Modifier.fillMaxWidth(),
                    decorationBox = { inner ->
                        Box {
                            if (query.isEmpty()) {
                                XaniText(copy.t(Copy.PkSearchHint), Type.Caption, color = Color.White.copy(alpha = 0.4f), fontSizeOverride = 13f)
                            }
                            inner()
                        }
                    },
                )
            }

            when {
                searching && hits.isEmpty() -> Box(
                    Modifier.fillMaxWidth().height(rdp(120)),
                    contentAlignment = Alignment.Center,
                ) { XaniText("…", Type.LabelBold, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 18f) }
                hits.isEmpty() -> Box(
                    Modifier.fillMaxWidth().height(rdp(120)),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(copy.t(Copy.PkNoHosts), Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 13f)
                }
                else -> LazyColumn(
                    Modifier.fillMaxWidth().height(rdp(280)).padding(top = rdp(10)),
                    verticalArrangement = Arrangement.spacedBy(rdp(6)),
                ) {
                    items(hits, key = { it.host.id }) { hit ->
                        val name = hit.host.fullName.ifBlank { hit.host.username }
                        val sent = sentTo == hit.host.id
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(rdp(14)))
                                .background(Color.White.copy(alpha = 0.05f))
                                .pressable(enabled = !sent, pressedScale = 0.97f, onClick = {
                                    LiveSession.invitePk(hit.host.id, durationSec.coerceIn(60, 3600))
                                    sentTo = hit.host.id
                                    close()
                                })
                                .padding(horizontal = rdp(10), vertical = rdp(8)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                        ) {
                            PersonAvatar(hit.host.id, name, hit.host.avatarUrl, rdp(40), frameUrl = hit.host.frameUrl, frameMime = hit.host.frameMime)
                            Column(Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(5))) {
                                    XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 14f, maxLines = 1)
                                    LevelMark(hit.host.receiverLevel, rdp(14))
                                }
                                XaniText(
                                    "@${hit.host.username} · ${hit.viewers}",
                                    Type.Caption,
                                    color = Color.White.copy(alpha = 0.5f),
                                    fontSizeOverride = 11f,
                                    maxLines = 1,
                                )
                            }
                            Box(
                                Modifier
                                    .clip(RoundedCornerShape(rdp(12)))
                                    .then(
                                        if (sent) Modifier.background(Color.White.copy(alpha = 0.1f))
                                        else Modifier.background(Brush.linearGradient(listOf(PkPurple, PkPink))),
                                    )
                                    .padding(horizontal = rdp(12), vertical = rdp(6)),
                            ) {
                                XaniText(
                                    if (sent) copy.t(Copy.PkSent) else copy.t(Copy.PkInvite),
                                    Type.LabelBold,
                                    color = Color.White,
                                    fontSizeOverride = 11f,
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

/** Invitee card: host invited you — Accept / Decline. */
@Composable
internal fun PkIncomingCard(
    invite: PkInviteData,
    copy: Copy,
    modifier: Modifier = Modifier,
) {
    val name = invite.fromHost.fullName.ifBlank { invite.fromHost.username }
    val mins = (invite.durationSec / 60).coerceAtLeast(1)
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(18)))
            .background(Color(0xF0171230))
            .border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(rdp(18)))
            .padding(horizontal = rdp(10), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        PersonAvatar(invite.fromHost.id, name, invite.fromHost.avatarUrl, rdp(36), frameUrl = invite.fromHost.frameUrl, frameMime = invite.fromHost.frameMime)
        Column(Modifier.weight(1f)) {
            XaniText(
                copy.t(Copy.PkIncoming, "name" to name, "m" to "$mins"),
                Type.Label,
                color = Color.White,
                fontSizeOverride = 12f,
                maxLines = 2,
            )
        }
        Box(
            Modifier
                .clip(RoundedCornerShape(rdp(14)))
                .background(Color.White.copy(alpha = 0.1f))
                .pressable(pressedScale = 0.92f, onClick = { LiveSession.declinePkInvite() })
                .padding(horizontal = rdp(10), vertical = rdp(7)),
        ) { XaniText(copy.t(Copy.PkDecline), Type.LabelBold, color = Color.White, fontSizeOverride = 11f) }
        Box(
            Modifier
                .clip(RoundedCornerShape(rdp(14)))
                .background(Brush.linearGradient(listOf(PkPurple, PkPink)))
                .pressable(pressedScale = 0.92f, onClick = { LiveSession.acceptPkInvite() })
                .padding(horizontal = rdp(10), vertical = rdp(7)),
        ) { XaniText(copy.t(Copy.PkAccept), Type.LabelBold, color = Color.White, fontSizeOverride = 11f) }
    }
}

/**
 * Split arena: left = this room's host, right = opponent.
 * Prefer SFU remote track of the opponent when they cross-published into
 * this room; otherwise their HLS. Chat and gifts stay below this layer.
 */
@Composable
internal fun PkArena(
    pk: PkData,
    myHostId: Long,
    myRoomId: Long,
    isHost: Boolean,
    mediaRev: Int,
    copy: Copy,
    modifier: Modifier = Modifier,
    /** Local host preview when this device is hosting (left or whichever side is mine). */
    localHostView: (@Composable () -> Unit)? = null,
    /** Primary room host video for viewers (SFU / HLS already chosen by caller). */
    myHostVideo: (@Composable () -> Unit)? = null,
) {
    val mine = if (pk.left.host.id == myHostId || pk.left.roomId == myRoomId) pk.left else pk.right
    val opp = if (mine === pk.left) pk.right else pk.left
    var remain by remember(pk.id, pk.endsAtMs, pk.phase) { mutableIntStateOf(0) }
    LaunchedEffect(pk.id, pk.endsAtMs, pk.phase, pk.resultUntilMs) {
        while (true) {
            val now = System.currentTimeMillis()
            remain = when (pk.phase) {
                "fighting" -> ((pk.endsAtMs - now) / 1000L).toInt().coerceAtLeast(0)
                "result" -> ((pk.resultUntilMs - now) / 1000L).toInt().coerceAtLeast(0)
                else -> 0
            }
            delay(250)
        }
    }

    Box(modifier.clip(RoundedCornerShape(rdp(16)))) {
        Row(Modifier.fillMaxSize()) {
            PkHalf(
                side = mine,
                isLeft = true,
                mediaRev = mediaRev,
                isLocalHost = isHost && mine.host.id == myHostId,
                localHostView = localHostView,
                myHostVideo = myHostVideo,
                modifier = Modifier.weight(1f).fillMaxHeight(),
            )
            Box(Modifier.width(2.dp).fillMaxHeight().background(Brush.verticalGradient(listOf(PkPurple, PkPink))))
            PkHalf(
                side = opp,
                isLeft = false,
                mediaRev = mediaRev,
                isLocalHost = false,
                localHostView = null,
                myHostVideo = null,
                modifier = Modifier.weight(1f).fillMaxHeight(),
            )
        }

        // Score bar + timer over the seam.
        Column(
            Modifier
                .align(Alignment.TopCenter)
                .fillMaxWidth()
                .padding(top = rdp(8), start = rdp(10), end = rdp(10)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(Color.Black.copy(alpha = 0.55f))
                    .padding(horizontal = rdp(10), vertical = rdp(6)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                XaniText("💎 ${formatCoins(mine.score)}", Type.LabelBold, color = Color(0xFFC4B5FD), fontSizeOverride = 12f)
                Spacer(Modifier.weight(1f))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Brush.linearGradient(listOf(PkPurple, PkPink)))
                        .padding(horizontal = rdp(10), vertical = rdp(3)),
                ) {
                    XaniText(
                        if (pk.showingResult) copy.t(Copy.PkResult) else formatPkClock(remain),
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 12f,
                    )
                }
                Spacer(Modifier.weight(1f))
                XaniText("💎 ${formatCoins(opp.score)}", Type.LabelBold, color = PkGold, fontSizeOverride = 12f)
            }
            // Progress: mine vs opp.
            val total = (mine.score + opp.score).coerceAtLeast(1L)
            val frac = mine.score.toFloat() / total.toFloat()
            Box(
                Modifier
                    .padding(top = rdp(6))
                    .fillMaxWidth()
                    .height(rdp(6))
                    .clip(RoundedCornerShape(rdp(3)))
                    .background(Color.White.copy(alpha = 0.15f)),
            ) {
                Box(
                    Modifier
                        .fillMaxHeight()
                        .fillMaxWidth(frac.coerceIn(0.05f, 0.95f))
                        .background(Brush.horizontalGradient(listOf(PkPurple, PkPink))),
                )
            }
        }

        if (pk.showingResult) {
            PkResultOverlay(
                pk = pk,
                myHostId = myHostId,
                isHost = isHost,
                remain = remain,
                copy = copy,
                modifier = Modifier.align(Alignment.Center),
            )
        }

        if (isHost && pk.fighting) {
            Box(
                Modifier
                    .align(Alignment.BottomEnd)
                    .padding(rdp(10))
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(Color.Black.copy(alpha = 0.55f))
                    .border(1.dp, Color.White.copy(alpha = 0.2f), RoundedCornerShape(rdp(14)))
                    .pressable(onClick = { LiveSession.endPk() })
                    .padding(horizontal = rdp(12), vertical = rdp(6)),
            ) { XaniText(copy.t(Copy.PkEnd), Type.LabelBold, color = Color.White, fontSizeOverride = 11f) }
        }
    }
}

@Composable
private fun PkHalf(
    side: PkSideData,
    isLeft: Boolean,
    mediaRev: Int,
    isLocalHost: Boolean,
    localHostView: (@Composable () -> Unit)?,
    myHostVideo: (@Composable () -> Unit)?,
    modifier: Modifier,
) {
    val ctx = LocalContext.current
    val name = side.host.fullName.ifBlank { side.host.username }
    Box(modifier.background(Color(0xFF0B0818))) {
        when {
            isLocalHost && localHostView != null -> localHostView()
            isLeft && myHostVideo != null -> myHostVideo()
            else -> {
                // Opponent (or remote half): SFU remote if they published here, else HLS.
                var retry by remember(side.host.id, mediaRev) { mutableIntStateOf(0) }
                val remote = remember(side.host.id, mediaRev, retry) {
                    LiveSession.remoteView(ctx, side.host.id)
                }
                if (remote != null) {
                    key(remote) { AndroidView(factory = { remote }, modifier = Modifier.fillMaxSize()) }
                } else if (side.hlsUrl.isNotBlank()) {
                    HlsPlayerView(side.hlsUrl, Modifier.fillMaxSize())
                } else {
                    if (!isLeft) {
                        LaunchedEffect(side.host.id, mediaRev, retry) {
                            delay(700)
                            retry++
                        }
                    }
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        PersonAvatar(side.host.id, name, side.host.avatarUrl, rdp(64), frameUrl = side.host.frameUrl, frameMime = side.host.frameMime)
                    }
                }
            }
        }
        Column(
            Modifier
                .align(Alignment.BottomStart)
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.7f))))
                .padding(horizontal = rdp(8), vertical = rdp(8)),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(5))) {
                PersonAvatar(side.host.id, name, side.host.avatarUrl, rdp(22), frameUrl = side.host.frameUrl, frameMime = side.host.frameMime)
                XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 11f, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                LevelMark(side.host.receiverLevel, rdp(12))
            }
        }
    }
}

@Composable
private fun PkResultOverlay(
    pk: PkData,
    myHostId: Long,
    isHost: Boolean,
    remain: Int,
    copy: Copy,
    modifier: Modifier,
) {
    val iWon = pk.winnerId == myHostId
    val draw = pk.winnerId == 0L
    val title = when {
        draw -> copy.t(Copy.PkDraw)
        iWon -> copy.t(Copy.PkWin)
        else -> copy.t(Copy.PkLose)
    }
    val iVoted = if (pk.left.host.id == myHostId) pk.rematchLeft else pk.rematchRight
    Column(
        modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(Color(0xF0171230))
            .border(1.dp, Color.White.copy(alpha = 0.18f), RoundedCornerShape(rdp(20)))
            .padding(horizontal = rdp(22), vertical = rdp(16)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText("⚔", Type.Label, fontSizeOverride = 28f)
        XaniText(title, Type.LabelBold, color = Color.White, fontSizeOverride = 20f, modifier = Modifier.padding(top = rdp(4)))
        XaniText(
            copy.t(Copy.PkResultHold, "s" to "$remain"),
            Type.Caption,
            color = Color.White.copy(alpha = 0.55f),
            fontSizeOverride = 12f,
            modifier = Modifier.padding(top = rdp(4)),
        )
        if (isHost) {
            Spacer(Modifier.height(rdp(12)))
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(42))
                    .clip(RoundedCornerShape(rdp(21)))
                    .then(
                        if (iVoted) Modifier.background(Color.White.copy(alpha = 0.12f))
                        else Modifier.background(Brush.linearGradient(listOf(PkPurple, PkPink))),
                    )
                    .pressable(enabled = !iVoted, pressedScale = 0.95f, onClick = { LiveSession.rematchPk(pk.durationSec) }),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    if (iVoted) copy.t(Copy.PkRematchWait) else copy.t(Copy.PkRematch),
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 14f,
                )
            }
        }
    }
}

/** Compact "PK" mark for the host bottom bar. */
@Composable
internal fun PkMark(tint: Color, size: androidx.compose.ui.unit.Dp) {
    Box(
        Modifier
            .size(size)
            .clip(RoundedCornerShape(rdp(6)))
            .background(Brush.linearGradient(listOf(PkPurple, PkPink))),
        contentAlignment = Alignment.Center,
    ) {
        XaniText("PK", Type.LabelBold, color = Color.White, fontSizeOverride = 9f, align = TextAlign.Center)
    }
}

private fun formatPkClock(sec: Int): String {
    val m = sec / 60
    val s = sec % 60
    return "%d:%02d".format(m, s)
}
