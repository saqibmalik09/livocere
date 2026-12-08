package app.xani.feature.salary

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
import app.xani.core.net.SalaryPeriodRow
import app.xani.core.net.SalaryProgram
import app.xani.core.net.SalaryUnit
import app.xani.core.net.SalaryUnitsPage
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
 * Target salary for the signed-in user. Only programs whose "who earns"
 * roles they hold appear. Amounts and Active counts are the server's.
 */
@Composable
internal fun SalaryScreen(copy: Copy, onBack: () -> Unit) {
    var me by remember { mutableStateOf(SalaryGate.overview.value) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf("") }
    var meKey by remember { mutableIntStateOf(0) }
    var picked by remember { mutableStateOf<Long?>(null) }

    LaunchedEffect(meKey) {
        loading = true
        val got = SalaryGate.load(force = true)
        if (got != null) {
            me = got
            error = ""
            if (picked == null && got.programs.size == 1) picked = got.programs[0].programId
        } else if (me == null) error = copy.t(Copy.SalaryLoadFailed)
        loading = false
    }

    val programs = me?.programs.orEmpty()
    val program = programs.find { it.programId == picked }
    DisposableEffect(Unit) { onDispose { SalaryGate.clearUnits() } }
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
                    program?.label ?: copy.t(Copy.SalaryTitle),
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
                error.isNotEmpty() && me == null -> SalBanner(error, danger = true)
                programs.isEmpty() && !loading -> SalBanner(copy.t(Copy.SalaryEmpty))
                program == null -> ProgramPicker(copy, programs, me?.totalClaimed ?: 0L) { picked = it }
                else -> ProgramDetail(copy, program, onClaimed = { meKey++ })
            }
        }
    }
}

@Composable
private fun ProgramPicker(
    copy: Copy,
    programs: List<SalaryProgram>,
    claimed: Long,
    onPick: (Long) -> Unit,
) {
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (claimed > 0L) {
            item {
                SalCard {
                    StatRow(copy.t(Copy.SalaryClaimedTotal), fmtDiamonds(claimed))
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
                    "${periodLabel(copy, p.periodKind)} · ${copy.t(Copy.SalaryActiveTeams)} ${p.activeCount}",
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 12f,
                )
            }
        }
    }
}

@Composable
private fun ProgramDetail(copy: Copy, program: SalaryProgram, onClaimed: () -> Unit) {
    var tab by rememberSaveable(program.programId) { mutableIntStateOf(0) }
    val tabs = listOf(
        copy.t(Copy.SalaryTabMine),
        copy.t(Copy.SalaryTabTeams),
        copy.t(Copy.SalaryTabHistory),
    )
    Row(
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = rdp(16)).padding(bottom = rdp(10)),
        horizontalArrangement = Arrangement.spacedBy(rdp(8)),
    ) {
        tabs.forEachIndexed { i, label ->
            SalChip(label, tab == i) { tab = i }
        }
    }
    when (tab) {
        1 -> TeamsTab(copy, program)
        2 -> HistoryTab(copy, program)
        else -> MineTab(copy, program, onClaimed)
    }
}

