package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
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
import app.xani.core.net.FaceStatusData
import app.xani.core.net.Perm
import app.xani.core.net.SellerMeData
import app.xani.core.net.Xani
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.feature.paid.PaidContactGate
import app.xani.i18n.AppLang
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

@Composable
internal fun ProfileSettingsScreen(
    copy: Copy,
    onBack: () -> Unit,
    onAction: (String) -> Unit,
    passwordLoginActive: Boolean = false,
) {
    BackHandler(onBack = onBack)
    val passwordLabel = if (passwordLoginActive) {
        copy.t(Copy.ProfileChangePassword)
    } else {
        copy.t(Copy.ProfileActivatePassword)
    }
    // The gear opens this screen, so the wallet / seller rows the right-hand
    // drawer offers live here too — behind the same console gates, one cheap
    // read each. A row the account is not entitled to is never built. The
    // server enforces all of these regardless of what the app draws.
    var sellerMe by remember { mutableStateOf<SellerMeData?>(null) }
    var transferOn by remember { mutableStateOf(false) }
    var exchangeOn by remember { mutableStateOf(false) }
    var paidOn by remember { mutableStateOf(PaidContactGate.overview.value?.enabled == true) }
    var commissionOn by remember {
        mutableStateOf(
            app.xani.feature.commission.CommissionGate.overview.value?.programs?.isNotEmpty() == true,
        )
    }
    var salaryOn by remember {
        mutableStateOf(
            app.xani.feature.salary.SalaryGate.overview.value?.programs?.isNotEmpty() == true,
        )
    }
    // Face verification lives on this gear screen (there is no hamburger).
    // Show while the engine is on, or whenever the account already has a
    // record, so a verified host still sees their status if the feature
    // is later paused.
    var face by remember { mutableStateOf<FaceStatusData?>(null) }
    LaunchedEffect(Unit) { sellerMe = Xani.sellers.me().value }
    LaunchedEffect(Unit) {
        Xani.transfers.me().value?.let { transferOn = it.enabled && it.canSend }
        Xani.exchange.me().value?.let { exchangeOn = it.enabled && it.canUse }
    }
    LaunchedEffect(Unit) { paidOn = PaidContactGate.enabled() == true }
    LaunchedEffect(Unit) {
        commissionOn = app.xani.feature.commission.CommissionGate.visible()
    }
    LaunchedEffect(Unit) {
        salaryOn = app.xani.feature.salary.SalaryGate.visible()
    }
    LaunchedEffect(Unit) { face = Xani.face.status().value }
    // Accounts (capture, mic, warnings, block) and Live (pin, end any) are the
    // two lanes of the one moderation screen; any of those powers opens it.
    val canModerate = Xani.session.can(Perm.ModerateUsers) ||
        Xani.session.can(Perm.ManageCapture) ||
        Xani.session.can(Perm.PinLive) ||
        Xani.session.can(Perm.EndAnyLive)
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
            XaniText(copy.t(Copy.ProfileSettings), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 17f)
        }
        Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Hairline))

        Column(
            Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState())
                .padding(bottom = rdp(40) + LocalFeedBottomReserve.current),
        ) {
            SettingsGroup(
                title = copy.t(Copy.ProfileWallet),
                items = buildList {
                    add(copy.t(Copy.ProfileBalance) to "balance")
                    add(copy.t(Copy.BalanceRecharge) to "recharge")
                    add(copy.t(Copy.TxnTitle) to "txn")
                    add(copy.t(Copy.WithdrawTitle) to "withdraw")
                    if (sellerMe?.sellersEnabled == true) add(copy.t(Copy.SellerDrawerList) to "coin_sellers")
                    if (sellerMe?.isSeller == true) add(copy.t(Copy.SellerDrawerHub) to "seller_hub")
                    if (transferOn) add(copy.t(Copy.TransferDrawer) to "transfer")
                    if (exchangeOn) add(copy.t(Copy.ExchangeDrawer) to "exchange")
                    if (commissionOn) add(copy.t(Copy.CommissionTitle) to "commission")
                    if (salaryOn) add(copy.t(Copy.SalaryTitle) to "salary")
                    if (paidOn) add(copy.t(Copy.PaidTitle) to "paid_contact")
                },
                onAction = onAction,
            )
            if (canModerate) {
                SettingsGroup(
                    title = copy.t(Copy.ModTitle),
                    items = listOf(copy.t(Copy.ModTitle) to "moderation"),
                    onAction = onAction,
                )
            }
            SettingsGroup(
                title = copy.t(Copy.ProfileDrawerAccount),
                items = buildList {
                    add(copy.t(Copy.ProfileSwitchAccounts) to "switch")
                    add(copy.t(Copy.ProfileShare) to "share")
                    add(passwordLabel to "password")
                    val f = face
                    if (f != null && (f.enabled || f.status != "none")) {
                        add(copy.t(Copy.FaceTitle) to "face")
                    }
                },
                onAction = onAction,
                subtitleFor = { key ->
                    val f = face
                    if (f == null || key != "face") null else faceStatusLabel(copy, f).first
                },
            )
            SettingsGroup(
                title = copy.t(Copy.ProfileDrawerCreator),
                items = listOf(
                    copy.t(Copy.GiftRecordTitle) to "gifting",
                    copy.t(Copy.MyLiveTitle) to "live",
                    copy.t(Copy.ProfileIncome) to "rewards",
                    copy.t(Copy.RolesTitle) to "roles",
                ),
                onAction = onAction,
            )
            // Transaction history and Withdraw moved up into the wallet group at
            // the top of this screen; they are not repeated here.
            SettingsGroup(
                title = copy.t(Copy.ProfilePrivacySafety),
                items = listOf(
                    copy.t(Copy.ProfilePrivacy) to "privacy",
                    copy.t(Copy.ProfileDms) to "dms",
                    copy.t(Copy.ProfileBlocked) to "blocked",
                    copy.t(Copy.ProfileSafeMode) to "safe",
                ),
                onAction = onAction,
            )
            SettingsGroup(
                title = copy.t(Copy.ProfileContentDisplay),
                items = listOf(
                    copy.t(Copy.ProfileDisplay) to "display",
                    copy.t(Copy.ProfileLanguage) to "language",
                    copy.t(Copy.ProfileTranslation) to "translation",
                ),
                onAction = onAction,
            )
            SettingsGroup(
                title = copy.t(Copy.ProfileNotifications),
                items = listOf(copy.t(Copy.ProfileNotifications) to "notifications"),
                onAction = onAction,
            )
            SettingsGroup(
                title = copy.t(Copy.ProfileSupportLegal),
                items = listOf(
                    copy.t(Copy.ProfileHelpCentre) to "help",
                    copy.t(Copy.ProfileReportProblem) to "report",
                    copy.t(Copy.ProfileTerms) to "terms",
                    copy.t(Copy.ProfileLocationContacts) to "location",
                ),
                onAction = onAction,
            )
            SettingsGroup(
                title = copy.t(Copy.DeleteAccountTitle),
                items = listOf(copy.t(Copy.DeleteAccountTitle) to "delete_account"),
                onAction = onAction,
            )

            // Log out — Figma drawer also exposes this; settings is the other entry.
            Box(
                Modifier
                    .padding(horizontal = rdp(16))
                    .padding(top = rdp(28))
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(ProfileTokens.DangerSoft)
                    .pressable(onClick = { onAction("logout") })
                    .padding(vertical = rdp(14)),
                contentAlignment = Alignment.Center,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    ProfileIco.Logout(ProfileTokens.Danger, rdp(18))
                    Spacer(Modifier.size(rdp(10)))
                    XaniText(
                        copy.t(Copy.ProfileLogOut),
                        Type.LabelBold,
                        color = ProfileTokens.Danger,
                        fontSizeOverride = 15f,
                    )
                }
            }
        }
    }
}

