package app.xani.feature.profile

import androidx.activity.compose.BackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import app.xani.core.device.DeviceClass
import app.xani.core.media.RemoteImage
import app.xani.core.net.CallEvent
import app.xani.core.net.LiveFeed
import app.xani.core.net.MediaConfig
import app.xani.core.net.Perm
import app.xani.core.net.PersonData
import app.xani.core.net.PostData
import app.xani.core.net.Xani
import app.xani.core.net.can
import app.xani.feature.home.FeedRepo
import app.xani.feature.gift.GiftingPanel
import app.xani.feature.home.PostViewer
import app.xani.feature.inbox.InboxController
import app.xani.feature.notify.PushRouter
import app.xani.feature.social.AvatarFrame
import app.xani.feature.social.FollowStore
import app.xani.feature.social.LevelMark
import app.xani.feature.social.NameBadge
import app.xani.feature.social.PersonRouter
import app.xani.feature.social.RoleTitlesMark
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch

/**
 * Somebody else's profile.
 *
 * It is the profile screen the owner sees, minus everything only an owner may
 * do: no edit, no settings drawer, no wallet, no private tab, no camera badge
 * on the picture. What stays is what makes a profile worth opening — the
 * picture, the status card, the name and handle, the follow counts, the about
 * text and the public grid — plus the two things only a visitor needs: Follow
 * and Message.
 *
 * Opening it is what records a profile visit (see `?visit=1` on the read), so
 * the owner's visit counter and their "who viewed me" list are fed by the same
 * request that paints this screen.
 */