@Composable
private fun MineTab(copy: Copy, p: SalaryProgram, onClaimed: () -> Unit) {
    val scope = rememberCoroutineScope()
    var claiming by remember { mutableStateOf(false) }
    var claimMsg by remember { mutableStateOf("") }
    var claimErr by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }

    fun claim() {
        if (claiming) return
        claiming = true
        claimErr = ""
        scope.launch {
            val r = Xani.salary.claim(clientId)
            claiming = false
            val got = r.value
            if (got != null) {
                clientId = UUID.randomUUID().toString()
                claimMsg = copy.t(Copy.SalaryClaimed, "n" to fmtDiamonds(got.amount))
                onClaimed()
            } else {
                claimErr = r.message
            }
        }
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (claimMsg.isNotEmpty()) item { SalBanner(claimMsg, onClick = { claimMsg = "" }) }
        if (claimErr.isNotEmpty()) item { SalBanner(claimErr, danger = true, onClick = { claimErr = "" }) }

        item {
            SalCard {
                XaniText(copy.t(Copy.SalaryThisPeriod), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
                Spacer(Modifier.height(rdp(4)))
                XaniText(fmtDiamonds(p.amount), Type.H2, color = ProfileTokens.Text, fontSizeOverride = 28f)
                XaniText(copy.t(Copy.SalaryAmountHint), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                Spacer(Modifier.height(rdp(10)))
                StatRow(copy.t(Copy.SalaryActiveTeams), "${p.activeCount} / ${p.targetActive.coerceAtLeast(p.activeCount)}")
                StatRow(copy.t(Copy.SalaryTeams), p.unitCount.toString())
                StatRow(periodLabel(copy, p.periodKind), endsIn(copy, p.periodEndsAtMs))
                if (p.countsFrom.isNotBlank()) StatRow(copy.t(Copy.CommissionCountingSince), p.countsFrom)
                if (p.minMembers > 0) StatRow(copy.t(Copy.SalaryHostNeed), p.minMembers.toString())
                if (p.minDiamonds > 0L) StatRow(copy.t(Copy.SalaryDiamondNeed), fmtDiamonds(p.minDiamonds))
            }
        }

        if (p.claimRequired && p.claimableSum > 0L) {
            item {
                Column(
                    Modifier.padding(horizontal = rdp(16)).padding(top = rdp(10)).fillMaxWidth()
                        .clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Accent.copy(alpha = 0.10f)).padding(rdp(16)),
                ) {
                    XaniText(copy.t(Copy.SalaryClaimable), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 11f)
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
                        else XaniText(copy.t(Copy.SalaryClaimBtn), Type.LabelBold, color = Color.White, fontSizeOverride = 14f)
                    }
                }
            }
        } else {
            item {
                Spacer(Modifier.height(rdp(10)))
                SalBanner(
                    if (p.claimRequired) copy.t(Copy.SalaryClaimLater)
                    else copy.t(Copy.SalaryDirect),
                )
            }
        }

        item {
            Spacer(Modifier.height(rdp(10)))
            SalCard {
                val need = p.targetActive.coerceAtLeast(1)
                val have = p.activeCount.coerceAtLeast(0)
                val frac = (have.toFloat() / need.toFloat()).coerceIn(0f, 1f)
                XaniText(copy.t(Copy.SalaryActiveTeams), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                Spacer(Modifier.height(rdp(10)))
                Box(Modifier.fillMaxWidth().height(rdp(8)).clip(RoundedCornerShape(rdp(4))).background(ProfileTokens.Border)) {
                    Box(Modifier.fillMaxWidth(frac).height(rdp(8)).background(ProfileTokens.Accent))
                }
                Spacer(Modifier.height(rdp(8)))
                XaniText(
                    if (p.needActive > 0) copy.t(Copy.SalaryNeedActive, "n" to p.needActive.toString())
                    else copy.t(Copy.SalaryLevelMet),
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 12f,
                )
            }
        }
    }
}

@Composable
private fun TeamsTab(copy: Copy, p: SalaryProgram) {
    var page by remember { mutableStateOf<SalaryUnitsPage?>(null) }
    var loading by remember { mutableStateOf(false) }

    LaunchedEffect(p.programId) {
        val hit = SalaryGate.cachedUnits(p.programId)
        if (hit != null) {
            page = hit
            loading = false
            return@LaunchedEffect
        }
        if (page != null) delay(180)
        loading = page == null
        val got = SalaryGate.units(p.programId)
        if (got != null) page = got
        loading = false
    }

    val units = page?.units ?: p.topUnits
    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (loading && units.isEmpty()) {
            item {
                Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) {
                    Spinner(rdp(22), ProfileTokens.Accent)
                }
            }
        } else if (units.isEmpty()) {
            item { SalBanner(copy.t(Copy.SalaryNoTeams)) }
        }
        items(units, key = { it.userId }) { u -> TeamRow(copy, u, p) }
    }
}

@Composable
private fun TeamRow(copy: Copy, u: SalaryUnit, p: SalaryProgram) {
    Row(
        Modifier
            .padding(horizontal = rdp(16), vertical = rdp(5))
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14)))
            .background(ProfileTokens.Bg2)
            .padding(rdp(12)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        PersonAvatar(u.userId, u.displayName, u.avatarUrl, rdp(36))
        Spacer(Modifier.width(rdp(10)))
        Column(Modifier.weight(1f)) {
            XaniText(u.displayName, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (p.minMembers > 0) {
                XaniText(
                    copy.t(Copy.SalaryHostBar, "have" to fmtDiamonds(u.members), "need" to p.minMembers.toString()),
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 11f,
                    maxLines = 1,
                )
            }
            if (p.minDiamonds > 0L) {
                XaniText(
                    copy.t(Copy.SalaryDiamondBar, "have" to fmtDiamonds(u.diamonds), "need" to fmtDiamonds(p.minDiamonds)),
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 11f,
                    maxLines = 1,
                )
            }
        }
        XaniText(
            copy.t(if (u.active) Copy.SalaryActive else Copy.SalaryInactive),
            Type.Micro,
            color = if (u.active) ProfileTokens.Ok else ProfileTokens.Sub,
            fontSizeOverride = 11f,
        )
    }
}

