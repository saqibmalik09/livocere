package app.xani.feature.create

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import app.xani.core.net.LiveFeed
import app.xani.core.net.RewardCampaignStatus
import app.xani.core.net.RewardCondition
import app.xani.core.net.RewardEligibility
import app.xani.core.net.RewardToast
import app.xani.core.net.Xani
import app.xani.feature.call.LiveRole
import app.xani.feature.call.LiveSession
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

/**
 * "Am I earning for this?" before and during a live. The setup form asks
 * the server once per broadcast type (audio/video); the HUD asks on entry,
 * again whenever a reward lands, and every minute so the "next reward in"
 * line never drifts far from the server's own projection.
 */
@Composable
internal fun rememberRewardEligibility(isVideo: Boolean, live: Boolean): RewardEligibility? {
    var el by remember { mutableStateOf<RewardEligibility?>(null) }
    var key by remember { mutableStateOf(0) }
    LaunchedEffect(isVideo, live, key) {
        val r = Xani.rewards.eligibility(role = "host", mode = if (isVideo) "video" else "audio")
        r.value?.let { el = it }
    }
    LaunchedEffect(live) {
        if (!live) return@LaunchedEffect
        // The hub says a reward landed: re-read the projection, never patch it.
        LiveFeed.rewards.collect { key++ }
    }
    LaunchedEffect(live) {
        if (!live) return@LaunchedEffect
        while (true) {
            delay(60_000)
            key++
        }
    }
    return el
}

