package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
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
                .background(Color.White)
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
                        .background(ProfileTokens.AccentWash),
                    contentAlignment = Alignment.Center,
                ) { XaniMark(rdp(24)) }
                Spacer(Modifier.width(rdp(12)))
                Column(Modifier.weight(1f)) {
                    XaniText(snapshot.displayName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f)
                    XaniText("@${snapshot.username}", Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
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
                ) { ProfileIco.Close(Color(0xFF999999), rdp(20)) }
            }
            Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

            Column(
                Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState())
                    .padding(bottom = rdp(32)),
            ) {
                SectionLabel(copy.t(Copy.ProfileDrawerAccount))
                DrawerRow(copy.t(Copy.ProfileBalance), "${snapshot.balanceCoins} " + copy.t(Copy.ProfileCoins), onClick = { onAction("balance") }) {
                    ProfileIco.Path("M12 8c-1.657 0-3 .895-3 2s1.343 2 3 2 3 .895 3 2-1.343 2-3 2m0-8c1.11 0 2.08.402 2.599 1M12 8V7m0 1v8m0 0v1m0-1c-1.11 0-2.08-.402-2.599-1M21 12a9 9 0 11-18 0 9 9 0 0118 0z", Color(0xFF555555))
                }
                DrawerRow(copy.t(Copy.BalanceRecharge), onClick = { onAction("recharge") }) {
                    ProfileIco.Path("M12 4v16m8-8H4", Color(0xFF555555))
                }
                // Coin sellers: one cheap read decides both rows — the public
                // list for everyone while the feature is on, the hub only for
                // accounts holding a seller role.
                var sellerMe by remember { androidx.compose.runtime.mutableStateOf<app.xani.core.net.SellerMeData?>(null) }
                LaunchedEffect(Unit) { sellerMe = Xani.sellers.me().value }
                if (sellerMe?.sellersEnabled == true) {
                    DrawerRow(copy.t(Copy.SellerDrawerList), onClick = { onAction("coin_sellers") }) {
                        ProfileIco.Path("M16 11V7a4 4 0 00-8 0v4M5 9h14l1 12H4L5 9z", Color(0xFF555555))
                    }
                }
                if (sellerMe?.isSeller == true) {
                    DrawerRow(copy.t(Copy.SellerDrawerHub), copy.t(Copy.SellerTabSend), iconTint = ProfileTokens.Accent, iconBg = ProfileTokens.AccentSoft, onClick = { onAction("seller_hub") }) {
                        ProfileIco.Path("M17 9V7a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2m2 4h10a2 2 0 002-2v-6a2 2 0 00-2-2H9a2 2 0 00-2 2v6a2 2 0 002 2zm7-5a2 2 0 11-4 0 2 2 0 014 0z", ProfileTokens.Accent)
                    }
                }
                // Transfers and Exchange: separate features, each behind its
                // own server gate; one cheap read per row decides visibility.
                var transferOn by remember { androidx.compose.runtime.mutableStateOf(false) }
                var exchangeOn by remember { androidx.compose.runtime.mutableStateOf(false) }
                LaunchedEffect(Unit) {
                    Xani.transfers.me().value?.let { transferOn = it.enabled && it.canSend }
                    Xani.exchange.me().value?.let { exchangeOn = it.enabled && it.canUse }
                }
                if (transferOn) {
                    DrawerRow(copy.t(Copy.TransferDrawer), onClick = { onAction("transfer") }) {
                        // Two opposing arrows: send/receive.
                        ProfileIco.Path("M7 16l-4-4m0 0l4-4m-4 4h18M17 8l4 4m0 0l-4 4", Color(0xFF555555))
                    }
                }
                if (exchangeOn) {
                    DrawerRow(copy.t(Copy.ExchangeDrawer), onClick = { onAction("exchange") }) {
                        // Circular arrows: conversion.
                        ProfileIco.Path("M4 4v5h5M20 20v-5h-5M5.07 9A8 8 0 0119.07 12M18.93 15A8 8 0 014.93 12", Color(0xFF555555))
                    }
                }
                DrawerRow(copy.t(Copy.ProfileDiamonds), snapshot.diamonds, onClick = { onAction("diamonds") }) {
                    ProfileIco.Diamond(Color(0xFF555555), rdp(18))
                }
                DrawerRow(copy.t(Copy.ProfileTxnHistory), onClick = { onAction("txn") }) {
                    ProfileIco.Receipt(Color(0xFF555555), rdp(18))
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
                        val (label, tint) = faceStatusLabel(copy, f)
                        val ok = f.faceVerified || f.status == "verified"
                        DrawerRow(
                            copy.t(Copy.FaceTitle),
                            label,
                            iconTint = if (ok) ProfileTokens.Ok else Color(0xFF555555),
                            iconBg = if (ok) ProfileTokens.Ok.copy(alpha = 0.12f) else Color(0xFFF5F5F5),
                            subTint = tint,
                            onClick = { onAction("face") },
                        ) {
                            if (ok) ProfileIco.Verified(rdp(20))
                            else ProfileIco.Face(Color(0xFF555555))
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
                        ProfileIco.Path("M8 10h.01M12 10h.01M16 10h.01M9 16H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-5l-5 4v-4z", Color(0xFF555555))
                    }
                }
                // Role commission: only accounts whose live roles match a
                // console program. Empty programs hide the row.
                var commissionOn by remember { androidx.compose.runtime.mutableStateOf(app.xani.feature.commission.CommissionGate.overview.value?.programs?.isNotEmpty() == true) }
                LaunchedEffect(Unit) { commissionOn = app.xani.feature.commission.CommissionGate.visible() }
                if (commissionOn) {
                    DrawerRow(copy.t(Copy.CommissionTitle), onClick = { onAction("commission") }) {
                        ProfileIco.Path("M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z", Color(0xFF555555))
                    }
                }
                // Management: anyone holding a non-user role. Session already
                // carries those seats; probe only catches a grant this login
                // has not yet resynced.
                var teamOn by remember {
                    androidx.compose.runtime.mutableStateOf(Xani.session.currentAccess.hasTeamRole)
                }
                LaunchedEffect(Unit) { if (app.xani.feature.team.TeamGate.visible()) teamOn = true }
                if (teamOn) {
                    DrawerRow(copy.t(Copy.TeamTitle), onClick = { onAction("team") }) {
                        ProfileIco.Path("M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0zm6 3a2 2 0 11-4 0 2 2 0 014 0zM7 10a2 2 0 11-4 0 2 2 0 014 0z", Color(0xFF555555))
                    }
                }
                // Wallet / Coins, Gifting record, My roles, My Live and My Rewards
                // sit on the profile itself now (the shortcut boxes under the
                // store row), so they are not repeated here.
                // The in-app moderation screen, only for accounts whose role (or
                // direct grant) carries it. The server enforces regardless.
                if (Xani.session.can("mod.app_users") || Xani.session.can("screen.capture.manage")) {
                    DrawerRow(copy.t(Copy.ModTitle), onClick = { onAction("moderation") }) {
                        // Shield with a check: moderation.
                        ProfileIco.Shield(Color(0xFF555555))
                    }
                }

                Box(Modifier.fillMaxWidth().padding(top = rdp(4)).height(rdp(1)).background(ProfileTokens.RowLine))
                SectionLabel(copy.t(Copy.ProfileDrawerSettings))
                DrawerRow(copy.t(Copy.ProfileSettings), onClick = onSettings) {
                    ProfileIco.Path(
                        "M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065zM15 12a3 3 0 11-6 0 3 3 0 016 0z",
                        Color(0xFF555555),
                    )
                }

                Box(Modifier.fillMaxWidth().padding(top = rdp(4)).height(rdp(1)).background(ProfileTokens.RowLine))
                SectionLabel(copy.t(Copy.ProfileDrawerSupport))
                DrawerRow(copy.t(Copy.ProfileHelpCentre), onClick = { onAction("help") }) {
                    ProfileIco.Help(Color(0xFF555555))
                }
                DrawerRow(copy.t(Copy.ProfileReportProblem), onClick = { onAction("report") }) {
                    ProfileIco.Path("M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z", Color(0xFF555555))
                }

                Box(Modifier.fillMaxWidth().padding(top = rdp(4)).height(rdp(1)).background(ProfileTokens.RowLine))
                SectionLabel(copy.t(Copy.ProfileDrawerLegal))
                DrawerRow(copy.t(Copy.ProfileTerms), onClick = { onAction("terms") }) {
                    ProfileIco.Path("M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z", Color(0xFF555555))
                }

                Box(
                    Modifier
                        .padding(horizontal = rdp(20))
                        .padding(top = rdp(20))
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(14)))
                        .background(ProfileTokens.DangerSoft)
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

            Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))
            XaniText(
                copy.t(Copy.ProfileVersion, "app" to brand.name, "version" to AppGate.version),
                Type.Micro,
                color = Color(0xFFCCCCCC),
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
        color = Color(0xFFAAAAAA),
        fontSizeOverride = 11f,
        modifier = Modifier.padding(start = rdp(20), end = rdp(20), top = rdp(18), bottom = rdp(6)),
    )
}

@Composable
private fun DrawerRow(
    label: String,
    sub: String? = null,
    iconTint: Color = Color(0xFF555555),
    iconBg: Color = Color(0xFFF5F5F5),
    subTint: Color = ProfileTokens.Sub,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(20), vertical = rdp(13)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(38))
                .clip(RoundedCornerShape(rdp(12)))
                .background(iconBg),
            contentAlignment = Alignment.Center,
        ) { icon() }
        Spacer(Modifier.width(rdp(14)))
        Column(Modifier.weight(1f)) {
            XaniText(label, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
            if (!sub.isNullOrBlank()) {
                XaniText(sub, Type.Caption, color = subTint, fontSizeOverride = 12f)
            }
        }
        ProfileIco.Chevron(Color(0xFFCCCCCC), rdp(15))
    }
}
