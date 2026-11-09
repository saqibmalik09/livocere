package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.rememberLazyGridState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.derivedStateOf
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
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.device.DeviceClass
import app.xani.core.media.RemoteImage
import app.xani.core.net.AuthState
import app.xani.core.net.PostData
import app.xani.core.net.StoreShelfData
import app.xani.core.net.Xani
import app.xani.feature.social.FrameStore
import app.xani.feature.social.LevelMark
import app.xani.feature.social.NameBadge
import app.xani.feature.gamerank.GameRankPane
import app.xani.feature.home.PostViewer
import app.xani.feature.inbox.InboxController
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp

/**
 * UpdatedFigma Profile — home grid + right drawer + edit/settings/stats overlays.
 * Snapshot comes from [ProfileStore]; overlays never remount the grid while open.
 */
@Composable
fun ProfileScreen(
    copy: Copy,
    device: DeviceClass,
    onImmersive: (Boolean) -> Unit = {},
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
        Xani.frames.mine().value?.let { owned ->
            val active = owned.firstOrNull { it.kind == "frame" && it.active && !it.expired }
            FrameStore.learn(user.id, active?.assetKey.orEmpty(), active?.assetMime.orEmpty())
            val badge = owned.firstOrNull { it.kind == "badge" && it.active && !it.expired }
            FrameStore.learnBadge(user.id, badge?.assetKey.orEmpty(), badge?.assetMime.orEmpty())
        }
    }

    var filter by rememberSaveable { mutableStateOf(ProfileFilter.Posts) }
    var sort by rememberSaveable { mutableStateOf(ProfileSort.Latest) }
    var statusSheet by rememberSaveable { mutableStateOf(false) }
    /** Camera-or-gallery for the profile picture. */
    var photoSheet by rememberSaveable { mutableStateOf(false) }
    /** Held the picture: showing it large. */
    var pictureOpen by rememberSaveable { mutableStateOf(false) }

    var drawer by rememberSaveable { mutableStateOf(false) }
    var accountSheet by rememberSaveable { mutableStateOf(false) }
    var route by rememberSaveable { mutableStateOf(ProfileRoute.Home) }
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
    /** A seller action picked from the wallet; Coin sellers opens on it and backs out to the wallet. */
    var walletSeller by remember { mutableStateOf<SellerEntry?>(null) }
    /** Which program My Rewards opens on: "live" (the default) or "game". */
    var rewardsMode by remember { mutableStateOf("live") }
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

    LaunchedEffect(drawer, route, statusSheet, photoSheet, viewing, acting, editing) {
        onImmersive(
            drawer || route != ProfileRoute.Home || statusSheet || photoSheet ||
                viewing != null || acting != null || editing != null,
        )
    }

    val mine by MyPosts.state.collectAsState()
    val liked by ReactedPosts.Liked.state.collectAsState()
    val saved by ReactedPosts.Saved.state.collectAsState()
    // The reaction tabs are separate lists on the server; they are read when
    // the user asks for them, not on every profile open.
    LaunchedEffect(filter) {
        when (filter) {
            ProfileFilter.Liked -> ReactedPosts.Liked.open()
            ProfileFilter.Saved -> ReactedPosts.Saved.open()
            else -> Unit
        }
    }
    val tab = when (filter) {
        ProfileFilter.Liked -> liked
        ProfileFilter.Saved -> saved
        else -> null
    }

    // A post can go away while the app is showing it — deleted here, or on the
    // user's other device. Close whatever is pointing at it rather than leave a
    // viewer playing a post that no longer exists.
    LaunchedEffect(mine.raw) {
        // Only the owner's own posts leave through this grid; a liked or saved
        // cell belongs to somebody else and is closed by the post bus instead.
        viewing?.let { if (it.authorId == ProfileStore.currentUserId && it.id !in mine.raw) viewing = null }
        acting?.let { if (it.id !in mine.raw) acting = null }
        editing?.let { if (it.id !in mine.raw) editing = null }
    }
    val posts = remember(mine.items, liked.items, saved.items, sort, filter) {
        val raw = when (filter) {
            ProfileFilter.Posts -> mine.items.filter { !it.isPrivate }
            ProfileFilter.Private -> mine.items.filter { it.isPrivate }
            ProfileFilter.Liked -> liked.items
            ProfileFilter.Saved -> saved.items
        }
        if (sort == ProfileSort.Popular) raw.sortedByDescending { it.rank } else raw
    }
    // Which list a tapped cell comes from, so the viewer opens with no re-read.
    val cells = tab?.raw ?: mine.raw

    // One grid scroller, kept across recompositions. Pagination reads its
    // layout here rather than from inside the last cell, so the next page is
    // asked for while rows are still below the fold — the scroll never stalls
    // at the bottom waiting for a fetch, then jumps.
    val gridState = rememberLazyGridState()
    val nearEnd by remember {
        derivedStateOf {
            val info = gridState.layoutInfo
            val total = info.totalItemsCount
            val last = info.visibleItemsInfo.lastOrNull()?.index ?: -1
            total > 0 && last >= total - 7
        }
    }
    LaunchedEffect(nearEnd, filter) {
        if (!nearEnd) return@LaunchedEffect
        when (filter) {
            ProfileFilter.Liked -> ReactedPosts.Liked.loadMore()
            ProfileFilter.Saved -> ReactedPosts.Saved.loadMore()
            else -> MyPosts.loadMore()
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
                route = ProfileRoute.Frames
            }
            "gifting" -> route = ProfileRoute.GiftRecord
            "txn" -> route = ProfileRoute.Transactions
            "balance", "wallet", "coins" -> route = ProfileRoute.Balance
            "recharge" -> route = ProfileRoute.Recharge
            "seller_hub" -> route = ProfileRoute.SellerHub
            "coin_sellers" -> route = ProfileRoute.CoinSellers
            "transfer" -> route = ProfileRoute.Transfer
            "exchange" -> route = ProfileRoute.Exchange
            "paid_contact" -> route = ProfileRoute.PaidContact
            "commission" -> route = ProfileRoute.Commission
            "team" -> route = ProfileRoute.Team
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
            "rewards" -> {
                rewardsMode = "live"
                route = ProfileRoute.MyRewards
            }
            // The rank card on the profile: same screen, game tab.
            "game_rank" -> {
                rewardsMode = "game"
                route = ProfileRoute.MyRewards
            }
            "face" -> route = ProfileRoute.Face
        }
    }

    // Nothing else is open on top of the grid: the only time a swipe in from
    // the right edge means "open the menu".
    val homeIdle = route == ProfileRoute.Home && !drawer && !statusSheet && !photoSheet && !accountSheet &&
        !pictureOpen && viewing == null && acting == null && editing == null
    Box(
        Modifier
            .fillMaxSize()
            .background(MeLook.Ground)
            // Edge swipe opens the drawer, the same gesture that closes it.
            // The grid takes vertical drags first; a horizontal pull that
            // starts inside the right-edge band reaches here untouched.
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
    LazyVerticalGrid(
            state = gridState,
        columns = GridCells.Fixed(3),
        modifier = Modifier
            .fillMaxSize()
            .statusBarsPadding(),
        contentPadding = PaddingValues(bottom = bottom + rdp(8)),
        horizontalArrangement = Arrangement.spacedBy(rdp(2)),
        verticalArrangement = Arrangement.spacedBy(rdp(2)),
    ) {
        item(span = { GridItemSpan(3) }, key = "header") {
                ProfileHeader(
                copy = copy,
                handle = handle,
                    // Live memberships from the session: the role title(s) this
                    // account holds, refreshed with the access token.
                    roleTitles = signedIn?.access?.memberships
                        ?.map { it.roleTitle.trim() }
                        ?.filter { it.isNotEmpty() }
                        ?.distinct()
                        .orEmpty(),
                    onRoles = { route = ProfileRoute.Roles },
                snapshot = snapshot,
                    onVisits = { route = ProfileRoute.Visits },
                    status = snapshot.status,
                    whatsOnMind = copy.t(Copy.ProfileWhatsOnMind),
                    onOpenStatus = { statusSheet = true },
                    onPickPhoto = { photoSheet = true },
                    onHoldPhoto = { pictureOpen = true },
                filter = filter,
                onFilter = { filter = it },
                sort = sort,
                onSort = { sort = it },
                    onDrawer = { drawer = true },
                    onEdit = { route = ProfileRoute.Edit },
                    onShare = { route = ProfileRoute.Share },
                    shelf = shelf,
                    onStore = {
                        storeScope = it
                        route = ProfileRoute.Frames
                    },
                    onQuick = act,
                    onSwitchAccounts = { accountSheet = true },
                    onCopied = { toast = copy.t(Copy.ProfileCopied) },
                    onStats = {
                        statsKind = it
                        route = ProfileRoute.Stats
                    },
                    onBalance = { route = ProfileRoute.Balance },
                )
            }
            val loaded = tab?.loaded ?: mine.loaded
            if (posts.isEmpty() && !loaded) {
                item(span = { GridItemSpan(3) }, key = "loading") {
                    Box(Modifier.fillMaxWidth().padding(vertical = rdp(40)), contentAlignment = Alignment.Center) {
                        Spinner(rdp(22), ProfileTokens.Muted)
                    }
                }
            } else if (posts.isEmpty()) {
                item(span = { GridItemSpan(3) }, key = "empty") {
                    XaniText(
                        copy.t(
                            when (filter) {
                                ProfileFilter.Liked -> Copy.ProfileNoLiked
                                ProfileFilter.Saved -> Copy.ProfileNoSaved
                                ProfileFilter.Private -> Copy.ProfileNoPrivate
                                ProfileFilter.Posts -> Copy.ProfileNoPosts
                            },
                        ),
                        Type.Caption,
                        color = ProfileTokens.Muted,
                        align = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(vertical = rdp(40)),
                    )
                }
            }
            items(posts, key = { it.id }, contentType = { "post" }) { post ->
                PostCell(
                    post = post,
                    device = device,
                    copy = copy,
                    onOpen = { if (post.state == "live") viewing = cells[post.id] },
                    // Edit and delete are the author's, so a liked or saved
                    // post that belongs to somebody else has no hold menu.
                    onActions = { cells[post.id]?.let { if (it.authorId == ProfileStore.currentUserId) acting = it } },
                )
            }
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
                regionName = Xani.session.lastKnownUser?.country?.name.orEmpty(),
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
                        "region" -> route = ProfileRoute.Region
                        "switch" -> {
                            route = ProfileRoute.Home
                            accountSheet = true
                        }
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
            ProfileRoute.Region -> RegionScreen(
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
            )
            ProfileRoute.Balance -> BalanceScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                onRecharge = { route = ProfileRoute.Recharge },
                onWithdraw = { route = ProfileRoute.Withdraw },
                onHistory = { route = ProfileRoute.Transactions },
                onTransfer = { route = ProfileRoute.Transfer },
                onExchange = { route = ProfileRoute.Exchange },
                onSeller = { picked ->
                    walletSeller = picked
                    route = ProfileRoute.CoinSellers
                },
            )
            ProfileRoute.MyLive -> MyLiveScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                onRewards = {
                    rewardsMode = "live"
                    route = ProfileRoute.MyRewards
                },
            )
            ProfileRoute.MyRewards -> MyRewardsScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
                initialMode = rewardsMode,
            )
            ProfileRoute.Recharge -> RechargeScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Balance },
            )
            ProfileRoute.SellerHub -> SellerHubScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.PaidContact -> app.xani.feature.paid.PaidContactScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Commission -> app.xani.feature.commission.CommissionScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Team -> app.xani.feature.team.TeamScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.CoinSellers -> CoinSellersScreen(
                copy = copy,
                onBack = {
                    route = if (walletSeller != null) ProfileRoute.Balance else ProfileRoute.Home
                    walletSeller = null
                },
                entry = walletSeller,
            )
            ProfileRoute.SellerPayroll -> CoinSellersScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Withdraw },
                payrollOnly = true,
            )
            ProfileRoute.Transfer -> TransferScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Exchange -> ExchangeScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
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
            )
            ProfileRoute.Moderation -> ModerationScreen(
                copy = copy,
                onBack = { route = ProfileRoute.Home },
            )
            ProfileRoute.Face -> FaceStatusScreen(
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

@Composable
private fun ProfileHeader(
    copy: Copy,
    handle: String,
    roleTitles: List<String>,
    onRoles: () -> Unit,
    snapshot: ProfileSnapshot,
    onVisits: () -> Unit,
    status: String,
    whatsOnMind: String,
    onOpenStatus: () -> Unit,
    onPickPhoto: () -> Unit,
    onHoldPhoto: () -> Unit,
    filter: ProfileFilter,
    onFilter: (ProfileFilter) -> Unit,
    sort: ProfileSort,
    onSort: (ProfileSort) -> Unit,
    onDrawer: () -> Unit,
    onEdit: () -> Unit,
    onShare: () -> Unit,
    shelf: StoreShelfData,
    onStore: (StoreScope) -> Unit,
    onQuick: (String) -> Unit,
    onSwitchAccounts: () -> Unit,
    onCopied: () -> Unit,
    onStats: (ProfileStatsKind) -> Unit,
    onBalance: () -> Unit,
) {
    Column(Modifier.fillMaxWidth()) {
        // Reference sheet: the screen title on the left; the visitors eye,
        // share, and the settings gear — which opens the same right-hand menu
        // the hamburger did — on the right. The handle still switches accounts
        // from the identity card below.
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(20), end = rdp(12), top = rdp(14)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            XaniText(copy.t(Copy.TabProfile), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 24f)
            Spacer(Modifier.weight(1f))
            // Who has been looking at this profile: the eye and the count,
            // straight into the visits list — behavior untouched.
            Row(
                modifier = Modifier
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(MeLook.Card)
                    .border(rdp(1), MeLook.CardLine, RoundedCornerShape(rdp(16)))
                    .pressable(onClick = onVisits)
                    .padding(horizontal = rdp(10), vertical = rdp(5)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(5)),
            ) {
                ProfileIco.Eye(ProfileTokens.AccentDeep, rdp(17))
                XaniText(
                    snapshot.profileViews,
                    Type.LabelBold,
                    color = ProfileTokens.AccentDeep,
                    fontSizeOverride = 13f,
                )
            }
            Spacer(Modifier.width(rdp(8)))
            Box(
                modifier = Modifier
                    .size(rdp(34))
                    .clip(CircleShape)
                    .background(MeLook.Card)
                    .border(rdp(1), MeLook.CardLine, CircleShape)
                    .pressable(onClick = onShare),
                contentAlignment = Alignment.Center,
            ) { ProfileIco.Share(ProfileTokens.Text, rdp(18)) }
            Hit(onClick = onDrawer) { ProfileIco.Gear(ProfileTokens.Text) }
        }

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = rdp(16), end = rdp(16), top = rdp(12)),
        ) {
            // The identity card: picture, name and badges, handle, copyable id.
            // Every tap it had keeps working — pick / hold on the picture, the
            // handle switches accounts, the chevron opens Edit profile.
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(MeLook.Card)
                    .padding(rdp(14)),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        modifier = Modifier
                            .size(rdp(74))
                            .background(ProfileTokens.AvatarRing, CircleShape)
                            .padding(rdp(3)),
                        contentAlignment = Alignment.Center,
                    ) {
                        // Tap anywhere on the picture to change it; hold to see
                        // it full size, as on anyone else's profile.
                        MyAvatar(size = rdp(68), onPick = onPickPhoto, onHold = onHoldPhoto)
                    }
                    Column(Modifier.weight(1f).padding(start = rdp(12))) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                        ) {
                            XaniText(
                                snapshot.displayName,
                                Type.LabelBold,
                                color = ProfileTokens.Text,
                                fontSizeOverride = 18f,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false),
                            )
                            if (snapshot.verified) {
                                ProfileIco.Verified(rdp(16))
                            }
                            // The badge this account wears — same store the live
                            // surfaces read, so it is here from the first frame.
                            val wornBadges by FrameStore.badges.collectAsState()
                            wornBadges[ProfileStore.currentUserId]?.takeIf { it.url.isNotEmpty() }?.let { b ->
                                NameBadge(b.url, b.mime, rdp(20))
                            }
                        }
                        Row(
                            modifier = Modifier.padding(top = rdp(3)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                        ) {
                            LevelMark(snapshot.senderLevel, rdp(18))
                            LevelMark(snapshot.receiverLevel, rdp(18))
                        }

                        Row(
                            modifier = Modifier.padding(top = rdp(2)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                        ) {
                            // The handle keeps its one job: tapping it opens the
                            // account switcher. The weight is only so a long
                            // handle gives way to the copy square beside it
                            // instead of pushing it off the card.
                            Box(
                                modifier = Modifier
                                    .weight(1f, fill = false)
                                    .clip(RoundedCornerShape(rdp(8)))
                                    .pressable(onClick = onSwitchAccounts)
                                    .padding(vertical = rdp(2)),
                            ) {
                                XaniText(handle, Type.Caption, color = ProfileTokens.Sub)
                            }
                            // Copying the handle needs its own target, since the
                            // handle's own tap is spoken for. Same clipboard
                            // string and same tick as the handle pill elsewhere.
                            CopyHandleIcon(
                                copy = copy,
                                username = snapshot.username,
                                onCopied = onCopied,
                            )
                        }
                        // Account id under the handle: support asks for it,
                        // copy is one tap.
                        CopyableUserId(
                            copy = copy,
                            userId = ProfileStore.currentUserId,
                            onCopied = onCopied,
                        )
                    }
                    // Into Edit profile, where the big Edit pill also goes.
                    Hit(onClick = onEdit) { ProfileIco.Chevron(ProfileTokens.Muted, rdp(16)) }
                }
                if (roleTitles.isNotEmpty()) {
                    // Current role title(s); tap opens the roles workspace.
                    Box(
                        modifier = Modifier
                            .padding(top = rdp(10))
                            .clip(RoundedCornerShape(rdp(12)))
                            .background(ProfileTokens.AccentSoft)
                            .pressable(onClick = onRoles)
                            .padding(horizontal = rdp(10), vertical = rdp(4)),
                    ) {
                        XaniText(
                            roleTitles.joinToString(" · "),
                            Type.LabelBold,
                            color = ProfileTokens.AccentDeep,
                            fontSizeOverride = 12f,
                            maxLines = 1,
                        )
                    }
                }
                // The status line: it used to float over the picture; now it is
                // the strip under the identity row — same write sheet on tap.
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(top = rdp(10))
                        .clip(RoundedCornerShape(rdp(12)))
                        .background(MeLook.Ground)
                        .pressable(onClick = onOpenStatus)
                        .padding(horizontal = rdp(12), vertical = rdp(8)),
                ) {
                    XaniText(
                        status.ifBlank { whatsOnMind },
                        Type.Caption,
                        color = if (status.isBlank()) ProfileTokens.Sub else ProfileTokens.Text,
                        fontSizeOverride = 12f,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            // The four counters, bare numbers over labels like the sheet; each
            // still opens its own list.
            Row(Modifier.fillMaxWidth().padding(top = rdp(10))) {
                Stat(snapshot.following, copy.t(Copy.ProfileFollowing)) { onStats(ProfileStatsKind.Following) }
                Stat(snapshot.followers, copy.t(Copy.ProfileFollowers)) { onStats(ProfileStatsKind.Followers) }
                Stat(snapshot.sending, copy.t(Copy.ProfileSending)) { onStats(ProfileStatsKind.Sending) }
                Stat(snapshot.receiving, copy.t(Copy.ProfileReceiving)) { onStats(ProfileStatsKind.Receiving) }
            }

            // Coins and diamonds as the sheet's two fruit-gradient cards; both
            // still open the wallet.
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(6)),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Wallet(snapshot.coins, copy.t(Copy.ProfileCoins), MeLook.CoinsA, MeLook.CoinsB, onBalance) {
                    ProfileIco.Coin(Color.White, rdp(20))
                }
                Wallet(snapshot.diamonds, copy.t(Copy.ProfileDiamonds), MeLook.BeansA, MeLook.BeansB, onBalance) {
                    ProfileIco.Diamond(Color.White, rdp(20))
                }
            }

            // Game winning level and progress to the next one. Draws nothing
            // until an operator configures a ladder, so this adds no row for
            // accounts on a console that does not run the feature. Tapping it
            // opens the full ladder and reward history in My Rewards.
            GameRankPane(copy, Modifier.padding(top = rdp(10)), onOpen = { onQuick("game_rank") })

            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(10))
                    .clip(RoundedCornerShape(rdp(12)))
                    .background(MeLook.Card)
                    .border(rdp(1), MeLook.CardLine, RoundedCornerShape(rdp(12)))
                    .padding(horizontal = rdp(14), vertical = rdp(10)),
            ) {
                XaniText(snapshot.bio, Type.Caption, color = ProfileTokens.Sub)
            }

            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(10), bottom = rdp(4)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                Pill(copy.t(Copy.ProfileEdit), Modifier.weight(1f), onClick = onEdit)
                Pill(
                    copy.t(Copy.ProfileShare),
                    Modifier.weight(1f),
                    onClick = onShare,
                    leading = { ProfileIco.ShareMini(ProfileTokens.Text) },
                )
            }

            // The colourful tile grid as one white card, like the sheet: first
            // the account shortcuts (Wallet, Gifting record, My Live, My
            // Rewards, My roles), then the store boxes — every tile and its
            // destination exactly as before, none added, none removed.
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = rdp(12))
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(MeLook.Card)
                    .padding(start = rdp(10), end = rdp(10), top = rdp(2), bottom = rdp(14)),
            ) {
                ProfileQuickRow(copy = copy, onAction = onQuick)
                // Then the store: one box per active category, plus Free.
                StoreShelfRow(copy = copy, shelf = shelf, now = System.currentTimeMillis(), onOpen = onStore)
            }
        }

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = rdp(14))
                .background(ProfileTokens.Bg)
                .border(width = rdp(1), color = ProfileTokens.Border, shape = RoundedCornerShape(0)),
        ) {
            FilterTab(filter == ProfileFilter.Posts, { onFilter(ProfileFilter.Posts) }) { ProfileIco.GridTab(it) }
            FilterTab(filter == ProfileFilter.Private, { onFilter(ProfileFilter.Private) }) { ProfileIco.LockTab(it) }
            FilterTab(filter == ProfileFilter.Saved, { onFilter(ProfileFilter.Saved) }) { ProfileIco.SaveTab(it) }
            FilterTab(filter == ProfileFilter.Liked, { onFilter(ProfileFilter.Liked) }) { ProfileIco.HeartTab(it) }
        }

        if (filter == ProfileFilter.Posts) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(ProfileTokens.Bg)
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                SortChip(copy.t(Copy.ProfileLatest), sort == ProfileSort.Latest) { onSort(ProfileSort.Latest) }
                SortChip(copy.t(Copy.ProfilePopular), sort == ProfileSort.Popular) { onSort(ProfileSort.Popular) }
            }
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
    onActions: () -> Unit,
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
            .combinedClickable(
                indication = null,
                interactionSource = remember { MutableInteractionSource() },
                onLongClick = onActions,
                onClick = onOpen,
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

@Composable
private fun RowScope.Stat(value: String, label: String, onClick: () -> Unit) {
    Column(
        modifier = Modifier
            .weight(1f)
            .clip(RoundedCornerShape(rdp(12)))
            .pressable(onClick = onClick)
            .padding(vertical = rdp(8)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 17f)
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1)
    }
}

