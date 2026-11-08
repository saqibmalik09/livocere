package app.xani.feature.profile

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Account id with a copy control. Support and ops ask for this number; putting
 * it next to the handle (own profile, drawer, somebody else's profile, and the
 * card a live room opens on a name) means it is one tap away and never needs a
 * separate screen.
 *
 * The three colours are parameters because the live room draws this on a dark
 * sheet; the defaults are the light profile tokens the first callers use.
 */
@Composable
internal fun CopyableUserId(
    copy: Copy,
    userId: Long,
    onCopied: () -> Unit,
    modifier: Modifier = Modifier,
    background: Color = ProfileTokens.Bg2,
    labelColor: Color = ProfileTokens.Sub,
    iconColor: Color = ProfileTokens.Muted,
) {
    // An unknown account has nothing worth copying — draw no control at all.
    if (userId <= 0L) return
    val context = LocalContext.current
    val idText = userId.toString()
    var flash by remember(userId) { mutableStateOf(false) }
    LaunchedEffect(flash) {
        if (!flash) return@LaunchedEffect
        kotlinx.coroutines.delay(1_400)
        flash = false
    }
    fun copyId() {
        context.getSystemService(ClipboardManager::class.java)
            ?.setPrimaryClip(ClipData.newPlainText("user_id", idText))
        flash = true
        onCopied()
    }
    // Screen readers get the action and the number; the pill's own text is
    // swallowed by the merged click node, so it has to be said here.
    val label = copy.t(Copy.ProfileCopyId) + ": " + idText
    Row(
        modifier = modifier
            // The whole pill is the target; 32dp keeps it thumb-sized even
            // though the id line itself is only caption-tall.
            .heightIn(min = rdp(32))
            .clip(RoundedCornerShape(rdp(10)))
            .background(background)
            .pressable(onClick = ::copyId)
            .semantics { contentDescription = label }
            .padding(start = rdp(10), end = rdp(6), top = rdp(4), bottom = rdp(4)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
    ) {
        XaniText(
            copy.t(Copy.ProfileUserId, "n" to idText),
            Type.Caption,
            color = labelColor,
            fontSizeOverride = 12f,
            maxLines = 1,
        )
        Box(
            Modifier.size(rdp(22)),
            contentAlignment = Alignment.Center,
        ) {
            if (flash) ProfileIco.Check(Color(0xFF22C55E), rdp(14))
            else ProfileIco.CopyLink(iconColor, rdp(14))
        }
    }
}
