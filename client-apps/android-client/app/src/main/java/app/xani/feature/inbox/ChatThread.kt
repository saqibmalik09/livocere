package app.xani.feature.inbox

import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.device.DeviceClass
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.system.LocalSystemNav
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.navigationBars

@Composable
fun ChatThread(
    chat: InboxChat,
    inbox: InboxController,
    copy: Copy,
    device: DeviceClass,
    onBack: () -> Unit,
) {
    var pane by remember { mutableStateOf(ThreadPane.Chat) }
    var vanishOn by remember { mutableStateOf(false) }
    var menu by remember { mutableStateOf(false) }
    var reply by remember { mutableStateOf<ChatMessage?>(null) }
    var longPress by remember { mutableLongStateOf(-1L) }
    var pinned by remember { mutableLongStateOf(-1L) }
    var swipe by remember { mutableFloatStateOf(0f) }
    var share by remember { mutableStateOf(false) }
    var forward by remember { mutableStateOf<ChatMessage?>(null) }

    BackHandler {
        when {
            pane != ThreadPane.Chat -> pane = ThreadPane.Chat
            menu -> menu = false
            longPress >= 0 -> longPress = -1
            share -> share = false
            forward != null -> forward = null
            vanishOn -> vanishOn = false
            else -> onBack()
        }
    }

    when (pane) {
        ThreadPane.Profile, ThreadPane.Search, ThreadPane.Theme, ThreadPane.Nicknames, ThreadPane.Disappear, ThreadPane.Media -> {
            ChatProfileScreen(chat, inbox, copy, pane, onPane = { pane = it }, onBack = { pane = ThreadPane.Chat })
            return
        }
        ThreadPane.AudioCall -> {
            AudioCallScreen(chat, copy, device, onEnd = { pane = ThreadPane.Chat }, onVideo = { pane = ThreadPane.VideoCall })
            return
        }
        ThreadPane.VideoCall -> {
            VideoCallScreen(chat, copy, onEnd = { pane = ThreadPane.Chat })
            return
        }
        ThreadPane.Chat -> Unit
    }

    val theme = ChatThemes[inbox.themeIndex.intValue.coerceIn(ChatThemes.indices)]
    val bg = if (vanishOn) Color(0xFF0D0D12) else Color(theme.bg)
    val nameColor = if (vanishOn) Color.White else Color(0xFF111111)
    val subColor = if (vanishOn) Color(0xFF34D399) else Color(0xFF10B981)
    val headerBorder = if (vanishOn) Color.White.copy(alpha = 0.06f) else Color(0xFFEBEBEB)
    val callBg = if (vanishOn) Color.White.copy(alpha = 0.08f) else Color(0xFFF5F5F5)
    val callIcon = if (vanishOn) Color.White.copy(alpha = 0.7f) else Color(0xFF555555)
    val theirBg = if (vanishOn) Color.White.copy(alpha = 0.08f) else Color(0xFFF0F0F0)
    val theirText = if (vanishOn) Color.White.copy(alpha = 0.9f) else Color(0xFF111111)
    val msgs = inbox.thread(chat.id)
    val listState = rememberLazyListState()
    val density = LocalDensity.current
    val nav = WindowInsets.navigationBars.getBottom(density)
    val floor = LocalSystemNav.current.bottomFloorPx
    val navPad = with(density) { maxOf(nav, floor).toDp() }

    LaunchedEffect(inbox.seq.longValue, chat.id) {
        if (msgs.isNotEmpty()) listState.scrollToItem(0)
    }

    Column(
        Modifier
            .fillMaxSize()
            .background(bg)
            .statusBarsPadding()
            .imePadding(),
    ) {
        if (vanishOn) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(Brush.horizontalGradient(listOf(Dark.Primary, Dark.Accent)))
                    .padding(vertical = rdp(6)),
                horizontalArrangement = Arrangement.Center,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                XaniText(copy.t(Copy.InboxVanish), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
            }
        }
        Row(
            Modifier
                .fillMaxWidth()
                .background(bg)
                .padding(horizontal = rdp(8), vertical = rdp(8)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            BackChevron(onBack)
            Row(
                Modifier
                    .weight(1f)
                    .pressable { pane = ThreadPane.Profile }
                    .padding(horizontal = rdp(4)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .size(rdp(40))
                        .clip(if (chat.group) RoundedCornerShape(rdp(12)) else CircleShape)
                        .background(chat.tint),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(chat.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
                }
                Spacer(Modifier.width(rdp(10)))
                Column(Modifier.weight(1f)) {
                    XaniText(inbox.displayName(chat), Type.LabelBold, color = nameColor, fontSizeOverride = 15f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    XaniText(
                        when {
                            chat.group -> copy.t(Copy.InboxOnlineShort, "n" to chat.members.size.coerceAtLeast(1).toString())
                            vanishOn -> "Vanish mode on"
                            else -> copy.t(Copy.InboxOnline)
                        },
                        Type.Micro,
                        color = subColor,
                        fontSizeOverride = 11f,
                    )
                }
            }
            RoundIcon(callBg, onClick = { pane = ThreadPane.AudioCall }) {
                ChatIco.Phone(callIcon)
            }
            Spacer(Modifier.width(rdp(6)))
            RoundIcon(callBg, onClick = { pane = ThreadPane.VideoCall }) {
                ChatIco.Video(callIcon)
            }
            Spacer(Modifier.width(rdp(6)))
            RoundIcon(callBg, onClick = { menu = !menu }) {
                ChatIco.MoreV(callIcon)
            }
        }
        Box(Modifier.height(1.dp).fillMaxWidth().background(headerBorder))

        val pinMsg = msgs.firstOrNull { it.id == pinned }
        if (pinMsg != null) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .background(if (vanishOn) Dark.Primary.copy(alpha = 0.15f) else Color(0xFFF8F5FF))
                    .pressable { }
                    .padding(horizontal = rdp(14), vertical = rdp(7)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(Modifier.width(rdp(3)).height(rdp(28)).clip(RoundedCornerShape(rdp(2))).background(Brush.verticalGradient(listOf(Dark.Primary, Dark.Accent))))
                Column(Modifier.weight(1f).padding(horizontal = rdp(10))) {
                    XaniText(copy.t(Copy.InboxPinnedMessage), Type.LabelBold, color = Dark.Primary, fontSizeOverride = 10f)
                    XaniText(previewOf(pinMsg), Type.Caption, color = if (vanishOn) Color.White.copy(alpha = 0.7f) else Color(0xFF555555), maxLines = 1, overflow = TextOverflow.Ellipsis)
                }
                Box(Modifier.size(rdp(28)).pressable { pinned = -1 }, contentAlignment = Alignment.Center) {
                    ChatIco.Close(Color(0xFF9CA3AF), rdp(14))
                }
            }
        }

        val view = androidx.compose.ui.platform.LocalView.current
        Box(Modifier.weight(1f).fillMaxWidth()) {
            LazyColumn(
                state = listState,
                reverseLayout = true,
                modifier = Modifier.fillMaxSize().padding(horizontal = rdp(12), vertical = rdp(8)),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(bottom = rdp(88)),
                verticalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                itemsIndexed(msgs.asReversed(), key = { _, m -> m.id }) { _, msg ->
                    MessageBubble(
                        msg = msg,
                        chat = chat,
                        vanish = vanishOn,
                        theme = theme,
                        theirBg = theirBg,
                        theirText = theirText,
                        highlighted = longPress == msg.id,
                        onLong = { longPress = msg.id },
                        reply = msg.replyTo?.let { id -> msgs.firstOrNull { it.id == id } },
                    )
                }
            }
            Column(
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .fillMaxWidth()
                    .pointerInput(vanishOn) {
                        detectVerticalDragGestures(
                            onDragEnd = {
                                if (swipe >= 90f) {
                                    vanishOn = !vanishOn
                                    inbox.vanish.value = if (vanishOn) VanishTimer.Seen else VanishTimer.Off
                                    view.performHapticFeedback(android.view.HapticFeedbackConstants.KEYBOARD_TAP)
                                }
                                swipe = 0f
                            },
                            onVerticalDrag = { _, amount ->
                                swipe = (swipe - amount).coerceIn(0f, 90f)
                            },
                        )
                    }
                    .padding(bottom = rdp(8)),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                val progress = swipe / 90f
                VanishProgressRing(
                    progress = progress,
                    vanish = vanishOn,
                    modifier = Modifier.then(
                        if (progress > 0f) Modifier.graphicsLayer { shadowElevation = 8f }
                        else Modifier,
                    ),
                )
                Spacer(Modifier.height(rdp(8)))
                XaniText(
                    copy.t(if (vanishOn) Copy.InboxVanishHintOff else Copy.InboxVanishHintOn),
                    Type.Caption,
                    color = if (vanishOn) Color.White.copy(alpha = 0.45f) else Color.Black.copy(alpha = 0.35f),
                    fontSizeOverride = 11f,
                )
            }
            if (longPress >= 0) {
                val target = msgs.firstOrNull { it.id == longPress }
                ReactionSheet(
                    copy = copy,
                    vanish = vanishOn,
                    mine = target?.mine == true,
                    onReact = { emoji ->
                        target?.let { inbox.react(chat.id, it.id, emoji) }
                        longPress = -1
                    },
                    onReply = {
                        reply = target
                        longPress = -1
                    },
                    onForward = {
                        forward = target
                        longPress = -1
                    },
                    onCopy = { longPress = -1 },
                    onPin = {
                        pinned = target?.id ?: -1
                        longPress = -1
                    },
                    onUnsend = {
                        target?.let { inbox.unsend(chat.id, it.id) }
                        longPress = -1
                    },
                    onDismiss = { longPress = -1 },
                )
            }
        }

        ChatComposer(
            copy = copy,
            vanish = vanishOn,
            reply = reply,
            onClearReply = { reply = null },
            onSend = { text ->
                inbox.send(chat.id, text, replyTo = reply?.id)
                reply = null
            },
            onMedia = { uri, kind ->
                inbox.send(chat.id, "", kind = kind, mediaUri = uri.toString(), replyTo = reply?.id)
                reply = null
            },
            onAttachKind = { kind, text ->
                inbox.send(chat.id, text, kind = kind, replyTo = reply?.id)
                reply = null
            },
            device = device,
            modifier = Modifier.padding(bottom = navPad),
        )
    }

    if (menu) {
        ThreadMenu(
            copy = copy,
            vanish = vanishOn,
            receipts = inbox.readReceipts.value,
            onReceipts = { inbox.readReceipts.value = !inbox.readReceipts.value },
            onMedia = { menu = false; pane = ThreadPane.Media },
            onRead = { menu = false; inbox.markRead(chat.id) },
            onMute = { menu = false; inbox.mute(chat.id) },
            onShare = { menu = false; share = true },
            onClear = { menu = false; inbox.clear(chat.id) },
            onDismiss = { menu = false },
        )
    }
    if (share) ShareSheet(inbox, copy, vanishOn, title = copy.t(Copy.InboxShareProfile), onDismiss = { share = false }) {
        inbox.send(chat.id, copy.t(Copy.InboxShareProfile))
        share = false
    }
    val fwd = forward
    if (fwd != null) {
        ShareSheet(inbox, copy, vanishOn, title = copy.t(Copy.InboxForward), onDismiss = { forward = null }) { target ->
            inbox.send(target.id, fwd.text.ifBlank { previewOf(fwd) }, kind = fwd.kind, mediaUri = fwd.mediaUri)
            forward = null
        }
    }
}

@Composable
private fun MessageBubble(
    msg: ChatMessage,
    chat: InboxChat,
    vanish: Boolean,
    theme: ChatTheme,
    theirBg: Color,
    theirText: Color,
    highlighted: Boolean,
    onLong: () -> Unit,
    reply: ChatMessage?,
) {
    val mine = msg.mine
    Row(
        Modifier.fillMaxWidth(),
        horizontalArrangement = if (mine) Arrangement.End else Arrangement.Start,
        verticalAlignment = Alignment.Bottom,
    ) {
        if (!mine && chat.group) {
            Box(
                Modifier
                    .size(rdp(28))
                    .clip(CircleShape)
                    .background(Color(msg.color)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(msg.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
            }
            Spacer(Modifier.width(rdp(6)))
        }
        Column(
            modifier = Modifier
                .widthIn(max = rdp(280))
                .combinedClickable(onClick = {}, onLongClick = onLong)
                .then(if (highlighted) Modifier.background(Dark.Primary.copy(alpha = 0.08f), RoundedCornerShape(rdp(16))) else Modifier),
            horizontalAlignment = if (mine) Alignment.End else Alignment.Start,
        ) {
            if (!mine && chat.group) {
                XaniText(msg.from, Type.Micro, color = Color(msg.color), fontSizeOverride = 10f)
            }
            val bubble = if (mine) Brush.linearGradient(listOf(Color(theme.start), Color(theme.end))) else null
            val shape = RoundedCornerShape(
                topStart = rdp(16),
                topEnd = rdp(16),
                bottomStart = rdp(if (mine) 16 else 4),
                bottomEnd = rdp(if (mine) 4 else 16),
            )
            Column(
                Modifier
                    .clip(shape)
                    .then(
                        if (bubble != null) Modifier.background(bubble)
                        else Modifier.background(theirBg),
                    )
                    .padding(horizontal = rdp(12), vertical = rdp(8)),
            ) {
                if (reply != null) {
                    XaniText(
                        reply.text.ifBlank { previewOf(reply) },
                        Type.Micro,
                        color = if (mine) Color.White.copy(alpha = 0.8f) else Dark.Primary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(rdp(4)))
                }
                when (msg.kind) {
                    MsgKind.Image, MsgKind.Video, MsgKind.Ai -> {
                        LocalThumb(
                            uri = msg.mediaUri,
                            modifier = Modifier
                                .width(rdp(200))
                                .height(rdp(140))
                                .clip(RoundedCornerShape(rdp(10))),
                            fallback = chat.tint,
                        )
                        if (msg.kind == MsgKind.Video) {
                            XaniText("▶ Video", Type.Micro, color = if (mine) Color.White else theirText, fontSizeOverride = 11f)
                        }
                    }
                    MsgKind.Voice -> XaniText("🎤 ${msg.text.ifBlank { "Voice" }}", Type.Label, color = if (mine) Color.White else theirText)
                    MsgKind.Contact -> XaniText("👤 ${msg.text}", Type.Label, color = if (mine) Color.White else theirText)
                    MsgKind.Location -> XaniText("📍 ${msg.text}", Type.Label, color = if (mine) Color.White else theirText)
                    MsgKind.Document -> XaniText("📄 ${msg.text.ifBlank { "Document" }}", Type.Label, color = if (mine) Color.White else theirText)
                    MsgKind.Poll -> XaniText("📊 ${msg.text}", Type.Label, color = if (mine) Color.White else theirText)
                    MsgKind.Event -> XaniText("📅 ${msg.text}", Type.Label, color = if (mine) Color.White else theirText)
                    MsgKind.Text -> if (msg.text.isNotBlank()) {
                        XaniText(msg.text, Type.Label, color = if (mine) Color.White else theirText)
                    }
                }
                Row(Modifier.align(Alignment.End), verticalAlignment = Alignment.CenterVertically) {
                    XaniText(msg.time, Type.Micro, color = if (mine) Color.White.copy(alpha = 0.7f) else Color(0xFF888888), fontSizeOverride = 10f)
                    if (mine) {
                        Spacer(Modifier.width(rdp(4)))
                        ChatIco.DoubleTick(msg.delivery == Delivery.Seen || msg.delivery == Delivery.Delivered)
                    }
                }
            }
            if (msg.reaction != null) {
                Box(
                    Modifier
                        .padding(top = rdp(2))
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(if (vanish) Color.White.copy(alpha = 0.12f) else Color.White)
                        .border(rdp(1), Color(0xFFE5E5E5), RoundedCornerShape(rdp(10)))
                        .padding(horizontal = rdp(6), vertical = rdp(2)),
                ) {
                    XaniText(msg.reaction, Type.Caption, fontSizeOverride = 13f)
                }
            }
        }
    }
}

@Composable
private fun ReactionSheet(
    copy: Copy,
    vanish: Boolean,
    mine: Boolean,
    onReact: (String) -> Unit,
    onReply: () -> Unit,
    onForward: () -> Unit,
    onCopy: () -> Unit,
    onPin: () -> Unit,
    onUnsend: () -> Unit,
    onDismiss: () -> Unit,
) {
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.28f))
            .pressable(onClick = onDismiss),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            Modifier
                .padding(horizontal = rdp(24))
                .clip(RoundedCornerShape(rdp(18)))
                .background(if (vanish) Color(0xFF1A1A2E) else Color.White)
                .padding(rdp(12)),
        ) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceEvenly) {
                QuickReactions.forEach { emoji ->
                    Box(
                        Modifier
                            .size(rdp(36))
                            .pressable { onReact(emoji) },
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(emoji, Type.Label, fontSizeOverride = 20f)
                    }
                }
            }
            Spacer(Modifier.height(rdp(8)))
            listOf(
                copy.t(Copy.InboxReply) to onReply,
                copy.t(Copy.InboxForward) to onForward,
                copy.t(Copy.InboxCopyAction) to onCopy,
                copy.t(Copy.InboxPin) to onPin,
            ).forEach { (label, action) ->
                XaniText(
                    label,
                    Type.LabelStrong,
                    color = if (vanish) Color.White else Color(0xFF111111),
                    modifier = Modifier
                        .fillMaxWidth()
                        .pressable(onClick = action)
                        .padding(vertical = rdp(10), horizontal = rdp(8)),
                )
            }
            if (mine) {
                XaniText(
                    copy.t(Copy.InboxUnsend),
                    Type.LabelStrong,
                    color = Color(0xFFEF4444),
                    modifier = Modifier
                        .fillMaxWidth()
                        .pressable(onClick = onUnsend)
                        .padding(vertical = rdp(10), horizontal = rdp(8)),
                )
            }
        }
    }
}

