package app.xani.feature.home

import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import app.xani.core.device.DeviceClass
import app.xani.core.device.rememberReduceMotion
import app.xani.core.net.AuthState
import app.xani.core.net.Xani
import app.xani.feature.gift.PostGiftSheet
import app.xani.feature.social.FollowStore
import app.xani.feature.social.PersonRouter
import app.xani.i18n.Copy

/** Full-screen surfaces the Feed tab can raise over the pager; mirrors [HomeOverlay]
 *  minus the Live-only members (Leaderboard, Mall), which this tab never reaches. */
private enum class FeedTabOverlay { None, Search, Comments, Sound, Gift }

/**
 * The Feed tab: For You / Following reels, on their own bottom-nav tab instead
 * of buried behind Home's retired lane switcher. Reuses [FeedRepo] (pagination,
 * likes, saves, comments, realtime counters) and the lane chrome in
 * [HomeScreen.kt] ([HomeTopBar], [EmptyFollowing], [EmptyFeed]) and [FeedPager]
 * exactly as Home already does — none of that is reimplemented here.
 *
 * [FeedRepo] is a singleton with exactly one "currently watched post" and one
 * "settled page" at a time, not a per-lane or per-screen state: the items list
 * itself is lane-agnostic (For You is the whole list; Following is a pure
 * client-side filter of the same list, same as in [HomeScreen]), so this
 * screen keeps its own local [lane] — independent of Home's — and only this
 * tab's pager drives [FeedRepo.onPage] / [FeedRepo.watchVisible] while it is
 * [active]. Home already stops doing the same the moment it goes inactive
 * ([FeedRepo.unwatch] below the `active` effect in [HomeScreen]), so only one
 * screen ever owns the realtime channel / settled-page bookkeeping at a time —
 * switching tabs back and forth cannot double-subscribe, strand pagination, or
 * leak a channel, the same guarantee Home already relies on today when the
 * user leaves it for Create/Inbox/Profile.
 */
