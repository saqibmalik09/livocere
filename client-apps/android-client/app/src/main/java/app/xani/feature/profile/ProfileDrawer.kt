package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import app.xani.core.net.AppGate
import app.xani.core.net.Xani
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/** Jewel chrome for this drawer only — matches [MeProfile], not the light settings pages. */
private object DrawerChrome {
    val Panel = MeProfile.Canvas
    val Card = MeProfile.Card
    val Ink = MeProfile.Ink
    val Mute = MeProfile.Mute
    val Dim = MeProfile.Dim
    val Gold = MeProfile.Gold
    val Line = MeProfile.Gold.copy(alpha = 0.22f)
    val Well = MeProfile.Gold.copy(alpha = 0.14f)
    val Press = MeProfile.Gold.copy(alpha = 0.12f)
    val LogoutWell = ProfileTokens.Danger.copy(alpha = 0.16f)
}

@Composable
internal fun ProfileDrawer(
    copy: Copy,
    snapshot: ProfileSnapshot,
    visible: Boolean,
    onClose: () -> Unit,
    onSettings: () -> Unit,
    onAction: (String) -> Unit,
    onCopied: () -> Unit = {},
) {
    // slide: 1 = parked off-screen right, 0 = open. Driven by [visible] so the
    // panel animates both in and out; the composable stays mounted until the
    // close animation has finished rather than vanishing on the first frame.
    val slide = remember { Animatable(if (visible) 0f else 1f) }
    // drag: how far the finger has pulled the open panel back to the right.
    val drag = remember { Animatable(0f) }
    val scope = rememberCoroutineScope()
    LaunchedEffect(visible) {
        if (visible) {
            drag.snapTo(0f)
            slide.animateTo(0f, tween(320, easing = FastOutSlowInEasing))
        } else {
            slide.animateTo(1f, tween(260, easing = FastOutSlowInEasing))
            drag.snapTo(0f)
        }
    }
    if (!visible && slide.value >= 0.999f) return
    if (visible) BackHandler(onBack = onClose)

    var panelWidth by remember { mutableFloatStateOf(0f) }
    // How much of the panel is showing, 0..1, counting both the slide and the
    // finger drag: the scrim fades with it so the two never disagree.
    val shown = ((1f - slide.value) * (1f - (if (panelWidth > 0f) drag.value / panelWidth else 0f))).coerceIn(0f, 1f)
    val brand = LocalBrand.current
    Box(Modifier.fillMaxSize()) {
        Box(
            Modifier
                .fillMaxSize()
                .background(ProfileTokens.Scrim.copy(alpha = 0.4f * shown))
                .pressable(onClick = onClose),
        )
        Column(
            Modifier
                .align(Alignment.CenterEnd)
                .fillMaxHeight()
                .fillMaxWidth(0.78f)
                .onSizeChanged { panelWidth = it.width.toFloat() }
                .graphicsLayer { translationX = size.width * slide.value + drag.value }
                .background(DrawerChrome.Panel)
                // Pull right to close: the panel follows the finger; past a
                // third of its width (or a quick flick) it goes, otherwise it
                // springs back. Rows underneath still take taps because a tap
                // never crosses the drag slop.
                .pointerInput(visible) {
                    if (!visible) return@pointerInput
                    val tracker = VelocityTracker()
                    detectHorizontalDragGestures(
                        onDragStart = { tracker.resetTracking() },
                        onHorizontalDrag = { change, delta ->
                            tracker.addPosition(change.uptimeMillis, change.position)
                            val next = (drag.value + delta).coerceAtLeast(0f)
                            if (next != drag.value) {
                                change.consume()
                                scope.launch { drag.snapTo(next) }
                            }
                        },
                        onDragEnd = {
                            val fling = tracker.calculateVelocity().x
                            val w = panelWidth.takeIf { it > 0f } ?: size.width.toFloat()
                            if (drag.value > w * 0.33f || fling > 1_200f) {
                                onClose()
                            } else {
                                scope.launch { drag.animateTo(0f, tween(220, easing = FastOutSlowInEasing)) }
                            }
                        },
                        onDragCancel = {
                            scope.launch { drag.animateTo(0f, tween(220, easing = FastOutSlowInEasing)) }
                        },
                    )
                }
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(horizontal = rdp(20), vertical = rdp(18)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier
                        .size(rdp(46))
                        .clip(CircleShape)
                        .background(DrawerChrome.Card)
                        .border(rdp(1), DrawerChrome.Gold.copy(alpha = 0.28f), CircleShape),
                    contentAlignment = Alignment.Center,
                ) { XaniMark(rdp(24)) }
                Spacer(Modifier.width(rdp(12)))
                Column(Modifier.weight(1f)) {
                    XaniText(snapshot.displayName, Type.LabelBold, color = DrawerChrome.Ink, fontSizeOverride = 15f)
                    XaniText("@${snapshot.username}", Type.Caption, color = DrawerChrome.Mute, fontSizeOverride = 12f)
                    CopyableUserId(
                        copy = copy,
                        userId = ProfileStore.currentUserId,
                        onCopied = onCopied,
                        modifier = Modifier.padding(top = rdp(6)),
                    )
                }
                Box(
                    Modifier
                        .size(rdp(36))
                        .pressable(onClick = onClose),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Close(DrawerChrome.Mute, rdp(20)) }
            }
            Box(Modifier.fillMaxWidth().height(rdp(1)).background(DrawerChrome.Line))

            Column(
                Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(bottom = rdp(32)),
            ) {
                SectionLabel(copy.t(Copy.ProfileDrawerAccount))
                DrawerRow(copy.t(Copy.ProfileBalance), "${snapshot.balanceCoins} " + copy.t(Copy.ProfileCoins), onClick = { onAction("balance") }) {
                    ProfileIco.Path("M12 8c-1.657 0-3 .895-3 2s1.343 2 3 2 3 .895 3 2-1.343 2-3 2m0-8c1.11 0 2.08.402 2.599 1M12 8V7m0 1v8m0 0v1m0-1c-1.11 0-2.08-.402-2.599-1M21 12a9 9 0 11-18 0 9 9 0 0118 0z", DrawerChrome.Gold)
                }
                DrawerRow(copy.t(Copy.BalanceRecharge), onClick = { onAction("recharge") }) {
                    ProfileIco.Path("M12 4v16m8-8H4", DrawerChrome.Gold)
                }
                // Coin sellers: one cheap read decides both rows — the public
                // list for everyone while the feature is on, the hub only for
                // accounts holding a seller role.
                var sellerMe by remember { androidx.compose.runtime.mutableStateOf<app.xani.core.net.SellerMeData?>(null) }
                LaunchedEffect(Unit) { sellerMe = Xani.sellers.me().value }
                if (sellerMe?.sellersEnabled == true) {
                    DrawerRow(copy.t(Copy.SellerDrawerList), onClick = { onAction("coin_sellers") }) {
                        ProfileIco.Path("M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z", DrawerChrome.Gold)
                    }
                }
                if (sellerMe?.isSeller == true) {
                    DrawerRow(copy.t(Copy.SellerDrawerHub), copy.t(Copy.SellerTabSend), onClick = { onAction("seller_hub") }) {
                        ProfileIco.Path("M17 9V7a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2m2 4h10a2 2 0 002-2v-6a2 2 0 00-2-2H9a2 2 0 00-2 2v6a2 2 0 002 2zm7-5a2 2 0 11-4 0 2 2 0 014 0z", DrawerChrome.Gold)
                    }
                }
                // Transfers (user → user) and Exchange (user ↔ system) are
                // separate console features; each row shows only for accounts
                // the console's rules actually allow.
                var transferOn by remember { androidx.compose.runtime.mutableStateOf(false) }
                var exchangeOn by remember { androidx.compose.runtime.mutableStateOf(false) }
                LaunchedEffect(Unit) {
                    Xani.transfers.me().value?.let { transferOn = it.enabled && it.canSend }
                    Xani.exchange.me().value?.let { exchangeOn = it.enabled && it.canUse }
                }
                if (transferOn) {
                    DrawerRow(copy.t(Copy.TransferDrawer), onClick = { onAction("transfer") }) {
                        // Two opposing arrows.
                        ProfileIco.Path("M7 16V4m0 0L3 8m4-4l4 4m6 0v12m0 0l4-4m-4 4l-4-4", DrawerChrome.Gold)
                    }
                }
                if (exchangeOn) {
                    DrawerRow(copy.t(Copy.ExchangeDrawer), onClick = { onAction("exchange") }) {
                        // Circular refresh arrows.
                        ProfileIco.Path("M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15", DrawerChrome.Gold)
                    }
                }
                DrawerRow(copy.t(Copy.ProfileDiamonds), snapshot.diamonds, onClick = { onAction("diamonds") }) {
                    ProfileIco.Diamond(DrawerChrome.Gold, rdp(18))
                }
                DrawerRow(copy.t(Copy.ProfileTxnHistory), onClick = { onAction("txn") }) {
                    ProfileIco.Receipt(DrawerChrome.Gold, rdp(18))
                }
                // Face verification for the account itself (not tied to any
                // role): one cheap status read labels the row. Shown while the
                // engine is on, or whenever the account already has a record,
                // so a verified host still sees their badge status if the
                // feature is later paused.
                var face by remember { androidx.compose.runtime.mutableStateOf<app.xani.core.net.FaceStatusData?>(null) }
                LaunchedEffect(Unit) { face = Xani.face.status().value }
                face?.let { f ->
                    if (f.enabled || f.status != "none") {
                        val (label, _) = faceStatusLabel(copy, f)
                        val ok = f.faceVerified || f.status == "verified"
                        DrawerRow(
                            copy.t(Copy.FaceTitle),
                            label,
                            iconBg = if (ok) ProfileTokens.Ok.copy(alpha = 0.12f) else DrawerChrome.Well,
                            onClick = { onAction("face") },
                        ) {
                            if (ok) ProfileIco.Verified(rdp(20))
                            else ProfileIco.Face(DrawerChrome.Ink)
                        }
                    }
                }
                // Paid chat & calls: one cached read; the row exists only while
                // the console has the feature on.
                var paidOn by remember { androidx.compose.runtime.mutableStateOf(app.xani.feature.paid.PaidContactGate.overview.value?.enabled == true) }
                LaunchedEffect(Unit) { paidOn = app.xani.feature.paid.PaidContactGate.enabled() == true }
                if (paidOn) {
                    DrawerRow(copy.t(Copy.PaidTitle), onClick = { onAction("paid_contact") }) {
                        // Speech bubble with a coin.
                        ProfileIco.Path("M8 10h.01M12 10h.01M16 10h.01M9 16H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-5l-5 4v-4z", DrawerChrome.Gold)
                    }
                }
                // Role commission: only accounts whose live roles match a
                // console program. Empty programs hide the row.
                var commissionOn by remember {
                    androidx.compose.runtime.mutableStateOf(
                        app.xani.feature.commission.CommissionGate.overview.value?.programs?.isNotEmpty() == true,
                    )
                }
                LaunchedEffect(Unit) {
                    commissionOn = app.xani.feature.commission.CommissionGate.visible()
                }
                if (commissionOn) {
                    DrawerRow(copy.t(Copy.CommissionTitle), onClick = { onAction("commission") }) {
                        ProfileIco.Path(
                            "M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z",
                            DrawerChrome.Gold,
                        )
                    }
                }
                var salaryOn by remember {
                    androidx.compose.runtime.mutableStateOf(
                        app.xani.feature.salary.SalaryGate.overview.value?.programs?.isNotEmpty() == true,
                    )
                }
                LaunchedEffect(Unit) {
                    salaryOn = app.xani.feature.salary.SalaryGate.visible()
                }
                if (salaryOn) {
                    DrawerRow(copy.t(Copy.SalaryTitle), onClick = { onAction("salary") }) {
                        ProfileIco.Path(
                            "M12 8c-1.657 0-3 .895-3 2s1.343 2 3 2 3 .895 3 2-1.343 2-3 2m0-8c1.11 0 2.08.402 2.599 1M12 8V7m0 1v8m0 0v1m0-1c-1.11 0-2.08-.402-2.599-1M21 12a9 9 0 11-18 0 9 9 0 0118 0z",
                            DrawerChrome.Gold,
                        )
                    }
                }
                // PK winning ranking: shown to every account. The screen
                // itself soft-degrades when the server turned the ladder off
                // or when the account has no wins yet, so no gate is needed
                // in the drawer — the row stays reachable.
                DrawerRow(copy.t(Copy.PkRankTitle), onClick = { onAction("pk_rank") }) {
                    // Crossed-swords / shield glyph for a PK ladder.
                    ProfileIco.Path(
                        "M14.5 17.5L3 6V3h3l11.5 11.5M13 19l6-6m-2-5l4 4M9 3l5 5m-5-2l3 3",
                        DrawerChrome.Gold,
                    )
                }
                // Wallet / Coins, Gifting record, My roles, My Live and My Rewards
                // sit on the profile itself now (the shortcut boxes under the
                // store row), so they are not repeated here.
                // The in-app moderation screen, only for accounts whose role (or
                // direct grant) carries it. The server enforces regardless.
                // Accounts (capture, mic, warnings, block) and Live (pin a
                // broadcast to the top, end anyone's broadcast with a reason)
                // are the two lanes of the one screen; any of those powers
                // opens it and the screen shows only what is granted.
                if (Xani.session.can(app.xani.core.net.Perm.ModerateUsers) ||
                    Xani.session.can(app.xani.core.net.Perm.ManageCapture) ||
                    Xani.session.can(app.xani.core.net.Perm.PinLive) ||
                    Xani.session.can(app.xani.core.net.Perm.EndAnyLive)
                ) {
                    DrawerRow(copy.t(Copy.ModTitle), onClick = { onAction("moderation") }) {
                        // Shield with a check: moderation.
                        ProfileIco.Path("M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z", DrawerChrome.Gold)
                    }
                }

                Box(Modifier.fillMaxWidth().padding(top = rdp(4)).height(rdp(1)).background(DrawerChrome.Line))
                SectionLabel(copy.t(Copy.ProfileDrawerSettings))
                DrawerRow(copy.t(Copy.ProfileSettings), onClick = onSettings) {
                    ProfileIco.Gear(DrawerChrome.Gold, rdp(18))
                }

                Box(Modifier.fillMaxWidth().padding(top = rdp(4)).height(rdp(1)).background(DrawerChrome.Line))
                SectionLabel(copy.t(Copy.ProfileDrawerSupport))
                DrawerRow(copy.t(Copy.ProfileHelpCentre), onClick = { onAction("help") }) {
                    ProfileIco.Path("M8.228 9c.549-1.165 2.03-2 3.772-2 2.21 0 4 1.343 4 3 0 1.4-1.278 2.575-3.006 2.907-.542.104-.994.54-.994 1.093m0 3h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z", DrawerChrome.Gold)
                }
                DrawerRow(copy.t(Copy.ProfileReportProblem), onClick = { onAction("report") }) {
                    ProfileIco.Path("M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z", DrawerChrome.Gold)
                }

                Box(Modifier.fillMaxWidth().padding(top = rdp(4)).height(rdp(1)).background(DrawerChrome.Line))
                SectionLabel(copy.t(Copy.ProfileDrawerLegal))
                DrawerRow(copy.t(Copy.ProfileTerms), onClick = { onAction("terms") }) {
                    ProfileIco.Path("M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z", DrawerChrome.Gold)
                }

                Box(
                    Modifier
                        .padding(horizontal = rdp(20))
                        .padding(top = rdp(20))
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(14)))
                        .background(DrawerChrome.LogoutWell)
                        .border(rdp(1), ProfileTokens.Danger.copy(alpha = 0.35f), RoundedCornerShape(rdp(14)))
                        .pressable(onClick = { onAction("logout") })
                        .padding(vertical = rdp(14)),
                    contentAlignment = Alignment.Center,
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        ProfileIco.Logout(ProfileTokens.Danger, rdp(18))
                        Spacer(Modifier.width(rdp(10)))
                        XaniText(copy.t(Copy.ProfileLogOut), Type.LabelBold, color = ProfileTokens.Danger, fontSizeOverride = 15f)
                    }
                }
            }

            Box(Modifier.fillMaxWidth().height(rdp(1)).background(DrawerChrome.Line))
            XaniText(
                copy.t(Copy.ProfileVersion, "app" to brand.name, "version" to AppGate.version),
                Type.Micro,
                color = DrawerChrome.Dim,
                fontSizeOverride = 11f,
                modifier = Modifier.padding(horizontal = rdp(20), vertical = rdp(12)),
            )
        }
    }
}

