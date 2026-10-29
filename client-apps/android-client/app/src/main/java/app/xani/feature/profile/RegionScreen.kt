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
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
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
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.sp
import app.xani.core.net.Xani
import app.xani.feature.auth.help.DialCountries
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch

/**
 * Settings → Region: picks the account's country from the same ISO2 list the
 * signup dial-code screen uses, with a flag and a search field since the full
 * list runs to ~250 rows (LazyColumn, not a layout-everything Column — see
 * [LanguageScreen] for the small-list version of this same picker shape).
 *
 * Saving writes through [app.xani.core.net.ProfileApi.update] (which keeps the
 * backend's fast-path `users.country` and the display `country_id` FK in sync
 * in one statement), then re-reads `/v1/auth/me` so [Xani.session]'s cached
 * [app.xani.core.net.AccountUser.country] — the value every other screen
 * already reads — updates immediately.
 */
@Composable
internal fun RegionScreen(copy: Copy, onBack: () -> Unit) {
    BackHandler(onBack = onBack)
    val scope = rememberCoroutineScope()
    val currentIso = Xani.session.lastKnownUser?.country?.iso2.orEmpty()
    var picked by remember { mutableStateOf(currentIso) }
    var query by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    val all = remember { DialCountries.all }
    val rows = remember(query) {
        val needle = query.trim()
        if (needle.isEmpty()) {
            all
        } else {
            all.filter {
                it.name.contains(needle, ignoreCase = true) || it.iso.contains(needle, ignoreCase = true)
            }
        }
    }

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
                copy.t(Copy.ProfileRegion),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 17f,
                modifier = Modifier.weight(1f),
            )
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(10)))
                    .pressable(
                        onClick = {
                            if (busy || picked == currentIso) return@pressable
                            scope.launch {
                                busy = true
                                error = ""
                                val save = Xani.profile.update(country = picked)
                                if (!save.ok) {
                                    busy = false
                                    error = save.message.ifBlank { copy.t(Copy.FeatureUnavailable) }
                                    return@launch
                                }
                                // Refresh the session's cached user so every other
                                // screen's reading of AccountUser.country updates too.
                                val me = Xani.auth.me()
                                if (me.ok) {
                                    me.data?.first?.let(Xani.session::updateUser)
                                }
                                busy = false
                                onBack()
                            }
                        },
                    )
                    .padding(horizontal = rdp(12), vertical = rdp(8)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(copy.t(Copy.CreateDone), Type.LabelBold, color = ProfileTokens.AccentDeep, fontSizeOverride = 15f)
            }
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

        if (error.isNotEmpty()) {
            XaniText(
                error,
                Type.Caption,
                color = Color(0xFFEF4444),
                align = TextAlign.Center,
                modifier = Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(8)),
            )
        }

        Box(
            Modifier
                .padding(horizontal = rdp(16), vertical = rdp(12))
                .fillMaxWidth()
                .clip(RoundedCornerShape(rdp(14)))
                .background(Color.White)
                .padding(horizontal = rdp(14), vertical = rdp(2)),
        ) {
            BasicTextField(
                value = query,
                onValueChange = { query = it },
                textStyle = TextStyle(color = ProfileTokens.Text, fontSize = 15.sp),
                singleLine = true,
                modifier = Modifier.fillMaxWidth().padding(vertical = rdp(12)),
                decorationBox = { inner ->
                    Box {
                        if (query.isEmpty()) {
                            XaniText(copy.t(Copy.ProfileRegionSearch), Type.Label, color = Color(0xFFAAAAAA), fontSizeOverride = 15f)
                        }
                        inner()
                    }
                },
            )
        }

        LazyColumn(
            Modifier
                .weight(1f)
                .padding(horizontal = rdp(16))
                .clip(RoundedCornerShape(rdp(16)))
                .background(Color.White),
            contentPadding = PaddingValues(bottom = LocalFeedBottomReserve.current),
        ) {
            items(rows, key = { it.iso }) { country ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .pressable(onClick = { picked = country.iso })
                        .padding(horizontal = rdp(18), vertical = rdp(14)),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    XaniText(country.flag, Type.Label, fontSizeOverride = 20f)
                    Spacer(Modifier.size(rdp(12)))
                    XaniText(
                        country.name,
                        Type.Label,
                        color = ProfileTokens.Text,
                        fontSizeOverride = 15f,
                        modifier = Modifier.weight(1f),
                    )
                    RegionRadio(on = country.iso == picked)
                }
                Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.RowLine))
            }
        }
    }
}

@Composable
private fun RegionRadio(on: Boolean) {
    Box(
        Modifier
            .size(rdp(22))
            .clip(CircleShape)
            .border(rdp(2), if (on) ProfileTokens.AccentDeep else Color(0xFFCCCCCC), CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        if (on) {
            Box(Modifier.size(rdp(12)).clip(CircleShape).background(ProfileTokens.AccentDeep))
        }
    }
}
