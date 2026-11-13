package app.xani.feature.home

import app.xani.core.isolate.runFeature
import app.xani.core.media.ImageLoader
import app.xani.core.net.BannerData
import app.xani.core.net.MediaConfig
import app.xani.core.net.Xani
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Promo banners by placement.
 *
 * [items] is `live_browse`: the full-width carousel on Popular and on Party.
 * [partySide] is `party_side`: the half-width carousel on Party, left of the
 * Coming Soon / Ranking stack. The two caches are separate. An empty Party
 * slot does not fall back to live_browse.
 *
 * Each placement is its own request. Cache-then-network: the last good list
 * paints immediately; a refresh runs when older than a minute. Images are
 * warmed into [ImageLoader] (memory + disk) so the carousel never blocks the
 * UI thread on decode.
 */
internal object BannerStore {
    const val PLACEMENT_LIVE_BROWSE = "live_browse"

    /** Dashboard placement painted in the Party left slot. */
    const val PLACEMENT_PARTY_SIDE = "party_side"

    private const val FRESH_MS = 60_000L
    private const val RETRY_MS = 5_000L
    private const val EDGE = 960

    private class Slot {
        val items = MutableStateFlow<List<BannerData>>(emptyList())
        val lock = Mutex()

        @Volatile
        var loadedAt = 0L

        @Volatile
        var failedAt = 0L
    }

    private val liveBrowse = Slot()
    val items: StateFlow<List<BannerData>> = liveBrowse.items

    private val partySideSlot = Slot()
    val partySide: StateFlow<List<BannerData>> = partySideSlot.items

    /** Absolute media URL for a banner image key. */
    fun imageUrl(key: String): String =
        if (key.startsWith("http://") || key.startsWith("https://")) key else MediaConfig.url(key)

    /** Returns the cached live_browse list; refreshes when stale. Safe to call from composition. */
    suspend fun load(placement: String = PLACEMENT_LIVE_BROWSE): List<BannerData> =
        refresh(liveBrowse, placement)

    /** `party_side` cache only. Does not read or write [items]. */
    suspend fun loadPartySide(): List<BannerData> =
        refresh(partySideSlot, PLACEMENT_PARTY_SIDE)

    private suspend fun refresh(slot: Slot, placement: String): List<BannerData> {
        val now = System.currentTimeMillis()
        val cur = slot.items.value
        if (cur.isNotEmpty() && now - slot.loadedAt < FRESH_MS) return cur
        if (cur.isEmpty() && now - slot.failedAt < RETRY_MS) return cur
        return slot.lock.withLock {
            val again = slot.items.value
            if (again.isNotEmpty() && System.currentTimeMillis() - slot.loadedAt < FRESH_MS) return again
            val r = runFeature(null) { Xani.banners.list(placement) }
            val data = r?.value
            if (r?.ok == true && data != null) {
                slot.loadedAt = System.currentTimeMillis()
                slot.items.value = data
                warm(data)
                data
            } else {
                slot.failedAt = System.currentTimeMillis()
                again
            }
        }
    }

    private fun warm(list: List<BannerData>) {
        for (b in list) {
            val url = imageUrl(b.imageKey)
            if (url.isNotEmpty()) ImageLoader.prefetch(url, EDGE)
        }
    }
}
