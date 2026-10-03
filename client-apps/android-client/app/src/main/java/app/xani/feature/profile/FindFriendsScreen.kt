package app.xani.feature.profile

import android.Manifest
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import app.xani.core.net.ContactSync
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * Find friends: consent only. Matching is not shown here — suggestions land
 * later elsewhere. The upload itself still happens in [ContactSync] after the
 * user opts in and grants contacts access.
 */
@Composable
internal fun FindFriendsScreen(copy: Copy, onBack: () -> Unit) {
    BackHandler(onBack = onBack)
    val context = LocalContext.current
    val state by ContactSync.state.collectAsState()

    var permission by remember { mutableStateOf(ContactSync.hasContactsPermission(context)) }
    val enabled = state?.enabled == true

    val launcher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted ->
        permission = granted
        if (granted) ContactSync.setEnabled(true) else ContactSync.setEnabled(false)
    }

    LaunchedEffect(Unit) { ContactSync.reportGallery() }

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
            XaniText(copy.t(Copy.FindFriendsTitle), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 17f)
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

        LazyColumn(
            Modifier.fillMaxSize(),
            contentPadding = PaddingValues(rdp(16)),
            verticalArrangement = Arrangement.spacedBy(rdp(12)),
        ) {
            item {
                FindFriendsToggle(
                    copy = copy,
                    enabled = enabled,
                    onToggle = { want ->
                        if (want) {
                            if (permission) ContactSync.setEnabled(true)
                            else launcher.launch(Manifest.permission.READ_CONTACTS)
                        } else {
                            ContactSync.setEnabled(false)
                        }
                    },
                )
            }

            if (enabled && !permission) {
                item {
                    FindFriendsNotice(
                        text = copy.t(Copy.FindFriendsPermission),
                        actionLabel = copy.t(Copy.FindFriendsOpenSettings),
                        onAction = {
                            runCatching {
                                context.startActivity(
                                    Intent(
                                        Settings.ACTION_APPLICATION_DETAILS_SETTINGS,
                                        Uri.fromParts("package", context.packageName, null),
                                    ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                                )
                            }
                        },
                    )
                }
            }

            if (enabled && permission) {
                item {
                    XaniText(
                        copy.t(Copy.FindFriendsSyncing),
                        Type.Caption,
                        color = ProfileTokens.Sub,
                        fontSizeOverride = 13f,
                        align = TextAlign.Start,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(rdp(14)))
                            .background(Color.White)
                            .padding(rdp(16)),
                    )
                }
            }
        }
    }
}

@Composable
private fun FindFriendsToggle(copy: Copy, enabled: Boolean, onToggle: (Boolean) -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(Color.White)
            .padding(rdp(16)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                XaniText(copy.t(Copy.FindFriendsEnable), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f)
                Spacer(Modifier.height(rdp(2)))
                XaniText(copy.t(Copy.FindFriendsSub), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
            }
            Spacer(Modifier.width(rdp(12)))
            PillSwitch(on = enabled, onToggle = onToggle)
        }
        Spacer(Modifier.height(rdp(12)))
        XaniText(copy.t(Copy.FindFriendsEnableHint), Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f)
        if (enabled) {
            Spacer(Modifier.height(rdp(6)))
            XaniText(copy.t(Copy.FindFriendsPrivacy), Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f)
        }
    }
}

@Composable
private fun PillSwitch(on: Boolean, onToggle: (Boolean) -> Unit) {
    val track = if (on) ProfileTokens.Accent else Color(0xFFD5D5D5)
    Box(
        Modifier
            .size(width = rdp(46), height = rdp(28))
            .clip(CircleShape)
            .background(track)
            .pressable(onClick = { onToggle(!on) })
            .padding(rdp(3)),
        contentAlignment = if (on) Alignment.CenterEnd else Alignment.CenterStart,
    ) {
        Box(Modifier.size(rdp(22)).clip(CircleShape).background(Color.White))
    }
}

@Composable
private fun FindFriendsNotice(text: String, actionLabel: String, onAction: () -> Unit) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16)))
            .background(ProfileTokens.AccentSoft)
            .padding(rdp(16)),
    ) {
        XaniText(text, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 13f)
        Spacer(Modifier.height(rdp(10)))
        Box(
            Modifier
                .clip(RoundedCornerShape(rdp(10)))
                .background(ProfileTokens.Accent)
                .pressable(onClick = onAction)
                .padding(horizontal = rdp(16), vertical = rdp(9)),
        ) {
            XaniText(actionLabel, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
        }
    }
}