@Composable
fun PersonProfileScreen(
    userId: Long,
    copy: Copy,
    device: DeviceClass,
    onClose: () -> Unit,
) {
    val slide = remember { Animatable(1f) }
    val scope = rememberCoroutineScope()

    var person by remember(userId) { mutableStateOf<PersonData?>(null) }
    var missing by remember(userId) { mutableStateOf(false) }
    var posts by remember(userId) { mutableStateOf<List<ProfilePost>>(emptyList()) }
    var raw by remember(userId) { mutableStateOf<Map<Long, PostData>>(emptyMap()) }
    var cursor by remember(userId) { mutableStateOf("") }
    var loadingPosts by remember(userId) { mutableStateOf(false) }
    var loadedPosts by remember(userId) { mutableStateOf(false) }
    var viewing by remember(userId) { mutableStateOf<PostData?>(null) }
    /** The picture, opened big — a circle in the middle, not a full-width sheet. */
    var pictureOpen by remember(userId) { mutableStateOf(false) }
    /** 0 posts grid, 1 gifting record. */
    var tab by remember(userId) { mutableIntStateOf(0) }
    /** The account id was just put on the clipboard; shows the same strip the owner's profile uses. */
    var copied by remember(userId) { mutableStateOf(false) }

    LaunchedEffect(Unit) { slide.animateTo(0f, tween(260, easing = FastOutSlowInEasing)) }

    LaunchedEffect(copied) {
        if (!copied) return@LaunchedEffect
        kotlinx.coroutines.delay(1800)
        copied = false
    }

    // The read that both paints the header and counts the visit.
    LaunchedEffect(userId) {
        val r = Xani.people.get(userId, visit = true)
        val hit = r.value
        if (hit == null) {
            missing = !r.isTransport && !r.isSessionExpired
            return@LaunchedEffect
        }
        FollowStore.learn(listOf(hit))
        person = hit
    }

    suspend fun fetchPosts(before: Long) {
        if (loadingPosts) return
        loadingPosts = true
        val page = Xani.media.byUser(userId, before = before).value
        if (page != null) {
            val cells = page.items.map(::personCell)
            posts = if (before == 0L) cells else posts + cells.filterNot { c -> posts.any { it.id == c.id } }
            raw = raw + page.items.associateBy { it.id }
            cursor = page.next
            loadedPosts = true
        }
        loadingPosts = false
    }
    LaunchedEffect(userId) { fetchPosts(0L) }

    BackHandler {
        when {
            pictureOpen -> pictureOpen = false
            viewing != null -> viewing = null
            else -> onClose()
        }
    }

    val relations by FollowStore.relations.collectAsState()
    val relation = relations[userId]
    val following = relation?.following ?: person?.following ?: false
    val followers = relation?.followers?.takeIf { it >= 0 } ?: person?.followers ?: 0
    val display = person?.fullName?.ifBlank { person?.username.orEmpty() }.orEmpty()
    val handle = person?.username?.let { "@$it" }.orEmpty()
    // Watching a live is a permission; without it the badge stays hidden even
    // if the profile payload names a room. Fail closed: 0 means draw nothing.
    val canLive = can(Perm.LiveView)
    var liveRoomId by remember(userId) { mutableLongStateOf(0L) }
    LaunchedEffect(userId, person?.liveRoomId, canLive) {
        if (!canLive) {
            liveRoomId = 0L
            return@LaunchedEffect
        }
        var current = person?.liveRoomId ?: 0L
        liveRoomId = current
        LiveFeed.call.collect { e ->
            when (e) {
                is CallEvent.LiveEnded -> if (e.roomId == current && current > 0L) {
                    current = 0L
                    liveRoomId = 0L
                }
                is CallEvent.LiveDirectory -> if (e.room.hostId == userId) {
                    current = if (e.op == "remove" || !e.room.live) 0L else e.room.id
                    liveRoomId = current
                }
                else -> Unit
            }
        }
    }
    val liveNow = canLive && liveRoomId > 0L && userId != ProfileStore.currentUserId

    Box(
        Modifier
            .fillMaxSize()
            .graphicsLayer { translationY = size.height * slide.value }
            .background(ProfileTokens.Bg),
    ) {
        LazyVerticalGrid(
            columns = GridCells.Fixed(3),
            modifier = Modifier.fillMaxSize().statusBarsPadding(),
            contentPadding = PaddingValues(bottom = rdp(28)),
            horizontalArrangement = Arrangement.spacedBy(rdp(2)),
            verticalArrangement = Arrangement.spacedBy(rdp(2)),
        ) {
            item(span = { GridItemSpan(3) }, key = "header") {
                Column(Modifier.fillMaxWidth()) {
                    Row(
                        Modifier.fillMaxWidth().padding(start = rdp(14), end = rdp(20), top = rdp(12)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(
                            Modifier.size(rdp(36)).clip(CircleShape).pressable(onClick = onClose),
                            contentAlignment = Alignment.Center,
                        ) { ProfileIco.Back(ProfileTokens.Text, rdp(20)) }
                        Spacer(Modifier.weight(1f))
                        XaniText(handle, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f)
                        Spacer(Modifier.weight(1f))
                        Box(Modifier.size(rdp(36)))
                    }

                    Column(
                        Modifier.fillMaxWidth().padding(start = rdp(24), end = rdp(24), top = rdp(18)),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Box(Modifier.padding(bottom = rdp(if (liveNow) 10 else 0))) {
                            // A worn frame is drawn a third wider than the face
                            // and is the ring itself: the slot grows to hold it
                            // and the flat ring steps aside, so nothing clips.
                            val framed = person?.frameUrl?.isNotEmpty() == true
                            Box(
                                Modifier
                                    .size(rdp(if (framed) 116 else 90))
                                    .then(
                                        if (framed) Modifier
                                        else if (liveNow) Modifier.background(Color(0xFFEC4899), CircleShape).padding(rdp(3))
                                        else Modifier.background(ProfileTokens.AvatarRing, CircleShape).padding(rdp(3)),
                                    ),
                                contentAlignment = Alignment.Center,
                            ) {
                                // Hold to see the picture big, as every profile
                                // the user already knows behaves.
                                PersonPicture(
                                    person = person,
                                    size = rdp(84),
                                    modifier = Modifier.combinedClickable(
                                        indication = null,
                                        interactionSource = remember { MutableInteractionSource() },
                                        onLongClick = { pictureOpen = true },
                                        onClick = {
                                            if (liveNow) PushRouter.requestLive(liveRoomId) else pictureOpen = true
                                        },
                                    ),
                                )
                            }
                            person?.status?.takeIf { it.isNotBlank() }?.let { status ->
                                ReadOnlyStatus(
                                    text = status,
                                    modifier = Modifier.align(Alignment.TopCenter).offset(y = (-32).dp),
                                )
                            }
                            if (liveNow) {
                                PersonLiveBadge(
                                    label = copy.t(
                                        if (person?.liveKind == "audio") Copy.LivePartyBadge else Copy.LiveBadge,
                                    ),
                                    modifier = Modifier
                                        .align(Alignment.BottomCenter)
                                        .offset(y = rdp(6))
                                        .zIndex(1f),
                                    onClick = { PushRouter.requestLive(liveRoomId) },
                                )
                            }
                        }

                        Row(
                            Modifier.padding(top = rdp(12)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(6)),
                        ) {
                            person?.takeIf { it.badgeUrl.isNotEmpty() }?.let { p ->
                                NameBadge(p.badgeUrl, p.badgeMime, rdp(20))
                            }
                            XaniText(
                                display.ifBlank { copy.t(Copy.ProfileName) },
                                Type.LabelBold,
                                color = ProfileTokens.Text,
                                fontSizeOverride = 20f,
                            )
                            // Badge = face-verified identity only; the server's
                            // `verified` field is email verification and does
                            // not earn the check.
                            if (person?.faceVerified == true) ProfileIco.Verified(rdp(16))
                            LevelMark(person?.senderLevel, rdp(20))
                            LevelMark(person?.receiverLevel, rdp(20))
                        }
                        // The handle, copyable on its own: it is the thing a
                        // visitor is asked for to find this person again.
                        CopyableHandle(
                            copy = copy,
                            username = person?.username.orEmpty(),
                            onCopied = { copied = true },
                            modifier = Modifier.padding(top = rdp(4)),
                        )
                        // The account number, copyable — the same pill and the
                        // same one tap as on the owner's own profile, so the id
                        // people trade (support, gifting, invites) is never
                        // something they have to read off the screen.
                        CopyableUserId(
                            copy = copy,
                            userId = userId,
                            onCopied = { copied = true },
                            modifier = Modifier.padding(top = rdp(6)),
                        )
                        RoleTitlesMark(person?.roleTitles.orEmpty(), dark = false)

                        if (liveNow) {
                            val liveTitle = person?.liveTitle.orEmpty().ifBlank { copy.t(Copy.LiveNow) }
                            val liveLabel = copy.t(
                                if (person?.liveKind == "audio") Copy.LivePartyBadge else Copy.LiveBadge,
                            )
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .padding(top = rdp(10))
                                    .clip(RoundedCornerShape(rdp(12)))
                                    .background(Color(0x1FEC4899))
                                    .border(rdp(1), Color(0x73EC4899), RoundedCornerShape(rdp(12)))
                                    .pressable(pressedScale = 0.98f, onClick = { PushRouter.requestLive(liveRoomId) })
                                    .padding(horizontal = rdp(12), vertical = rdp(8)),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                            ) {
                                PersonLiveBadge(label = liveLabel, onClick = { PushRouter.requestLive(liveRoomId) })
                                XaniText(
                                    liveTitle,
                                    Type.LabelBold,
                                    color = ProfileTokens.Text,
                                    fontSizeOverride = 13f,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                            }
                        }

                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(top = rdp(12))
                                .border(rdp(1), ProfileTokens.Border, RoundedCornerShape(0)),
                        ) {
                            PersonStat(
                                value = compact((person?.followingCount ?: 0).toLong()),
                                label = copy.t(Copy.ProfileFollowing),
                                divider = true,
                            )
                            PersonStat(
                                value = compact(followers.toLong()),
                                label = copy.t(Copy.ProfileFollowers),
                                divider = true,
                            )
                            PersonStat(
                                value = compact(posts.size.toLong()) + if (cursor.isNotEmpty()) "+" else "",
                                label = copy.t(Copy.ProfilePosts),
                                divider = false,
                            )
                        }

                        person?.bio?.takeIf { it.isNotBlank() }?.let { bio ->
                            Box(
                                Modifier
                                    .fillMaxWidth()
                                    .padding(top = rdp(10))
                                    .clip(RoundedCornerShape(rdp(12)))
                                    .background(ProfileTokens.Bg2)
                                    .border(rdp(1), ProfileTokens.Border, RoundedCornerShape(rdp(12)))
                                    .padding(horizontal = rdp(14), vertical = rdp(10)),
                            ) {
                                XaniText(bio, Type.Caption, color = ProfileTokens.Sub)
                            }
                        }

                        // Lifetime gifting, both directions; a tap opens the record below.
                        Row(
                            Modifier.fillMaxWidth().padding(top = rdp(10)),
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                        ) {
                            GiftTotalCard(
                                label = copy.t(Copy.ProfileSending),
                                value = compact(person?.sentCoins ?: 0L),
                                modifier = Modifier.weight(1f),
                                onClick = { tab = 1 },
                            ) { ProfileIco.Coin(Color(0xFFF59E0B), rdp(18)) }
                            GiftTotalCard(
                                label = copy.t(Copy.ProfileReceiving),
                                value = compact(person?.receivedCoins ?: 0L),
                                modifier = Modifier.weight(1f),
                                onClick = { tab = 1 },
                            ) { ProfileIco.Coin(ProfileTokens.AccentDeep, rdp(18)) }
                        }

                        // Follow and Message: one height, one shape, half the row each.
                        Row(
                            Modifier.fillMaxWidth().padding(top = rdp(12), bottom = rdp(4)),
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            val followsYou = person?.followsYou ?: false
                            val shape = RoundedCornerShape(rdp(12))
                            Box(
                                Modifier
                                    .weight(1f)
                                    .height(rdp(42))
                                    .clip(shape)
                                    .then(
                                        if (following) Modifier
                                            .background(ProfileTokens.Bg2)
                                            .border(rdp(1), ProfileTokens.BorderStrong, shape)
                                        else Modifier.background(Brush.linearGradient(listOf(ProfileTokens.Accent, ProfileTokens.AccentDeep))),
                                    )
                                    .pressable(onClick = { FollowStore.set(userId, !following) }),
                                contentAlignment = Alignment.Center,
                            ) {
                                XaniText(
                                    when {
                                        following -> copy.t(Copy.ProfileFollowingBtn)
                                        followsYou -> copy.t(Copy.ProfileFollowBack)
                                        else -> copy.t(Copy.ProfileFollow)
                                    },
                                    Type.LabelBold,
                                    color = if (following) ProfileTokens.Text else Color.White,
                                    fontSizeOverride = 14f,
                                )
                            }
                            // Messaging is a permission: no chat, no button —
                            // Follow then takes the whole row.
                            if (can(Perm.Chat)) {
                                Box(
                                    Modifier
                                        .weight(1f)
                                        .height(rdp(42))
                                        .clip(shape)
                                        .background(Color(0xFF2563EB))
                                        .pressable(onClick = {
                                            person?.let {
                                                InboxController.shared.requestChat(it)
                                                PersonRouter.clear()
                                            }
                                        }),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    XaniText(
                                        copy.t(Copy.ProfileMessage),
                                        Type.LabelBold,
                                        color = Color.White,
                                        fontSizeOverride = 14f,
                                    )
                                }
                            }
                        }
                    }

                    // Posts · Gifting: the grid, or their gift record (received;
                    // the panel honours their privacy setting).
                    Row(
                        Modifier.fillMaxWidth().padding(top = rdp(14)),
                    ) {
                        ProfileTab(copy.t(Copy.ProfilePosts), tab == 0, Modifier.weight(1f)) { tab = 0 }
                        ProfileTab(copy.t(Copy.GiftingTabGifting), tab == 1, Modifier.weight(1f)) { tab = 1 }
                    }
                    Box(Modifier.fillMaxWidth().height(rdp(1)).background(ProfileTokens.Border))
                }
            }

            if (tab == 1) {
                item(span = { GridItemSpan(3) }, key = "gifting") {
                    GiftingPanel(
                        userId = userId,
                        copy = copy,
                        dark = false,
                        modifier = Modifier.padding(top = rdp(8)),
                    )
                }
            }

            if (tab == 0 && posts.isEmpty() && (loadedPosts || missing)) {
                item(span = { GridItemSpan(3) }, key = "empty") {
                    XaniText(
                        copy.t(Copy.ProfileNoPostsYet),
                        Type.Caption,
                        color = ProfileTokens.Muted,
                        align = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(vertical = rdp(40)),
                    )
                }
            }

            if (tab == 0) items(posts, key = { it.id }) { post ->
                if (post.id == posts.lastOrNull()?.id && cursor.isNotEmpty()) {
                    LaunchedEffect(post.id) { scope.launch { fetchPosts(cursor.toLongOrNull() ?: 0L) } }
                }
                PersonPostCell(
                    post = post,
                    device = device,
                    onOpen = { raw[post.id]?.let { viewing = it } },
                )
            }
        }

        viewing?.let { post ->
            PostViewer(post = post, device = device, copy = copy, onClose = { viewing = null })
        }

        if (pictureOpen) {
            PicturePane(person = person, onClose = { pictureOpen = false })
        }

        if (copied) {
            Box(
                Modifier
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .padding(bottom = rdp(24))
                    .clip(RoundedCornerShape(rdp(20)))
                    .background(Color(0xE6111111))
                    .padding(horizontal = rdp(16), vertical = rdp(8)),
            ) {
                XaniText(copy.t(Copy.ProfileCopied), Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
            }
        }
    }
}

/** LIVE chip on somebody else's avatar: tap opens that host's room. Hidden when not live. */
@Composable
private fun PersonLiveBadge(
    label: String,
    modifier: Modifier = Modifier,
    onClick: () -> Unit,
) {
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(8)))
            .background(Color(0xE6EC4899))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(8), vertical = rdp(3)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
    ) {
        Box(Modifier.size(rdp(5)).clip(CircleShape).background(Color.White.copy(alpha = 0.9f)))
        XaniText(label, Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
    }
}

