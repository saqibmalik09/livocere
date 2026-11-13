package app.xani.feature.home

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import app.xani.R
import app.xani.core.net.LeaderboardRowData
import app.xani.core.net.Xani
import app.xani.feature.roles.RolesRouter
import app.xani.feature.social.FrameStore
import app.xani.feature.social.NameBadge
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
import java.time.DayOfWeek
import java.time.Duration
import java.time.Instant
import java.time.ZoneOffset
import java.time.temporal.TemporalAdjusters
import kotlinx.coroutines.delay

/**
 * Live leaderboards behind the trophy on the Live lane: top gift senders
 * (coins spent gifting), top hosts (diamonds earned from gifts), top
 * agencies (whole-downline gift earnings), top gamers (coins credited
 * as game wins), and top couples (one partner each, coins between them),
 * each over daily / weekly / monthly / all-time windows.
 * Creator remains on the API; it is not shown in the tab row.
 *
 * Top 3 stand on a podium — rank 2 left, rank 1 centred and taller, rank 3
 * right — the rest (to 15) list below. Every board the user opens is kept
 * for the life of the screen, so tab flips re-render instantly; the server
 * itself caches each board for 15 minutes.
 */

private val LbGold = Color(0xFFFFD56A)
private val LbGoldDeep = Color(0xFFD4A017)
private val LbGoldSoft = Color(0xFFFFE9B0)
private val LbSilver = Color(0xFFD7DEEA)
private val LbBronze = Color(0xFFE09A5C)
private val LbPink = Color(0xFFFF2E92)
private val LbPinkDeep = Color(0xFFC2185B)
private val LbCream = Color(0xFFE8D5B5)
private val LbDim = Color.White.copy(alpha = 0.62f)
private val LbInk = Color(0xFF1A0810)

private val lbKinds = listOf("senders", "hosts", "couples", "agencies", "gamers")
private val lbPeriods = listOf("daily", "weekly", "monthly", "total")

private fun rankColor(rank: Int) = when (rank) {
    1 -> LbGold
    2 -> LbSilver
    else -> LbBronze
}

/** 1 234 567 → "1.2M": totals stay readable at any scale. */
private fun lbAmount(n: Long): String = when {
    n >= 1_000_000_000L -> "%.1fB".format(n / 1_000_000_000.0)
    n >= 1_000_000L -> "%.1fM".format(n / 1_000_000.0)
    n >= 10_000L -> "%.1fK".format(n / 1_000.0)
    else -> n.toString()
}

private fun lbKindLabel(copy: Copy, kind: String) = when (kind) {
    "hosts" -> copy.t(Copy.LbHosts)
    "agencies" -> copy.t(Copy.LbAgencies)
    "creators" -> copy.t(Copy.LbCreators)
    "gamers" -> copy.t(Copy.LbGamers)
    "couples" -> copy.t(Copy.LbCp)
    else -> copy.t(Copy.LbSenders)
}

private fun lbPeriodLabel(copy: Copy, period: String) = when (period) {
    "weekly" -> copy.t(Copy.LbWeekly)
    "monthly" -> copy.t(Copy.LbMonthly)
    "total" -> copy.t(Copy.LbTotal)
    else -> copy.t(Copy.LbDaily)
}

