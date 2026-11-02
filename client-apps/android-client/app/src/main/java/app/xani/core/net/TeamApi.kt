package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Management panel: the signed-in user's downline, grouped by role, with
 * gift sending (coins) and receiving (diamonds) over today / week / month.
 * Counts and amounts are the server's; the phone only paints them.
 */

@Immutable
data class TeamRoleTotal(
    val roleId: Int,
    val roleTitle: String,
    val roleSlug: String,
    val roleCode: String,
    val people: Long,
    val sentCoins: Long,
    val receivedDiamonds: Long,
    val creatable: Boolean = false,
) {
    companion object {
        fun from(json: JSONObject) = TeamRoleTotal(
            roleId = json.int("role_id"),
            roleTitle = json.str("role_title"),
            roleSlug = json.str("role_slug"),
            roleCode = json.str("role_code"),
            people = json.long("people"),
            sentCoins = json.long("sent_coins"),
            receivedDiamonds = json.long("received_diamonds"),
            creatable = json.flag("creatable"),
        )
    }
}

@Immutable
data class TeamOverview(
    val eligible: Boolean,
    val period: String,
    val from: String,
    val to: String,
    val people: Long,
    val sentCoins: Long,
    val receivedDiamonds: Long,
    val roles: List<TeamRoleTotal>,
) {
    companion object {
        val Empty = TeamOverview(false, "today", "", "", 0L, 0L, 0L, emptyList())
        fun from(json: JSONObject) = TeamOverview(
            eligible = json.flag("eligible"),
            period = json.str("period", "today"),
            from = json.str("from"),
            to = json.str("to"),
            people = json.long("people"),
            sentCoins = json.long("sent_coins"),
            receivedDiamonds = json.long("received_diamonds"),
            roles = json.objects("roles").map(TeamRoleTotal::from),
        )
    }
}

@Immutable
data class TeamMemberRow(
    val membershipId: Long,
    val userId: Long,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
    val roleId: Int,
    val roleTitle: String,
    val roleSlug: String,
    val depth: Int,
    val directChildren: Long,
    val sentCoins: Long,
    val receivedDiamonds: Long,
) {
    val displayName: String get() = fullName.ifBlank { if (username.isNotBlank()) "@$username" else "…" }

    companion object {
        fun from(json: JSONObject) = TeamMemberRow(
            membershipId = json.id("membership_id"),
            userId = json.id("user_id"),
            username = json.str("username"),
            fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"),
            roleId = json.int("role_id"),
            roleTitle = json.str("role_title"),
            roleSlug = json.str("role_slug"),
            depth = json.int("depth"),
            directChildren = json.long("direct_children"),
            sentCoins = json.long("sent_coins"),
            receivedDiamonds = json.long("received_diamonds"),
        )
    }
}

@Immutable
data class TeamMembersPage(
    val period: String,
    val from: String,
    val to: String,
    val roleId: Int,
    val items: List<TeamMemberRow>,
    val next: String,
) {
    companion object {
        fun from(json: JSONObject) = TeamMembersPage(
            period = json.str("period", "today"),
            from = json.str("from"),
            to = json.str("to"),
            roleId = json.int("role_id"),
            items = json.objects("items").map(TeamMemberRow::from),
            next = json.str("next_cursor"),
        )
    }
}

@Immutable
data class TeamDayRow(
    val day: String,
    val sentCoins: Long,
    val receivedDiamonds: Long,
) {
    companion object {
        fun from(json: JSONObject) = TeamDayRow(
            day = json.str("day"),
            sentCoins = json.long("sent_coins"),
            receivedDiamonds = json.long("received_diamonds"),
        )
    }
}

@Immutable
data class TeamMemberDetail(
    val period: String,
    val from: String,
    val to: String,
    val member: TeamMemberRow,
    val sentCoins: Long,
    val receivedDiamonds: Long,
    val days: List<TeamDayRow>,
) {
    companion object {
        fun from(json: JSONObject) = TeamMemberDetail(
            period = json.str("period", "today"),
            from = json.str("from"),
            to = json.str("to"),
            member = json.obj("member")?.let(TeamMemberRow::from) ?: TeamMemberRow.from(json),
            sentCoins = json.long("sent_coins"),
            receivedDiamonds = json.long("received_diamonds"),
            days = json.objects("days").map(TeamDayRow::from),
        )
    }
}

class TeamApi internal constructor(private val api: ApiClient) {

    suspend fun probe(): ApiResponse<TeamOverview> =
        api.get("/v1/me/team", mapOf("probe" to "1"), authenticated = true) { TeamOverview.from(it) }

    suspend fun overview(period: String): ApiResponse<TeamOverview> =
        api.get("/v1/me/team", mapOf("period" to period), authenticated = true) { TeamOverview.from(it) }

    suspend fun members(roleId: Int, period: String, cursor: String = "", limit: Int = 30): ApiResponse<TeamMembersPage> =
        api.get(
            "/v1/me/team/roles/$roleId/members",
            buildMap {
                put("period", period)
                if (cursor.isNotEmpty()) put("cursor", cursor)
                if (limit > 0) put("limit", limit.toString())
            },
            authenticated = true,
        ) { TeamMembersPage.from(it) }

    suspend fun member(membershipId: Long, period: String): ApiResponse<TeamMemberDetail> =
        api.get(
            "/v1/me/team/members/$membershipId",
            mapOf("period" to period),
            authenticated = true,
        ) { TeamMemberDetail.from(it) }
}