/** The person's picture, with their initials underneath it as the fallback. */
@Composable
private fun PersonPicture(
    person: PersonData?,
    size: Dp,
    modifier: Modifier = Modifier,
) {
    val url = MediaConfig.avatarUrl(person?.avatarUrl)
    val name = person?.fullName?.ifBlank { person.username }.orEmpty()
    Box(modifier.size(size), contentAlignment = Alignment.Center) {
        Box(
            Modifier
                .size(size)
                .clip(CircleShape)
                .background(Brush.linearGradient(listOf(ProfileTokens.Accent, ProfileTokens.AccentDeep))),
            contentAlignment = Alignment.Center,
        ) {
            if (url.isNotEmpty()) {
                RemoteImage(url = url, modifier = Modifier.fillMaxSize(), maxEdge = 512, fallback = Color.Transparent)
            } else {
                XaniText(
                    FeedRepo.initials(name.ifBlank { "?" }),
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = size.value * 0.34f,
                )
            }
        }
        // Their frame, from the profile read (or whatever surface saw it last).
        if (person != null && person.frameUrl.isNotEmpty()) {
            AvatarFrame(person.frameUrl, person.frameMime, size)
        }
    }
}

/**
 * The picture, large. A circle centred on a dimmed screen rather than a
 * full-width image: an avatar is a circle everywhere else in the app, and
 * stretching it edge to edge would show a crop nobody chose.
 */
