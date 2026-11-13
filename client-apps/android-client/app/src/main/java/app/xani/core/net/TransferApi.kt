package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * User → user transfers. Which role can send which currency to whom, at what
 * fee and inside which limits is the console's per-role rule set; this client
 * only reads its own rule and drives sends against it. Entirely separate from
 * the Exchange feature (user ↔ system conversion, [ExchangeApi]).
 */

/** My transfer numbers: sent and received today / week / month / ever. */
@Immutable
data class TransferTotalsData(
    val sentToday: Long,
    val sentWeek: Long,
    val sentMonth: Long,
    val sentTotal: Long,
    val sendCount: Long,
    val receivedToday: Long,
    val receivedWeek: Long,
    val receivedMonth: Long,
    val receivedTotal: Long,
    val receiveCount: Long,
) {
    companion object {
        val Zero = TransferTotalsData(0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
        fun from(json: JSONObject?) = if (json == null) Zero else TransferTotalsData(
            sentToday = json.long("sent_today"), sentWeek = json.long("sent_week"),
            sentMonth = json.long("sent_month"), sentTotal = json.long("sent_total"),
            sendCount = json.long("send_count"),
            receivedToday = json.long("received_today"), receivedWeek = json.long("received_week"),
            receivedMonth = json.long("received_month"), receivedTotal = json.long("received_total"),
            receiveCount = json.long("receive_count"),
        )
    }
}

/** `GET /v1/transfer/me`: drawer gate plus my rule, limits, usage, totals. */
@Immutable
data class TransferMeData(
    val enabled: Boolean,
    val canSend: Boolean,
    val debitCurrency: String,
    val creditCurrency: String,
    val feeBps: Long,
    val minAmount: Long,
    val maxAmount: Long,
    val windowDays: Int,
    val windowMax: Long,
    val windowUsed: Long,
    /** My own receive cap, 0 when the console set none. */
    val recvWindowMax: Long,
    val recvWindowDays: Int,
    val recvWindowUsed: Long,
    val policy: String,
    val totals: TransferTotalsData,
    val coins: Long,
    val diamonds: Long,
    val beans: Long,
) {
    /** My balance in the currency my rule debits. */
    val sendable: Long
        get() = when (debitCurrency) {
            "diamonds" -> diamonds
            "beans" -> beans
            else -> coins
        }

    companion object {
        fun from(json: JSONObject): TransferMeData {
            val b = json.obj("balance")
            return TransferMeData(
                enabled = json.bool("enabled"), canSend = json.bool("can_send"),
                debitCurrency = json.str("debit_currency").ifEmpty { "coins" },
                creditCurrency = json.str("credit_currency").ifEmpty { "coins" },
                feeBps = json.long("fee_bps"),
                minAmount = json.long("min_amount"), maxAmount = json.long("max_amount"),
                windowDays = json.int("window_days"), windowMax = json.long("window_max"),
                windowUsed = json.long("window_used"),
                recvWindowMax = json.long("recv_window_max"), recvWindowDays = json.int("recv_window_days"),
                recvWindowUsed = json.long("recv_window_used"),
                policy = json.str("policy"), totals = TransferTotalsData.from(json.obj("totals")),
                coins = b?.long("coins") ?: 0L, diamonds = b?.long("diamonds") ?: 0L, beans = b?.long("beans") ?: 0L,
            )
        }
    }
}

/** Receiver preview: the right person, their currency, and their limit. */
@Immutable
data class TransferLookupData(
    val userId: Long,
    val username: String,
    val fullName: String,
    val avatarUrl: String,
    val creditCurrency: String,
    val canReceive: Boolean,
    /** Receiver's rolling receive cap; 0 = none set. */
    val recvLimit: Long,
    val recvWindowDays: Int,
    val recvRemaining: Long,
) {
    companion object {
        fun from(json: JSONObject) = TransferLookupData(
            userId = json.id("user_id"), username = json.str("username"),
            fullName = json.str("full_name"), avatarUrl = json.str("avatar_url"),
            creditCurrency = json.str("credit_currency"), canReceive = json.bool("can_receive"),
            recvLimit = json.long("recv_limit"), recvWindowDays = json.int("recv_window_days"),
            recvRemaining = json.long("recv_remaining"),
        )
    }
}

/** One transfer, both parties joined. */
@Immutable
data class TransferData(
    val id: Long,
    val senderId: Long,
    val receiverId: Long,
    val amount: Long,
    val received: Long,
    val debitCurrency: String,
    val creditCurrency: String,
    val feeAmount: Long,
    val note: String,
    /** pending | completed | disputed | failed */
    val status: String,
    val statusNote: String,
    val createdAtMs: Long,
    val senderUsername: String,
    val senderName: String,
    val senderAvatar: String,
    val receiverUsername: String,
    val receiverName: String,
    val receiverAvatar: String,
) {
    companion object {
        fun from(json: JSONObject) = TransferData(
            id = json.id("id"), senderId = json.id("sender_id"), receiverId = json.id("receiver_id"),
            amount = json.long("amount"), received = json.long("received"),
            debitCurrency = json.str("debit_currency"), creditCurrency = json.str("credit_currency"),
            feeAmount = json.long("fee_amount"), note = json.str("note"),
            status = json.str("status"), statusNote = json.str("status_note"),
            createdAtMs = json.long("created_at_ms"),
            senderUsername = json.str("sender_username"), senderName = json.str("sender_name"),
            senderAvatar = json.str("sender_avatar"),
            receiverUsername = json.str("receiver_username"), receiverName = json.str("receiver_name"),
            receiverAvatar = json.str("receiver_avatar"),
        )
    }
}

@Immutable
data class TransferPageData(val items: List<TransferData>, val nextCursor: String) {
    companion object {
        fun from(json: JSONObject) = TransferPageData(
            items = json.objects("items").map(TransferData::from),
            nextCursor = json.str("next_cursor"),
        )
    }
}

/** The result of a send: the transfer and my balance after it. */
@Immutable
data class TransferSendResultData(
    val transfer: TransferData,
    val coins: Long,
    val diamonds: Long,
    val beans: Long,
) {
    companion object {
        fun from(json: JSONObject): TransferSendResultData {
            val b = json.obj("balance")
            return TransferSendResultData(
                transfer = TransferData.from(json.obj("transfer") ?: JSONObject()),
                coins = b?.long("coins") ?: 0L, diamonds = b?.long("diamonds") ?: 0L, beans = b?.long("beans") ?: 0L,
            )
        }
    }
}

/** One dispute over a transfer; access is enforced server-side. */
@Immutable
data class TransferDisputeData(
    val id: Long,
    val transferId: Long,
    val openerId: Long,
    val againstId: Long,
    val reason: String,
    /** open | resolved | dismissed */
    val status: String,
    val resolution: String,
    val createdAtMs: Long,
    val openerUsername: String,
    val openerName: String,
    val againstUsername: String,
    val againstName: String,
) {
    companion object {
        fun from(json: JSONObject) = TransferDisputeData(
            id = json.id("id"), transferId = json.id("transfer_id"),
            openerId = json.id("opener_id"), againstId = json.id("against_id"),
            reason = json.str("reason"), status = json.str("status"), resolution = json.str("resolution"),
            createdAtMs = json.long("created_at_ms"),
            openerUsername = json.str("opener_username"), openerName = json.str("opener_name"),
            againstUsername = json.str("against_username"), againstName = json.str("against_name"),
        )
    }
}

@Immutable
data class TransferDisputePageData(val items: List<TransferDisputeData>, val nextCursor: String) {
    companion object {
        fun from(json: JSONObject) = TransferDisputePageData(
            items = json.objects("items").map(TransferDisputeData::from),
            nextCursor = json.str("next_cursor"),
        )
    }
}

/** One line of a dispute thread; [system] lines come from the console. */
@Immutable
data class TransferDisputeMessageData(
    val id: Long,
    val senderId: Long,
    val sender: String,
    val system: Boolean,
    val body: String,
    val createdAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = TransferDisputeMessageData(
            id = json.id("id"), senderId = json.id("sender_id"), sender = json.str("sender"),
            system = json.bool("system"), body = json.str("body"), createdAtMs = json.long("created_at_ms"),
        )
    }
}

