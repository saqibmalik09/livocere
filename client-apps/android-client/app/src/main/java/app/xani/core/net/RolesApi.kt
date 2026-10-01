package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/** Role identity as the server prints it: permanent code, slug, title. */
@Immutable
data class RoleBrief(val id: Int, val code: String, val slug: String, val title: String, val status: Int) {
    companion object {
        val Empty = RoleBrief(0, "", "", "", 0)
        fun from(json: JSONObject?) = if (json == null) Empty else RoleBrief(
            id = json.int("id"),
            code = json.str("code"),
            slug = json.str("slug"),
            title = json.str("title").ifEmpty { json.str("name") },
            status = json.int("status"),
        )
    }
}

/** Membership statuses agreed with the server (`store.Membership*`). */
object MembershipStatus {
    const val ACTIVE = 2
    const val SUSPENDED = 3
    const val REVOKED = 4
    const val BLOCKED = 5
}

/** Request kinds / statuses agreed with the server (`store.Request*`). */
object RoleRequestKind {
    const val ASSIGN = 1
    const val APPLY = 2
    const val TRANSFER = 3
    const val REVOKE = 4
    const val REACTIVATE = 5
}

object RoleRequestStatus {
    const val PENDING = 2
    const val APPROVED = 3
    const val REJECTED = 4
    const val CANCELLED = 5
    const val EXPIRED = 6
}

/** One person's seat in the tree. Used for own roles, upline and downline rows alike. */
@Immutable
data class MembershipData(
    val id: Long,
    val code: String,
    val userId: Long,
    val parentId: Long,
    val rootId: Long,
    val status: Int,
    val depth: Int,
    val treeDepth: Int,
    val directChildren: Int,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
    val referralCode: String,
    val approvedAt: String,
    val createdAt: String,
    val endedReason: String,
    val role: RoleBrief,
) {
    val displayName: String get() = fullName.ifBlank { "@$username" }
    val isActive: Boolean get() = status == MembershipStatus.ACTIVE

    companion object {
        fun from(json: JSONObject) = MembershipData(
            id = json.id("id"),
            code = json.str("code"),
            userId = json.id("user_id"),
            parentId = json.id("parent_id"),
            rootId = json.id("root_id"),
            status = json.int("status"),
            depth = json.int("depth"),
            treeDepth = json.int("tree_depth"),
            directChildren = json.int("direct_children"),
            username = json.str("username"),
            fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"),
            referralCode = json.str("referral_code"),
            approvedAt = json.str("approved_at"),
            createdAt = json.str("created_at"),
            endedReason = json.str("ended_reason"),
            role = RoleBrief.from(json.obj("role")),
        )
    }
}

@Immutable
data class MembershipPage(val items: List<MembershipData>, val next: String) {
    companion object {
        fun from(data: JSONObject) = MembershipPage(
            items = data.objects("items").map(MembershipData::from),
            next = data.str("next_cursor"),
        )
    }
}

/** Compact person, as embedded in requests and code lookups. */
@Immutable
data class UserBriefData(val id: Long, val username: String, val fullName: String, val avatarUrl: String) {
    val displayName: String get() = fullName.ifBlank { "@$username" }

    companion object {
        val Empty = UserBriefData(0L, "", "", "")
        fun from(json: JSONObject?) = if (json == null) Empty else UserBriefData(
            id = json.id("id"),
            username = json.str("username"),
            fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"),
        )
    }
}

/** Compact membership (id, code, person, role) as embedded in requests. */
@Immutable
data class MembershipBriefData(
    val id: Long,
    val code: String,
    val userId: Long,
    val username: String,
    val fullName: String,
    val status: Int,
    val role: RoleBrief,
) {
    val displayName: String get() = fullName.ifBlank { "@$username" }

    companion object {
        fun from(json: JSONObject?): MembershipBriefData? {
            if (json == null) return null
            val id = json.id("id")
            if (id <= 0L) return null
            return MembershipBriefData(
                id = id,
                code = json.str("code"),
                userId = json.id("user_id"),
                username = json.str("username"),
                fullName = json.str("full_name"),
                status = json.int("status"),
                role = RoleBrief.from(json.obj("role")),
            )
        }
    }
}

