package app.xani.feature.home

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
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
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import app.xani.feature.call.HlsPlayerView
import app.xani.feature.call.LivePhase
import app.xani.feature.call.LiveSession
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import app.xani.feature.games.LiveGamesOverlay
import app.xani.feature.games.rememberLiveGamesState
import app.xani.feature.gift.GiftOverlay
import app.xani.feature.gift.LiveGiftSheet
import app.xani.feature.gift.formatCoins
import app.xani.feature.gift.rememberGiftOverlayState
import app.xani.feature.main.GamesMark
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.stroke
import kotlinx.coroutines.launch
import kotlin.math.abs
import kotlin.math.roundToInt

private data class FloatingHeart(val id: Int, val xFrac: Float)

/**
 * Viewer side of a broadcast. Slides in from the right; swipe the video zone
 * up/down to hop streams; back opens the leave sheet (Minimize → PiP / Close).
 * Chat is the room's real stream — bounded to 40 lines on the session.
 */
@Composable
internal fun LiveViewerScreen(
    stream: LiveTile,
    copy: Copy,
    onSwitch: (Int) -> Unit, // +1 next, -1 previous
    onMinimize: () -> Unit,
    onClose: () -> Unit,
    /** The password the viewer typed for a locked room; empty for a public one. */
    password: String = "",
    /**
     * The room needs a password the caller did not have (`wrong` false) or
     * refused the one it sent (`wrong` true): re-ask; the room itself is fine.
     */
    onPasswordRejected: (wrong: Boolean) -> Unit = { onClose() },
) {
    val enter = remember { Animatable(1f) }
    val scope = rememberCoroutineScope()
    var closing by remember { mutableStateOf(false) }
    var exitSheet by remember { mutableStateOf(false) }
    var peopleSheet by remember { mutableStateOf(false) }
    var giftSheet by remember { mutableStateOf(false) }
    val giftOverlay = rememberGiftOverlayState(stream.roomId)
    var swipeY by remember { mutableStateOf(0f) }
    var chatDraft by remember { mutableStateOf("") }
    var followedHost by remember { mutableStateOf(false) }
    var heartSeq by remember { mutableIntStateOf(0) }
    val gamesState = rememberLiveGamesState()
    val hearts = remember { mutableStateListOf<FloatingHeart>() }

    // The broadcast behind this screen. Joining registers presence; the server's
    // audience count and end notice arrive on the stream, so nothing here polls.
    val live by LiveSession.state.collectAsState()
    val ctx = LocalContext.current
    if (stream.roomId != 0L) {
        DisposableEffect(stream.roomId) {
            LiveSession.watch(stream.roomId, password)
            onDispose { LiveSession.leave() }
        }
    }
    val session = live?.takeIf { it.roomId == stream.roomId }
    val viewerCount = session?.viewers ?: stream.viewerCount
    val viewersLabel = if (session != null || stream.viewerCount > 0) compactCount(viewerCount) else stream.viewers

    LaunchedEffect(Unit) { enter.animateTo(0f, tween(360, easing = FastOutSlowInEasing)) }

    fun dismiss() {
        if (closing) return
        closing = true
        scope.launch {
            enter.animateTo(1f, tween(340, easing = FastOutSlowInEasing))
            onClose()
        }
    }
    fun minimize() {
        if (closing) return
        closing = true
        scope.launch {
            enter.animateTo(1f, tween(340, easing = FastOutSlowInEasing))
            onMinimize()
        }
    }
    BackHandler {
        when {
            giftSheet -> giftSheet = false
            peopleSheet -> peopleSheet = false
            exitSheet -> exitSheet = false
            else -> exitSheet = true
        }
    }

    val color = Color(stream.color)
    Box(
        Modifier
            .fillMaxSize()
            .graphicsLayer {
                translationX = size.width * enter.value
                translationY = swipeY
                alpha = if (abs(swipeY) > 1f) (1f - abs(swipeY) / (size.height * 0.4f)).coerceAtLeast(0.3f) else 1f
            }
            .background(Color(0xFF07070F)),
    ) {
        // Stream canvas: the broadcast when the tile has a room (SFU seat or the
        // CDN playlist, whichever the server handed us), the tinted wash until then.
        Box(
            Modifier
                .fillMaxSize()
                .drawWithCache {
                    val brush = Brush.linearGradient(
                        colors = listOf(color.copy(alpha = 0.75f), Color(0xFF07070F), color.copy(alpha = 0.35f)),
                        start = Offset.Zero,
                        end = Offset(size.width, size.height),
                    )
                    onDrawBehind { drawRect(brush) }
                },
            contentAlignment = Alignment.Center,
        ) {
            XaniText(stream.initials, Type.Wordmark, color = Color.White.copy(alpha = 0.14f), fontSizeOverride = 88f)
            if (stream.roomId != 0L) {
                val audioRoom = (session?.room?.kind ?: (if (stream.kind == LiveKind.Audio) "audio" else "video")) == "audio"
                when {
                    session == null || session.over -> Unit
                    audioRoom -> Unit // audio rooms keep the tinted wash; sound flows through the same seat
                    session.transport == "sfu" -> {
                        // Re-ask for the renderer when the media session or the host's track changes.
                        val host = remember(session.roomId, session.mediaRev, session.room.hostId) { LiveSession.hostView(ctx) }
                        if (host != null) AndroidView(factory = { host }, modifier = Modifier.fillMaxSize())
                    }
                    session.hlsUrl.isNotBlank() -> HlsPlayerView(session.hlsUrl, Modifier.fillMaxSize())
                }
                if (session?.phase == LivePhase.Connecting) {
                    XaniText(
                        copy.t(Copy.InboxConnecting),
                        Type.LabelBold,
                        color = Color.White.copy(alpha = 0.7f),
                        modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = rdp(160)),
                    )
                }
                // This device's own link is down — distinct from the host being away.
                if (session?.phase == LivePhase.Reconnecting && session.hostAway != true) {
                    XaniText(
                        copy.t(Copy.CallReconnecting),
                        Type.LabelBold,
                        color = Color.White.copy(alpha = 0.7f),
                        modifier = Modifier.align(Alignment.BottomCenter).padding(bottom = rdp(160)),
                    )
                }
            }
        }
        Box(
            Modifier
                .fillMaxSize()
                .drawWithCache {
                    val brush = Brush.verticalGradient(
                        colorStops = arrayOf(
                            0f to Color(0xB807070F),
                            0.22f to Color.Transparent,
                            0.55f to Color.Transparent,
                            1f to Color(0xF207070F),
                        ),
                    )
                    onDrawBehind { drawRect(brush) }
                },
        )

        // Swipe zone — right side, between top chrome and chat, hops streams
        Box(
            Modifier
                .align(Alignment.CenterEnd)
                .fillMaxWidth(0.42f)
                .fillMaxHeight(0.5f)
                .pointerInput(stream.id) {
                    detectVerticalDragGestures(
                        onDragEnd = {
                            when {
                                swipeY < -55f * density -> onSwitch(1)
                                swipeY > 55f * density -> onSwitch(-1)
                            }
                            swipeY = 0f
                        },
                        onDragCancel = { swipeY = 0f },
                    ) { _, delta -> swipeY += delta * 0.38f }
                },
        )

        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                // The keyboard lifts the composer (and the chat above it); the
                // picture behind stays put.
                .imePadding(),
        ) {
            // Top bar
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(14), vertical = rdp(8)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Box(
                    Modifier
                        .size(rdp(36))
                        .clip(CircleShape)
                        .background(Color.Black.copy(alpha = 0.5f))
                        .border(1.dp, Color.White.copy(alpha = 0.12f), CircleShape)
                        .pressable(onClick = { exitSheet = true }),
                    contentAlignment = Alignment.Center,
                ) {
                    VectorCanvas(
                        shapes = listOf(VShape.D("M10 3L5 8L10 13", stroke(Color.White, 2f))),
                        viewport = 16f,
                        modifier = Modifier.size(rdp(16)),
                    )
                }
                // Host pill
                Row(
                    Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(rdp(28)))
                        .background(Color.Black.copy(alpha = 0.42f))
                        .border(1.dp, Color.White.copy(alpha = 0.1f), RoundedCornerShape(rdp(28)))
                        .padding(start = rdp(6), end = rdp(10), top = rdp(6), bottom = rdp(6)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                ) {
                    Box {
                        if (stream.avatarUrl.isNotEmpty()) {
                            Box(Modifier.border(rdp(2), Color.White.copy(alpha = 0.25f), CircleShape)) {
                                PersonAvatar(stream.hostId, stream.name, stream.avatarUrl, rdp(36))
                            }
                        } else {
                            Box(
                                Modifier
                                    .size(rdp(36))
                                    .clip(CircleShape)
                                    .background(color)
                                    .border(rdp(2), Color.White.copy(alpha = 0.25f), CircleShape),
                                contentAlignment = Alignment.Center,
                            ) {
                                XaniText(stream.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                            }
                        }
                        Box(
                            Modifier
                                .align(Alignment.BottomEnd)
                                .size(rdp(11))
                                .clip(CircleShape)
                                .background(Color(0xFF10B981))
                                .border(rdp(2), Color(0xFF07070F), CircleShape),
                        )
                    }
                    Column(Modifier.weight(1f)) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(5)),
                        ) {
                            XaniText(stream.name, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
                            XaniText(stream.flag, Type.Label, fontSizeOverride = 13f)
                        }
                        XaniText(stream.host, Type.Caption, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 10f)
                    }
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(5)))
                            .background(Color(0xFFEC4899))
                            .padding(horizontal = rdp(8), vertical = rdp(3)),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                    ) {
                        Box(Modifier.size(rdp(4)).clip(CircleShape).background(Color.White.copy(alpha = 0.8f)))
                        XaniText(copy.t(Copy.LiveBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
                    }
                }
                Box(
                    Modifier
                        .size(rdp(36))
                        .clip(CircleShape)
                        .background(Color.Black.copy(alpha = 0.5f))
                        .border(1.dp, Color.White.copy(alpha = 0.12f), CircleShape)
                        .pressable(onClick = { }),
                    contentAlignment = Alignment.Center,
                ) {
                    VectorCanvas(
                        shapes = listOf(
                            VShape.Circle(3f, 8f, 1.5f, app.xani.ui.vector.fill(Color.White.copy(alpha = 0.8f))),
                            VShape.Circle(8f, 8f, 1.5f, app.xani.ui.vector.fill(Color.White.copy(alpha = 0.8f))),
                            VShape.Circle(13f, 8f, 1.5f, app.xani.ui.vector.fill(Color.White.copy(alpha = 0.8f))),
                        ),
                        viewport = 16f,
                        modifier = Modifier.size(rdp(16)),
                    )
                }
            }

            // Stats row — viewer pill opens who is here
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(14), vertical = rdp(4)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                StatPill(onClick = { if (stream.roomId != 0L) peopleSheet = true }) {
                    EyeGlyph()
                    Spacer(Modifier.width(rdp(5)))
                    XaniText(viewersLabel, Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
                }
                StatPill {
                    XaniText("💎", Type.Caption, fontSizeOverride = 12f)
                    Spacer(Modifier.width(rdp(5)))
                    XaniText(
                        if (session != null) formatCoins(session.roomCoins) else stream.diamonds,
                        Type.LabelBold,
                        color = Color(0xFFC4B5FD),
                        fontSizeOverride = 11f,
                    )
                }
                StatPill {
                    XaniText(stream.flag, Type.Caption, fontSizeOverride = 11f)
                    Spacer(Modifier.width(rdp(5)))
                    XaniText(stream.country, Type.Label, color = Color.White.copy(alpha = 0.75f), fontSizeOverride = 11f)
                }
                Spacer(Modifier.weight(1f))
                StatPill {
                    XaniText(stream.category, Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 10f)
                }
            }

            Spacer(Modifier.weight(1f))

            // Floating hearts
            Box(Modifier.fillMaxWidth().height(rdp(120))) {
                hearts.forEach { h ->
                    key(h.id) {
                        FloatingHeartAnim(h, onDone = { hearts.remove(h) })
                    }
                }
            }

            // Chat — real room lines from the session. A keyed lazy list that
            // sticks to the newest line: a new message recomposes one row, not
            // the screen, and 40 lines stay 40 rows however busy the room is.
            val chat = session?.chat ?: emptyList()
            val chatState = rememberLazyListState()
            LaunchedEffect(chat.size, chat.lastOrNull()?.id) {
                if (chat.isNotEmpty()) chatState.scrollToItem(chat.lastIndex)
            }
            LazyColumn(
                state = chatState,
                modifier = Modifier
                    .fillMaxWidth()
                    .height(rdp(132))
                    .padding(horizontal = rdp(14))
                    .padding(bottom = rdp(10)),
                verticalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                items(chat, key = { if (it.id != 0L) it.id else it.clientId.hashCode().toLong() }) { m ->
                    val name = m.user.fullName.ifBlank { m.user.username }.ifBlank { "…" }
                    val tint = chatTint(m.user.id)
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(12)))
                            .background(Color.Black.copy(alpha = 0.28f))
                            .padding(horizontal = rdp(9), vertical = rdp(5)),
                        horizontalArrangement = Arrangement.spacedBy(rdp(5)),
                    ) {
                        XaniText(name, Type.LabelBold, color = tint, fontSizeOverride = 11f, maxLines = 1)
                        XaniText(
                            m.text,
                            Type.Caption,
                            color = Color.White.copy(alpha = if (m.id == 0L) 0.6f else 0.92f),
                            fontSizeOverride = 12f,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                    }
                }
            }

            // Action bar
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(Color(0xB807070F))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Box(
                    Modifier
                        .weight(1f)
                        .clip(RoundedCornerShape(rdp(22)))
                        .background(Color.White.copy(alpha = 0.08f))
                        .border(1.dp, Color.White.copy(alpha = 0.1f), RoundedCornerShape(rdp(22)))
                        .padding(horizontal = rdp(14), vertical = rdp(9)),
                ) {
                    BasicTextField(
                        value = chatDraft,
                        onValueChange = { chatDraft = it.take(200) },
                        textStyle = Type.Caption.copy(color = Color.White),
                        cursorBrush = SolidColor(Color.White),
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                        keyboardActions = KeyboardActions(onSend = {
                            val t = chatDraft.trim()
                            if (t.isNotEmpty()) {
                                LiveSession.sendChat(t)
                                chatDraft = ""
                            }
                        }),
                        modifier = Modifier.fillMaxWidth(),
                        decorationBox = { inner ->
                            Box {
                                if (chatDraft.isEmpty()) {
                                    XaniText(
                                        copy.t(Copy.LiveSaySomething),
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
                if (chatDraft.isNotBlank()) {
                    // Typing: the row becomes composer + Send, the tools step aside.
                    Box(
                        Modifier
                            .height(rdp(40))
                            .clip(RoundedCornerShape(rdp(20)))
                            .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                            .pressable(pressedScale = 0.92f, onClick = {
                                val t = chatDraft.trim()
                                if (t.isNotEmpty()) { LiveSession.sendChat(t); chatDraft = "" }
                            })
                            .padding(horizontal = rdp(16)),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(copy.t(Copy.LiveChatSend), Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
                    }
                } else {
                Box(
                    Modifier
                        .size(rdp(44))
                        .clip(CircleShape)
                        .background(Color.White.copy(alpha = 0.08f))
                        .border(1.dp, Color.White.copy(alpha = 0.14f), CircleShape)
                        .pressable(pressedScale = 0.88f, onClick = { gamesState.showSheet = true }),
                    contentAlignment = Alignment.Center,
                ) {
                    GamesMark(size = rdp(20), tint = Color.White)
                }
                Box(
                    Modifier
                        .size(rdp(44))
                        .clip(CircleShape)
                        .background(Color(0x33EC4899))
                        .border(1.dp, Color(0x66EC4899), CircleShape)
                        .pressable(pressedScale = 0.88f, onClick = {
                            heartSeq += 1
                            hearts.add(FloatingHeart(heartSeq, 0.15f + (heartSeq % 7) * 0.045f))
                            if (hearts.size > 12) hearts.removeAt(0)
                        }),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText("❤️", Type.Label, fontSizeOverride = 18f)
                }
                Box(
                    Modifier
                        .size(rdp(44))
                        .clip(CircleShape)
                        .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                        .pressable(pressedScale = 0.88f, onClick = { if (stream.roomId != 0L) giftSheet = true }),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText("💎", Type.Label, fontSizeOverride = 17f)
                }
                }
            }

            // Follow / gift row
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(Color(0xD907070F))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(42))
                        .clip(RoundedCornerShape(rdp(21)))
                        .background(
                            if (followedHost) Color.White.copy(alpha = 0.1f)
                            else Color.Transparent,
                        )
                        .then(
                            if (followedHost) Modifier
                            else Modifier.background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899)))),
                        )
                        .pressable(onClick = { followedHost = !followedHost }),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        if (followedHost) "✓ " + copy.t(Copy.LiveFollow) else "+ " + copy.t(Copy.LiveFollow),
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 14f,
                    )
                }
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(42))
                        .clip(RoundedCornerShape(rdp(21)))
                        .background(Color.White.copy(alpha = 0.08f))
                        .border(1.dp, Color.White.copy(alpha = 0.15f), RoundedCornerShape(rdp(21)))
                        .pressable(onClick = { if (stream.roomId != 0L) giftSheet = true }),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText("💎 " + copy.t(Copy.LiveSendGift), Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
                }
            }
        }

        // Gifts landing in the room — over the video and chrome, under the sheets.
        GiftOverlay(state = giftOverlay, copy = copy)

        // Exit sheet
        if (exitSheet) {
            LiveExitSheet(
                stream = stream,
                copy = copy,
                onMinimize = { exitSheet = false; minimize() },
                onCloseStream = { exitSheet = false; dismiss() },
                onCancel = { exitSheet = false },
            )
        }

        if (peopleSheet && stream.roomId != 0L) {
            LivePeopleSheet(
                roomId = stream.roomId,
                viewers = viewerCount,
                copy = copy,
                onClose = { peopleSheet = false },
            )
        }

        if (giftSheet && stream.roomId != 0L) {
            LiveGiftSheet(
                roomId = stream.roomId,
                hostId = session?.room?.hostId?.takeIf { it != 0L } ?: stream.hostId,
                copy = copy,
                onClose = { giftSheet = false },
            )
        }

        // Host's link went quiet: tell the room it is them, not this device.
        if (session?.hostAway == true && session.phase != LivePhase.Ended) {
            Box(
                Modifier
                    .align(Alignment.TopCenter)
                    .statusBarsPadding()
                    .padding(top = rdp(96))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xE6F59E0B))
                    .padding(horizontal = rdp(14), vertical = rdp(8)),
            ) {
                XaniText(copy.t(Copy.LiveHostAway), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
            }
        }

        // Half-mode games layer over the broadcast — catalog sheet + game sheet.
        LiveGamesOverlay(state = gamesState, copy = copy)

        // The room is over: say so once, and leave on OK. Nothing else on this
        // screen is tappable behind it, so a viewer never sits in a dead room.
        if (session?.needsPassword == true) {
            // Wrong (or missing) password: hand back to the prompt, not "ended".
            val wrong = session.endReason == "wrong_password"
            LaunchedEffect(session.roomId) { LiveSession.dismiss(); onPasswordRejected(wrong) }
        } else if (session?.phase == LivePhase.Ended) {
            LiveEndedDialog(
                copy = copy,
                reason = session.endReason,
                error = session.error,
                summary = session.summary,
                elapsedSeconds = session.elapsedSeconds(),
                onOk = { LiveSession.dismiss(); dismiss() },
            )
        }
    }
}

