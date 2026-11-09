package app.xani.feature.gamerank

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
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
import app.xani.core.net.GameRankLevel
import app.xani.core.net.GameRankOverview
import app.xani.core.net.GameRankReward
import app.xani.core.net.Xani
import app.xani.feature.profile.ProfileTokens
import app.xani.feature.profile.txnStamp
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.util.UUID

/** One page of reward history; a short page means the list ended. */
private const val GameRankPageSize = 30

/**
 * The game-ranking half of the rewards screen: what this account's game
 * winnings have reached, the whole ladder with each rung's reward and where
 * it stands, the money waiting to be claimed with its Claim button, and every
 * reward the ladder (or an operator) has already granted.
 *
 * It mirrors the live-time and creator panes next to it: one read for the
 * standing, one cursor-paged read for the history, and every figure the
 * server's — the phone never prices a reward or decides a level.
 */
@Composable
internal fun GameRankRewardsPane(copy: Copy) {
    var me by remember { mutableStateOf(GameRankOverview.Empty) }
    val history = remember { mutableStateListOf<GameRankReward>() }
    var loading by remember { mutableStateOf(true) }
    var loadingMore by remember { mutableStateOf(false) }
    var atEnd by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var claiming by remember { mutableStateOf(false) }
    var toast by remember { mutableStateOf("") }
    var clientId by remember { mutableStateOf(UUID.randomUUID().toString()) }
    var key by remember { mutableIntStateOf(0) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(key) {
        loading = true
        val r = Xani.gameRank.me()
        val v = r.value
        if (v == null) {
            error = r.message
            loading = false
            return@LaunchedEffect
        }
        me = v
        error = ""
        if (v.visible) {
            Xani.gameRank.rewards(limit = GameRankPageSize).value?.let { page ->
                history.clear()
                history.addAll(page)
                atEnd = page.size < GameRankPageSize
            }
        }
        loading = false
    }
    LaunchedEffect(toast) {
        if (toast.isEmpty()) return@LaunchedEffect
        delay(3_500)
        toast = ""
    }

    // Older rewards page by the last id seen, so a long history never arrives
    // in one response and a repeated tap cannot duplicate a row.
    fun loadOlder() {
        if (loadingMore || atEnd) return
        val last = history.lastOrNull()?.id ?: return
        loadingMore = true
        scope.launch {
            val page = Xani.gameRank.rewards(beforeId = last, limit = GameRankPageSize).value
            if (page != null) {
                val seen = history.mapTo(HashSet()) { it.id }
                history.addAll(page.filter { it.id !in seen })
                atEnd = page.size < GameRankPageSize
            }
            loadingMore = false
        }
    }

    // One claim in flight at a time. The server keys the payout on clientId,
    // so a retry on a bad network credits once; a success mints the next key
    // and reloads, which is what moves the claimed rows to their new status.
    fun claim() {
        if (claiming) return
        claiming = true
        scope.launch {
            val r = GameRankGate.claim(clientId)
            claiming = false
            val got = r.value
            if (got == null) {
                error = r.message
                return@launch
            }
            clientId = UUID.randomUUID().toString()
            error = ""
            toast = copy.t(Copy.GameRankClaimed, "n" to fmtWinnings(got.amount))
            key++
        }
    }

    if (loading && me == GameRankOverview.Empty) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { Spinner(rdp(20), ProfileTokens.Accent) }
        return
    }
    if (!me.visible) {
        Box(Modifier.fillMaxWidth().padding(rdp(24)), contentAlignment = Alignment.Center) {
            XaniText(
                error.ifBlank { copy.t(Copy.GameRankOff) },
                Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f,
            )
        }
        return
    }

    Box(Modifier.fillMaxSize()) {
        LazyColumn(
            Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = rdp(16), end = rdp(16), top = rdp(12), bottom = rdp(32)),
        ) {
            item(key = "hero") {
                Column(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(20)))
                        .background(Brush.linearGradient(listOf(Color(0xFF0EA5E9), Color(0xFF6366F1))))
                        .padding(rdp(18)),
                ) {
                    XaniText(copy.t(Copy.GameRankTitle), Type.Caption, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 12f)
                    Spacer(Modifier.height(rdp(6)))
                    XaniText(
                        fmtWinnings(me.winnings),
                        Type.H1, color = Color.White, fontSizeOverride = 32f,
                    )
                    Spacer(Modifier.height(rdp(6)))
                    // Level and wins each get their own line so a long level
                    // title never eats the win count on a narrow phone.
                    XaniText(
                        rankLabel(copy, me),
                        Type.Micro, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 11f,
                    )
                    if (me.wins > 0L) {
                        Spacer(Modifier.height(rdp(2)))
                        XaniText(
                            copy.t(Copy.GameRankWins, "n" to fmtWinnings(me.wins)),
                            Type.Micro, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 11f,
                        )
                    }
                }
            }

            if (me.levels.isNotEmpty()) {
                item(key = "progress") {
                    Spacer(Modifier.height(rdp(10)))
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
                    ) {
                        Box(
                            Modifier.fillMaxWidth().height(rdp(6)).clip(RoundedCornerShape(rdp(4)))
                                .background(ProfileTokens.Border),
                        ) {
                            Box(
                                Modifier.fillMaxWidth(me.progress).height(rdp(6)).clip(RoundedCornerShape(rdp(4)))
                                    .background(ProfileTokens.Accent),
                            )
                        }
                        Spacer(Modifier.height(rdp(8)))
                        XaniText(rankRemaining(copy, me), Type.Label, color = ProfileTokens.Sub, fontSizeOverride = 12f, maxLines = 2)
                    }
                }
            }

            if (me.claimableTotal > 0L) {
                item(key = "claim") {
                    Spacer(Modifier.height(rdp(10)))
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.AccentSoft).padding(rdp(14)),
                    ) {
                        XaniText(copy.t(Copy.GameRankClaimable), Type.LabelBold, color = ProfileTokens.AccentDeep, fontSizeOverride = 14f)
                        Spacer(Modifier.height(rdp(6)))
                        // One line per currency: a claim settles one currency,
                        // so the player sees exactly what is still waiting.
                        me.claimable.groupBy { it.currency }.forEach { (currency, rows) ->
                            XaniText(
                                "${fmtWinnings(rows.sumOf { it.amount })} $currency",
                                Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f,
                            )
                        }
                        Spacer(Modifier.height(rdp(10)))
                        Box(
                            Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12)))
                                .background(ProfileTokens.Accent)
                                .pressable(enabled = !claiming, onClick = { claim() })
                                .padding(vertical = rdp(11)),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (claiming) Spinner(rdp(16), Color.White)
                            else XaniText(
                                copy.t(Copy.GameRankClaimBtn, "n" to fmtWinnings(me.claimableTotal)),
                                Type.LabelBold, color = Color.White, fontSizeOverride = 13f,
                            )
                        }
                    }
                }
            }

            if (me.levels.isNotEmpty()) {
                item(key = "mode") {
                    Spacer(Modifier.height(rdp(10)))
                    XaniText(
                        copy.t(if (me.levels.any { it.claimRequired }) Copy.GameRankClaimNeeded else Copy.GameRankDirect),
                        Type.Caption, color = ProfileTokens.Muted, fontSizeOverride = 11f,
                        modifier = Modifier.padding(horizontal = rdp(4)),
                    )
                }
            }

            if (error.isNotEmpty()) {
                item(key = "error") {
                    Spacer(Modifier.height(rdp(10)))
                    Box(Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.DangerSoft).padding(rdp(12))) {
                        XaniText(error, Type.Caption, color = ProfileTokens.Danger, fontSizeOverride = 12f)
                    }
                }
            }

            if (me.levels.isNotEmpty()) {
                item(key = "ladder-head") {
                    Spacer(Modifier.height(rdp(16)))
                    XaniText(copy.t(Copy.GameRankLadder), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f, modifier = Modifier.padding(start = rdp(4)))
                    Spacer(Modifier.height(rdp(8)))
                }
                item(key = "ladder") {
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
                        verticalArrangement = Arrangement.spacedBy(rdp(10)),
                    ) {
                        me.levels.forEach { lvl -> LadderRow(copy, lvl) }
                    }
                }
            }

            item(key = "history-head") {
                Spacer(Modifier.height(rdp(16)))
                XaniText(copy.t(Copy.GameRankHistory), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f, modifier = Modifier.padding(start = rdp(4)))
                Spacer(Modifier.height(rdp(4)))
            }
            if (!loading && history.isEmpty()) {
                item(key = "history-empty") {
                    XaniText(
                        copy.t(Copy.GameRankHistoryEmpty), Type.Caption, color = ProfileTokens.Sub,
                        fontSizeOverride = 13f, modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                    )
                }
            }
            history.forEach { r ->
                item(key = "gr-${r.id}") { HistoryRow(copy, r) }
            }
            if (!atEnd && history.isNotEmpty()) {
                item(key = "more") {
                    Box(
                        Modifier.fillMaxWidth().padding(top = rdp(10)).clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                            .pressable(enabled = !loadingMore, onClick = { loadOlder() })
                            .padding(vertical = rdp(12)),
                        contentAlignment = Alignment.Center,
                    ) {
                        if (loadingMore) Spinner(rdp(16), ProfileTokens.Accent)
                        else XaniText(copy.t(Copy.RewardsOlder), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                    }
                }
            }
        }

        if (toast.isNotEmpty()) {
            Box(
                Modifier.align(Alignment.BottomCenter).padding(bottom = rdp(24), start = rdp(24), end = rdp(24))
                    .clip(RoundedCornerShape(rdp(14))).background(ProfileTokens.Text).padding(horizontal = rdp(16), vertical = rdp(12)),
            ) { XaniText(toast, Type.LabelBold, color = Color.White, fontSizeOverride = 13f) }
        }
    }
}

