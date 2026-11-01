package app.xani.feature.commission

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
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
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.CommissionDay
import app.xani.core.net.CommissionHost
import app.xani.core.net.CommissionLevel
import app.xani.core.net.CommissionOverview
import app.xani.core.net.CommissionPeriodRow
import app.xani.core.net.CommissionProgram
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileIco
import app.xani.feature.profile.ProfileTokens
import app.xani.feature.social.PersonAvatar
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.launch
import java.text.NumberFormat
import java.util.UUID
import kotlin.math.max

/**
 * Role commission for the signed-in user. Only programs whose "who earns"
 * roles they hold appear. Amounts, levels and remaining-to-next are the
 * server's; the phone only paints them.
 */
@Composable
internal fun CommissionScreen(copy: Copy, onBack: () -> Unit) {
    var me by remember { mutableStateOf(CommissionGate.overview.value) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var meKey by remember { mutableIntStateOf(0) }
    var picked by remember { mutableStateOf<Long?>(null) }

    LaunchedEffect(meKey) {
        loading = true
        val got = CommissionGate.load(force = true)
        if (got != null) {
            me = got
            error = ""
            if (picked == null && got.programs.size == 1) picked = got.programs[0].programId
        } else if (me == null) error = copy.t(Copy.CommissionLoadFailed)
        loading = false
    }

    val programs = me?.programs.orEmpty()
    val program = programs.find { it.programId == picked }
    BackHandler {
        when {
            program != null && programs.size > 1 -> picked = null
            else -> onBack()
        }
    }

    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg2).pressable(onClick = {
                        if (program != null && programs.size > 1) picked = null else onBack()
                    }),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
                Spacer(Modifier.width(rdp(12)))
                XaniText(
                    program?.label ?: copy.t(Copy.CommissionTitle),
                    Type.H2,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 18f,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (loading) Spinner(rdp(18), ProfileTokens.Accent)
            }

            when {
                error.isNotEmpty() && me == null -> CommBanner(error, danger = true)
                programs.isEmpty() && !loading -> CommBanner(copy.t(Copy.CommissionEmpty))
                program == null -> ProgramPicker(copy, programs, me?.totalClaimed ?: 0L) { picked = it }
                else -> ProgramDetail(copy, program, onClaimed = { meKey++ })
            }
        }
    }
}

@Composable
private fun ProgramPicker(
    copy: Copy,
    programs: List<CommissionProgram>,
    claimed: Long,
    onPick: (Long) -> Unit,
) {
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (claimed > 0L) {
            item {
                CommCard {
                    StatRow(copy.t(Copy.CommissionClaimedTotal), fmtDiamonds(claimed))
                }
                Spacer(Modifier.height(rdp(10)))
            }
        }
        items(programs, key = { it.programId }) { p ->
            Column(
                Modifier
                    .padding(horizontal = rdp(16), vertical = rdp(6))
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(16)))
                    .background(ProfileTokens.Bg2)
                    .pressable { onPick(p.programId) }
                    .padding(rdp(16)),
            ) {
                XaniText(p.label, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f)
                Spacer(Modifier.height(rdp(4)))
                XaniText(
                    "${periodLabel(copy, p.periodKind)} · ${copy.t(Copy.CommissionEstimate)} ${fmtDiamonds(p.estimateDiamonds)}",
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 12f,
                )
            }
        }
    }
}