@Composable
private fun PicturePane(person: PersonData?, onClose: () -> Unit) {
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
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Box(Modifier.graphicsLayer { scaleX = grow.value; scaleY = grow.value }) {
                PersonPicture(person = person, size = rdp(240))
            }
            XaniText(
                person?.username?.let { "@$it" }.orEmpty(),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 15f,
                modifier = Modifier.padding(top = rdp(18)),
            )
        }
    }
}

/** The status card as a visitor sees it: the same bubble, with nothing to tap. */
@Composable
private fun ReadOnlyStatus(text: String, modifier: Modifier = Modifier) {
    Column(modifier = modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            Modifier
                .sizeIn(maxWidth = rdp(200))
                .clip(RoundedCornerShape(rdp(14)))
                .background(ProfileTokens.Text)
                .padding(horizontal = rdp(12), vertical = rdp(7)),
        ) {
            XaniText(
                text,
                Type.Caption,
                color = Color.White,
                fontSizeOverride = 12f,
                align = TextAlign.Center,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Box(
            Modifier
                .size(rdp(10))
                .offset(y = (-3).dp)
                .drawWithCache {
                    val path = androidx.compose.ui.graphics.Path().apply {
                        moveTo(size.width / 2f, size.height)
                        lineTo(0f, 0f)
                        lineTo(size.width, 0f)
                        close()
                    }
                    onDrawBehind { drawPath(path, ProfileTokens.Text) }
                },
        )
    }
}

/** One gifting total: icon tile, the number, the direction under it. */
@Composable
private fun GiftTotalCard(
    label: String,
    value: String,
    modifier: Modifier,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(12)))
            .background(ProfileTokens.Bg2)
            .border(rdp(1), ProfileTokens.Border, RoundedCornerShape(rdp(12)))
            .pressable(pressedScale = 0.97f, onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg),
            contentAlignment = Alignment.Center,
        ) { icon() }
        Spacer(Modifier.width(rdp(10)))
        Column {
            XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f, maxLines = 1)
            XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1)
        }
    }
}

