package app.xani.feature.home

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextAlign
import app.xani.core.net.LeaderboardRowData
import app.xani.core.net.Xani
import app.xani.feature.roles.RolesRouter
import app.xani.feature.social.PersonAvatar
import app.xani.feature.social.PersonRouter
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

/**
 * Live leaderboards behind the trophy on the Live lane: top gift senders
 * (coins spent gifting), top hosts (diamonds earned from gifts), top
 * agencies (whole-downline gift earnings), top creators, and top gamers
 * (coins credited as game wins), each over daily / weekly / monthly /
 * all-time windows. Top 3 stand on a podium — rank 1 centred, larger,
 * crowned — the rest (to 15) list below.
 *
 * Every board the user opens is kept for the life of the screen, so tab
 * flips re-render instantly with no refetch and no spinner; the server
 * itself caches each board for 15 minutes, so even the fetches are cheap.
 */

private val LbGold = Color(0xFFFFC94D)
private val LbSilver = Color(0xFFC7CEDC)
private val LbBronze = Color(0xFFD98E5A)
private val LbDim = Color.White.copy(alpha = 0.55f)
private val LbCard = Color.White.copy(alpha = 0.06f)

private val lbKinds = listOf("senders", "hosts", "agencies", "creators", "gamers")
private val lbPeriods = listOf("daily", "weekly", "monthly", "total")

private fun rankColor(rank: Int) = when (rank) {
    1 -> LbGold
    2 -> LbSilver
    else -> LbBronze
}

/**
 * The gamers board's level badge: the winning-ranking level the server graded.
 * Null on every other board, and on this one until a ladder is configured, so
 * no row grows a blank line. Earnings sit on a separate line via [lbRankEarned].
 */
private fun lbRankLevel(copy: Copy, row: LeaderboardRowData): String? {
    if (row.level <= 0) return null
    return if (row.levelTitle.isNotBlank()) {
        copy.t(Copy.GameRankBoardLevelNamed, "l" to row.level.toString(), "t" to row.levelTitle)
    } else {
        copy.t(Copy.GameRankBoardLevel, "l" to row.level.toString())
    }
}

/** Ranking reward total for a gamers-board row; null when nothing has paid yet. */
private fun lbRankEarned(copy: Copy, row: LeaderboardRowData): String? {
    if (row.rewardsTotal <= 0L) return null
    return copy.t(Copy.GameRankBoardEarned, "n" to lbAmount(row.rewardsTotal))
}

/** 1 234 567 → "1.2M": totals stay readable at any scale. */
private fun lbAmount(n: Long): String = when {
    n >= 1_000_000_000L -> "%.1fB".format(n / 1_000_000_000.0)
    n >= 1_000_000L -> "%.1fM".format(n / 1_000_000.0)
    n >= 10_000L -> "%.1fK".format(n / 1_000.0)
    else -> n.toString()
}

