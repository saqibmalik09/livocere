package app.xani.feature.home

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.pager.VerticalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.device.DeviceClass
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

@Composable
internal fun FeedPager(
    posts: List<FeedPost>,
    active: Boolean,
    device: DeviceClass,
    reduceMotion: Boolean,
    liked: Set<Int>,
    saved: Set<Int>,
    followed: Set<String>,
    muted: Boolean,
    onLike: (Int) -> Unit,
    onSave: (Int) -> Unit,
    onFollow: (String) -> Unit,
    onPage: (Int) -> Unit,
) {
    val bottom = LocalFeedBottomReserve.current
    val pagerState = rememberPagerState(pageCount = { posts.size })

    LaunchedEffect(posts) {
        val safe = pagerState.currentPage.coerceIn(0, (posts.size - 1).coerceAtLeast(0))
        if (safe != pagerState.currentPage) pagerState.scrollToPage(safe)
        onPage(safe)
    }
    LaunchedEffect(pagerState.settledPage) {
        onPage(pagerState.settledPage)
    }

    VerticalPager(
        state = pagerState,
        modifier = Modifier.fillMaxSize(),
        beyondViewportPageCount = if (active) device.pagerNeighbours else 0,
        userScrollEnabled = active,
        key = { posts[it].id },
    ) { page ->
        val post = posts[page]
        FeedPage(
            post = post,
            liked = post.id in liked,
            saved = post.id in saved,
            followed = post.creator.handle in followed,
            spin = active && !muted && !reduceMotion && device != DeviceClass.Low,
            bottomReserve = bottom,
            onLike = { onLike(post.id) },
            onSave = { onSave(post.id) },
            onFollow = { onFollow(post.creator.handle) },
        )
    }
}

@Composable
private fun FeedPage(
    post: FeedPost,
    liked: Boolean,
    saved: Boolean,
    followed: Boolean,
    spin: Boolean,
    bottomReserve: androidx.compose.ui.unit.Dp,
    onLike: () -> Unit,
    onSave: () -> Unit,
    onFollow: () -> Unit,
) {
    val heartScale by animateFloatAsState(
        targetValue = if (liked) 1.14f else 1f,
        animationSpec = tween(160),
        label = "heart",
    )

    Box(
        Modifier
            .fillMaxSize()
            .pointerInput(post.id) {
                detectTapGestures(onDoubleTap = { onLike() })
            },
    ) {
        Poster(post)
        Box(
            Modifier
                .fillMaxWidth()
                .height(rdp(180))
                .align(Alignment.TopCenter)
                .drawWithCache {
                    val brush = Brush.verticalGradient(
                        colors = listOf(Color.Black.copy(alpha = 0.72f), Color.Transparent),
                    )
                    onDrawBehind { drawRect(brush) }
                },
        )
        Box(
            Modifier
                .fillMaxWidth()
                .height(rdp(340))
                .align(Alignment.BottomCenter)
                .drawWithCache {
                    val brush = Brush.verticalGradient(
                        colors = listOf(Color.Transparent, Color.Black.copy(alpha = 0.4f), Color.Black.copy(alpha = 0.88f)),
                    )
                    onDrawBehind { drawRect(brush) }
                },
        )

        Column(
            modifier = Modifier
                .align(Alignment.BottomEnd)
                .padding(end = rdp(10), bottom = bottomReserve + rdp(24)),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(rdp(20)),
        ) {
            Box(Modifier.padding(bottom = rdp(4))) {
                Box(
                    modifier = Modifier
                        .size(rdp(48))
                        .clip(CircleShape)
                        .background(Color(post.creator.color))
                        .border(rdp(2), Color.White, CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        text = post.creator.initials,
                        style = Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 15f,
                    )
                }
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .offset(y = rdp(8))
                        .size(rdp(20))
                        .clip(CircleShape)
                        .background(if (followed) Dark.Primary else Dark.Accent)
                        .border(rdp(2), Color.Black, CircleShape)
                        .pressable(pressedScale = 0.9f, onClick = onFollow),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        text = if (followed) "✓" else "+",
                        style = Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 11f,
                    )
                }
            }

            Action(
                label = post.likes,
                active = liked,
                activeColor = Dark.Accent,
                onClick = onLike,
            ) {
                Box(Modifier.graphicsLayer { scaleX = heartScale; scaleY = heartScale }) {
                    HeartIcon(liked)
                }
            }
            Action(label = post.comments, onClick = { }) { CommentIcon() }
            Action(
                label = post.saves,
                active = saved,
                activeColor = Color(0xFFFBBF24),
                onClick = onSave,
            ) { BookmarkIcon(saved) }
            Action(label = post.shares, onClick = { }) { ShareIcon() }

            Disc(spin = spin, seed = post.creator.color)
        }

        Column(
            modifier = Modifier
                .align(Alignment.BottomStart)
                .fillMaxWidth()
                .padding(start = rdp(14), end = rdp(68), bottom = bottomReserve + rdp(10)),
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                XaniText(
                    text = post.creator.handle,
                    style = Type.LabelBold.copy(
                        shadow = Shadow(Color.Black.copy(alpha = 0.5f), Offset(0f, 1f), 4f),
                    ),
                    color = Color.White,
                    fontSizeOverride = 15f,
                )
                if (post.creator.verified) VerifiedBadge()
            }
            val caption = remember(post.description) {
                if (post.description.length > 90) post.description.take(90) + "…" else post.description
            }
            XaniText(
                text = caption,
                style = Type.Caption,
                color = Color.White.copy(alpha = 0.88f),
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = rdp(5), bottom = rdp(10)),
            )
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                SoundGlyph()
                XaniText(
                    text = post.sound,
                    style = Type.Label,
                    color = Color.White.copy(alpha = 0.75f),
                    fontSizeOverride = 12f,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f, fill = false),
                )
            }
        }
    }
}

