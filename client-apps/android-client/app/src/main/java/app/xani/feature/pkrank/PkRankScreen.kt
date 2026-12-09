package app.xani.feature.pkrank

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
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
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.isolate.runFeature
import app.xani.core.net.PkRankLevel
import app.xani.core.net.PkRankMatch
import app.xani.core.net.PkRankOverview
import app.xani.core.net.PkRankReward
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileIco
import app.xani.feature.profile.ProfileTokens
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.DateFormat
import java.text.NumberFormat
import java.util.Date
import java.util.UUID

/**
 * PK winning ranking as the host sees it. Every amount, rung, and gate on
 * this screen is the server's — the phone only paints the standing and
 * exposes the claim button for rewards the server has already decided are
 * payable. A pull-to-refresh is not needed: the overview call returns the
 * full state in one shot, and tapping Claim re-fetches on success.
 *
 * The screen soft-degrades: if the server disabled the ladder (or the
 * account has no eligible wins yet) the hero still renders with zeroes so
 * the layout holds steady between loads.
 */
@Composable
internal fun PkRankScreen(copy: Copy, onBack: () -> Unit) {
    val scope = rememberCoroutineScope()
    var overview by remember { mutableStateOf<PkRankOverview?>(null) }
    var loading by remember { mutableStateOf(true) }
    var claiming by remember { mutableStateOf(false) }
    var toast by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var reloadKey by remember { mutableIntStateOf(0) }

    LaunchedEffect(reloadKey) {
        loading = true
        val r = withContext(Dispatchers.IO) {
            runFeature(null) { Xani.pkRank.me() }
        }
        loading = false
        val value = r?.value
        if (value != null) {
            overview = value
            error = ""
        } else if (overview == null) {
            // runFeature swallows the throwable via FeatureFailures; the
            // response itself carries the human-readable reason (transport,
            // server code) so prefer that when present.
            error = r?.message?.takeIf { it.isNotBlank() } ?: "Could not load"
        }
    }

    BackHandler(onBack = onBack)

    Box(Modifier.fillMaxSize().background(ProfileTokens.Bg)) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()) {
            // Header: back + title + inline spinner so a quiet reload does not
            // steal the whole screen with a skeleton.
            Row(
                Modifier.fillMaxWidth().padding(horizontal = rdp(20), vertical = rdp(14)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    Modifier.size(rdp(32)).clip(CircleShape).background(ProfileTokens.Bg2).pressable(onClick = onBack),
                    contentAlignment = Alignment.Center,
                ) { ProfileIco.Back(ProfileTokens.Text, rdp(18)) }
                Spacer(Modifier.width(rdp(12)))
                XaniText(
                    copy.t(Copy.PkRankTitle),
                    Type.H2,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 18f,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                if (loading) Spinner(rdp(18), ProfileTokens.Accent)
            }

            PkRankPane(
                copy = copy,
                overview = overview,
                loading = loading,
                claiming = claiming,
                toast = toast,
                error = error,
                onClaim = {
                    val ov = overview ?: return@PkRankPane
                    if (claiming || (ov.claimables.isEmpty() && ov.claimableCoins <= 0L)) return@PkRankPane
                    claiming = true
                    scope.launch {
                        val idem = UUID.randomUUID().toString()
                        val r = withContext(Dispatchers.IO) {
                            runFeature(null) { Xani.pkRank.claim(idem) }
                        }
                        claiming = false
                        val v = r?.value
                        if (v != null) {
                            toast = copy.t(Copy.PkRankClaimedToast, "n" to formatNumber(v.amount))
                            reloadKey++
                        } else {
                            toast = r?.message?.takeIf { it.isNotBlank() } ?: ""
                        }
                    }
                },
            )
        }
    }
}

/**
 * Ladder + claim, without the screen chrome. Income embeds this as its PK
 * tab so a host who earned a stage can claim it in the same place as live
 * and creator rewards.
 */
