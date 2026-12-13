package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.device.DeviceClass
import app.xani.core.media.RemoteImage
import app.xani.core.net.AuthState
import app.xani.core.net.PostData
import app.xani.core.net.Xani
import app.xani.feature.home.PostViewer
import app.xani.feature.inbox.InboxController
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.async

/**
 * Own profile: jewel header, Mall/My Props banners plus SVIP/My Live/My roles/
 * My income as the same banner tiles. The posts / only-me / fav / liked grid
 * stays off this screen. Snapshot comes from
 * [ProfileStore]; overlays never remount the home column.
 */
@Composable
fun ProfileScreen(
    copy: Copy,
    device: DeviceClass,
    onImmersive: (Boolean) -> Unit = {},
    onLightChrome: (Boolean) -> Unit = {},
    active: Boolean = true,
) {
    // One cache the whole app reads: edits made here, on another screen, or on
    // another device all arrive through this flow.
    val snapshot by ProfileStore.state.collectAsState()
    val bottom = LocalFeedBottomReserve.current
    val handle = "@${snapshot.username}"

    val authState by Xani.session.state.collectAsState()
    // Keyed on the account, not the session: a silent token renew must not re-read
    // the profile or drop the live stream.
    val signedIn = authState as? AuthState.SignedIn
    LaunchedEffect(signedIn?.user?.id ?: 0L) {
        val user = signedIn?.user
        if (user == null) {
            if (authState is AuthState.SignedOut) {
                ProfileStore.signedOut()
                MyPosts.signedOut()
                ReactedPosts.signedOut()
                AvatarStore.signedOut()
                InboxController.shared.signedOut()
            }
            return@LaunchedEffect
        }
        MyPosts.bind(user.id)
        ProfileStore.signedIn(
            id = user.id,
            fullName = user.fullName,
            username = user.username,
            email = user.email,
            bio = user.bio,
        )
        // Live profile and balance updates, held only while this screen is on screen.
        ProfileStore.observeLive()
        // The frame and badge this account wears, so the header survives a restart.
        // Catalog is only needed to tell an Entry-category item from a frame; the
        // mall leaves it cached, and a cold start reads it once here.
        val catalogJob = async {
            val cached = StoreListingCache.catalog
            if (cached.items.isNotEmpty() || cached.categories.isNotEmpty()) cached
            else Xani.frames.catalog().value?.also { StoreListingCache.catalog = it } ?: cached
        }
        val owned = async { Xani.frames.mine().value }.await() ?: return@LaunchedEffect
        teachWornCosmetics(user.id, owned, catalogJob.await())
    }

    var statusSheet by rememberSaveable { mutableStateOf(false) }
    /** Camera-or-gallery for the profile picture. */
    var photoSheet by rememberSaveable { mutableStateOf(false) }
    /** Held the picture: showing it large. */
    var pictureOpen by rememberSaveable { mutableStateOf(false) }

    var drawer by rememberSaveable { mutableStateOf(false) }
    var accountSheet by rememberSaveable { mutableStateOf(false) }
    var route by rememberSaveable { mutableStateOf(ProfileRoute.Home) }
    /** Face screen opened from Me list → Home; from gear Settings → Settings. */
    var faceBackHome by rememberSaveable { mutableStateOf(true) }
    /** Re-read face status on the Me "Face verified" row after leaving that screen. */
    var faceEpoch by rememberSaveable { mutableStateOf(0) }
    /** Seller action started from My Balance's coin-seller list. */
    var walletSeller by remember { mutableStateOf<SellerEntry?>(null) }
    /** Transfer / Exchange / sellers opened from My Balance → back goes to Balance. */
    var fromWallet by rememberSaveable { mutableStateOf(false) }
    /** Transfer opened from Withdraw Diamonds → back goes to Withdraw. */
    var fromWithdraw by rememberSaveable { mutableStateOf(false) }
    /** Transfer opened from Withdraw via Seller → back goes to that list. */
    var fromSellerPayroll by rememberSaveable { mutableStateOf(false) }
    var statsKind by rememberSaveable { mutableStateOf(ProfileStatsKind.Following) }
    var helpTicketId by rememberSaveable { mutableStateOf(0L) }
    var roleRequestId by rememberSaveable { mutableStateOf(0L) }
    var toast by remember { mutableStateOf("") }
    val switchError by Xani.session.switchError.collectAsState()
    val supportTicket by app.xani.feature.support.SupportRouter.pending.collectAsState()
    LaunchedEffect(supportTicket) {
        val id = app.xani.feature.support.SupportRouter.consume() ?: return@LaunchedEffect
        if (id <= 0L) return@LaunchedEffect
        drawer = false
        accountSheet = false
        helpTicketId = id
        route = ProfileRoute.Help
    }
    // Role request / decision notices: open the roles screen (on that request
    // when there is one). While the screen is already up it consumes the
    // router itself, so only act when it is not.
    val roleRoute by app.xani.feature.roles.RolesRouter.pending.collectAsState()
    LaunchedEffect(roleRoute) {
        if (roleRoute == null || route == ProfileRoute.Roles) return@LaunchedEffect
        val id = app.xani.feature.roles.RolesRouter.consume() ?: return@LaunchedEffect
        drawer = false
        accountSheet = false
        roleRequestId = id
        route = ProfileRoute.Roles
    }
    LaunchedEffect(switchError) {
        if (switchError.isNotEmpty()) {
            toast = switchError
            Xani.session.clearSwitchError()
        }
    }
    // The store boxes under Edit / Share: painted from the disk cache at once,
    // revalidated on every profile open and after every purchase / activation.
    val shelf by StoreShelfStore.state.collectAsState()
    var storeScope by remember { mutableStateOf(StoreScope.All) }
    var storeMine by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(signedIn?.user?.id) { StoreShelfStore.ensure(signedIn?.user?.id ?: 0L) }
    /** A grid cell opened full-screen. */
    var viewing by remember { mutableStateOf<PostData?>(null) }
    /** Long-pressed cell: the author's own edit / delete actions. */
    var acting by remember { mutableStateOf<PostData?>(null) }
    /** The post whose caption and audience are being edited. */
    var editing by remember { mutableStateOf<PostData?>(null) }

    LaunchedEffect(toast) {
        if (toast.isEmpty()) return@LaunchedEffect
        kotlinx.coroutines.delay(1800)
        toast = ""
    }

    // Saves are optimistic, so the only thing left to say is when one was refused.
    LaunchedEffect(Unit) {
        ProfileStore.notices.collect { notice ->
            toast = when (notice) {
                is ProfileNotice.UsernameLocked ->
                    copy.t(Copy.ProfileUsernameAgainIn, "n" to notice.daysLeft.toString())

                is ProfileNotice.UsernameTaken ->
                    copy.t(Copy.ProfileUsernameTaken, "u" to notice.username)

                ProfileNotice.SaveFailed -> copy.t(Copy.ProfileSaveFailed)
            }
        }
    }

    LaunchedEffect(drawer, route, statusSheet, photoSheet, viewing, acting, editing, pictureOpen, accountSheet, active) {
        onImmersive(
            drawer || route != ProfileRoute.Home || statusSheet || photoSheet ||
                viewing != null || acting != null || editing != null || pictureOpen || accountSheet,
        )
        if (active) {
            onLightChrome(
                when {
                    drawer || accountSheet || statusSheet || photoSheet -> true
                    route == ProfileRoute.Home && viewing == null && acting == null &&
                        editing == null && !pictureOpen -> true
                    route == ProfileRoute.Frames || route == ProfileRoute.Nobel -> false
                    else -> true
                },
            )
        }
    }

    // Shared by the drawer and the shortcut boxes under the store row: one
    // switch owns where every account key goes.
    val act: (String) -> Unit = { action ->
        drawer = false
        when (action) {
            "logout" -> Xani.session.signOut()
            "frames" -> {
                storeScope = StoreScope.All
                storeMine = false
                route = ProfileRoute.Frames
            }
            "my_props" -> {
                storeScope = StoreScope.All
                storeMine = true
                route = ProfileRoute.Frames
            }
            "gifting" -> route = ProfileRoute.GiftRecord
            "txn" -> route = ProfileRoute.Transactions
            "balance", "wallet", "coins" -> route = ProfileRoute.Balance
            "recharge" -> route = ProfileRoute.Recharge
            "seller_hub" -> route = ProfileRoute.SellerHub
            "coin_sellers" -> {
                walletSeller = null
                fromWallet = false
                route = ProfileRoute.CoinSellers
            }
            "transfer" -> {
                fromWallet = false
                fromWithdraw = false
                fromSellerPayroll = false
                route = ProfileRoute.Transfer
            }
            "exchange" -> {
                fromWallet = false
                route = ProfileRoute.Exchange
            }
            "paid_contact" -> route = ProfileRoute.PaidContact
            "commission" -> {
                fromWallet = false
                route = ProfileRoute.Commission
            }
            "salary" -> {
                fromWallet = false
                route = ProfileRoute.Salary
            }
            "pk_rank" -> route = ProfileRoute.PkRank
            "diamonds" -> route = ProfileRoute.Withdraw
            "help" -> {
                helpTicketId = 0L
                route = ProfileRoute.Help
            }
            "report" -> route = ProfileRoute.Report
            "terms" -> route = ProfileRoute.Terms
            "roles" -> {
                roleRequestId = 0L
                route = ProfileRoute.Roles
            }
            "moderation" -> route = ProfileRoute.Moderation
            "find_friends" -> route = ProfileRoute.FindFriends
            "live" -> route = ProfileRoute.MyLive
            "rewards" -> route = ProfileRoute.MyRewards
            "liked" -> route = ProfileRoute.Liked
            "face" -> {
                faceBackHome = true
                route = ProfileRoute.Face
            }
        }
    }

    // Nothing else is open on top of home: the only time a swipe in from
    // the right edge means "open the menu".
    val homeIdle = route == ProfileRoute.Home && !drawer && !statusSheet && !photoSheet && !accountSheet &&
        !pictureOpen && viewing == null && acting == null && editing == null
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.White)
            // Edge swipe opens the drawer, the same gesture that closes it.
            .pointerInput(homeIdle) {
                if (!homeIdle) return@pointerInput
                val edge = 28.dp.toPx()
                val trigger = 40.dp.toPx()
                var armed = false
                var pulled = 0f
                detectHorizontalDragGestures(
                    onDragStart = { start ->
                        armed = start.x >= size.width - edge
                        pulled = 0f
                    },
                    onHorizontalDrag = { change, delta ->
                        if (!armed) return@detectHorizontalDragGestures
                        change.consume()
                        pulled += delta
                        if (pulled <= -trigger) {
                            armed = false
                            drawer = true
                        }
                    },
                )
            },
    ) {
        Column(
            Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(bottom = bottom + rdp(8)),
        ) {
            ProfileHeader(
                copy = copy,
                handle = handle,
                snapshot = snapshot,
                countryIso = snapshot.countryIso.ifEmpty { signedIn?.user?.country?.iso2.orEmpty() },
                onVisits = { route = ProfileRoute.Visits },
                onPickPhoto = { photoSheet = true },
                onHoldPhoto = { pictureOpen = true },
                // The gear is the settings screen now; the drawer is still there
                // on the right-edge swipe, with the same rows.
                onSettings = { route = ProfileRoute.Settings },
                onEdit = { route = ProfileRoute.Edit },
                shelf = shelf,
                onStore = { scope, mine ->
                    storeScope = scope
                    storeMine = mine
                    route = ProfileRoute.Frames
                },
                onNobel = { route = ProfileRoute.Nobel },
                onCopied = { toast = copy.t(Copy.ProfileCopied) },
                onStats = {
                    statsKind = it
                    route = ProfileRoute.Stats
                },
                // Coin / diamond chips and the Wallet tile share one path into
                // My Balance: the same router key the drawer and settings use.
                onBalance = { act("balance") },
                onIncome = { route = ProfileRoute.GiftRecord },
                onLive = { act("live") },
                onRewards = { act("rewards") },
                onRoles = { act("roles") },
                onInvite = { route = ProfileRoute.Share },
                onFace = {
                    faceBackHome = true
                    route = ProfileRoute.Face
                },
                faceEpoch = faceEpoch,
                onRecharge = { act("recharge") },
                onWithdraw = { act("diamonds") },
                onHelp = { act("help") },
                onFindFriends = { act("find_friends") },
            )
        }

        ProfileDrawer(
            copy = copy,
            snapshot = snapshot,
            visible = drawer,
            onClose = { drawer = false },
            onSettings = {
                drawer = false
                route = ProfileRoute.Settings
            },
            onCopied = { toast = copy.t(Copy.ProfileCopied) },
            onAction = act,
        )

        when (route) {
            ProfileRoute.Edit -> ProfileEditScreen(
                copy = copy,
                snapshot = snapshot,
                onBack = { route = ProfileRoute.Home },
                onSaved = { route = ProfileRoute.Home },
            )
            ProfileRoute.Settings -> ProfileSettingsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                passwordLoginActive = Xani.session.lastKnownUser?.passwordLoginActive == true,
                onAction = { action ->
                    when (action) {
                        // Signing out may land on another saved account, so leave
                        // the settings of the account that is no longer active.
                        "logout" -> {
                            route = ProfileRoute.Home
                            Xani.session.signOut()
                        }
                        "password" -> route = ProfileRoute.Password
                        "delete_account" -> route = ProfileRoute.DeleteAccount
                        "txn" -> route = ProfileRoute.Transactions
                        "withdraw" -> route = ProfileRoute.Withdraw
                        "notifications" -> route = ProfileRoute.Notifications
                        "blocked" -> route = ProfileRoute.Blocked
                        "help" -> {
                            helpTicketId = 0L
                            route = ProfileRoute.Help
                        }
                        "terms" -> route = ProfileRoute.Terms
                        "find_friends" -> route = ProfileRoute.FindFriends
                        "language" -> route = ProfileRoute.Language
                        "share" -> route = ProfileRoute.Share
                        "gifting" -> route = ProfileRoute.GiftRecord
                        "live" -> route = ProfileRoute.MyLive
                        "rewards" -> route = ProfileRoute.MyRewards
                        "roles" -> {
                            roleRequestId = 0L
                            route = ProfileRoute.Roles
                        }
                        "face" -> {
                            faceBackHome = false
                            route = ProfileRoute.Face
                        }
                        "switch" -> {
                            route = ProfileRoute.Home
                            accountSheet = true
                        }
                        // Everything else (wallet, seller, transfer, exchange,
                        // paid contact, moderation, report) goes where the
                        // drawer already sent it — one router, one destination
                        // per key.
                        else -> act(action)
                    }
                },
            )
            ProfileRoute.Blocked -> BlockedAccountsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Settings },
            )
            ProfileRoute.Language -> LanguageScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Settings },
            )
            ProfileRoute.Notifications -> NotificationSettingsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Settings },
            )
            ProfileRoute.Password -> ProfilePasswordScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Settings },
            )
            ProfileRoute.DeleteAccount -> DeleteAccountScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Settings },
                onDeleted = { message ->
                    toast = message
                    route = ProfileRoute.Home
                },
            )
            ProfileRoute.Stats -> ProfileStatsScreen(
                copy = copy,
                kind = statsKind,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Visits -> ProfileVisitsScreen(
                copy = copy,
                snapshot = snapshot,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Frames -> FramesScreen(
                copy = copy,
                scope = storeScope,
                onBack = { route = ProfileRoute.Home },
                initialMine = storeMine,
            )
            ProfileRoute.Nobel -> NobelScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.GiftRecord -> GiftRecordScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Transactions -> TransactionsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Withdraw -> WithdrawScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                onSellerPayroll = { route = ProfileRoute.SellerPayroll },
                onTransfer = {
                    fromWithdraw = true
                    fromWallet = false
                    fromSellerPayroll = false
                    route = ProfileRoute.Transfer
                },
            )
            ProfileRoute.Balance -> BalanceScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                onRecharge = { route = ProfileRoute.Recharge },
                onWithdraw = { route = ProfileRoute.Withdraw },
                onHistory = { route = ProfileRoute.Transactions },
                onCommission = {
                    fromWallet = true
                    fromWithdraw = false
                    route = ProfileRoute.Commission
                },
                onSalary = {
                    fromWallet = true
                    fromWithdraw = false
                    route = ProfileRoute.Salary
                },
                onTransfer = {
                    fromWallet = true
                    fromWithdraw = false
                    fromSellerPayroll = false
                    route = ProfileRoute.Transfer
                },
                onExchange = {
                    fromWallet = true
                    fromWithdraw = false
                    route = ProfileRoute.Exchange
                },
                onSeller = { picked ->
                    walletSeller = picked
                    fromWallet = true
                    route = ProfileRoute.CoinSellers
                },
            )
            ProfileRoute.MyLive -> MyLiveScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                onRewards = { route = ProfileRoute.MyRewards },
            )
            ProfileRoute.MyRewards -> MyRewardsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Liked -> LikedPostsScreen(
                copy = copy,
                device = device,
                onBack = { route = ProfileRoute.Home },
                onOpen = { viewing = it },
            )
            ProfileRoute.Recharge -> RechargeScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Balance },
            )
            ProfileRoute.SellerHub -> SellerHubScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Transfer -> TransferScreen(
                copy = copy,
                onBack = {
                    route = when {
                        fromSellerPayroll -> ProfileRoute.SellerPayroll
                        fromWithdraw -> ProfileRoute.Withdraw
                        fromWallet -> ProfileRoute.Balance
                        else -> ProfileRoute.Home
                    }
                    fromSellerPayroll = false
                    fromWithdraw = false
                    fromWallet = false
                },
            )
            ProfileRoute.Exchange -> ExchangeScreen(
                copy = copy,
                onBack = {
                    route = if (fromWallet) ProfileRoute.Balance else ProfileRoute.Home
                    fromWallet = false
                },
            )
            ProfileRoute.PaidContact -> app.xani.feature.paid.PaidContactScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Commission -> app.xani.feature.commission.CommissionScreen(
                copy = copy,
                onBack = {
                    route = if (fromWallet) ProfileRoute.Balance else ProfileRoute.Home
                    fromWallet = false
                },
            )
            ProfileRoute.Salary -> app.xani.feature.salary.SalaryScreen(
                copy = copy,
                onBack = {
                    route = if (fromWallet) ProfileRoute.Balance else ProfileRoute.Home
                    fromWallet = false
                },
            )
            ProfileRoute.PkRank -> app.xani.feature.pkrank.PkRankScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.CoinSellers -> CoinSellersScreen(
                copy = copy,
                onBack = {
                    route = if (fromWallet || walletSeller != null) ProfileRoute.Balance else ProfileRoute.Home
                    fromWallet = false
                    walletSeller = null
                },
                entry = walletSeller,
            )
            ProfileRoute.SellerPayroll -> CoinSellersScreen(
                copy = copy,
                payrollOnly = true,
                onBack = { route = ProfileRoute.Withdraw },
                onTransfer = {
                    fromSellerPayroll = true
                    fromWithdraw = false
                    fromWallet = false
                    route = ProfileRoute.Transfer
                },
            )
            ProfileRoute.Share -> ProfileShareScreen(
                copy = copy,
                snapshot = snapshot,
                onBack = { route = ProfileRoute.Home },
                onToast = { toast = it },
            )
            ProfileRoute.Help -> HelpCentreScreen(
                copy = copy,
                onBack = {
                    helpTicketId = 0L
                    route = ProfileRoute.Home
                },
                startTicketId = helpTicketId,
            )
            ProfileRoute.Report -> HelpCentreScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                startReport = true,
            )
            ProfileRoute.Terms -> TermsPoliciesScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Roles -> app.xani.feature.roles.RolesScreen(
                copy = copy,
                onBack = {
                    roleRequestId = 0L
                    route = ProfileRoute.Home
                },
                startRequestId = roleRequestId,
                // A seat's portal links to the money desks it owns (seller
                // float, commission) through the same routes as the drawer.
                onAction = { act(it) },
            )
            ProfileRoute.Face -> FaceStatusScreen(
                copy = copy,
                onBack = {
                    faceEpoch++
                    route = if (faceBackHome) ProfileRoute.Home else ProfileRoute.Settings
                },
            )
            ProfileRoute.Moderation -> ModerationScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.FindFriends -> FindFriendsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Settings },
            )
            ProfileRoute.Home -> Unit
        }

        viewing?.let { post ->
            PostViewer(post = post, device = device, copy = copy, onClose = { viewing = null })
        }

        acting?.let { post ->
            ProfilePostActionsSheet(
                copy = copy,
                post = post,
                onEdit = { editing = post },
                onDeleted = {
                    // The grid drops the cell from the post bus; close anything
                    // still pointing at it.
                    acting = null
                    if (viewing?.id == post.id) viewing = null
                },
                onClose = { acting = null },
            )
        }

        editing?.let { post ->
            ProfilePostEditSheet(copy = copy, post = post, onClose = { editing = null })
        }

        if (statusSheet) {
            ProfileStatusSheet(
                copy = copy,
                displayName = snapshot.displayName,
                initial = snapshot.status,
                onClose = { statusSheet = false },
            )
        }

        if (photoSheet) {
            AvatarPickerSheet(copy = copy, onClose = { photoSheet = false })
        }

        if (accountSheet) {
            AccountSwitcherSheet(
                copy = copy,
                onClose = { accountSheet = false },
                onCreateAccount = {
                    accountSheet = false
                    Xani.session.beginAddAccount(startSignup = true)
                },
                onAddAccount = {
                    accountSheet = false
                    Xani.session.beginAddAccount(startSignup = false)
                },
            )
        }

        if (pictureOpen) {
            MyPicturePane(handle = handle, onClose = { pictureOpen = false })
        }

        if (toast.isNotEmpty()) {
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .padding(bottom = bottom + rdp(24))
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(Color(0xE6111111))
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
            ) {
                XaniText(toast, Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
            }
        }
    }
}