/**
 * The door of a private room: asked on the listing tap, before anything joins.
 * [wrong] is set when the server refused the previous attempt.
 */
@Composable
internal fun LivePasswordDialog(
    stream: LiveTile,
    copy: Copy,
    wrong: Boolean,
    onJoin: (String) -> Unit,
    onCancel: () -> Unit,
) {
    var text by remember(stream.roomId) { mutableStateOf("") }
    BackHandler(onBack = onCancel)
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.62f))
            .pressable(pressedScale = 1f, onClick = onCancel),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            Modifier
                .padding(horizontal = rdp(32))
                .fillMaxWidth()
                .clip(RoundedCornerShape(rdp(22)))
                .background(Color(0xFF17112B))
                .border(1.dp, Color(0x408B5CF6), RoundedCornerShape(rdp(22)))
                .pressable(pressedScale = 1f, onClick = { })
                .padding(horizontal = rdp(22), vertical = rdp(22)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                PersonAvatar(stream.hostId, stream.name, stream.avatarUrl, rdp(40))
                Column {
                    XaniText(stream.name, Type.LabelBold, color = Color.White, fontSizeOverride = 15f)
                    if (stream.host.isNotEmpty()) {
                        XaniText(stream.host, Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 12f)
                    }
                }
            }
            XaniText(
                copy.t(Copy.LivePasswordTitle),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 15f,
                align = androidx.compose.ui.text.style.TextAlign.Center,
                modifier = Modifier.padding(top = rdp(16)),
            )
            Box(
                Modifier
                    .padding(top = rdp(12))
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(14)))
                    .border(
                        1.dp,
                        if (wrong) Color(0xFFEC4899) else Color.White.copy(alpha = 0.16f),
                        RoundedCornerShape(rdp(14)),
                    )
                    .background(Color.White.copy(alpha = 0.06f))
                    .padding(horizontal = rdp(14), vertical = rdp(12)),
            ) {
                BasicTextField(
                    value = text,
                    onValueChange = { text = it.take(32) },
                    singleLine = true,
                    textStyle = Type.Label.copy(color = Color.White),
                    cursorBrush = SolidColor(Color(0xFFEC4899)),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Go),
                    keyboardActions = KeyboardActions(onGo = { if (text.isNotBlank()) onJoin(text.trim()) }),
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.fillMaxWidth(),
                    decorationBox = { inner ->
                        Box {
                            if (text.isEmpty()) {
                                XaniText(copy.t(Copy.LivePasswordHint), Type.Label, color = Color.White.copy(alpha = 0.4f), fontSizeOverride = 14f)
                            }
                            inner()
                        }
                    },
                )
            }
            if (wrong) {
                XaniText(
                    copy.t(Copy.LivePasswordWrong),
                    Type.Caption,
                    color = Color(0xFFF472B6),
                    fontSizeOverride = 12f,
                    align = androidx.compose.ui.text.style.TextAlign.Center,
                    modifier = Modifier.padding(top = rdp(8)),
                )
            }
            Row(
                Modifier.padding(top = rdp(18)).fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(44))
                        .clip(RoundedCornerShape(rdp(22)))
                        .background(Color.White.copy(alpha = 0.08f))
                        .pressable(onClick = onCancel),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(copy.t(Copy.LivePasswordCancel), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                }
                val ready = text.isNotBlank()
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(44))
                        .clip(RoundedCornerShape(rdp(22)))
                        .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                        .graphicsLayer { alpha = if (ready) 1f else 0.45f }
                        .pressable(enabled = ready, onClick = { onJoin(text.trim()) }),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(copy.t(Copy.LivePasswordJoin), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                }
            }
        }
    }
}

