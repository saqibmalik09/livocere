package app.xani.feature.create

import android.content.Context
import android.content.SharedPreferences

/**
 * Last listing title + banner the host committed on Go Live.
 *
 * The setup form is remounted whenever Create leaves the Live lane, so
 * [rememberSaveable] alone forgets the fields. Prefs keep the last successful
 * go-live values and pre-fill the next open. Scoped by account so a second
 * login on the same phone does not inherit someone else's title or cover.
 *
 * Cover art itself still lives in object storage under the host's
 * `lc/<userId>/…` key (one card per host); this only remembers which key and
 * tint index the form should open on.
 */
internal object LiveListingPrefs {
    private const val PREFS = "xani.live_listing"
    private const val KEY_TITLE = "title"
    private const val KEY_BANNER = "banner"
    private const val KEY_COVER = "cover"

    data class Snapshot(
        val title: String = "",
        /** Tint index, [BannerCover] (−2) for a photo, or −1 when never set. */
        val banner: Int = -1,
        val coverKey: String = "",
    )

    private var prefs: SharedPreferences? = null

    fun install(context: Context) {
        if (prefs != null) return
        prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
    }

    fun load(userId: Long): Snapshot {
        if (userId == 0L) return Snapshot()
        val p = prefs ?: return Snapshot()
        return Snapshot(
            title = p.getString(key(userId, KEY_TITLE), "").orEmpty(),
            banner = p.getInt(key(userId, KEY_BANNER), -1),
            coverKey = p.getString(key(userId, KEY_COVER), "").orEmpty(),
        )
    }

    /**
     * Overwrites this account's last listing. [coverKey] empty in tint mode
     * keeps the previous photo key so the photo chip can still show it.
     */
    fun save(userId: Long, title: String, banner: Int, coverKey: String) {
        if (userId == 0L) return
        val p = prefs ?: return
        val prev = load(userId)
        val nextCover = when {
            coverKey.isNotEmpty() -> coverKey
            banner == BannerCoverMarker -> ""
            else -> prev.coverKey
        }
        p.edit()
            .putString(key(userId, KEY_TITLE), title.take(80))
            .putInt(key(userId, KEY_BANNER), banner)
            .putString(key(userId, KEY_COVER), nextCover)
            .apply()
    }

    private fun key(userId: Long, field: String) = "$userId.$field"
}

/** Same sentinel [CreateLiveSetup] uses for "my picture" rather than a tint. */
internal const val BannerCoverMarker = -2