@Composable
private fun ProfileTab(label: String, selected: Boolean, modifier: Modifier, onClick: () -> Unit) {
    Column(
        modifier.pressable(pressedScale = 1f, onClick = onClick).padding(top = rdp(10)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(
            label,
            Type.LabelBold,
            color = if (selected) ProfileTokens.Text else ProfileTokens.Muted,
            fontSizeOverride = 14f,
        )
        Box(
            Modifier
                .padding(top = rdp(8))
                .width(rdp(36))
                .height(rdp(2))
                .background(if (selected) ProfileTokens.Text else Color.Transparent),
        )
    }
}

@Composable
private fun RowScope.PersonStat(value: String, label: String, divider: Boolean) {
    Column(
        Modifier
            .weight(1f)
            .then(if (divider) Modifier.border(rdp(1), ProfileTokens.Border, RoundedCornerShape(0)) else Modifier)
            .padding(vertical = rdp(10)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 18f)
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f)
    }
}

/** A tile on somebody else's grid: open it, nothing to edit. */
@Composable
private fun PersonPostCell(post: ProfilePost, device: DeviceClass, onOpen: () -> Unit) {
    val color = Color(post.color)
    Box(
        Modifier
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
            .pressable(pressedScale = 0.98f, onClick = onOpen),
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
        Row(
            Modifier.align(Alignment.BottomStart).padding(rdp(4)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(3)),
        ) {
            if (post.kind == "video") {
                ProfileIco.Play(Color.White, rdp(10))
                XaniText(post.views, Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
            } else {
                ProfileIco.HeartSmall(Color.White, rdp(10))
                XaniText(post.likes, Type.LabelBold, color = Color.White, fontSizeOverride = 10f)
            }
        }
    }
}

private fun personCell(p: PostData) = ProfilePost(
    id = p.id,
    color = FeedRepo.paletteFor(p.id),
    views = FeedRepo.compact(p.counts.views),
    rank = p.counts.likes.toFloat(),
    thumbUrl = MediaConfig.url(p.thumbKey),
    likes = FeedRepo.compact(p.counts.likes.toLong()),
    kind = p.kind,
    state = p.state,
    caption = p.caption,
    isPrivate = p.visibility == "private",
    isRestricted = p.isRestricted,
    durationMs = p.durationMs,
)
