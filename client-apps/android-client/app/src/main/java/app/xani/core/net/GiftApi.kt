package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONArray
import org.json.JSONObject

/**
 * Live gift wire types. The catalog is what the sheet lists; a [LiveGiftEvent]
 * is one gift landing in a room — the same frame the sender gets as a reply
 * and everyone else gets on the room stream, so nobody needs a second read.
 */

@Immutable
data class GiftData(
    val id: Long,
    val categoryId: Long,
    val title: String,
    val coinPrice: Long,
    val listingUrl: String,
    val animationUrl: String,
    val animationMime: String,
    val soundUrl: String,
    val soundMime: String,
    /** How long every viewer holds it on screen; 0 = animation's own length. */
    val durationMs: Int,
    /** Dashboard lucky flag: this gift can draw a random coin win. Quantity uses the same count as any other gift. */
    val lucky: Boolean,
) {
    val isSvga: Boolean get() = animationMime.contains("svga") || animationUrl.endsWith(".svga", ignoreCase = true)

    /** Lottie JSON: played by the Lottie runtime, not the SVGA player. */
    val isLottie: Boolean get() = !isSvga &&
        (animationMime == "application/json" || animationMime.contains("lottie") ||
            animationUrl.endsWith(".json", ignoreCase = true))
    val isStill: Boolean get() = animationUrl.isEmpty() || animationMime.startsWith("image/")

    /**
     * An animation uploaded as WebP / GIF / APNG: played by the platform image
     * decoder. A still uploaded the same way costs one extra probe and then
     * draws as the still it is.
     */
    val isAnimatedImage: Boolean get() = animationUrl.isNotEmpty() &&
        animationMime.startsWith("image/") && !animationMime.contains("svg+xml")

    companion object {
        val Empty = GiftData(0L, 0L, "", 0L, "", "", "", "", "", 0, false)
        fun from(json: JSONObject) = GiftData(
            id = json.id("id"),
            categoryId = json.id("category_id"),
            title = json.str("title"),
            coinPrice = json.long("coin_price"),
            listingUrl = json.str("listing_url"),
            animationUrl = json.str("animation_url"),
            animationMime = json.str("animation_mime"),
            soundUrl = json.str("sound_url"),
            soundMime = json.str("sound_mime"),
            durationMs = json.int("duration_ms"),
            lucky = json.bool("lucky"),
        )
    }
}

@Immutable
data class GiftCategoryData(val id: Long, val title: String, val lucky: Boolean, val gifts: List<GiftData>) {
    companion object {
        fun from(json: JSONObject) = GiftCategoryData(
            id = json.id("id"),
            title = json.str("title"),
            lucky = json.bool("lucky"),
            gifts = json.objects("gifts").map(GiftData::from),
        )
    }
}

@Immutable
data class GiftCatalogData(val categories: List<GiftCategoryData>, val rev: Long) {
    val all: List<GiftData> get() = categories.flatMap { it.gifts }

    companion object {
        val Empty = GiftCatalogData(emptyList(), 0L)
        fun from(json: JSONObject) = GiftCatalogData(
            categories = json.objects("categories").map(GiftCategoryData::from),
            rev = json.long("rev"),
        )
    }
}