@Composable
private fun HistoryTab(copy: Copy, p: SalaryProgram) {
    val scope = rememberCoroutineScope()
    var rows by remember { mutableStateOf<List<SalaryPeriodRow>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var loadingMore by remember { mutableStateOf(false) }
    var openId by remember { mutableStateOf(0L) }
    var openUnits by remember { mutableStateOf<List<SalaryUnit>>(emptyList()) }

    LaunchedEffect(p.programId) {
        loading = true
        rows = Xani.salary.history(programId = p.programId).value.orEmpty()
        loading = false
    }

    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(bottom = rdp(32))) {
        if (loading && rows.isEmpty()) {
            item {
                Box(Modifier.fillMaxWidth().padding(rdp(32)), contentAlignment = Alignment.Center) {
                    Spinner(rdp(22), ProfileTokens.Accent)
                }
            }
        } else if (rows.isEmpty()) {
            item { SalBanner(copy.t(Copy.SalaryHistoryEmpty)) }
        }
        items(rows, key = { it.id }) { row ->
            Column(
                Modifier
                    .padding(horizontal = rdp(16), vertical = rdp(5))
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(rdp(14)))
                    .background(ProfileTokens.Bg2)
                    .padding(rdp(12)),
            ) {
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        XaniText(row.periodKey, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                        XaniText(
                            "${row.activeCount} ${copy.t(Copy.SalaryActive)} · ${statusLabel(copy, row.status)}",
                            Type.Caption,
                            color = ProfileTokens.Sub,
                            fontSizeOverride = 11f,
                        )
                    }
                    XaniText(fmtDiamonds(row.amount), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                }
                Box(
                    Modifier.padding(top = rdp(8)).clip(RoundedCornerShape(rdp(10))).background(ProfileTokens.Bg)
                        .pressable {
                            if (openId == row.id) {
                                openId = 0L
                                return@pressable
                            }
                            openId = row.id
                            scope.launch {
                                openUnits = Xani.salary.units(periodId = row.id).value?.units.orEmpty()
                            }
                        }
                        .padding(horizontal = rdp(10), vertical = rdp(6)),
                ) {
                    XaniText(
                        if (openId == row.id) copy.t(Copy.SalaryHideTeams) else copy.t(Copy.SalarySeeTeams),
                        Type.Micro,
                        color = ProfileTokens.Text,
                        fontSizeOverride = 11f,
                    )
                }
                if (openId == row.id) {
                    Spacer(Modifier.height(rdp(8)))
                    openUnits.forEach { u ->
                        Row(Modifier.fillMaxWidth().padding(vertical = rdp(4)), verticalAlignment = Alignment.CenterVertically) {
                            PersonAvatar(u.userId, u.displayName, u.avatarUrl, rdp(28))
                            Spacer(Modifier.width(rdp(8)))
                            Column(Modifier.weight(1f)) {
                                XaniText(u.displayName, Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                XaniText(fmtDiamonds(u.diamonds), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
                            }
                            XaniText(
                                copy.t(if (u.active) Copy.SalaryActive else Copy.SalaryInactive),
                                Type.Micro,
                                color = if (u.active) ProfileTokens.Ok else ProfileTokens.Sub,
                                fontSizeOverride = 11f,
                            )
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
                                val extra = Xani.salary.history(programId = p.programId, beforeId = last).value.orEmpty()
                                    .filter { r -> rows.none { it.id == r.id } }
                                if (extra.isNotEmpty()) rows = rows + extra
                                loadingMore = false
                            }
                        }
                        .padding(rdp(12)),
                    contentAlignment = Alignment.Center,
                ) {
                    if (loadingMore) Spinner(rdp(18), ProfileTokens.Accent)
                    else XaniText(copy.t(Copy.SalaryLoadMore), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                }
            }
        }
    }
}

@Composable
private fun SalChip(label: String, active: Boolean, onClick: () -> Unit) {
    Box(
        Modifier.clip(RoundedCornerShape(rdp(12))).background(if (active) ProfileTokens.Text else ProfileTokens.Bg2)
            .pressable(onClick = onClick).padding(horizontal = rdp(14), vertical = rdp(9)),
        contentAlignment = Alignment.Center,
    ) {
        XaniText(label, Type.LabelBold, color = if (active) Color.White else ProfileTokens.Text, fontSizeOverride = 13f, maxLines = 1)
    }
}

@Composable
private fun SalCard(content: @Composable () -> Unit) {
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
private fun SalBanner(text: String, danger: Boolean = false, onClick: (() -> Unit)? = null) {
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

private fun periodLabel(copy: Copy, kind: String) = copy.t(
    when (kind) {
        "day" -> Copy.CommissionPeriodDay
        "week" -> Copy.CommissionPeriodWeek
        else -> Copy.CommissionPeriodMonth
    },
)

private fun statusLabel(copy: Copy, status: String) = copy.t(
    when (status) {
        "claimed" -> Copy.SalaryStatusClaimed
        "paid" -> Copy.SalaryStatusPaid
        "expired" -> Copy.SalaryStatusExpired
        else -> Copy.SalaryStatusClaimable
    },
)

private fun endsIn(copy: Copy, endsAtMs: Long): String {
    if (endsAtMs <= 0L) return ""
    val days = max(0L, (endsAtMs - System.currentTimeMillis()) / 86_400_000L)
    return if (days <= 0L) copy.t(Copy.CommissionEndsToday) else copy.t(Copy.CommissionEndsIn, "n" to days.toString())
}
