package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject
import java.util.TimeZone

/**
 * Paid chat & calls: what it costs me to message or call someone, what I
 * earn when they contact me, my own price card (when the console allows it),
 * and the earnings record with claims.
 *
 * Prices are whole units of the console's currencies (coins out of the
 * sender, coins or diamonds into the receiver). The server owns every price;
 * the app only displays and never computes a charge.
 */

/** One price: 0 = free. [source] says who set it: none | free_role | user | admin. */
@Immutable
data class PaidPrice(val amount: Long, val unit: String, val source: String, val label: String) {
    val free: Boolean get() = amount <= 0L

    companion object {
        val Free = PaidPrice(0L, "", "none", "")
        fun from(json: JSONObject?) = if (json == null) Free else PaidPrice(
            amount = json.long("amount"), unit = json.str("unit"), source = json.str("source", "none"), label = json.str("label"),
        )
    }
}

/** The per-channel price card shared by admin rules and a user's own rates. */
@Immutable
data class PaidRates(
    val messagePrice: Long,
    /** message | conversation */
    val messageUnit: String,
    val audioPrice: Long,
    /** call | minute */
    val audioUnit: String,
    val videoPrice: Long,
    val videoUnit: String,
) {
    val allFree: Boolean get() = messagePrice <= 0L && audioPrice <= 0L && videoPrice <= 0L

    fun toJson(): JSONObject = jsonOf(
        "message_price" to messagePrice, "message_unit" to messageUnit,
        "audio_price" to audioPrice, "audio_unit" to audioUnit,
        "video_price" to videoPrice, "video_unit" to videoUnit,
    )

    companion object {
        val Empty = PaidRates(0L, "message", 0L, "minute", 0L, "minute")
        fun from(json: JSONObject?) = if (json == null) Empty else PaidRates(
            messagePrice = json.long("message_price"), messageUnit = json.str("message_unit", "message"),
            audioPrice = json.long("audio_price"), audioUnit = json.str("audio_unit", "minute"),
            videoPrice = json.long("video_price"), videoUnit = json.str("video_unit", "minute"),
        )
    }
}

@Immutable
data class PaidRoleRef(val id: Int, val title: String)

/** One console rule as it applies to me: I pay under it, earn under it, or both. */
@Immutable
data class PaidRule(
    val id: Long,
    val label: String,
    /** pay | earn | both */
    val direction: String,
    val fromRoles: List<PaidRoleRef>,
    val toRoles: List<PaidRoleRef>,
    val rates: PaidRates,
) {
    companion object {
        private fun roles(json: JSONObject, key: String) =
            json.objects(key).map { PaidRoleRef(it.int("id"), it.str("title")) }

        fun from(json: JSONObject) = PaidRule(
            id = json.id("id"), label = json.str("label"), direction = json.str("direction", "both"),
            fromRoles = roles(json, "from_roles"), toRoles = roles(json, "to_roles"), rates = PaidRates.from(json),
        )
    }
}

/** My promotional allowance this period. */
@Immutable
data class PaidPromo(val messagesLeft: Int, val minutesLeft: Int, val period: String, val resetsAtMs: Long, val endsAt: String) {
    companion object {
        fun from(json: JSONObject?) = if (json == null) null else PaidPromo(
            messagesLeft = json.int("messages_left"), minutesLeft = json.int("minutes_left"),
            period = json.str("period", "day"), resetsAtMs = json.epoch("resets_at"), endsAt = json.str("ends_at"),
        )
    }
}

@Immutable
data class PaidSummary(
    val earnedToday: Long,
    val earnedWeek: Long,
    val earnedMonth: Long,
    val earnedAll: Long,
    val claimableSum: Long,
    val claimableCount: Long,
    val claimedTotal: Long,
    val paidTotal: Long,
    val expiredTotal: Long,
    val spentToday: Long,
    val spentAll: Long,
    val promoUnitsAll: Long,
) {
    companion object {
        val Zero = PaidSummary(0L, 0L, 0L, 0L, 0L, 0L, 0L, 0L, 0L, 0L, 0L, 0L)
        fun from(json: JSONObject?) = if (json == null) Zero else PaidSummary(
            earnedToday = json.long("earned_today"), earnedWeek = json.long("earned_week"),
            earnedMonth = json.long("earned_month"), earnedAll = json.long("earned_all"),
            claimableSum = json.long("claimable_sum"), claimableCount = json.long("claimable_count"),
            claimedTotal = json.long("claimed_total"), paidTotal = json.long("paid_total"),
            expiredTotal = json.long("expired_total"), spentToday = json.long("spent_today"),
            spentAll = json.long("spent_all"), promoUnitsAll = json.long("promo_units_all"),
        )
    }
}