@Composable
internal fun LiveEndedDialog(
    copy: Copy,
    reason: String,
    error: String,
    summary: app.xani.core.net.LiveSummaryData?,
    elapsedSeconds: Long,
    onOk: () -> Unit,
) {
    val seconds = (summary?.durationSeconds?.toLong() ?: elapsedSeconds).coerceAtLeast(0L)
    val message = when {
        reason == "lost" -> copy.t(Copy.LiveConnectionLost)
        reason == "live_ended" || reason == "host_ended" || reason == "host_lost" || reason == "max_length" ->
            copy.t(Copy.LiveHostEnded)
        else -> error.ifBlank { copy.t(Copy.LiveHostEnded) }
    }
    BackHandler(onBack = onOk)
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.62f))
            .pressable(onClick = { }),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            Modifier
                .padding(horizontal = rdp(36))
                .fillMaxWidth()
                .clip(RoundedCornerShape(rdp(22)))
                .background(Color(0xFF17112B))
                .border(1.dp, Color(0x408B5CF6), RoundedCornerShape(rdp(22)))
                .padding(horizontal = rdp(22), vertical = rdp(24)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(
                Modifier
                    .size(rdp(52))
                    .clip(CircleShape)
                    .background(Color(0x33EC4899))
                    .border(1.dp, Color(0x66EC4899), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Box(Modifier.size(rdp(10)).clip(CircleShape).background(Color(0xFFEC4899)))
            }
            XaniText(
                copy.t(Copy.LiveWatchEndedTitle),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 16f,
                modifier = Modifier.padding(top = rdp(14)),
            )
            XaniText(
                message,
                Type.Caption,
                color = Color.White.copy(alpha = 0.7f),
                fontSizeOverride = 13f,
                align = androidx.compose.ui.text.style.TextAlign.Center,
                modifier = Modifier.padding(top = rdp(6)),
            )
            if (seconds > 0L) {
                XaniText(
                    formatLiveDuration(seconds.toInt()),
                    Type.Wordmark,
                    color = Color.White,
                    fontSizeOverride = 36f,
                    modifier = Modifier.padding(top = rdp(16)),
                )
                XaniText(
                    copy.t(Copy.LiveWatchEndedDuration),
                    Type.Caption,
                    color = Color.White.copy(alpha = 0.5f),
                    fontSizeOverride = 12f,
                )
            }
            Box(
                Modifier
                    .padding(top = rdp(20))
                    .fillMaxWidth()
                    .height(rdp(44))
                    .clip(RoundedCornerShape(rdp(22)))
                    .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                    .pressable(onClick = onOk),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.LiveOk), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
            }
        }
    }
}

