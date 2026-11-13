package app.xani.feature.create

import app.xani.core.isolate.runFeature
import app.xani.core.net.MusicCatalogData
import app.xani.core.net.Xani
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * The shared background-music library a live host picks from. Loaded once,
 * refreshed in the background when older than a minute, served stale while a
 * refresh is in flight so the picker opens with the list on screen every time
 * after the first. A failed load keeps the last good list and backs off,
 * never an error wall — on a slow network the host still sees cached songs.
 */
internal object LiveMusicLibraryStore {
    private val _state = MutableStateFlow(MusicCatalogData.Empty)
    val state: StateFlow<MusicCatalogData> = _state
    private val lock = Mutex()

    @Volatile
    private var loadedAt = 0L

    @Volatile
    private var failedAt = 0L

    private const val FRESH_MS = 60_000L
    private const val RETRY_MS = 5_000L

    /** Returns the library now; refreshes it if stale. Safe to call on open. */
    suspend fun load(): MusicCatalogData {
        val now = System.currentTimeMillis()
        val cur = _state.value
        if (cur.tracks.isNotEmpty() && now - loadedAt < FRESH_MS) return cur
        if (cur.tracks.isEmpty() && now - failedAt < RETRY_MS) return cur
        return lock.withLock {
            val again = _state.value
            if (again.tracks.isNotEmpty() && System.currentTimeMillis() - loadedAt < FRESH_MS) return again
            val r = runFeature(null) { Xani.gifts.musicCatalog() }
            val data = r?.value
            if (r?.ok == true && data != null) {
                loadedAt = System.currentTimeMillis()
                _state.value = data
                data
            } else {
                failedAt = System.currentTimeMillis()
                again
            }
        }
    }
}
