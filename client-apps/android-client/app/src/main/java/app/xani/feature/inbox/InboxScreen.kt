package app.xani.feature.inbox

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.style.TextAlign
import app.xani.feature.main.InboxMark
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import androidx.compose.foundation.layout.statusBarsPadding
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/** Reserved empty slot. Chat, activity and notifications land in a later pass. */
@Composable
fun InboxScreen(copy: Copy) {
    val bottom = LocalFeedBottomReserve.current
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Dark.Background)
            .statusBarsPadding()
            .padding(bottom = bottom)
            .padding(horizontal = rdp(32)),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        InboxMark(size = rdp(52), tint = Dark.PrimarySoft)
        XaniText(copy.t(Copy.InboxTitle), Type.H1, color = Dark.Foreground)
        XaniText(
            text = copy.t(Copy.InboxBody),
            style = Type.Caption,
            color = Dark.Dim,
            align = TextAlign.Center,
        )
        Box(
            modifier = Modifier
                .padding(top = rdp(8))
                .border(rdp(1), Dark.Primary.copy(alpha = 0.3f), RoundedCornerShape(rdp(20)))
                .background(Dark.Primary.copy(alpha = 0.15f), RoundedCornerShape(rdp(20)))
                .padding(horizontal = rdp(20), vertical = rdp(8)),
        ) {
            XaniText(copy.t(Copy.ComingSoon), Type.LabelBold, color = Dark.PrimarySoft, fontSizeOverride = 12f)
        }
    }
}