/** One rung: what it takes, what it pays, and where the player stands on it. */
@Composable
private fun LadderRow(copy: Copy, lvl: GameRankLevel) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            XaniText(
                if (lvl.title.isNotBlank()) {
                    copy.t(Copy.GameRankLevelNamed, "l" to lvl.level.toString(), "t" to lvl.title)
                } else {
                    copy.t(Copy.GameRankLevelPlain, "l" to lvl.level.toString())
                },
                Type.LabelBold,
                color = if (lvl.reached) ProfileTokens.Text else ProfileTokens.Sub,
                fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            XaniText(
                copy.t(Copy.GameRankLadderNeed, "n" to fmtWinnings(lvl.minWinnings)),
                Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f, maxLines = 1,
            )
        }
        Spacer(Modifier.width(rdp(8)))
        Column(horizontalAlignment = Alignment.End) {
            XaniText(
                "${fmtWinnings(lvl.rewardAmount)} ${lvl.currency}",
                Type.LabelBold,
                color = if (lvl.reached) ProfileTokens.Text else ProfileTokens.Sub,
                fontSizeOverride = 13f, maxLines = 1,
            )
            XaniText(
                copy.t(ladderStatus(lvl)),
                Type.Micro,
                color = if (lvl.rewardStatus == "claimable") ProfileTokens.AccentDeep else ProfileTokens.Sub,
                fontSizeOverride = 10f, maxLines = 1,
            )
        }
    }
}

