package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Target salary as the earner sees it. A team (e.g. Agency) is Active when
 * X hosts inside it received Y diamonds together. The salary is a fixed
 * amount the server already graded — the phone only paints it.
 */

@Immutable
data class SalaryTier(
    val minUnits: Int,
    val minActive: Int,
    val amount: Long,
) {
    companion object {
        fun from(json: JSONObject) = SalaryTier(
            minUnits = json.int("min_units"),
            minActive = json.int("min_active"),
            amount = json.long("amount"),
        )
    }
}

@Immutable
data class SalaryUnit(
    val userId: Long,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
    val members: Long,
    val diamonds: Long,
    val active: Boolean,
) {
    val displayName: String get() = fullName.ifBlank { username.ifBlank { "…" } }

    companion object {
        fun from(json: JSONObject) = SalaryUnit(
            userId = json.id("user_id"),
            username = json.str("username"),
            fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"),
            members = json.long("members"),
            diamonds = json.long("diamonds"),
            active = json.bool("active"),
        )
    }
}

@Immutable
data class SalaryClaimable(
    val periodId: Long,
    val periodKey: String,
    val label: String,
    val amount: Long,
    val expiresAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = SalaryClaimable(
            periodId = json.id("period_id"),
            periodKey = json.str("period_key"),
            label = json.str("label"),
            amount = json.long("amount"),
            expiresAtMs = json.epoch("expires_at"),
        )
    }
}

@Immutable
data class SalaryProgram(
    val programId: Long,
    val label: String,
    val periodKind: String,
    val periodKey: String,
    val periodEndsAtMs: Long,
    val claimRequired: Boolean,
    val autoClaimDay: Int,
    val minMembers: Int,
    val minDiamonds: Long,
    val unitRoleIds: List<Int>,
    val memberRoleIds: List<Int>,
    val tiers: List<SalaryTier>,
    val unitCount: Int,
    val activeCount: Int,
    val diamonds: Long,
    val amount: Long,
    val currentLevel: Int,
    val needUnits: Int,
    val needActive: Int,
    val nextAmount: Long,
    val targetUnits: Int,
    val targetActive: Int,
    val topUnits: List<SalaryUnit>,
    val claimables: List<SalaryClaimable>,
    val claimableSum: Long,
    val countsFrom: String,
) {
    companion object {
        fun from(json: JSONObject) = SalaryProgram(
            programId = json.id("program_id"),
            label = json.str("label"),
            periodKind = json.str("period_kind", "month"),
            periodKey = json.str("period_key"),
            periodEndsAtMs = json.epoch("period_ends_at"),
            claimRequired = json.bool("claim_required"),
            autoClaimDay = json.int("auto_claim_day"),
            minMembers = json.int("min_members"),
            minDiamonds = json.long("min_diamonds"),
            unitRoleIds = json.ints("unit_role_ids"),
            memberRoleIds = json.ints("member_role_ids"),
            tiers = json.objects("tiers").map(SalaryTier::from),
            unitCount = json.int("unit_count"),
            activeCount = json.int("active_count"),
            diamonds = json.long("diamonds"),
            amount = json.long("amount"),
            currentLevel = json.int("current_level"),
            needUnits = json.int("need_units"),
            needActive = json.int("need_active"),
            nextAmount = json.long("next_amount"),
            targetUnits = json.int("target_units"),
            targetActive = json.int("target_active"),
            topUnits = json.objects("top_units").map(SalaryUnit::from),
            claimables = json.objects("claimables").map(SalaryClaimable::from),
            claimableSum = json.long("claimable_sum"),
            countsFrom = json.str("counts_from"),
        )
    }
}

@Immutable
data class SalaryOverview(
    val programs: List<SalaryProgram>,
    val totalClaimed: Long,
) {
    companion object {
        val Empty = SalaryOverview(emptyList(), 0L)
        fun from(json: JSONObject) = SalaryOverview(
            programs = json.objects("programs").map(SalaryProgram::from),
            totalClaimed = json.long("total_claimed"),
        )
    }
}

@Immutable
data class SalaryUnitsPage(
    val units: List<SalaryUnit>,
    val unitCount: Int,
    val activeCount: Int,
    val diamonds: Long,
    val amount: Long,
) {
    companion object {
        fun from(json: JSONObject) = SalaryUnitsPage(
            units = json.objects("units").map(SalaryUnit::from),
            unitCount = json.int("unit_count"),
            activeCount = json.int("active_count"),
            diamonds = json.long("diamonds"),
            amount = json.long("amount"),
        )
    }
}

@Immutable
data class SalaryPeriodRow(
    val id: Long,
    val programId: Long,
    val periodKey: String,
    val label: String,
    val unitCount: Int,
    val activeCount: Int,
    val diamonds: Long,
    val amount: Long,
    val status: String,
    val finalizedAtMs: Long,
    val expiresAtMs: Long,
    val claimedAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = SalaryPeriodRow(
            id = json.id("id"),
            programId = json.id("program_id"),
            periodKey = json.str("period_key"),
            label = json.str("label"),
            unitCount = json.int("unit_count"),
            activeCount = json.int("active_count"),
            diamonds = json.long("diamonds"),
            amount = json.long("amount"),
            status = json.str("status"),
            finalizedAtMs = json.epoch("finalized_at"),
            expiresAtMs = json.epoch("expires_at"),
            claimedAtMs = json.epoch("claimed_at"),
        )
    }
}

@Immutable
data class SalaryClaimResult(
    val amount: Long,
    val duplicate: Boolean,
) {
    companion object {
        fun from(json: JSONObject) = SalaryClaimResult(
            amount = json.long("amount"),
            duplicate = json.bool("duplicate"),
        )
    }
}

class SalaryApi internal constructor(private val api: ApiClient) {

    suspend fun me(): ApiResponse<SalaryOverview> =
        api.get("/v1/me/salary", authenticated = true) { SalaryOverview.from(it) }

    suspend fun units(programId: Long = 0L, periodId: Long = 0L): ApiResponse<SalaryUnitsPage> = api.get(
        "/v1/me/salary/units",
        buildMap {
            if (programId > 0L) put("program_id", programId.toString())
            if (periodId > 0L) put("period_id", periodId.toString())
        },
        authenticated = true,
    ) { SalaryUnitsPage.from(it) }

    suspend fun history(programId: Long = 0L, beforeId: Long = 0L, limit: Int = 40): ApiResponse<List<SalaryPeriodRow>> = api.get(
        "/v1/me/salary/history",
        buildMap {
            put("limit", limit.toString())
            if (programId > 0L) put("program_id", programId.toString())
            if (beforeId > 0L) put("before", beforeId.toString())
        },
        authenticated = true,
    ) { it.objects("periods").map(SalaryPeriodRow::from) }

    /** Credits every open claimable period; [clientId] makes a retry land once. */
    suspend fun claim(clientId: String): ApiResponse<SalaryClaimResult> =
        api.post(
            "/v1/me/salary/claim",
            jsonOf("client_id" to clientId),
            authenticated = true,
        ) { SalaryClaimResult.from(it) }
}
