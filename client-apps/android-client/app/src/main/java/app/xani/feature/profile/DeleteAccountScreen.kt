package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import app.xani.core.net.Xani
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Colors
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch

/**
 * Settings → Delete account.
 *
 * The delete is soft and never immediate: the server parks the account for 24
 * hours and revokes every session, so this screen signs the user out on
 * success. Signing in again inside that window keeps the account, which is why
 * the copy says so before the tap rather than after.
 *
 * Deliberately two gates — a tick and then a red button — because an
 * accidental tap here is unrecoverable once the window closes.
 */
@Composable
internal fun DeleteAccountScreen(
    copy: Copy,
    onBack: () -> Unit,
    onDeleted: (String) -> Unit,
) {
    BackHandler(onBack = onBack)
    val brand = LocalBrand.current
    val scope = rememberCoroutineScope()
    var understood by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    Column(
        Modifier
            .fillMaxSize()
            .background(ProfileTokens.Bg2)
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(Color.White)
                .padding(horizontal = rdp(20), vertical = rdp(16)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier.size(rdp(40)).pressable(onClick = onBack),
                contentAlignment = Alignment.Center,
            ) { ProfileIco.Back(ProfileTokens.Text) }
            XaniText(
                copy.t(Copy.DeleteAccountTitle),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 17f,
            )
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

        Column(
            Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = rdp(20), vertical = rdp(24)),
        ) {
            XaniText(
                copy.t(Copy.DeleteAccountHeading, "app" to brand.name),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 18f,
            )
            Spacer(Modifier.height(rdp(12)))
            XaniText(
                copy.t(Copy.DeleteAccountBody),
                Type.Label,
                color = Color(0xFF666666),
                fontSizeOverride = 14f,
            )

            Spacer(Modifier.height(rdp(18)))
            Box(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(ProfileTokens.DangerSoft)
                    .padding(rdp(14)),
            ) {
                XaniText(
                    copy.t(Copy.DeleteAccountRecoverNote),
                    Type.Caption,
                    color = ProfileTokens.Danger,
                    fontSizeOverride = 13f,
                )
            }

            Spacer(Modifier.height(rdp(20)))
            Row(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(Color.White)
                    .pressable(onClick = { understood = !understood; error = "" })
                    .padding(rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .size(rdp(20))
                        .clip(RoundedCornerShape(rdp(5)))
                        .background(if (understood) ProfileTokens.Danger else Color(0xFFE5E5E5)),
                    contentAlignment = Alignment.Center,
                ) {
                    if (understood) ProfileIco.Check(Color.White, rdp(12))
                }
                Spacer(Modifier.size(rdp(12)))
                XaniText(
                    copy.t(Copy.DeleteAccountConfirmLabel),
                    Type.Label,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 14f,
                    modifier = Modifier.weight(1f),
                )
            }

            if (error.isNotEmpty()) {
                Spacer(Modifier.height(rdp(14)))
                XaniText(
                    error,
                    Type.Caption,
                    color = Colors.Error,
                    align = TextAlign.Center,
                    modifier = Modifier.fillMaxWidth(),
                )
            }

            Spacer(Modifier.height(rdp(24)))
            val canDelete = understood && !busy
            Box(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(if (canDelete) ProfileTokens.Danger else Color(0xFFDDDDDD))
                    .pressable(enabled = canDelete) {
                        scope.launch {
                            busy = true
                            error = ""
                            val response = Xani.auth.requestAccountDeletion()
                            busy = false
                            if (!response.ok) {
                                error = response.message.ifBlank { copy.t(Copy.FeatureUnavailable) }
                                return@launch
                            }
                            // The server already revoked every session, so the
                            // local one is dead either way — sign out so the app
                            // lands on the login wall the user can recover from.
                            onDeleted(copy.t(Copy.DeleteAccountDone))
                            Xani.session.signOut()
                        }
                    }
                    .padding(vertical = rdp(15)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    copy.t(Copy.DeleteAccountCta),
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 15f,
                )
            }

            Spacer(Modifier.height(rdp(12)))
            Box(
                Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(Color.White)
                    .pressable(onClick = onBack)
                    .padding(vertical = rdp(15)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    copy.t(Copy.DeleteAccountCancel),
                    Type.LabelBold,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 15f,
                )
            }
        }
    }
}
