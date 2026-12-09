package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * PK winning ranking as the host sees it. Everything on this surface is
 * server-computed — the stage, the thresholds, the streak, the next
 * milestone, the claimable amount. The phone never advances the ladder
 * itself and never prices a reward.
 *
 * Stages are earned by winning Random PKs: a 5-minute fight, a win (not
 * a loss or draw), with enough gift coins received (and optionally sent)
 * during the fight — per-stage gates configured by operators. Every Random
 * PK still appears on the rank screen (ended, missed, cancelled) with the
 * server's reason when it did not count. A loss, a draw, or a cancel never
 * resets ladder progress. Rewards credit through the standard wallet ledger
 * with an idempotency key, so a double-tap on claim pays exactly once.
 */

@Immutable
data class PkRankLevel(
    val id: Long,
    val levelNo: Int,
    val title: String,
    val winsAtLeast: Int,
    val rewardCoins: Long,
    /** Wallet this stage pays into: coins, diamonds or beans. */
    val rewardCurrency: String,
    val minReceivedCoins: Long,
    val minSentCoins: Long,
    val claimRequired: Boolean,
    val enabled: Boolean,
    /** This host's grant for the rung: claimable, claimed, paid, expired, or empty. */
    val rewardStatus: String = "",
) {
    companion object {
        fun from(json: JSONObject): PkRankLevel {
            // Overview sends LevelView (`level_id` / `level`); admin lists send
            // the store row (`id` / `level_no`). Read both so the ladder is
            // never an empty filter of zero-id rows.
            val id = json.id("level_id").takeIf { it != 0L } ?: json.id("id")
            val levelNo = json.int("level").takeIf { it != 0 } ?: json.int("level_no")
            val enabled = if (!json.has("enabled") || json.isNull("enabled")) true else json.bool("enabled")
            return PkRankLevel(
                id = id,
                levelNo = levelNo,
                title = json.str("title"),
                winsAtLeast = json.int("wins_at_least"),
                rewardCoins = json.long("reward_coins"),
                rewardCurrency = json.str("reward_currency").ifBlank { "coins" },
                minReceivedCoins = json.long("min_received_coins"),
                minSentCoins = json.long("min_sent_coins"),
                claimRequired = json.bool("claim_required"),
                enabled = enabled,
                rewardStatus = json.str("reward_status"),
            )
        }
    }
}

/** Where a host stands right now against the live ladder. */
@Immutable
data class PkRankStanding(
    val level: Int,
    val levelId: Long,
    val title: String,
    val currentWins: Int,
    val nextLevel: Int,
    val nextTitle: String,
    val nextWins: Int,
    val remaining: Int,
) {
    companion object {
        fun from(json: JSONObject?) = json?.let {
            PkRankStanding(
                level = it.int("level"),
                levelId = it.id("level_id"),
                title = it.str("title"),
                currentWins = it.int("current_wins"),
                nextLevel = it.int("next_level"),
                nextTitle = it.str("next_title"),
                nextWins = it.int("next_wins"),
                remaining = it.int("remaining"),
            )
        } ?: PkRankStanding(0, 0L, "", 0, 0, "", 0, 0)
    }
}

/** Snap-style daily streak: breaks on a missed day OR on a Random-PK loss. */
@Immutable
data class PkRankStreak(
    val days: Int,
    val bestDays: Int,
    val lifetimeWins: Int,
    val monthlyWins: Int,
) {
    companion object {
        fun from(json: JSONObject?) = json?.let {
            PkRankStreak(
                days = it.int("streak_days"),
                bestDays = it.int("best_streak_days"),
                lifetimeWins = it.int("lifetime_wins"),
                monthlyWins = it.int("monthly_wins"),
            )
        } ?: PkRankStreak(0, 0, 0, 0)
    }
}

@Immutable
data class PkRankReward(
    val id: Long,
    val levelNo: Int,
    val title: String,
    val source: String,
    val amount: Long,
    val currency: String,
    val status: String,
    val note: String,
    val grantedAtMillis: Long,
) {
    val isClaimable: Boolean get() = status == "claimable"

    companion object {
        fun from(json: JSONObject) = PkRankReward(
            id = json.id("id"),
            levelNo = json.int("level_no"),
            title = json.str("title"),
            source = json.str("source"),
            amount = json.long("amount"),
            currency = json.str("currency"),
            status = json.str("status"),
            note = json.str("note"),
            grantedAtMillis = json.epoch("granted_at"),
        )
    }
}

/** What the badge chip on a public profile shows. */
@Immutable
data class PkRankBadge(
    val streakDays: Int,
    val bestStreakDays: Int,
    val monthlyWins: Int,
    val lifetimeWins: Int,
) {
    companion object {
        fun from(json: JSONObject) = PkRankBadge(
            streakDays = json.int("streak_days"),
            bestStreakDays = json.int("best_streak_days"),
            monthlyWins = json.int("monthly_wins"),
            lifetimeWins = json.int("lifetime_wins"),
        )
    }
}

