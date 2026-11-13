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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.zIndex
import app.xani.i18n.Copy
import app.xani.i18n.rememberCopy
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.GoogleIcon
import app.xani.ui.components.MailIcon
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.theme.LocalXaniColors
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

@Composable
fun AuthChoiceScreen(
    appName: String,
    busy: Boolean,
    error: String,
    onMail: () -> Unit,
    onProvider: (String) -> Unit,
    agreed: Boolean,
    onAgree: () -> Unit,
    busyProvider: String = "",
) {
    CompositionLocalProvider(LocalXaniColors provides AuthLight.SheetColors) {
        var showPolicy by rememberSaveable { mutableStateOf(false) }
        Box(Modifier.fillMaxSize()) {
            AuthChoiceBody(
                busy = busy,
                error = error,
                agreed = agreed,
                onAgree = onAgree,
                onMail = onMail,
                onProvider = onProvider,
                onOpenPolicy = { showPolicy = true },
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
private fun AuthChoiceBody(
    busy: Boolean,
    error: String,
    agreed: Boolean,
    onAgree: () -> Unit,
    onMail: () -> Unit,
    onProvider: (String) -> Unit,
    onOpenPolicy: () -> Unit,
    busyProvider: String,
) {
    SystemBarIcons(lightBackground = true)
    val copy = rememberCopy()
    var needAgree by remember { mutableStateOf(false) }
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
                .zIndex(2f)
                .fillMaxWidth()
                .padding(start = rdp(20), top = rdp(8), end = rdp(20)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            AuthLangChip()
        }

        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.TopCenter) {
            AuthFireworks()
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(72)),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                XaniMark(size = rdp(88))
                Spacer(Modifier.height(rdp(22)))
                XaniText(
                    text = copy.t(Copy.AuthGetStarted),
                    style = Type.H1,
                    color = AuthLight.Ink,
                    align = TextAlign.Center,
                )
                Spacer(Modifier.height(rdp(8)))
                XaniText(
                    text = copy.t(Copy.AuthGetStartedSub),
                    style = Type.Caption,
                    color = AuthLight.Sub,
                    align = TextAlign.Center,
                )
            }
        }

        Spacer(Modifier.height(rdp(36)))

        Column(
            modifier = formPad,
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            val googleBusy = busyProvider == "google"
            var connectingDots by remember { mutableIntStateOf(1) }
            if (googleBusy) {
                LaunchedEffect(Unit) {
                    while (true) {
                        delay(350)
                        connectingDots = connectingDots % 3 + 1
                    }
                }
            }
            AuthFillCta(
                text = if (googleBusy) {
                    copy.t(Copy.AuthConnectingGoogle) + ".".repeat(connectingDots)
                } else {
                    copy.t(Copy.AuthGoogle)
                },
                fill = AuthLight.Teal,
                enabled = !busy || googleBusy,
                loading = false,
                leading = {
                    if (googleBusy) Spinner(size = rdp(18)) else GoogleIcon(size = rdp(20))
                },
                onClick = { gated { onProvider("google") } },
            )

            AuthMessageCard(text = error)

            Spacer(Modifier.height(rdp(56)))

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(rdp(28), Alignment.CenterHorizontally),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                AuthRoundAction(
                    label = copy.t(Copy.AuthMail),
                    onClick = { gated(onMail) },
                ) {
                    MailIcon(size = rdp(22), tint = AuthLight.Ink)
                }
            }

            Spacer(Modifier.height(rdp(28)))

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

            Spacer(Modifier.height(rdp(28)))
        }
    }
}
