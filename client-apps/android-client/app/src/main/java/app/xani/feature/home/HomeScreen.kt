package app.xani.feature.home

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.xani.core.device.DeviceClass
import app.xani.core.device.rememberReduceMotion
import app.xani.core.isolate.LocalFeatureHost
import app.xani.core.result.Envelope
import app.xani.i18n.Copy
import app.xani.ui.components.SearchIcon
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.stroke

/**
 * For You / Following / Live. Cache-first: the first page is a typed seed so the
 * surface never opens on an error wall. Player pool is not allocated here — posters
 * are GPU gradients, so a 2 GB device can sit on this screen all day.
 */
@Composable
fun HomeScreen(
    active: Boolean,
    device: DeviceClass,
    copy: Copy,
) {
    val host = LocalFeatureHost.current
    val reduceMotion = rememberReduceMotion()

    var lane by rememberSaveable { mutableStateOf(HomeLane.ForYou) }
    var muted by rememberSaveable { mutableStateOf(false) }
    var page by rememberSaveable { mutableIntStateOf(0) }
    var liked by rememberSaveable { mutableStateOf(listOf<Int>()) }
    var saved by rememberSaveable { mutableStateOf(listOf<Int>()) }
    var followed by rememberSaveable {
        mutableStateOf(listOf("@maya_creates", "@leo_street"))
    }

    val likedSet = remember(liked) { liked.toSet() }
    val savedSet = remember(saved) { saved.toSet() }
    val followedSet = remember(followed) { followed.toSet() }

    val feed: Envelope<FeedPage> = when (lane) {
        HomeLane.Live -> Envelope.empty()
        HomeLane.Following -> host.run(Envelope.fail("unavailable", "feed")) {
            FeedStore.following(followedSet)
        }
        HomeLane.ForYou -> host.run(Envelope.fail("unavailable", "feed")) {
            FeedStore.forYou()
        }
    }
    val live: Envelope<List<LiveTile>> = if (lane == HomeLane.Live) {
        host.run(Envelope.fail("unavailable", "live")) { FeedStore.live() }
    } else {
        Envelope.empty()
    }

    val posts = feed.data?.items.orEmpty()

    Box(
        Modifier
            .fillMaxSize()
            .background(Color.Black),
    ) {
        when (lane) {
            HomeLane.Live -> {
                if (!live.ok) {
                    EmptyFollowing(copy)
                } else {
                    LiveGrid(
                        tiles = live.data.orEmpty(),
                        copy = copy,
                        modifier = Modifier
                            .fillMaxSize()
                            .statusBarsPadding()
                            .padding(top = rdp(56)),
                    )
                }
            }
            HomeLane.Following, HomeLane.ForYou -> {
                if (posts.isEmpty()) {
                    if (lane == HomeLane.Following) EmptyFollowing(copy)
                } else {
                    FeedPager(
                        posts = posts,
                        active = active,
                        device = device,
                        reduceMotion = reduceMotion,
                        liked = likedSet,
                        saved = savedSet,
                        followed = followedSet,
                        muted = muted,
                        onLike = { id -> liked = liked.toggle(id) },
                        onSave = { id -> saved = saved.toggle(id) },
                        onFollow = { handle -> followed = followed.toggle(handle) },
                        onPage = { page = it },
                    )
                    MuteButton(
                        muted = muted,
                        onToggle = { muted = !muted },
                        modifier = Modifier
                            .align(Alignment.TopEnd)
                            .statusBarsPadding()
                            .padding(top = rdp(64), end = rdp(14)),
                    )
                    PageDots(
                        count = posts.size,
                        index = page.coerceIn(0, posts.lastIndex),
                        modifier = Modifier
                            .align(Alignment.CenterEnd)
                            .padding(end = rdp(6)),
                    )
                }
            }
        }

        HomeTopBar(
            lane = lane,
            onLane = {
                lane = it
                page = 0
            },
            copy = copy,
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding(),
        )
    }
}