/** One Random PK this host finished — counted or not, with the reason. */
@Immutable
data class PkRankMatch(
    val id: Long,
    val opponentId: Long,
    val opponentUsername: String,
    val opponentName: String,
    val result: String,
    val counted: Boolean,
    val skipReason: String,
    val reasonText: String,
    val elapsedSec: Int,
    val durationSec: Int,
    val receivedDiamonds: Long,
    val sentCoins: Long,
    val wonAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = PkRankMatch(
            id = json.id("id"),
            opponentId = json.id("opponent_id"),
            opponentUsername = json.str("opponent_username"),
            opponentName = json.str("opponent_name"),
            result = json.str("result"),
            counted = json.bool("counted"),
            skipReason = json.str("skip_reason"),
            reasonText = json.str("reason_text"),
            elapsedSec = json.int("elapsed_sec"),
            durationSec = json.int("duration_sec"),
            receivedDiamonds = json.long("received_diamonds"),
            sentCoins = json.long("sent_coins"),
            wonAtMs = json.long("won_at_ms"),
        )
    }
}

/** My rank screen: standing + ladder + streak + claimables all in one. */
@Immutable
data class PkRankOverview(
    val enabled: Boolean,
    val standing: PkRankStanding,
    val streak: PkRankStreak,
    val levels: List<PkRankLevel>,
    val claimables: List<PkRankReward>,
    val claimableCoins: Long,
    /** 1 = daily ladder: pay highest stage at day end, Stage 1 tomorrow. */
    val cycleDays: Int = 1,
    val cycleEndsMs: Long = 0L,
    val recentMatches: List<PkRankMatch> = emptyList(),
) {
    companion object {
        fun from(json: JSONObject) = PkRankOverview(
            enabled = json.bool("enabled", true),
            standing = PkRankStanding.from(json.obj("standing")),
            streak = PkRankStreak.from(json.obj("streak")),
            levels = json.objects("levels").map(PkRankLevel::from),
            claimables = json.objects("claimables").map(PkRankReward::from),
            claimableCoins = json.long("claimable_coins"),
            cycleDays = json.int("cycle_days", 1).coerceAtLeast(1),
            cycleEndsMs = json.long("cycle_ends_ms"),
            recentMatches = json.objects("recent_matches").map(PkRankMatch::from),
        )
    }
}

@Immutable
data class PkRankClaimResult(
    val amount: Long,
    val currency: String,
    val count: Int,
) {
    companion object {
        fun from(json: JSONObject) = PkRankClaimResult(
            amount = json.long("amount"),
            currency = json.str("currency", "coins"),
            count = json.int("count"),
        )
    }
}

class PkRankApi internal constructor(private val api: ApiClient) {

    /** Standing, ladder, streak, and rewards waiting to claim — one call. */
    suspend fun me(): ApiResponse<PkRankOverview> =
        api.get("/v1/me/pk/rank", authenticated = true) { PkRankOverview.from(it) }

    /** History of my Random PKs — counted and not, newest first. */
    suspend fun matches(beforeId: Long = 0L, limit: Int = 50): ApiResponse<List<PkRankMatch>> =
        api.get(
            "/v1/me/pk/rank/matches",
            buildMap {
                put("limit", limit.toString())
                if (beforeId > 0L) put("before", beforeId.toString())
            },
            authenticated = true,
        ) { it.objects("matches").map(PkRankMatch::from) }

    /** History of my PK-rank rewards, cursor paged. */
    suspend fun rewards(status: String = "", beforeId: Long = 0L, limit: Int = 50): ApiResponse<List<PkRankReward>> =
        api.get(
            "/v1/me/pk/rank/rewards",
            buildMap {
                put("limit", limit.toString())
                if (status.isNotEmpty()) put("status", status)
                if (beforeId > 0L) put("before", beforeId.toString())
            },
            authenticated = true,
        ) { it.objects("rewards").map(PkRankReward::from) }

    /** Credits every unclaimed reward. clientId is the idempotency key. */
    suspend fun claim(clientId: String, rewardIds: List<Long> = emptyList()): ApiResponse<PkRankClaimResult> =
        api.post(
            "/v1/me/pk/rank/claim",
            jsonOf(
                "client_id" to clientId,
                "reward_ids" to rewardIds.map { it.toString() },
            ),
            authenticated = true,
        ) { PkRankClaimResult.from(it) }

    /** Public chip on someone's profile card: streak + monthly wins + lifetime. */
    suspend fun badge(userId: Long): ApiResponse<PkRankBadge> =
        api.get("/v1/users/$userId/pk/rank/badge", authenticated = true) { PkRankBadge.from(it) }
}
