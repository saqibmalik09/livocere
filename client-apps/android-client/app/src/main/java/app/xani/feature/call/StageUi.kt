package app.xani.feature.call

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.requiredWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.xani.R
import app.xani.core.isolate.runFeature
import app.xani.core.net.LiveChatData
import app.xani.core.net.LivePersonData
import app.xani.core.net.Perm
import app.xani.core.net.PersonData
import app.xani.core.net.StageData
import app.xani.core.net.StageMemberData
import app.xani.core.net.StageRequestData
import app.xani.core.net.Xani
import app.xani.core.net.can
import app.xani.feature.create.CreateIco
import app.xani.feature.gift.CardTabs
import app.xani.feature.gift.GiftingPanel
import app.xani.feature.gift.formatCoins
import app.xani.feature.inbox.InboxController
import app.xani.feature.profile.GenderBadge
import app.xani.feature.profile.ProfileStore
import app.xani.feature.profile.isoFlag
import app.xani.feature.social.FollowStore
import app.xani.feature.social.FrameStore
import app.xani.feature.social.LevelMark
import app.xani.feature.social.NameBadge
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.LiveSheet
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/**
 * The stage, drawn: co-host tiles in a video room, the seat grid in an
 * audio room, and the sheets around them. Everything here takes the
 * immutable [StageData] snapshot and nothing else that moves, so a frame
 * that changes one seat recomposes that seat — the chat, the picture and
 * the gift lane never re-enter.
 */

private val Accent = Color(0xFF8B5CF6)
private val Pink = Color(0xFFEC4899)
private val Diamond = Color(0xFFC4B5FD)
private val Danger = Color(0xFFEF4444)
private val GuestRing = Color(0xFFFF6A2A)
private val HostGoldRing = listOf(Color(0xFFFFF3C4), Color(0xFFF5B942), Color(0xFFEA580C))

/** How many co-host tiles show before the rest fold into "…". */
private const val RailTiles = 4

// ─── video: co-host rail ─────────────────────────────────────────────────────

/**
 * The co-hosts: up to [RailTiles] pictures numbered 1..4 in seat order, then
 * one "…" chip for the rest. Both screens keep them on the far side from the
 * comments and directly above them, stacked down the right edge
 * ([horizontal] false); [horizontal] true lays them left → right on the
 * right instead. Nothing else sits there, so the tiles never land
 * on the chat or the action chrome. Tapping a tile opens that person; the chip
 * opens the full list.
 */
@Composable
internal fun CoHostRail(
    stage: StageData,
    mediaRev: Int,
    modifier: Modifier = Modifier,
    horizontal: Boolean = false,
    onTile: (StageMemberData) -> Unit,
    onMore: () -> Unit,
) {
    val guests = stage.guests
    if (guests.isEmpty()) return
    val tiles: @Composable () -> Unit = {
        guests.take(RailTiles).forEachIndexed { i, m ->
            key(m.user.id) {
                CoHostTile(m, index = i + 1, mediaRev = mediaRev, onClick = { onTile(m) })
            }
        }
        if (guests.size > RailTiles) {
            Box(
                Modifier
                    .width(rdp(72))
                    .height(rdp(26))
                    .clip(RoundedCornerShape(rdp(13)))
                    .background(Color.Black.copy(alpha = 0.55f))
                    .border(1.dp, Color.White.copy(alpha = 0.16f), RoundedCornerShape(rdp(13)))
                    .pressable(onClick = onMore),
                contentAlignment = Alignment.Center,
            ) {
                XaniText("··· +${guests.size - RailTiles}", Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
            }
        }
    }
    if (horizontal) {
        // Four 72dp tiles plus the "…" chip is wider than a 360dp phone, and a
        // right-aligned Row that overruns its parent puts tile 1 off the left
        // edge. Scrolling keeps the row inside the screen with every tile
        // reachable; it still wraps its content, so a short rail stays right.
        Row(
            modifier.horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            verticalAlignment = Alignment.CenterVertically,
        ) { tiles() }
    } else {
        Column(modifier, verticalArrangement = Arrangement.spacedBy(rdp(6)), horizontalAlignment = Alignment.End) { tiles() }
    }
}

/**
 * One co-host: their camera when they have turned it on, their profile
 * picture otherwise — so the frame shows the person, never a black box; the
 * seat number top-left, the mic state bottom-left, 💎 bottom-right.
 *
 * Whose camera is on comes from that person's own seat state, not from the
 * host's room rule. The rule only decides whether they have the button: read
 * off the rule instead, every co-host's tile would open a camera the moment
 * the host allowed them, which is someone else's room on screen.
 */
@Composable
private fun CoHostTile(m: StageMemberData, index: Int, mediaRev: Int, onClick: () -> Unit) {
    val ctx = LocalContext.current
    val me = m.user.id == ProfileStore.currentUserId
    // My own tile follows my local toggle, which is a tap ahead of the
    // snapshot; everyone else's follows what the room says they publish.
    val session by LiveSession.state.collectAsState()
    val camOff = if (me) session?.cameraOff != false else !m.cam
    // Re-ask for the renderer whenever the media session, the track set or
    // the camera state moved; the renderer itself is reused for the same person.
    val view = remember(m.user.id, mediaRev, me, camOff) {
        if (camOff) null else if (me) LiveSession.localView(ctx) else LiveSession.remoteView(ctx, m.user.id)
    }
    Box(
        Modifier
            .width(rdp(72))
            .height(rdp(96))
            .clip(RoundedCornerShape(rdp(12)))
            .background(Color(0xFF15122A))
            .border(1.dp, Color.White.copy(alpha = 0.18f), RoundedCornerShape(rdp(12)))
            .pressable(pressedScale = 0.96f, onClick = onClick),
    ) {
        if (view != null) {
            VideoSurface(view, Modifier.fillMaxSize())
        } else {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                PersonAvatar(m.user.id, m.user.fullName, m.user.avatarUrl, rdp(40), frameUrl = m.user.frameUrl, frameMime = m.user.frameMime)
            }
        }
        // Number badge, top-left.
        Box(
            Modifier
                .padding(rdp(4))
                .size(rdp(16))
                .clip(CircleShape)
                .background(Accent),
            contentAlignment = Alignment.Center,
        ) { XaniText("$index", Type.LabelBold, color = Color.White, fontSizeOverride = 9f) }
        // Name strip with mic + coins along the bottom.
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black.copy(alpha = 0.75f))))
                .padding(horizontal = rdp(4), vertical = rdp(3)),
        ) {
            XaniText(
                m.user.fullName.ifBlank { m.user.username },
                Type.Micro, color = Color.White, fontSizeOverride = 9f, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            Row(verticalAlignment = Alignment.CenterVertically) {
                MicMark(muted = m.muted, size = rdp(10))
                Spacer(Modifier.weight(1f))
                if (m.coins > 0) {
                    XaniText("💎" + formatCoins(m.coins), Type.Micro, color = Diamond, fontSizeOverride = 8f, maxLines = 1)
                }
            }
        }
    }
}

