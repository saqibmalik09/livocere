package app.xani.feature.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Colors
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Auth failure / notice card — signup, login, Google, OTP. One place so every
 * screen shows the same clear banner instead of a faint caption that is easy
 * to miss.
 */
@Composable
fun AuthMessageCard(
    text: String,
    modifier: Modifier = Modifier,
    error: Boolean = true,
) {
    if (text.isEmpty()) return
    val shape = RoundedCornerShape(rdp(14))
    val bg = if (error) Color(0x33EF4444) else Dark.Primary.copy(alpha = 0.12f)
    val border = if (error) Colors.Error.copy(alpha = 0.55f) else Dark.Primary.copy(alpha = 0.35f)
    val ink = if (error) Colors.Error else Dark.PrimarySoft
    Box(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .background(bg)
            .border(rdp(1), border, shape)
            .padding(horizontal = rdp(14), vertical = rdp(12)),
    ) {
        XaniText(
            text = text,
            style = Type.Caption,
            color = ink,
            align = TextAlign.Center,
            modifier = Modifier.fillMaxWidth(),
            fontSizeOverride = 13f,
        )
    }
}