/** One line under the Go Live button: eligible (what / when) or why not. */
@Composable
internal fun RewardEligibilityChip(copy: Copy, el: RewardEligibility?) {
    el ?: return
    if (!el.enabled || el.campaigns.isEmpty()) return
    val next = el.next
    val (tint, text) = when {
        // remaining_ms is period progress left (earlier lives today already
        // counted); next_threshold_ms is the rung itself and would restart
        // the copy at "60m" after a 40m session.
        next != null -> Color(0xFF16A34A) to copy.t(Copy.RewardsEligible) + " · " + copy.t(
            Copy.RewardsEligibleNext,
            "amt" to "${next.nextAmount} ${next.nextAsset}",
            "t" to fmtShort(next.remainingMs.coerceAtLeast(0L).let { if (it > 0L) it else next.nextThresholdMs }),
        )
        el.campaigns.all { it.complete } -> Color(0xFF16A34A) to copy.t(Copy.RewardsEligibleDone)
        else -> {
            val bad = el.campaigns.firstOrNull { !it.eligible }
            Color(0xFFD97706) to copy.t(Copy.RewardsNotEligible) + " · " + notEligibleWhy(copy, bad)
        }
    }
    Row(
        Modifier.fillMaxWidth().padding(bottom = rdp(8)).clip(RoundedCornerShape(rdp(12)))
            .background(tint.copy(alpha = 0.1f)).padding(horizontal = rdp(12), vertical = rdp(8)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(rdp(7)).clip(CircleShape).background(tint))
        Spacer(Modifier.width(rdp(8)))
        Column(Modifier.weight(1f)) {
            XaniText(text, Type.LabelBold, color = tint, fontSizeOverride = 12f, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (next != null && next.levels.size > 1) {
                val ladder = next.levels.joinToString("  ") { l ->
                    (if (l.paid) "✓ " else "") + fmtShort(l.thresholdMs) + " → " + l.amount
                }
                XaniText(ladder, Type.Micro, color = tint.copy(alpha = 0.85f), fontSizeOverride = 10.5f, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

/**
 * HUD line beside the clock while live: "100 coins in 12:30" counting down
 * on the period remaining the server projected, or "100 coins earned" once
 * that hits zero. [roomVerifiedMs] is this seat's clock only — it must not
 * be subtracted from period [RewardCampaignStatus.verifiedMs] (a reopen
 * starts the seat at 0 and would put the full threshold back on screen).
 */
internal fun rewardHudText(
    copy: Copy,
    el: RewardEligibility?,
    @Suppress("UNUSED_PARAMETER") roomVerifiedMs: Long = 0L,
    nowMs: Long = System.currentTimeMillis(),
): String? {
    el ?: return null
    if (!el.enabled) return null
    val next = el.next ?: return null
    val amt = "${next.nextAmount} ${next.nextAsset}"
    // Period remaining at computed_at, advanced while the server is still
    // counting this seat — never from this room's verified clock.
    val age = if (el.counting && next.computedAtMs > 0L) {
        (nowMs - next.computedAtMs).coerceAtLeast(0L)
    } else {
        0L
    }
    val remaining = (next.remainingMs - age).coerceAtLeast(0L)
    return if (remaining == 0L) copy.t(Copy.RewardsHudEarned, "amt" to amt)
    else copy.t(Copy.RewardsHudNext, "amt" to amt, "t" to fmtCountdown(remaining))
}

/**
 * The in-live toast: one reward landed. Dedupes on ledger id across
 * reconnect replays; a second toast within the display window queues behind
 * the first rather than replacing it mid-read.
 *
 * Only while this device still holds a seat (on stage, host not parked).
 * The server already seat-gates delivery; this drops a stale hub frame if
 * the user stood between issue and the toast paint.
 */
@Composable
internal fun rememberRewardToasts(live: Boolean): RewardToast? {
    var current by remember { mutableStateOf<RewardToast?>(null) }
    val seen = remember { HashSet<Long>() }
    val queue = remember { ArrayDeque<RewardToast>() }
    LaunchedEffect(live) {
        if (!live) return@LaunchedEffect
        LiveFeed.rewards.collect { t ->
            val ui = LiveSession.state.value
            // Host timing toast only while this device still holds the host
            // seat; a parked keep-open host must not paint the top banner.
            val hostOffSeat = ui?.role == LiveRole.Host && ui.room.hostParked
            if (ui == null || ui.over || !ui.onStage || hostOffSeat) return@collect
            if (!seen.add(t.ledgerId)) return@collect
            if (seen.size > 512) {
                seen.clear()
                seen.add(t.ledgerId)
            }
            if (current == null) current = t else if (queue.size < 8) queue.addLast(t)
        }
    }
    LaunchedEffect(current) {
        current ?: return@LaunchedEffect
        delay(4_500)
        current = queue.removeFirstOrNull()
    }
    return current
}

@Composable
internal fun RewardToastView(copy: Copy, t: RewardToast, modifier: Modifier = Modifier) {
    val amt = "${t.amount} ${t.asset}"
    val line = when (t.status) {
        "claimable" -> copy.t(Copy.RewardsToastClaimable, "amt" to amt)
        "pending" -> copy.t(Copy.RewardsToastPending, "amt" to amt)
        else -> if (t.before != null && t.after != null) copy.t(Copy.RewardsToastAdded, "amt" to amt, "b" to t.before.toString(), "a" to t.after.toString())
        else "+$amt"
    }
    Row(
        modifier.clip(RoundedCornerShape(rdp(16))).background(Color(0xE6111111)).padding(horizontal = rdp(14), vertical = rdp(10)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(rdp(28)).clip(CircleShape).background(Color(0xFFF59E0B)), contentAlignment = Alignment.Center) {
            Box(Modifier.size(rdp(14)).clip(CircleShape).background(Color(0xFFFCD34D)))
        }
        Spacer(Modifier.width(rdp(10)))
        Column {
            XaniText(line, Type.LabelBold, color = Color.White, fontSizeOverride = 13f, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val sub = buildString {
                if (t.requiredMs > 0L) append(fmtShort(t.requiredMs)).append(" live")
                if (t.addedAt.isNotEmpty()) { if (isNotEmpty()) append(" · "); append(t.addedAt) }
                else if (t.reachedAt.isNotEmpty()) { if (isNotEmpty()) append(" · "); append(t.reachedAt) }
            }
            if (sub.isNotEmpty()) XaniText(sub, Type.Micro, color = Color.White.copy(alpha = 0.75f), fontSizeOverride = 10.5f, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** Prefer the first failed condition (type + required vs actual); else the reason code. */
private fun notEligibleWhy(copy: Copy, c: RewardCampaignStatus?): String {
    c ?: return copy.t(Copy.RewardsNotEligibleNone)
    val failed = c.conditions.firstOrNull { !it.pass }
    if (failed != null) {
        return copy.t(Copy.RewardsNotEligibleNeed, "which" to failedConditionWhich(failed))
    }
    return when (c.reason) {
        "ROLE_NOT_ALLOWED", "MODE_NOT_ALLOWED" -> copy.t(Copy.RewardsNotEligibleRole)
        "USER_ROLE" -> copy.t(Copy.RewardsNotEligibleNeed, "which" to "platform role")
        "TIME_NOT_REACHED" -> copy.t(Copy.RewardsNotEligibleTime, "t" to fmtShort(c.remainingMs.coerceAtLeast(0L)))
        "MAX_TOTAL", "MAX_PER_DAY", "MAX_PER_WEEK", "MAX_PER_MONTH", "MIN_INTERVAL" -> copy.t(Copy.RewardsNotEligibleLimit)
        "POLICY_DISABLED", "" -> copy.t(Copy.RewardsNotEligibleNone)
        else -> copy.t(Copy.RewardsNotEligibleCondition)
    }
}

/** "platform role host (yours: moderator)" — short enough for the chip. */
private fun failedConditionWhich(c: RewardCondition): String {
    val need = prettyVal(c.required)
    val have = prettyVal(c.actual)
    val label = when (c.type) {
        "USER_ROLE" -> "platform role"
        "LIVE_ROLE" -> "live role"
        "LIVE_MODE" -> "live type"
        "SESSION_TIME" -> "session live time"
        "ACCOUNT_AGE" -> "account age (days)"
        "RECEIVED_GIFT_VALUE" -> "gift value received"
        "RECEIVED_GIFT_COUNT" -> "gifts received"
        "UNIQUE_GIFTERS" -> "different gifters"
        "SENT_GIFT_VALUE" -> "gift value sent"
        "SENT_GIFT_COUNT" -> "gifts sent"
        "UNIQUE_RECIPIENTS" -> "different recipients"
        "QUALIFIED_DAYS" -> "qualifying days"
        else -> c.type.lowercase().replace('_', ' ')
    }
    val needPart = if (need.isEmpty()) label else "$label $need"
    return if (have.isEmpty() || have == need) needPart else "$needPart (yours: $have)"
}

/** JSON arrays / quotes → "host, cohost". */
private fun prettyVal(raw: String): String {
    var s = raw.trim()
    if (s.isEmpty() || s == "null" || s == "[]") return ""
    if (s.startsWith("[")) s = s.removePrefix("[").removeSuffix("]")
    return s.split(',').map { it.trim().trim('"').trim('\'') }.filter { it.isNotEmpty() && it != "null" }.joinToString(", ")
}

/** "30m" / "1h 30m" for thresholds. */
internal fun fmtShort(ms: Long): String {
    val m = (ms / 60_000L).coerceAtLeast(0L)
    val h = m / 60L
    return when {
        h > 0L && m % 60L == 0L -> "${h}h"
        h > 0L -> "${h}h ${m % 60L}m"
        else -> "${m}m"
    }
}

/** "12:30" / "1:02:05" for the countdown. */
internal fun fmtCountdown(ms: Long): String {
    val s = (ms + 999L) / 1000L
    val h = s / 3600L
    val m = (s % 3600L) / 60L
    val sec = s % 60L
    return if (h > 0L) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
}