@Composable
internal fun PkRankPane(
    copy: Copy,
    modifier: Modifier = Modifier,
    overview: PkRankOverview? = null,
    loading: Boolean = false,
    claiming: Boolean = false,
    toast: String = "",
    error: String = "",
    onClaim: () -> Unit = {},
    /** When set, this pane loads `/v1/me/pk/rank` itself (Income tab). */
    selfLoad: Boolean = false,
) {
    var ov by remember { mutableStateOf(overview) }
    var load by remember { mutableStateOf(loading) }
    var busy by remember { mutableStateOf(claiming) }
    var note by remember { mutableStateOf(toast) }
    var fail by remember { mutableStateOf(error) }
    var reload by remember { mutableIntStateOf(0) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(overview, loading, claiming, toast, error) {
        if (!selfLoad) {
            ov = overview
            load = loading
            busy = claiming
            note = toast
            fail = error
        }
    }
    LaunchedEffect(selfLoad, reload) {
        if (!selfLoad) return@LaunchedEffect
        load = true
        val r = withContext(Dispatchers.IO) {
            runFeature(null) { Xani.pkRank.me() }
        }
        load = false
        val value = r?.value
        if (value != null) {
            ov = value
            fail = ""
        } else if (ov == null) {
            fail = r?.message?.takeIf { it.isNotBlank() } ?: "Could not load"
        }
    }

    val claimNow: () -> Unit = {
        if (selfLoad) {
            val cur = ov
            if (!busy && cur != null && (cur.claimables.isNotEmpty() || cur.claimableCoins > 0L)) {
                busy = true
                scope.launch {
                    val idem = UUID.randomUUID().toString()
                    val r = withContext(Dispatchers.IO) {
                        runFeature(null) { Xani.pkRank.claim(idem) }
                    }
                    busy = false
                    val v = r?.value
                    if (v != null) {
                        note = copy.t(Copy.PkRankClaimedToast, "n" to formatNumber(v.amount))
                        reload++
                    } else {
                        note = r?.message?.takeIf { it.isNotBlank() } ?: ""
                    }
                }
            }
        } else {
            onClaim()
        }
    }

    Box(modifier.fillMaxSize()) {
        when {
            ov == null && fail.isNotEmpty() -> PkRankBanner(fail, danger = true)
            ov == null -> Box(
                Modifier.fillMaxSize(),
                contentAlignment = Alignment.Center,
            ) { Spinner(rdp(26), ProfileTokens.Accent) }
            else -> PkRankBody(
                copy = copy,
                ov = ov!!,
                claiming = busy,
                toast = note,
                onClaim = claimNow,
            )
        }
        if (selfLoad && load && ov != null) {
            Box(Modifier.fillMaxWidth().padding(top = rdp(8)), contentAlignment = Alignment.TopCenter) {
                Spinner(rdp(16), ProfileTokens.Accent)
            }
        }
    }
}

@Composable
private fun PkRankBody(
    copy: Copy,
    ov: PkRankOverview,
    claiming: Boolean,
    toast: String,
    onClaim: () -> Unit,
) {
    LazyColumn(Modifier.fillMaxSize()) {
        item {
            Column(Modifier.fillMaxWidth().padding(horizontal = rdp(16))) {
                if (toast.isNotEmpty()) {
                    Box(
                        Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(rdp(12)))
                            .background(ProfileTokens.AccentSoft)
                            .padding(rdp(12)),
                    ) {
                        XaniText(toast, Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 12f)
                    }
                    Spacer(Modifier.height(rdp(12)))
                }
                PkRankHero(copy, ov)
                Spacer(Modifier.height(rdp(12)))
                val claimAmt = ov.claimableCoins.takeIf { it > 0L }
                    ?: ov.claimables.sumOf { it.amount }
                if (claimAmt > 0L || ov.claimables.isNotEmpty()) {
                    ClaimBar(copy, claimAmt.coerceAtLeast(1L), claiming, onClaim)
                    Spacer(Modifier.height(rdp(12)))
                }
                PkRankRules(copy)
                Spacer(Modifier.height(rdp(16)))
                PkRankMatches(copy, ov.recentMatches)
                Spacer(Modifier.height(rdp(16)))
                XaniText(
                    copy.t(Copy.PkRankLadderTitle),
                    Type.LabelBold,
                    color = ProfileTokens.Text,
                    fontSizeOverride = 14f,
                )
                Spacer(Modifier.height(rdp(8)))
            }
        }
        items(ov.levels.filter { it.enabled }, key = { "${it.id}-${it.levelNo}" }) { level ->
            LevelRow(
                copy = copy,
                level = level,
                reached = ov.streak.lifetimeWins >= level.winsAtLeast || level.rewardStatus.isNotEmpty(),
                inProgress = ov.standing.nextLevel == level.levelNo,
                wins = ov.streak.lifetimeWins,
            )
        }
        item { Spacer(Modifier.height(rdp(32))) }
    }
}

