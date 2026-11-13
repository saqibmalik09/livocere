package app.xani.ui.brand

import app.xani.core.isolate.runFeature
import app.xani.core.media.ImageLoader
import app.xani.core.net.MediaConfig
import app.xani.core.net.Xani
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

/**
 * The splash promo cover.
 *
 * The admin dashboard (Settings → Banners, placement = splash) can set one
 * image that replaces the drawn mark + wordmark on the launch screen — a
 * white-label cover for the brand without an app release. Only the first
 * active banner (lowest sort_order) is used; the rest of a splash slot is
 * ignored, like a single hero.
 *
 * Fired once from [Xani.init] so the request runs in parallel with the
 * [MediaConfig] / brand round trip and the actual bitmap is prefetched into
 * [ImageLoader] by the time [app.xani.feature.auth.SplashScreen] composes.
 * Empty on first install or when the dashboard has not set one — the splash
 * falls back to the existing mark + wordmark layout.
 */
object SplashBannerStore {
    /**
     * The splash should draw its cover at the device's largest edge, so the
     * prefetch asks for an image comfortable up to that; the on-screen render
     * `ContentScale.Fit`s into the actual canvas.
     */
    private const val PREFETCH_EDGE = 1440

    private val _imageKey = MutableStateFlow("")
    /** Raw storage key of the splash cover; '' when unset. */
    val imageKey: StateFlow<String> = _imageKey.asStateFlow()

    private val _loaded = MutableStateFlow(false)
    /** True once the server has answered (success or empty), so the splash can stop waiting. */
    val loaded: StateFlow<Boolean> = _loaded.asStateFlow()

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** The current cover absolute URL, or '' when there is none / base not ready. */
    val currentUrl: String get() = resolve(_imageKey.value)

    /** Fires the one-shot fetch. Idempotent — safe to call every cold start. */
    fun prefetch() {
        if (_loaded.value) return
        scope.launch { fetchOnce() }
    }

    private suspend fun fetchOnce() {
        val r = runFeature(null) { Xani.banners.list("splash", limit = 1) }
        val first = r?.value?.firstOrNull { it.imageKey.isNotBlank() }
        val key = first?.imageKey.orEmpty()
        _imageKey.value = key
        _loaded.value = true
        // Warm the bitmap so the splash never flashes a blank frame between
        // the awaiter releasing and the first frame drawing the cover.
        val url = resolve(key)
        if (url.isNotEmpty()) ImageLoader.prefetch(url, PREFETCH_EDGE)
    }

    /**
     * Waits up to [timeoutMs] for the fetch to answer. Returns either way:
     * a splash that cannot reach the server still shows the drawn mark
     * rather than hanging on a blank screen.
     */
    suspend fun awaitFromServer(timeoutMs: Long) {
        if (_loaded.value) return
        withTimeoutOrNull(timeoutMs) { _loaded.first { it } }
    }

    private fun resolve(key: String): String =
        if (key.isEmpty()) "" else MediaConfig.url(key)
}
