package app.xani.feature.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.style.TextAlign
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.CheckIcon
import app.xani.ui.components.DarkCta
import app.xani.ui.components.DarkGlow
import app.xani.ui.components.OtpBadgeIcon
import app.xani.ui.components.OtpInput
import app.xani.ui.components.TextLink
import app.xani.ui.components.XaniText
import app.xani.ui.components.revealUp
import app.xani.ui.theme.Dark
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

private const val CodeLength = 6
private const val ResendSeconds = 59

@Composable
fun OtpScreen(
    destination: String,
    onVerified: () -> Unit,
) {
    SystemBarIcons(lightBackground = false)

    var code by rememberSaveable { mutableStateOf("") }
    var secondsLeft by rememberSaveable { mutableIntStateOf(ResendSeconds) }
    var resendCycle by rememberSaveable { mutableIntStateOf(0) }
    val focus = remember { FocusRequester() }
    val keyboard = LocalSoftwareKeyboardController.current
    val complete = code.length == CodeLength

    fun grabFocus() {
        runCatching { focus.requestFocus() }
        keyboard?.show()
    }

    LaunchedEffect(Unit) { grabFocus() }

    // One coroutine for the whole countdown instead of restarting an effect per tick.
    LaunchedEffect(resendCycle) {
        while (secondsLeft > 0) {
            delay(1_000)
            secondsLeft -= 1
        }
    }

    AuthScaffold(background = Dark.Background, glow = DarkGlow) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = rdp(32), vertical = rdp(40)),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .revealUp()
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        onClick = { grabFocus() },
                    ),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Box(
                    modifier = Modifier
                        .size(rdp(80))
                        .clip(RoundedCornerShape(rdp(24)))
                        .background(Dark.Primary.copy(alpha = 0.08f))
                        .border(
                            rdp(1),
                            Dark.Primary.copy(alpha = 0.20f),
                            RoundedCornerShape(rdp(24)),
                        ),
                    contentAlignment = Alignment.Center,
                ) {
                    OtpBadgeIcon(size = rdp(36))
                }

                Spacer(Modifier.height(rdp(28)))

                XaniText(
                    text = "Enter the code",
                    style = Type.H2,
                    color = Dark.Foreground,
                    align = TextAlign.Center,
                )

                Spacer(Modifier.height(rdp(8)))

                XaniText(
                    text = if (destination.isEmpty()) {
                        "We sent a $CodeLength-digit code to your inbox"
                    } else {
                        "Sent to $destination"
                    },
                    style = Type.Label,
                    color = Dark.Dim,
                    align = TextAlign.Center,
                )

                Spacer(Modifier.height(rdp(36)))

                OtpInput(
                    code = code,
                    onCodeChange = { code = it },
                    length = CodeLength,
                    verified = complete,
                    modifier = Modifier.focusRequester(focus),
                )

                Spacer(Modifier.height(rdp(24)))

                if (complete) {
                    Row(
                        modifier = Modifier
                            .clip(RoundedCornerShape(rdp(20)))
                            .background(Dark.Success.copy(alpha = 0.10f))
                            .border(
                                rdp(1),
                                Dark.Success.copy(alpha = 0.30f),
                                RoundedCornerShape(rdp(20)),
                            )
                            .padding(horizontal = rdp(16), vertical = rdp(8)),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                    ) {
                        CheckIcon(size = rdp(14), tint = Dark.Success)
                        XaniText(
                            text = "Code complete",
                            style = Type.Caption,
                            color = Dark.Success,
                        )
                    }
                    Spacer(Modifier.height(rdp(24)))
                }

                DarkCta(
                    text = "Verify code",
                    enabled = complete,
                    onClick = onVerified,
                    modifier = Modifier.fillMaxWidth(),
                )

                Spacer(Modifier.height(rdp(20)))

                if (secondsLeft > 0) {
                    XaniText(
                        text = "Resend in 0:${secondsLeft.toString().padStart(2, '0')}",
                        style = Type.Caption,
                        color = Dark.Dim,
                        align = TextAlign.Center,
                    )
                } else {
                    TextLink(
                        text = "Resend code",
                        onClick = {
                            secondsLeft = ResendSeconds
                            resendCycle += 1
                        },
                        color = Dark.PrimarySoft,
                    )
                }
            }
        }
    }
}