@Composable
private fun SettingsGroup(
    title: String,
    items: List<Pair<String, String>>,
    onAction: (String) -> Unit,
    subtitleFor: ((String) -> String?)? = null,
) {
    XaniText(
        title.uppercase(),
        Type.Micro,
        color = Color(0xFFAAAAAA),
        fontSizeOverride = 12f,
        modifier = Modifier.padding(start = rdp(20), end = rdp(20), top = rdp(24), bottom = rdp(8)),
    )
    Column(
        Modifier
            .padding(horizontal = rdp(16))
            .clip(RoundedCornerShape(rdp(16)))
            .background(Color.White),
    ) {
        val lang by AppLang.current.collectAsState()
        items.forEachIndexed { i, (label, key) ->
            Row(
                Modifier
                    .fillMaxWidth()
                    .pressable(onClick = { onAction(key) })
                    .padding(horizontal = rdp(18), vertical = rdp(15)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(Modifier.weight(1f)) {
                    XaniText(label, Type.Label, color = ProfileTokens.Text, fontSizeOverride = 15f)
                    val sub = subtitleFor?.invoke(key)
                    if (!sub.isNullOrBlank()) {
                        XaniText(
                            sub,
                            Type.Caption,
                            color = Color(0xFFAAAAAA),
                            fontSizeOverride = 12f,
                            modifier = Modifier.padding(top = rdp(2)),
                        )
                    }
                }
                if (key == "language") {
                    XaniText(
                        AppLang.label(lang),
                        Type.Caption,
                        color = Color(0xFFAAAAAA),
                        fontSizeOverride = 13f,
                        modifier = Modifier.padding(end = rdp(8)),
                    )
                }
                ProfileIco.Chevron(Color(0xFFCCCCCC), rdp(16))
            }
            if (i < items.lastIndex) {
                Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.RowLine))
            }
        }
    }
}
