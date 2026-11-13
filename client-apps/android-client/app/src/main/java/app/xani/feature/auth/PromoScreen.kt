package app.xani.feature.auth

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaPlayer
import android.os.Handler
import android.os.Looper
import android.view.SurfaceHolder
import android.view.SurfaceView
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import app.xani.core.isolate.runFeature
import app.xani.core.media.RemoteImage
import app.xani.ui.brand.PromoBannerStore
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.CircleIconButton
import app.xani.ui.components.CloseIcon
import app.xani.ui.components.DarkGlow
import app.xani.ui.theme.Dark
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

/** How long a still-image promo is shown before auto-advancing. */
private const val ImageDwellMs = 5_000L

/**
 * Cap on how long a video promo holds the screen after playback actually
 * starts: natural end or Skip wins first, but a broken file / codec stall /
 * never-firing onCompletion still advances within this budget. Counted from
 * [MediaPlayer.start], not from screen open — otherwise a slow CDN prepare
 * ate the whole window and the soundtrack never got a chance.
 */
private const val VideoMaxMs = 15_000L

/**
 * Post-splash promo: one full-bleed MP4 or image, shown once right after
 * the splash to every session — signed in or not — before continuing to
 * Home or the Get Started wall (see `exitPromo()` in [AuthFlow]).
 * Dashboard-driven (see [PromoBannerStore]); never shown when neither
 * media key is set. Always dismissable in the top-right.
 *
 * The [onDone] callback is fired exactly once per composition — whichever
 * of auto-advance, video completion, or Skip comes first wins; the rest
 * become no-ops.
 */
@Composable
fun PromoScreen(onDone: () -> Unit) {
    SystemBarIcons(lightBackground = false)

    val videoUrl = remember { PromoBannerStore.videoUrl() }
    val imageUrl = remember { PromoBannerStore.imageUrl() }

    // onDone exactly once: a tap during auto-advance would otherwise push
    // the user through two screens, and a completion mid-tap would double
    // the advance across composition.
    val fired = remember { OneShot() }
    val finish = { if (fired.arm()) onDone() }

    // Image dwell is the primary advance timer. Video caps itself inside
    // PromoPlayer once the clip is actually playing (see VideoMaxMs).
    if (videoUrl.isEmpty()) {
        LaunchedEffect(imageUrl) {
            delay(ImageDwellMs)
            finish()
        }
    }

    AuthScaffold(background = Dark.Background, glow = DarkGlow, scrollable = false) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            when {
                videoUrl.isNotEmpty() -> PromoVideo(url = videoUrl, onComplete = finish)
                imageUrl.isNotEmpty() -> RemoteImage(
                    url = imageUrl,
                    modifier = Modifier.fillMaxSize(),
                    contentScale = ContentScale.Fit,
                    maxEdge = 1440,
                )
                // No cover configured (should not happen — AuthFlow checks
                // PromoBannerStore.hasAny() before routing here — but if
                // the state cleared mid-flight, don't strand the user).
                else -> LaunchedEffect(Unit) { finish() }
            }

            Row(
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = rdp(12), end = rdp(12)),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                CircleIconButton(
                    diameter = rdp(38),
                    borderColor = Color.White.copy(alpha = 0.6f),
                    onClick = finish,
                    contentDescription = "Skip promo",
                    icon = { CloseIcon(size = rdp(18), tint = Color.White) },
                )
            }
        }
    }
}

/**
 * One-shot latch: the first call to [arm] returns true, every later one
 * returns false. Not a MutableState — this never needs to recompose.
 */
private class OneShot {
    private var armed = true
    fun arm(): Boolean {
        if (!armed) return false
        armed = false
        return true
    }
}

/**
 * Full-bleed MP4 playback with the platform [MediaPlayer] + [SurfaceView],
 * mirroring [app.xani.feature.call.HlsPlayerView] so no third-party player
 * is added. Plays once with the clip's own audio track (USAGE_MEDIA +
 * transient audio focus); onComplete fires on normal end, user Skip
 * (through the parent's finish), the post-start safety cap, or any error —
 * never on the video thread holding a lock.
 */
