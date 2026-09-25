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
import app.xani.feature.social.NameBadge
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * One line of room chat, the same on the host's and the viewer's screen:
 * badge, name, then the text — or, for a sticker, "@who" it is for on the
 * name row and the picture under it. A line still in flight (id 0) is dimmed
 * until the server echoes it.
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
) {
    val name = m.user.fullName.ifBlank { m.user.username }.ifBlank { "…" }
    val settled = m.id != 0L
    val to = m.to?.let { p -> p.username.ifBlank { p.fullName } }?.takeIf { it.isNotBlank() }
    Column(
        Modifier
            .clip(RoundedCornerShape(corner))
            .background(background)
            .padding(horizontal = rdp(9), vertical = rdp(5)),
        verticalArrangement = Arrangement.spacedBy(rdp(4)),
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(5)),
        ) {
            if (m.user.badgeUrl.isNotEmpty()) {
                NameBadge(m.user.badgeUrl, m.user.badgeMime, badgeSize)
            }
            XaniText(name, Type.LabelBold, color = nameTint, fontSizeOverride = nameSize, maxLines = 1)
            if (to != null) {
                XaniText("@$to", Type.LabelBold, color = Color(0xFFA78BFA), fontSizeOverride = nameSize, maxLines = 1)
            }
            if (m.text.isNotEmpty()) {
                XaniText(
                    m.text,
                    Type.Caption,
                    color = Color.White.copy(alpha = if (settled) 0.92f else 0.6f),
                    fontSizeOverride = textSize,
                    modifier = Modifier.weight(1f, fill = false),
                )
            }
        }
        m.sticker?.let { s ->
            Row {
                if (m.user.badgeUrl.isNotEmpty()) Spacer(Modifier.width(badgeSize + rdp(5)))
                AssetAnimation(s.imageUrl, s.imageMime, Modifier.size(stickerSize), maxEdge = 240)
            }
        }
    }
}
