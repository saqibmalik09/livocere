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
import androidx.compose.runtime.DisposableEffect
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
import app.xani.core.net.CommissionCheck
import app.xani.core.net.CommissionDay
import app.xani.core.net.CommissionHost
import app.xani.core.net.CommissionHostsPage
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
import kotlinx.coroutines.delay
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
    DisposableEffect(Unit) { onDispose { CommissionGate.clearHosts() } }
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
            CommChip(label, tab == i) { tab = i }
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
                XaniText(copy.t(Copy.CommissionOwnOut), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                Spacer(Modifier.height(rdp(4)))
                XaniText(fmtDiamonds(p.estimateDiamonds), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 28f)
                XaniText(copy.t(Copy.CommissionEstimateHint), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                Spacer(Modifier.height(rdp(10)))
                StatRow(copy.t(Copy.CommissionTeamSending), fmtDiamonds(p.baseDiamonds))
                StatRow(periodLabel(copy, p.periodKind), endsIn(copy, p.periodEndsAtMs))
                if (p.countsFrom.isNotBlank()) StatRow(copy.t(Copy.CommissionCountingSince), p.countsFrom)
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
            val stand = teamStanding(p)
            CommCard {
                val title = if (stand.level > 0) {
                    "${copy.t(Copy.CommissionLevelN, "n" to stand.level.toString())} · ${pct(stand.rateBps)}"
                } else {
                    copy.t(Copy.CommissionLevelNone)
                }
                XaniText(title, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                Spacer(Modifier.height(rdp(12)))
                // The campaign's whole rate ladder, filled to where the team
                // stands. Falls back to the single-segment bar when the
                // program has only one level.
                TierLadder(p.levels, p.baseDiamonds, stand.currentMin, stand.nextMin)
                Spacer(Modifier.height(rdp(8)))
                XaniText(
                    remainingText(copy, stand.level, stand.nextMin, stand.remaining, p.nextRateBps),
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 12f,
                )
                // Programs with an active-team target need members as well as
                // diamonds, so the level is only half told by the ladder.
                if (p.targetEnabled) {
                    Spacer(Modifier.height(rdp(14)))
                    TeamTargetBar(copy, p)
                }
            }
        }

        if (p.reason.isNotBlank() && p.checks.isNotEmpty()) {
            item {
                Spacer(Modifier.height(rdp(10)))
                ChecksCard(copy, p.checks)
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
private fun DownlineTab(copy: Copy, p: CommissionProgram) {
    var bucket by rememberSaveable(p.programId) { mutableStateOf("period") }
    var page by remember { mutableStateOf<CommissionHostsPage?>(null) }
    var loading by remember { mutableStateOf(false) }

    LaunchedEffect(p.programId, bucket) {
        val hit = CommissionGate.cachedHosts(p.programId, bucket)
        if (hit != null) {
            page = hit
            loading = false
            return@LaunchedEffect
        }
        if (page != null) delay(180)
        loading = page == null || page?.bucket != bucket
        val got = CommissionGate.hosts(p.programId, bucket)
        if (got != null) page = got
        loading = false
    }

    val shown = page?.takeIf { it.bucket == bucket }
    val hosts = shown?.hosts ?: if (bucket == "period") p.topHosts else emptyList()
    val teamSending = shown?.teamDiamonds ?: if (bucket == "period") p.baseDiamonds else hosts.sumOf { it.rangeDiamonds }
    val ownOut = shown?.estimateDiamonds ?: p.estimateDiamonds

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        item {
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
                horizontalArrangement = Arrangement.spacedBy(rdp(8)),
            ) {
                TeamRanges.forEach { (key, label) ->
                    CommChip(copy.t(label), bucket == key) { bucket = key }
                }
            }
        }
        item {
            CommCard {
                XaniText(copy.t(Copy.CommissionTeamSending), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                Spacer(Modifier.height(rdp(4)))
                XaniText(fmtDiamonds(teamSending), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 24f)
                Spacer(Modifier.height(rdp(8)))
                StatRow(copy.t(Copy.CommissionOwnOut), fmtDiamonds(ownOut))
                if (bucket != "period" && bucket != p.periodKind) {
                    Spacer(Modifier.height(rdp(4)))
                    XaniText(
                        copy.t(Copy.CommissionStandingPeriod),
                        Type.Micro,
                        color = ProfileTokens.Sub,
                        fontSizeOverride = 11f,
                    )
                }
            }
            Spacer(Modifier.height(rdp(10)))
        }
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
    val sending = h.rangeDiamonds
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
                XaniText(fmtDiamonds(sending), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                XaniText(copy.t(Copy.CommissionSending), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
            }
        }
        Spacer(Modifier.height(rdp(10)))
        val levelText = if (h.level > 0) {
            "${copy.t(Copy.CommissionLevelN, "n" to h.level.toString())} · ${pct(h.rateBps)}"
        } else {
            copy.t(Copy.CommissionLevelNone)
        }
        XaniText(levelText, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
        Spacer(Modifier.height(rdp(6)))
        LevelBar(h.diamonds, h.currentMin, h.nextMin)
        Spacer(Modifier.height(rdp(4)))
        XaniText(
            remainingText(copy, h.level, h.nextMin, h.remaining, h.nextRateBps),
            Type.Micro,
            color = ProfileTokens.Sub,
            fontSizeOverride = 11f,
        )
    }
}

/** "Top level", or how much is left to the next level and its rate when the server sends it. */
private fun remainingText(copy: Copy, level: Int, nextMin: Long, remaining: Long, nextRateBps: Int): String = when {
    nextMin <= 0L && level > 0 -> copy.t(Copy.CommissionLevelTop)
    nextRateBps > 0 -> copy.t(
        Copy.CommissionRemainingTo,
        "n" to fmtDiamonds(remaining),
        "l" to (level + 1).toString(),
        "r" to pct(nextRateBps),
    )
    else -> copy.t(Copy.CommissionRemaining, "n" to fmtDiamonds(remaining))
}

/** Server-judged criteria, matched and missing, each with its measured value. */
@Composable
private fun ChecksCard(copy: Copy, checks: List<CommissionCheck>) {
    CommCard {
        XaniText(copy.t(Copy.CommissionChecksTitle), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
        Spacer(Modifier.height(rdp(8)))
        checks.forEach { c ->
            val keys = CheckCopy[c.code] ?: return@forEach
            val shown = if (!c.ok && c.code == "level_reached") c.need else c.value
            val n = (if (c.atLeast) "≥ " else "") + fmtDiamonds(shown)
            Row(Modifier.fillMaxWidth().padding(vertical = rdp(3)), verticalAlignment = Alignment.Top) {
                XaniText(
                    if (c.ok) "✓" else "✗",
                    Type.LabelBold,
                    color = if (c.ok) ProfileTokens.Ok else ProfileTokens.Danger,
                    fontSizeOverride = 13f,
                )
                Spacer(Modifier.width(rdp(8)))
                XaniText(
                    copy.t(if (c.ok) keys.first else keys.second, "n" to n),
                    Type.Caption,
                    color = if (c.ok) ProfileTokens.Text else ProfileTokens.Danger,
                    fontSizeOverride = 12f,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

private val CheckCopy = mapOf(
    "program_running" to (Copy.CommissionCheckRunningOk to Copy.CommissionCheckRunningMiss),
    "role_matched" to (Copy.CommissionCheckRoleOk to Copy.CommissionCheckRoleMiss),
    "org_membership" to (Copy.CommissionCheckTreeOk to Copy.CommissionCheckTreeMiss),
    "downline_in_depth" to (Copy.CommissionCheckDownlineOk to Copy.CommissionCheckDownlineMiss),
    "counted_roles" to (Copy.CommissionCheckCountedOk to Copy.CommissionCheckCountedMiss),
    "received_since_start" to (Copy.CommissionCheckReceivedOk to Copy.CommissionCheckReceivedMiss),
    "active_team" to (Copy.CommissionCheckActiveOk to Copy.CommissionCheckActiveMiss),
    "level_reached" to (Copy.CommissionCheckLevelOk to Copy.CommissionCheckLevelMiss),
)

/**
 * The active-team half of a level: how many downline members count right now
 * against what the next level asks for. Only drawn by programs that set a
 * target, so every other program's card is unchanged.
 */
@Composable
private fun TeamTargetBar(copy: Copy, p: CommissionProgram) {
    val target = p.targetMembers
    val filled = if (target > 0L) (p.activeMembers.toFloat() / target.toFloat()).coerceIn(0f, 1f) else 1f
    Column(Modifier.fillMaxWidth()) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            XaniText(copy.t(Copy.CommissionActiveTeam), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
            XaniText(
                if (target > 0L) "${p.activeMembers} / $target" else p.activeMembers.toString(),
                Type.LabelBold,
                color = ProfileTokens.Text,
                fontSizeOverride = 13f,
            )
        }
        Spacer(Modifier.height(rdp(6)))
        Box(Modifier.fillMaxWidth().height(rdp(8)).clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Border)) {
            Box(
                Modifier.fillMaxWidth(filled).height(rdp(8))
                    .clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Cta),
            )
        }
        Spacer(Modifier.height(rdp(5)))
        XaniText(targetText(copy, p), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
    }
}

private fun targetText(copy: Copy, p: CommissionProgram): String = when {
    p.targetMembers <= 0L -> copy.t(Copy.CommissionTargetTop)
    p.activeMembers >= p.targetMembers -> copy.t(Copy.CommissionTargetMet)
    p.targetMinDiamonds > 0L -> copy.t(
        Copy.CommissionTargetNeedActive,
        "n" to (p.targetMembers - p.activeMembers).toString(),
        "d" to fmtDiamonds(p.targetMinDiamonds),
    )
    else -> copy.t(Copy.CommissionTargetNeed, "n" to (p.targetMembers - p.activeMembers).toString())
}

@Composable
private fun LevelBar(diamonds: Long, currentMin: Long, nextMin: Long) {
    val span = (nextMin - currentMin).coerceAtLeast(1L)
    val filled = if (nextMin <= 0L) 1f else ((diamonds - currentMin).toFloat() / span.toFloat()).coerceIn(0f, 1f)
    Box(Modifier.fillMaxWidth().height(rdp(6)).clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Border)) {
        Box(
            Modifier.fillMaxWidth(filled).height(rdp(6)).clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Accent),
        )
    }
}

/**
 * The whole campaign ladder in one bar: every level the admin configured as a
 * rung — its rate above, its threshold below — with the team's position filled
 * in. Where [LevelBar] shows only "this level → next", this answers the
 * question the agent actually asks ("what do the rates go up to, and how far
 * am I?") without opening anything.
 *
 * Rungs are spaced evenly rather than by value: real ladders step 0 / 20M /
 * 100M / 500M / 1.5B, and on a value-linear axis the first four would pile up
 * in the left 3% of the bar. Everything is server data — rate, threshold and
 * count all come from [CommissionLevel], so adding a level in the dashboard
 * redraws this with no app change.
 */
@Composable
private fun TierLadder(levels: List<CommissionLevel>, diamonds: Long, currentMin: Long, nextMin: Long) {
    val rungs = remember(levels) { levels.sortedBy { it.minDiamonds } }
    // One level (or none) is not a ladder — the plain segment bar says more.
    if (rungs.size < 2) {
        LevelBar(diamonds, currentMin, nextMin)
        return
    }
    val reached = remember(rungs, diamonds) { rungs.indexOfLast { diamonds >= it.minDiamonds } }
    val progress = remember(rungs, diamonds) { ladderProgress(rungs, diamonds) }

    Column(Modifier.fillMaxWidth()) {
        // Rates above their own rung; the one being earned right now is the
        // only one in accent, so the current rate is readable at a glance.
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            rungs.forEachIndexed { i, lv ->
                XaniText(
                    pct(lv.rateBps),
                    Type.LabelBold,
                    color = if (i == reached) ProfileTokens.AccentDeep else ProfileTokens.Muted,
                    fontSizeOverride = if (i == reached) 12f else 11f,
                    maxLines = 1,
                )
            }
        }
        Spacer(Modifier.height(rdp(6)))
        Box(Modifier.fillMaxWidth().height(rdp(14)), contentAlignment = Alignment.CenterStart) {
            Box(
                Modifier.fillMaxWidth().height(rdp(8))
                    .clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Border),
            )
            Box(
                Modifier.fillMaxWidth(progress).height(rdp(8))
                    .clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Cta),
            )
            // Rung markers sit on the track: solid once passed, hollow ahead.
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(1)),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                rungs.forEachIndexed { i, _ ->
                    Box(
                        Modifier.size(rdp(6)).clip(CircleShape)
                            .background(if (i <= reached) Color.White else ProfileTokens.BorderStrong),
                    )
                }
            }
        }
        Spacer(Modifier.height(rdp(5)))
        // Thresholds under their rung; the open-ended top level keeps its "+".
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            rungs.forEachIndexed { i, lv ->
                val open = i == rungs.lastIndex && lv.maxDiamonds == 0L
                XaniText(
                    compactDiamonds(lv.minDiamonds) + if (open) "+" else "",
                    Type.Micro,
                    color = if (i <= reached) ProfileTokens.Sub else ProfileTokens.Muted,
                    fontSizeOverride = 10f,
                    maxLines = 1,
                )
            }
        }
    }
}

