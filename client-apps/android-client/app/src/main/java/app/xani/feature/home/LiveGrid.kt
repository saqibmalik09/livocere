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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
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
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.semantics.Role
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
import app.xani.core.net.Xani
import app.xani.feature.main.LocalFeedBottomReserve
import app.xani.feature.social.FollowStore
import app.xani.feature.social.PersonAvatar
import app.xani.feature.social.PersonRouter
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke
import app.xani.ui.components.SearchIcon
import java.util.Locale
import kotlinx.coroutines.delay

/**
 * Live browse: My / Popular / Live / Party / PK, then 2-col live cards. Popular,
 * Live, Party, and PK also show the country chips and a section header. My skips
 * both and shows a full-width ornament above the Recent / Follow pills, then
 * the rooms. The ornament is this account's broadcast bar: their picture, and
 * the room title when one exists. Explore / Audio still filter when set,
 * but those chips are not shown. PK is the same fetched page as the other
 * chips, kept to rooms whose listing already carries a battle (`tile.pk`).
 *
 * Popular, above the country chips: the live_browse carousel, then Ranking
 * + Mall. Party, above the country chips: the daily hosts podium, then a
 * half-width party_side carousel beside Coming Soon stacked on Ranking, then
 * the live_browse carousel. Live shows the country chips, the section header,
 * and the rooms. Each board is one read when this pane is shown.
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
    /** Open the ranking already on the Couples (CP) tab — the Party CP tile. */
    onRankingCouples: () -> Unit = {},
    onMall: () -> Unit = {},
    onSearch: () -> Unit = {},
    /** ISO-2 of the signed-in user (or device); prioritizes that chip in the row, not selection. */
    homeCountryIso: String = "",
    /** This device is hosting: return to the room that is still composed. */
    onRestoreHost: () -> Unit = {},
) {
    val bottom = LocalFeedBottomReserve.current
    var category by remember { mutableStateOf(LiveCategory.Popular) }
    val popular = category == LiveCategory.Popular
    val party = category == LiveCategory.Party
    var bannerIdx by remember { mutableIntStateOf(0) }
    val banners by BannerStore.items.collectAsState()
    val homeIso = remember(homeCountryIso) {
        homeCountryIso.trim().uppercase(Locale.US).takeIf { it.length == 2 }.orEmpty()
    }
    // Cold start / first show: Popular tab + Recommend (no country filter).
    // homeIso still orders the chip row; picking a country stays session-local.
    var country by remember { mutableStateOf("ALL") }
    var countryOpen by remember { mutableStateOf(false) }
    var countryQuery by remember { mutableStateOf("") }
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
    // party_side is a separate placement request. Same one-shot cache read as
    // live_browse — not a poll, and not again on recomposition.
    LaunchedEffect(Unit) {
        BannerStore.loadPartySide()
    }
    // live_browse auto-advance — 3.2s loop; images already cached / prefetching.
    // Only while Popular or Party is showing. My, Live, and PK do not keep the timer.
    val showBanners = (popular || party) && banners.isNotEmpty()
    LaunchedEffect(showBanners, banners.size) {
        if (!showBanners) return@LaunchedEffect
        if (bannerIdx >= banners.size) bannerIdx = 0
        while (true) {
            delay(3200)
            bannerIdx = (bannerIdx + 1) % banners.size
        }
    }
    // Top gift senders for the ranking podium. One read per time this pane is
    // shown — not on recomposition. A failure leaves the holes empty.
    var topSenders by remember { mutableStateOf<List<LeaderboardRowData>>(emptyList()) }
    LaunchedEffect(Unit) {
        val board = Xani.leaderboard.board("senders", "daily").value ?: return@LaunchedEffect
        topSenders = board.items.take(3)
    }
    // Top hosts by gifts received, for the Party podium only. Same one-shot
    // read as the senders board. A failure leaves that step empty.
    var topHosts by remember { mutableStateOf<List<LeaderboardRowData>>(emptyList()) }
    LaunchedEffect(Unit) {
        val board = Xani.leaderboard.board("hosts", "daily").value ?: return@LaunchedEffect
        topHosts = board.items.take(3)
    }
    // No. 1 couple for the Party CP tile. Same one-shot cached read as the
    // podium boards. A failure (or no ranked couple yet) leaves the tile
    // showing its label alone — never a fabricated pair.
    var topCouple by remember { mutableStateOf<LeaderboardRowData?>(null) }
    LaunchedEffect(Unit) {
        val board = Xani.leaderboard.board("couples", "daily").value ?: return@LaunchedEffect
        topCouple = board.items.firstOrNull()
    }

    val filtered = remember(tiles, category, country, relations, myList, recentRooms) {
        if (category == LiveCategory.My && myList == MyList.Recent) {
            val liveByRoom = tiles.associateBy { it.roomId }
            recentRooms.map { saved -> liveByRoom[saved.roomId] ?: saved }
        } else {
            tiles.filter { t ->
                (country == "ALL" || t.country.equals(country, ignoreCase = true)) &&
                    when (category) {
                        LiveCategory.My -> relations[t.hostId]?.following == true
                        // Live tab is the main "who is on air" row: audio
                        // (party) rooms belong here next to video rooms, with
                        // the same pin / viewers / startedAt order the server
                        // publishes. The Party tab stays as the curated
                        // audio-only lane with the podium and full-width rows.
                        // Narrowing Live to Video hid every party host from
                        // the row users actually look at, even though the
                        // server was publishing them normally.
                        LiveCategory.Party, LiveCategory.Audio -> t.kind == LiveKind.Audio
                        LiveCategory.Pk -> t.pk
                        else -> true
                    }
            }
        }
    }
    val chipCountries = remember(tiles, homeIso) { browseCountries(tiles, homeIso) }
    val topRankById = remember(filtered) {
        val top = filtered.sortedByDescending { it.viewerCount }.take(3)
        buildMap { top.forEachIndexed { i, t -> put(t.id, i + 1) } }
    }

    Box(modifier.fillMaxSize().background(Color(0xFF07070F))) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(rdp(248))
                .background(
                    Brush.verticalGradient(
                        0.00f to Color(0xE8C2410C),
                        0.14f to Color(0xCCEA580C),
                        0.38f to Color(0x889A3412),
                        0.62f to Color(0x447C2D12),
                        1.00f to Color.Transparent,
                    ),
                ),
        )
        Column(Modifier.fillMaxSize().statusBarsPadding()) {
            Row(
                Modifier
                    .fillMaxWidth()
                    .padding(start = rdp(4), end = rdp(8)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    Modifier
                        .weight(1f)
                        .horizontalScroll(rememberScrollState()),
                ) {
                    CategoryTab(copy.t(Copy.LiveMy), category == LiveCategory.My) { category = LiveCategory.My }
                    CategoryTab(copy.t(Copy.LivePopular), category == LiveCategory.Popular) { category = LiveCategory.Popular }
                    CategoryTab(copy.t(Copy.HomeLive), category == LiveCategory.Live) { category = LiveCategory.Live }
                    CategoryTab(copy.t(Copy.LiveParty), category == LiveCategory.Party) { category = LiveCategory.Party }
                    CategoryTab(copy.t(Copy.LivePk), category == LiveCategory.Pk) { category = LiveCategory.Pk }
                }
                Box(
                    Modifier
                        .size(rdp(36))
                        .pressable(onClick = onSearch),
                    contentAlignment = Alignment.Center,
                ) {
                    SearchIcon(size = rdp(18), tint = Color.White)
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
                if (party) {
                    item(span = { GridItemSpan(2) }, key = "party-podium") {
                        PartyHostPodium(
                            hosts = topHosts,
                            modifier = Modifier.padding(top = rdp(10)),
                        )
                    }
                    // party_side carousel | Coming Soon over Ranking. No banners: left stays blank.
                    item(span = { GridItemSpan(2) }, key = "party-side") {
                        val partyBanners by BannerStore.partySide.collectAsState()
                        var partyBannerIdx by remember { mutableIntStateOf(0) }
                        val advanceParty = partyBanners.size > 1
                        LaunchedEffect(advanceParty, partyBanners.size) {
                            if (!advanceParty) return@LaunchedEffect
                            if (partyBannerIdx >= partyBanners.size) partyBannerIdx = 0
                            while (true) {
                                delay(3200)
                                partyBannerIdx = (partyBannerIdx + 1) % partyBanners.size
                            }
                        }
                        val sideTile = rdp(80)
                        val sideGap = rdp(8)
                        val sideHeight = sideTile * 2 + sideGap
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(bottom = rdp(4)),
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                        ) {
                            Box(
                                Modifier
                                    .weight(1f)
                                    .height(sideHeight),
                            ) {
                                if (partyBanners.isNotEmpty()) {
                                    BannerCarousel(
                                        partyBanners,
                                        partyBannerIdx.coerceIn(0, partyBanners.lastIndex),
                                        onDot = { partyBannerIdx = it },
                                        height = sideHeight,
                                        horizontalInset = 0.dp,
                                    )
                                }
                            }
                            Column(
                                Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(sideGap),
                            ) {
                                PartyCpTile(
                                    label = copy.t(Copy.LbCp),
                                    top = topCouple,
                                    onClick = onRankingCouples,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(sideTile),
                                )
                                RankingTile(
                                    modifier = Modifier.fillMaxWidth(),
                                    senders = topSenders,
                                    onClick = onRanking,
                                    height = sideTile,
                                )
                            }
                        }
                    }
                }
                if (showBanners) {
                    item(span = { GridItemSpan(2) }, key = "banner") {
                        Box(Modifier.padding(top = if (party) rdp(0) else rdp(10))) {
                            BannerCarousel(
                                banners,
                                bannerIdx,
                                onDot = { bannerIdx = it },
                                height = if (party) rdp(122) else rdp(150),
                            )
                        }
                    }
                }
                if (popular) {
                    item(span = { GridItemSpan(2) }, key = "extras") {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(top = if (banners.isNotEmpty()) rdp(0) else rdp(10), bottom = rdp(4)),
                            horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                        ) {
                            RankingTile(
                                modifier = Modifier.weight(1f),
                                senders = topSenders,
                                onClick = onRanking,
                            )
                            MallTile(
                                modifier = Modifier.weight(1f),
                                onClick = onMall,
                            )
                        }
                    }
                }
                if (category == LiveCategory.My) {
                    item(span = { GridItemSpan(2) }, key = "my-banner") {
                        MySectionBanner(
                            onOpen = onOpen,
                            onRestoreHost = onRestoreHost,
                            modifier = Modifier.padding(top = rdp(6)),
                        )
                    }
                    item(span = { GridItemSpan(2) }, key = "my-pills") {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(top = rdp(6), bottom = rdp(2)),
                            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            MyListPill(
                                label = copy.t(Copy.LiveRecent),
                                on = myList == MyList.Recent,
                                onClick = { myList = MyList.Recent },
                            )
                            MyListPill(
                                label = copy.t(Copy.LiveFollow),
                                on = myList == MyList.Follow,
                                onClick = { myList = MyList.Follow },
                            )
                        }
                    }
                }
                if (category != LiveCategory.My) {
                    item(span = { GridItemSpan(2) }, key = "countries") {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState())
                                .padding(top = rdp(4), bottom = rdp(6)),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
                        ) {
                            CountryChip(
                                flag = "🔥",
                                label = copy.t(Copy.LiveRecommend),
                                on = country == "ALL",
                                onClick = { country = "ALL" },
                            )
                            chipCountries.forEach { c ->
                                CountryChip(
                                    flag = c.flag,
                                    label = c.label,
                                    on = country.equals(c.code, ignoreCase = true),
                                    onClick = { country = c.code },
                                )
                            }
                            Row(
                                Modifier
                                    .clip(RoundedCornerShape(rdp(20)))
                                    .background(
                                        if (country != "ALL" && chipCountries.none { it.code.equals(country, ignoreCase = true) }) {
                                            Color(0x33F5C14A)
                                        } else {
                                            Color.White.copy(alpha = 0.07f)
                                        },
                                    )
                                    .border(
                                        1.dp,
                                        if (country != "ALL" && chipCountries.none { it.code.equals(country, ignoreCase = true) }) {
                                            Color(0x99F5C14A)
                                        } else {
                                            Color.White.copy(alpha = 0.12f)
                                        },
                                        RoundedCornerShape(rdp(20)),
                                    )
                                    .pressable(onClick = { countryOpen = !countryOpen })
                                    .padding(horizontal = rdp(10), vertical = rdp(6)),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(rdp(4)),
                            ) {
                                val rot by animateFloatAsState(if (countryOpen) 180f else 0f, tween(200), label = "chev")
                                Box(Modifier.graphicsLayer { rotationZ = rot }) {
                                    VectorCanvas(
                                        shapes = listOf(VShape.D("M2 4L5 7L8 4", stroke(Color.White.copy(alpha = 0.7f), 1.4f))),
                                        viewport = 10f,
                                        modifier = Modifier.size(rdp(10)),
                                    )
                                }
                            }
                        }
                    }
                    item(span = { GridItemSpan(2) }, key = "header") {
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(horizontal = rdp(4), vertical = rdp(4)),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            XaniText(
                                when (category) {
                                    LiveCategory.Popular, LiveCategory.Explore -> copy.t(Copy.LiveTrendingNow)
                                    LiveCategory.My -> copy.t(Copy.LiveMy)
                                    LiveCategory.Party, LiveCategory.Audio -> copy.t(Copy.LiveParty)
                                    LiveCategory.Pk -> copy.t(Copy.LivePkBattles)
                                    else -> copy.t(Copy.LiveNow)
                                },
                                Type.LabelBold,
                                color = Color.White,
                                fontSizeOverride = 15f,
                            )
                            Spacer(Modifier.weight(1f))
                            XaniText(
                                copy.t(Copy.LiveCount, "n" to "${filtered.size}"),
                                Type.LabelBold,
                                color = Color(0xFF8B5CF6),
                                fontSizeOverride = 12f,
                            )
                        }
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
                        if (category == LiveCategory.My) {
                            Column(
                                Modifier
                                    .fillMaxWidth()
                                    .padding(top = rdp(36), bottom = rdp(24)),
                                horizontalAlignment = Alignment.CenterHorizontally,
                            ) {
                                Image(
                                    painter = painterResource(R.drawable.my_empty),
                                    contentDescription = null,
                                    contentScale = ContentScale.Fit,
                                    modifier = Modifier.size(rdp(120)),
                                )
                                XaniText(
                                    copy.t(Copy.LiveNoneRecent),
                                    Type.LabelBold,
                                    color = Color.White.copy(alpha = 0.72f),
                                    fontSizeOverride = 15f,
                                    modifier = Modifier.padding(top = rdp(8)),
                                )
                            }
                        } else {
                            Column(
                                Modifier
                                    .fillMaxWidth()
                                    .padding(top = rdp(48), bottom = rdp(24)),
                                horizontalAlignment = Alignment.CenterHorizontally,
                            ) {
                                Box(
                                    Modifier
                                        .size(rdp(64))
                                        .clip(CircleShape)
                                        .background(Color(0x1F8B5CF6))
                                        .border(1.dp, Color(0x408B5CF6), CircleShape),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Box(Modifier.size(rdp(10)).clip(CircleShape).background(Color(0xFFEC4899)))
                                }
                                XaniText(
                                    copy.t(Copy.LiveNoneLive),
                                    Type.LabelBold,
                                    color = Color.White,
                                    fontSizeOverride = 15f,
                                    modifier = Modifier.padding(top = rdp(14)),
                                )
                                XaniText(
                                    copy.t(Copy.LiveNoneLiveSub),
                                    Type.Caption,
                                    color = Color.White.copy(alpha = 0.5f),
                                    fontSizeOverride = 12f,
                                    modifier = Modifier.padding(top = rdp(4)),
                                )
                            }
                        }
                    }
                }
            }
        }

        // Country dropdown — overlay
        if (countryOpen) {
            Box(
                Modifier
                    .fillMaxSize()
                    .pressable(onClick = { countryOpen = false; countryQuery = "" }),
            )
            Column(
                Modifier
                    .align(Alignment.TopCenter)
                    .statusBarsPadding()
                    .padding(top = rdp(56), start = rdp(14), end = rdp(14))
                    .fillMaxWidth()
                    .heightIn(max = rdp(340))
                    .clip(RoundedCornerShape(rdp(18)))
                    .background(Color(0xF7120C23))
                    .border(1.dp, Color(0x408B5CF6), RoundedCornerShape(rdp(18))),
            ) {
                Row(
                    Modifier
                        .fillMaxWidth()
                        .padding(horizontal = rdp(16), vertical = rdp(12)),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(10)),
                ) {
                    SearchGlyph(Color.White.copy(alpha = 0.4f), rdp(14))
                    BasicTextField(
                        value = countryQuery,
                        onValueChange = { countryQuery = it.take(30) },
                        textStyle = Type.Caption.copy(color = Color.White),
                        cursorBrush = SolidColor(Color(0xFF8B5CF6)),
                        singleLine = true,
                        modifier = Modifier.weight(1f),
                        decorationBox = { inner ->
                            Box {
                                if (countryQuery.isEmpty()) {
                                    XaniText(
                                        copy.t(Copy.LiveSearchCountry),
                                        Type.Caption,
                                        color = Color.White.copy(alpha = 0.4f),
                                        fontSizeOverride = 13f,
                                    )
                                }
                                inner()
                            }
                        },
                    )
                }
                Box(Modifier.fillMaxWidth().height(rdp(1)).background(Color.White.copy(alpha = 0.07f)))
                val list = remember(countryQuery) {
                    if (countryQuery.isEmpty()) FeedStore.countries
                    else FeedStore.countries.filter {
                        it.label.contains(countryQuery, ignoreCase = true) ||
                            it.code.contains(countryQuery, ignoreCase = true)
                    }
                }
                if (list.isEmpty()) {
                    XaniText(
                        copy.t(Copy.LiveNoCountries),
                        Type.Caption,
                        color = Color.White.copy(alpha = 0.35f),
                        fontSizeOverride = 13f,
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(vertical = rdp(24)),
                        align = androidx.compose.ui.text.style.TextAlign.Center,
                    )
                } else {
                    LazyColumn {
                        items(list.size, key = { list[it].code }) { i ->
                            val c = list[i]
                            Row(
                                Modifier
                                    .fillMaxWidth()
                                    .pressable(onClick = {
                                        country = c.code
                                        countryOpen = false
                                        countryQuery = ""
                                    })
                                    .padding(horizontal = rdp(18), vertical = rdp(11)),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(rdp(12)),
                            ) {
                                XaniText(c.flag, Type.Label, fontSizeOverride = 20f)
                                XaniText(
                                    c.label,
                                    if (country == c.code) Type.LabelBold else Type.Caption,
                                    color = if (country == c.code) Color.White else Color.White.copy(alpha = 0.72f),
                                    fontSizeOverride = 14f,
                                    modifier = Modifier.weight(1f),
                                )
                                if (country == c.code) {
                                    VectorCanvas(
                                        shapes = listOf(VShape.D("M2 7L5.5 10.5L12 4", stroke(Color(0xFF8B5CF6), 2f))),
                                        viewport = 14f,
                                        modifier = Modifier.size(rdp(14)),
                                    )
                                }
                            }
                        }
                    }
                }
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

/**
 * One face on party_host_podium.webp, as fractions of that image.
 * [top] is the platform's top edge. [diameter] is the face box side
 * divided by the image width, so the box stays square under Fit.
 * Left is rank 2, center is rank 1 (higher), right is rank 3.
 */
private data class PartyStep(val cx: Float, val top: Float, val diameter: Float)

private val PartyStepRank2 = PartyStep(0.17336f, 0.65851f, 0.154f)
private val PartyStepRank1 = PartyStep(0.49926f, 0.59247f, 0.192f)
private val PartyStepRank3 = PartyStep(0.82440f, 0.65851f, 0.154f)

/** Fallback aspect of party_host_podium.webp (1080×292) if the painter has no intrinsic size. */
private const val PARTY_PODIUM_W = 1080f
private const val PARTY_PODIUM_H = 292f

/** Share of the face that tucks under the step so it reads as standing on the platform. */
private const val PARTY_FACE_TUCK = 0.10f

/** Corner radius of a Party host face, as a fraction of the box side. */
private const val PARTY_FACE_CORNER = 0.16f

/**
 * Party hosts podium. Faces are drawn under the step art, so the numbers stay
 * visible. An empty place draws nothing — no placeholder person. A tap opens
 * the host's profile and does not join a room.
 */
@Composable
private fun PartyHostPodium(
    hosts: List<LeaderboardRowData>,
    modifier: Modifier = Modifier,
) {
    val painter = painterResource(R.drawable.party_host_podium)
    val intrinsic = painter.intrinsicSize
    val aspect = if (intrinsic.width > 0f && intrinsic.height > 0f) {
        intrinsic.width / intrinsic.height
    } else {
        PARTY_PODIUM_W / PARTY_PODIUM_H
    }
    BoxWithConstraints(modifier.fillMaxWidth()) {
        val drawW = maxWidth
        // 10% taller than the art's own aspect. Faces use fractions of this box, so they stay on the steps.
        val drawH = if (maxWidth.value > 0f) maxWidth / aspect * 1.1f else rdp(88)
        // Faces first, step art after, so 2 / 1 / 3 stay on top of the boxes.
        // The art is drawn in this layer, not as a child, so a tap still hits the face.
        Box(
            Modifier
                .size(drawW, drawH)
                .drawWithContent {
                    drawContent()
                    val dest = size
                    with(painter) { draw(dest) }
                },
        ) {
            PartyPodiumFace(drawW, drawH, PartyStepRank2, rankingRow(hosts, 2))
            PartyPodiumFace(drawW, drawH, PartyStepRank1, rankingRow(hosts, 1))
            PartyPodiumFace(drawW, drawH, PartyStepRank3, rankingRow(hosts, 3))
        }
    }
}

@Composable
private fun PartyPodiumFace(
    drawW: Dp,
    drawH: Dp,
    step: PartyStep,
    row: LeaderboardRowData?,
) {
    if (row == null) return
    val side = drawW * step.diameter
    val corner = RoundedCornerShape(side * PARTY_FACE_CORNER)
    Box(
        Modifier
            .absoluteOffset(
                x = drawW * step.cx - side / 2f,
                y = drawH * step.top - side * (1f - PARTY_FACE_TUCK),
            )
            .size(side)
            .clip(corner)
            .pressable(onClick = { PersonRouter.open(row.userId) }),
        contentAlignment = Alignment.Center,
    ) {
        PersonAvatar(
            row.userId,
            row.fullName.ifEmpty { row.username },
            row.avatarUrl,
            side,
            shape = corner,
        )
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

/**
 * CP (couple) ranking entry on the Party lane, in place of the old reserved
 * tile. It shows the current No. 1 couple — the two faces rendered exactly the
 * way the couple leaderboard draws them ([LbCoupleFaces]) over the party side
 * art — and a tap opens the ranking already on the Couples tab. With no ranked
 * couple yet (empty board / failed read) it shows the label alone and still
 * opens the board — never a fabricated pair.
 */
@Composable
private fun PartyCpTile(
    label: String,
    top: LeaderboardRowData?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier
            .clip(RoundedCornerShape(rdp(18)))
            .pressable(pressedScale = 0.97f, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Image(
            painter = painterResource(R.drawable.party_side_banner),
            contentDescription = null,
            contentScale = ContentScale.Crop,
            modifier = Modifier.fillMaxSize(),
        )
        XaniText(
            label,
            Type.LabelBold.copy(
                fontWeight = FontWeight.Bold,
                shadow = Shadow(Color.Black.copy(alpha = 0.55f), Offset(0f, 1f), 6f),
            ),
            color = Color.White,
            fontSizeOverride = 13f,
            modifier = Modifier
                .align(Alignment.TopStart)
                .padding(start = rdp(10), top = rdp(8)),
        )
        if (top != null) {
            // Same faces as the ranking entries; the whole tile is one tap
            // target, so the partner face opens the ranking too, not a profile.
            LbCoupleFaces(top, rdp(38), onPartner = onClick)
        }
    }
}

@Composable
private fun BannerCarousel(
    banners: List<BannerData>,
    index: Int,
    onDot: (Int) -> Unit,
    height: Dp = rdp(150),
    /** Full-width carousel keeps a 2dp inset. The Party left slot passes 0 so it fills its half. */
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
            .background(Color(0xFF110C22))
            .border(1.dp, Color.White.copy(alpha = 0.06f), RoundedCornerShape(rdp(16)))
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
            // Host in a decorative ring so the listing reads as faces, with
            // their worn avatar frame (same renderer as profiles) on top.
            Box(
                Modifier
                    .align(Alignment.Center)
                    .size(rdp(118)),
                contentAlignment = Alignment.Center,
            ) {
                LiveCardRing()
                PersonAvatar(
                    tile.hostId,
                    tile.name,
                    tile.avatarUrl,
                    rdp(78),
                    frameUrl = tile.frameUrl,
                    frameMime = tile.frameMime,
                )
            }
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
                Spacer(Modifier.weight(1f))
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(Color.Black.copy(alpha = 0.55f))
                        .padding(horizontal = rdp(7), vertical = rdp(3)),
                ) {
                    XaniText(tile.flag, Type.Label, fontSizeOverride = 13f)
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
                        frameUrl = tile.frameUrl,
                        frameMime = tile.frameMime,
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
                        color = Color.White,
                        fontSizeOverride = 11f,
                        maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
                    )
                    XaniText(
                        tile.host,
                        Type.Caption,
                        color = Color.White.copy(alpha = 0.4f),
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
                    XaniText(tile.diamonds, Type.LabelBold, color = Color(0xFFC4B5FD), fontSizeOverride = 10f, maxLines = 1)
                }
            }
            Row(Modifier.fillMaxWidth().padding(top = rdp(4))) {
                // The title is whatever the host typed: one line, truncated
                // inside the card, with no neighbour to collide with.
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(6)))
                        .background(Color.White.copy(alpha = 0.07f))
                        .padding(horizontal = rdp(7), vertical = rdp(1.5f)),
                ) {
                    XaniText(
                        tile.category,
                        Type.Caption,
                        color = Color.White.copy(alpha = 0.5f),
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
            .background(Color(0xFF110C22))
            .border(1.dp, Color.White.copy(alpha = 0.06f), RoundedCornerShape(rdp(14)))
            .pressable(role = Role.Button, pressedScale = 0.97f, onClick = onClick)
            .padding(rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (tile.avatarUrl.isNotEmpty()) {
            PersonAvatar(
                tile.hostId,
                tile.name,
                tile.avatarUrl,
                rdp(56),
                frameUrl = tile.frameUrl,
                frameMime = tile.frameMime,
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
                    color = Color.White,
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
                color = Color.White.copy(alpha = 0.5f),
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
                    EyeGlyph(tint = Color.White.copy(alpha = 0.6f))
                    XaniText(tile.viewers, Type.LabelBold, color = Color.White.copy(alpha = 0.72f), fontSizeOverride = 10f)
                }
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(rdp(2)),
                ) {
                    XaniText("💎", Type.Caption, fontSizeOverride = 10f)
                    XaniText(tile.diamonds, Type.LabelBold, color = Color(0xFFC4B5FD), fontSizeOverride = 10f, maxLines = 1)
                }
                if (tile.locked || tile.friendsOnly) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(rdp(3)),
                    ) {
                        LockGlyph(tint = Color.White.copy(alpha = 0.6f))
                        XaniText(
                            copy.t(if (tile.locked) Copy.LivePrivate else Copy.LiveFriends),
                            Type.LabelBold,
                            color = Color.White.copy(alpha = 0.72f),
                            fontSizeOverride = 9f,
                        )
                    }
                }
                Spacer(Modifier.weight(1f))
                XaniText(tile.flag, Type.Label, fontSizeOverride = 14f)
            }
        }
    }
}

/** Ornamental ring behind the host face — not a trophy, not the worn frame. */
@Composable
private fun LiveCardRing() {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(36f, 36f, 34f, stroke(Color(0xFFF5C14A), 2.4f)),
            VShape.Circle(36f, 36f, 31f, stroke(Color(0xAA8B5CF6), 1.4f)),
            VShape.D("M36 4l1.6 3.2M68 36l-3.2 1.6M36 68l-1.6-3.2M4 36l3.2-1.6", stroke(Color(0xFFF5C14A), 1.8f)),
            VShape.D("M14 14l2.2 2.2M58 14l-2.2 2.2M58 58l-2.2-2.2M14 58l2.2-2.2", stroke(Color(0xFFE879F9), 1.5f)),
        ),
        viewport = 72f,
        modifier = Modifier.size(rdp(118)),
    )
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
            ?: LiveCountry(c, "🌍", c)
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
