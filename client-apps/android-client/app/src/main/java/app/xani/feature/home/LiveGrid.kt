package app.xani.feature.home

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.absoluteOffset
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.animation.core.EaseOut
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import app.xani.R
import app.xani.core.media.RemoteImage
import app.xani.feature.call.LiveHostService
import app.xani.feature.call.LiveRole
import app.xani.feature.call.LiveSession
import app.xani.feature.profile.ProfileStore
import app.xani.core.net.BannerData
import app.xani.core.net.LeaderboardRowData
import app.xani.core.net.MediaConfig
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.feature.social.FollowStore
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.brand.LocalBrand
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke
import app.xani.ui.components.SearchIcon
import androidx.compose.ui.draw.shadow
import java.util.Locale
import kotlinx.coroutines.delay

/**
 * Live browse: My / Popular / Live / Party / PK, then 2-col live cards. Popular
 * mixes video live on top and audio party underneath; Live is video-only;
 * Party is the audio lane. Popular, Live, Party, and PK also show the country
 * chips and a section header. My skips both and shows a full-width ornament
 * above the Recent / Follow pills, then the rooms. The ornament is this
 * account's broadcast bar: their picture, and the room title when one exists.
 * Explore / Audio still filter when set, but those chips are not shown. PK is
 * the same fetched page as the other chips, kept to rooms whose listing
 * already carries a battle (`tile.pk`).
 *
 * Popular and Party, above the country chips: the live_browse carousel, then
 * Ranking + Mall. Live shows the country chips, the section header, and the
 * rooms. Each board is one read when this pane is shown.
 * Banners are a cache read — the pane never blocks on IO.
 */
