package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Role commission as the earner sees it. Every amount, rate and remaining
 * diamond is the server's — the same bands the console saved, applied per
 * downline member. The phone never picks a rate or a level.
 */

@Immutable
data class CommissionLevel(
    val level: Int,
    val minDiamonds: Long,
    val maxDiamonds: Long,
    val rateBps: Int,
    val hosts: Int,
    val diamonds: Long,
    val commissionDiamonds: Long,
) {
    companion object {
        fun from(json: JSONObject) = CommissionLevel(
            level = json.int("level"),
            minDiamonds = json.long("min_diamonds"),
            maxDiamonds = json.long("max_diamonds"),
            rateBps = json.int("rate_bps"),
            hosts = json.int("hosts"),
            diamonds = json.long("diamonds"),
            commissionDiamonds = json.long("commission_diamonds"),
        )
    }
}

@Immutable
data class CommissionHost(
    val userId: Long,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
    val diamonds: Long,
    val rateBps: Int,
    val commissionDiamonds: Long,
    val level: Int,
    val currentMin: Long,
    val nextMin: Long,
    val remaining: Long,
) {
    val displayName: String get() = fullName.ifBlank { username.ifBlank { "…" } }

    companion object {
        fun from(json: JSONObject) = CommissionHost(
            userId = json.id("user_id"),
            username = json.str("username"),
            fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"),
            diamonds = json.long("diamonds"),
            rateBps = json.int("rate_bps"),
            commissionDiamonds = json.long("commission_diamonds"),
            level = json.int("level"),
            currentMin = json.long("current_min"),
            nextMin = json.long("next_tier_min"),
            remaining = json.long("remaining"),
        )
    }
}

@Immutable
data class CommissionClaimable(
    val periodId: Long,
    val periodKey: String,
    val label: String,
    val amount: Long,
    val expiresAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = CommissionClaimable(
            periodId = json.id("period_id"),
            periodKey = json.str("period_key"),
            label = json.str("label"),
            amount = json.long("amount"),
            expiresAtMs = json.epoch("expires_at"),
        )
    }
}

@Immutable
data class CommissionProgram(
    val programId: Long,
    val label: String,
    val periodKind: String,
    val periodKey: String,
    val periodEndsAtMs: Long,
    val claimRequired: Boolean,
    val autoClaimDay: Int,
    val source: String,
    val maxDepth: Int,
    val levels: List<CommissionLevel>,
    val baseDiamonds: Long,
    val estimateDiamonds: Long,
    val hostCount: Int,
    val topHosts: List<CommissionHost>,
    val claimables: List<CommissionClaimable>,
    val claimableSum: Long,
) {
    companion object {
        fun from(json: JSONObject): CommissionProgram {
            val levels = json.objects("levels").map(CommissionLevel::from).ifEmpty {
                json.objects("tiers").mapIndexed { i, t ->
                    CommissionLevel(
                        level = i + 1,
                        minDiamonds = t.long("min_diamonds"),
                        maxDiamonds = t.long("max_diamonds"),
                        rateBps = t.int("rate_bps"),
                        hosts = 0, diamonds = 0L, commissionDiamonds = 0L,
                    )
                }
            }
            return CommissionProgram(
                programId = json.id("program_id"),
                label = json.str("label"),
                periodKind = json.str("period_kind", "month"),
                periodKey = json.str("period_key"),
                periodEndsAtMs = json.epoch("period_ends_at"),
                claimRequired = json.bool("claim_required"),
                autoClaimDay = json.int("auto_claim_day"),
                source = json.str("source", "gifts"),
                maxDepth = json.int("max_depth", 1),
                levels = levels,
                baseDiamonds = json.long("base_diamonds"),
                estimateDiamonds = json.long("estimate_diamonds"),
                hostCount = json.int("host_count"),
                topHosts = json.objects("top_hosts").map(CommissionHost::from),
                claimables = json.objects("claimables").map(CommissionClaimable::from),
                claimableSum = json.long("claimable_sum"),
            )
        }
    }
}

@Immutable
data class CommissionOverview(
    val programs: List<CommissionProgram>,
    val totalClaimed: Long,
) {
    companion object {
        val Empty = CommissionOverview(emptyList(), 0L)
        fun from(json: JSONObject) = CommissionOverview(
            programs = json.objects("programs").map(CommissionProgram::from),
            totalClaimed = json.long("total_claimed"),
        )
    }
}

@Immutable
data class CommissionPeriodRow(
    val id: Long,
    val programId: Long,
    val periodKey: String,
    val label: String,
    val baseDiamonds: Long,
    val commissionDiamonds: Long,
    val hostCount: Int,
    val status: String,
    val finalizedAtMs: Long,
    val expiresAtMs: Long,
    val claimedAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = CommissionPeriodRow(
            id = json.id("id"),
            programId = json.id("program_id"),
            periodKey = json.str("period_key"),
            label = json.str("label"),
            baseDiamonds = json.long("base_diamonds"),
            commissionDiamonds = json.long("commission_diamonds"),
            hostCount = json.int("host_count"),
            status = json.str("status"),
            finalizedAtMs = json.epoch("finalized_at"),
            expiresAtMs = json.epoch("expires_at"),
            claimedAtMs = json.epoch("claimed_at"),
        )
    }
}

@Immutable
data class CommissionDay(
    val key: String,
    val diamonds: Long,
) {
    companion object {
        fun from(json: JSONObject) = CommissionDay(json.str("key"), json.long("diamonds"))
    }
}

@Immutable
data class CommissionClaimResult(
    val amount: Long,
    val duplicate: Boolean,
) {
    companion object {
        fun from(json: JSONObject) = CommissionClaimResult(
            amount = json.long("amount"),
            duplicate = json.bool("duplicate"),
        )
    }
}

class CommissionApi internal constructor(private val api: ApiClient) {

    suspend fun me(): ApiResponse<CommissionOverview> =
        api.get("/v1/me/commission", authenticated = true) { CommissionOverview.from(it) }

    suspend fun hosts(programId: Long = 0L, periodId: Long = 0L): ApiResponse<List<CommissionHost>> = api.get(
        "/v1/me/commission/hosts",
        buildMap {
            if (programId > 0L) put("program_id", programId.toString())
            if (periodId > 0L) put("period_id", periodId.toString())
        },
        authenticated = true,
    ) { it.objects("hosts").map(CommissionHost::from) }

    suspend fun history(programId: Long = 0L, beforeId: Long = 0L, limit: Int = 40): ApiResponse<List<CommissionPeriodRow>> = api.get(
        "/v1/me/commission/history",
        buildMap {
            put("limit", limit.toString())
            if (programId > 0L) put("program_id", programId.toString())
            if (beforeId > 0L) put("before", beforeId.toString())
        },
        authenticated = true,
    ) { it.objects("periods").map(CommissionPeriodRow::from) }

    suspend fun series(programId: Long, bucket: String = "day", n: Int = 14): ApiResponse<List<CommissionDay>> = api.get(
        "/v1/me/commission/series",
        mapOf("program_id" to programId.toString(), "bucket" to bucket, "n" to n.toString()),
        authenticated = true,
    ) { it.objects("points").map(CommissionDay::from) }

    /** Credits every open claimable period; [clientId] makes a retry land once. */
    suspend fun claim(clientId: String): ApiResponse<CommissionClaimResult> =
        api.post(
            "/v1/me/commission/claim",
            jsonOf("client_id" to clientId),
            authenticated = true,
        ) { CommissionClaimResult.from(it) }
}
