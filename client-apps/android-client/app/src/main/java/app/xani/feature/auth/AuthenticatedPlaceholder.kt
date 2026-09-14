package app.xani.feature.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.DarkGlow
import app.xani.ui.components.XaniWordmark
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Dark
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Terminal state of the auth flow. The signed-in surfaces (feed, inbox, live,
 * profile) are deliberately not implemented yet.
 */
@Composable
fun AuthenticatedPlaceholder(appName: String) {
    SystemBarIcons(lightBackground = false)

    AuthScaffold(background = Dark.Background, glow = DarkGlow, scrollable = false) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(horizontal = rdp(32)),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(rdp(16)),
            ) {
                XaniWordmark(
                    wordmark = appName.lowercase(),
                    markSize = 40f,
                    textSize = 40f,
                )
                XaniText(
                    text = "Signed in to $appName",
                    style = Type.Label,
                    color = Dark.MutedFg,
                    align = TextAlign.Center,
                )
                XaniText(
                    text = "Feed, Inbox, Live and Profile arrive in the next phase.",
                    style = Type.Caption,
                    color = Dark.Dim,
                    align = TextAlign.Center,
                )
            }
        }
    }
}