private fun formatLiveDuration(sec: Int): String {
    val h = sec / 3600
    val m = (sec % 3600) / 60
    val s = sec % 60
    return if (h > 0) "%d:%02d:%02d".format(h, m, s) else "%02d:%02d".format(m, s)
}

private fun chatTint(userId: Long): Color {
    val palette = listOf(
        Color(0xFFF472B6), Color(0xFF34D399), Color(0xFFA78BFA),
        Color(0xFF60A5FA), Color(0xFFFBBF24), Color(0xFFF87171),
    )
    val i = ((userId % palette.size) + palette.size) % palette.size
    return palette[i.toInt()]
}

@Composable
private fun StatPill(onClick: (() -> Unit)? = null, content: @Composable () -> Unit) {
    Row(
        Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(Color.Black.copy(alpha = 0.42f))
            .border(1.dp, Color.White.copy(alpha = 0.08f), RoundedCornerShape(rdp(20)))
            .then(if (onClick != null) Modifier.pressable(onClick = onClick) else Modifier)
            .padding(horizontal = rdp(12), vertical = rdp(5)),
        verticalAlignment = Alignment.CenterVertically,
    ) { content() }
}

@Composable
private fun FloatingHeartAnim(heart: FloatingHeart, onDone: () -> Unit) {
    val progress = remember(heart.id) { Animatable(0f) }
    LaunchedEffect(heart.id) {
        progress.animateTo(1f, tween(2000, easing = FastOutSlowInEasing))
        onDone()
    }
    Box(
        Modifier
            .fillMaxSize()
            .graphicsLayer {
                val p = progress.value
                translationX = size.width * heart.xFrac
                translationY = size.height * (1f - p) - size.height * 0.1f
                alpha = if (p < 0.7f) 1f else 1f - (p - 0.7f) / 0.3f
                val s = 0.8f + 0.4f * p
                scaleX = s
                scaleY = s
            },
        contentAlignment = Alignment.BottomStart,
    ) {
        XaniText("❤️", Type.Label, fontSizeOverride = 22f)
    }
}

