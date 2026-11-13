package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject
import java.util.UUID

/** The other account a buyer looked up by id. No email or phone. */
@Immutable
data class CpUserData(
    val id: Long,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
) {
    val name: String get() = fullName.ifBlank { username }

    companion object {
        fun from(json: JSONObject) = CpUserData(
            id = json.id("id"),
            username = json.str("username"),
            fullName = json.str("full_name"),
            avatarUrl = json.str("avatar_url"),
        )
    }
}

/**
 * One explicit CP. [status] is pending, active, expired, declined, or cancelled.
 * [role] is buyer or invitee, relative to the caller.
 */
@Immutable
data class CpPairData(
    val id: Long,
    val status: String,
    val role: String,
    val buyerId: Long,
    val inviteeId: Long,
    val partnerUserId: Long,
    val partnerUsername: String,
    val partnerFullName: String,
    val partnerAvatarUrl: String,
    val startedAtMs: Long,
    val expiresAtMs: Long,
) {
    val partnerName: String get() = partnerFullName.ifBlank { partnerUsername }

    companion object {
        fun from(json: JSONObject) = CpPairData(
            id = json.id("id"),
            status = json.str("status"),
            role = json.str("role"),
            buyerId = json.id("buyer_id"),
            inviteeId = json.id("invitee_id"),
            partnerUserId = json.id("partner_user_id"),
            partnerUsername = json.str("partner_username"),
            partnerFullName = json.str("partner_full_name"),
            partnerAvatarUrl = json.str("partner_avatar_url"),
            startedAtMs = json.long("started_at_ms"),
            expiresAtMs = json.long("expires_at_ms"),
        )
    }
}

/** Couple pairing. The invite is delivered on the existing system inbox. */
class CpApi internal constructor(private val api: ApiClient) {

    suspend fun me(): ApiResponse<CpPairData?> =
        api.get("/v1/cp/me", emptyMap(), authenticated = true) { data ->
            data.obj("pair")?.let { CpPairData.from(it) }
        }

    suspend fun lookup(id: Long): ApiResponse<CpUserData> =
        api.get("/v1/cp/lookup", mapOf("id" to id.toString()), authenticated = true) { data ->
            CpUserData.from(data.obj("user") ?: JSONObject())
        }

    suspend fun invite(userId: Long, clientId: String = UUID.randomUUID().toString()): ApiResponse<CpPairData> =
        api.post(
            "/v1/cp/invite",
            jsonOf("user_id" to userId.toString(), "client_id" to clientId),
            authenticated = true,
        ) { data -> CpPairData.from(data.obj("pair") ?: JSONObject()) }

    suspend fun accept(pairId: Long): ApiResponse<CpPairData> = act("/v1/cp/accept", pairId)

    suspend fun decline(pairId: Long): ApiResponse<CpPairData> = act("/v1/cp/decline", pairId)

    suspend fun cancel(pairId: Long): ApiResponse<CpPairData> = act("/v1/cp/cancel", pairId)

    private suspend fun act(path: String, pairId: Long): ApiResponse<CpPairData> =
        api.post(path, jsonOf("pair_id" to pairId.toString()), authenticated = true) { data ->
            CpPairData.from(data.obj("pair") ?: JSONObject())
        }
}
