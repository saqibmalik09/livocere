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
import androidx.compose.foundation.layout.widthIn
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
import androidx.compose.ui.text.style.TextOverflow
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
    val idText = userId.toString()
    CopyPill(
        text = copy.t(Copy.ProfileUserId, "n" to idText),
        clipLabel = "user_id",
        clipText = idText,
        spoken = copy.t(Copy.ProfileCopyId) + ": " + idText,
        onCopied = onCopied,
        // An id is a handful of digits: it is never the thing that overflows.
        shrinkText = false,
        iconOnly = false,
        modifier = modifier,
        background = background,
        labelColor = labelColor,
        iconColor = iconColor,
    )
}

/**
 * The handle with its own copy control, drawn as the same pill as
 * [CopyableUserId] so the two sit side by side as a pair.
 *
 * Separate from the id because people are asked for different things: a
 * friend wants the `@name` to search for, support wants the number. Copying
 * one should never hand over the other.
 */
@Composable
internal fun CopyableHandle(
    copy: Copy,
    username: String,
    onCopied: () -> Unit,
    modifier: Modifier = Modifier,
    background: Color = ProfileTokens.Bg2,
    labelColor: Color = ProfileTokens.Sub,
    iconColor: Color = ProfileTokens.Muted,
) {
    // No handle yet (a fresh account, or a person the room only knows by id).
    val handle = username.trim()
    if (handle.isEmpty()) return
    val shown = "@$handle"
    CopyPill(
        text = shown,
        clipLabel = "username",
        clipText = shown,
        spoken = copy.t(Copy.ProfileCopyUsername) + ": " + shown,
        onCopied = onCopied,
        // A long handle gives way to the icon instead of pushing it out.
        shrinkText = true,
        iconOnly = false,
        modifier = modifier,
        background = background,
        labelColor = labelColor,
        iconColor = iconColor,
    )
}

/**
 * The handle's copy control with the handle itself left out: a square the size
 * of a thumb that holds only the icon.
 *
 * The owner's own profile needs this one. There the handle is already a tap
 * target — it opens the account switcher — so [CopyableHandle] cannot go in:
 * its click covers the whole pill and would swallow that shortcut. This sits
 * beside the handle as its own target instead, and copies the same `@name`
 * through the same [CopyPill], so neither surface can drift from the other.
 */
@Composable
internal fun CopyHandleIcon(
    copy: Copy,
    username: String,
    onCopied: () -> Unit,
    modifier: Modifier = Modifier,
    background: Color = ProfileTokens.Bg2,
    iconColor: Color = ProfileTokens.Muted,
) {
    // Nothing to copy, nothing to draw — as in [CopyableHandle].
    val handle = username.trim()
    if (handle.isEmpty()) return
    val shown = "@$handle"
    CopyPill(
        text = shown,
        clipLabel = "username",
        clipText = shown,
        spoken = copy.t(Copy.ProfileCopyUsername) + ": " + shown,
        onCopied = onCopied,
        // No text is drawn, so there is nothing to shrink.
        shrinkText = false,
        iconOnly = true,
        modifier = modifier,
        background = background,
        // The label is never drawn in this mode; only the icon has a colour.
        labelColor = Color.Unspecified,
        iconColor = iconColor,
    )
}

/**
 * One value, one tap, one tick. The tick replaces the icon for a moment
 * instead of raising a toast, because the live room's card has no toast lane
 * and the profile would rather not cover itself.
 */
@Composable
private fun CopyPill(
    text: String,
    clipLabel: String,
    clipText: String,
    spoken: String,
    onCopied: () -> Unit,
    /**
     * Let the text shrink so the icon always survives. Off by default: a
     * weight needs a bounded width, and only the callers that place this
     * pill in a measured row can promise one.
     */
    shrinkText: Boolean,
    /**
     * Drop the text and keep the icon, for the one place the value already has
     * a tap target of its own (the owner's handle opens the account switcher).
     * The square stays as tall as the full pill so the thumb target survives.
     */
    iconOnly: Boolean,
    modifier: Modifier,
    background: Color,
    labelColor: Color,
    iconColor: Color,
) {
    val context = LocalContext.current
    var flash by remember(clipText) { mutableStateOf(false) }
    LaunchedEffect(flash) {
        if (!flash) return@LaunchedEffect
        kotlinx.coroutines.delay(1_400)
        flash = false
    }
    fun put() {
        context.getSystemService(ClipboardManager::class.java)
            ?.setPrimaryClip(ClipData.newPlainText(clipLabel, clipText))
        flash = true
        onCopied()
    }
    Row(
        modifier = modifier
            // The whole pill is the target; 32dp keeps it thumb-sized even
            // though the line itself is only caption-tall.
            .heightIn(min = rdp(32))
            // Without the text the pill would shrink to the glyph, so the
            // icon-only square is held to the same 32dp in both directions.
            .then(if (iconOnly) Modifier.widthIn(min = rdp(32)) else Modifier)
            .clip(RoundedCornerShape(rdp(10)))
            .background(background)
            .pressable(onClick = ::put)
            // Screen readers get the action and the value; the pill's own
            // text is swallowed by the merged click node, so it is said here.
            .semantics { contentDescription = spoken }
            .padding(
                start = if (iconOnly) rdp(6) else rdp(10),
                end = rdp(6),
                top = rdp(4),
                bottom = rdp(4),
            ),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = if (iconOnly) Arrangement.Center else Arrangement.spacedBy(rdp(4)),
    ) {
        if (!iconOnly) {
            XaniText(
                text,
                Type.Caption,
                color = labelColor,
                fontSizeOverride = 12f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = if (shrinkText) Modifier.weight(1f, fill = false) else Modifier,
            )
        }
        Box(
            Modifier.size(rdp(22)),
            contentAlignment = Alignment.Center,
        ) {
            if (flash) ProfileIco.Check(Color(0xFF22C55E), rdp(14))
            else ProfileIco.CopyLink(iconColor, rdp(14))
        }
    }
}