@Composable
internal fun LiveBrowsePane(
    tiles: List<LiveTile>,
    copy: Copy,
    onOpen: (LiveTile) -> Unit,
    modifier: Modifier = Modifier,
    /** False until the first server read lands: an empty list then is "loading", not "nobody". */
    loaded: Boolean = true,
    onRanking: () -> Unit = {},
    onMall: () -> Unit = {},
    onSearch: () -> Unit = {},
    /** ISO-2 of the signed-in user (or device); prioritizes that chip in the row, not selection. */
    homeCountryIso: String = "",
    /** This device is hosting: return to the room that is still composed. */
    onRestoreHost: () -> Unit = {},
    audioOnly: Boolean = false,
    onGoLive: () -> Unit = {},
) {
    val bottom = LocalFeedBottomReserve.current
    var category by remember { mutableStateOf(if (audioOnly) LiveCategory.Party else LiveCategory.My) }
    LaunchedEffect(audioOnly) {
        category = if (audioOnly) LiveCategory.Party else if (category == LiveCategory.Party) LiveCategory.My else category
    }
    var partyLane by remember { mutableStateOf(PartyLane.Popular) }
    val party = audioOnly || category == LiveCategory.Party
    var bannerIdx by remember { mutableIntStateOf(0) }
    val banners by BannerStore.items.collectAsState()
    val homeIso = remember(homeCountryIso) {
        homeCountryIso.trim().uppercase(Locale.US).takeIf { it.length == 2 }.orEmpty()
    }
    // Cold start / first show: Popular tab + Recommend (no country filter).
    // homeIso still orders the chip row; picking a country stays session-local.
    var country by remember { mutableStateOf("ALL") }
    var countryOpen by remember { mutableStateOf(false) }
    val relations by FollowStore.relations.collectAsState()
    val recentRooms by LiveJoinHistory.rooms.collectAsState()
    var myList by remember { mutableStateOf(MyList.Follow) }

    LaunchedEffect(Unit) {
        LiveJoinHistory.prune()
        BannerStore.load()
        // Browsing lives is the moment before joining one: have the media
        // engine built, so the tap goes straight to the connection.
        LiveSession.prewarm()
    }
    LaunchedEffect(myList) {
        if (myList == MyList.Recent) LiveJoinHistory.prune()
    }
    // live_browse auto-advance — 3.2s loop; images already cached / prefetching.
    // Only while Popular or Party is showing. My, Live, and PK do not keep the timer.
    val showBanners = true
    LaunchedEffect(showBanners, banners.size) {
        if (!showBanners || banners.isEmpty()) return@LaunchedEffect
        if (bannerIdx >= banners.size) bannerIdx = 0
        while (true) {
            delay(3200)
            bannerIdx = (bannerIdx + 1) % banners.size
        }
    }
    val filtered = remember(tiles, category, country, relations, myList, recentRooms, homeIso, audioOnly, partyLane) {
        if (category == LiveCategory.My && myList == MyList.Recent) {
            val liveByRoom = tiles.associateBy { it.roomId }
            recentRooms.map { saved -> liveByRoom[saved.roomId] ?: saved }
        } else {
            val nearby = category == LiveCategory.Live && homeIso.isNotEmpty()
            val selectedCodes = if (country == "ALL") emptySet() else {
                country.split(',').map { it.trim().uppercase(Locale.US) }.filter { it.length == 2 }.toSet()
            }
            val matched = tiles.filter { t ->
                val countryOk = when {
                    nearby -> t.country.equals(homeIso, ignoreCase = true)
                    selectedCodes.isEmpty() -> true
                    else -> t.country.uppercase(Locale.US) in selectedCodes
                }
                val kindOk = when (category) {
                    LiveCategory.My ->
                        relations[t.hostId]?.following == true &&
                            (!audioOnly || t.kind == LiveKind.Audio)
                    LiveCategory.Popular ->
                        t.kind == LiveKind.Video || t.kind == LiveKind.Audio
                    LiveCategory.Live, LiveCategory.Explore ->
                        t.kind == LiveKind.Video
                    LiveCategory.Party, LiveCategory.Audio -> t.kind == LiveKind.Audio
                    LiveCategory.Pk -> t.pk
                    else -> t.kind == LiveKind.Video
                }
                val laneOk = if (!audioOnly) true else when (partyLane) {
                    PartyLane.Popular -> true
                    PartyLane.Pk -> t.pk
                    PartyLane.Event -> t.category.contains("event", ignoreCase = true)
                }
                countryOk && kindOk && laneOk
            }
            if (category == LiveCategory.Popular) {
                matched.sortedBy { if (it.kind == LiveKind.Video) 0 else 1 }
            } else {
                matched
            }
        }
    }
    val chipCountries = remember(tiles, homeIso) { browseCountries(tiles, homeIso) }
    val topRankById = remember(filtered) {
        val top = filtered.sortedByDescending { it.viewerCount }.take(3)
        buildMap { top.forEachIndexed { i, t -> put(t.id, i + 1) } }
    }

    Box(modifier.fillMaxSize().background(Color.White)) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(rdp(220))
                .background(
                    Brush.verticalGradient(
                        0.00f to Color(0xFFFFEAF4),
                        0.45f to Color(0xFFFFF6FB),
                        1.00f to Color.White,
                    ),
                ),
        )
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(start = rdp(8), end = rdp(8), top = rdp(4)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (!audioOnly) {
                    Row(
                        Modifier
                            .weight(1f)
                            .horizontalScroll(rememberScrollState()),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FollowTab(copy.t(Copy.LiveFollow), category == LiveCategory.My) { category = LiveCategory.My; myList = MyList.Follow }
                        FollowTab(copy.t(Copy.LiveExplore), category == LiveCategory.Popular) { category = LiveCategory.Popular }
                        FollowTab(copy.t(Copy.LiveNearby), category == LiveCategory.Live) { category = LiveCategory.Live }
                        FollowTab(copy.t(Copy.LiveBrowse), category == LiveCategory.Explore) { category = LiveCategory.Explore }
                    }
                } else {
                    Row(
                        Modifier.weight(1f),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        FollowTab(copy.t(Copy.TabMe), category == LiveCategory.My) { category = LiveCategory.My }
                        FollowTab(copy.t(Copy.LiveParty), category == LiveCategory.Party) { category = LiveCategory.Party }
                    }
                }
                Box(
                    Modifier
                        .size(rdp(36))
                        .pressable(onClick = onSearch),
                    contentAlignment = Alignment.Center,
                ) {
                    SearchIcon(size = rdp(20), tint = Color(0xFF1A1A1A))
                }
                Box(
                    Modifier
                        .size(rdp(36))
                        .pressable(onClick = onRanking),
                    contentAlignment = Alignment.Center,
                ) {
                    Image(
                        painter = painterResource(R.drawable.home_trophy),
                        contentDescription = copy.t(Copy.LiveRanking),
                        modifier = Modifier.size(rdp(30)),
                        contentScale = ContentScale.Fit,
                    )
                }
            }

            // Content
    LazyVerticalGrid(
        columns = GridCells.Fixed(2),
                modifier = Modifier.weight(1f),
        contentPadding = PaddingValues(
                    start = rdp(12),
                    end = rdp(12),
                    bottom = bottom + rdp(20),
                ),
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                verticalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                if (showBanners) {
                    item(span = { GridItemSpan(2) }, key = "banner") {
                        Box(Modifier.padding(top = rdp(10))) {
                            if (banners.isNotEmpty()) {
                                BannerCarousel(
                                    banners,
                                    bannerIdx,
                                    onDot = { bannerIdx = it },
                                    height = rdp(92),
                                )
                            } else {
                                WelcomeBrandBanner(copy)
                            }
                        }
                    }
                }
                item(span = { GridItemSpan(2) }, key = "countries") {
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState())
                            .padding(top = rdp(8), bottom = rdp(4)),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                    ) {
                        if (audioOnly) {
                            PartyFilterChip(
                                label = copy.t(Copy.LivePopular),
                                on = partyLane == PartyLane.Popular,
                                tint = Color(0xFFB44CFF),
                                onClick = { partyLane = PartyLane.Popular; country = "ALL" },
                            )
                            PartyFilterChip(
                                label = copy.t(Copy.LivePkBattle),
                                on = partyLane == PartyLane.Pk,
                                tint = Color(0xFFFF5AAA),
                                onClick = { partyLane = PartyLane.Pk },
                            ) {
                                VectorCanvas(
                                    shapes = listOf(
                                        VShape.D("M4 16L12 4M8 16L16 4", stroke(Color(0xFFFF5AAA), 1.6f)),
                                    ),
                                    viewport = 20f,
                                    modifier = Modifier.size(rdp(12)),
                                )
                            }
                            PartyFilterChip(
                                label = copy.t(Copy.PartyEventChip),
                                on = partyLane == PartyLane.Event,
                                tint = Color(0xFFFF5AAA),
                                onClick = { partyLane = PartyLane.Event },
                            ) {
                                VectorCanvas(
                                    shapes = listOf(
                                        VShape.D("M4 3v14", stroke(Color(0xFFFF5AAA), 1.6f)),
                                        VShape.D("M5 3.4h10L12 7.4l3 4H5z", fill(Color(0xFFFF5AAA))),
                                    ),
                                    viewport = 20f,
                                    modifier = Modifier.size(rdp(12)),
                                )
                            }
                            val home = chipCountries.firstOrNull { it.code.equals(homeIso, ignoreCase = true) }
                            if (home != null) {
                                Box(
                                    Modifier
                                        .size(rdp(34))
                                        .clip(CircleShape)
                                        .background(Color.White)
                                        .border(1.dp, if (country == home.code) Color(0xFFB44CFF) else Color(0xFFE6E6EE), CircleShape)
                                        .pressable(onClick = { country = home.code }),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    XaniText(home.flag, Type.Label, fontSizeOverride = 16f)
                                }
                            }
                        } else {
                            PopularChip(
                                label = copy.t(Copy.LivePopular),
                                on = country == "ALL",
                                onClick = { country = "ALL" },
                            )
                            chipCountries.chunked(4).forEach { group ->
                                val codes = group.joinToString(",") { it.code }
                                val selected = country.split(',').map { it.trim().uppercase(Locale.US) }.toSet()
                                val groupCodes = group.map { it.code.uppercase(Locale.US) }.toSet()
                                FlagGroupChip(
                                    flags = group.map { it.flag },
                                    on = country != "ALL" && (selected == groupCodes || (selected.size == 1 && selected.first() in groupCodes)),
                                    onClick = { country = codes },
                                )
                            }
                        }
                        Box(
                            Modifier
                                .size(rdp(34))
                                .clip(CircleShape)
                                .background(Color(0xFFF4F4F8))
                                .pressable(onClick = { countryOpen = !countryOpen }),
                            contentAlignment = Alignment.Center,
                        ) {
                            VectorCanvas(
                                shapes = listOf(
                                    VShape.D("M4 5h12l-4.4 6.2V17l-3.2-1.6v-4.2z", stroke(Color(0xFF6B6B7A), 1.5f)),
                                ),
                                viewport = 20f,
                                modifier = Modifier.size(rdp(16)),
                            )
                        }
                    }
                }
                if (category != LiveCategory.My && !audioOnly) item(span = { GridItemSpan(2) }, key = "header") {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(horizontal = rdp(4), vertical = rdp(4)),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            XaniText(
                                when (category) {
                                    LiveCategory.Popular, LiveCategory.Explore -> copy.t(Copy.LiveTrendingNow)
                                    LiveCategory.My -> copy.t(Copy.LiveFollow)
                                    LiveCategory.Party, LiveCategory.Audio -> copy.t(Copy.LiveParty)
                                    LiveCategory.Pk -> copy.t(Copy.LivePkBattles)
                                    LiveCategory.Live -> copy.t(Copy.LiveNearby)
                                    else -> copy.t(Copy.LiveNow)
                                },
                                Type.LabelBold,
                                color = Color(0xFF1A1A1A),
                                fontSizeOverride = 15f,
                            )
                            Spacer(Modifier.weight(1f))
                            XaniText(
                                copy.t(Copy.LiveCount, "n" to "${filtered.size}"),
                                Type.LabelBold,
                                color = Color(0xFF7C3AED),
                                fontSizeOverride = 12f,
                            )
                        }
                    }
                items(
                    filtered,
                    key = { it.id },
                    // Party's own room list is a single full-width row per
                    // item ( LiveRoomRow); every other category keeps the
                    // existing 2-column LiveCard box grid untouched.
                    span = { if (party) GridItemSpan(2) else GridItemSpan(1) },
                ) { tile ->
                    if (party) {
                        LiveRoomRow(
                            tile,
                            copy,
                            showPk = category == LiveCategory.Pk || tile.pk,
                            topRank = topRankById[tile.id],
                            onClick = { onOpen(tile) },
                        )
                    } else {
                        LiveCard(
                            tile,
                            copy,
                            showPk = category == LiveCategory.Pk || tile.pk,
                            topRank = topRankById[tile.id],
                            onClick = { onOpen(tile) },
                        )
                    }
                }
                if (filtered.isEmpty() && loaded) {
                    item(span = { GridItemSpan(2) }, key = "empty") {
                        when {
                            audioOnly -> FollowEmptyCard(
                                copy = copy,
                                onGoLive = onGoLive,
                                title = copy.t(Copy.PartyNone),
                                sub = copy.t(Copy.PartyNoneSub),
                                showGoLive = true,
                                party = true,
                            )
                            category == LiveCategory.My -> FollowEmptyCard(copy = copy, onGoLive = onGoLive)
                            else -> FollowEmptyCard(
                                copy = copy,
                                onGoLive = onGoLive,
                                title = copy.t(Copy.LiveNoneLive),
                                sub = copy.t(Copy.LiveNoneLiveSub),
                                showGoLive = false,
                            )
                        }
                    }
                }
            }
        }

        if (countryOpen) {
            CountryFilterSheet(
                copy = copy,
                selected = country,
                onSelect = { country = it; countryOpen = false },
                onClose = { countryOpen = false },
            )
        }
    }
}

