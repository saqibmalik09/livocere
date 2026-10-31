package app.xani.feature.social

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Every live role this person holds, as the profile header paints them:
 * one chip, titles joined with · . Draws nothing when the list is empty.
 */
@Composable
fun RoleTitlesMark(
    titles: List<String>,
    modifier: Modifier = Modifier,
    dark: Boolean = true,
) {
    if (titles.isEmpty()) return
    val bg = if (dark) Color.White.copy(alpha = 0.10f) else Color(0x148B5CF6)
    val ink = if (dark) Color(0xFFE9D5FF) else Color(0xFF7C3AED)
    Box(
        modifier
            .padding(top = rdp(6))
            .clip(RoundedCornerShape(rdp(12)))
            .background(bg)
            .padding(horizontal = rdp(10), vertical = rdp(4)),
    ) {
        XaniText(
            titles.joinToString(" · "),
            Type.LabelBold,
            color = ink,
            fontSizeOverride = 12f,
            maxLines = 4,
            overflow = TextOverflow.Ellipsis,
            align = TextAlign.Center,
        )
    }
}