@Composable
private fun PromoVideo(url: String, onComplete: () -> Unit) {
    val app = LocalContext.current.applicationContext
    val player = remember(url) { PromoPlayer(url, app, onComplete) }
    DisposableEffect(player) { onDispose { player.release() } }
    AndroidView(
        factory = { ctx ->
            SurfaceView(ctx).also { sv ->
                sv.holder.addCallback(object : SurfaceHolder.Callback {
                    override fun surfaceCreated(holder: SurfaceHolder) = player.attach(holder)
                    override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) = Unit
                    override fun surfaceDestroyed(holder: SurfaceHolder) = player.detach()
                })
            }
        },
        modifier = Modifier.fillMaxSize(),
    )
}

/** Thin MediaPlayer wrapper: prepare once, play with clip audio, onComplete on end/error. */
private class PromoPlayer(
    private val url: String,
    private val app: Context,
    private val onComplete: () -> Unit,
) {
    private val mainHandler = Handler(Looper.getMainLooper())
    private var mp: MediaPlayer? = null
    private var holder: SurfaceHolder? = null
    private var released = false
    private var focusRequest: AudioFocusRequest? = null
    private var maxRunnable: Runnable? = null

    fun attach(h: SurfaceHolder) {
        holder = h
        start()
    }

    fun detach() {
        holder = null
        stop()
    }

    fun release() {
        released = true
        stop()
    }

    private fun start() {
        if (released || url.isBlank()) return
        val h = holder ?: return
        disposePlayer()
        val attrs = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_MEDIA)
            .setContentType(AudioAttributes.CONTENT_TYPE_MOVIE)
            .build()
        // Without focus, several OEMs keep USAGE_MEDIA silent even at full
        // volume — the unmute path alone was not enough for the soundtrack.
        requestFocus(attrs)
        mp = runFeature(null) {
            MediaPlayer().apply {
                setAudioAttributes(attrs)
                setDisplay(h)
                // Explicit 1f: never inherit a muted session; feed / HLS
                // autoplay mute lives on those surfaces only.
                setVolume(1f, 1f)
                setDataSource(url)
                setOnPreparedListener { player ->
                    if (released) return@setOnPreparedListener
                    runFeature(Unit) {
                        try {
                            player.setVolume(1f, 1f)
                            player.start()
                            armMaxCap()
                        } catch (_: IllegalStateException) {
                            onComplete()
                        }
                    }
                }
                setOnErrorListener { _, _, _ ->
                    // Broken clip: get the user to Get Started rather than
                    // hang on a black frame.
                    onComplete()
                    true
                }
                setOnCompletionListener { onComplete() }
                prepareAsync()
            }
        }
    }

    private fun armMaxCap() {
        cancelMaxCap()
        maxRunnable = Runnable {
            maxRunnable = null
            if (!released) onComplete()
        }.also { mainHandler.postDelayed(it, VideoMaxMs) }
    }

    private fun cancelMaxCap() {
        maxRunnable?.let { mainHandler.removeCallbacks(it) }
        maxRunnable = null
    }

    private fun requestFocus(attrs: AudioAttributes) {
        val am = app.getSystemService(AudioManager::class.java) ?: return
        abandonFocus()
        val req = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT)
            .setAudioAttributes(attrs)
            .setOnAudioFocusChangeListener { }
            .setAcceptsDelayedFocusGain(false)
            .build()
        focusRequest = req
        runFeature(Unit) { am.requestAudioFocus(req) }
    }

    private fun abandonFocus() {
        val am = app.getSystemService(AudioManager::class.java) ?: return
        val req = focusRequest ?: return
        focusRequest = null
        runFeature(Unit) { am.abandonAudioFocusRequest(req) }
    }

    private fun stop() {
        cancelMaxCap()
        disposePlayer()
        abandonFocus()
    }

    private fun disposePlayer() {
        mp?.let { p ->
            runFeature(Unit) {
                p.setOnPreparedListener(null)
                p.setOnErrorListener(null)
                p.setOnCompletionListener(null)
                try { if (p.isPlaying) p.stop() } catch (_: IllegalStateException) { }
                try { p.reset(); p.release() } catch (_: IllegalStateException) { }
            }
        }
        mp = null
    }
}
