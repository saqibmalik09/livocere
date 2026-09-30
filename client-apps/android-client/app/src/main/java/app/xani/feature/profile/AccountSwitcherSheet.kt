package app.xani.feature.profile

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import app.xani.core.media.RemoteImage
import app.xani.core.net.AuthState
import app.xani.core.net.MediaConfig
import app.xani.core.net.SavedAccount
import app.xani.core.net.Xani
import app.xani.i18n.Copy
import app.xani.ui.components.LiveSheet
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * TikTok-style account picker: saved accounts on this device, tap to switch,
 * or create / log in to another without signing out of the current one.
 */
@Composable
internal fun AccountSwitcherSheet(
    copy: Copy,
    onClose: () -> Unit,
    onCreateAccount: () -> Unit,
    onAddAccount: () -> Unit,
) {
    val accounts by Xani.session.accounts.collectAsState()
    val auth by Xani.session.state.collectAsState()
    val activeId = (auth as? AuthState.SignedIn)?.user?.id ?: 0L
    val switchError by Xani.session.switchError.collectAsState()

    LaunchedEffect(Unit) { Xani.session.clearSwitchError() }

    LiveSheet(
        onClose = onClose,
        background = Brush.verticalGradient(listOf(Color.White, Color(0xFFF7F7F8))),
    ) { close ->
        Column(
            Modifier
                .fillMaxWidth()
                .heightIn(max = rdp(460))
                .padding(horizontal = rdp(16))
                .padding(bottom = rdp(20)),
        ) {
            XaniText(
                copy.t(Copy.ProfileSwitchAccounts),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 17f,
                modifier = Modifier.padding(bottom = rdp(12)),
            )
            if (switchError.isNotEmpty()) {
                XaniText(
                    switchError,
                    Type.Caption,
                    color = ProfileTokens.Danger,
                    fontSizeOverride = 12f,
                    modifier = Modifier.padding(bottom = rdp(8)),
                )
            }
            Column(
                Modifier
                    .fillMaxWidth()
                    .heightIn(max = rdp(260))
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                accounts.forEach { account ->
                    AccountRow(
                        account = account,
                        active = account.userId == activeId,
                        onClick = {
                            if (account.userId != activeId) {
                                Xani.session.switchTo(account.userId)
                            }
                            close()
                        },
                        onRemove = {
                            Xani.session.removeAccount(account.userId)
                            if (accounts.size <= 1) close()
                        },
                    )
                }
            }
            Spacer(Modifier.height(rdp(10)))
            SwitcherAction(
                label = copy.t(Copy.HelpCreateAccount),
                filled = false,
                onClick = {
                    close()
                    onCreateAccount()
                },
            )
            Spacer(Modifier.height(rdp(8)))
            SwitcherAction(
                label = copy.t(Copy.HelpAddAccount),
                filled = true,
                onClick = {
                    close()
                    onAddAccount()
                },
            )
        }
    }
}

@Composable
private fun SwitcherAction(
    label: String,
    filled: Boolean,
    onClick: () -> Unit,
) {
    Box(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(12)))
            .background(if (filled) ProfileTokens.AccentSoft else Color.White)
            .border(
                1.dp,
                if (filled) Color.Transparent else ProfileTokens.Hairline,
                RoundedCornerShape(rdp(12)),
            )
            .pressable(onClick = onClick)
            .padding(vertical = rdp(14)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(
            label,
            Type.LabelBold,
            color = ProfileTokens.Accent,
            fontSizeOverride = 14f,
        )
    }
}

@Composable
private fun AccountRow(
    account: SavedAccount,
    active: Boolean,
    onClick: () -> Unit,
    onRemove: () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(12)))
            .background(if (active) ProfileTokens.AccentSoft else Color.White)
            .border(
                1.dp,
                if (active) ProfileTokens.Accent.copy(alpha = 0.35f) else ProfileTokens.Hairline,
                RoundedCornerShape(rdp(12)),
            )
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val url = MediaConfig.url(account.avatarUrl.ifEmpty { null })
        Box(
            Modifier
                .size(rdp(44))
                .clip(CircleShape)
                .background(ProfileTokens.Bg3),
            contentAlignment = Alignment.Center,
        ) {
            if (url.isNotEmpty()) {
                RemoteImage(
                    url = url,
                    modifier = Modifier.fillMaxSize(),
                    maxEdge = 128,
                    fallback = Color.Transparent,
                )
            } else {
                val initial = account.fullName.ifBlank { account.username }.take(1).uppercase()
                XaniText(initial, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f)
            }
        }
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            XaniText(
                account.fullName.ifBlank { account.username },
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 14f,
            )
            XaniText(
                "@${account.username}",
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 12f,
            )
        }
        if (active) {
            XaniText("✓", Type.LabelBold, color = ProfileTokens.Accent, fontSizeOverride = 16f)
        } else {
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(8)))
                    .pressable(onClick = onRemove)
                    .padding(horizontal = rdp(8), vertical = rdp(6)),
            ) {
                XaniText("Remove", Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f)
            }
        }
    }
}
