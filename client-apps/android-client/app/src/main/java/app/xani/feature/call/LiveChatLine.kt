package app.xani.feature.call

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.xani.core.net.LiveChatData
import app.xani.feature.social.AssetAnimation
import app.xani.feature.social.LevelMark
import app.xani.feature.social.NameBadge
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.flow.first

/** Filters the existing room chat. Gift lines are `event == "gift"` on the same list. */
internal enum class LiveChatTab { All, Chat, Gift }

internal fun List<LiveChatData>.forTab(tab: LiveChatTab): List<LiveChatData> = when (tab) {
    LiveChatTab.All -> this
    LiveChatTab.Chat -> filter { it.event.isEmpty() }
    LiveChatTab.Gift -> filter { it.event == "gift" }
}

/** All / Chat / Gift over the bottom-left comments. Filters [LiveChatList]; no new socket. */
@Composable
internal fun LiveChatTabs(
    tab: LiveChatTab,
    copy: Copy,
    modifier: Modifier = Modifier,
    ink: Color = Color.White,
    onTab: (LiveChatTab) -> Unit,
) {
    Row(
        modifier.padding(top = rdp(4), bottom = rdp(4), end = rdp(8)),
        horizontalArrangement = Arrangement.spacedBy(rdp(14)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        listOf(LiveChatTab.All, LiveChatTab.Chat, LiveChatTab.Gift).forEach { t ->
            val on = t == tab
            val label = when (t) {
                LiveChatTab.All -> copy.t(Copy.LiveAll)
                LiveChatTab.Chat -> copy.t(Copy.LiveChatTab)
                LiveChatTab.Gift -> copy.t(Copy.LiveGiftTab)
            }
            // Extra padding so Gift (rightmost) keeps a fat hit target and
            // does not leak vertical drags into the stream-switch zone.
            Column(
                Modifier
                    .pressable(pressedScale = 0.96f, onClick = { onTab(t) })
                    .padding(horizontal = rdp(6), vertical = rdp(4)),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                XaniText(
                    label,
                    Type.LabelBold,
                    color = if (on) ink else ink.copy(alpha = 0.55f),
                    fontSizeOverride = 12f,
                )
                Box(
                    Modifier
                        .padding(top = rdp(2))
                        .height(rdp(2))
                        .width(rdp(16))
                        .clip(CircleShape)
                        .background(if (on) ink else Color.Transparent),
                )
            }
        }
    }
}

/**
 * One line of room chat, the same on the host's and the viewer's screen:
 * the sender's picture on the left; their full name, gifting level and
 * badge on the top row (plus "@who" a sticker is for); the message — or the
 * sticker — underneath, then the emoji people put on it. A line still in
 * flight (id 0) is dimmed until the server echoes it. Nothing is drawn for
 * a level or badge the person does not have, so a plain viewer's line stays
 * plain.
 *
 * [onUser] fires on a tap of the picture or the name; [onHold] on a long
 * press anywhere on the line (the reaction row). Either may be null.
 */
@Composable
fun LiveChatLine(
    m: LiveChatData,
    nameTint: Color,
    background: Color,
    corner: Dp,
    badgeSize: Dp,
    nameSize: Float = 11f,
    textSize: Float = 12f,
    stickerSize: Dp = rdp(72),
    avatarSize: Dp = rdp(28),
    onUser: (() -> Unit)? = null,
    onHold: (() -> Unit)? = null,
    onReact: ((String) -> Unit)? = null,
    /** How a "like" system line reads after the name ("liked the LIVE ❤️"), localised by the caller. */
    likeLabel: String = "",
    /** How an "enter" system line reads after the name ("has entered the room 👋"). */
    enterLabel: String = "",
    /** How a "leave" system line reads after the name ("has left the room"). */
    leaveLabel: String = "",
    /**
     * How a "gift" system line reads after the name. Arguments are the gift
     * title (from [LiveChatData.text]) and the receiver's display name.
     * Callers pass a localised [app.xani.i18n.Copy.LiveGiftSentLine].
     */
    giftLabel: ((String, String) -> String)? = null,
    /**
     * How a sticker aimed at someone reads ("sent @{to} a sticker"); the
     * argument is the receiver's `@handle`. Callers pass a localised
     * [app.xani.i18n.Copy.LiveStickerSentLine]. Null keeps the bare "@name" chip.
     */
    stickerLabel: ((String) -> String)? = null,
) {
    val name = m.user.fullName.ifBlank { m.user.username }.ifBlank { "…" }
    val to = m.to?.let { p -> p.fullName.ifBlank { p.username } }?.takeIf { it.isNotBlank() }
    // A sticker aimed at someone reads like a gift line — "sent @ali a
    // sticker" — instead of a bare chip; the chip stays for callers that do
    // not pass the wording.
    val stickerLine = if (m.sticker != null && m.event.isEmpty() && m.text.isBlank() && m.to != null && stickerLabel != null) {
        stickerLabel("@" + LiveMentions.handleOf(m.to))
    } else null
    val body = when (m.event) {
        "like" -> likeLabel.ifBlank { "❤️" }
        "enter" -> enterLabel.ifBlank { "👋" }
        "leave" -> leaveLabel.ifBlank { "…" }
        "gift" -> {
            val gift = m.text.ifBlank { "gift" }
            val toName = to.orEmpty()
            giftLabel?.invoke(gift, toName)
                ?: if (toName.isNotEmpty()) "sent $gift to $toName" else "sent $gift"
        }
        else -> stickerLine ?: m.text
    }
    // The "@who" chip doubles the name when the body already carries it: an
    // @mention typed into the text, or the sticker wording above.
    val chip = to != null && m.event != "gift" && stickerLine == null && !LiveMentions.bodyNames(m.text, m.to)
    val settled = m.id != 0L
    val gestures = if (onHold != null || onUser != null) {
        Modifier.combinedClickable(onClick = { onUser?.invoke() }, onLongClick = { if (settled) onHold?.invoke() })
    } else Modifier
    Row(
        Modifier
            .clip(RoundedCornerShape(corner))
            .background(background)
            .then(gestures)
            .padding(horizontal = rdp(8), vertical = rdp(5)),
        verticalAlignment = Alignment.Top,
    ) {
        PersonAvatar(
            m.user.id, name, m.user.avatarUrl, avatarSize,
            frameUrl = m.user.frameUrl, frameMime = m.user.frameMime,
        )
        Spacer(Modifier.width(rdp(8)))
        Column(verticalArrangement = Arrangement.spacedBy(rdp(2))) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(5)),
            ) {
                XaniText(name, Type.LabelBold, color = nameTint, fontSizeOverride = nameSize, maxLines = 1)
                LevelMark(m.user.senderLevel, badgeSize)
                if (m.user.badgeUrl.isNotEmpty()) {
                    NameBadge(m.user.badgeUrl, m.user.badgeMime, badgeSize)
                }
                if (m.user.mod) {
                    XaniText("MOD", Type.LabelBold, color = Color(0xFF34D399), fontSizeOverride = 8f, modifier = Modifier.clip(RoundedCornerShape(rdp(4))).background(Color(0x3334D399)).padding(horizontal = rdp(4), vertical = rdp(1)))
                }
                if (chip && to != null) {
                    XaniText("@$to", Type.LabelBold, color = LiveMentions.Ink, fontSizeOverride = nameSize, maxLines = 1)
                }
            }
            if (body.isNotEmpty()) {
                val bodyColor = when (m.event) {
                    "like" -> Color(0xFFF9A8D4)
                    "enter" -> Color(0xFF6EE7B7)
                    "leave" -> Color.White.copy(alpha = 0.55f)
                    "gift" -> Color(0xFFFDE68A)
                    else -> Color.White.copy(alpha = if (settled) 0.92f else 0.6f)
                }
                if (m.event.isEmpty() && '@' in body) {
                    // Typed lines: every @mention in mention ink, the rest as
                    // before (the style's size is scaled by XaniText like an override).
                    XaniText(
                        LiveMentions.annotate(body),
                        Type.Caption.copy(color = bodyColor, fontSize = textSize.sp),
                    )
                } else {
                    XaniText(body, Type.Caption, color = bodyColor, fontSizeOverride = textSize)
                }
            }
            m.sticker?.let { s ->
                AssetAnimation(s.imageUrl, s.imageMime, Modifier.size(stickerSize), maxEdge = 240)
            }
            if (m.reactions.isNotEmpty()) {
                Row(Modifier.padding(top = rdp(2)), horizontalArrangement = Arrangement.spacedBy(rdp(4))) {
                    // A handful at most: a line rarely draws more than a few distinct emoji.
                    m.reactions.entries.sortedByDescending { it.value }.take(5).forEach { (emoji, n) ->
                        val mine = emoji == m.myReaction
                        Row(
                            Modifier
                                .clip(RoundedCornerShape(rdp(10)))
                                .background(if (mine) Color(0x558B5CF6) else Color.White.copy(alpha = 0.12f))
                                .then(if (mine) Modifier.border(1.dp, Color(0xAA8B5CF6), RoundedCornerShape(rdp(10))) else Modifier)
                                .then(if (onReact != null) Modifier.pressable(pressedScale = 0.9f, onClick = { onReact(emoji) }) else Modifier)
                                .padding(horizontal = rdp(6), vertical = rdp(1)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                        ) {
                            XaniText(emoji, Type.Caption, fontSizeOverride = 11f)
                            if (n > 1) XaniText("$n", Type.LabelBold, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 10f)
                        }
                    }
                }
            }
        }
    }
}

