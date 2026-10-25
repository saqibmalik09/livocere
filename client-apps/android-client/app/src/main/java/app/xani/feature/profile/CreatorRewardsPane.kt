package app.xani.feature.profile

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
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.CreatorMeData
import app.xani.core.net.CreatorRewardData
import app.xani.core.net.Xani
import app.xani.i18n.Copy
import app.xani.ui.components.Spinner
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

/**
 * The Creator half of the rewards screen: what gifting on this account's
 * posts earned — gift credits and milestone bonuses over four windows — the
 * claimable money with its Claim button, and the policy lines the admin chose
 * to show ("How it works"). Every figure is the server's; the pane only
 * renders and refreshes after a claim.
 */
@Composable
internal fun CreatorRewardsPane(copy: Copy) {
    var me by remember { mutableStateOf(CreatorMeData.Empty) }
    var rewards by remember { mutableStateOf<List<CreatorRewardData>>(emptyList()) }
    var cursor by remember { mutableStateOf("") }
    var loading by remember { mutableStateOf(true) }
    var loadingMore by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    var claiming by remember { mutableStateOf(false) }
    var toast by remember { mutableStateOf("") }
    var range by remember { mutableStateOf("today") }
    var key by remember { mutableIntStateOf(0) }

    LaunchedEffect(key) {
        loading = true
        val m = Xani.creator.me()
        val v = m.value
        if (v == null) {
            error = m.message
            loading = false
            return@LaunchedEffect
        }
        me = v
        error = ""
        if (v.enabled) {
            val r = Xani.creator.rewards()
            r.value?.let { page ->
                rewards = page.items
                cursor = page.nextCursor
            }
        }
        loading = false
    }
    LaunchedEffect(toast) {
        if (toast.isEmpty()) return@LaunchedEffect
        delay(3_500)
        toast = ""
    }

    var moreKey by remember { mutableIntStateOf(0) }
    LaunchedEffect(moreKey) {
        if (moreKey == 0 || cursor.isEmpty()) return@LaunchedEffect
        loadingMore = true
        Xani.creator.rewards(cursor = cursor).value?.let { page ->
            val seen = rewards.mapTo(HashSet()) { it.id }
            rewards = rewards + page.items.filter { it.id !in seen }
            cursor = page.nextCursor
        }
        loadingMore = false
    }

    if (loading && me == CreatorMeData.Empty) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { Spinner(rdp(20), ProfileTokens.Accent) }
        return
    }
    if (!me.enabled) {
        Box(Modifier.fillMaxWidth().padding(rdp(24)), contentAlignment = Alignment.Center) {
            XaniText(
                error.ifBlank { copy.t(Copy.CreatorOff) },
                Type.Caption, color = ProfileTokens.Sub, fontSizeOverride = 13f,
            )
        }
        return
    }

    val period = when (range) {
        "week" -> me.week
        "month" -> me.month
        "all" -> me.total
        else -> me.today
    }

    Box(Modifier.fillMaxSize()) {
        LazyColumn(
            Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = rdp(16), end = rdp(16), top = rdp(12), bottom = rdp(32)),
        ) {
            item(key = "ranges") {
                Row(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(14))).background(ProfileTokens.Bg2).padding(rdp(3)),
                ) {
                    listOf(
                        "today" to Copy.RewardsToday, "week" to Copy.RewardsWeek,
                        "month" to Copy.RewardsMonth, "all" to Copy.RewardsAll,
                    ).forEach { (k, label) ->
                        val on = range == k
                        Box(
                            Modifier.weight(1f).clip(RoundedCornerShape(rdp(11)))
                                .background(if (on) ProfileTokens.Bg else Color.Transparent)
                                .pressable(onClick = { if (!on) range = k })
                                .padding(vertical = rdp(8)),
                            contentAlignment = Alignment.Center,
                        ) {
                            XaniText(copy.t(label), if (on) Type.LabelBold else Type.Label, color = if (on) ProfileTokens.Text else ProfileTokens.Sub, fontSizeOverride = 13f)
                        }
                    }
                }
                Spacer(Modifier.height(rdp(12)))
            }

            item(key = "hero") {
                Column(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(20)))
                        .background(Brush.linearGradient(listOf(Color(0xFF7C3AED), Color(0xFFA855F7))))
                        .padding(rdp(18)),
                ) {
                    XaniText(copy.t(Copy.CreatorEarned), Type.Caption, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 12f)
                    Spacer(Modifier.height(rdp(6)))
                    XaniText(
                        "${crAmt(period.earned + period.bonus)} ${me.receiveCurrency}",
                        Type.H1, color = Color.White, fontSizeOverride = 32f, maxLines = 1, overflow = TextOverflow.Ellipsis,
                    )
                    Spacer(Modifier.height(rdp(6)))
                    XaniText(
                        "${copy.t(Copy.CreatorGiftsLbl)} ${crAmt(period.giftCount)} · ${copy.t(Copy.CreatorBonusLbl)} ${crAmt(period.bonus)}",
                        Type.Micro, color = Color.White.copy(alpha = 0.85f), fontSizeOverride = 11f,
                    )
                }
            }

            if (me.claim.delivery == "claim") {
                item(key = "claim") {
                    Spacer(Modifier.height(rdp(10)))
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
                    ) {
                        XaniText(copy.t(Copy.RewardsClaimable), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 14f)
                        Spacer(Modifier.height(rdp(6)))
                        if (me.claimable.isEmpty()) {
                            XaniText("0", Type.Label, color = ProfileTokens.Sub, fontSizeOverride = 13f)
                        } else {
                            me.claimable.forEach { c ->
                                XaniText(
                                    "${crAmt(c.amount)} ${c.currency}",
                                    Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 16f,
                                )
                            }
                        }
                        Spacer(Modifier.height(rdp(10)))
                        val canClaim = me.claim.open && !claiming && me.claimable.any { it.amount > 0 }
                        Box(
                            Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(12)))
                                .background(if (canClaim) ProfileTokens.Accent else ProfileTokens.Bg)
                                .pressable(enabled = canClaim, onClick = { claiming = true })
                                .padding(vertical = rdp(11)),
                            contentAlignment = Alignment.Center,
                        ) {
                            if (claiming) Spinner(rdp(16), Color.White)
                            else XaniText(
                                copy.t(Copy.CreatorClaim),
                                Type.LabelBold,
                                color = if (canClaim) Color.White else ProfileTokens.Sub,
                                fontSizeOverride = 13f,
                            )
                        }
                        if (!me.claim.open) {
                            Spacer(Modifier.height(rdp(6)))
                            XaniText(copy.t(Copy.CreatorClaimClosed), Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f)
                        }
                    }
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

            if (me.policy.isNotEmpty()) {
                item(key = "policy") {
                    Spacer(Modifier.height(rdp(16)))
                    XaniText(copy.t(Copy.CreatorHow), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f, modifier = Modifier.padding(start = rdp(4)))
                    Spacer(Modifier.height(rdp(8)))
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(rdp(16))).background(ProfileTokens.Bg2).padding(rdp(14)),
                        verticalArrangement = Arrangement.spacedBy(rdp(8)),
                    ) {
                        me.policy.forEach { line ->
                            Row {
                                XaniText("·", Type.Label, color = ProfileTokens.Sub, fontSizeOverride = 12f)
                                Spacer(Modifier.width(rdp(8)))
                                XaniText(line, Type.Label, color = ProfileTokens.Sub, fontSizeOverride = 12f, modifier = Modifier.weight(1f))
                            }
                        }
                    }
                }
            }

            item(key = "list-title") {
                Spacer(Modifier.height(rdp(16)))
                XaniText(copy.t(Copy.RewardsTitle), Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 15f, modifier = Modifier.padding(start = rdp(4)))
                Spacer(Modifier.height(rdp(4)))
            }
            if (!loading && rewards.isEmpty()) {
                item(key = "empty") {
                    XaniText(
                        copy.t(Copy.CreatorEmpty), Type.Caption, color = ProfileTokens.Sub,
                        fontSizeOverride = 13f, modifier = Modifier.padding(start = rdp(4), top = rdp(4)),
                    )
                }
            }
            rewards.forEach { r ->
                item(key = "cr-${r.id}") {
                    Row(
                        Modifier.fillMaxWidth().padding(vertical = rdp(8)),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column(Modifier.weight(1f)) {
                            XaniText(
                                copy.t(if (r.kind == 2) Copy.CreatorKindBonus else Copy.CreatorKindGift),
                                Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f,
                            )
                            XaniText(
                                listOf(r.createdAt.take(10), r.note).filter { it.isNotBlank() }.joinToString(" · "),
                                Type.Micro, color = ProfileTokens.Muted, fontSizeOverride = 11f,
                                maxLines = 1, overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Column(horizontalAlignment = Alignment.End) {
                            XaniText("+${crAmt(r.amount)} ${r.currency}", Type.LabelBold, color = ProfileTokens.Text, fontSizeOverride = 13f)
                            XaniText(
                                copy.t(
                                    when (r.status) {
                                        2 -> Copy.RewardsStatusClaimable
                                        3 -> Copy.RewardsStatusClaimed
                                        else -> Copy.RewardsStatusAdded
                                    },
                                ),
                                Type.Micro, color = ProfileTokens.Sub, fontSizeOverride = 10f,
                            )
                        }
                    }
                }
            }
            if (cursor.isNotEmpty()) {
                item(key = "more") {
                    Box(
                        Modifier.fillMaxWidth().padding(top = rdp(10)).clip(RoundedCornerShape(rdp(12))).background(ProfileTokens.Bg2)
                            .pressable(enabled = !loadingMore, onClick = { moreKey++ })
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

    // The claim itself: one in flight at a time, refresh everything on success.
    LaunchedEffect(claiming) {
        if (!claiming) return@LaunchedEffect
        val r = Xani.creator.claim()
        if (r.ok) {
            toast = r.message
            error = ""
            key++
        } else {
            error = r.message
        }
        claiming = false
    }
}

/** 1 234 567 → "1.2M": creator totals stay readable at any scale. */
private fun crAmt(n: Long): String = when {
    n >= 1_000_000_000L -> "%.1fB".format(n / 1_000_000_000.0)
    n >= 1_000_000L -> "%.1fM".format(n / 1_000_000.0)
    n >= 10_000L -> "%.1fK".format(n / 1_000.0)
    else -> n.toString()
}