/** GET /v1/me/paid-contact: the policy card plus my record. enabled=false hides the feature. */
@Immutable
data class PaidOverview(
    val enabled: Boolean,
    val debitCurrency: String,
    val creditCurrency: String,
    val feeText: String,
    val claimRequired: Boolean,
    val claimExpiryDays: Int,
    val showRateBanner: Boolean,
    val isFreeRole: Boolean,
    val canSetOwn: Boolean,
    val userRateMax: Long,
    val ownRates: PaidRates?,
    val rules: List<PaidRule>,
    val promo: PaidPromo?,
    val summary: PaidSummary,
) {
    companion object {
        fun from(json: JSONObject) = PaidOverview(
            enabled = json.bool("enabled"),
            debitCurrency = json.str("debit_currency", "coins"), creditCurrency = json.str("credit_currency", "diamonds"),
            feeText = json.str("fee_text"), claimRequired = json.bool("claim_required"),
            claimExpiryDays = json.int("claim_expiry_days"), showRateBanner = json.bool("show_rate_banner"),
            isFreeRole = json.bool("is_free_role"), canSetOwn = json.bool("can_set_own"),
            userRateMax = json.long("user_rate_max"),
            ownRates = json.obj("own_rates")?.let(PaidRates::from),
            rules = json.objects("rules").map(PaidRule::from),
            promo = PaidPromo.from(json.obj("promo")),
            summary = PaidSummary.from(json.obj("summary")),
        )
    }
}

/** One direction of a conversation's price card. */
@Immutable
data class PaidSide(val message: PaidPrice, val audio: PaidPrice, val video: PaidPrice, val currency: String, val unlocked: Boolean) {
    companion object {
        fun from(json: JSONObject?) = if (json == null) null else PaidSide(
            message = PaidPrice.from(json.obj("message")), audio = PaidPrice.from(json.obj("audio")),
            video = PaidPrice.from(json.obj("video")), currency = json.str("currency"), unlocked = json.bool("unlocked"),
        )
    }
}

/** The thread header's card: what I pay to reach them, what I earn when they reach me. */
@Immutable
data class PaidQuote(val pay: PaidSide?, val earn: PaidSide?, val promo: PaidPromo?, val freeReason: String) {
    companion object {
        fun from(json: JSONObject?) = if (json == null) null else PaidQuote(
            pay = PaidSide.from(json.obj("pay")), earn = PaidSide.from(json.obj("earn")),
            promo = PaidPromo.from(json.obj("promo")), freeReason = json.str("free_reason"),
        )
    }
}

/** One charged unit: a message, a chat unlock, a call or one call minute. */
@Immutable
data class PaidCharge(
    val id: Long,
    /** message | audio | video */
    val channel: String,
    val unit: String,
    val conversationId: Long,
    val callId: Long,
    val messageId: Long,
    val minute: Int,
    val payerId: Long,
    val earnerId: Long,
    val debitCurrency: String,
    val creditCurrency: String,
    val amount: Long,
    val fee: Long,
    val net: Long,
    val promo: Boolean,
    /** paid | claimable | claimed | expired */
    val status: String,
    val createdAtMs: Long,
    val expiresAtMs: Long,
    val claimedAtMs: Long,
    val balanceBefore: Long?,
    val balanceAfter: Long?,
    val peerUsername: String,
    val peerFullName: String,
    val peerAvatarUrl: String,
) {
    companion object {
        fun from(json: JSONObject) = PaidCharge(
            id = json.id("id"), channel = json.str("channel"), unit = json.str("unit"),
            conversationId = json.id("conversation_id"), callId = json.id("call_id"), messageId = json.id("message_id"),
            minute = json.int("minute"), payerId = json.id("payer_id"), earnerId = json.id("earner_id"),
            debitCurrency = json.str("debit_currency"), creditCurrency = json.str("credit_currency"),
            amount = json.long("amount"), fee = json.long("fee"), net = json.long("net"), promo = json.bool("promo"),
            status = json.str("status"), createdAtMs = json.epoch("created_at"), expiresAtMs = json.epoch("expires_at"),
            claimedAtMs = json.epoch("claimed_at"),
            balanceBefore = json.longOrNull("balance_before"), balanceAfter = json.longOrNull("balance_after"),
            peerUsername = json.str("peer_username"), peerFullName = json.str("peer_full_name"),
            peerAvatarUrl = json.str("peer_avatar_url"),
        )
    }
}

/** "Received from @peer on <day>": one chat's earnings for one calendar day. */
@Immutable
data class PaidPeerDay(
    val day: String,
    val conversationId: Long,
    val peerId: Long,
    val peerUsername: String,
    val peerFullName: String,
    val peerAvatarUrl: String,
    val count: Long,
    val net: Long,
    val claimable: Long,
    val claimed: Long,
    val paid: Long,
) {
    companion object {
        fun from(json: JSONObject) = PaidPeerDay(
            day = json.str("day"), conversationId = json.id("conversation_id"), peerId = json.id("peer_id"),
            peerUsername = json.str("peer_username"), peerFullName = json.str("peer_full_name"),
            peerAvatarUrl = json.str("peer_avatar_url"), count = json.long("count"), net = json.long("net"),
            claimable = json.long("claimable"), claimed = json.long("claimed"), paid = json.long("paid"),
        )
    }
}