/**
 * Where the team sits across evenly spaced rungs, 0..1: whole rungs passed,
 * plus the fraction earned inside the one being climbed.
 */
private fun ladderProgress(rungs: List<CommissionLevel>, diamonds: Long): Float {
    val last = rungs.lastIndex
    if (last <= 0) return 0f
    val at = rungs.indexOfLast { diamonds >= it.minDiamonds }
    if (at < 0) return 0f
    if (at >= last) return 1f
    val span = (rungs[at + 1].minDiamonds - rungs[at].minDiamonds).coerceAtLeast(1L)
    val within = ((diamonds - rungs[at].minDiamonds).toFloat() / span.toFloat()).coerceIn(0f, 1f)
    return ((at + within) / last.toFloat()).coerceIn(0f, 1f)
}

/** Axis labels: 20M / 500M / 1.5B — a grouped integer would not fit five times across. */
private fun compactDiamonds(n: Long): String {
    fun trim(v: Double, suffix: String): String {
        val oneDp = "%.1f".format(v)
        return (if (oneDp.endsWith(".0")) oneDp.dropLast(2) else oneDp) + suffix
    }
    return when {
        n >= 1_000_000_000L -> trim(n / 1_000_000_000.0, "B")
        n >= 1_000_000L -> trim(n / 1_000_000.0, "M")
        n >= 1_000L -> trim(n / 1_000.0, "K")
        else -> n.toString()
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
        openHosts = Xani.commission.hosts(periodId = openId).value?.hosts.orEmpty()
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
private fun CommChip(label: String, active: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(rdp(12))).background(if (active) ProfileTokens.Text else ProfileTokens.Bg2)
            .pressable(onClick = onClick).padding(horizontal = rdp(14), vertical = rdp(9)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (active) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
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

private val TeamRanges = listOf(
    "day" to Copy.CommissionRangeDay,
    "week" to Copy.CommissionRangeWeek,
    "month" to Copy.CommissionRangeMonth,
    "period" to Copy.CommissionRangeAll,
)

private data class TeamStanding(
    val level: Int,
    val currentMin: Long,
    val nextMin: Long,
    val remaining: Long,
    val rateBps: Int,
)

/** Display standing from TEAM TOTAL. Prefers server fields; walks campaign levels only when identity is still on the previous payload. */
private fun teamStanding(p: CommissionProgram): TeamStanding {
    if (p.currentLevel > 0 || p.nextTierMin > 0L || p.remaining > 0L || p.currentRateBps > 0 || p.currentMin > 0L) {
        return TeamStanding(p.currentLevel, p.currentMin, p.nextTierMin, p.remaining, p.currentRateBps)
    }
    val d = p.baseDiamonds
    var next = 0L
    for (lv in p.levels) {
        if (lv.minDiamonds > d) {
            next = lv.minDiamonds
            break
        }
    }
    val remain = if (next > d) next - d else 0L
    for (lv in p.levels) {
        if (d >= lv.minDiamonds && (lv.maxDiamonds == 0L || d <= lv.maxDiamonds)) {
            return TeamStanding(lv.level, lv.minDiamonds, next, remain, lv.rateBps)
        }
    }
    return TeamStanding(0, 0L, next, remain, 0)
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