@Composable
private fun ThreadMenu(
    copy: Copy,
    vanish: Boolean,
    receipts: Boolean,
    onReceipts: () -> Unit,
    onMedia: () -> Unit,
    onRead: () -> Unit,
    onMute: () -> Unit,
    onShare: () -> Unit,
    onClear: () -> Unit,
    onDismiss: () -> Unit,
) {
    Box(Modifier.fillMaxSize().pressable(onClick = onDismiss)) {
        Column(
            Modifier
                .align(Alignment.TopEnd)
                .padding(top = rdp(58), end = rdp(10))
                .width(rdp(220))
                .clip(RoundedCornerShape(rdp(16)))
                .background(if (vanish) Color(0xFF1A1A2E) else Color.White)
                .border(rdp(1), if (vanish) Color.White.copy(alpha = 0.08f) else Color(0xFFEBEBEB), RoundedCornerShape(rdp(16))),
        ) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(16), vertical = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                XaniText(copy.t(Copy.InboxReadReceipts), Type.LabelStrong, color = if (vanish) Color.White else Color(0xFF111111), modifier = Modifier.weight(1f), fontSizeOverride = 14f)
                Box(
                    Modifier
                        .width(rdp(42))
                        .height(rdp(24))
                        .clip(RoundedCornerShape(rdp(12)))
                        .background(if (receipts) Color(0xFF3B82F6) else Color(0xFFD1D5DB))
                        .pressable { onReceipts() },
                ) {
                    Box(
                        Modifier
                            .padding(start = rdp(if (receipts) 20 else 3), top = rdp(3))
                            .size(rdp(18))
                            .clip(CircleShape)
                            .background(Color.White),
                    )
                }
            }
            MenuRow(copy.t(Copy.InboxMedia), vanish, onMedia)
            MenuRow(copy.t(Copy.InboxMarkRead), vanish, onRead)
            MenuRow(copy.t(Copy.InboxMuteNotifs), vanish, onMute)
            MenuRow(copy.t(Copy.InboxShareProfile), vanish, onShare)
            MenuRow(copy.t(Copy.InboxExportChat), vanish, onDismiss)
            MenuRow(copy.t(Copy.InboxClearChat), vanish, onClear, danger = true)
        }
    }
}