/** One gradient money card: label over the balance, the glyph in a frosted disc. */
@Composable
private fun RowScope.Wallet(
    value: String,
    label: String,
    from: Color,
    to: Color,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        modifier = Modifier
            .weight(1f)
            .clip(RoundedCornerShape(rdp(18)))
            .background(Brush.linearGradient(listOf(from, to)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(13)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            XaniText(label, Type.LabelBold, color = Color.White.copy(alpha = 0.92f), fontSizeOverride = 12f)
            XaniText(
                value,
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 18f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = rdp(2)),
            )
        }
        Box(
            modifier = Modifier
                .size(rdp(34))
                .clip(CircleShape)
                .background(Color.White.copy(alpha = 0.26f)),
            contentAlignment = Alignment.Center,
        ) { icon() }
    }
}

@Composable
private fun Pill(label: String, modifier: Modifier, onClick: () -> Unit, leading: (@Composable () -> Unit)? = null) {
    Row(
        modifier = modifier
            .height(rdp(38))
            .clip(RoundedCornerShape(rdp(10)))
            .background(MeLook.Card)
            .border(rdp(1), MeLook.CardLine, RoundedCornerShape(rdp(10)))
            .pressable(onClick = onClick),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.Center,
    ) {
        if (leading != null) {
            leading()
            Spacer(Modifier.width(rdp(5)))
        }
        XaniText(label, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
    }
}

@Composable
private fun RowScope.FilterTab(
    selected: Boolean,
    onClick: () -> Unit,
    icon: @Composable (Color) -> Unit,
) {
    val tint = if (selected) ProfileTokens.Accent else ProfileTokens.Muted
    Box(
        modifier = Modifier
            .weight(1f)
            .height(rdp(40))
            .pressable(role = Role.Tab, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            icon(tint)
            Box(
                Modifier
                    .padding(top = rdp(6))
                    .height(rdp(2))
                    .fillMaxWidth()
                    .background(if (selected) ProfileTokens.Accent else Color.Transparent),
            )
        }
    }
}

@Composable
private fun SortChip(label: String, selected: Boolean, onClick: () -> Unit) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(if (selected) ProfileTokens.AccentSoft else Color.Transparent)
            .border(
                rdp(1),
                if (selected) ProfileTokens.Accent else ProfileTokens.BorderStrong,
                RoundedCornerShape(rdp(20)),
            )
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(4)),
    ) {
        XaniText(
            label,
            Type.LabelBold,
            color = if (selected) ProfileTokens.AccentDeep else ProfileTokens.Sub,
            fontSizeOverride = 12f,
        )
    }
}

@Composable
private fun Hit(onClick: () -> Unit, content: @Composable () -> Unit) {
    Box(
        Modifier
            .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
            .pressable(onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { content() }
}

/**
 * The Me-home reskin palette (reference sheet): blush ground, white cards,
 * fruit-gradient money. Local to this screen on purpose — every other profile
 * surface keeps reading [ProfileTokens], so nothing else re-themes.
 */
private object MeLook {
    val Ground = Color(0xFFFBF1F4)
    val Card = Color.White
    val CardLine = Color(0xFFF4E3E9)
    val CoinsA = Color(0xFFFFC53D)
    val CoinsB = Color(0xFFFF9100)
    val BeansA = Color(0xFFFF5E8E)
    val BeansB = Color(0xFFFF2D73)
}
