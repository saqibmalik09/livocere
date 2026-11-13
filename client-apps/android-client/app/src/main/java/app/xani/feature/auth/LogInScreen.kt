package app.xani.feature.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import app.xani.i18n.Copy
import app.xani.i18n.rememberCopy
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.BackIcon
import app.xani.ui.components.CircleIconButton
import app.xani.ui.components.GoogleIcon
import app.xani.ui.components.HelpIcon
import app.xani.ui.components.LightField
import app.xani.ui.components.PasswordField
import app.xani.ui.components.TextLink
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.theme.LocalXaniColors
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

@Composable
fun LogInScreen(
    appName: String,
    busy: Boolean,
    error: String,
    onBack: () -> Unit,
    onSignUp: () -> Unit,
    onHelp: () -> Unit,
    onRecover: () -> Unit,
    onProvider: (String) -> Unit,
    onSubmit: (identifier: String, password: String) -> Unit,
    agreed: Boolean,
    onAgree: () -> Unit,
    busyProvider: String = "",
) {
    CompositionLocalProvider(LocalXaniColors provides AuthLight.SheetColors) {
        var showPolicy by rememberSaveable { mutableStateOf(false) }
        Box(Modifier.fillMaxSize()) {
            LogInBody(
                busy = busy,
                error = error,
                agreed = agreed,
                onAgree = onAgree,
                onBack = onBack,
                onSignUp = onSignUp,
                onHelp = onHelp,
                onRecover = onRecover,
                onOpenPolicy = { showPolicy = true },
                onProvider = onProvider,
                onSubmit = onSubmit,
                busyProvider = busyProvider,
            )
            if (showPolicy) {
                AuthPrivacyPolicyScreen(
                    appName = appName,
                    onBack = { showPolicy = false },
                )
            }
        }
    }
}

@Composable
private fun LogInBody(
    busy: Boolean,
    error: String,
    agreed: Boolean,
    onAgree: () -> Unit,
    onBack: () -> Unit,
    onSignUp: () -> Unit,
    onHelp: () -> Unit,
    onRecover: () -> Unit,
    onOpenPolicy: () -> Unit,
    onProvider: (String) -> Unit,
    onSubmit: (identifier: String, password: String) -> Unit,
    busyProvider: String,
) {
    SystemBarIcons(lightBackground = true)
    val copy = rememberCopy()

    var identifier by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    var revealed by remember { mutableStateOf(false) }
    var needAgree by remember { mutableStateOf(false) }

    val valid = identifier.trim().length > 2 && password.isNotEmpty()
    val formBusy = busy && busyProvider.isEmpty()
    val formPad = Modifier
        .fillMaxWidth()
        .padding(horizontal = rdp(32))

    fun gated(action: () -> Unit) {
        if (!agreed) {
            needAgree = true
            return
        }
        if (!busy) action()
    }

    AuthScaffold(background = AuthLight.Page, glow = AuthLight.Sky) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(20), vertical = rdp(8)),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            CircleIconButton(
                diameter = rdp(36),
                borderColor = AuthLight.Line,
                onClick = onBack,
                contentDescription = copy.t(Copy.AuthBack),
            ) {
                BackIcon(size = rdp(16), tint = AuthLight.Ink)
            }
            CircleIconButton(
                diameter = rdp(36),
                borderColor = AuthLight.Line,
                onClick = onHelp,
                contentDescription = copy.t(Copy.AuthHelp),
            ) {
                HelpIcon(size = rdp(16), tint = AuthLight.Sub)
            }
        }

        Column(
            modifier = formPad,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Spacer(Modifier.height(rdp(12)))
            XaniMark(size = rdp(84))
            Spacer(Modifier.height(rdp(28)))
        }

        Column(
            modifier = formPad,
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(rdp(14)),
        ) {
            LightField(
                value = identifier,
                onValueChange = { identifier = it.trim() },
                placeholder = copy.t(Copy.AuthIdentifierHint),
                keyboardType = KeyboardType.Email,
                maxChars = 254,
                pill = true,
            )

            PasswordField(
                value = password,
                onValueChange = { password = it },
                placeholder = copy.t(Copy.AuthPasswordHint),
                revealed = revealed,
                onToggleReveal = { revealed = !revealed },
                imeAction = ImeAction.Done,
                pill = true,
            )

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End,
            ) {
                TextLink(
                    text = copy.t(Copy.AuthForgotPassword),
                    onClick = onRecover,
                    color = AuthLight.Purple,
                )
            }

            AuthMessageCard(text = error)

            AuthFillCta(
                text = copy.t(Copy.AuthLogin),
                fill = AuthLight.Purple,
                enabled = valid && !busy,
                loading = formBusy,
                onClick = { gated { onSubmit(identifier, password) } },
            )
        }

        Spacer(Modifier.height(rdp(48)))

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(32), end = rdp(32), bottom = rdp(28)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(rdp(22)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                AuthRoundAction(
                    label = copy.t(Copy.AuthGoogle),
                    onClick = { gated { onProvider("google") } },
                    loading = busyProvider == "google",
                ) {
                    GoogleIcon(size = rdp(22))
                }
            }

            Spacer(Modifier.height(rdp(22)))

            AuthSwitchRow(
                prompt = copy.t(Copy.AuthNoAccount),
                action = copy.t(Copy.AuthSignUp),
                onClick = onSignUp,
            )

            Spacer(Modifier.height(rdp(16)))

            AuthAgreeRow(
                copy = copy,
                agreed = agreed,
                highlight = needAgree,
                onToggle = {
                    onAgree()
                    needAgree = false
                },
                onOpenUserPolicy = onOpenPolicy,
                onOpenPrivacy = onOpenPolicy,
            )
            if (needAgree) {
                Spacer(Modifier.height(rdp(8)))
                XaniText(
                    text = copy.t(Copy.AuthAgreeContinue),
                    style = Type.Micro,
                    color = AuthLight.Warn,
                    align = TextAlign.Center,
                )
            }
        }
    }
}
