package app.xani.feature.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import app.xani.ui.components.AppleIcon
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.ChevronDownIcon
import app.xani.ui.components.CircleIconButton
import app.xani.ui.components.FacebookIcon
import app.xani.ui.components.GoogleIcon
import app.xani.ui.components.HelpIcon
import app.xani.ui.components.MailIcon
import app.xani.ui.components.PrimaryCta
import app.xani.ui.components.ProviderButton
import app.xani.ui.components.TextLink
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.revealScale
import app.xani.ui.components.revealUp
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Light
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

@Composable
fun AuthChoiceScreen(
    appName: String,
    onEmail: () -> Unit,
    onProvider: (String) -> Unit,
    onLogIn: () -> Unit,
) {
    SystemBarIcons(lightBackground = true)

    AuthScaffold(background = Light.Background) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(20), vertical = rdp(12)),
            horizontalArrangement = Arrangement.End,
        ) {
            CircleIconButton(
                diameter = rdp(30),
                borderColor = Light.BorderIcon,
                onClick = { onProvider("help") },
                contentDescription = "Help",
            ) {
                HelpIcon(size = rdp(14))
            }
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(32)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Spacer(Modifier.height(rdp(8)))

            XaniMark(size = rdp(68), modifier = Modifier.revealScale())

            Spacer(Modifier.height(rdp(20)))

            XaniText(
                text = "Log in to $appName",
                style = Type.H1,
                color = Light.Text,
                align = TextAlign.Center,
                modifier = Modifier.revealUp(delayMillis = 50),
            )

            Spacer(Modifier.height(rdp(10)))

            XaniText(
                text = "Watch videos, go LIVE, and connect with millions of creators.",
                style = Type.Label,
                color = Light.Sub,
                align = TextAlign.Center,
                modifier = Modifier
                    .widthIn(max = rdp(270))
                    .revealUp(delayMillis = 120),
            )

            Spacer(Modifier.height(rdp(32)))

            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .revealUp(delayMillis = 200),
                verticalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Box {
                    PrimaryCta(
                        text = "Continue with Email",
                        enabled = true,
                        onClick = onEmail,
                    )
                    Box(
                        modifier = Modifier
                            .align(Alignment.CenterStart)
                            .padding(start = rdp(16)),
                    ) {
                        MailIcon(size = rdp(20))
                    }
                }

                ProviderButton(label = "Continue with Google", onClick = { onProvider("google") }) {
                    GoogleIcon(size = rdp(20))
                }
                ProviderButton(label = "Continue with Apple", onClick = { onProvider("apple") }) {
                    AppleIcon(size = rdp(20))
                }
                ProviderButton(
                    label = "Continue with Facebook",
                    onClick = { onProvider("facebook") },
                ) {
                    FacebookIcon(size = rdp(20))
                }
            }

            Spacer(Modifier.height(rdp(24)))

            ChevronDownIcon(size = rdp(16), tint = Light.Muted)
        }

        Spacer(Modifier.height(rdp(24)))

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(32), end = rdp(32), bottom = rdp(36)),
            verticalArrangement = Arrangement.spacedBy(rdp(16)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            XaniText(
                text = "By continuing, you agree to our Terms of Service and acknowledge " +
                    "that you have read our Privacy Policy to learn how we collect, use, " +
                    "and share your data.",
                style = Type.Micro,
                color = Light.Muted,
                align = TextAlign.Center,
            )

            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(4)),
            ) {
                XaniText(
                    text = "Already have an account?",
                    style = Type.Label,
                    color = Light.TextSoft,
                )
                TextLink(text = "Log in", onClick = onLogIn, color = Dark.Primary)
            }
        }
    }
}