@Composable
private fun MenuRow(label: String, vanish: Boolean, onClick: () -> Unit, danger: Boolean = false) {
    XaniText(
        label,
        Type.LabelStrong,
        color = if (danger) Color(0xFFEF4444) else if (vanish) Color.White else Color(0xFF111111),
        modifier = Modifier
            .fillMaxWidth()
            .pressable(role = Role.Button, onClick = onClick)
            .padding(horizontal = rdp(16), vertical = rdp(13)),
        fontSizeOverride = 14f,
    )
}

@Composable
private fun ShareSheet(
    inbox: InboxController,
    copy: Copy,
    vanish: Boolean,
    title: String,
    onDismiss: () -> Unit,
    onPick: (InboxChat) -> Unit,
) {
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.35f))
            .pressable(onClick = onDismiss),
        contentAlignment = Alignment.BottomCenter,
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(topStart = rdp(20), topEnd = rdp(20)))
                .background(if (vanish) Color(0xFF1A1A2E) else Color.White)
                .navigationBarsPadding()
                .padding(rdp(16)),
        ) {
            XaniText(title, Type.LabelBold, color = if (vanish) Color.White else Color(0xFF111111), fontSizeOverride = 16f)
            Spacer(Modifier.height(rdp(12)))
            inbox.chats.filter { !it.group }.take(8).forEach { c ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .pressable { onPick(c) }
                        .padding(vertical = rdp(8)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(Modifier.size(rdp(40)).clip(CircleShape).background(c.tint), contentAlignment = Alignment.Center) {
                        XaniText(c.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
                    }
                    Spacer(Modifier.width(rdp(12)))
                    XaniText(c.name, Type.LabelStrong, color = if (vanish) Color.White else Color(0xFF111111))
                }
            }
        }
    }
}

@Composable
private fun RoundIcon(bg: Color, onClick: () -> Unit, content: @Composable () -> Unit) {
    Box(
        Modifier
            .size(rdp(36))
            .clip(CircleShape)
            .background(bg)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { content() }
}