/** One gift landing in a room. */
@Immutable
data class LiveGiftEvent(
    val id: Long,
    val roomId: Long,
    /** The sender's own idempotency key; empty on frames from other people. */
    val clientId: String,
    val gift: GiftData,
    val sender: LivePersonData,
    val receiver: LivePersonData,
    /**
     * Everyone a multi-select send landed on (more than one only). [receiver]
     * stays the first of them, so single-receiver code keeps working; the
     * room plays ONE animation for the whole bundle.
     */
    val receivers: List<LivePersonData> = emptyList(),
    val count: Int,
    val combo: Int,
    val totalCoins: Long,
    /** The room's running gift total after this one. */
    val roomCoins: Long,
    /** Diamonds credited to receivers in this room so far — the 💎 pill. */
    val roomDiamonds: Long = 0L,
    val atMs: Long,
    /** Receiver's diamonds today after this gift (engine frames); 0 on legacy / optimistic frames. */
    val receiverTodayDiamonds: Long = 0L,
    /** Coins this receiver has been given in this live so far (engine frames). */
    val receiverLiveCoins: Long = 0L,
    /** Coins the sender got back on this gift, when a rule pays cashback. */
    val cashbackCoins: Long = 0L,
    /**
     * Coins the random-reward draw paid the sender on this gift, so the whole
     * room can celebrate the win. 0 on every gift that did not win (nearly
     * all of them), on legacy frames, and on the optimistic local preview.
     */
    val randomWinCoins: Long = 0L,
    /**
     * Absolute URL of the admin-styled toast frame for this win. Empty on
     * every gift that did not win, on policies with no active banner, and on
     * optimistic / legacy frames — the plain strip is then used.
     */
    val randomWinBanner: String = "",
    /**
     * Absolute URL of the dashboard's normal-gift room strip: an SVGA the
     * device composites the two faces and the gift's picture into. Empty when
     * no frame is configured, when it is switched off, on a gift that won the
     * random draw (that is a lucky win and keeps its own strip), and on the
     * optimistic local preview — the plain gift banner is then used.
     */
    val giftSendBanner: String = "",
    /**
     * Sprite image keys inside [giftSendBanner] that the gift's listing
     * picture, the receiver's photo and the sender's photo replace. Empty
     * lets the app match the artwork's own naming.
     */
    val giftSendGiftKey: String = "",
    val giftSendReceiverKey: String = "",
    val giftSendSenderKey: String = "",
) {
    companion object {
        fun from(json: JSONObject) = LiveGiftEvent(
            id = json.id("id"),
            roomId = json.id("room_id"),
            clientId = json.str("client_id"),
            gift = json.obj("gift")?.let(GiftData::from) ?: GiftData.Empty,
            sender = LivePersonData.from(json.obj("sender") ?: JSONObject()),
            receiver = LivePersonData.from(json.obj("receiver") ?: JSONObject()),
            receivers = json.objects("receivers").map(LivePersonData::from),
            count = json.int("count", 1),
            combo = json.int("combo", 1),
            totalCoins = json.long("total_coins"),
            roomCoins = json.long("room_coins"),
            roomDiamonds = json.long("room_diamonds"),
            atMs = json.long("at_ms"),
            receiverTodayDiamonds = json.long("receiver_today_diamonds"),
            receiverLiveCoins = json.long("receiver_live_coins"),
            cashbackCoins = json.long("cashback_coins"),
            randomWinCoins = json.long("random_win_coins"),
            randomWinBanner = json.str("random_win_banner"),
            giftSendBanner = json.str("gift_send_banner"),
            giftSendGiftKey = json.str("gift_send_gift_key"),
            giftSendReceiverKey = json.str("gift_send_receiver_key"),
            giftSendSenderKey = json.str("gift_send_sender_key"),
        )
    }
}

/**
 * Someone walked into the room: the welcome strip slides in for everyone
 * (styled frame when the dashboard banner is active). Driven off the enter
 * chat line so there is no second fan-out.
 */
@Immutable
data class LiveWelcomeEvent(
    val roomId: Long,
    val user: LivePersonData,
    /** Absolute URL of the admin toast frame; empty = plain strip. */
    val bannerUrl: String = "",
    val atMs: Long,
    val receivedAtMs: Long = 0L,
) {
    companion object {
        fun fromEnter(line: LiveChatData) = LiveWelcomeEvent(
            roomId = line.roomId,
            user = line.user,
            bannerUrl = line.welcomeBanner,
            atMs = line.atMs,
            receivedAtMs = System.currentTimeMillis(),
        )
    }
}

/**
 * Someone with an active entrance effect walked into the room: everyone plays
 * their effect for a few seconds. Quiet joins never produce this frame.
 */
@Immutable
data class LiveEnterEvent(
    val roomId: Long,
    val user: LivePersonData,
    /** The entrance asset; key or absolute URL, resolved like avatars. */
    val entranceUrl: String,
    val entranceMime: String,
    /** How long the effect holds the screen; 0 = the app's default (5 s). */
    val durationMs: Int = 0,
    /** Optional sound (mp3/wav/aac/ogg) played to the room while it shows. */
    val soundUrl: String = "",
    val soundMime: String = "",
    val atMs: Long,
    /**
     * When THIS device parsed the frame (local clock). The overlay keeps a
     * short replay buffer so an entrance that lands mid-join still plays once
     * the screen is up — this stamp is what stops a stale replay from
     * resurrecting an old entrance minutes later.
     */
    val receivedAtMs: Long = 0L,
) {
    companion object {
        fun from(json: JSONObject) = LiveEnterEvent(
            roomId = json.id("room_id"),
            user = LivePersonData.from(json.obj("user") ?: JSONObject()),
            entranceUrl = json.str("entrance_url"),
            entranceMime = json.str("entrance_mime"),
            durationMs = json.int("duration_ms"),
            soundUrl = json.str("sound_url"),
            soundMime = json.str("sound_mime"),
            atMs = json.long("at_ms"),
            receivedAtMs = System.currentTimeMillis(),
        )
    }
}

