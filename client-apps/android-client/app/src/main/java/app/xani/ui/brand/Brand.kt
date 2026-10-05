package app.xani.ui.brand

import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import app.xani.BuildConfig
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Everything the UI knows about the brand. No screen holds a literal product name.
 * The dashboard (Settings → Branding) is the source of truth: [BrandStore] carries
 * its name, tagline and logo from `/v1/config`; the build's values are only the
 * first-launch fallback before the server has answered once.
 */
@Immutable
data class Brand(
    val name: String,
    val wordmark: String,
    val tagline: String,
    /** Absolute URL of the dashboard logo; empty = draw the built-in mark. */
    val logoUrl: String = "",
) {
    companion object {
        fun fromBuildConfig(): Brand {
            val name = BuildConfig.APP_NAME.ifBlank { "App" }
            return Brand(
                name = name,
                wordmark = BuildConfig.APP_WORDMARK.ifBlank { name.lowercase() },
                tagline = BuildConfig.APP_TAGLINE,
            )
        }
    }
}

/**
 * The live brand. Seeded from the build, then from the cached config on attach,
 * then from every config refresh — so a dashboard rename or new logo reaches
 * the splash, sign-in screens and notifications without a release.
 */
object BrandStore {
    private val build = Brand.fromBuildConfig()
    private val _brand = MutableStateFlow(build)
    val brand: StateFlow<Brand> = _brand.asStateFlow()

    private val _fromServer = MutableStateFlow(false)

    /**
     * False until the dashboard brand has been read at least once — on a fresh
     * install that is a network round trip, and the splash must not flash the
     * build's own name and tagline in the meantime.
     */
    val fromServer: StateFlow<Boolean> = _fromServer.asStateFlow()

    /** The current brand, for code outside composition (notifications, services). */
    val current: Brand get() = _brand.value

    fun learn(name: String, tagline: String, logoUrl: String) {
        val n = name.trim()
        val next = Brand(
            name = n.ifBlank { build.name },
            // A dashboard rename renames the wordmark too, spelled exactly as it
            // was typed: a white-label owner's capitals are part of the brand.
            // An unchanged name keeps the build's styled wordmark.
            wordmark = if (n.isBlank() || n == build.name) build.wordmark else n,
            tagline = tagline.trim(),
            logoUrl = logoUrl,
        )
        if (next != _brand.value) _brand.value = next
        _fromServer.value = true
    }

    /**
     * Waits for the dashboard brand, up to [timeoutMs]. Returns either way: a
     * splash that cannot reach the server still has to open the app, with the
     * build's brand, rather than hang on a blank screen.
     */
    suspend fun awaitFromServer(timeoutMs: Long) {
        if (_fromServer.value) return
        withTimeoutOrNull(timeoutMs) { _fromServer.first { it } }
    }
}

val LocalBrand = staticCompositionLocalOf { Brand("App", "app", "") }

object LaunchTiming {
    /** Branding time is dead time; the build can shorten it to zero. */
    val splashMinMillis: Long get() = BuildConfig.SPLASH_MIN_MS
}
