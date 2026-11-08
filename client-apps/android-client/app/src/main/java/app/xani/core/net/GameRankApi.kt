package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Game winning ranking as the player sees it: the level their game winnings
 * have reached, how much more to win for the next one, and the rewards the
 * ladder has granted. Every threshold and amount is the server's — the phone
 * never prices a reward or decides a level.
 */

/** One rung of the ladder. [rewardAmount] is already priced by the server. */
@Immutable
data class GameRankLevel(
    val levelId: Long,
    val level: Int,
    val title: String,
    val minWinnings: Long,
    val rewardKind: String,
    val rewardPercentBps: Int,
    val rewardAmount: Long,
    val currency: String,
    val claimRequired: Boolean,
    val reached: Boolean,
    /** "" until granted, then claimable / claimed / paid / expired. */
    val rewardStatus: String,
) {
    companion object {
        fun from(json: JSONObject) = GameRankLevel(
            levelId = json.id("level_id"),
            level = json.int("level"),
            title = json.str("title"),
            minWinnings = json.long("min_winnings"),
            rewardKind = json.str("reward_kind"),
            rewardPercentBps = json.int("reward_percent_bps"),
            rewardAmount = json.long("reward_amount"),
            currency = json.str("currency", "coins"),
            claimRequired = json.bool("claim_required"),
            reached = json.bool("reached"),
            rewardStatus = json.str("reward_status"),
        )
    }
}

/** One granted reward, from a level or from an operator. */
@Immutable
data class GameRankReward(
    val id: Long,
    val levelNo: Int,
    val title: String,
    val source: String,
    val amount: Long,
    val currency: String,
    val status: String,
    val grantedAtMs: Long,
    val expiresAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = GameRankReward(
            id = json.id("id"),
            levelNo = json.int("level_no"),
            title = json.str("title"),
            source = json.str("source"),
            amount = json.long("amount"),
            currency = json.str("currency", "coins"),
            status = json.str("status"),
            grantedAtMs = json.epoch("granted_at"),
            expiresAtMs = json.epoch("expires_at"),
        )
    }
}

/**
 * The whole ranking surface in one read: standing, ladder, and anything open
 * to claim. [nextMin] 0 means the top level is reached (or none configured).
 */
@Immutable
data class GameRankOverview(
    val level: Int,
    val levelId: Long,
    val title: String,
    val currentMin: Long,
    val nextLevel: Int,
    val nextTitle: String,
    val nextMin: Long,
    val remaining: Long,
    val winnings: Long,
    val wins: Long,
    val rewardsTotal: Long,
    val claimableTotal: Long,
    val claimable: List<GameRankReward>,
    val levels: List<GameRankLevel>,
) {
    /**
     * True once there is something to show: a configured ladder, or a reward
     * an operator granted by hand (which a player must be able to claim even
     * with no ladder running).
     */
    val visible: Boolean get() = levels.isNotEmpty() || claimableTotal > 0L || rewardsTotal > 0L

    /**
     * How far along the current rung the player is, 0f..1f. Measured between
     * the level they hold and the next threshold, so the bar restarts at each
     * level instead of creeping across the whole ladder.
     */
    val progress: Float
        get() {
            if (nextMin <= 0L) return if (level > 0) 1f else 0f
            val span = nextMin - currentMin
            if (span <= 0L) return 0f
            val done = (winnings - currentMin).coerceAtLeast(0L)
            return (done.toFloat() / span.toFloat()).coerceIn(0f, 1f)
        }

    companion object {
        val Empty = GameRankOverview(
            level = 0, levelId = 0L, title = "", currentMin = 0L,
            nextLevel = 0, nextTitle = "", nextMin = 0L, remaining = 0L,
            winnings = 0L, wins = 0L, rewardsTotal = 0L, claimableTotal = 0L,
            claimable = emptyList(), levels = emptyList(),
        )

        fun from(json: JSONObject) = GameRankOverview(
            level = json.int("level"),
            levelId = json.id("level_id"),
            title = json.str("title"),
            currentMin = json.long("current_min"),
            nextLevel = json.int("next_level"),
            nextTitle = json.str("next_title"),
            nextMin = json.long("next_min"),
            remaining = json.long("remaining"),
            winnings = json.long("winnings"),
            wins = json.long("wins"),
            rewardsTotal = json.long("rewards_total"),
            claimableTotal = json.long("claimable_total"),
            claimable = json.objects("claimable").map(GameRankReward::from),
            levels = json.objects("levels").map(GameRankLevel::from),
        )
    }
}

/** What one claim moved; [duplicate] means a retry landed on an earlier claim. */
@Immutable
data class GameRankClaimResult(
    val amount: Long,
    val currency: String,
    val duplicate: Boolean,
) {
    companion object {
        fun from(json: JSONObject) = GameRankClaimResult(
            amount = json.long("amount"),
            currency = json.str("currency", "coins"),
            duplicate = json.bool("duplicate"),
        )
    }
}

/** Typed game-ranking endpoints bound to the live session. */
class GameRankApi internal constructor(private val api: ApiClient) {

    suspend fun me(): ApiResponse<GameRankOverview> =
        api.get("/v1/me/game-rank", authenticated = true) { GameRankOverview.from(it) }

    suspend fun rewards(status: String = "", beforeId: Long = 0L, limit: Int = 40): ApiResponse<List<GameRankReward>> = api.get(
        "/v1/me/game-rank/rewards",
        buildMap {
            put("limit", limit.toString())
            if (status.isNotEmpty()) put("status", status)
            if (beforeId > 0L) put("before", beforeId.toString())
        },
        authenticated = true,
    ) { it.objects("rewards").map(GameRankReward::from) }

    /** Credits every open reward; [clientId] makes a retry land exactly once. */
    suspend fun claim(clientId: String): ApiResponse<GameRankClaimResult> =
        api.post(
            "/v1/me/game-rank/claim",
            jsonOf("client_id" to clientId),
            authenticated = true,
        ) { GameRankClaimResult.from(it) }
}