/**
 * Absolute http(s) URL for a live-strip asset. Relative catalog keys are
 * prefixed with [MediaConfig.baseUrl]; already-absolute URLs pass through.
 * Empty in, empty out — the overlay then uses the plain chip.
 */
private fun liveMediaUrl(raw: String): String {
    val s = raw.trim()
    if (s.isEmpty()) return ""
    if (s.startsWith("http://") || s.startsWith("https://")) return s
    return MediaConfig.url(s.trimStart('/')).ifEmpty { s }
}

/**
 * A player's game win, announced to every open LIVE: a short strip with the
 * winner's name and amount. Shown to everyone in those rooms, including the
 * winner. When Settings → Branding has an active game-win banner, [bannerUrl]
 * carries that frame for the styled left-slide toast.
 */
@Immutable
data class LiveGameWinEvent(
    val roomId: Long,
    val user: LivePersonData,
    val amount: Long,
    val game: String,
    /** Absolute URL of the admin toast frame; empty = plain chip. */
    val bannerUrl: String = "",
    /**
     * When the frame is an SVGA, the sprite image keys the dashboard mapped to
     * the winner's photo and the game's picture. Empty = the overlay looks for
     * the artwork's own naming convention instead.
     */
    val avatarSlotKey: String = "",
    val gameSlotKey: String = "",
    /** Catalog listing / optional submitFlow toast image; empty = no icon. */
    val gameImageUrl: String = "",
    val showGameImage: Boolean = false,
    val showGameName: Boolean = true,
    val atMs: Long,
    /** When THIS device parsed the frame; a stale replay never resurfaces. */
    val receivedAtMs: Long = 0L,
) {
    companion object {
        fun from(json: JSONObject): LiveGameWinEvent {
            val img = liveMediaUrl(json.str("game_image"))
            return LiveGameWinEvent(
                roomId = json.id("room_id"),
                user = LivePersonData.from(json.obj("user") ?: JSONObject()),
                amount = json.long("amount"),
                game = json.str("game"),
                bannerUrl = liveMediaUrl(json.str("game_win_banner")),
                avatarSlotKey = json.str("game_win_avatar_key"),
                gameSlotKey = json.str("game_win_game_key"),
                gameImageUrl = img,
                showGameImage = json.bool("show_game_image", img.isNotEmpty()),
                showGameName = json.bool("show_game_name", true),
                atMs = json.long("at_ms"),
                receivedAtMs = System.currentTimeMillis(),
            )
        }
    }
}

@Immutable
data class SendGiftData(val gift: LiveGiftEvent, val balance: Balance, val replayed: Boolean)

/** One ledger row as the statement lists it. */
@Immutable
data class GiftRecordData(
    val id: Long,
    val roomId: Long,
    val sender: LivePersonData,
    val receiver: LivePersonData,
    val giftId: Long,
    val giftTitle: String,
    val listingUrl: String,
    val unitCoins: Long,
    val count: Int,
    val totalCoins: Long,
    val combo: Int,
    val atMs: Long,
) {
    companion object {
        fun from(json: JSONObject) = GiftRecordData(
            id = json.id("id"),
            roomId = json.id("room_id"),
            sender = LivePersonData.from(json.obj("sender") ?: JSONObject()),
            receiver = LivePersonData.from(json.obj("receiver") ?: JSONObject()),
            giftId = json.id("gift_id"),
            giftTitle = json.str("gift_title"),
            listingUrl = json.str("listing_url"),
            unitCoins = json.long("unit_coins"),
            count = json.int("count", 1),
            totalCoins = json.long("total_coins"),
            combo = json.int("combo", 1),
            atMs = json.long("at_ms"),
        )
    }
}

/** One chat sticker as the tray and a chat line render it. */
@Immutable
data class StickerData(
    val id: Long,
    val categoryId: Long,
    val title: String,
    val imageUrl: String,
    val imageMime: String,
) {
    companion object {
        fun from(json: JSONObject) = StickerData(
            id = json.id("id"),
            categoryId = json.id("category_id"),
            title = json.str("title"),
            imageUrl = json.str("image_url"),
            imageMime = json.str("image_mime"),
        )
    }
}

@Immutable
data class StickerCategoryData(val id: Long, val title: String, val stickers: List<StickerData>) {
    companion object {
        fun from(json: JSONObject) = StickerCategoryData(
            id = json.id("id"),
            title = json.str("title"),
            stickers = json.objects("stickers").map(StickerData::from),
        )
    }
}

@Immutable
data class StickerCatalogData(val categories: List<StickerCategoryData>, val rev: Long) {
    companion object {
        val Empty = StickerCatalogData(emptyList(), 0L)
        fun from(json: JSONObject) = StickerCatalogData(
            categories = json.objects("categories").map(StickerCategoryData::from),
            rev = json.long("rev"),
        )
    }
}