@Composable
private fun LiveExitSheet(
    stream: LiveTile,
    copy: Copy,
    onMinimize: () -> Unit,
    onCloseStream: () -> Unit,
    onCancel: () -> Unit,
) {
    val color = Color(stream.color)
    Box(Modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.55f))
                .pressable(onClick = onCancel),
        )
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .clip(RoundedCornerShape(topStart = rdp(24), topEnd = rdp(24)))
                .background(Brush.verticalGradient(listOf(Color(0xFFF0EEFF), Color(0xFFF5F4FF))))
                .padding(horizontal = rdp(20))
                .padding(top = rdp(20), bottom = rdp(36))
                .navigationBarsPadding(),
        ) {
            Box(
                Modifier
                    .align(Alignment.CenterHorizontally)
                    .size(width = rdp(36), height = rdp(4))
                    .clip(CircleShape)
                    .background(Color(0x2E6D28D9)),
            )
            // Stream preview card
            Row(
                Modifier
                    .padding(top = rdp(16))
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0x126D28D9))
                    .border(1.dp, Color(0x1F6D28D9), RoundedCornerShape(rdp(16)))
                    .padding(horizontal = rdp(14), vertical = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(12)),
            ) {
                Box(
                    Modifier
                        .size(rdp(46))
                        .clip(RoundedCornerShape(rdp(12)))
                        .background(Brush.linearGradient(listOf(color, Color(0xFFEC4899)))),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(stream.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                }
                Column(Modifier.weight(1f)) {
                    XaniText(stream.name, Type.LabelBold, color = Color(0xFF1E0A50), fontSizeOverride = 14f)
                    XaniText(
                        "${stream.flag} · ${stream.category}",
                        Type.Caption,
                        color = Color(0x801E0A50),
                        fontSizeOverride = 12f,
                    )
                }
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(4))) {
                    EyeGlyph(Color(0xFF5B21B6))
                    XaniText(stream.viewers, Type.LabelBold, color = Color(0xFF5B21B6), fontSizeOverride = 12f)
                }
            }
            XaniText(
                copy.t(Copy.LiveLeaveTitle),
                Type.LabelBold,
                color = Color(0xFF1E0A50),
                fontSizeOverride = 15f,
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .padding(vertical = rdp(18)),
            )
            // Minimize
            ExitOption(
                bg = Color(0x126D28D9),
                border = Color(0x296D28D9),
                title = copy.t(Copy.LiveMinimize),
                titleColor = Color(0xFF1E0A50),
                sub = copy.t(Copy.LiveMinimizeSub),
                badge = "PiP",
                onClick = onMinimize,
            ) {
                VectorCanvas(
                    shapes = listOf(
                        VShape.D(
                            "M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3",
                            stroke(Color(0xFF6D28D9), 2f),
                        ),
                    ),
                    viewport = 24f,
                    modifier = Modifier.size(rdp(20)),
                )
            }
            Spacer(Modifier.height(rdp(10)))
            // Close
            ExitOption(
                bg = Color(0x0DEF4444),
                border = Color(0x24EF4444),
                title = copy.t(Copy.LiveClose),
                titleColor = Color(0xFFEF4444),
                sub = copy.t(Copy.LiveCloseSub),
                badge = null,
                onClick = onCloseStream,
            ) {
                VectorCanvas(
                    shapes = listOf(
                        VShape.Line(18f, 6f, 6f, 18f, stroke(Color(0xFFEF4444), 2f)),
                        VShape.Line(6f, 6f, 18f, 18f, stroke(Color(0xFFEF4444), 2f)),
                    ),
                    viewport = 24f,
                    modifier = Modifier.size(rdp(20)),
                )
            }
            XaniText(
                copy.t(Copy.LiveCancelStay),
                Type.LabelBold,
                color = Color(0x731E0A50),
                fontSizeOverride = 14f,
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .padding(top = rdp(14))
                    .pressable(onClick = onCancel)
                    .padding(rdp(8)),
            )
        }
    }
}