@Composable
fun FeedScreen(
    active: Boolean,
    device: DeviceClass,
    copy: Copy,
    onImmersive: (Boolean) -> Unit = {},
) {
    val reduceMotion = rememberReduceMotion()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    // Independent of Home's own `lane`: two lanes only, For You default (Home
    // falls back to the same lane when Live is unavailable to an account).
    var lane by rememberSaveable { mutableStateOf(HomeLane.ForYou) }
    var muted by rememberSaveable { mutableStateOf(false) }
    var page by rememberSaveable { mutableIntStateOf(0) }
    var paused by remember { mutableStateOf(false) }
    var holding by remember { mutableStateOf(false) }
    var overlay by remember { mutableStateOf(FeedTabOverlay.None) }
    var overlayPost by remember { mutableStateOf<FeedPost?>(null) }
    var commentsClosing by remember { mutableStateOf(false) }

    // The comments sheet (and the gift sheet) own the bottom edge: the shell
    // drops the bottom nav while either is open, same as Home.
    LaunchedEffect(overlay) {
        onImmersive(overlay == FeedTabOverlay.Comments || overlay == FeedTabOverlay.Gift)
    }

    val commentsUp = overlay == FeedTabOverlay.Comments && !commentsClosing
    val cardScale by animateFloatAsState(
        targetValue = if (commentsUp) 0.40f else 1f,
        animationSpec = tween(if (commentsUp) 420 else 380, easing = FastOutSlowInEasing),
        label = "feedTabCommentShrink",
    )

    val feedState by FeedRepo.state.collectAsState()
    val authState by Xani.session.state.collectAsState()
    LaunchedEffect((authState as? AuthState.SignedIn)?.user?.id ?: 0L) {
        val user = (authState as? AuthState.SignedIn)?.user
        if (user == null) {
            if (authState is AuthState.SignedOut) FeedRepo.signedOut()
            return@LaunchedEffect
        }
        FeedRepo.signedIn(user.id)
        FeedRepo.ensureLoaded()
    }
    // This tab has no directory branch — only `active` gates the head read and
    // the realtime channel, same rule Home uses off its own directory.
    LaunchedEffect(active) {
        if (active) FeedRepo.ensureLoaded() else FeedRepo.unwatch()
    }

    val relations by FollowStore.relations.collectAsState()
    val followedSet = remember(feedState.items, relations) {
        feedState.items.asSequence()
            .filter { relations[it.authorId]?.following ?: it.following }
            .map { it.creator.handle }
            .toSet()
    }
    val posts: List<FeedPost> = when (lane) {
        HomeLane.Following -> remember(feedState.items, followedSet) {
            feedState.items.filter { it.creator.handle in followedSet }
        }
        else -> feedState.items
    }
    val likedSet = remember(posts) { posts.asSequence().filter { it.liked }.map { it.id }.toSet() }
    val savedSet = remember(posts) { posts.asSequence().filter { it.saved }.map { it.id }.toSet() }

    LaunchedEffect(active) {
        if (!active) {
            holding = false
            paused = false
        }
    }

    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black),
    ) {
        if (posts.isEmpty()) {
            when {
                lane == HomeLane.Following -> EmptyFollowing(copy)
                feedState.refreshing && !feedState.loaded -> Unit // black until the head lands (sub-second)
                else -> EmptyFeed(copy, offline = feedState.offline, onRetry = { FeedRepo.refresh() })
            }
        } else {
            Box(
                Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        scaleX = cardScale
                        scaleY = cardScale
                        transformOrigin = TransformOrigin(0.5f, 0f)
                    },
            ) {
                FeedPager(
                    posts = posts,
                    active = active && (overlay == FeedTabOverlay.None || overlay == FeedTabOverlay.Comments),
                    device = device,
                    reduceMotion = reduceMotion,
                    liked = likedSet,
                    saved = savedSet,
                    followed = followedSet,
                    muted = muted,
                    paused = paused,
                    holding = holding,
                    copy = copy,
                    onPauseToggle = { paused = !paused },
                    onHold = { holding = it },
                    onMute = { muted = !muted },
                    onLike = { id -> FeedRepo.toggleLike(id) },
                    onLikeOn = { id -> FeedRepo.likeOn(id) },
                    onSave = { id -> FeedRepo.toggleSave(id) },
                    onFollow = { handle ->
                        posts.firstOrNull { it.creator.handle == handle }?.let { p ->
                            FollowStore.set(p.authorId, p.creator.handle !in followedSet)
                        }
                    },
                    onPage = {
                        if (it != page) paused = false
                        page = it
                        if (lane == HomeLane.ForYou) FeedRepo.onPage(it)
                    },
                    onComments = { post ->
                        overlayPost = post
                        commentsClosing = false
                        overlay = FeedTabOverlay.Comments
                    },
                    onGift = { post ->
                        overlayPost = post
                        overlay = FeedTabOverlay.Gift
                    },
                    onShare = { post -> PostShare.share(context, scope, copy, post) },
                    onSound = { post ->
                        overlayPost = post
                        overlay = FeedTabOverlay.Sound
                    },
                    onOpenProfile = { post -> PersonRouter.open(post.authorId) },
                )
            }
        }

        // Lane switcher — drawn after the pager so it sits on top, same as the
        // directory's own search / leaderboard icon did before the retirement.
        HomeTopBar(
            lane = lane,
            showLive = false,
            onLane = { lane = it },
            onSearch = { overlay = FeedTabOverlay.Search },
            onLeaderboard = {}, // Unreachable: showLive = false means the icon is always search.
            copy = copy,
            modifier = Modifier.align(Alignment.TopCenter),
        )

        // Full-screen overlays
        when (overlay) {
            FeedTabOverlay.Search -> FeedSearchPage(copy = copy, onClose = { overlay = FeedTabOverlay.None })
            FeedTabOverlay.Comments -> overlayPost?.let { post ->
                val current = posts.firstOrNull { it.id == post.id } ?: post
                val allComments by FeedRepo.comments.collectAsState()
                FeedCommentsSheet(
                    post = current,
                    comments = allComments[post.id].orEmpty(),
                    copy = copy,
                    onSend = { body, parentId, imageKey -> FeedRepo.addComment(post.id, body, parentId, imageKey) },
                    onLikeComment = { commentId -> FeedRepo.toggleCommentLike(post.id, commentId) },
                    onLoadMore = { FeedRepo.loadMoreComments(post.id) },
                    onSort = { order -> FeedRepo.loadComments(post.id, order) },
                    onClosing = { commentsClosing = true },
                    onClose = {
                        overlay = FeedTabOverlay.None
                        commentsClosing = false
                    },
                )
            }
            FeedTabOverlay.Sound -> overlayPost?.let { post ->
                FeedSoundPage(post = post, copy = copy, onClose = { overlay = FeedTabOverlay.None })
            }
            FeedTabOverlay.Gift -> overlayPost?.let { post ->
                PostGiftSheet(
                    postId = post.id,
                    creatorName = post.creator.name,
                    copy = copy,
                    onClose = { overlay = FeedTabOverlay.None },
                )
            }
            FeedTabOverlay.None -> Unit
        }
    }
}
