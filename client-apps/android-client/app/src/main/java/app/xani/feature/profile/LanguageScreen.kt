package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.AppLang
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Language list. The radio only marks a choice; [AppLang] changes when Done
 * is tapped, so leaving with Back keeps the language that was already on.
 */
@Composable
internal fun LanguageScreen(copy: Copy, onBack: () -> Unit) {
    BackHandler(onBack = onBack)
    val saved by AppLang.current.collectAsState()
    var picked by remember(saved) { mutableStateOf(saved) }
    val choices = remember { AppLang.choices() }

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
                .padding(horizontal = rdp(12), vertical = rdp(12)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.size(rdp(40)).pressable(onClick = onBack), contentAlignment = Alignment.Center) {
                ProfileIco.Back(ProfileTokens.Text)
            }
            XaniText(
                copy.t(Copy.ProfileLanguage),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 17f,
                modifier = Modifier.weight(1f),
            )
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(10)))
                    .pressable(onClick = {
                        AppLang.select(picked)
                        onBack()
                    })
                    .padding(horizontal = rdp(12), vertical = rdp(8)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.CreateDone), Type.LabelBold, color = ProfileTokens.AccentDeep, fontSizeOverride = 15f)
            }
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

        Column(
            Modifier
                .padding(horizontal = rdp(16), vertical = rdp(16))
                .clip(RoundedCornerShape(rdp(16)))
                .background(Color.White)
                .verticalScroll(rememberScrollState())
                .padding(bottom = LocalFeedBottomReserve.current),
        ) {
            choices.forEachIndexed { i, code ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .pressable(onClick = { picked = code })
                        .padding(horizontal = rdp(18), vertical = rdp(16)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    XaniText(
                        AppLang.label(code),
                        Type.Label,
                        color = ProfileTokens.Text,
                        fontSizeOverride = 16f,
                        modifier = Modifier.weight(1f),
                    )
                    LanguageRadio(on = code == picked)
                }
                if (i < choices.lastIndex) {
                    Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.RowLine))
                }
            }
        }
        Spacer(Modifier.weight(1f))
    }
}

@Composable
private fun LanguageRadio(on: Boolean) {
    Box(
        Modifier
            .size(rdp(22))
            .clip(CircleShape)
            .border(rdp(2), if (on) ProfileTokens.AccentDeep else Color(0xFFCCCCCC), CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        if (on) {
            Box(
                Modifier
                    .size(rdp(12))
                    .clip(CircleShape)
                    .background(ProfileTokens.AccentDeep),
            )
        }
    }
}