/**
 * Posts this account liked. Same grid cells as the hidden profile tab; opened
 * from the Like tile so the home profile stays chrome-only.
 */
@Composable
private fun LikedPostsScreen(
    copy: Copy,
    device: DeviceClass,
    onBack: () -> Unit,
    onOpen: (PostData) -> Unit,
) {
    val state by ReactedPosts.Liked.state.collectAsState()
    LaunchedEffect(Unit) { ReactedPosts.Liked.open() }
    BackHandler(onBack = onBack)
    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg2).pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
                Spacer(Modifier.width(rdp(12)))
                XaniText(
                    copy.t(Copy.ProfileLike),
                    Type.H2,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 18f,
                    modifier = Modifier.weight(1f),
                )
                if (state.loading) Spinner(rdp(18), ProfileTokens.Accent)
            }
            LazyVerticalGrid(
                columns = GridCells.Fixed(3),
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(bottom = rdp(28)),
                horizontalArrangement = Arrangement.spacedBy(rdp(2)),
                verticalArrangement = Arrangement.spacedBy(rdp(2)),
            ) {
                if (state.items.isEmpty() && state.loaded) {
                    item(span = { GridItemSpan(3) }, key = "empty") {
                        XaniText(
                            copy.t(Copy.ProfileNoLiked),
                            Type.Caption,
                            color = ProfileTokens.Muted,
                            align = TextAlign.Center,
                            modifier = Modifier.fillMaxWidth().padding(vertical = rdp(40)),
                        )
                    }
                }
                items(state.items, key = { it.id }) { post ->
                    if (post.id == state.items.lastOrNull()?.id && state.cursor.isNotEmpty()) {
                        LaunchedEffect(post.id) { ReactedPosts.Liked.loadMore() }
                    }
                    PostCell(
                        post = post,
                        device = device,
                        copy = copy,
                        onOpen = { state.raw[post.id]?.let(onOpen) },
                    )
                }
            }
        }
    }
}