/** Dispute detail: the header, the thread, and the disputed transfer. */
@Immutable
data class TransferDisputeDetailData(
    val dispute: TransferDisputeData,
    val messages: List<TransferDisputeMessageData>,
    val transfer: TransferData?,
) {
    companion object {
        fun from(json: JSONObject) = TransferDisputeDetailData(
            dispute = TransferDisputeData.from(json.obj("dispute") ?: JSONObject()),
            messages = json.objects("messages").map(TransferDisputeMessageData::from),
            transfer = json.obj("transfer")?.let(TransferData::from),
        )
    }
}

/** Typed transfer endpoints bound to the live session. */
class TransferApi internal constructor(private val api: ApiClient) {

    private fun page(beforeId: Long, limit: Int): Map<String, String> {
        val q = HashMap<String, String>(2)
        if (beforeId > 0L) q["before"] = beforeId.toString()
        q["limit"] = limit.toString()
        return q
    }

    /** Drawer gate + the whole Send tab in one read. */
    suspend fun me(): ApiResponse<TransferMeData> =
        api.get("/v1/transfer/me", authenticated = true) { TransferMeData.from(it) }

    /** Resolves a receiver by numeric id or exact username. */
    suspend fun lookup(q: String): ApiResponse<TransferLookupData> =
        api.get("/v1/transfer/lookup", mapOf("q" to q), authenticated = true) { TransferLookupData.from(it) }

