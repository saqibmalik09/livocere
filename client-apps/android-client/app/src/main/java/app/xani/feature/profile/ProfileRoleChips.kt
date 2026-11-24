package app.xani.feature.profile

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Account-level role pills (Host, Agency, …) for Me / public profile headers.
 *
 * Titles come from the server ([MembershipContext.roleTitle] / `role_titles`)
 * — never invented client-side. Distinct from live-room [LiveRoleChips]
 * (host/guest/mod for the current broadcast only).
 */
@Composable
internal fun ProfileRoleChips(
    titles: List<String>,
    modifier: Modifier = Modifier,
    onDark: Boolean = false,
    onClick: (() -> Unit)? = null,
) {
    val chips = remember(titles) {
        titles.asSequence()
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .distinct()
            .take(MaxProfileRoleChips)
            .toList()
    }
    if (chips.isEmpty()) return
    val palette = if (onDark) DarkRolePalette else LightRolePalette
    val rowMod = modifier
        .then(if (onClick != null) Modifier.pressable(onClick = onClick) else Modifier)
        .horizontalScroll(rememberScrollState())
        .padding(top = rdp(6))
    Row(
        rowMod,
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        chips.forEachIndexed { i, title ->
            val (ink, fill) = palette[i % palette.size]
            XaniText(
                title,
                Type.LabelBold,
                color = ink,
                fontSizeOverride = 10f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .clip(RoundedCornerShape(rdp(8)))
                    .background(fill)
                    .border(1.dp, ink.copy(alpha = 0.4f), RoundedCornerShape(rdp(8)))
                    .padding(horizontal = rdp(8), vertical = rdp(3)),
            )
        }
    }
}

/** Caps the header so a many-role account never wraps the jewel band. */
private const val MaxProfileRoleChips = 6

private val LightRolePalette = listOf(
    Color(0xFF7C3AED) to Color(0x1A7C3AED),
    Color(0xFFDB2777) to Color(0x1ADB2777),
    Color(0xFF059669) to Color(0x1A059669),
    Color(0xFFD97706) to Color(0x1AD97706),
)

private val DarkRolePalette = listOf(
    Color(0xFFE8C36A) to Color(0x33E8C36A),
    Color(0xFFA78BFA) to Color(0x33A78BFA),
    Color(0xFF34D399) to Color(0x3334D399),
    Color(0xFFF472B6) to Color(0x33F472B6),
)