@Composable
private fun ExitOption(
    bg: Color,
    border: Color,
    title: String,
    titleColor: Color,
    sub: String,
    badge: String?,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(bg)
            .border(1.dp, border, RoundedCornerShape(rdp(16)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(18), vertical = rdp(16)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(14)),
    ) {
        Box(
            Modifier
                .size(rdp(44))
                .clip(RoundedCornerShape(rdp(12)))
                .background(bg),
            contentAlignment = Alignment.Center,
        ) { icon() }
        Column(Modifier.weight(1f)) {
            XaniText(title, Type.LabelBold, color = titleColor, fontSizeOverride = 14f)
            XaniText(sub, Type.Caption, color = Color(0x801E0A50), fontSizeOverride = 12f, modifier = Modifier.padding(top = rdp(2)))
        }
        if (badge != null) {
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(Color(0x1A6D28D9))
                    .padding(horizontal = rdp(10), vertical = rdp(4)),
            ) {
                XaniText(badge, Type.LabelBold, color = Color(0xFF6D28D9), fontSizeOverride = 10f)
            }
        }
    }
}

/** Draggable PiP mini-card. Tap restores the stream; ✕ dismisses. */
@Composable
internal fun LivePipCard(
    stream: LiveTile,
    copy: Copy,
    onRestore: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var offX by remember { mutableStateOf(0f) }
    var offY by remember { mutableStateOf(0f) }
    val color = Color(stream.color)
    Column(
        modifier
            .offset { IntOffset(offX.roundToInt(), offY.roundToInt()) }
            .width(rdp(140))
            .clip(RoundedCornerShape(rdp(14)))
            .background(Brush.linearGradient(listOf(Color(0xFF1A0836), Color(0xFF2D0F5C))))
            .border(1.5.dp, Color(0x598B5CF6), RoundedCornerShape(rdp(14)))
            .pointerInput(Unit) {
                detectDragGestures { change, drag ->
                    change.consume()
                    offX += drag.x
                    offY += drag.y
                }
            }
            .pressable(onClick = onRestore),
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(rdp(80))
                .drawWithCache {
                    val brush = Brush.linearGradient(
                        listOf(color.copy(alpha = 0.55f), Color(0x66EC4899)),
                        start = Offset.Zero,
                        end = Offset(size.width, size.height),
                    )
                    onDrawBehind { drawRect(brush) }
                },
        ) {
            Box(
                Modifier
                    .align(Alignment.Center)
                    .size(rdp(38))
                    .clip(RoundedCornerShape(rdp(10)))
                    .background(Brush.linearGradient(listOf(color, Color(0xFFEC4899))))
                    .border(rdp(2), Color.White.copy(alpha = 0.4f), RoundedCornerShape(rdp(10))),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(stream.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
            }
            Box(
                Modifier
                    .align(Alignment.TopEnd)
                    .padding(rdp(6))
                    .size(rdp(22))
                    .clip(RoundedCornerShape(rdp(6)))
                    .background(Color.Black.copy(alpha = 0.5f))
                    .pressable(onClick = onDismiss),
                contentAlignment = Alignment.Center,
            ) {
                VectorCanvas(
                    shapes = listOf(
                        VShape.Line(18f, 6f, 6f, 18f, stroke(Color.White.copy(alpha = 0.85f), 2.8f)),
                        VShape.Line(6f, 6f, 18f, 18f, stroke(Color.White.copy(alpha = 0.85f), 2.8f)),
                    ),
                    viewport = 24f,
                    modifier = Modifier.size(rdp(10)),
                )
            }
            Row(
                Modifier
                    .align(Alignment.BottomStart)
                    .padding(start = rdp(7), bottom = rdp(5))
                    .clip(RoundedCornerShape(rdp(8)))
                    .background(Color.Black.copy(alpha = 0.45f))
                    .padding(horizontal = rdp(6), vertical = rdp(2)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(3)),
            ) {
                EyeGlyph()
                XaniText(stream.viewers, Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
            }
        }
        Column(Modifier.padding(horizontal = rdp(8), vertical = rdp(6))) {
            XaniText(
                stream.name,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 11f,
                maxLines = 1,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
            XaniText(
                "${stream.flag} ${stream.category}",
                Type.Caption,
                color = Color.White.copy(alpha = 0.5f),
                fontSizeOverride = 10f,
                maxLines = 1,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
        }
    }
}