/**
 * The result of gifting a feed post: the sender's new [balance] (so the coin
 * pill can settle without waiting for the wallet stream) plus the gift title
 * and count for the confirmation line. No animation — a post gift is quiet.
 */
@Immutable
data class PostGiftResultData(
    val title: String,
    val count: Int,
    val applied: Boolean,
    val balance: Balance,
)

/** Typed gift endpoints. */
class GiftApi internal constructor(private val api: ApiClient) {

    suspend fun catalog(): ApiResponse<GiftCatalogData> =
        api.get("/v1/gifts/catalog", authenticated = true) { GiftCatalogData.from(it) }

    /**
     * Sends [count] of gift [giftId] to the author of feed post [postId].
     * [clientId] is the idempotency key: a retry lands the gift once and debits
     * once. 409 `insufficient_funds` when the sender cannot cover it. The server
     * credits the creator (or holds it for claim, per the dashboard) and updates
     * creator projections in the same transaction — this call just pays and acks.
     */
    suspend fun sendToPost(
        postId: Long,
        giftId: Long,
        clientId: String,
        count: Int = 1,
    ): ApiResponse<PostGiftResultData> =
        api.post(
            "/v1/posts/$postId/gift",
            jsonOf(
                "gift_id" to giftId.toString(),
                "count" to count,
                "client_id" to clientId,
            ),
            authenticated = true,
        ) { d ->
            val g = d.obj("gift") ?: JSONObject()
            PostGiftResultData(
                title = g.str("title"),
                count = g.int("count", 1),
                applied = g.bool("applied"),
                balance = Balance.from(d.obj("balance") ?: JSONObject()),
            )
        }

    /** The chat sticker tray: dashboard categories with their active stickers. */
    suspend fun stickerCatalog(): ApiResponse<StickerCatalogData> =
        api.get("/v1/stickers/catalog", authenticated = true) { StickerCatalogData.from(it) }

    /**
     * Sends [count] of gift [giftId] to [receiverId] (0 = host). [clientId] is the
     * idempotency key: a retry lands the same gift once and debits once.
     * 409 `insufficient_funds` when the sender cannot cover it.
     *
     * [receiverIds] (more than one) is the sheet's multi-select: every id gets
     * its own copy — its own ledger row, its own split — and the sender pays
     * price × count × size. The server answers with one frame for the bundle.
     */
    suspend fun send(
        roomId: Long,
        giftId: Long,
        receiverId: Long,
        clientId: String,
        count: Int = 1,
        combo: Int = 1,
        receiverIds: List<Long> = emptyList(),
    ): ApiResponse<SendGiftData> =
        api.post(
            "/v1/live/rooms/$roomId/gifts",
            jsonOf(
                "gift_id" to giftId.toString(),
                "receiver_id" to receiverId.toString(),
                "receiver_ids" to if (receiverIds.size > 1) JSONArray(receiverIds.map { it.toString() }) else null,
                "count" to count,
                "combo" to combo,
                "client_id" to clientId,
            ),
            authenticated = true,
        ) { d ->
            SendGiftData(
                gift = LiveGiftEvent.from(d.obj("gift") ?: JSONObject()),
                balance = Balance.from(d.obj("balance") ?: JSONObject()),
                replayed = d.bool("replayed"),
            )
        }

    /** The room's recent gifts, newest first. */
    suspend fun roomGifts(roomId: Long, limit: Int = 50, beforeId: Long = 0L): ApiResponse<List<GiftRecordData>> =
        api.get(
            "/v1/live/rooms/$roomId/gifts",
            buildMap {
                put("limit", limit.toString())
                if (beforeId > 0L) put("before_id", beforeId.toString())
            },
            authenticated = true,
        ) { d -> d.objects("items").map(GiftRecordData::from) }

    /** The signed-in account's statement: received (default) or sent. */
    suspend fun mine(received: Boolean = true, limit: Int = 50, beforeId: Long = 0L): ApiResponse<List<GiftRecordData>> =
        api.get(
            "/v1/me/gifts",
            buildMap {
                put("dir", if (received) "received" else "sent")
                put("limit", limit.toString())
                if (beforeId > 0L) put("before_id", beforeId.toString())
            },
            authenticated = true,
        ) { d -> d.objects("items").map(GiftRecordData::from) }

    /**
     * The room's own stream: gift frames (and the end notice) for everyone
     * inside. Reconnects until the calling coroutine is cancelled.
     */
    internal suspend fun stream(roomId: Long, onEvent: (name: String, data: JSONObject) -> Unit) {
        api.stream("/v1/live/rooms/$roomId/stream", onEvent)
    }
}