private enum class PartyLane { Popular, Pk, Event }

private val TabInk = Color(0xFF1A1A1A)
private val TabMute = Color(0xFFB0B0BE)
private val TabUnderline = Color(0xFFB44CFF)

@Composable
private fun FollowTab(label: String, on: Boolean, onClick: () -> Unit) {
    Column(
        Modifier
            .pressable(role = Role.Tab, onClick = onClick)
            .padding(horizontal = rdp(10), vertical = rdp(6)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        XaniText(
            label,
            Type.LabelBold,
            color = if (on) TabInk else TabMute,
            fontSizeOverride = if (on) 22f else 16f,
        )
        Box(
            Modifier
                .padding(top = rdp(4))
                .width(rdp(if (on) 22 else 0))
                .height(rdp(3))
                .clip(RoundedCornerShape(rdp(2)))
                .background(if (on) TabUnderline else Color.Transparent),
        )
    }
}

@Composable
private fun PartyFilterChip(
    label: String,
    on: Boolean,
    tint: Color,
    onClick: () -> Unit,
    icon: @Composable (() -> Unit)? = null,
) {
    Row(
        Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(if (on) Color(0xFFF3E8FF) else Color.White)
            .border(1.dp, if (on) Color(0xFFB44CFF) else Color(0xFFE6E6EE), RoundedCornerShape(rdp(20)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(7)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(5)),
    ) {
        icon?.invoke()
        XaniText(label, Type.LabelBold, color = if (on) Color(0xFFB44CFF) else tint, fontSizeOverride = 13f)
    }
}

@Composable
private fun PopularChip(label: String, on: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(if (on) Color.White else Color(0xFFF4F4F8))
            .border(1.5.dp, if (on) Color(0xFF7C3AED) else Color(0xFFE6E6EE), RoundedCornerShape(rdp(20)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(14), vertical = rdp(7)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (on) Color(0xFF7C3AED) else Color(0xFF5C5C6A), fontSizeOverride = 13f)
    }
}

@Composable
private fun FlagGroupChip(flags: List<String>, on: Boolean, onClick: () -> Unit) {
    val shape = RoundedCornerShape(rdp(20))
    Row(
        Modifier
            .clip(shape)
            .background(Color(0xFFF3F0F7))
            .then(if (on) Modifier.border(rdp(1), Color(0xFFB44CFF), shape) else Modifier)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(10), vertical = rdp(7)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        flags.take(4).forEach { flag ->
            XaniText(flag, Type.Label, fontSizeOverride = 16f)
        }
    }
}

@Composable
private fun FollowEmptyCard(
    copy: Copy,
    onGoLive: () -> Unit,
    title: String = copy.t(Copy.LiveNoneMy),
    sub: String = copy.t(Copy.LiveNoneMySub),
    showGoLive: Boolean = true,
    party: Boolean = false,
) {
    val accent = if (party) Color(0xFFFF9A1F) else Color(0xFF7C3AED)
    Column(
        Modifier
            .fillMaxWidth()
            .padding(top = rdp(8))
            .shadow(rdp(12), RoundedCornerShape(rdp(22)), clip = false, ambientColor = Color(0x14000000), spotColor = Color(0x1A6D28D9))
            .clip(RoundedCornerShape(rdp(22)))
            .background(Color.White)
            .padding(horizontal = rdp(22), vertical = rdp(36)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (party) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                listOf(10, 18, 12, 16).forEach { h ->
                    Box(
                        Modifier
                            .width(rdp(5))
                            .height(rdp(h.toFloat()))
                            .clip(RoundedCornerShape(rdp(3)))
                            .background(accent),
                    )
                }
            }
        } else {
            VectorCanvas(
                shapes = listOf(
                    VShape.Box(2f, 8f, 13f, 9f, 2f, stroke(accent, 1.7f)),
                    VShape.D("M15 10.2l6-3v9.6l-6-3z", fill(accent)),
                ),
                viewport = 24f,
                modifier = Modifier.size(rdp(36)),
            )
        }
        XaniText(
            title,
            Type.LabelBold,
            color = Color(0xFF1A1A1A),
            fontSizeOverride = 16f,
            align = TextAlign.Center,
            modifier = Modifier.padding(top = rdp(16)),
        )
        XaniText(
            sub,
            Type.Caption,
            color = Color(0xFF8A8A9A),
            fontSizeOverride = 13f,
            align = TextAlign.Center,
            modifier = Modifier.padding(top = rdp(8), start = rdp(12), end = rdp(12)),
        )
        if (showGoLive) {
            Box(
                Modifier
                    .padding(top = rdp(20))
                    .clip(RoundedCornerShape(rdp(24)))
                    .background(accent)
                    .pressable(onClick = onGoLive)
                    .padding(horizontal = rdp(28), vertical = rdp(12)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    if (party) copy.t(Copy.PartyStart) else copy.t(Copy.LiveGoNow),
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 14f,
                )
            }
        }
    }
}

@Composable
private fun WelcomeBrandBanner(copy: Copy) {
    val brand = LocalBrand.current
    val tag = brand.tagline.trim().ifEmpty { copy.t(Copy.LiveWelcomeTag) }
    Box(
        Modifier
            .fillMaxWidth()
            .height(rdp(92))
            .clip(RoundedCornerShape(rdp(18)))
            .background(
                Brush.horizontalGradient(
                    listOf(Color(0xFFD8B4FE), Color(0xFFA855F7), Color(0xFF7C3AED)),
                ),
            ),
    ) {
        XaniText(
            "♥",
            Type.Label,
            color = Color(0xFFFFB4D6),
            fontSizeOverride = 16f,
            modifier = Modifier.align(Alignment.TopStart).padding(start = rdp(18), top = rdp(10)),
        )
        XaniText(
            "♥",
            Type.Label,
            color = Color(0xFFFF8FBF),
            fontSizeOverride = 12f,
            modifier = Modifier.align(Alignment.BottomStart).padding(start = rdp(56), bottom = rdp(10)),
        )
        XaniText(
            "♥",
            Type.Label,
            color = Color(0xFFFFC2DC),
            fontSizeOverride = 14f,
            modifier = Modifier.align(Alignment.TopEnd).padding(end = rdp(88), top = rdp(8)),
        )
        Row(
            Modifier
                .fillMaxSize()
                .padding(start = rdp(18), end = rdp(14)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    VectorCanvas(
                        shapes = listOf(
                            VShape.D("M8 3.2l1.6 3.2 3.4.4-2.5 2.2.7 3.4L8 10.8 4.8 12.4l.7-3.4L3 6.8l3.4-.4z", fill(Color(0xFFFFE082))),
                        ),
                        viewport = 16f,
                        modifier = Modifier.size(rdp(14)).padding(end = rdp(4)),
                    )
                    XaniText(
                        copy.t(Copy.LiveWelcomeLead),
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 13f,
                    )
                }
                XaniText(
                    brand.name,
                    Type.LabelBold,
                    color = Color.White,
                    fontSizeOverride = 26f,
                    maxLines = 1,
                )
                if (tag.isNotEmpty()) {
                    XaniText(
                        tag,
                        Type.Caption,
                        color = Color.White.copy(alpha = 0.88f),
                        fontSizeOverride = 11f,
                        maxLines = 1,
                    )
                }
            }
            Box(
                Modifier
                    .size(rdp(64))
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(Color(0xFF6D28D9)),
                contentAlignment = Alignment.Center,
            ) {
                XaniMark(size = rdp(46))
            }
        }
        Row(
            Modifier
                .align(Alignment.BottomEnd)
                .padding(end = rdp(14), bottom = rdp(8)),
            horizontalArrangement = Arrangement.spacedBy(rdp(4)),
        ) {
            Box(Modifier.size(width = rdp(14), height = rdp(5)).clip(CircleShape).background(Color.White))
            repeat(3) {
                Box(Modifier.size(rdp(5)).clip(CircleShape).background(Color.White.copy(alpha = 0.4f)))
            }
        }
    }
}