    /** Sends to one user; [clientId] makes a retry land on the same transfer. */
    suspend fun send(to: String, amount: Long, note: String, clientId: String): ApiResponse<TransferSendResultData> =
        api.post(
            "/v1/transfer/send",
            jsonOf("to" to to, "amount" to amount, "note" to note, "client_id" to clientId),
            authenticated = true,
        ) { TransferSendResultData.from(it) }

    /** My history; [direction] "" = both sides, else "sent" / "received". */
    suspend fun history(direction: String = "", beforeId: Long = 0L, limit: Int = 50): ApiResponse<TransferPageData> {
        val q = HashMap(page(beforeId, limit))
        if (direction.isNotEmpty()) q["direction"] = direction
        return api.get("/v1/transfer/history", q, authenticated = true) { TransferPageData.from(it) }
    }

    /** Flags one of my transfers ("wrong deduction", "wrong receiver", …). */
    suspend fun openDispute(transferId: Long, reason: String): ApiResponse<TransferDisputeData> =
        api.post(
            "/v1/transfer-disputes",
            jsonOf("transfer_id" to transferId.toString(), "reason" to reason),
            authenticated = true,
        ) { TransferDisputeData.from(it) }

    /** Every dispute I am part of — as the opener or the other party. */
    suspend fun myDisputes(beforeId: Long = 0L, limit: Int = 50): ApiResponse<TransferDisputePageData> =
        api.get("/v1/transfer-disputes", page(beforeId, limit), authenticated = true) { TransferDisputePageData.from(it) }

    suspend fun dispute(id: Long): ApiResponse<TransferDisputeDetailData> =
        api.get("/v1/transfer-disputes/$id", authenticated = true) { TransferDisputeDetailData.from(it) }

    suspend fun reply(disputeId: Long, body: String): ApiResponse<TransferDisputeMessageData> =
        api.post("/v1/transfer-disputes/$disputeId/messages", jsonOf("body" to body), authenticated = true) {
            TransferDisputeMessageData.from(it)
        }
}