@Composable
private fun Poster(post: FeedPost) {
    val color = Color(post.creator.color)
    Box(
        Modifier
            .fillMaxSize()
            .drawWithCache {
                val brush = Brush.linearGradient(
                    colors = listOf(color.copy(alpha = 0.85f), Color.Black, color.copy(alpha = 0.45f)),
                    start = Offset.Zero,
                    end = Offset(size.width, size.height),
                )
                onDrawBehind { drawRect(brush) }
            },
        contentAlignment = Alignment.Center,
    ) {
        XaniText(
            text = post.creator.initials,
            style = Type.Wordmark,
            color = Color.White.copy(alpha = 0.18f),
            fontSizeOverride = 96f,
        )
    }
}

@Composable
private fun Action(
    label: String,
    active: Boolean = false,
    activeColor: Color = Color.White,
    onClick: () -> Unit,
    icon: @Composable () -> Unit,
) {
    Column(
        modifier = Modifier
            .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
            .pressable(pressedScale = 0.92f, onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(rdp(4)),
    ) {
        icon()
        XaniText(
            text = label,
            style = Type.LabelBold,
            color = if (active) activeColor else Color.White,
            fontSizeOverride = 12f,
        )
    }
}

@Composable
private fun Disc(spin: Boolean, seed: Long) {
    val angle = if (spin) {
        val t = rememberInfiniteTransition(label = "disc")
        t.animateFloat(
            initialValue = 0f,
            targetValue = 360f,
            animationSpec = infiniteRepeatable(tween(8000, easing = LinearEasing)),
            label = "spin",
        ).value
    } else {
        0f
    }
    Box(
        modifier = Modifier
            .size(rdp(46))
            .graphicsLayer { rotationZ = angle }
            .clip(CircleShape)
            .background(
                Brush.linearGradient(listOf(Color(0xFF1A1A2E), Color(seed))),
            )
            .border(rdp(3), Color.White.copy(alpha = 0.12f), CircleShape),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .size(rdp(14))
                .clip(CircleShape)
                .background(Color(0xFF0D0D1A))
                .border(rdp(2), Color.White.copy(alpha = 0.25f), CircleShape),
        )
    }
}