private val TabGold = Color(0xFFFFD54F)
/** cos/sin of −8° — a slight marker tilt, no per-draw trig. */
private const val ScribbleTiltCos = 0.9903f
private const val ScribbleTiltSin = -0.1392f

@Composable
private fun CategoryTab(label: String, on: Boolean, onClick: () -> Unit) {
    val progress by animateFloatAsState(
        targetValue = if (on) 1f else 0f,
        animationSpec = tween(durationMillis = if (on) 320 else 180, easing = EaseOut),
        label = "tabScribble",
    )
    val stroke = rdp(1.8f)
    val wrap = rdp(5)
    Box(
        Modifier
            .pressable(role = Role.Tab, onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(8)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(
            label,
            if (on) Type.LabelBold else Type.Label,
            color = if (on) TabGold else Color(0xD9F3E6D8),
            fontSizeOverride = if (on) 18.5f else 16.5f,
            modifier = Modifier
                .drawWithCache {
                    val scribble = Path()
                    scribble.addTabScribble(size)
                    val measure = PathMeasure()
                    measure.setPath(scribble, false)
                    val length = measure.length
                    val drawn = Path()
                    val strokeStyle = Stroke(
                        width = stroke.toPx(),
                        cap = StrokeCap.Round,
                        join = StrokeJoin.Round,
                    )
                    onDrawBehind {
                        if (progress <= 0.001f || length <= 0f) return@onDrawBehind
                        if (progress >= 0.999f) {
                            drawPath(scribble, color = TabGold, style = strokeStyle)
                        } else {
                            drawn.rewind()
                            measure.getSegment(0f, length * progress, drawn, startWithMoveTo = true)
                            drawPath(drawn, color = TabGold, style = strokeStyle)
                        }
                    }
                }
                .padding(wrap),
        )
    }
}

/** Open tilted oval of cubics — not ellipse(), not a closed geometric ring. */
private fun Path.addTabScribble(size: Size) {
    rewind()
    val cx = size.width * 0.5f
    val cy = size.height * 0.5f
    val rx = size.width * 0.43f
    val ry = size.height * 0.41f
    var px = 0f
    var py = 0f
    fun map(nx: Float, ny: Float) {
        val lx = nx * rx
        val ly = ny * ry
        px = cx + lx * ScribbleTiltCos - ly * ScribbleTiltSin
        py = cy + lx * ScribbleTiltSin + ly * ScribbleTiltCos
    }
    map(-0.12f, 0.94f)
    moveTo(px, py)
    map(-0.68f, 0.98f)
    val a1x = px
    val a1y = py
    map(-1.08f, 0.38f)
    val a2x = px
    val a2y = py
    map(-0.96f, -0.32f)
    cubicTo(a1x, a1y, a2x, a2y, px, py)
    map(-0.82f, -0.92f)
    val b1x = px
    val b1y = py
    map(0.08f, -1.12f)
    val b2x = px
    val b2y = py
    map(0.72f, -0.86f)
    cubicTo(b1x, b1y, b2x, b2y, px, py)
    map(1.12f, -0.58f)
    val c1x = px
    val c1y = py
    map(1.10f, 0.22f)
    val c2x = px
    val c2y = py
    map(0.86f, 0.62f)
    cubicTo(c1x, c1y, c2x, c2y, px, py)
    map(0.58f, 1.06f)
    val d1x = px
    val d1y = py
    map(0.10f, 1.04f)
    val d2x = px
    val d2y = py
    map(-0.32f, 0.86f)
    cubicTo(d1x, d1y, d2x, d2y, px, py)
}

private enum class MyList { Follow, Recent }

/** Fallback aspect of my_section_banner.webp (1012×199) if the painter has no intrinsic size. */
private const val MY_SECTION_BANNER_W = 1012f
private const val MY_SECTION_BANNER_H = 199f

/**
 * Ornament under the category row and above the Recent / Follow pills.
 * The heart sits in the bitmap above the bar, so the aspect ratio is the
 * whole frame — FillWidth then spans the content width without cropping it.
 * The picture and title sit on the red bar, clear of that heart.
 *
 * A tap returns to this device's own broadcast the way the minimized host
 * card does ([onRestoreHost]). If the account is live only as a directory
 * room, the tap uses the same enter-live path as every other card.
 */
@Composable
private fun MySectionBanner(
    onOpen: (LiveTile) -> Unit,
    onRestoreHost: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val painter = painterResource(R.drawable.my_section_banner)
    val intrinsic = painter.intrinsicSize
    val aspect = if (intrinsic.width > 0f && intrinsic.height > 0f) {
        intrinsic.width / intrinsic.height
    } else {
        MY_SECTION_BANNER_W / MY_SECTION_BANNER_H
    }
    val me by ProfileStore.state.collectAsState()
    val live by LiveSession.state.collectAsState()
    val directory by LiveDirectory.state.collectAsState()
    val ctx = LocalContext.current
    val meId = ProfileStore.currentUserId
    val session = live
    val hosting = session != null && session.role == LiveRole.Host && !session.over
    val sticky = remember(hosting, meId) { LiveHostService.peekSticky(ctx) }
    val mineRoom = remember(directory.rooms, meId) {
        if (meId == 0L) null else directory.rooms.firstOrNull { it.live && it.hostId == meId }
    }
    val title = when {
        hosting -> session?.room?.title?.trim().orEmpty()
        mineRoom != null -> mineRoom.title.trim()
        sticky.present -> sticky.title.trim()
        else -> ""
    }
    val room = mineRoom
    val open: (() -> Unit)? = when {
        hosting -> onRestoreHost
        sticky.present && (meId == 0L || sticky.roomId != 0L) -> {
            {
                LiveSession.resumeHost(sticky)
                onRestoreHost()
            }
        }
        room != null -> {
            val tile = room.toTile()
            ({ onOpen(tile) })
        }
        else -> null
    }
    BoxWithConstraints(
        modifier
            .fillMaxWidth()
            .aspectRatio(aspect)
            .then(
                if (open != null) {
                    Modifier.pressable(pressedScale = 0.98f, onClick = open)
                } else {
                    Modifier
                },
            ),
    ) {
        Image(
            painter = painter,
            contentDescription = null,
            contentScale = ContentScale.FillWidth,
            modifier = Modifier.fillMaxSize(),
        )
        Row(
            Modifier
                .fillMaxWidth()
                .align(Alignment.CenterStart)
                .absoluteOffset(y = maxHeight * 0.08f)
                .padding(start = maxWidth * 0.17f, end = rdp(14)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
        ) {
            PersonAvatar(
                meId,
                me.displayName.ifBlank { me.username },
                me.avatarUrl,
                rdp(32),
            )
            if (title.isNotEmpty()) {
                XaniText(
                    title,
                    Type.LabelBold.copy(
                        shadow = Shadow(Color.Black.copy(alpha = 0.55f), Offset(0f, 1f), 4f),
                    ),
                    color = Color.White,
                    fontSizeOverride = 14f,
                    maxLines = 1,
                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@Composable
private fun MyListPill(label: String, on: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(22.4f)))
            .background(if (on) Color(0xFFB91C1C) else Color.Transparent)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(19.6f), vertical = rdp(8.4f)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(
            label,
            if (on) Type.LabelBold else Type.Label,
            color = if (on) Color.White else Color.White.copy(alpha = 0.55f),
            fontSizeOverride = 18.2f,
        )
    }
}

@Composable
private fun CountryChip(flag: String, label: String, on: Boolean, onClick: () -> Unit) {
    Row(
        Modifier
            .clip(RoundedCornerShape(rdp(20)))
            .background(if (on) Color(0x33F5C14A) else Color.White.copy(alpha = 0.07f))
            .border(
                1.dp,
                if (on) Color(0x99F5C14A) else Color.White.copy(alpha = 0.1f),
                RoundedCornerShape(rdp(20)),
            )
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(10), vertical = rdp(6)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(5)),
    ) {
        XaniText(flag, Type.Label, fontSizeOverride = 13f)
        XaniText(
            label,
            if (on) Type.LabelBold else Type.Label,
            color = if (on) Color.White else Color.White.copy(alpha = 0.62f),
            fontSizeOverride = 12f,
        )
    }
}

/**
 * One podium hole in live_ranking_tile.webp, as fractions of that image.
 * [r] is the radius divided by the image width, so the hole stays round under Fit.
 * Left is rank 2, center is rank 1, right is rank 3.
 */
private data class RankingHole(val cx: Float, val cy: Float, val r: Float)

private val RankingHoleRank2 = RankingHole(0.50258f, 0.70088f, 0.06042f)
private val RankingHoleRank1 = RankingHole(0.68233f, 0.58940f, 0.08494f)
private val RankingHoleRank3 = RankingHole(0.88171f, 0.69978f, 0.05865f)

/** Fallback aspect of live_ranking_tile.webp (968×453) if the painter has no intrinsic size. */
private const val RANKING_BANNER_W = 968f
private const val RANKING_BANNER_H = 453f

private fun rankingRow(rows: List<LeaderboardRowData>, rank: Int): LeaderboardRowData? =
    rows.firstOrNull { it.rank == rank } ?: rows.getOrNull(rank - 1)

/** Ranking entry. Opens the live leaderboard. Senders sit in the podium holes, under the banner. */
@Composable
private fun RankingTile(
    modifier: Modifier,
    senders: List<LeaderboardRowData>,
    onClick: () -> Unit,
    height: Dp = rdp(100),
) {
    val painter = painterResource(R.drawable.live_ranking_tile)
    val intrinsic = painter.intrinsicSize
    val aspect = if (intrinsic.width > 0f && intrinsic.height > 0f) {
        intrinsic.width / intrinsic.height
    } else {
        RANKING_BANNER_W / RANKING_BANNER_H
    }
    BoxWithConstraints(
        modifier
            .height(height)
            .pressable(pressedScale = 0.97f, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        val boxAspect = if (maxHeight.value > 0f) maxWidth.value / maxHeight.value else aspect
        val drawW: Dp
        val drawH: Dp
        if (boxAspect > aspect) {
            drawH = maxHeight
            drawW = maxHeight * aspect
        } else {
            drawW = maxWidth
            drawH = maxWidth / aspect
        }
        Box(Modifier.size(drawW, drawH)) {
            RankingPodiumHole(drawW, drawH, RankingHoleRank2, rankingRow(senders, 2))
            RankingPodiumHole(drawW, drawH, RankingHoleRank1, rankingRow(senders, 1))
            RankingPodiumHole(drawW, drawH, RankingHoleRank3, rankingRow(senders, 3))
            Image(
                painter = painter,
                contentDescription = null,
                contentScale = ContentScale.Fit,
                modifier = Modifier.fillMaxSize(),
            )
        }
    }
}

/** Dark disc behind the banner so an empty hole is not a checkerboard. The photo, when there is one, is clipped to it. */
@Composable
private fun RankingPodiumHole(
    drawW: Dp,
    drawH: Dp,
    hole: RankingHole,
    row: LeaderboardRowData?,
) {
    val diameter = drawW * (hole.r * 2f)
    Box(
        Modifier
            .absoluteOffset(
                x = drawW * hole.cx - diameter / 2f,
                y = drawH * hole.cy - diameter / 2f,
            )
            .size(diameter)
            .clip(CircleShape)
            .background(Color(0xFF1A1410)),
        contentAlignment = Alignment.Center,
    ) {
        if (row != null) {
            PersonAvatar(
                row.userId,
                row.fullName.ifEmpty { row.username },
                row.avatarUrl,
                diameter,
            )
        }
    }
}

@Composable
private fun MallTile(modifier: Modifier, onClick: () -> Unit) {
    Box(
        modifier
            .height(rdp(100))
            .pressable(pressedScale = 0.97f, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Image(
            painter = painterResource(R.drawable.live_mall_tile),
            contentDescription = null,
            contentScale = ContentScale.Fit,
            modifier = Modifier.fillMaxSize(),
        )
    }
}

@Composable
private fun BannerCarousel(
    banners: List<BannerData>,
    index: Int,
    onDot: (Int) -> Unit,
    height: Dp = rdp(150),
    /** Full-width carousel keeps a 2dp inset. */
    horizontalInset: Dp = rdp(2),
) {
    Box(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = horizontalInset)
            .height(height)
            .clip(RoundedCornerShape(rdp(18)))
            .background(Color(0xFF110C22)),
    ) {
        banners.forEachIndexed { i, b ->
            val alpha by animateFloatAsState(if (i == index) 1f else 0f, tween(700), label = "banner$i")
            if (alpha > 0.01f) {
                val url = remember(b.imageKey) { BannerStore.imageUrl(b.imageKey) }
                RemoteImage(
                    url = url,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer { this.alpha = alpha },
                    contentScale = ContentScale.Crop,
                    maxEdge = 960,
                    fallback = Color(0xFF110C22),
                )
            }
        }
        if (banners.size > 1) {
            Row(
                Modifier
                    .align(Alignment.BottomEnd)
                    .padding(horizontal = rdp(14), vertical = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(5)),
            ) {
                banners.forEachIndexed { i, _ ->
                    Box(
                        Modifier
                            .size(width = if (i == index) rdp(18) else rdp(6), height = rdp(6))
                            .clip(CircleShape)
                            .background(if (i == index) Color.White else Color.White.copy(alpha = 0.38f))
                            .pressable(onClick = { onDot(i) }),
                    )
                }
            }
        }
    }
}

@Composable
private fun LiveCard(tile: LiveTile, copy: Copy, showPk: Boolean, onClick: () -> Unit, topRank: Int? = null) {
    val color = Color(tile.color)
    Column(
        Modifier
            .clip(RoundedCornerShape(rdp(16)))
            .background(Color.White)
            .border(1.dp, Color(0xFFEDEDF3), RoundedCornerShape(rdp(16)))
            .pressable(role = Role.Button, pressedScale = 0.97f, onClick = onClick),
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                // Square: the tall portrait frame pushed the listing to barely
                // two cards a screen. Covers are still uploaded at 3:4 and are
                // centre-cropped into this one by ContentScale.Crop.
                .aspectRatio(1f)
                .drawWithCache {
                    val brush = Brush.linearGradient(
                        colors = listOf(color, Color(0xFF0A0514)),
                        start = Offset.Zero,
                        end = Offset(size.width, size.height),
                    )
                    onDrawBehind { drawRect(brush) }
                },
        ) {
            // The host's picture, cropped into the card frame. A host who
            // picked no cover shows their profile picture, not a bare tint:
            // the listing is faces, and a coloured block reads as broken.
            val coverUrl = remember(tile.coverUrl, tile.avatarUrl) {
                val cover = if (tile.coverUrl.startsWith("http")) tile.coverUrl else MediaConfig.url(tile.coverUrl.ifEmpty { null })
                cover.ifEmpty { MediaConfig.avatarUrl(tile.avatarUrl) }
            }
            if (coverUrl.isNotEmpty()) {
                RemoteImage(url = coverUrl, modifier = Modifier.fillMaxSize(), maxEdge = 720, fallback = Color.Transparent)
            }
            Box(
                Modifier
                    .fillMaxSize()
                    .drawWithCache {
                        val brush = Brush.verticalGradient(
                            colors = listOf(Color.Transparent, Color(0xE60A0514)),
                            startY = size.height * 0.45f,
                        )
                        onDrawBehind { drawRect(brush) }
                    },
            )
            // Cover only — no centered avatar / decorative frame over the listing.
            Row(
                Modifier
                    .align(Alignment.TopCenter)
                    .fillMaxWidth()
                    .padding(rdp(8)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (topRank != null) {
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(6)))
                            .background(Brush.linearGradient(listOf(Color(0xFFF6C453), Color(0xFFE08A14))))
                            .padding(horizontal = rdp(8), vertical = rdp(3)),
                    ) {
                        XaniText(
                            copy.t(Copy.LiveTopBadge, "n" to topRank.toString()),
                            Type.LabelBold,
                            color = Color.White,
                            fontSizeOverride = 9f,
                        )
                    }
                } else {
                    Row(
                        Modifier
                            .clip(RoundedCornerShape(rdp(6)))
                            .background(Color(0xE6EC4899))
                            .padding(horizontal = rdp(8), vertical = rdp(3)),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                    ) {
                        Box(Modifier.size(rdp(4)).clip(CircleShape).background(Color.White.copy(alpha = 0.85f)))
                        val badgeKey = if (tile.kind == LiveKind.Audio) Copy.LivePartyBadge else Copy.LiveBadge
                        XaniText(copy.t(badgeKey), Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
                    }
                }
                // Pinned by a moderator: the card says why it is at the top.
                if (tile.pinned) {
                    Spacer(Modifier.width(rdp(4)))
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(6)))
                            .background(Color(0xE68B5CF6))
                            .padding(horizontal = rdp(7), vertical = rdp(3)),
                    ) {
                        XaniText(copy.t(Copy.LivePinnedBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
                    }
                }
            }
            if (showPk || tile.pk) {
                Box(
                    Modifier
                        .align(Alignment.TopCenter)
                        .padding(top = rdp(34))
                        .clip(RoundedCornerShape(rdp(12)))
                        .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                        .padding(horizontal = rdp(10), vertical = rdp(4)),
                ) {
                    XaniText("⚔ PK", Type.LabelBold, color = Color.White, fontSizeOverride = 11f)
                }
            }
            Row(
                Modifier
                    .align(Alignment.BottomStart)
                    .padding(rdp(8))
                    .clip(RoundedCornerShape(rdp(10)))
                    .background(Color.Black.copy(alpha = 0.5f))
                    .padding(horizontal = rdp(7), vertical = rdp(3)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(3)),
            ) {
                EyeGlyph()
                XaniText(tile.viewers, Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
            }
            if (tile.locked || tile.friendsOnly) {
                Row(
                    Modifier
                        .align(Alignment.BottomEnd)
                        .padding(rdp(8))
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Color(0xCC17112B))
                        .padding(horizontal = rdp(7), vertical = rdp(3)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                ) {
                    LockGlyph()
                    XaniText(
                        copy.t(if (tile.locked) Copy.LivePrivate else Copy.LiveFriends),
                        Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 9f,
                    )
                }
            }
        }
        // Fixed footer height so every card in a row is equally tall. The
        // diamonds sit beside the host's name — centred in that row, so a
        // long count can never drift on the Y axis or crowd the title — and
        // the broadcast title has the whole second line to itself. The room
        // for the taller footer comes out of the cover (aspect 1.15 above),
        // not out of the card, so the card is no taller than before and the
        // title pill can never be cut at the bottom again.
        Column(
            Modifier
                .fillMaxWidth()
                .height(rdp(66))
                .padding(horizontal = rdp(9)),
            verticalArrangement = Arrangement.Center,
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(6)),
            ) {
                if (tile.avatarUrl.isNotEmpty()) {
                    PersonAvatar(
                        tile.hostId,
                        tile.name,
                        tile.avatarUrl,
                        rdp(20),
                    )
                } else {
                    Box(
                        Modifier
                            .size(rdp(20))
                            .clip(CircleShape)
                            .background(color),
                        contentAlignment = Alignment.Center,
                    ) {
                        XaniText(tile.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
                    }
                }
                Column(Modifier.weight(1f)) {
                    XaniText(
                        tile.name,
                        Type.LabelBold,
                        color = Color(0xFF1A1A1A),
                        fontSizeOverride = 11f,
                        maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    )
                    XaniText(
                        tile.host,
                        Type.Caption,
                        color = Color(0xFF8A8A9A),
                        fontSizeOverride = 9f,
                        maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    )
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(2)),
                ) {
                    XaniText("💎", Type.Caption, fontSizeOverride = 10f)
                    XaniText(tile.diamonds, Type.LabelBold, color = Color(0xFF7C3AED), fontSizeOverride = 10f, maxLines = 1)
                }
            }
            Row(Modifier.fillMaxWidth().padding(top = rdp(4))) {
                // The title is whatever the host typed: one line, truncated
                // inside the card, with no neighbour to collide with.
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(6)))
                        .background(Color(0xFFF4F4F8))
                        .padding(horizontal = rdp(7), vertical = rdp(1.5f)),
                ) {
                    XaniText(
                        tile.category,
                        Type.Caption,
                        color = Color(0xFF8A8A9A),
                        fontSizeOverride = 9.5f,
                        maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    )
                }
            }
        }
    }
}