/**
 * A role request: assign / application / transfer / removal / reactivation.
 * [canDecide] and [canCancel] are the server's verdict for the *caller*; the
 * UI shows buttons from them and the server re-checks on tap.
 */
@Immutable
data class RoleRequestData(
    val id: Long,
    val code: String,
    val kind: Int,
    val status: Int,
    val subject: UserBriefData,
    val subjectUserId: Long,
    val role: RoleBrief,
    val parent: MembershipBriefData?,
    val membership: MembershipBriefData?,
    val requestedBy: UserBriefData,
    val requestedById: Long,
    val decidedBy: UserBriefData?,
    val note: String,
    val reason: String,
    val childrenOnly: Boolean,
    val downlineCount: Int,
    val createdAt: String,
    val decidedAt: String,
    val expiresAt: String,
    val canDecide: Boolean,
    val canCancel: Boolean,
    val kindLabel: String,
    val statusLabel: String,
) {
    val isPending: Boolean get() = status == RoleRequestStatus.PENDING

    companion object {
        fun from(json: JSONObject) = RoleRequestData(
            id = json.id("id"),
            code = json.str("code"),
            kind = json.int("kind"),
            status = json.int("status"),
            subject = UserBriefData.from(json.obj("subject")),
            subjectUserId = json.id("subject_user_id"),
            role = RoleBrief.from(json.obj("role")),
            parent = MembershipBriefData.from(json.obj("parent")),
            membership = MembershipBriefData.from(json.obj("membership")),
            requestedBy = UserBriefData.from(json.obj("requested_by_user")),
            requestedById = json.id("requested_by"),
            decidedBy = json.obj("decided_by_user")?.let(UserBriefData::from),
            note = json.str("note"),
            reason = json.str("reason"),
            childrenOnly = json.bool("children_only"),
            downlineCount = json.int("downline_count"),
            createdAt = json.str("created_at"),
            decidedAt = json.str("decided_at"),
            expiresAt = json.str("expires_at"),
            canDecide = json.bool("can_decide"),
            canCancel = json.bool("can_cancel"),
            kindLabel = json.str("kind_label"),
            statusLabel = json.str("status_label"),
        )
    }
}

@Immutable
data class RoleRequestPage(val items: List<RoleRequestData>, val next: String) {
    companion object {
        fun from(data: JSONObject) = RoleRequestPage(
            items = data.objects("items").map(RoleRequestData::from),
            next = data.str("next_cursor"),
        )
    }
}

/** A code the caller can share, and which roles it onboards. */
@Immutable
data class ReferralCodeData(val code: String, val membershipId: Long, val role: RoleBrief, val targetRoles: List<RoleBrief>) {
    companion object {
        fun from(json: JSONObject) = ReferralCodeData(
            code = json.str("code"),
            membershipId = json.id("membership_id"),
            role = RoleBrief.from(json.obj("role")),
            targetRoles = json.objects("target_roles").map { RoleBrief.from(it) },
        )
    }
}

/** What a code someone typed resolves to, before they commit to applying. */
@Immutable
data class CodeInfoData(val code: String, val owner: UserBriefData, val ownerRole: RoleBrief, val targetRoles: List<RoleBrief>) {
    companion object {
        fun from(json: JSONObject) = CodeInfoData(
            code = json.str("code"),
            owner = UserBriefData.from(json.obj("owner")),
            ownerRole = RoleBrief.from(json.obj("membership")?.obj("role")),
            targetRoles = json.objects("target_roles").map { RoleBrief.from(it) },
        )
    }
}

@Immutable
data class DownlineSummaryRow(val role: RoleBrief, val status: Int, val count: Int) {
    companion object {
        fun from(json: JSONObject) = DownlineSummaryRow(
            role = RoleBrief.from(json.obj("role")),
            status = json.int("status"),
            count = json.int("count"),
        )
    }
}

/**
 * Organisation roles for the signed-in account: what they hold, who is above
 * and below them, codes they can share, requests in flight and — for uplines —
 * the approvals inbox. Every write is pending-by-default on the server; a
 * response with status APPROVED only happens when the caller could approve
 * their own action.
 */