/** One granted reward, newest first in the history list. */
@Composable
private fun HistoryRow(copy: Copy, r: GameRankReward) {
    Row(
        Modifier.fillMaxWidth().padding(vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f)) {
            XaniText(
                r.title.ifBlank {
                    if (r.source == "admin") copy.t(Copy.GameRankFromAdmin)
                    else copy.t(Copy.GameRankFromLevel, "l" to r.levelNo.toString())
                },
                Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            XaniText(
                listOf(
                    if (r.source == "admin") copy.t(Copy.GameRankFromAdmin) else copy.t(Copy.GameRankFromLevel, "l" to r.levelNo.toString()),
                    txnStamp(r.grantedAtMs),
                ).filter { it.isNotBlank() }.joinToString(" · "),
                Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f,
                maxLines = 1, overflow = TextOverflow.Ellipsis,
            )
            if (r.status == "claimable" && r.expiresAtMs > 0L) {
                XaniText(
                    copy.t(Copy.TxnExpires, "date" to txnStamp(r.expiresAtMs)),
                    Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 10f, maxLines = 1,
                )
            }
        }
        Spacer(Modifier.width(rdp(8)))
        Column(horizontalAlignment = Alignment.End) {
            XaniText("+${fmtWinnings(r.amount)} ${r.currency}", Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
            XaniText(copy.t(rewardStatus(r.status)), Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f)
        }
    }
}

/** "Level 3 · Gold", or the not-yet-ranked line, for the hero card. */
private fun rankLabel(copy: Copy, me: GameRankOverview): String = when {
    me.level <= 0 -> copy.t(Copy.GameRankUnranked)
    me.title.isNotBlank() -> copy.t(Copy.GameRankLevelNamed, "l" to me.level.toString(), "t" to me.title)
    else -> copy.t(Copy.GameRankLevelPlain, "l" to me.level.toString())
}

/** How much more to win for the next level, or "top level" at the end. */
private fun rankRemaining(copy: Copy, me: GameRankOverview): String = when {
    me.nextMin <= 0L && me.level > 0 -> copy.t(Copy.GameRankTopLevel)
    me.nextTitle.isNotBlank() -> copy.t(Copy.GameRankRemainingNamed, "n" to fmtWinnings(me.remaining), "t" to me.nextTitle)
    else -> copy.t(Copy.GameRankRemaining, "n" to fmtWinnings(me.remaining), "l" to me.nextLevel.toString())
}

/** A rung's state: locked until reached, then whatever its grant became. */
private fun ladderStatus(lvl: GameRankLevel): String = when {
    !lvl.reached -> Copy.GameRankStatusLocked
    lvl.rewardStatus == "claimable" -> Copy.GameRankStatusClaimable
    lvl.rewardStatus == "claimed" -> Copy.GameRankStatusClaimed
    lvl.rewardStatus == "paid" -> Copy.GameRankStatusPaid
    lvl.rewardStatus == "expired" -> Copy.GameRankStatusExpired
    else -> Copy.GameRankStatusReached
}

private fun rewardStatus(status: String): String = when (status) {
    "claimable" -> Copy.GameRankStatusClaimable
    "claimed" -> Copy.GameRankStatusClaimed
    "expired" -> Copy.GameRankStatusExpired
    "void" -> Copy.GameRankStatusExpired
    else -> Copy.GameRankStatusPaid
}
