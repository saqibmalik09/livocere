package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Live leaderboards: top gift senders (coins spent on gifting), top hosts
 * (diamonds earned from gifts), top agencies (downline gift earnings), top
 * creators, and top gamers (coins credited as game wins), each over daily /
 * weekly / monthly / all-time windows. The server caches every board for
 * 15 minutes, so this read is always cheap.
 */

/** One ranked user (or agency owner). [total] is coins for senders and gamers, diamonds otherwise. */
@Immutable
data class LeaderboardRowData(
    val rank: Int,
    val userId: Long,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
    val total: Long,
    /** Creators only: lifetime views across their live posts. */
    val views: Long,
    /** Agencies only: distinct downline members who earned in the period. */
    val members: Long,
    /** Agencies only: referral code + the role it grants, for the Join button. */
    val joinCode: String,
    val joinRole: String,
) {
    companion object {
        fun from(json: JSONObject) = LeaderboardRowData(
            rank = json.int("rank"), userId = json.id("user_id"),
            username = json.str("username"), fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"), total = json.long("total"),
            views = json.long("views"), members = json.long("members"),
            joinCode = json.str("join_code"), joinRole = json.str("join_role"),
        )
    }
}

/** One board: the ranked rows plus when the server computed them. */
@Immutable
data class LeaderboardData(
    val items: List<LeaderboardRowData>,
    val computedAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = LeaderboardData(
            items = json.objects("items").map(LeaderboardRowData::from),
            computedAtMs = json.long("computed_at_ms"),
        )
    }
}

/** Typed leaderboard endpoint bound to the live session. */
class LeaderboardApi internal constructor(private val api: ApiClient) {

    /** [kind]: senders | hosts | agencies | creators | gamers · [period]: daily | weekly | monthly | total. */
    suspend fun board(kind: String, period: String): ApiResponse<LeaderboardData> =
        api.get(
            "/v1/leaderboard",
            mapOf("kind" to kind, "period" to period),
            authenticated = true,
        ) { LeaderboardData.from(it) }
}
