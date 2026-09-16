package app.xani.feature.main

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import app.xani.core.device.rememberDeviceClass
import app.xani.core.isolate.FeatureGate
import app.xani.feature.create.CreateScreen
import app.xani.feature.games.GamesScreen
import app.xani.feature.home.HomeScreen
import app.xani.feature.inbox.InboxScreen
import app.xani.feature.profile.ProfileScreen
import app.xani.i18n.rememberCopy
import app.xani.ui.theme.Colors
import app.xani.ui.theme.Dark
import app.xani.ui.theme.MatchWindowTo
import app.xani.ui.theme.SystemBarIcons

/**
 * Five-tab shell. Home stays composed when the user leaves it on mid/high devices
 * so returning to the feed is a layer change, not a remount. Games, Create and
 * Inbox are reserved slots: a failure there cannot dispose Home.
 */
@Composable
fun MainShell() {
    val device = rememberDeviceClass()
    val copy = rememberCopy()
    var tab by rememberSaveable { mutableStateOf(MainTab.Home) }
    var inboxImmersive by rememberSaveable { mutableStateOf(false) }
    var inboxUnread by rememberSaveable { mutableStateOf(0) }
    val reserve = feedBottomReserve()

    val chromeLight = if (tab.cinematic) false else !Colors.isDark
    SystemBarIcons(lightBackground = chromeLight)
    MatchWindowTo(if (chromeLight) Colors.Background else Dark.Background)

    BackHandler(enabled = tab != MainTab.Home && !inboxImmersive) {
        tab = MainTab.Home
    }

    val pinHome = device.pinHomeOffTab || tab == MainTab.Home
    val hideBar = tab == MainTab.Inbox && inboxImmersive

    CompositionLocalProvider(LocalFeedBottomReserve provides reserve) {
        Box(Modifier.fillMaxSize()) {
            if (pinHome) {
                FeatureGate(name = "home") {
                    HomeScreen(active = tab == MainTab.Home, device = device, copy = copy)
                }
            }

            if (tab != MainTab.Home) {
                FeatureGate(name = tab.name.lowercase(), light = chromeLight) {
                    when (tab) {
                        MainTab.Games -> GamesScreen(copy)
                        MainTab.Create -> CreateScreen(copy)
                        MainTab.Inbox -> InboxScreen(
                            copy = copy,
                            device = device,
                            onImmersive = { inboxImmersive = it },
                            onUnread = { inboxUnread = it },
                        )
                        MainTab.Profile -> ProfileScreen(copy = copy, device = device)
                        MainTab.Home -> Unit
                    }
                }
            }

            if (!hideBar) {
                MainBottomBar(
                    tab = tab,
                    onTab = {
                        inboxImmersive = false
                        tab = it
                    },
                    copy = copy,
                    inboxUnread = inboxUnread,
                    modifier = Modifier.align(Alignment.BottomCenter),
                )
            }
        }
    }
}
