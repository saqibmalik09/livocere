package app.xani.feature.call

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import app.xani.core.net.LiveChatData
import app.xani.feature.social.AssetAnimation
import app.xani.feature.social.LevelMark
import app.xani.feature.social.NameBadge
import app.xani.feature.social.PersonAvatar
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * One line of room chat, the same on the host's and the viewer's screen:
 * the sender's picture on the left; their full name, gifting level and
 * badge on the top row (plus "@who" a sticker is for); the message — or the
 * sticker — underneath. A line still in flight (id 0) is dimmed until the
 * server echoes it. Nothing is drawn for a level or badge the person does
 * not have, so a plain viewer's line stays plain.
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
) {
    val name = m.user.fullName.ifBlank { m.user.username }.ifBlank { "…" }
    val settled = m.id != 0L
    val to = m.to?.let { p -> p.fullName.ifBlank { p.username } }?.takeIf { it.isNotBlank() }
    Row(
        Modifier
            .clip(RoundedCornerShape(corner))
            .background(background)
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
                if (to != null) {
                    XaniText("@$to", Type.LabelBold, color = Color(0xFFA78BFA), fontSizeOverride = nameSize, maxLines = 1)
                }
            }
            if (m.text.isNotEmpty()) {
                XaniText(
                    m.text,
                    Type.Caption,
                    color = Color.White.copy(alpha = if (settled) 0.92f else 0.6f),
                    fontSizeOverride = textSize,
                )
            }
            m.sticker?.let { s ->
                AssetAnimation(s.imageUrl, s.imageMime, Modifier.size(stickerSize), maxEdge = 240)
            }
        }
    }
}