/**
 * The signed-in account's own picture, large. A circle on a dimmed screen —
 * the same thing holding anyone else's picture does, so the gesture means one
 * thing everywhere.
 */
@Composable
private fun MyPicturePane(handle: String, onClose: () -> Unit) {
    val grow = remember { Animatable(0.82f) }
    LaunchedEffect(Unit) { grow.animateTo(1f, tween(200, easing = FastOutSlowInEasing)) }
    BackHandler(onBack = onClose)
    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black.copy(alpha = 0.86f))
            .pressable(pressedScale = 1f, onClick = onClose),
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.fillMaxWidth()) {
            Box(
                Modifier
                    .fillMaxWidth()
                    .graphicsLayer { scaleX = grow.value; scaleY = grow.value },
                contentAlignment = Alignment.Center,
            ) {
                MyAvatar(size = rdp(240))
            }
            XaniText(
                handle,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 15f,
                modifier = Modifier.padding(top = rdp(18)),
            )
        }
    }
}

/**
 * One grid tile. The thumbnail paints over the author gradient (the gradient is
 * what a text post — or a still-processing upload — shows); the like count sits
 * bottom-left where the Figma tile keeps its counter.
 */
@Composable
private fun PostCell(
    post: ProfilePost,
    device: DeviceClass,
    copy: Copy,
    onOpen: () -> Unit,
    onActions: (() -> Unit)? = null,
) {
    val color = Color(post.color)
    Box(
        modifier = Modifier
            .aspectRatio(9f / 14f)
            .drawWithCache {
                if (device == DeviceClass.Low) {
                    onDrawBehind { drawRect(color) }
                } else {
                    val brush = Brush.linearGradient(
                        listOf(color, color.copy(alpha = 0.55f)),
                        start = Offset.Zero,
                        end = Offset(size.width, size.height),
                    )
                    onDrawBehind { drawRect(brush) }
                }
            }
            // Tap opens it full-screen; hold is where the author's own edit and
            // delete live, as it does on every grid this app's users already know.
            .then(
                if (onActions != null) {
                    Modifier.combinedClickable(
                        indication = null,
                        interactionSource = remember { MutableInteractionSource() },
                        onLongClick = onActions,
                        onClick = onOpen,
                    )
                } else {
                    Modifier.pressable(pressedScale = 1f, onClick = onOpen)
                },
            ),
    ) {
        if (post.thumbUrl.isNotEmpty()) {
            RemoteImage(
                url = post.thumbUrl,
                modifier = Modifier.fillMaxSize(),
                maxEdge = 360,
                fallback = Color.Transparent,
            )
        } else if (post.kind == "text" && post.caption.isNotEmpty()) {
            XaniText(
                post.caption,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 11f,
                maxLines = 6,
                overflow = TextOverflow.Ellipsis,
                align = TextAlign.Center,
                modifier = Modifier.align(Alignment.Center).padding(rdp(8)),
            )
        }
        when (post.state) {
            "processing" -> StateBadge(copy.t(Copy.HomePosting), Modifier.align(Alignment.Center))
            "failed" -> StateBadge(copy.t(Copy.HomeFailed), Modifier.align(Alignment.Center))
        }
        Row(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .padding(rdp(4)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(3)),
        ) {
            // Video cells lead with plays, the way every grid of clips does;
            // a still or a text post has no watch time, so it leads with likes.
            if (post.kind == "video") {
                ProfileIco.Play(Color.White, rdp(10))
                XaniText(post.views, Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
            } else {
                ProfileIco.HeartSmall(Color.White, rdp(10))
                XaniText(post.likes, Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
            }
        }
        if (post.kind == "video" && post.durationMs > 0) {
            XaniText(
                formatClip(post.durationMs),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 9f,
                modifier = Modifier.align(Alignment.BottomEnd).padding(rdp(4)),
            )
        }
        if (post.isPrivate) {
            Box(Modifier.align(Alignment.TopEnd).padding(rdp(4))) { ProfileIco.LockTab(Color.White, rdp(12)) }
        }
        if (post.isRestricted) {
            Box(
                Modifier
                    .align(Alignment.TopStart)
                    .padding(rdp(4))
                    .clip(RoundedCornerShape(rdp(6)))
                    .background(Color.Black.copy(alpha = 0.62f))
                    .padding(horizontal = rdp(5), vertical = rdp(2)),
            ) {
                XaniText(copy.t(Copy.ProfileRestricted), Type.LabelBold, color = Color.White, fontSizeOverride = 8f)
            }
        }
    }
}

@Composable
private fun StateBadge(label: String, modifier: Modifier) {
    Box(
        modifier
            .clip(RoundedCornerShape(rdp(8)))
            .background(Color.Black.copy(alpha = 0.55f))
            .padding(horizontal = rdp(8), vertical = rdp(4)),
    ) {
        XaniText(label, Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
    }
}

private fun formatClip(ms: Int): String {
    val s = ms / 1000
    return "%d:%02d".format(s / 60, s % 60)
}
