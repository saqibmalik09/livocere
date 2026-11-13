package app.xani.feature.call

import android.media.AudioAttributes
import android.media.MediaPlayer
import android.os.Handler
import android.os.Looper
import android.view.SurfaceHolder
import android.view.SurfaceView
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView
import app.xani.core.debug.AgentDebugLog
import app.xani.core.isolate.runFeature

/**
 * Plays the CDN live playlist with the platform decoder: hardware-decoded,
 * no third-party player, no CPU frame copies. Prepares off the main thread
 * (`prepareAsync`) and recovers from a stall by re-preparing the same URL,
 * which is what a live playlist wants — there is no position to resume.
 */
@Composable
fun HlsPlayerView(url: String, modifier: Modifier = Modifier, muted: Boolean = false, onState: (playing: Boolean) -> Unit = {}) {
    val player = remember(url) { HlsPlayer(url, onState) }
    // Applied on every pass, not just creation: the PK arena mutes this
    // fallback the moment the live SFU audio of the same person takes over.
    SideEffect { player.setMuted(muted) }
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
        modifier = modifier,
    )
}

private class HlsPlayer(private val url: String, private val onState: (Boolean) -> Unit) {
    private val mainHandler = Handler(Looper.getMainLooper())
    private var mp: MediaPlayer? = null
    private var holder: SurfaceHolder? = null
    private var released = false
    private var retries = 0
    private var muted = false
    /** Bumps on every stop/start so stale prepare/error callbacks cannot touch a new player. */
    private var playGen = 0
    private var retryRunnable: Runnable? = null

    fun setMuted(m: Boolean) {
        if (muted == m) return
        muted = m
        mp?.let { p -> runFeature(Unit) { p.setVolume(if (m) 0f else 1f, if (m) 0f else 1f) } }
    }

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

    private fun cancelRetry() {
        retryRunnable?.let { mainHandler.removeCallbacks(it) }
        retryRunnable = null
    }

    private fun start() {
        if (released || url.isBlank()) return
        val h = holder ?: return
        cancelRetry()
        disposePlayer()
        val gen = ++playGen
        mp = runFeature(null) {
            MediaPlayer().apply {
                setAudioAttributes(
                    AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MOVIE).build(),
                )
                setDisplay(h)
                if (muted) setVolume(0f, 0f)
                setDataSource(url)
                setOnPreparedListener { player ->
                    if (!alive(gen)) return@setOnPreparedListener
                    runFeature(Unit) {
                        safeStart(player, gen, "prepared")
                    }
                }
                setOnInfoListener { _, what, _ ->
                    if (!alive(gen)) return@setOnInfoListener false
                    if (what == MediaPlayer.MEDIA_INFO_BUFFERING_START) onState(false)
                    if (what == MediaPlayer.MEDIA_INFO_BUFFERING_END) onState(true)
                    false
                }
                setOnErrorListener { _, _, _ ->
                    if (!alive(gen)) return@setOnErrorListener true
                    onState(false)
                    // A live edge that went away: back off and rejoin, bounded.
                    if (!released && retries < MAX_RETRIES) {
                        retries++
                        val delayMs = 800L * retries
                        retryRunnable = Runnable {
                            retryRunnable = null
                            if (!released && holder != null) start()
                        }
                        mainHandler.postDelayed(retryRunnable!!, delayMs)
                    }
                    true
                }
                setOnCompletionListener {
                    if (alive(gen)) onState(false)
                }
                prepareAsync()
            }
        }
    }

    private fun safeStart(player: MediaPlayer, gen: Int, from: String) {
        if (!alive(gen) || player !== mp) return
        try {
            if (!player.isPlaying) player.start()
            retries = 0
            onState(true)
        } catch (e: IllegalStateException) {
            // #region agent log
            AgentDebugLog.log(
                "H-HLS",
                "HlsPlayer.safeStart",
                "start_failed",
                mapOf("from" to from, "gen" to gen, "playGen" to playGen, "released" to released),
            )
            // #endregion
            onState(false)
        }
    }

    private fun alive(gen: Int): Boolean = !released && gen == playGen && holder != null

    private fun stop() {
        cancelRetry()
        playGen++
        disposePlayer()
    }

    private fun disposePlayer() {
        mp?.let { p ->
            runFeature(Unit) {
                p.setOnPreparedListener(null)
                p.setOnErrorListener(null)
                p.setOnInfoListener(null)
                p.setOnCompletionListener(null)
                try {
                    if (p.isPlaying) p.stop()
                } catch (_: IllegalStateException) {
                }
                try {
                    p.reset()
                    p.release()
                } catch (_: IllegalStateException) {
                }
            }
        }
        mp = null
    }

    private companion object {
        const val MAX_RETRIES = 8
    }
}