/**
 * Party's own room list: one full-width row per tile instead of the 2-col
 * [LiveCard] box every other category keeps. Same avatar-left / text-right
 * shape as [PersonRow] (`feature/social/PersonRow.kt`) — the row card every
 * other list in the app already uses — adapted for a live room: [PersonAvatar]
 * for the host's framed face, name + room title stacked, viewers / diamonds /
 * country below, and the same badges [LiveCard] shows (top rank, pinned, PK,
 * locked/friends) carried into the row instead of dropped. The whole row is
 * the tap target, wired to the same [onClick] every card uses to join.
 */
@Composable
private fun LiveRoomRow(tile: LiveTile, copy: Copy, showPk: Boolean, onClick: () -> Unit, topRank: Int? = null) {
    val color = Color(tile.color)
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14)))
            .background(Color.White)
            .border(1.dp, Color(0xFFEDEDF3), RoundedCornerShape(rdp(14)))
            .pressable(role = Role.Button, pressedScale = 0.97f, onClick = onClick)
            .padding(rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (tile.avatarUrl.isNotEmpty()) {
            // Plain avatar — no worn frame on the Party list either.
            PersonAvatar(
                tile.hostId,
                tile.name,
                tile.avatarUrl,
                rdp(56),
            )
        } else {
            Box(
                Modifier
                    .size(rdp(56))
                    .clip(CircleShape)
                    .background(color),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(tile.initials, Type.LabelBold, color = Color.White, fontSizeOverride = 15f)
            }
        }
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                XaniText(
                    tile.name,
                    Type.LabelBold,
                    color = Color(0xFF1A1A1A),
                    fontSizeOverride = 13f,
                    maxLines = 1,
                    overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (topRank != null) {
                    Spacer(Modifier.width(rdp(6)))
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(6)))
                            .background(Brush.linearGradient(listOf(Color(0xFFF6C453), Color(0xFFE08A14))))
                            .padding(horizontal = rdp(7), vertical = rdp(2)),
                    ) {
                        XaniText(
                            copy.t(Copy.LiveTopBadge, "n" to topRank.toString()),
                            Type.LabelBold,
                            color = Color.White,
                            fontSizeOverride = 9f,
                        )
                    }
                }
                if (tile.pinned) {
                    Spacer(Modifier.width(rdp(5)))
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(6)))
                            .background(Color(0xE68B5CF6))
                            .padding(horizontal = rdp(6), vertical = rdp(2)),
                    ) {
                        XaniText(copy.t(Copy.LivePinnedBadge), Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
                    }
                }
                if (showPk) {
                    Spacer(Modifier.width(rdp(5)))
                    Box(
                        Modifier
                            .clip(RoundedCornerShape(rdp(6)))
                            .background(Brush.linearGradient(listOf(Color(0xFF8B5CF6), Color(0xFFEC4899))))
                            .padding(horizontal = rdp(7), vertical = rdp(2)),
                    ) {
                        XaniText("⚔ PK", Type.LabelBold, color = Color.White, fontSizeOverride = 9f)
                    }
                }
            }
            Spacer(Modifier.height(rdp(3)))
            XaniText(
                tile.category,
                Type.Caption,
                color = Color(0xFF8A8A9A),
                fontSizeOverride = 11f,
                maxLines = 1,
                overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
            )
            Spacer(Modifier.height(rdp(4)))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(rdp(10)),
            ) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                ) {
                    EyeGlyph(tint = Color(0xFF8A8A9A))
                    XaniText(tile.viewers, Type.LabelBold, color = Color(0xFF5C5C6A), fontSizeOverride = 10f)
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(2)),
                ) {
                    XaniText("💎", Type.Caption, fontSizeOverride = 10f)
                    XaniText(tile.diamonds, Type.LabelBold, color = Color(0xFF7C3AED), fontSizeOverride = 10f, maxLines = 1)
                }
                if (tile.locked || tile.friendsOnly) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                    ) {
                        LockGlyph(tint = Color(0xFF8A8A9A))
                        XaniText(
                            copy.t(if (tile.locked) Copy.LivePrivate else Copy.LiveFriends),
                            Type.LabelBold,
                            color = Color(0xFF8A8A9A),
                            fontSizeOverride = 9f,
                        )
                    }
                }
            }
        }
    }
}