@Composable
private fun PkRankHero(copy: Copy, ov: PkRankOverview) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(18)))
            .background(
                Brush.linearGradient(
                    listOf(
                        Color(0xFF8B5CF6),
                        Color(0xFFEC4899),
                    ),
                ),
            )
            .padding(rdp(18)),
    ) {
        val s = ov.standing
        val title = when {
            s.level <= 0 -> copy.t(Copy.PkRankBelowStage, "wins" to formatNumber(ov.streak.lifetimeWins.toLong()))
            else -> copy.t(Copy.PkRankStage, "n" to s.level.toString(), "title" to s.title)
        }
        XaniText(title, Type.LabelBold, color = Color.White, fontSizeOverride = 18f)
        Spacer(Modifier.height(rdp(4)))
        val progress = when {
            s.nextWins <= 0 -> copy.t(Copy.PkRankTopStage)
            else -> copy.t(
                Copy.PkRankRemaining,
                "n" to formatNumber(s.remaining.toLong()),
                "next" to s.nextLevel.toString(),
            )
        }
        XaniText(progress, Type.Caption, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 12f)
        Spacer(Modifier.height(rdp(12)))
        Row(horizontalArrangement = Arrangement.spacedBy(rdp(14))) {
            val winsLabel = if (ov.cycleDays <= 1) {
                copy.t(Copy.PkRankWinsLabel)
            } else {
                copy.t(Copy.PkRankCycleWinsLabel)
            }
            HeroStat(winsLabel, formatNumber(ov.streak.lifetimeWins.toLong()))
            HeroStat(copy.t(Copy.PkRankStreakLabel), "${ov.streak.days}d")
            HeroStat(copy.t(Copy.PkRankMonthlyLabel), formatNumber(ov.streak.monthlyWins.toLong()))
        }
        if (ov.cycleDays <= 1) {
            Spacer(Modifier.height(rdp(10)))
            XaniText(
                copy.t(Copy.PkRankDailyReset),
                Type.Caption,
                color = Color.White.copy(alpha = 0.8f),
                fontSizeOverride = 11f,
            )
        }
    }
}

@Composable
private fun HeroStat(label: String, value: String) {
    Column {
        XaniText(value, Type.LabelBold, color = Color.White, fontSizeOverride = 18f)
        XaniText(label, Type.Caption, color = Color.White.copy(alpha = 0.75f), fontSizeOverride = 11f)
    }
}

@Composable
private fun ClaimBar(copy: Copy, coins: Long, claiming: Boolean, onClick: () -> Unit) {
    Box(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14)))
            // Color and Brush are different overloads — pick one
            // Modifier.background call per branch, not one if-expression.
            .then(
                if (claiming) Modifier.background(ProfileTokens.AccentWash)
                else Modifier.background(Brush.linearGradient(listOf(Color(0xFFF59E0B), Color(0xFFF97316)))),
            )
            .pressable(enabled = !claiming, pressedScale = 0.97f, onClick = onClick)
            .padding(vertical = rdp(14)),
        contentAlignment = Alignment.Center,
    ) {
        if (claiming) {
            Spinner(rdp(18), Color.White)
        } else {
            XaniText(
                copy.t(Copy.PkRankClaimCta, "n" to formatNumber(coins)),
                Type.LabelBold,
                color = Color.White,
                fontSizeOverride = 15f,
            )
        }
    }
}

