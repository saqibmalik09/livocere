package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Currency exchange with the system: convert my own beans / coins / diamonds
 * into another currency at the console's rate, minus the console's fee,
 * credited instantly. No second user involved — that is [TransferApi], a
 * separate feature with its own settings and history.
 */

/** One allowed pair with its pricing; `windowUsed` only when capped. */
@Immutable
data class ExchangePairData(
    val fromCurrency: String,
    val toCurrency: String,
    /** 10000 = 1:1, 20000 = ×2, 5000 = ÷2. */
    val rateBps: Long,
    /** 300 = 3% taken from the converted amount. */
    val feeBps: Long,
    val minAmount: Long,
    val maxAmount: Long,
    val windowDays: Int,
    val windowMax: Long,
    val windowUsed: Long,
    val policy: String,
) {
    /** What [amount] would convert to, before the fee. */
    fun converted(amount: Long): Long = amount * rateBps / 10_000L

    /** The fee kept by the platform on [amount]. */
    fun fee(amount: Long): Long {
        val c = converted(amount)
        val f = c * feeBps / 10_000L
        return if (f >= c) 0L else f
    }

    /** What actually lands after the fee. */
    fun received(amount: Long): Long = converted(amount) - fee(amount)

    companion object {
        fun from(json: JSONObject) = ExchangePairData(
            fromCurrency = json.str("from_currency"), toCurrency = json.str("to_currency"),
            rateBps = json.long("rate_bps"), feeBps = json.long("fee_bps"),
            minAmount = json.long("min_amount"), maxAmount = json.long("max_amount"),
            windowDays = json.int("window_days"), windowMax = json.long("window_max"),
            windowUsed = json.long("window_used"), policy = json.str("policy"),
        )
    }
}

/** My exchange numbers: amount exchanged today / week / month / ever. */
@Immutable
data class ExchangeTotalsData(
    val today: Long,
    val week: Long,
    val month: Long,
    val total: Long,
    val count: Long,
    val fees: Long,
) {
    companion object {
        val Zero = ExchangeTotalsData(0, 0, 0, 0, 0, 0)
        fun from(json: JSONObject?) = if (json == null) Zero else ExchangeTotalsData(
            today = json.long("today"), week = json.long("week"), month = json.long("month"),
            total = json.long("total"), count = json.long("count"), fees = json.long("fees"),
        )
    }
}

/** `GET /v1/exchange/me`: drawer gate, the pairs, my totals and balance. */
@Immutable
data class ExchangeMeData(
    val enabled: Boolean,
    val canUse: Boolean,
    val pairs: List<ExchangePairData>,
    val totals: ExchangeTotalsData,
    val coins: Long,
    val diamonds: Long,
    val beans: Long,
) {
    fun balanceOf(currency: String): Long = when (currency) {
        "diamonds" -> diamonds
        "beans" -> beans
        else -> coins
    }

    companion object {
        fun from(json: JSONObject): ExchangeMeData {
            val b = json.obj("balance")
            return ExchangeMeData(
                enabled = json.bool("enabled"), canUse = json.bool("can_use"),
                pairs = json.objects("rules").map(ExchangePairData::from),
                totals = ExchangeTotalsData.from(json.obj("totals")),
                coins = b?.long("coins") ?: 0L, diamonds = b?.long("diamonds") ?: 0L, beans = b?.long("beans") ?: 0L,
            )
        }
    }
}

/** One completed exchange; rate and fee are frozen as they were. */
@Immutable
data class ExchangeData(
    val id: Long,
    val fromCurrency: String,
    val toCurrency: String,
    val amount: Long,
    val converted: Long,
    val feeAmount: Long,
    val received: Long,
    val rateBps: Long,
    val feeBps: Long,
    val createdAtMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = ExchangeData(
            id = json.id("id"),
            fromCurrency = json.str("from_currency"), toCurrency = json.str("to_currency"),
            amount = json.long("amount"), converted = json.long("converted"),
            feeAmount = json.long("fee_amount"), received = json.long("received"),
            rateBps = json.long("rate_bps"), feeBps = json.long("fee_bps"),
            createdAtMs = json.long("created_at_ms"),
        )
    }
}

@Immutable
data class ExchangePageData(val items: List<ExchangeData>, val nextCursor: String) {
    companion object {
        fun from(json: JSONObject) = ExchangePageData(
            items = json.objects("items").map(ExchangeData::from),
            nextCursor = json.str("next_cursor"),
        )
    }
}

/** The result of a conversion: the record and my balance after it. */
@Immutable
data class ExchangeResultData(
    val exchange: ExchangeData,
    val coins: Long,
    val diamonds: Long,
    val beans: Long,
) {
    companion object {
        fun from(json: JSONObject): ExchangeResultData {
            val b = json.obj("balance")
            return ExchangeResultData(
                exchange = ExchangeData.from(json.obj("exchange") ?: JSONObject()),
                coins = b?.long("coins") ?: 0L, diamonds = b?.long("diamonds") ?: 0L, beans = b?.long("beans") ?: 0L,
            )
        }
    }
}

/** Typed exchange endpoints bound to the live session. */
class ExchangeApi internal constructor(private val api: ApiClient) {

    /** Drawer gate + the whole Exchange screen in one read. */
    suspend fun me(): ApiResponse<ExchangeMeData> =
        api.get("/v1/exchange/me", authenticated = true) { ExchangeMeData.from(it) }

    /** Converts instantly; [clientId] makes a retry land on the same record. */
    suspend fun convert(from: String, to: String, amount: Long, clientId: String): ApiResponse<ExchangeResultData> =
        api.post(
            "/v1/exchange/convert",
            jsonOf("from" to from, "to" to to, "amount" to amount, "client_id" to clientId),
            authenticated = true,
        ) { ExchangeResultData.from(it) }

    suspend fun history(beforeId: Long = 0L, limit: Int = 50): ApiResponse<ExchangePageData> {
        val q = HashMap<String, String>(2)
        if (beforeId > 0L) q["before"] = beforeId.toString()
        q["limit"] = limit.toString()
        return api.get("/v1/exchange/history", q, authenticated = true) { ExchangePageData.from(it) }
    }
}
