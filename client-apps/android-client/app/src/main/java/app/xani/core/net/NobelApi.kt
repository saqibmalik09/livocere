package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/** One store item placed in a Nobel slot. An empty slot is simply absent. */
@Immutable
data class NobelItemData(
    val slot: String,
    val itemId: Long,
    val kind: String,
    val title: String,
    val previewKey: String,
    val previewMime: String,
    val assetKey: String,
    val assetMime: String,
) {
    companion object {
        fun from(json: JSONObject) = NobelItemData(
            slot = json.str("slot"),
            itemId = json.id("item_id"),
            kind = json.str("kind"),
            title = json.str("title"),
            previewKey = json.str("preview_key"),
            previewMime = json.str("preview_mime"),
            assetKey = json.str("asset_key"),
            assetMime = json.str("asset_mime"),
        )
    }
}

/** One tier. [owned] is an unexpired grant for this account. */
@Immutable
data class NobelPackageData(
    val id: Long,
    val code: String,
    val title: String,
    val coinPrice: Long,
    val durationDays: Int,
    val previewKey: String,
    val previewMime: String,
    val assetKey: String,
    val assetMime: String,
    val owned: Boolean,
    val expiresAtMs: Long,
    val items: List<NobelItemData>,
) {
    fun item(slot: String): NobelItemData? = items.firstOrNull { it.slot == slot }

    companion object {
        fun from(json: JSONObject) = NobelPackageData(
            id = json.id("id"),
            code = json.str("code"),
            title = json.str("title"),
            coinPrice = json.long("coin_price"),
            durationDays = json.int("duration_days"),
            previewKey = json.str("preview_key"),
            previewMime = json.str("preview_mime"),
            assetKey = json.str("asset_key"),
            assetMime = json.str("asset_mime"),
            owned = json.bool("owned"),
            expiresAtMs = json.long("expires_at_ms"),
            items = json.objects("items").map(NobelItemData::from),
        )
    }
}

@Immutable
data class NobelCatalogData(val packages: List<NobelPackageData>) {
    companion object {
        fun from(json: JSONObject) = NobelCatalogData(
            packages = json.objects("packages").map(NobelPackageData::from),
        )
    }
}

@Immutable
data class NobelPurchaseData(
    val applied: Boolean,
    val packageId: Long,
    val code: String,
    val expiresAtMs: Long,
    val balance: Balance,
)

/** Nobel tiers: browse the active packages and buy one. Price is server-side. */
class NobelApi internal constructor(private val api: ApiClient) {

    suspend fun catalog(): ApiResponse<NobelCatalogData> =
        api.get("/v1/nobel", authenticated = true, map = NobelCatalogData::from)

    /**
     * Buys [packageId] for the signed-in account. [clientId] is the idempotency
     * key: a retried tap buys once. 409 `insufficient_funds` when coins don't
     * cover the package price.
     */
    suspend fun purchase(packageId: Long, clientId: String): ApiResponse<NobelPurchaseData> =
        api.post(
            "/v1/nobel/purchase",
            jsonOf(
                "package_id" to packageId.toString(),
                "client_id" to clientId,
            ),
            authenticated = true,
        ) { d ->
            NobelPurchaseData(
                applied = d.bool("applied", true),
                packageId = d.id("package_id"),
                code = d.str("code"),
                expiresAtMs = d.long("expires_at_ms"),
                balance = Balance.from(d.obj("balance") ?: JSONObject()),
            )
        }
}
