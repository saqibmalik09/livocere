package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Creator rewards wire types: what gifting on posts earned this account —
 * gift credits (instant or held for claim, per the dashboard) plus milestone
 * bonuses — the claim gate, and the plain-language policy lines the admin
 * chose to show. All server-computed; the client only renders.
 */

/** One window's numbers (today / week / month / all-time). */
@Immutable
data class CreatorPeriodData(
    val giftCount: Long,
    val giftCoins: Long,
    val earned: Long,
    val bonus: Long,
) {
    companion object {
        val Empty = CreatorPeriodData(0, 0, 0, 0)
        fun from(json: JSONObject?) = if (json == null) Empty else CreatorPeriodData(
            giftCount = json.long("gift_count"),
            giftCoins = json.long("gift_coins"),
            earned = json.long("earned"),
            bonus = json.long("bonus"),
        )
    }
}

/** Claimable money in one currency, with how many reward rows make it up. */
@Immutable
data class CreatorClaimableData(val currency: String, val count: Long, val amount: Long) {
    companion object {
        fun from(json: JSONObject) = CreatorClaimableData(
            currency = json.str("currency"),
            count = json.long("count"),
            amount = json.long("amount"),
        )
    }
}

/** The claim gate: direct payouts never claim; held ones respect min/max/window. */
@Immutable
data class CreatorClaimGateData(
    val delivery: String,
    val min: Long,
    val max: Long,
    val open: Boolean,
) {
    companion object {
        val Empty = CreatorClaimGateData("direct", 0, 0, false)
        fun from(json: JSONObject?) = if (json == null) Empty else CreatorClaimGateData(
            delivery = json.str("delivery"),
            min = json.long("min"),
            max = json.long("max"),
            open = json.bool("open"),
        )
    }
}

/** The creator rewards header: program state, totals, claimable, policy. */
@Immutable
data class CreatorMeData(
    val enabled: Boolean,
    val giftEnabled: Boolean,
    val receiveCurrency: String,
    val today: CreatorPeriodData,
    val week: CreatorPeriodData,
    val month: CreatorPeriodData,
    val total: CreatorPeriodData,
    val claimable: List<CreatorClaimableData>,
    val claim: CreatorClaimGateData,
    val policy: List<String>,
) {
    companion object {
        val Empty = CreatorMeData(
            false, false, "", CreatorPeriodData.Empty, CreatorPeriodData.Empty,
            CreatorPeriodData.Empty, CreatorPeriodData.Empty, emptyList(),
            CreatorClaimGateData.Empty, emptyList(),
        )

        fun from(json: JSONObject): CreatorMeData {
            val totals = json.obj("totals")
            return CreatorMeData(
                enabled = json.bool("enabled"),
                giftEnabled = json.bool("gift_enabled"),
                receiveCurrency = json.str("receive_currency"),
                today = CreatorPeriodData.from(totals?.obj("today")),
                week = CreatorPeriodData.from(totals?.obj("week")),
                month = CreatorPeriodData.from(totals?.obj("month")),
                total = CreatorPeriodData.from(totals?.obj("total")),
                claimable = json.objects("claimable").map(CreatorClaimableData::from),
                claim = CreatorClaimGateData.from(json.obj("claim")),
                policy = json.strings("policy"),
            )
        }
    }
}

/** One reward row: a gift credit (kind 1) or a milestone bonus (kind 2). */
@Immutable
data class CreatorRewardData(
    val id: Long,
    val postId: Long,
    val kind: Int,
    val amount: Long,
    val currency: String,
    /** 1 paid directly · 2 claimable · 3 claimed. */
    val status: Int,
    val note: String,
    /** RFC3339; screens usually show just the date part. */
    val createdAt: String,
) {
    companion object {
        fun from(json: JSONObject) = CreatorRewardData(
            id = json.id("id"),
            postId = json.id("post_id"),
            kind = json.int("kind", 1),
            amount = json.long("amount"),
            currency = json.str("currency"),
            status = json.int("status", 1),
            note = json.str("note"),
            createdAt = json.str("created_at"),
        )
    }
}

/** One page of rewards, newest first; [nextCursor] empty = no more. */
@Immutable
data class CreatorRewardsPageData(
    val items: List<CreatorRewardData>,
    val nextCursor: String,
)

/** A landed claim: how much moved and the wallet after it. */
@Immutable
data class CreatorClaimResultData(val claimed: Long, val balance: Balance)

/** Typed creator rewards endpoints bound to the live session. */
class CreatorApi internal constructor(private val api: ApiClient) {

    /** The rewards header: totals, claimable money, claim gate and policy. */
    suspend fun me(): ApiResponse<CreatorMeData> =
        api.get("/v1/creator/me", authenticated = true) { CreatorMeData.from(it) }

    /** The reward rows, newest first. [cursor] from the previous page. */
    suspend fun rewards(cursor: String = "", limit: Int = 30): ApiResponse<CreatorRewardsPageData> =
        api.get(
            "/v1/creator/rewards",
            buildMap {
                put("limit", limit.toString())
                if (cursor.isNotEmpty()) put("cursor", cursor)
            },
            authenticated = true,
        ) { d -> CreatorRewardsPageData(d.objects("items").map(CreatorRewardData::from), d.str("next_cursor")) }

    /**
     * Claims every claimable reward inside the configured window and minimum.
     * Safe to retry: a reward row moves money exactly once. 409
     * `claim_below_min` / `nothing_to_claim` explain a refusal in [ApiResponse.message].
     */
    suspend fun claim(): ApiResponse<CreatorClaimResultData> =
        api.post("/v1/creator/claim", JSONObject(), authenticated = true) { d ->
            CreatorClaimResultData(
                claimed = d.long("claimed"),
                balance = Balance.from(d.obj("balance") ?: JSONObject()),
            )
        }
}