@Composable
internal fun LeaderboardScreen(copy: Copy, onClose: () -> Unit) {
    var kind by rememberSaveable { mutableStateOf("senders") }
    var period by rememberSaveable { mutableStateOf("daily") }
    // Session cache: each board loads once per screen; tab flips are instant.
    val boards = remember { mutableStateMapOf<String, List<LeaderboardRowData>>() }
    var loading by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }

    val key = "$kind:$period"
    LaunchedEffect(key) {
        if (boards.containsKey(key)) return@LaunchedEffect
        loading = true
        error = ""
        val r = Xani.leaderboard.board(kind, period)
        val v = r.value
        if (v != null) boards[key] = v.items else error = r.message
        loading = false
    }
    BackHandler(onBack = onClose)

    Column(
        Modifier
            .fillMaxSize()
            .background(Color(0xFF0B0B12))
            .statusBarsPadding()
            .navigationBarsPadding(),
    ) {
        // Header
        Row(
            Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(12)),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(
                Modifier
                    .size(rdp(34))
                    .clip(CircleShape)
                    .background(LbCard)
                    .pressable(onClick = onClose),
                contentAlignment = Alignment.Center,
            ) {
                VectorCanvas(
                    shapes = listOf(VShape.D("M13 4L6 11l7 7", stroke(Color.White, 2f))),
                    viewport = 22f,
                    modifier = Modifier.size(rdp(18)),
                )
            }
            Spacer(Modifier.width(rdp(12)))
            XaniText(
                copy.t(Copy.LbTitle), Type.H2, color = Color.White,
                fontSizeOverride = 18f, modifier = Modifier.weight(1f),
            )
            if (loading) Spinner(rdp(18), LbGold)
        }

        // Category tabs — each board reads differently (coins / diamonds / agency).
        // Five kinds: scroll sideways rather than squeeze equal-width cells.
        Row(
            Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = rdp(16)),
            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
        ) {
            lbKinds.forEach { k ->
                val label = when (k) {
                    "hosts" -> copy.t(Copy.LbHosts)
                    "agencies" -> copy.t(Copy.LbAgencies)
                    "creators" -> copy.t(Copy.LbCreators)
                    "gamers" -> copy.t(Copy.LbGamers)
                    else -> copy.t(Copy.LbSenders)
                }
                val active = kind == k
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(12)))
                        .background(if (active) LbGold else LbCard)
                        .pressable(onClick = { kind = k })
                        .padding(horizontal = rdp(12), vertical = rdp(9)),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        label, Type.LabelBold, maxLines = 1,
                        color = if (active) Color.Black else Color.White,
                        fontSizeOverride = 12f,
                    )
                }
            }
        }

        // Period chips
        Row(
            Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState())
                .padding(horizontal = rdp(16), vertical = rdp(10)),
            horizontalArrangement = Arrangement.spacedBy(rdp(8)),
        ) {
            lbPeriods.forEach { p ->
                val label = when (p) {
                    "weekly" -> copy.t(Copy.LbWeekly)
                    "monthly" -> copy.t(Copy.LbMonthly)
                    "total" -> copy.t(Copy.LbTotal)
                    else -> copy.t(Copy.LbDaily)
                }
                val active = period == p
                Box(
                    Modifier
                        .clip(RoundedCornerShape(rdp(10)))
                        .background(if (active) Color.White else LbCard)
                        .pressable(onClick = { period = p })
                        .padding(horizontal = rdp(14), vertical = rdp(7)),
                ) {
                    XaniText(
                        label, Type.LabelBold, maxLines = 1,
                        color = if (active) Color.Black else LbDim,
                        fontSizeOverride = 12f,
                    )
                }
            }
        }

        val rows = boards[key]
        when {
            rows == null && error.isNotEmpty() -> LbMessage(error)
            rows == null -> Unit // first load; spinner is in the header
            rows.isEmpty() -> LbMessage(copy.t(Copy.LbEmpty))
            else -> {
                val isAgency = kind == "agencies"
                val isCreator = kind == "creators"
                val unit = if (kind == "senders" || kind == "gamers") "\uD83E\uDE99" else "\uD83D\uDC8E" // 🪙 / 💎
                LazyColumn(Modifier.fillMaxSize()) {
                    item(key = "podium") {
                        LbPodium(copy, rows.take(3), unit, isAgency, isCreator, onClose)
                    }
                    items(rows.drop(3), key = { it.rank }) { row ->
                        LbRow(copy, row, unit, isAgency, isCreator, onClose)
                    }
                    item(key = "tail") { Spacer(Modifier.height(rdp(24))) }
                }
            }
        }
    }
}

@Composable
private fun LbMessage(text: String) {
    Box(Modifier.fillMaxSize().padding(rdp(32)), contentAlignment = Alignment.Center) {
        XaniText(text, Type.Label, color = LbDim, align = TextAlign.Center)
    }
}

/** Ranks 2 · 1 · 3 — the winner centred, raised, larger and crowned. */
@Composable
private fun LbPodium(
    copy: Copy,
    top: List<LeaderboardRowData>,
    unit: String,
    isAgency: Boolean,
    isCreator: Boolean,
    onClose: () -> Unit,
) {
    val first = top.getOrNull(0)
    val second = top.getOrNull(1)
    val third = top.getOrNull(2)
    Row(
        Modifier.fillMaxWidth().padding(horizontal = rdp(16), vertical = rdp(16)),
        verticalAlignment = Alignment.Bottom,
    ) {
        Box(Modifier.weight(1f), contentAlignment = Alignment.BottomCenter) {
            second?.let { LbPodiumSlot(copy, it, unit, isAgency, isCreator, big = false, onClose) }
        }
        Box(Modifier.weight(1.2f), contentAlignment = Alignment.BottomCenter) {
            first?.let { LbPodiumSlot(copy, it, unit, isAgency, isCreator, big = true, onClose) }
        }
        Box(Modifier.weight(1f), contentAlignment = Alignment.BottomCenter) {
            third?.let { LbPodiumSlot(copy, it, unit, isAgency, isCreator, big = false, onClose) }
        }
    }
}