@Composable
private fun SectionLabel(text: String) {
    XaniText(
        text.uppercase(),
        Type.Micro,
        color = DrawerChrome.Gold.copy(alpha = 0.72f),
        fontSizeOverride = 11f,
        modifier = Modifier.padding(start = rdp(20), end = rdp(20), top = rdp(20), bottom = rdp(6)),
    )
}

@Composable
private fun DrawerRow(
    label: String,
    sub: String? = null,
    iconBg: Color = DrawerChrome.Well,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.97f else 1f,
        animationSpec = spring(dampingRatio = 0.78f, stiffness = 2800f),
        label = "drawerRowPress",
    )
    Row(
        Modifier
            .fillMaxWidth()
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .background(if (pressed) DrawerChrome.Press else Color.Transparent)
            .clickable(
                interactionSource = interaction,
                indication = null,
                onClick = onClick,
            )
            .padding(horizontal = rdp(20), vertical = rdp(13)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(38))
                .clip(RoundedCornerShape(rdp(12)))
                .background(iconBg)
                .border(rdp(1), DrawerChrome.Gold.copy(alpha = 0.22f), RoundedCornerShape(rdp(12))),
            contentAlignment = Alignment.Center,
        ) { icon() }
        Spacer(Modifier.width(rdp(14)))
        Column(Modifier.weight(1f)) {
            XaniText(label, Type.LabelBold, color = DrawerChrome.Ink, fontSizeOverride = 14f)
            if (!sub.isNullOrBlank()) {
                XaniText(sub, Type.Caption, color = DrawerChrome.Mute, fontSizeOverride = 12f)
            }
        }
        ProfileIco.Chevron(DrawerChrome.Gold.copy(alpha = 0.4f), rdp(15))
    }
}