@Composable
internal fun LeaderboardScreen(copy: Copy, onClose: () -> Unit, initialKind: String = "senders") {
    var kind by rememberSaveable { mutableStateOf(initialKind) }
    var period by rememberSaveable { mutableStateOf("daily") }
    val boards = remember { mutableStateMapOf<String, List<LeaderboardRowData>>() }
    var loading by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    val badges by FrameStore.badges.collectAsState()

    // Creator is hidden from the tab row; a saved selection falls back to senders
    // without fetching that board.
    LaunchedEffect(kind) {
        if (kind !in lbKinds) kind = lbKinds.first()
    }
    val activeKind = if (kind in lbKinds) kind else lbKinds.first()

    val key = "$activeKind:$period"
    LaunchedEffect(key) {
        if (boards.containsKey(key)) return@LaunchedEffect
        loading = true
        error = ""
        val r = Xani.leaderboard.board(activeKind, period)
        val v = r.value
        if (v != null) boards[key] = v.items else error = r.message
        loading = false
    }
    BackHandler(onBack = onClose)

    Box(Modifier.fillMaxSize()) {
        Image(
            painter = painterResource(R.drawable.lb_player_ranking_bg),
            contentDescription = null,
            contentScale = ContentScale.Crop,
            alignment = Alignment.TopCenter,
            modifier = Modifier.fillMaxSize(),
        )

        Column(
            Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding(),
        ) {
            LbHeader(
                copy = copy,
                kind = activeKind,
                loading = loading,
                onClose = onClose,
                onKind = { kind = it },
            )
            Spacer(Modifier.fillMaxWidth().height(rdp(26)))
            LbPeriodPills(copy = copy, period = period, onPeriod = { period = it })

            val rows = boards[key]
            val isAgency = activeKind == "agencies"
            val isCreator = activeKind == "creators"
            val isCouple = activeKind == "couples"
            val unit = if (activeKind == "senders" || activeKind == "gamers") "\uD83E\uDE99" else "\uD83D\uDC8E"
            if (isCouple) LbPeriodCountdown(copy, period)
            if (!rows.isNullOrEmpty()) {
                if (isCouple) LbCpPodium(rows.take(3))
                else LbPodium(copy, rows.take(3), unit, isAgency, isCreator, badges, onClose)
            }
            Box(Modifier.weight(1f).fillMaxWidth()) {
                when {
                    rows == null && error.isNotEmpty() -> LbMessage(error)
                    rows == null -> Unit
                    rows.isEmpty() -> LbMessage(copy.t(Copy.LbEmpty))
                    else -> LazyColumn(Modifier.fillMaxSize()) {
                        items(rows.drop(3), key = { it.rank }) { row ->
                            if (isCouple) LbCpRow(row) else LbRow(copy, row, unit, isAgency, isCreator, badges, onClose)
                        }
                        item(key = "tail") { Spacer(Modifier.height(rdp(24))) }
                    }
                }
            }
        }
    }
}

@Composable
private fun LbHeader(
    copy: Copy,
    kind: String,
    loading: Boolean,
    onClose: () -> Unit,
    onKind: (String) -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = rdp(8), end = rdp(12), top = rdp(6), bottom = rdp(4)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            Modifier
                .size(rdp(36))
                .pressable(onClick = onClose),
            contentAlignment = Alignment.Center,
        ) {
            VectorCanvas(
                shapes = listOf(VShape.D("M14 4L7 11l7 7", stroke(LbGoldSoft, 2.2f))),
                viewport = 22f,
                modifier = Modifier.size(rdp(18)),
            )
        }
        Row(
            Modifier
                .weight(1f)
                .horizontalScroll(rememberScrollState()),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(rdp(6)),
        ) {
            lbKinds.forEach { k ->
                val active = kind == k
                Column(
                    Modifier
                        .clip(RoundedCornerShape(rdp(8)))
                        .pressable(onClick = { onKind(k) })
                        .padding(horizontal = rdp(8), vertical = rdp(6)),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    XaniText(
                        lbKindLabel(copy, k),
                        Type.LabelBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        color = if (active) LbGold else LbCream.copy(alpha = 0.72f),
                        fontSizeOverride = 13f,
                    )
                    Box(
                        Modifier
                            .padding(top = rdp(4))
                            .width(rdp(22))
                            .height(rdp(2))
                            .clip(RoundedCornerShape(rdp(1)))
                            .background(if (active) LbGold else Color.Transparent),
                    )
                }
            }
        }
        if (loading) Spinner(rdp(18), LbGold) else Spacer(Modifier.width(rdp(18)))
    }
}