@Composable
private fun PkRankRules(copy: Copy) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14)))
            .background(ProfileTokens.Bg2)
            .padding(rdp(14)),
    ) {
        XaniText(
            copy.t(Copy.PkRankRulesTitle),
            Type.LabelBold,
            color = ProfileTokens.Text,
            fontSizeOverride = 14f,
        )
        Spacer(Modifier.height(rdp(6)))
        XaniText(copy.t(Copy.PkRankIntro), Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 12f)
        Spacer(Modifier.height(rdp(10)))
        listOf(
            Copy.PkRankRuleDaily,
            Copy.PkRankRuleRandom,
            Copy.PkRankRuleDuration,
            Copy.PkRankRuleWin,
            Copy.PkRankRuleGifts,
            Copy.PkRankRuleStreak,
        ).forEach { key ->
            Row(verticalAlignment = Alignment.Top) {
                XaniText("•  ", Type.Caption, color = ProfileTokens.Accent, fontSizeOverride = 13f)
                XaniText(copy.t(key), Type.Caption, color = ProfileTokens.Text, fontSizeOverride = 12f)
            }
            Spacer(Modifier.height(rdp(2)))
        }
    }
}

@Composable
private fun PkRankMatches(copy: Copy, matches: List<PkRankMatch>) {
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14)))
            .background(ProfileTokens.Bg2)
            .padding(rdp(14)),
    ) {
        XaniText(
            copy.t(Copy.PkRankMatchesTitle),
            Type.LabelBold,
            color = ProfileTokens.Text,
            fontSizeOverride = 14f,
        )
        Spacer(Modifier.height(rdp(8)))
        if (matches.isEmpty()) {
            XaniText(
                copy.t(Copy.PkRankMatchesEmpty),
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 12f,
            )
        } else {
            matches.forEachIndexed { i, match ->
                if (i > 0) Spacer(Modifier.height(rdp(10)))
                MatchRow(copy, match)
            }
        }
    }
}

@Composable
private fun MatchRow(copy: Copy, match: PkRankMatch) {
    val resultKey = when (match.result) {
        "win" -> Copy.PkRankResultWin
        "loss" -> Copy.PkRankResultLoss
        "draw" -> Copy.PkRankResultDraw
        else -> Copy.PkRankResultCancelled
    }
    val accent = when {
        match.counted -> Color(0xFF10B981)
        match.result == "win" -> Color(0xFFF59E0B)
        match.result == "loss" -> Color(0xFFFF4D4F)
        else -> ProfileTokens.Sub
    }
    val opponent = match.opponentName.ifBlank { match.opponentUsername }.ifBlank { "" }
    val whenText = if (match.wonAtMs > 0L) {
        DateFormat.getTimeInstance(DateFormat.SHORT).format(Date(match.wonAtMs))
    } else {
        ""
    }
    Column {
        Row(verticalAlignment = Alignment.CenterVertically) {
            XaniText(copy.t(resultKey), Type.LabelBold, color = accent, fontSizeOverride = 13f)
            Spacer(Modifier.width(rdp(8)))
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(8)))
                    .background(accent.copy(alpha = 0.12f))
                    .padding(horizontal = rdp(8), vertical = rdp(2)),
            ) {
                XaniText(
                    copy.t(if (match.counted) Copy.PkRankMatchCounted else Copy.PkRankMatchNotCounted),
                    Type.Caption,
                    color = accent,
                    fontSizeOverride = 10f,
                )
            }
            Spacer(Modifier.weight(1f))
            if (whenText.isNotEmpty()) {
                XaniText(whenText, Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 11f)
            }
        }
        if (opponent.isNotEmpty()) {
            Spacer(Modifier.height(rdp(2)))
            XaniText(
                if (match.opponentUsername.isNotEmpty()) "$opponent @${match.opponentUsername}" else opponent,
                Type.Caption,
                color = ProfileTokens.Sub,
                fontSizeOverride = 11f,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(Modifier.height(rdp(2)))
        XaniText(
            match.reasonText.ifBlank { copy.t(Copy.PkRankMatchNotCounted) },
            Type.Caption,
            color = ProfileTokens.Text,
            fontSizeOverride = 12f,
        )
    }
}