@Composable
internal fun LockGlyph(tint: Color = Color.White) {
    VectorCanvas(
        shapes = listOf(
            VShape.D("M3 4.5V3.5a2 2 0 0 1 4 0v1", stroke(tint, 1.1f)),
            VShape.D("M2 4.5h6v4H2z", fill(tint)),
        ),
        viewport = 10f,
        modifier = Modifier.size(rdp(9)),
    )
}

private val FeaturedLiveCountries = arrayOf("BD", "PK", "IN", "AE", "SA", "ID", "PH", "EG", "US", "NG")

/** Recommend-row countries: home first, then live hosts, then a stable featured set. */
private fun browseCountries(tiles: List<LiveTile>, homeIso: String): List<LiveCountry> {
    val seen = LinkedHashSet<String>()
    val out = ArrayList<LiveCountry>(8)
    fun add(code: String) {
        if (out.size >= 8) return
        val c = code.trim().uppercase(Locale.US)
        if (c.length != 2 || !seen.add(c)) return
        out += FeedStore.countries.firstOrNull { it.code == c }
            ?: tiles.firstOrNull { it.country.equals(c, ignoreCase = true) }?.let { LiveCountry(c, it.flag, c) }
            ?: LiveCountry(c, isoFlag(c), c)
    }
    add(homeIso)
    for (t in tiles) add(t.country)
    for (c in FeaturedLiveCountries) add(c)
    return out
}

@Composable
internal fun EyeGlyph(tint: Color = Color.White) {
    VectorCanvas(
        shapes = listOf(
            VShape.D("M1 5C2.5 2.5 7.5 2.5 9 5c-1.5 2.5-6.5 2.5-8 0Z", stroke(tint, 1f)),
            VShape.Circle(5f, 5f, 1.2f, fill(tint)),
        ),
        viewport = 10f,
        modifier = Modifier.size(rdp(9)),
    )
}