/** The result of a claim: how much landed and the wallet before → after. */
@Immutable
data class PaidClaimResult(
    val amount: Long,
    val currency: String,
    val count: Int,
    /** More claimables remain (the batch was capped): claim again. */
    val more: Boolean,
    val balanceBefore: Long,
    val balanceAfter: Long,
    val duplicate: Boolean,
) {
    companion object {
        fun from(json: JSONObject) = PaidClaimResult(
            amount = json.long("amount"), currency = json.str("currency"), count = json.int("count"), more = json.bool("more"),
            balanceBefore = json.long("balance_before"), balanceAfter = json.long("balance_after"), duplicate = json.bool("duplicate"),
        )
    }
}

/** The `paid_charge` stream frame: something was charged on one of my chats or calls. */
@Immutable
data class PaidChargeEvent(
    val chargeId: Long,
    /** paid | earned — which side of it I am. */
    val direction: String,
    val channel: String,
    val unit: String,
    val conversationId: Long,
    val callId: Long,
    val messageId: Long,
    val minute: Int,
    val peerId: Long,
    /** What moved for my side, in [currency]. */
    val amount: Long,
    val currency: String,
    val promo: Boolean,
    val status: String,
    val atMs: Long,
) {
    val paid: Boolean get() = direction == "paid"

    companion object {
        fun from(json: JSONObject) = PaidChargeEvent(
            chargeId = json.id("charge_id"), direction = json.str("direction"), channel = json.str("channel"),
            unit = json.str("unit"), conversationId = json.id("conversation_id"), callId = json.id("call_id"),
            messageId = json.id("message_id"), minute = json.int("minute"), peerId = json.id("peer_id"),
            amount = json.long("amount"), currency = json.str("currency"), promo = json.bool("promo"),
            status = json.str("status"), atMs = json.epoch("at"),
        )
    }
}

/** What a call costs its payer, as the start / accept answer states it. */
@Immutable
data class CallBillData(val amount: Long, val unit: String, val currency: String, val payerId: Long) {
    companion object {
        fun from(json: JSONObject?) = if (json == null) null else CallBillData(
            amount = json.long("amount"), unit = json.str("unit", "minute"), currency = json.str("currency"), payerId = json.id("payer_id"),
        )
    }
}

class PaidContactApi internal constructor(private val api: ApiClient) {

    suspend fun me(): ApiResponse<PaidOverview> =
        api.get("/v1/me/paid-contact", authenticated = true) { PaidOverview.from(it) }

    /** Saves my price card; the server caps it by the console's maximum. */
    suspend fun setRates(rates: PaidRates): ApiResponse<PaidRates> =
        api.put("/v1/me/paid-contact/rates", rates.toJson(), authenticated = true) { PaidRates.from(it.obj("own_rates")) }

    /** Drops my card so the console's rules apply again. */
    suspend fun clearRates(): ApiResponse<Unit> =
        api.delete("/v1/me/paid-contact/rates", authenticated = true) { }

    /** My charges, newest first. [side] earned | paid | "" (both); [status] "" = any. */
    suspend fun history(
        side: String = "",
        status: String = "",
        range: String = "all",
        conversationId: Long = 0L,
        beforeId: Long = 0L,
        limit: Int = 50,
    ): ApiResponse<List<PaidCharge>> = api.get(
        "/v1/me/paid-contact/history",
        buildMap {
            put("range", range)
            put("limit", limit.toString())
            if (side.isNotEmpty()) put("side", side)
            if (status.isNotEmpty()) put("status", status)
            if (conversationId > 0L) put("conversation_id", conversationId.toString())
            if (beforeId > 0L) put("before", beforeId.toString())
        },
        authenticated = true,
    ) { it.objects("charges").map(PaidCharge::from) }

    /** My earnings grouped per chat per day, in the phone's time zone. */
    suspend fun byPeer(range: String = "today"): ApiResponse<List<PaidPeerDay>> = api.get(
        "/v1/me/paid-contact/by-peer",
        mapOf("range" to range, "tz" to TimeZone.getDefault().id),
        authenticated = true,
    ) { it.objects("groups").map(PaidPeerDay::from) }

    /** Credits every open claimable earning; [clientId] makes a retry land once. */
    suspend fun claim(clientId: String): ApiResponse<PaidClaimResult> =
        api.post("/v1/me/paid-contact/claim", jsonOf("client_id" to clientId), authenticated = true) { PaidClaimResult.from(it) }
}
