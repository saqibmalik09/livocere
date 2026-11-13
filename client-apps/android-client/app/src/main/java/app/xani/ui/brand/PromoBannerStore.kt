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
 * The pre-sign-in promo.
 *
 * The admin dashboard (Settings → Banners, placement = `onboarding`) can
 * set one full-screen promo — an image or an MP4 clip — shown once right
 * after [app.xani.feature.auth.SplashScreen], to every session, signed in
 * or not, before continuing to Home or the Get Started / sign-in wall.
 * Unset = no extra screen; the splash goes straight to its usual
 * destination and the existing flow is byte-identical to before this
 * feature shipped.
 *
 * Single-row model: only the first active banner (lowest sort_order) is
 * used. Video wins when both image and video are set; image is the
 * fallback for anything that cannot play video (there is no such path
 * today, but the data model makes it easy to add one).
 *
 * Fired once from [Xani.init] so the request runs in parallel with the
 * splash cover + brand round trips. On warm starts [awaitFromServer]
 * returns immediately.
 */
object PromoBannerStore {
    /** Edge in px we warm an image to so the splash → promo transition has no decode blip. */
    private const val PREFETCH_EDGE = 1440

    private val _imageKey = MutableStateFlow("")
    val imageKey: StateFlow<String> = _imageKey.asStateFlow()

    private val _videoKey = MutableStateFlow("")
    val videoKey: StateFlow<String> = _videoKey.asStateFlow()

    private val _loaded = MutableStateFlow(false)
    /** True once the server has answered (success or empty). Lets callers stop waiting. */
    val loaded: StateFlow<Boolean> = _loaded.asStateFlow()

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** True when a cover (image or video) is known. Reads from the cached state only. */
    fun hasAny(): Boolean = _imageKey.value.isNotEmpty() || _videoKey.value.isNotEmpty()

    /** Absolute URL of the image cover, or '' when none or media base not ready. */
    fun imageUrl(): String = resolve(_imageKey.value)

    /** Absolute URL of the video cover, or '' when none or media base not ready. */
    fun videoUrl(): String = resolve(_videoKey.value)

    /** Fires the one-shot fetch. Idempotent — safe to call every cold start. */
    fun prefetch() {
        if (_loaded.value) return
        scope.launch { fetchOnce() }
    }

    private suspend fun fetchOnce() {
        val r = runFeature(null) { Xani.banners.list("onboarding", limit = 1) }
        val first = r?.value?.firstOrNull { it.imageKey.isNotBlank() || it.videoKey.isNotBlank() }
        _imageKey.value = first?.imageKey.orEmpty()
        _videoKey.value = first?.videoKey.orEmpty()
        _loaded.value = true
        // Warm the image bitmap when there is one; videos stream from the
        // CDN on open and need no prefetch of their own.
        val url = resolve(_imageKey.value)
        if (url.isNotEmpty()) ImageLoader.prefetch(url, PREFETCH_EDGE)
    }

    /**
     * Waits up to [timeoutMs] for the fetch to answer. Returns either way,
     * so a splash that cannot reach the server still advances to Get
     * Started rather than hanging on a blank screen.
     */
    suspend fun awaitFromServer(timeoutMs: Long) {
        if (_loaded.value) return
        withTimeoutOrNull(timeoutMs) { _loaded.first { it } }
    }

    private fun resolve(key: String): String =
        if (key.isEmpty()) "" else MediaConfig.url(key)
}