@Composable
private fun LevelRow(
    copy: Copy,
    level: PkRankLevel,
    reached: Boolean,
    inProgress: Boolean,
    wins: Int,
) {
    val status = when {
        level.rewardStatus == "claimable" -> copy.t(Copy.RewardsStatusClaimable)
        level.rewardStatus == "claimed" || level.rewardStatus == "paid" -> copy.t(Copy.PkRankStageDone)
        reached -> copy.t(Copy.PkRankStageDone)
        inProgress -> copy.t(Copy.PkRankStageActive)
        else -> copy.t(Copy.PkRankStageLocked)
    }
    val accent = when {
        level.rewardStatus == "claimable" -> Color(0xFFF59E0B)
        reached || level.rewardStatus == "claimed" || level.rewardStatus == "paid" -> Color(0xFF10B981)
        inProgress -> ProfileTokens.Accent
        else -> ProfileTokens.Sub
    }
    Column(
        Modifier
            .padding(horizontal = rdp(16), vertical = rdp(6))
            .fillMaxWidth()
            .clip(RoundedCornerShape(rdp(14)))
            .background(ProfileTokens.Bg2)
            .padding(rdp(14)),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier
                    .size(rdp(32))
                    .clip(CircleShape)
                    .background(accent.copy(alpha = 0.15f)),
                contentAlignment = Alignment.Center,
            ) {
                XaniText(
                    level.levelNo.toString(),
                    Type.LabelBold,
                    color = accent,
                    fontSizeOverride = 14f,
                )
            }
            Spacer(Modifier.width(rdp(10)))
            Column(Modifier.weight(1f)) {
                XaniText(level.title, Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                XaniText(
                    "${formatNumber(level.winsAtLeast.toLong())} wins · " +
                        copy.t(rewardCopyKey(level.rewardCurrency), "n" to formatNumber(level.rewardCoins)),
                    Type.Caption,
                    color = ProfileTokens.Sub,
                    fontSizeOverride = 11f,
                )
            }
            Box(
                Modifier
                    .clip(RoundedCornerShape(rdp(10)))
                    .background(accent.copy(alpha = 0.12f))
                    .padding(horizontal = rdp(10), vertical = rdp(4)),
            ) {
                XaniText(status, Type.LabelBold, color = accent, fontSizeOverride = 10f)
            }
        }
        if (inProgress && level.winsAtLeast > 0) {
            // Bar matches the ladder style elsewhere (track + fill). The fill
            // is a cheap fraction of a Row width — avoid a Canvas per row so
            // the ladder is fast to scroll on a cheap device.
            Spacer(Modifier.height(rdp(8)))
            val fraction = (wins.toFloat() / level.winsAtLeast.toFloat()).coerceIn(0f, 1f)
            Box(
                Modifier
                    .fillMaxWidth()
                    .height(rdp(6))
                    .clip(RoundedCornerShape(rdp(3)))
                    .background(ProfileTokens.Bg3),
            ) {
                Box(
                    Modifier
                        .fillMaxWidth(fraction)
                        .height(rdp(6))
                        .clip(RoundedCornerShape(rdp(3)))
                        .background(ProfileTokens.Accent),
                )
            }
        }
    }
}

@Composable
private fun PkRankBanner(message: String, danger: Boolean = false) {
    Box(
        Modifier
            .fillMaxWidth()
            .padding(rdp(16))
            .clip(RoundedCornerShape(rdp(12)))
            .background(if (danger) Color(0x33FF4D4F) else ProfileTokens.AccentSoft)
            .padding(rdp(14)),
    ) {
        XaniText(
            message,
            Type.Caption,
            color = if (danger) Color(0xFFFF4D4F) else ProfileTokens.Accent,
            fontSizeOverride = 12f,
        )
    }
}

/**
 * Suppress-unused shim so bulk refactors do not trim [PkRankReward] out of
 * the import graph — the type is public API for anyone reading the overview
 * off the shared network client, even if this screen does not surface the
 * list itself.
 */
@Suppress("unused")
private val keepRewardType: Class<PkRankReward> = PkRankReward::class.java

/**
 * Copy key for a stage's payout unit. An unknown currency from a newer
 * server falls back to coins rather than drawing a bare number, so the row
 * still reads as money.
 */
private fun rewardCopyKey(currency: String): String = when (currency) {
    "diamonds" -> Copy.PkRankRewardDiamonds
    "beans" -> Copy.PkRankRewardBeans
    else -> Copy.PkRankRewardCoins
}

private val numberFormat = NumberFormat.getInstance()

private fun formatNumber(n: Long): String = numberFormat.format(n)
