package app.xani.feature.profile

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Account id with a copy control. Support and ops ask for this number; putting
 * it on the profile and the drawer means it is one tap away and never needs a
 * separate screen. Copies the numeric id only — the handle is [CopyableUsername].
 */
@Composable
internal fun CopyableUserId(
    copy: Copy,
    userId: Long,
    onCopied: () -> Unit,
    modifier: Modifier = Modifier,
    compact: Boolean = false,
) {
    if (userId <= 0L) return
    val idText = userId.toString()
    CopyableValue(
        label = copy.t(Copy.ProfileUserId, "n" to idText),
        clip = idText,
        clipLabel = "user_id",
        onCopied = onCopied,
        modifier = modifier,
        compact = compact,
        labelColor = MeProfile.Mute,
    )
}

/**
 * Own-profile handle row. Copies `@handle` as shown; skipped when the account
 * has no username yet. Distinct from [CopyableUserId] so each value has its
 * own copy control. The 40dp hit is the icon, not the text line — stacking
 * two 40dp text rows was the Y-gap on the identity block.
 */
@Composable
internal fun CopyableUsername(
    username: String,
    onCopied: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val handle = remember(username) { username.trim().trimStart('@') }
    if (handle.isEmpty()) return
    val shown = "@$handle"
    CopyableValue(
        label = shown,
        clip = shown,
        clipLabel = "username",
        onCopied = onCopied,
        modifier = modifier,
        compact = true,
        labelColor = MeProfile.Ink,
    )
}

@Composable
private fun CopyableValue(
    label: String,
    clip: String,
    clipLabel: String,
    onCopied: () -> Unit,
    modifier: Modifier,
    compact: Boolean,
    labelColor: Color,
) {
    val context = LocalContext.current
    var flash by remember(clip) { mutableStateOf(false) }
    LaunchedEffect(flash) {
        if (!flash) return@LaunchedEffect
        kotlinx.coroutines.delay(1_400)
        flash = false
    }
    fun copyValue() {
        context.getSystemService(ClipboardManager::class.java)
            ?.setPrimaryClip(ClipData.newPlainText(clipLabel, clip))
        flash = true
        onCopied()
    }
    val rowMod = if (compact) {
        // Text-height row. 40dp minHeight here was the identity Y-gap: username
        // and ID each ate a full tap-row instead of sitting 0–2dp apart.
        modifier
            .fillMaxWidth()
            .clipToBounds()
    } else {
        modifier
            .clip(RoundedCornerShape(rdp(10)))
            .background(MeProfile.Gold.copy(alpha = 0.12f))
            .border(rdp(1), MeProfile.Gold.copy(alpha = 0.22f), RoundedCornerShape(rdp(10)))
            .pressable(onClick = ::copyValue)
            .padding(start = rdp(10), end = rdp(6), top = rdp(4), bottom = rdp(4))
    }
    Row(
        modifier = rowMod,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
    ) {
        XaniText(
            label,
            if (compact) Type.Caption.copy(lineHeight = 14.sp) else Type.Caption,
            color = labelColor,
            fontSizeOverride = 12f,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = if (compact) Modifier.weight(1f, fill = false) else Modifier,
        )
        if (compact) {
            // Parent measures 14dp (glyph). requiredSize(40) is the tap only —
            // clipToBounds on the row keeps it from stealing the next line.
            Box(Modifier.size(rdp(14)), contentAlignment = Alignment.Center) {
                Box(
                    Modifier
                        .requiredSize(40.dp)
                        .pressable(onClick = ::copyValue),
                    contentAlignment = Alignment.Center,
                ) {
                    if (flash) ProfileIco.Check(Color(0xFF22C55E), rdp(14))
                    else ProfileIco.CopyLink(MeProfile.Gold.copy(alpha = 0.9f), rdp(14))
                }
            }
        } else {
            Box(Modifier.size(rdp(22)), contentAlignment = Alignment.Center) {
                if (flash) ProfileIco.Check(Color(0xFF22C55E), rdp(14))
                else ProfileIco.CopyLink(MeProfile.Gold.copy(alpha = 0.75f), rdp(14))
            }
        }
    }
}
