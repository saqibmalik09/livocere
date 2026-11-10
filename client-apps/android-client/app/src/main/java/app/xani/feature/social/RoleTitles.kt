package app.xani.feature.social

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Every live role this person holds, each as its own rounded pill — the header
 * mark on the profile and the user cards a live room opens. Pills wrap onto a
 * second line on a narrow screen instead of pushing the name or badges off,
 * and nothing is drawn when the list is empty. [dark] picks the palette: a
 * frosted violet-pink on the dark live cards, a soft violet on the light
 * profile. Every title given is shown, in order.
 */
@Composable
fun RoleTitlesMark(
    titles: List<String>,
    modifier: Modifier = Modifier,
    dark: Boolean = true,
) {
    if (titles.isEmpty()) return
    // Static fills, remembered so a recomposition reuses the same brush.
    val fill = remember(dark) {
        if (dark) Brush.linearGradient(listOf(Color(0x3FA78BFA), Color(0x2FF472B6)))
        else Brush.linearGradient(listOf(Color(0x228B5CF6), Color(0x14EC4899)))
    }
    val border = if (dark) Color.White.copy(alpha = 0.18f) else Color(0x338B5CF6)
    val ink = if (dark) Color(0xFFF3E8FF) else Color(0xFF7C3AED)
    val shape = RoundedCornerShape(rdp(11))
    FlowRow(
        modifier.padding(top = rdp(6)),
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
        verticalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        titles.forEach { title ->
            XaniText(
                title,
                Type.LabelBold,
                color = ink,
                fontSizeOverride = 12.5f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .clip(shape)
                    .background(fill)
                    .border(rdp(1), border, shape)
                    .padding(horizontal = rdp(11), vertical = rdp(5)),
            )
        }
    }
}