/** Mic on/off glyph, tinted by state. */
@Composable
internal fun MicMark(muted: Boolean, size: Dp) {
    val tint = if (muted) Danger else Color(0xFF34D399)
    Box(
        Modifier
            .size(size + rdp(6))
            .clip(CircleShape)
            .background(Color.Black.copy(alpha = 0.45f)),
        contentAlignment = Alignment.Center,
    ) { CreateIco.Mic(tint, size, off = muted) }
}

// ─── host: request card ──────────────────────────────────────────────────────

/**
 * The host's notification: the oldest request, Accept / Decline, and how
 * many more are waiting. One card, never a stack — the queue drains one
 * yes at a time.
 */
@Composable
internal fun StageRequestCard(
    requests: List<StageRequestData>,
    copy: Copy,
    modifier: Modifier = Modifier,
    onAccept: (Long) -> Unit,
    onReject: (Long) -> Unit,
) {
    val first = requests.firstOrNull() ?: return
    val p = first.user
    val name = p.fullName.ifBlank { p.username }
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(18)))
            .background(Color(0xF0171230))
            .border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(rdp(18)))
            .padding(horizontal = rdp(10), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        PersonAvatar(p.id, name, p.avatarUrl, rdp(34), frameUrl = p.frameUrl, frameMime = p.frameMime)
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(4))) {
                XaniText(
                    copy.t(Copy.LiveCoHostWants, "name" to name),
                    Type.Label, color = Color.White, fontSizeOverride = 11f, maxLines = 2,
                )
                LevelMark(p.senderLevel, rdp(12))
            }
            if (requests.size > 1) {
                XaniText(
                    copy.t(Copy.LiveCoHostMore, "n" to "${requests.size - 1}"),
                    Type.Micro, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 10f,
                )
            }
        }
        Box(
            Modifier
                .clip(RoundedCornerShape(rdp(14)))
                .background(Color.White.copy(alpha = 0.1f))
                .pressable(pressedScale = 0.92f, onClick = { onReject(p.id) })
                .padding(horizontal = rdp(10), vertical = rdp(7)),
        ) { XaniText(copy.t(Copy.LiveCoHostDecline), Type.LabelBold, color = Color.White, fontSizeOverride = 11f) }
        Box(
            Modifier
                .clip(RoundedCornerShape(rdp(14)))
                .background(Brush.linearGradient(listOf(Accent, Pink)))
                .pressable(pressedScale = 0.92f, onClick = { onAccept(p.id) })
                .padding(horizontal = rdp(10), vertical = rdp(7)),
        ) { XaniText(copy.t(Copy.LiveCoHostAccept), Type.LabelBold, color = Color.White, fontSizeOverride = 11f) }
    }
}

// ─── sheets ──────────────────────────────────────────────────────────────────