@Composable
private fun LbPeriodPills(copy: Copy, period: String, onPeriod: (String) -> Unit) {
    val capsule = RoundedCornerShape(rdp(22))
    Row(
        Modifier
            .fillMaxWidth()
            .padding(horizontal = rdp(20), vertical = rdp(6))
            .background(Color(0x33000000), capsule)
            .border(1.dp, LbGold.copy(alpha = 0.55f), capsule)
            .clip(capsule)
            .padding(rdp(3)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        lbPeriods.forEach { p ->
            val active = period == p
            Box(
                Modifier
                    .weight(1f)
                    .clip(RoundedCornerShape(rdp(18)))
                    .background(
                        if (active) Brush.horizontalGradient(listOf(LbPink, LbPinkDeep))
                        else Brush.horizontalGradient(listOf(Color.Transparent, Color.Transparent)),
                    )
                    .pressable(onClick = { onPeriod(p) })
                    .padding(vertical = rdp(7), horizontal = rdp(4)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    lbPeriodLabel(copy, p),
                    Type.LabelBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    color = if (active) Color.White else LbCream.copy(alpha = 0.82f),
                    fontSizeOverride = 11f,
                )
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
    badges: Map<Long, FrameStore.Frame>,
    onClose: () -> Unit,
) {
    val first = top.getOrNull(0)
    val second = top.getOrNull(1)
    val third = top.getOrNull(2)
    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = rdp(10), end = rdp(10), top = rdp(8), bottom = rdp(6)),
        verticalAlignment = Alignment.Bottom,
    ) {
        Box(Modifier.weight(1f), contentAlignment = Alignment.BottomCenter) {
            second?.let { LbPodiumSlot(copy, it, unit, isAgency, isCreator, badges, big = false, onClose) }
        }
        Box(Modifier.weight(1.18f), contentAlignment = Alignment.BottomCenter) {
            first?.let { LbPodiumSlot(copy, it, unit, isAgency, isCreator, badges, big = true, onClose) }
        }
        Box(Modifier.weight(1f), contentAlignment = Alignment.BottomCenter) {
            third?.let { LbPodiumSlot(copy, it, unit, isAgency, isCreator, badges, big = false, onClose) }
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
    badges: Map<Long, FrameStore.Frame>,
    big: Boolean,
    onClose: () -> Unit,
) {
    val ring = rankColor(row.rank)
    val avatar = if (big) rdp(78) else rdp(60)
    val badge = badges[row.userId]
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .fillMaxWidth()
            .pressable(onClick = { PersonRouter.open(row.userId) }),
    ) {
        if (big) {
            LbCrown(size = rdp(26))
            Spacer(Modifier.height(rdp(2)))
        } else {
            Spacer(Modifier.height(rdp(12)))
        }
        Box(contentAlignment = Alignment.BottomCenter) {
            Box(
                Modifier
                    .size(avatar + rdp(10))
                    .border(rdp(2.4f), Brush.linearGradient(listOf(LbGoldSoft, ring, LbGoldDeep)), CircleShape)
                    .padding(rdp(4)),
                contentAlignment = Alignment.Center,
            ) {
                PersonAvatar(row.userId, row.username, row.avatarUrl, size = avatar)
            }
            Box(
                Modifier
                    .offset(y = rdp(4))
                    .size(rdp(20))
                    .clip(CircleShape)
                    .background(Brush.radialGradient(listOf(LbGoldSoft, ring)))
                    .border(1.dp, LbGoldDeep.copy(alpha = 0.7f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                XaniText("${row.rank}", Type.LabelBold, color = LbInk, fontSizeOverride = 11f)
            }
        }
        Spacer(Modifier.height(rdp(10)))
        LbPedestal(tall = big) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(4)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.Center,
            ) {
                XaniText(
                    row.fullName.ifEmpty { row.username },
                    Type.LabelBold,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    align = TextAlign.Center,
                    fontSizeOverride = if (big) 12f else 11f,
                    modifier = Modifier.widthIn(max = rdp(if (big) 96 else 78)).weight(1f, fill = false),
                )
                if (badge != null && badge.url.isNotEmpty()) {
                    Spacer(Modifier.width(rdp(3)))
                    NameBadge(badge.url, badge.mime, rdp(13))
                }
            }
            XaniText(
                "$unit ${lbAmount(row.total)}",
                Type.LabelBold,
                color = LbGold,
                fontSizeOverride = if (big) 13f else 11f,
            )
            if (isCreator) {
                XaniText(
                    copy.t(Copy.LbViews, "n" to lbAmount(row.views)),
                    Type.Label, color = LbDim, fontSizeOverride = 9f,
                )
            }
            if (isAgency) {
                XaniText(
                    copy.t(Copy.LbMembers, "n" to row.members.toString()),
                    Type.Label, color = LbDim, fontSizeOverride = 9f,
                )
            }
        }
        if (isAgency && row.joinCode.isNotEmpty()) {
            Spacer(Modifier.height(rdp(6)))
            LbJoinButton(copy) {
                RolesRouter.openJoin(row.joinCode, row.joinRole)
                onClose()
            }
        }
    }
}

@Composable
private fun LbPedestal(tall: Boolean, content: @Composable ColumnScope.() -> Unit) {
    val h = if (tall) rdp(102) else rdp(84)
    Box(Modifier.fillMaxWidth().height(h)) {
        Canvas(Modifier.fillMaxSize()) {
            val path = Path()
            val topPad = size.width * 0.10f
            path.moveTo(topPad, 0f)
            path.lineTo(size.width - topPad, 0f)
            path.lineTo(size.width * 0.96f, size.height)
            path.lineTo(size.width * 0.04f, size.height)
            path.close()
            val fill = if (tall) {
                Brush.verticalGradient(
                    listOf(Color(0xCCB44A88), Color(0xE65A186C), Color(0xF22A0848)),
                )
            } else {
                Brush.verticalGradient(
                    listOf(Color(0xBB8A2A90), Color(0xE6481460), Color(0xF2200838)),
                )
            }
            drawPath(path, fill)
            drawPath(
                path,
                brush = Brush.linearGradient(listOf(LbGoldSoft.copy(alpha = 0.95f), LbGoldDeep.copy(alpha = 0.8f))),
                style = Stroke(width = 1.6.dp.toPx(), cap = StrokeCap.Round),
            )
        }
        Column(
            Modifier
                .fillMaxSize()
                .padding(start = rdp(5), top = rdp(12), end = rdp(5), bottom = rdp(8)),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(rdp(2), Alignment.Top),
            content = content,
        )
    }
}

/** Ranks 4+ as rows under the podium. */
@Composable
private fun LbRow(
    copy: Copy,
    row: LeaderboardRowData,
    unit: String,
    isAgency: Boolean,
    isCreator: Boolean,
    badges: Map<Long, FrameStore.Frame>,
    onClose: () -> Unit,
) {
    val badge = badges[row.userId]
    Row(
        Modifier
            .fillMaxWidth()
            .pressable(onClick = { PersonRouter.open(row.userId) })
            .padding(horizontal = rdp(18), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(
            row.rank.toString().padStart(2, '0'),
            Type.LabelBold,
            color = LbGold.copy(alpha = 0.85f),
            fontSizeOverride = 13f,
            modifier = Modifier.width(rdp(28)),
        )
        PersonAvatar(row.userId, row.username, row.avatarUrl, size = rdp(42))
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                XaniText(
                    row.fullName.ifEmpty { row.username },
                    Type.LabelBold,
                    color = Color.White,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    fontSizeOverride = 13f,
                    modifier = Modifier.weight(1f, fill = false),
                )
                if (badge != null && badge.url.isNotEmpty()) {
                    Spacer(Modifier.width(rdp(4)))
                    NameBadge(badge.url, badge.mime, rdp(16))
                }
            }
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
        }
        XaniText(
            "$unit ${lbAmount(row.total)}",
            Type.LabelBold,
            color = LbGold,
            fontSizeOverride = 13f,
        )
        if (isAgency && row.joinCode.isNotEmpty()) {
            Spacer(Modifier.width(rdp(10)))
            LbJoinButton(copy) {
                RolesRouter.openJoin(row.joinCode, row.joinRole)
                onClose()
            }
        }
    }
}

/** Time left in the UTC period the boards already use. Hidden for all-time. */
private fun lbRemain(period: String, nowMs: Long): String? {
    val now = Instant.ofEpochMilli(nowMs).atZone(ZoneOffset.UTC)
    val end = when (period) {
        "daily" -> now.toLocalDate().plusDays(1).atStartOfDay(ZoneOffset.UTC)
        "weekly" -> now.toLocalDate().with(TemporalAdjusters.next(DayOfWeek.MONDAY)).atStartOfDay(ZoneOffset.UTC)
        "monthly" -> now.toLocalDate().withDayOfMonth(1).plusMonths(1).atStartOfDay(ZoneOffset.UTC)
        else -> return null
    }
    val secs = Duration.between(now.toInstant(), end.toInstant()).seconds.coerceAtLeast(0)
    val h = secs / 3600
    val m = (secs % 3600) / 60
    val s = secs % 60
    return "%02d:%02d:%02d".format(h, m, s)
}

/** Countdown under the period pills. Only composed on the CP tab, so the other boards keep their layout. */
@Composable
private fun LbPeriodCountdown(copy: Copy, period: String) {
    var nowMs by remember { mutableStateOf(System.currentTimeMillis()) }
    LaunchedEffect(period) {
        if (period == "total") return@LaunchedEffect
        while (true) {
            nowMs = System.currentTimeMillis()
            delay(1_000)
        }
    }
    val remain = lbRemain(period, nowMs) ?: return
    XaniText(
        copy.t(Copy.LbCountdown, "t" to remain),
        Type.Label,
        color = LbCream.copy(alpha = 0.9f),
        fontSizeOverride = 12f,
        modifier = Modifier.padding(start = rdp(18), top = rdp(2), bottom = rdp(2)),
    )
}

private fun lbPersonName(full: String, username: String) = full.ifEmpty { username }

/** Two faces, the second overlapping the first. The partner face opens that profile. */
@Composable
internal fun LbCoupleFaces(row: LeaderboardRowData, size: Dp, onPartner: () -> Unit) {
    if (row.partnerUserId == 0L) {
        PersonAvatar(row.userId, row.username, row.avatarUrl, size)
        return
    }
    val shift = size * 0.48f
    Box(Modifier.width(size + shift).height(size)) {
        PersonAvatar(row.userId, row.username, row.avatarUrl, size)
        Box(
            Modifier
                .offset(x = shift)
                .pressable(onClick = onPartner),
        ) {
            PersonAvatar(row.partnerUserId, row.partnerUsername, row.partnerAvatarUrl, size)
        }
        Box(
            Modifier
                .align(Alignment.Center)
                .size(rdp(14))
                .clip(CircleShape)
                .background(LbPink)
                .border(1.dp, Color.White.copy(alpha = 0.85f), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            XaniText("\u2665", Type.LabelBold, color = Color.White, fontSizeOverride = 8f)
        }
    }
}

/** Ranks 2 · 1 · 3 for a couple: two faces, both names, one shared score. */
@Composable
private fun LbCpPodium(top: List<LeaderboardRowData>) {
    val first = top.getOrNull(0)
    val second = top.getOrNull(1)
    val third = top.getOrNull(2)
    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = rdp(10), end = rdp(10), top = rdp(8), bottom = rdp(6)),
        verticalAlignment = Alignment.Bottom,
    ) {
        Box(Modifier.weight(1f), contentAlignment = Alignment.BottomCenter) {
            second?.let { LbCpPodiumSlot(it, big = false) }
        }
        Box(Modifier.weight(1.18f), contentAlignment = Alignment.BottomCenter) {
            first?.let { LbCpPodiumSlot(it, big = true) }
        }
        Box(Modifier.weight(1f), contentAlignment = Alignment.BottomCenter) {
            third?.let { LbCpPodiumSlot(it, big = false) }
        }
    }
}

@Composable
private fun LbCpPodiumSlot(row: LeaderboardRowData, big: Boolean) {
    val ring = rankColor(row.rank)
    val face = if (big) rdp(52) else rdp(40)
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        modifier = Modifier
            .fillMaxWidth()
            .pressable(onClick = { PersonRouter.open(row.userId) }),
    ) {
        LbCrown(size = if (big) rdp(26) else rdp(18))
        Spacer(Modifier.height(rdp(2)))
        Box(contentAlignment = Alignment.BottomCenter) {
            LbCoupleFaces(row, face) { PersonRouter.open(row.partnerUserId) }
            Box(
                Modifier
                    .offset(y = rdp(4))
                    .size(rdp(20))
                    .clip(CircleShape)
                    .background(Brush.radialGradient(listOf(LbGoldSoft, ring)))
                    .border(1.dp, LbGoldDeep.copy(alpha = 0.7f), CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                XaniText("${row.rank}", Type.LabelBold, color = LbInk, fontSizeOverride = 11f)
            }
        }
        Spacer(Modifier.height(rdp(10)))
        LbPedestal(tall = big) {
            XaniText(
                lbPersonName(row.fullName, row.username),
                Type.LabelBold,
                color = Color.White,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                align = TextAlign.Center,
                fontSizeOverride = if (big) 11f else 10f,
                modifier = Modifier.fillMaxWidth(),
            )
            if (row.partnerUserId != 0L) {
                XaniText(
                    lbPersonName(row.partnerFullName, row.partnerUsername),
                    Type.LabelBold,
                    color = LbCream,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    align = TextAlign.Center,
                    fontSizeOverride = if (big) 11f else 10f,
                    modifier = Modifier
                        .fillMaxWidth()
                        .pressable(onClick = { PersonRouter.open(row.partnerUserId) }),
                )
            }
            XaniText(
                "\u2665 ${lbAmount(row.total)}",
                Type.LabelBold,
                color = LbPink,
                fontSizeOverride = if (big) 12f else 10f,
            )
        }
    }
}

/** Ranks 4+ of the couple board: overlapping faces, both names, one score. */
@Composable
private fun LbCpRow(row: LeaderboardRowData) {
    Row(
        Modifier
            .fillMaxWidth()
            .pressable(onClick = { PersonRouter.open(row.userId) })
            .padding(horizontal = rdp(18), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        XaniText(
            row.rank.toString().padStart(2, '0'),
            Type.LabelBold,
            color = LbGold.copy(alpha = 0.85f),
            fontSizeOverride = 13f,
            modifier = Modifier.width(rdp(28)),
        )
        LbCoupleFaces(row, rdp(42)) { PersonRouter.open(row.partnerUserId) }
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(
                lbPersonName(row.fullName, row.username),
                Type.LabelBold,
                color = Color.White,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                fontSizeOverride = 13f,
            )
            if (row.partnerUserId != 0L) {
                XaniText(
                    lbPersonName(row.partnerFullName, row.partnerUsername),
                    Type.Label,
                    color = LbCream,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    fontSizeOverride = 12f,
                    modifier = Modifier.pressable(onClick = { PersonRouter.open(row.partnerUserId) }),
                )
            }
        }
        XaniText(
            "\u2665 ${lbAmount(row.total)}",
            Type.LabelBold,
            color = LbPink,
            fontSizeOverride = 13f,
        )
    }
}

@Composable
private fun LbJoinButton(copy: Copy, onClick: () -> Unit) {
    Box(
        Modifier
            .clip(RoundedCornerShape(rdp(9)))
            .background(Brush.horizontalGradient(listOf(LbGoldSoft, LbGold)))
            .pressable(onClick = onClick)
            .padding(horizontal = rdp(12), vertical = rdp(5)),
    ) {
        XaniText(copy.t(Copy.LbJoin), Type.LabelBold, color = LbInk, fontSizeOverride = 11f)
    }
}

@Composable
private fun LbCrown(size: Dp) {
    VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M3 17L1.5 6.5 7 10.5 11 4l4 6.5 5.5-4L19 17H3z",
                fill(LbGold),
            ),
            VShape.D("M3 19.5h16", stroke(LbGold, 2f)),
            VShape.D("M11 4l1.2 2.6H14.6l-2.2 1.6.8 2.6L11 9.4 8.8 10.8l.8-2.6-2.2-1.6H9.8z", fill(LbGoldSoft)),
        ),
        viewport = 22f,
        modifier = Modifier.size(size),
    )
}