class RolesApi internal constructor(private val api: ApiClient) {
    suspend fun myMemberships(): ApiResponse<List<MembershipData>> =
        api.get("/v1/me/memberships", authenticated = true) { it.objects("items").map(MembershipData::from) }

    suspend fun myCodes(): ApiResponse<List<ReferralCodeData>> =
        api.get("/v1/me/referral-codes", authenticated = true) { it.objects("items").map(ReferralCodeData::from) }

    suspend fun myRequests(cursor: String): ApiResponse<RoleRequestPage> =
        api.get("/v1/me/requests", page(cursor), authenticated = true, map = RoleRequestPage::from)

    suspend fun lookupCode(code: String): ApiResponse<CodeInfoData> =
        api.get("/v1/referral/codes/${code.trim()}", authenticated = true, map = CodeInfoData::from)

    /** "I have a code": the code fixes both the role and the upline. */
    suspend fun redeem(code: String, note: String): ApiResponse<RoleRequestData> =
        api.post("/v1/referral/redeem", jsonOf("code" to code.trim(), "note" to note), authenticated = true, map = RoleRequestData::from)

    /** Apply for one specific role a code opens (codes that onboard several roles). */
    suspend fun apply(code: String, roleSlug: String, note: String): ApiResponse<RoleRequestData> =
        api.post(
            "/v1/requests/apply",
            jsonOf("referral_code" to code.trim(), "role" to roleSlug, "note" to note),
            authenticated = true,
            map = RoleRequestData::from,
        )

    suspend fun membership(id: Long): ApiResponse<MembershipData> =
        api.get("/v1/memberships/$id", authenticated = true, map = MembershipData::from)

    suspend fun upline(id: Long): ApiResponse<List<MembershipData>> =
        api.get("/v1/memberships/$id/upline", authenticated = true) { it.objects("items").map(MembershipData::from) }

    suspend fun summary(id: Long): ApiResponse<List<DownlineSummaryRow>> =
        api.get("/v1/memberships/$id/summary", authenticated = true) { it.objects("items").map(DownlineSummaryRow::from) }

    /** [depth] 1 = direct only; 0 = everyone below (server caps the walk). */
    suspend fun downline(id: Long, depth: Int, cursor: String, query: String = ""): ApiResponse<MembershipPage> {
        val q = HashMap(page(cursor))
        if (depth > 0) q["depth"] = depth.toString()
        if (query.isNotBlank()) q["q"] = query.trim()
        return api.get("/v1/memberships/$id/downline", q, authenticated = true, map = MembershipPage::from)
    }

    suspend fun request(id: Long): ApiResponse<RoleRequestData> =
        api.get("/v1/requests/$id", authenticated = true, map = RoleRequestData::from)

    /** Requests waiting on the caller (or visible to them), newest first. */
    suspend fun inbox(status: Int, cursor: String): ApiResponse<RoleRequestPage> {
        val q = HashMap(page(cursor))
        if (status > 0) q["status"] = status.toString()
        return api.get("/v1/requests/inbox", q, authenticated = true, map = RoleRequestPage::from)
    }

    suspend fun inboxCount(): ApiResponse<Int> =
        api.get("/v1/requests/inbox/count", authenticated = true) { it.int("pending") }

    suspend fun approve(id: Long, note: String): ApiResponse<RoleRequestData> =
        api.post("/v1/requests/$id/approve", jsonOf("note" to note), authenticated = true, map = RoleRequestData::from)

    suspend fun reject(id: Long, reason: String): ApiResponse<RoleRequestData> =
        api.post("/v1/requests/$id/reject", jsonOf("reason" to reason), authenticated = true, map = RoleRequestData::from)

    suspend fun cancel(id: Long, reason: String): ApiResponse<RoleRequestData> =
        api.post("/v1/requests/$id/cancel", jsonOf("reason" to reason), authenticated = true, map = RoleRequestData::from)

    private fun page(cursor: String): Map<String, String> =
        if (cursor.isEmpty()) mapOf("limit" to "30") else mapOf("limit" to "30", "cursor" to cursor)
}
