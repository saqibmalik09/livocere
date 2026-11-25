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
            val tone = palette[i % palette.size]
            val ink = tone.ink
            val fill = tone.fill
            val border = tone.border
            XaniText(
                title,
                Type.LabelBold,
                color = ink,
                fontSizeOverride = 11f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier
                    .clip(RoundedCornerShape(rdp(8)))
                    .background(fill)
                    .border(1.dp, border.copy(alpha = 0.55f), RoundedCornerShape(rdp(8)))
                    .padding(horizontal = rdp(9), vertical = rdp(4)),
            )
        }
    }
}

/** Caps the header so a many-role account never wraps the jewel band. */
private const val MaxProfileRoleChips = 6

/** ink / fill / border — solid fills so chips stay readable on any header. */
private data class RoleChipTone(val ink: Color, val fill: Color, val border: Color)

private val LightRolePalette = listOf(
    RoleChipTone(Color.White, Color(0xFF7C3AED), Color(0xFF5B21B6)),
    RoleChipTone(Color.White, Color(0xFFDB2777), Color(0xFF9D174D)),
    RoleChipTone(Color.White, Color(0xFF059669), Color(0xFF047857)),
    RoleChipTone(Color(0xFF1A1208), Color(0xFFFBBF24), Color(0xFFD97706)),
)

/** Me header (dark / gold chrome): opaque chips, dark ink on gold / white on jewel. */
private val DarkRolePalette = listOf(
    RoleChipTone(Color(0xFF1A1208), Color(0xFFE8C36A), Color(0xFFC9A227)),
    RoleChipTone(Color.White, Color(0xFF6D28D9), Color(0xFFA78BFA)),
    RoleChipTone(Color(0xFF052E1C), Color(0xFF34D399), Color(0xFF10B981)),
    RoleChipTone(Color.White, Color(0xFFDB2777), Color(0xFFF472B6)),
)