@Composable
private fun ProgramDetail(copy: Copy, program: CommissionProgram, onClaimed: () -> Unit) {
    var tab by rememberSaveable(program.programId) { mutableIntStateOf(0) }
    val tabs = listOf(
        copy.t(Copy.CommissionTabMine),
        copy.t(Copy.CommissionTabDownline),
        copy.t(Copy.CommissionTabHistory),
    )
    Row(
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        tabs.forEachIndexed { i, label ->
            Box(
                Modifier.clip(RoundedCornerShape(rdp(12))).background(if (tab == i) ProfileTokens.Text else ProfileTokens.Bg2)
                    .pressable { tab = i }.padding(horizontal = rdp(14), vertical = rdp(9)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(label, Type.LabelBold, color = if (tab == i) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
            }
        }
    }
    when (tab) {
        1 -> DownlineTab(copy, program)
        2 -> HistoryTab(copy, program)
        else -> MineTab(copy, program, onClaimed)
    }
}

@Composable
private fun MineTab(copy: Copy, p: CommissionProgram, onClaimed: () -> Unit) {
    val scope = rememberCoroutineScope()
    var days by remember { mutableStateOf<List<CommissionDay>>(emptyList()) }
    var claiming by remember { mutableStateOf(false) }
    var claimMsg by remember { mutableStateOf("") }
    var claimErr by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    LaunchedEffect(p.programId) {
        days = Xani.commission.series(p.programId, "day", 14).value.orEmpty()
    }

    fun claim() {
        if (claiming) return
        claiming = true
        claimErr = ""
        scope.launch {
            val r = Xani.commission.claim(clientId)
            claiming = false
            val got = r.value
            if (got != null) {
                clientId = UUID.randomUUID().toString()
                claimMsg = copy.t(Copy.CommissionClaimed, "n" to fmtDiamonds(got.amount))
                onClaimed()
            } else {
                claimErr = r.message
            }
        }
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (claimMsg.isNotEmpty()) item { CommBanner(claimMsg, onClick = { claimMsg = "" }) }
        if (claimErr.isNotEmpty()) item { CommBanner(claimErr, danger = true, onClick = { claimErr = "" }) }

        item {
            CommCard {
                XaniText(copy.t(Copy.CommissionThisPeriod), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                Spacer(Modifier.height(rdp(4)))
                XaniText(fmtDiamonds(p.estimateDiamonds), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 28f)
                XaniText(copy.t(Copy.CommissionEstimateHint), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                Spacer(Modifier.height(rdp(10)))
                StatRow(periodLabel(copy, p.periodKind), endsIn(copy, p.periodEndsAtMs))
                StatRow(copy.t(Copy.CommissionBase), fmtDiamonds(p.baseDiamonds))
                StatRow(copy.t(Copy.CommissionHosts), p.hostCount.toString())
                StatRow(copy.t(sourceLabel(p.source)), copy.t(Copy.CommissionDepth, "n" to p.maxDepth.toString()))
            }
        }

        if (p.claimRequired && p.claimableSum > 0L) {
            item {
                Column(
                    Modifier.padding(horizontal = rdp(16)).padding(top = rdp(10)).fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Accent.copy(alpha = 0.10f)).padding(rdp(16)),
                ) {
                    XaniText(copy.t(Copy.CommissionClaimable), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                    Spacer(Modifier.height(rdp(4)))
                    XaniText(fmtDiamonds(p.claimableSum), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 24f)
                    Spacer(Modifier.height(rdp(10)))
                    Box(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Accent)
                            .pressable(enabled = !claiming, onClick = { claim() })
                            .padding(vertical = rdp(12)),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (claiming) Spinner(rdp(18), Color.White)
                        else XaniText(copy.t(Copy.CommissionClaimBtn), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                    }
                }
            }
        } else {
            item {
                Spacer(Modifier.height(rdp(10)))
                CommBanner(
                    if (p.claimRequired) copy.t(Copy.CommissionClaimLater)
                    else copy.t(Copy.CommissionDirect),
                )
            }
        }

        item {
            Spacer(Modifier.height(rdp(10)))
            CommCard {
                XaniText(copy.t(Copy.CommissionLevels), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                Spacer(Modifier.height(rdp(8)))
                p.levels.forEach { lv -> LevelRow(copy, lv) }
            }
        }

        if (days.isNotEmpty()) {
            item {
                Spacer(Modifier.height(rdp(10)))
                CommCard {
                    XaniText(copy.t(Copy.CommissionDownlineGifting), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                    Spacer(Modifier.height(rdp(10)))
                    DayBars(days)
                }
            }
        }
    }
}

@Composable
private fun LevelRow(copy: Copy, lv: CommissionLevel) {
    val band = if (lv.maxDiamonds <= 0L) {
        "${fmtDiamonds(lv.minDiamonds)}+"
    } else {
        "${fmtDiamonds(lv.minDiamonds)} – ${fmtDiamonds(lv.maxDiamonds)}"
    }
    Column(Modifier.fillMaxWidth().padding(vertical = rdp(6))) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            XaniText(
                copy.t(Copy.CommissionLevelN, "n" to lv.level.toString()),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 13f,
                modifier = Modifier.weight(1f),
            )
            XaniText(pct(lv.rateBps), Type.LabelBold, color = ProfileTokens.Accent, fontSizeOverride = 13f)
        }
        XaniText(
            "$band · ${copy.t(Copy.CommissionHosts)} ${lv.hosts} · ${fmtDiamonds(lv.commissionDiamonds)}",
            Type.Caption,
            color = ProfileTokens.Sub,
            fontSizeOverride = 11f,
        )
    }
}

@Composable
private fun DownlineTab(copy: Copy, p: CommissionProgram) {
    var hosts by remember { mutableStateOf(p.topHosts) }
    var loading by remember { mutableStateOf(false) }
    LaunchedEffect(p.programId) {
        loading = true
        hosts = Xani.commission.hosts(programId = p.programId).value ?: p.topHosts
        loading = false
    }
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (loading && hosts.isEmpty()) {
            item {
                Box(Modifier.fillMaxWidth().padding(rdp(24)), contentAlignment = Alignment.Center) {
                    Spinner(rdp(22), ProfileTokens.Accent)
                }
            }
        } else if (hosts.isEmpty()) {
            item { CommBanner(copy.t(Copy.CommissionNoDownline)) }
        }
        items(hosts, key = { it.userId }) { h -> HostCard(copy, h) }
    }
}

@Composable
private fun HostCard(copy: Copy, h: CommissionHost) {
    Column(
        Modifier.padding(horizontal = rdp(16), vertical = rdp(6)).fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            PersonAvatar(h.userId, h.displayName, h.avatarUrl, rdp(40))
            Spacer(Modifier.width(rdp(10)))
            Column(Modifier.weight(1f)) {
                XaniText(h.displayName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                XaniText("@${h.username}", Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f, maxLines = 1)
            }
            Column(horizontalAlignment = Alignment.End) {
                XaniText(fmtDiamonds(h.commissionDiamonds), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                XaniText(pct(h.rateBps), Type.Micro, color = ProfileTokens.Accent, fontSizeOverride = 11f)
            }
        }
        Spacer(Modifier.height(rdp(10)))
        val levelText = if (h.level > 0) copy.t(Copy.CommissionLevelN, "n" to h.level.toString())
        else copy.t(Copy.CommissionLevelNone)
        XaniText(
            "$levelText · ${copy.t(Copy.CommissionBase)} ${fmtDiamonds(h.diamonds)}",
            Type.Caption,
            color = ProfileTokens.Sub,
            fontSizeOverride = 12f,
        )
        Spacer(Modifier.height(rdp(6)))
        LevelBar(h)
        Spacer(Modifier.height(rdp(4)))
        XaniText(
            if (h.nextMin <= 0L) copy.t(Copy.CommissionLevelTop)
            else copy.t(Copy.CommissionRemaining, "n" to fmtDiamonds(h.remaining)),
            Type.Micro,
            color = ProfileTokens.Sub,
            fontSizeOverride = 11f,
        )
    }
}

@Composable
private fun LevelBar(h: CommissionHost) {
    val next = h.nextMin
    val start = h.currentMin
    val span = (next - start).coerceAtLeast(1L)
    val filled = if (next <= 0L) 1f else ((h.diamonds - start).toFloat() / span.toFloat()).coerceIn(0f, 1f)
            Box(Modifier.fillMaxWidth().height(rdp(6)).clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Border)) {
        Box(
            Modifier.fillMaxWidth(filled).height(rdp(6)).clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Accent),
        )
    }
}

@Composable
private fun HistoryTab(copy: Copy, p: CommissionProgram) {
    val scope = rememberCoroutineScope()
    var rows by remember { mutableStateOf<List<CommissionPeriodRow>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var loadingMore by remember { mutableStateOf(false) }
    var openId by remember { mutableStateOf(0L) }
    var openHosts by remember { mutableStateOf<List<CommissionHost>>(emptyList()) }

    LaunchedEffect(p.programId) {
        loading = true
        rows = Xani.commission.history(programId = p.programId).value.orEmpty()
        loading = false
    }
    LaunchedEffect(openId) {
        if (openId <= 0L) {
            openHosts = emptyList()
            return@LaunchedEffect
        }
        openHosts = Xani.commission.hosts(periodId = openId).value.orEmpty()
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (loading && rows.isEmpty()) {
            item {
                Box(Modifier.fillMaxWidth().padding(rdp(24)), contentAlignment = Alignment.Center) {
                    Spinner(rdp(22), ProfileTokens.Accent)
                }
            }
        } else if (rows.isEmpty()) {
            item { CommBanner(copy.t(Copy.CommissionHistoryEmpty)) }
        }
        items(rows, key = { it.id }) { row ->
            Column(
                Modifier.padding(horizontal = rdp(16), vertical = rdp(6)).fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        XaniText(row.periodKey, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                        XaniText(statusLabel(copy, row.status), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                    }
                    XaniText(fmtDiamonds(row.commissionDiamonds), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                }
                Spacer(Modifier.height(rdp(4)))
                XaniText(
                    "${copy.t(Copy.CommissionBase)} ${fmtDiamonds(row.baseDiamonds)} · ${copy.t(Copy.CommissionHosts)} ${row.hostCount}",
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 11f,
                )
                Box(
                    Modifier.padding(top = rdp(8)).clip(RoundedCornerShape(rdp(10))).background(ProfileTokens.Bg)
                        .pressable { openId = if (openId == row.id) 0L else row.id }
                        .padding(horizontal = rdp(10), vertical = rdp(6)),
                ) {
                    XaniText(
                        if (openId == row.id) copy.t(Copy.CommissionHideDownline) else copy.t(Copy.CommissionSeeDownline),
                        Type.Micro,
                        color = ProfileTokens.Text,
                        fontSizeOverride = 11f,
                    )
                }
                if (openId == row.id) {
                    Spacer(Modifier.height(rdp(8)))
                    openHosts.forEach { h ->
                        Row(Modifier.fillMaxWidth().padding(vertical = rdp(4)), verticalAlignment = Alignment.CenterVertically) {
                            PersonAvatar(h.userId, h.displayName, h.avatarUrl, rdp(28))
                            Spacer(Modifier.width(rdp(8)))
                            Column(Modifier.weight(1f)) {
                                XaniText(h.displayName, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                XaniText(fmtDiamonds(h.diamonds), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
                            }
                            XaniText(fmtDiamonds(h.commissionDiamonds), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 12f)
                        }
                    }
                }
            }
        }
        if (rows.isNotEmpty()) {
            item {
                Box(
                    Modifier.fillMaxWidth().padding(rdp(16)).clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                        .pressable(enabled = !loadingMore) {
                            if (loadingMore) return@pressable
                            loadingMore = true
                            val last = rows.last().id
                            scope.launch {
                                val extra = Xani.commission.history(programId = p.programId, beforeId = last).value.orEmpty()
                                    .filter { r -> rows.none { it.id == r.id } }
                                if (extra.isNotEmpty()) rows = rows + extra
                                loadingMore = false
                            }
                        }
                        .padding(rdp(12)),
                    contentAlignment = Alignment.Center,
                ) {
                    if (loadingMore) Spinner(rdp(18), ProfileTokens.Accent)
                    else XaniText(copy.t(Copy.CommissionLoadMore), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                }
            }
        }
    }
}

@Composable
private fun DayBars(days: List<CommissionDay>) {
    val peak = days.maxOfOrNull { it.diamonds }?.coerceAtLeast(1L) ?: 1L
    Row(
        Modifier.fillMaxWidth().height(rdp(72)),
        horizontalArrangement = Arrangement.spacedBy(rdp(3)),
        verticalAlignment = Alignment.Bottom,
    ) {
        days.forEach { d ->
            val h = (d.diamonds.toFloat() / peak.toFloat()).coerceIn(0.04f, 1f)
            Box(
                Modifier.weight(1f).height(rdp(72) * h).clip(RoundedCornerShape(rdp(3)))
                    .background(if (d.diamonds > 0L) ProfileTokens.Accent else ProfileTokens.Border),
            )
        }
    }
}

@Composable
private fun CommCard(content: @Composable () -> Unit) {
    Column(
        Modifier.padding(horizontal = rdp(16)).fillMaxWidth()
            .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
    ) { content() }
}

@Composable
private fun StatRow(label: String, value: String) {
    Row(Modifier.fillMaxWidth().padding(vertical = rdp(3)), verticalAlignment = Alignment.CenterVertically) {
        XaniText(label, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.weight(1f))
        XaniText(value, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
    }
}

@Composable
private fun CommBanner(text: String, danger: Boolean = false, onClick: (() -> Unit)? = null) {
    var mod = Modifier.fillMaxWidth().padding(horizontal = rdp(16)).padding(bottom = rdp(8))
        .clip(RoundedCornerShape(rdp(12)))
        .background(if (danger) ProfileTokens.DangerSoft else ProfileTokens.Ok.copy(alpha = 0.10f))
    if (onClick != null) mod = mod.pressable(onClick = onClick)
    Box(mod.padding(rdp(12))) {
        XaniText(text, Type.Caption, color = if (danger) ProfileTokens.Danger else ProfileTokens.Ok, fontSizeOverride = 12f)
    }
}

private val diamondsFmt: NumberFormat = NumberFormat.getIntegerInstance()

private fun fmtDiamonds(n: Long): String = diamondsFmt.format(n)

private fun pct(bps: Int): String {
    val v = bps / 100.0
    return if (bps % 100 == 0) "${bps / 100}%" else "${"%.2f".format(v)}%"
}

private fun periodLabel(copy: Copy, kind: String) = copy.t(
    when (kind) {
        "day" -> Copy.CommissionPeriodDay
        "week" -> Copy.CommissionPeriodWeek
        else -> Copy.CommissionPeriodMonth
    },
)

private fun sourceLabel(source: String) = when (source) {
    "paid_contact" -> Copy.CommissionSourcePaid
    "both" -> Copy.CommissionSourceBoth
    else -> Copy.CommissionSourceGifts
}

private fun statusLabel(copy: Copy, status: String) = copy.t(
    when (status) {
        "claimed" -> Copy.CommissionStatusClaimed
        "paid" -> Copy.CommissionStatusPaid
        "expired" -> Copy.CommissionStatusExpired
        else -> Copy.CommissionStatusClaimable
    },
)

private fun endsIn(copy: Copy, endsAtMs: Long): String {
    if (endsAtMs <= 0L) return ""
    val days = max(0L, (endsAtMs - System.currentTimeMillis()) / 86_400_000L)
    return if (days <= 0L) copy.t(Copy.CommissionEndsToday) else copy.t(Copy.CommissionEndsIn, "n" to days.toString())
}