@Composable
private fun HeartIcon(liked: Boolean) {
    val color = if (liked) Dark.Accent else Color.White
    VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M16 27S5 20 5 12.5C5 9.4 7.5 7 10.5 7c1.8 0 3.5.9 4.6 2.3a2 2 0 002.8 0C18.5 8 20.2 7 22 7c3 0 5.5 2.4 5.5 5.5C27.5 20 16 27 16 27z",
                if (liked) fill(color) else stroke(color, 1.8f),
            ),
        ),
        viewport = 32f,
        modifier = Modifier.size(rdp(32)),
    )
}

@Composable
private fun CommentIcon() {
    VectorCanvas(
        shapes = listOf(VShape.D("M4 4h22v18H17l-4 4-4-4H4V4z", stroke(Color.White, 1.8f))),
        viewport = 30f,
        modifier = Modifier.size(rdp(30)),
    )
}

@Composable
private fun BookmarkIcon(saved: Boolean) {
    val color = if (saved) Color(0xFFFBBF24) else Color.White
    VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M3 3h20v24l-10-7L3 27V3z",
                if (saved) fill(color) else stroke(color, 1.8f),
            ),
        ),
        viewport = 26f,
        modifier = Modifier.size(rdp(26), rdp(30)),
    )
}

@Composable
private fun ShareIcon() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(20f, 5f, 3f, stroke(Color.White, 1.8f)),
            VShape.Circle(6f, 14f, 3f, stroke(Color.White, 1.8f)),
            VShape.Circle(20f, 23f, 3f, stroke(Color.White, 1.8f)),
            VShape.D("M9 12.5l8-6M9 15.5l8 6", stroke(Color.White, 1.8f)),
        ),
        viewport = 28f,
        modifier = Modifier.size(rdp(28)),
    )
}

@Composable
private fun VerifiedBadge() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(7f, 7f, 7f, fill(Dark.Primary)),
            VShape.D("M4 7l2 2 4-4", stroke(Color.White, 1.6f)),
        ),
        viewport = 14f,
        modifier = Modifier.size(rdp(14)),
    )
}

@Composable
private fun SoundGlyph() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(7f, 7f, 5f, stroke(Color.White.copy(alpha = 0.7f), 1.2f)),
            VShape.Circle(7f, 7f, 2f, fill(Color.White.copy(alpha = 0.7f))),
        ),
        viewport = 14f,
        modifier = Modifier.size(rdp(14)),
    )
}

@Composable
internal fun MuteButton(
    muted: Boolean,
    onToggle: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .size(rdp(34))
            .clip(CircleShape)
            .background(Color.Black.copy(alpha = 0.45f))
            .pressable(pressedScale = 0.92f, onClick = onToggle),
        contentAlignment = Alignment.Center,
    ) {
        if (muted) {
            VectorCanvas(
                shapes = listOf(
                    VShape.D("M8 2.5L4 6H1v4h3l4 3.5V2.5z", stroke(Color.White, 1.4f)),
                    VShape.D("M12 5L15 11M15 5L12 11", stroke(Color.White, 1.4f)),
                ),
                viewport = 16f,
                modifier = Modifier.size(rdp(16)),
            )
        } else {
            VectorCanvas(
                shapes = listOf(
                    VShape.D("M8 2.5L4 6H1v4h3l4 3.5V2.5z", stroke(Color.White, 1.4f)),
                    VShape.D(
                        "M11 5.5C12 6.5 12.5 7.2 12.5 8s-.5 1.5-1.5 2.5M13 3.5C15 5.5 15.5 6.7 15.5 8S15 10.5 13 12.5",
                        stroke(Color.White, 1.4f),
                    ),
                ),
                viewport = 16f,
                modifier = Modifier.size(rdp(16)),
            )
        }
    }
}

@Composable
internal fun PageDots(
    count: Int,
    index: Int,
    modifier: Modifier = Modifier,
) {
    if (count <= 1) return
    Column(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(rdp(4)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        repeat(count) { i ->
            Box(
                Modifier
                    .size(width = rdp(3), height = if (i == index) rdp(16) else rdp(4))
                    .clip(CircleShape)
                    .background(if (i == index) Color.White else Color.White.copy(alpha = 0.3f)),
            )
        }
    }
}