@Composable
private fun LbPodiumSlot(
    copy: Copy,
    row: LeaderboardRowData,
    unit: String,
    isAgency: Boolean,
    isCreator: Boolean,
    big: Boolean,
    onClose: () -> Unit,
) {
    val ring = rankColor(row.rank)
    val avatar = if (big) rdp(84) else rdp(64)
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier.pressable(onClick = { PersonRouter.open(row.userId) }),
    ) {
        if (big) {
            LbCrown(size = rdp(26))
            Spacer(Modifier.height(rdp(2)))
        }
        Box(contentAlignment = Alignment.BottomCenter) {
            Box(
                Modifier
                    .size(avatar + rdp(8))
                    .border(rdp(2.5f), ring, CircleShape)
                    .padding(rdp(4)),
                contentAlignment = Alignment.Center,
            ) {
                PersonAvatar(row.userId, row.username, row.avatarUrl, size = avatar)
            }
            // Rank badge sits on the ring's bottom edge.
            Box(
                Modifier
                    .size(rdp(20))
                    .clip(CircleShape)
                    .background(ring),
                contentAlignment = Alignment.Center,
            ) {
                XaniText("${row.rank}", Type.LabelBold, color = Color.Black, fontSizeOverride = 11f)
            }
        }
        Spacer(Modifier.height(rdp(6)))
        XaniText(
            row.fullName.ifEmpty { row.username }, Type.LabelBold, color = Color.White,
            maxLines = 1, fontSizeOverride = if (big) 14f else 12f,
        )
        XaniText("$unit ${lbAmount(row.total)}", Type.LabelBold, color = ring, fontSizeOverride = if (big) 14f else 12f)
        if (isCreator) {
            XaniText(
                copy.t(Copy.LbViews, "n" to lbAmount(row.views)),
                Type.Label, color = LbDim, fontSizeOverride = 10f,
            )
        }
        lbRankLevel(copy, row)?.let {
            XaniText(it, Type.Label, color = LbDim, fontSizeOverride = 10f)
        }
        lbRankEarned(copy, row)?.let {
            XaniText(it, Type.Label, color = LbDim, fontSizeOverride = 10f)
        }
        if (isAgency) {
            XaniText(
                copy.t(Copy.LbMembers, "n" to row.members.toString()),
                Type.Label, color = LbDim, fontSizeOverride = 10f,
            )
            if (row.joinCode.isNotEmpty()) {
                Spacer(Modifier.height(rdp(5)))
                LbJoinButton(copy) {
                    RolesRouter.openJoin(row.joinCode, row.joinRole)
                    onClose()
                }
            }
        }
    }
}

/** Ranks 4+ as plain rows. */
@Composable
private fun LbRow(
    copy: Copy,
    row: LeaderboardRowData,
    unit: String,
    isAgency: Boolean,
    isCreator: Boolean,
    onClose: () -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .pressable(onClick = { PersonRouter.open(row.userId) })
            .padding(horizontal = rdp(20), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(
            "${row.rank}", Type.LabelBold, color = LbDim,
            fontSizeOverride = 13f, modifier = Modifier.width(rdp(24)),
        )
        PersonAvatar(row.userId, row.username, row.avatarUrl, size = rdp(40))
        Spacer(Modifier.width(rdp(12)))
        Column(Modifier.weight(1f)) {
            XaniText(
                row.fullName.ifEmpty { row.username }, Type.LabelBold,
                color = Color.White, maxLines = 1, fontSizeOverride = 13f,
            )
            if (isAgency) {
                XaniText(
                    copy.t(Copy.LbMembers, "n" to row.members.toString()),
                    Type.Label, color = LbDim, fontSizeOverride = 11f,
                )
            }
            if (isCreator) {
                XaniText(
                    copy.t(Copy.LbViews, "n" to lbAmount(row.views)),
                    Type.Label, color = LbDim, fontSizeOverride = 11f,
                )
            }
            lbRankLevel(copy, row)?.let {
                XaniText(it, Type.Label, color = LbDim, fontSizeOverride = 11f)
            }
            lbRankEarned(copy, row)?.let {
                XaniText(it, Type.Label, color = LbDim, fontSizeOverride = 11f)
            }
        }
        XaniText("$unit ${lbAmount(row.total)}", Type.LabelBold, color = Color.White, fontSizeOverride = 13f)
        if (isAgency && row.joinCode.isNotEmpty()) {
            Spacer(Modifier.width(rdp(10)))
            LbJoinButton(copy) {
                RolesRouter.openJoin(row.joinCode, row.joinRole)
                onClose()
            }
        }
    }
}

@Composable
private fun LbJoinButton(copy: Copy, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(9)))
            .background(LbGold)
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(5)),
    ) {
        XaniText(copy.t(Copy.LbJoin), Type.LabelBold, color = Color.Black, fontSizeOverride = 11f)
    }
}

/** A small filled crown, perched above the winner's ring. */
@Composable
private fun LbCrown(size: androidx.compose.ui.unit.Dp) {
    VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M3 17L1.5 6.5 7 10.5 11 4l4 6.5 5.5-4L19 17H3z",
                fill(LbGold),
            ),
            VShape.D("M3 19.5h16", stroke(LbGold, 2f)),
        ),
        viewport = 22f,
        modifier = Modifier.size(size),
    )
}