/** Everyone on stage, by seat. The host can remove anyone from here. */
@Composable
internal fun CoHostSheet(
    stage: StageData,
    isHost: Boolean,
    copy: Copy,
    onPerson: (StageMemberData) -> Unit,
    onDrop: (Long) -> Unit,
    onClose: () -> Unit,
) {
    LiveSheet(onClose = onClose, background = SolidColor(Color(0xFF17112B))) { _ ->
        Column(Modifier.fillMaxWidth().padding(horizontal = rdp(18)).padding(bottom = rdp(28))) {
            Row(Modifier.fillMaxWidth().padding(top = rdp(4), bottom = rdp(10)), verticalAlignment = Alignment.CenterVertically) {
                XaniText(copy.t(Copy.LiveCoHosts), Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
                Spacer(Modifier.weight(1f))
                XaniText("${stage.guests.size} / ${(stage.seats - 1).coerceAtLeast(0)}", Type.LabelBold, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 13f)
            }
            val guests = stage.guests
            if (guests.isEmpty()) {
                Box(Modifier.fillMaxWidth().height(rdp(100)), contentAlignment = Alignment.Center) {
                    XaniText(copy.t(Copy.LiveCoHostNone), Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 13f)
                }
            } else {
                LazyColumn(Modifier.fillMaxWidth().height(rdp(320)), verticalArrangement = Arrangement.spacedBy(rdp(4))) {
                    items(guests, key = { it.user.id }) { m ->
                        val name = m.user.fullName.ifBlank { m.user.username }.ifBlank { "…" }
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(rdp(14)))
                                .background(Color.White.copy(alpha = 0.04f))
                                .pressable(onClick = { onPerson(m) })
                                .padding(horizontal = rdp(10), vertical = rdp(8)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                        ) {
                            Box(
                                Modifier.size(rdp(22)).clip(CircleShape).background(Accent.copy(alpha = 0.35f)),
                                contentAlignment = Alignment.Center,
                            ) { XaniText("${m.seat}", Type.LabelBold, color = Color.White, fontSizeOverride = 11f) }
                            PersonAvatar(m.user.id, name, m.user.avatarUrl, rdp(40), frameUrl = m.user.frameUrl, frameMime = m.user.frameMime)
                            Column(Modifier.weight(1f)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(5))) {
                                    XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 14f, maxLines = 1)
                                    LevelMark(m.user.senderLevel, rdp(16))
                                    if (m.user.badgeUrl.isNotEmpty()) NameBadge(m.user.badgeUrl, m.user.badgeMime, rdp(16))
                                }
                                XaniText("💎 " + formatCoins(m.coins), Type.Caption, color = Diamond, fontSizeOverride = 12f)
                            }
                            MicMark(muted = m.muted, size = rdp(12))
                            if (isHost) {
                                Box(
                                    Modifier
                                        .clip(RoundedCornerShape(rdp(12)))
                                        .background(Danger.copy(alpha = 0.18f))
                                        .border(1.dp, Danger.copy(alpha = 0.5f), RoundedCornerShape(rdp(12)))
                                        .pressable(pressedScale = 0.92f, onClick = { onDrop(m.user.id) })
                                        .padding(horizontal = rdp(10), vertical = rdp(6)),
                                ) { XaniText(copy.t(Copy.LiveStageRemove), Type.LabelBold, color = Color(0xFFFCA5A5), fontSizeOverride = 11f) }
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * One person on stage as a card — the same shape as the host card: picture,
 * name with level and badge, handle, what the room gave them up there,
 * follow / gift, and Remove for the host.
 */
@Composable
internal fun StagePersonSheet(
    member: StageMemberData,
    isHost: Boolean,
    copy: Copy,
    onGift: (Long) -> Unit,
    onDrop: (Long) -> Unit,
    onClose: () -> Unit,
) {
    val p = member.user
    val me = p.id == ProfileStore.currentUserId
    var person by remember(p.id) { mutableStateOf<PersonData?>(null) }
    val relations by FollowStore.relations.collectAsState()
    val following = relations[p.id]?.following ?: false
    LaunchedEffect(p.id) {
        val r = withContext(Dispatchers.IO) { runFeature(null) { Xani.people.get(p.id) } }
        r?.value?.let {
            person = it
            FollowStore.learn(listOf(it))
            FrameStore.learn(it.id, it.frameUrl, it.frameMime)
            FrameStore.learnBadge(it.id, it.badgeUrl, it.badgeMime)
        }
    }
    var tab by remember { mutableIntStateOf(0) }
    var toast by remember { mutableStateOf("") }
    LaunchedEffect(toast) {
        if (toast.isBlank()) return@LaunchedEffect
        delay(1_600)
        toast = ""
    }
    val liveUi by LiveSession.state.collectAsState()
    val roomId = liveUi?.roomId ?: 0L
    val targetMod = p.mod || (liveUi?.mods?.contains(p.id) == true)
    LiveSheet(onClose = onClose) { close ->
        val name = person?.fullName?.takeIf { it.isNotBlank() } ?: p.fullName.ifBlank { p.username }
        val handle = (person?.username ?: p.username).takeIf { it.isNotBlank() }?.let { "@$it" } ?: ""
        CardTabs(tab, copy, onSelect = { tab = it }, modifier = Modifier.align(Alignment.CenterHorizontally).padding(top = rdp(10)))
        if (tab == 1) {
            GiftingPanel(userId = p.id, copy = copy, roomId = roomId, modifier = Modifier.padding(top = rdp(10), bottom = rdp(12)))
            return@LiveSheet
        }
        Column(
            Modifier.fillMaxWidth().padding(horizontal = rdp(20)).padding(top = rdp(12), bottom = rdp(18)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Box(Modifier.border(rdp(2), Brush.linearGradient(listOf(Color(0xFFA78BFA), Color(0xFFF472B6))), CircleShape).padding(rdp(3))) {
                PersonAvatar(p.id, name, person?.avatarUrl ?: p.avatarUrl, rdp(72), frameUrl = p.frameUrl, frameMime = p.frameMime)
            }
            Row(
                Modifier.padding(top = rdp(10)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                XaniText(name, Type.LabelBold, color = Color.White, fontSizeOverride = 17f)
                LevelMark(if (member.user.role == "host") p.receiverLevel else p.senderLevel, rdp(18))
                if (p.badgeUrl.isNotEmpty()) NameBadge(p.badgeUrl, p.badgeMime, rdp(18))
                isoFlag((person?.country ?: p.country)).takeIf { it.isNotEmpty() }?.let { flag ->
                    XaniText(flag, Type.Caption, fontSizeOverride = 14f)
                }
                GenderBadge(person?.gender ?: p.gender, size = rdp(24))
            }
            LiveRoleChips(role = p.role, isMod = targetMod, copy = copy)
            if (handle.isNotBlank() || p.id > 0L) {
                LiveIdentityRow(
                    username = person?.username ?: p.username,
                    userId = p.id,
                    copy = copy,
                    onToast = { toast = it },
                )
            }
            if (toast.isNotBlank()) {
                XaniText(toast, Type.Caption, color = Color(0xFF34D399), fontSizeOverride = 11f, modifier = Modifier.padding(top = rdp(4)))
            }
            person?.bio?.takeIf { it.isNotBlank() }?.let {
                XaniText(it, Type.Caption, color = Color.White.copy(alpha = 0.7f), fontSizeOverride = 12f, maxLines = 2, align = TextAlign.Center, modifier = Modifier.padding(top = rdp(6)))
            }
            Row(Modifier.padding(top = rdp(14)), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                StageStat("💎 " + formatCoins(member.coins), copy.t(Copy.LiveStageCoins))
                StageStat(copy.t(Copy.LiveStageSince, "t" to stageClock(member.satAtMs)), "seat ${member.seat}")
                person?.let { StageStat(compact(it.followers.toLong()), copy.t(Copy.LiveHostFollowers)) }
            }
            Row(Modifier.fillMaxWidth().padding(top = rdp(18)), horizontalArrangement = Arrangement.spacedBy(rdp(10))) {
                if (!me) {
                    Box(
                        Modifier
                            .weight(1f)
                            .height(rdp(44))
                            .clip(RoundedCornerShape(rdp(22)))
                            .then(
                                if (following) Modifier.background(Color.White.copy(alpha = 0.08f)).border(1.dp, Color.White.copy(alpha = 0.16f), RoundedCornerShape(rdp(22)))
                                else Modifier.background(Brush.linearGradient(listOf(Accent, Pink))),
                            )
                            .pressable(pressedScale = 0.95f, onClick = { FollowStore.set(p.id, !following) }),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(if (following) "✓ " + copy.t(Copy.LiveFollowing) else "+ " + copy.t(Copy.LiveFollow), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                    }
                    if (can(Perm.Chat)) {
                        Box(
                            Modifier
                                .weight(1f)
                                .height(rdp(44))
                                .clip(RoundedCornerShape(rdp(22)))
                                .background(Color.White.copy(alpha = 0.08f))
                                .border(1.dp, Color.White.copy(alpha = 0.16f), RoundedCornerShape(rdp(22)))
                                .pressable(pressedScale = 0.95f, onClick = {
                                    val target = person ?: PersonData(
                                        id = p.id,
                                        username = p.username,
                                        fullName = p.fullName,
                                        avatarUrl = p.avatarUrl,
                                        verified = false,
                                        followers = 0,
                                        following = following,
                                        followsYou = false,
                                        frameUrl = p.frameUrl,
                                        frameMime = p.frameMime,
                                        badgeUrl = p.badgeUrl,
                                        badgeMime = p.badgeMime,
                                        country = p.country,
                                        gender = p.gender,
                                    )
                                    InboxController.shared.requestChat(target)
                                    close()
                                }),
                            contentAlignment = Alignment.Center,
                        ) {
                            XaniText(copy.t(Copy.LiveInbox), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                        }
                    }
                    Box(
                        Modifier
                            .weight(1f)
                            .height(rdp(44))
                            .clip(RoundedCornerShape(rdp(22)))
                            .background(Color.White.copy(alpha = 0.08f))
                            .border(1.dp, Color.White.copy(alpha = 0.16f), RoundedCornerShape(rdp(22)))
                            .pressable(pressedScale = 0.95f, onClick = {
                                val handle = LiveMentions.handleOf(p)
                                if (handle.isNotBlank()) LiveSession.sendChat("@$handle", p)
                                close()
                            }),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(copy.t(Copy.LiveMention), Type.LabelBold, color = Color.White, fontSizeOverride = 12f)
                    }
                }
                Box(
                    Modifier
                        .weight(1f)
                        .height(rdp(44))
                        .clip(RoundedCornerShape(rdp(22)))
                        .background(Brush.linearGradient(listOf(Color(0xFFF59E0B), Pink)))
                        .pressable(pressedScale = 0.95f, onClick = { onGift(p.id); close() }),
                    contentAlignment = Alignment.Center,
                ) { XaniText(copy.t(Copy.LiveSendGift), Type.LabelBold, color = Color.White, fontSizeOverride = 12f) }
                if (isHost && member.user.role != "host") {
                    Box(
                        Modifier
                            .weight(1f)
                            .height(rdp(44))
                            .clip(RoundedCornerShape(rdp(22)))
                            .background(Danger.copy(alpha = 0.18f))
                            .border(1.dp, Danger.copy(alpha = 0.5f), RoundedCornerShape(rdp(22)))
                            .pressable(pressedScale = 0.95f, onClick = { onDrop(p.id); close() }),
                        contentAlignment = Alignment.Center,
                    ) { XaniText(copy.t(Copy.LiveStageRemove), Type.LabelBold, color = Color(0xFFFCA5A5), fontSizeOverride = 12f) }
                }
            }
        }
    }
}

@Composable
private fun StageStat(value: String, label: String) {
    Column(
        Modifier.clip(RoundedCornerShape(rdp(14))).background(Color.White.copy(alpha = 0.05f)).padding(horizontal = rdp(14), vertical = rdp(10)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(value, Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
        XaniText(label, Type.Caption, color = Color.White.copy(alpha = 0.5f), fontSizeOverride = 10f, modifier = Modifier.padding(top = rdp(2)))
    }
}

/** Host (audio): grow the seat count while live. Nobody moves. */
@Composable
internal fun SeatsSheet(
    stage: StageData,
    copy: Copy,
    onSeats: (Int) -> Unit,
    onClose: () -> Unit,
) {
    LiveSheet(onClose = onClose, background = SolidColor(Color(0xFF17112B))) { _ ->
        Column(
            Modifier.fillMaxWidth().padding(horizontal = rdp(20)).padding(bottom = rdp(28)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            XaniText(copy.t(Copy.LiveSeatsTitle), Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
            XaniText(copy.t(Copy.LiveSeatsHint), Type.Caption, color = Color.White.copy(alpha = 0.55f), fontSizeOverride = 12f, align = TextAlign.Center, modifier = Modifier.padding(top = rdp(4)))
            val occupied = stage.members.maxOfOrNull { it.seat } ?: 0
            Row(Modifier.padding(top = rdp(18)), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(18))) {
                StepButton("−", enabled = stage.seats > maxOf(2, occupied + 1)) { onSeats(stage.seats - 1) }
                XaniText(copy.t(Copy.LiveSeatsCount, "n" to "${stage.seats}"), Type.LabelBold, color = Color.White, fontSizeOverride = 22f)
                StepButton("+", enabled = stage.seats < StageData.AudioSeatMax) { onSeats(stage.seats + 1) }
            }
            Row(Modifier.padding(top = rdp(16)), horizontalArrangement = Arrangement.spacedBy(rdp(8))) {
                listOf(6, 12, 18, 24, 36, 45).forEach { n ->
                    val on = n == stage.seats
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(if (on) Accent else Color.White.copy(alpha = 0.08f))
                            .pressable(enabled = n > occupied, pressedScale = 0.92f, onClick = { onSeats(n) })
                            .padding(horizontal = rdp(12), vertical = rdp(7)),
                    ) { XaniText("$n", Type.LabelBold, color = if (n > occupied) Color.White else Color.White.copy(alpha = 0.3f), fontSizeOverride = 12f) }
                }
            }
        }
    }
}

/**
 * Host or moderator tapped an empty audio seat: hold it, release it, or
 * sweep the whole row. The room owner gets "move to this seat"; a moderator
 * gets "take this seat". Chair 01 cannot be locked on its own.
 * [seat] is the model index; the title shows the same number as the well.
 */
@Composable
internal fun SeatLockSheet(
    seat: Int,
    locked: Boolean,
    copy: Copy,
    /** Sit or move here; null hides the row (a locked seat, or no one who may sit). */
    onTake: (() -> Unit)? = null,
    /** Null uses "Take this seat". The room owner passes "Move to this seat". */
    takeLabel: String? = null,
    onLock: (locked: Boolean) -> Unit,
    onLockAll: (locked: Boolean) -> Unit,
    onClose: () -> Unit,
) {
    LiveSheet(onClose = onClose, background = SolidColor(Color(0xFF17112B))) { _ ->
        Column(
            Modifier.fillMaxWidth().padding(horizontal = rdp(20)).padding(bottom = rdp(28)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            XaniText(copy.t(Copy.LiveSeatTitle, "n" to "${seat + 1}"), Type.LabelBold, color = Color.White, fontSizeOverride = 16f)
            Spacer(Modifier.height(rdp(14)))
            if (onTake != null && !locked) {
                SeatLockRow("🪑", takeLabel ?: copy.t(Copy.LiveSeatTake)) { onTake(); onClose() }
            }
            if (seat > 0) {
                SeatLockRow("🔒", copy.t(if (locked) Copy.LiveSeatUnlock else Copy.LiveSeatLock)) {
                    onLock(!locked); onClose()
                }
            }
            SeatLockRow("🔐", copy.t(Copy.LiveSeatsLockAll)) { onLockAll(true); onClose() }
            SeatLockRow("🔓", copy.t(Copy.LiveSeatsUnlockAll)) { onLockAll(false); onClose() }
        }
    }
}

@Composable
private fun SeatLockRow(glyph: String, label: String, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(12)))
            .background(Color.White.copy(alpha = 0.06f))
            .pressable(pressedScale = 0.97f, onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(glyph, Type.Label, fontSizeOverride = 14f)
        Spacer(Modifier.width(rdp(10)))
        XaniText(label, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
    }
    Spacer(Modifier.height(rdp(8)))
}

@Composable
private fun StepButton(glyph: String, enabled: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .size(rdp(44))
            .clip(CircleShape)
            .background(if (enabled) Color.White.copy(alpha = 0.1f) else Color.White.copy(alpha = 0.04f))
            .border(1.dp, Color.White.copy(alpha = if (enabled) 0.2f else 0.08f), CircleShape)
            .pressable(enabled = enabled, pressedScale = 0.9f, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { XaniText(glyph, Type.LabelBold, color = Color.White.copy(alpha = if (enabled) 1f else 0.3f), fontSizeOverride = 20f) }
}

// ─── audio: the seat grid ────────────────────────────────────────────────────

/**
 * Audio seats as circular wells. Chair 01 (model seat 0) is the larger
 * gold-framed well; it is a chair, not the host role. Whoever the snapshot
 * puts on a seat is drawn there, including the room owner after they move.
 * Display numbers are 1-based; taps still send the 0-based model seat.
 * The grid uses the room's real seat count (2..[StageData.AudioSeatMax]).
 * Wells shrink to fit the leftover height so every seat shows at once with
 * no vertical scroll for a normal house; only an extreme 45-seat room still
 * falls back to scrolling once the wells hit their floor size.
 */
@Composable
internal fun AudioStage(
    stage: StageData,
    modifier: Modifier = Modifier,
    light: Boolean = false,
    /** Who is audibly speaking right now — their seats pulse waves. */
    speaking: Set<Long> = emptySet(),
    /**
     * Where each seat landed, for an overlay drawn above the grid
     * ([SeatStickerLayer]). Written in the layout phase into plain fields,
     * so publishing it costs the grid no recomposition; null in a room that
     * has no such overlay.
     */
    seatBounds: SeatBounds? = null,
    onSeat: (seat: Int, member: StageMemberData?) -> Unit,
) {
    val total = stage.seats.coerceIn(1, StageData.AudioSeatMax)
    val bySeat = remember(stage.members) { stage.members.associateBy { it.seat } }
    BoxWithConstraints(modifier.fillMaxSize()) {
        // One host row on top, then the guests four to a row. Size the wells
        // from BOTH width and the leftover height so every row fits on screen
        // — no bottom seats below the fold, no vertical scroll for a normal
        // house. Width keeps them from going oval; height keeps them from
        // shoving the last rows off. Only a 45-seat room hits the floor size
        // and scrolls. The host well matches the guests so the grid is even.
        val cols = 4
        val guestCount = (total - 1).coerceAtLeast(0)
        val guestRows = (guestCount + cols - 1) / cols
        val rows = 1 + guestRows
        val hGap = rdp(10)
        val vGap = rdp(8)
        // Reserve the name + 💎 line drawn under each well so the fit counts
        // the whole cell, not just the circle.
        val labelH = rdp(28)
        val widthWell = (maxWidth - hGap * (cols - 1)) / cols
        val heightWell = (maxHeight - rdp(8) - labelH * rows - vGap * (rows - 1)) / rows
        val well = minOf(widthWell, heightWell).coerceIn(rdp(38), rdp(72))
        Column(
            Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(vertical = rdp(4)),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(vGap),
        ) {
            if (total > 0) {
                key(0) {
                    Box(Modifier.publishSeatBounds(seatBounds, 0)) {
                        SeatWell(
                            bySeat[0],
                            seat = 0,
                            size = well,
                            light = light,
                            host = true,
                            speaking = bySeat[0]?.let { it.user.id in speaking && !it.muted } == true,
                            locked = 0 in stage.lockedSeats,
                            onTap = { onSeat(0, bySeat[0]) },
                        )
                    }
                }
            }
            for (rowStart in 1 until total step cols) {
                val rowEnd = (rowStart + cols).coerceAtMost(total)
                Row(
                    Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    // Fixed well width + even gaps: a full row fills the width,
                    // a short last row stays centered instead of spreading out,
                    // and nothing is pushed off the edge and hidden.
                    horizontalArrangement = Arrangement.spacedBy(hGap, Alignment.CenterHorizontally),
                ) {
                    for (seat in rowStart until rowEnd) {
                        key(seat) {
                            Box(Modifier.publishSeatBounds(seatBounds, seat)) {
                                SeatWell(
                                    bySeat[seat],
                                    seat = seat,
                                    size = well,
                                    light = light,
                                    host = false,
                                    speaking = bySeat[seat]?.let { it.user.id in speaking && !it.muted } == true,
                                    locked = seat in stage.lockedSeats,
                                    onTap = { onSeat(seat, bySeat[seat]) },
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * The "this seat is talking" waves: two soft rings swelling out of the
 * avatar and fading as they go, plus a steady rim so the state reads even
 * between pulses. The animated value is only read inside the draw pass, so
 * a room full of talkers re-draws these circles without recomposing the
 * grid. Green on purpose — it reads as "live voice" on the light wash, the
 * dark wash and every banner tint alike.
 */
@Composable
private fun SpeakingWaves(modifier: Modifier = Modifier) {
    val glow = Color(0xFF34D399)
    val t = rememberInfiniteTransition(label = "speaking").animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(durationMillis = 1200, easing = LinearEasing)),
        label = "wave",
    )
    Box(
        modifier.drawBehind {
            val base = size.minDimension / 2f
            val reach = base * 0.42f
            fun ring(p: Float) {
                drawCircle(
                    color = glow.copy(alpha = (1f - p) * 0.5f),
                    radius = base + reach * p,
                    style = Stroke(width = 2.dp.toPx()),
                )
            }
            ring(t.value)
            ring((t.value + 0.5f) % 1f)
            drawCircle(color = glow.copy(alpha = 0.85f), radius = base + 1.dp.toPx(), style = Stroke(width = 1.5.dp.toPx()))
        },
    )
}

/** One circular well. Empty: orange ring + number (lock glyph only when held). Occupied: avatar in the same well. */
@Composable
private fun SeatWell(
    member: StageMemberData?,
    seat: Int,
    size: Dp,
    light: Boolean,
    host: Boolean,
    speaking: Boolean,
    locked: Boolean,
    onTap: () -> Unit,
) {
    val ink = if (light) Color(0xFF1E1B3A) else Color.White
    val sub = ink.copy(alpha = 0.72f)
    val number = "$seat"
    val ring = Color(0xFFFF3B3B)
    val frameW = if (host) size * 1.7f else size
    Column(
        Modifier
            .requiredWidth(frameW)
            .pressable(pressedScale = 0.94f, onClick = onTap),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.requiredSize(width = frameW, height = size), contentAlignment = Alignment.Center) {
            if (host && member == null) {
                Image(
                    painter = painterResource(R.drawable.royal_wings),
                    contentDescription = null,
                    modifier = Modifier.fillMaxWidth().height(size * 0.72f),
                    contentScale = ContentScale.Fit,
                )
            }
            Box(Modifier.requiredSize(size), contentAlignment = Alignment.Center) {
            if (member == null) {
                Box(
                    Modifier
                        .fillMaxSize()
                        .drawBehind {
                            val r = this.size.minDimension / 2f
                            drawCircle(color = ring.copy(alpha = 0.16f), radius = r)
                            drawCircle(
                                color = ring,
                                radius = r - 1.dp.toPx(),
                                style = Stroke(width = 1.4.dp.toPx()),
                            )
                        },
                    contentAlignment = Alignment.Center,
                ) {
                    if (locked) XaniText("🔒", Type.LabelBold, color = sub, fontSizeOverride = 16f)
                    else CreateIco.Mic(ring, size * 0.46f, off = true)
                }
            } else {
                val p = member.user
                val name = p.fullName.ifBlank { p.username }.ifBlank { "…" }
                // PersonAvatar draws the worn frame at ~1.34× so it wraps the
                // face. Keep the seat circle at [size]; face fills it (frame
                // overflows outside). Never clip this well to a circle — that
                // trapped the frame inside the seat instead of around it.
                val wornFrame = FrameStore.frames.value[p.id]?.url.orEmpty()
                val framed = p.frameUrl.isNotEmpty() || wornFrame.isNotEmpty()
                // Framed: full seat for the avatar so the ring reads large.
                // Unframed: slight inset so the gold/guest border can sit outside.
                val face = if (framed) size else if (host) size - rdp(7) else size - rdp(5)
                if (speaking) SpeakingWaves(Modifier.matchParentSize())
                if (!framed) {
                    Box(
                        Modifier
                            .fillMaxSize()
                            .then(
                                if (host) {
                                    Modifier.border(rdp(3.5f), Brush.linearGradient(HostGoldRing), CircleShape)
                                } else {
                                    Modifier.border(rdp(2.4f), GuestRing, CircleShape)
                                },
                            ),
                    )
                }
                PersonAvatar(p.id, name, p.avatarUrl, face, p.frameUrl, p.frameMime)
                Box(Modifier.align(Alignment.BottomStart).padding(rdp(2))) {
                    MicMark(muted = member.muted, size = rdp(if (host) 10 else 8))
                }
            }
            }
        }
        Spacer(Modifier.height(rdp(4)))
        if (member != null) {
            val name = member.user.fullName.ifBlank { member.user.username }.ifBlank { "…" }
            XaniText(
                name,
                Type.Micro,
                color = ink,
                fontSizeOverride = if (host) 11f else 9f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                align = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(rdp(2))) {
                XaniText("💎", Type.Micro, fontSizeOverride = if (host) 9f else 8f)
                XaniText(
                    formatCoins(member.coins),
                    Type.Micro,
                    color = Diamond,
                    fontSizeOverride = if (host) 10f else 8f,
                    maxLines = 1,
                )
            }
        } else {
            XaniText(number, Type.LabelBold, color = sub, fontSizeOverride = 11f)
        }
    }
}

@Composable
private fun EmptySeatMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.Circle(12f, 8.5f, 3.4f, stroke(tint, 1.6f)),
        VShape.D("M5.5 18.5c0-3.4 2.8-5.8 6.5-5.8s6.5 2.4 6.5 5.8", stroke(tint, 1.6f)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

// ─── bottom-bar glyphs shared by host and viewer ─────────────────────────────

/** Ask to co-host: a person stepping up, with a plus — the "join stage" request. */
@Composable
internal fun RaiseHandMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        // A video camera with a plus on its body: "ask to join on camera",
        // which is what the request is — not "add a friend".
        VShape.Box(2.5f, 6.5f, 13.5f, 11f, 2.6f, stroke(tint, 1.7f)),
        VShape.D("M16 10.5l5-3v9l-5-3z", stroke(tint, 1.7f)),
        VShape.Line(9.25f, 9.25f, 9.25f, 14.75f, stroke(tint, 1.8f)),
        VShape.Line(6.5f, 12f, 12f, 12f, stroke(tint, 1.8f)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

/** Shield with a tick: the room's moderators. */
@Composable
internal fun ModeratorMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.D("M12 3l7 3v5c0 4.5-3 8.5-7 10-4-1.5-7-5.5-7-10V6z", stroke(tint, 1.8f)),
        VShape.D("M9 12l2 2 4-4", stroke(tint, 1.8f)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

/** Gift box: what a sender taps to give. The diamond is the receiver's counter. */
@Composable
internal fun GiftBoxMark(tint: Color = Color.White, size: Dp = rdp(20)) = VectorCanvas(
    shapes = listOf(
        VShape.D("M2.5 5.5h11V8h-11z", stroke(tint, 1.5f)),
        VShape.D("M3.5 8v5.5h9V8", stroke(tint, 1.5f)),
        VShape.Line(8f, 5.5f, 8f, 13.5f, stroke(tint, 1.5f)),
        VShape.D("M8 5.5C8 3.8 6.7 2.4 5.6 3 4.5 3.6 6 5.5 8 5.5z", stroke(tint, 1.5f)),
        VShape.D("M8 5.5c0-1.7 1.3-3.1 2.4-2.5 1.1.6-.4 2.5-2.4 2.5z", stroke(tint, 1.5f)),
    ),
    viewport = 16f,
    modifier = Modifier.size(size),
)

/** Phone down: leave the stage / end. */
@Composable
internal fun HangUpMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.D("M3 14.5c5-5 13-5 18 0l-2.5 2.5-3-1.5v-2.5c-2-.7-4-.7-6 0V15.5l-3 1.5z", stroke(tint, 1.7f)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

/** Comment bubble: open the composer. */
@Composable
internal fun MessageMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.D("M13 2.5H3c-.55 0-1 .45-1 1v6c0 .55.45 1 1 1h1.5V13l3.2-2.5H13c.55 0 1-.45 1-1v-6c0-.55-.45-1-1-1z", stroke(tint, 1.5f)),
    ),
    viewport = 16f,
    modifier = Modifier.size(size),
)

/** Envelope: open Inbox from the live action bar. */
@Composable
internal fun LiveInboxMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.D("M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z", stroke(tint, 1.6f)),
        VShape.D("M22 6l-10 7L2 6", stroke(tint, 1.6f)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

/** Hamburger lines: the more / leave menu. Same tap as the old dots. */
@Composable
internal fun MoreMark(tint: Color, size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.Box(2f, 4f, 12f, 1.6f, 0.8f, fill(tint)),
        VShape.Box(2f, 7.2f, 12f, 1.6f, 0.8f, fill(tint)),
        VShape.Box(2f, 10.4f, 12f, 1.6f, 0.8f, fill(tint)),
    ),
    viewport = 16f,
    modifier = Modifier.size(size),
)

@Composable
internal fun LiveHudRound(
    onClick: () -> Unit,
    background: Color = Color.Black.copy(alpha = 0.5f),
    border: Color = Color.White.copy(alpha = 0.12f),
    content: @Composable () -> Unit,
) {
    Box(
        Modifier
            .size(rdp(36))
            .clip(CircleShape)
            .background(background)
            .border(1.dp, border, CircleShape)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { content() }
}

/** PiP / minimize: four corner marks. */
@Composable
internal fun MinimizeMark(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
    shapes = listOf(
        VShape.D(
            "M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3",
            stroke(tint, 2f),
        ),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

/** Leave / end: power stem + open ring. */
@Composable
internal fun PowerMark(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
    shapes = listOf(
        VShape.Line(12f, 3.5f, 12f, 12f, stroke(tint, 2.2f)),
        VShape.D("M8 7.4A6.2 6.2 0 1 0 16 7.4", stroke(tint, 2f)),
    ),
    viewport = 24f,
    modifier = Modifier.size(size),
)

/**
 * Up to three faces already in the room (chat, stage, then the host) plus
 * the audience count. Tap opens the existing people sheet. No extra fetch.
 */
@Composable
internal fun ViewerFaceStack(
    faces: List<LivePersonData>,
    countLabel: String,
    onClick: () -> Unit,
) {
    Row(
        Modifier
            .clip(RoundedCornerShape(rdp(18)))
            .pressable(onClick = onClick)
            .padding(start = rdp(2), end = rdp(2), top = rdp(2), bottom = rdp(2)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(-8)),
    ) {
        faces.forEach { p ->
            val name = p.fullName.ifBlank { p.username }.ifBlank { "•" }
            Box(
                Modifier
                    .size(rdp(28))
                    .border(rdp(1.5f), Color(0xFF07070F), CircleShape)
                    .clip(CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                PersonAvatar(p.id, name, p.avatarUrl, rdp(28), p.frameUrl, p.frameMime)
            }
        }
        Box(
            Modifier
                .size(rdp(28))
                .clip(CircleShape)
                .background(Color.Black.copy(alpha = 0.55f))
                .border(1.dp, Color.White.copy(alpha = 0.14f), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            XaniText(countLabel, Type.LabelBold, color = Color.White, fontSizeOverride = 10f, maxLines = 1)
        }
    }
}

/**
 * Broadcast title to the right of the diamonds pill. Reuses the room's own
 * title string — never a missions chip.
 */
@Composable
internal fun RoomTitleChip(
    title: String,
    ink: Color,
    pill: Color,
    border: Color,
    modifier: Modifier = Modifier,
) {
    if (title.isBlank()) return
    Box(
        modifier
            .widthIn(max = rdp(168))
            .clip(RoundedCornerShape(rdp(14)))
            .background(pill)
            .border(1.dp, border, RoundedCornerShape(rdp(14)))
            .padding(horizontal = rdp(10), vertical = rdp(5)),
    ) {
        XaniText(
            title,
            Type.LabelBold,
            color = ink,
            fontSizeOverride = 11f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

/** Newest chatters, then seated guests, then the host — at most three faces. */
internal fun previewViewerFaces(
    chat: List<LiveChatData>,
    stage: StageData,
    hostId: Long,
    hostName: String,
    hostUsername: String,
    hostAvatar: String,
): List<LivePersonData> {
    val out = ArrayList<LivePersonData>(3)
    val seen = HashSet<Long>(8)
    fun add(p: LivePersonData) {
        if (out.size >= 3 || p.id == 0L || !seen.add(p.id)) return
        out.add(p)
    }
    for (i in chat.lastIndex downTo 0) add(chat[i].user)
    for (m in stage.members) add(m.user)
    if (out.size < 3 && hostId != 0L) {
        add(LivePersonData(hostId, hostUsername.removePrefix("@"), hostName, hostAvatar, "host"))
    }
    return out
}

/**
 * Stage notices as a short pill: declined, dropped, seat taken. Collected
 * here so neither screen holds a queue; one at a time, three seconds each.
 */
@Composable
internal fun StageNotices(copy: Copy, modifier: Modifier = Modifier) {
    var text by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        LiveSession.notices.collect { n ->
            text = when (n.code) {
                "stage_denied" -> copy.t(Copy.LiveStageDenied)
                "host_dropped" -> copy.t(Copy.LiveStageDropped)
                "seat_left" -> copy.t(Copy.LiveStageLeft)
                "stage_full", "seat_taken" -> n.message.ifBlank { copy.t(Copy.LiveStageFull) }
                "seat_locked" -> n.message.ifBlank { copy.t(Copy.LiveSeatLocked) }
                "seat_mod_only" -> n.message.ifBlank { copy.t(Copy.LiveSeatModOnly) }
                "pk_sent" -> copy.t(Copy.PkSentNotice)
                "pk_declined" -> copy.t(Copy.PkDeclined)
                "pk_expired" -> copy.t(Copy.PkExpired)
                "chat_muted", "live_muted" -> copy.t(Copy.LiveChatMuted)
                "chat_unmuted" -> copy.t(Copy.LiveUnmute)
                "made_mod" -> copy.t(Copy.LiveMadeMod)
                "mod_removed" -> copy.t(Copy.LiveModRemoved)
                "mod_mute", "mod_unmute", "mod_block", "mod_unblock", "mod_kick" -> copy.t(Copy.LiveModDone)
                "music_failed" -> copy.t(Copy.LiveMusicFailed)
                // Transport blips on seat leave / leave-open must not paint a
                // top "network" pill — the room is still live for everyone else.
                "failed", "timeout", "unavailable", "live_unavailable" -> ""
                else -> n.message
            }
            if (text.isNotBlank()) {
                delay(3_000)
                text = ""
            }
        }
    }
    if (text.isBlank()) return
    Box(
        modifier
            .clip(RoundedCornerShape(rdp(16)))
            .background(Color(0xE6171230))
            .border(1.dp, Color.White.copy(alpha = 0.14f), RoundedCornerShape(rdp(16)))
            .padding(horizontal = rdp(14), vertical = rdp(8)),
    ) { XaniText(text, Type.LabelBold, color = Color.White, fontSizeOverride = 12f) }
}

private fun stageClock(satAtMs: Long): String {
    if (satAtMs <= 0L) return "0:00"
    val s = ((System.currentTimeMillis() - satAtMs) / 1000L).coerceAtLeast(0L)
    val m = s / 60
    return if (m >= 60) "${m / 60}h ${m % 60}m" else "%d:%02d".format(m, s % 60)
}

private fun compact(n: Long): String = when {
    n >= 1_000_000 -> "%.1fM".format(n / 1_000_000f)
    n >= 10_000 -> "${n / 1000}K"
    n >= 1_000 -> "%.1fK".format(n / 1000f)
    else -> n.toString()
}