/**
 * Room chat overlay shared by host and viewer. Newest sits at the bottom of
 * the short pane (same reverseLayout the inbox thread uses). A firehose of
 * lines used to cancel [androidx.compose.foundation.lazy.LazyListState.animateScrollToItem]
 * against a top-down list, so after the 132–160 dp window filled (~5–10
 * comments) the viewport stayed on the first rows. Snap to index 0, never
 * animate; leave the place if the person has scrolled up to read back.
 */
@Composable
fun LiveChatList(
    chat: List<LiveChatData>,
    modifier: Modifier = Modifier,
    line: @Composable (LiveChatData) -> Unit,
) {
    val state = rememberLazyListState()
    val newest = chat.lastOrNull()
    LaunchedEffect(newest?.id, newest?.clientId, chat.size) {
        if (chat.isEmpty()) return@LaunchedEffect
        if (state.isScrollInProgress || state.firstVisibleItemIndex > 1) return@LaunchedEffect
        snapshotFlow { state.layoutInfo.totalItemsCount }
            .first { it > 0 }
        if (state.isScrollInProgress || state.firstVisibleItemIndex > 1) return@LaunchedEffect
        state.scrollToItem(0)
    }
    LazyColumn(
        state = state,
        reverseLayout = true,
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        items(
            items = chat.asReversed(),
            key = { if (it.id != 0L) it.id else it.clientId.hashCode().toLong() },
        ) { m ->
            line(m)
        }
    }
}