@Composable
private fun HomeTopBar(
    lane: HomeLane,
    onLane: (HomeLane) -> Unit,
    copy: Copy,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(top = rdp(6), bottom = rdp(8)),
    ) {
        Box(
            Modifier
                .align(Alignment.CenterStart)
                .padding(start = rdp(14))
                .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
                .pressable(onClick = { }),
            contentAlignment = Alignment.Center,
        ) {
            SearchIcon(size = rdp(22), tint = Color.White)
        }

        Row(
            modifier = Modifier.align(Alignment.Center),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            LaneTab(
                label = copy.t(Copy.HomeFollowing),
                selected = lane == HomeLane.Following,
                onClick = { onLane(HomeLane.Following) },
            )
            LaneTab(
                label = copy.t(Copy.HomeForYou),
                selected = lane == HomeLane.ForYou,
                onClick = { onLane(HomeLane.ForYou) },
                larger = true,
            )
            LaneTab(
                label = copy.t(Copy.HomeLive),
                selected = lane == HomeLane.Live,
                onClick = { onLane(HomeLane.Live) },
                liveDot = true,
            )
        }

        Box(
            Modifier
                .align(Alignment.CenterEnd)
                .padding(end = rdp(14))
                .sizeIn(minWidth = 44.dp, minHeight = 44.dp)
                .pressable(onClick = { }),
            contentAlignment = Alignment.Center,
        ) {
            BellIcon()
        }
    }
}

@Composable
private fun LaneTab(
    label: String,
    selected: Boolean,
    onClick: () -> Unit,
    larger: Boolean = false,
    liveDot: Boolean = false,
) {
    Column(
        modifier = Modifier
            .sizeIn(minHeight = 44.dp)
            .pressable(role = Role.Tab, pressedScale = 0.96f, onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(6)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(5)),
        ) {
            if (liveDot) {
                Box(
                    Modifier
                        .size(rdp(6))
                        .background(Dark.Accent, androidx.compose.foundation.shape.CircleShape),
                )
            }
            XaniText(
                text = label,
                style = if (selected) Type.LabelBold else Type.Label,
                color = if (selected) Color.White else Color.White.copy(alpha = 0.5f),
                fontSizeOverride = if (selected || larger) 16f else 14f,
            )
        }
        Box(
            Modifier
                .padding(top = rdp(4))
                .size(width = rdp(22), height = rdp(2.5f))
                .background(
                    if (selected) Color.White else Color.Transparent,
                    androidx.compose.foundation.shape.RoundedCornerShape(rdp(2)),
                ),
        )
    }
}

@Composable
private fun EmptyFollowing(copy: Copy) {
    Column(
        modifier = Modifier.fillMaxSize(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        VectorCanvas(
            shapes = listOf(
                VShape.Circle(28f, 20f, 12f, stroke(Color.White.copy(alpha = 0.3f), 2f)),
                VShape.D(
                    "M8 48C8 38 17 32 28 32s20 6 20 16",
                    stroke(Color.White.copy(alpha = 0.3f), 2f),
                ),
            ),
            viewport = 56f,
            modifier = Modifier.size(rdp(56)),
        )
        XaniText(
            text = copy.t(Copy.HomeFollowEmpty),
            style = Type.Label,
            color = Color.White.copy(alpha = 0.5f),
            align = TextAlign.Center,
            modifier = Modifier.padding(top = rdp(12), start = rdp(32), end = rdp(32)),
        )
    }
}

@Composable
private fun BellIcon() {
    VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M11 3C7.5 3 4.5 5.7 4.5 9v4.5L2.5 16h17l-2-2.5V9C17.5 5.7 14.5 3 11 3z",
                stroke(Color.White, 1.8f),
            ),
            VShape.D("M9 17.5a2 2 0 004 0", stroke(Color.White, 1.8f)),
        ),
        viewport = 22f,
        modifier = Modifier.size(rdp(22)),
    )
}

private fun List<Int>.toggle(id: Int): List<Int> =
    if (id in this) this - id else this + id

private fun List<String>.toggle(value: String): List<String> =
    if (value in this) this - value else this + value
