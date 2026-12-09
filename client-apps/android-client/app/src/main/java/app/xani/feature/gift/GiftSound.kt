package app.xani.feature.gift

import android.media.AudioAttributes
import android.media.MediaPlayer
import app.xani.core.isolate.runFeature
import app.xani.core.media.AssetCache
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream

/**
 * Gift sound effects. One MediaPlayer for the whole app, reset between gifts,
 * prepared off the main thread from a disk-cached file. A gift whose sound is
 * not on disk yet plays silently rather than late — the animation must never
 * wait on audio, and audio must never arrive after the gift has left the
 * screen. Volume ducks under a live call's own audio session (USAGE_GAME so
 * the mixer treats it as short-lived SFX rather than media).
 */
internal object GiftSound {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var player: MediaPlayer? = null
    private var current: Job? = null
    private var generation = 0
    private var embedScratch: File? = null
    private var winPlayer: MediaPlayer? = null
    private var winJob: Job? = null
    private var winGeneration = 0
    private const val WIN_MAX_MS = 8_400L

    @Volatile
    var muted: Boolean = false

    fun prefetch(url: String) = AssetCache.prefetch(giftImageUrl(url))

    /** Play [url] once; a later call replaces the current sound. */
    fun play(rawUrl: String, maxMs: Long) {
        // A bare storage key resolves through the media config like every
        // other catalog asset; a relative path must not fail the download.
        val url = giftImageUrl(rawUrl)
        if (url.isEmpty() || muted) return
        val file = AssetCache.cached(url) ?: run { AssetCache.prefetch(url); return }
        start(file, maxMs)
    }

    /**
     * Lucky-win clip from Settings. A second player so it can overlap the
     * gift's own sound instead of replacing it.
     */
    fun playWin(rawUrl: String) {
        val url = giftImageUrl(rawUrl)
        if (url.isEmpty() || muted) return
        val file = AssetCache.cached(url) ?: run { AssetCache.prefetch(url); return }
        winJob?.cancel()
        val gen = ++winGeneration
        winJob = scope.launch {
            val p = winPlayer ?: newPlayer().also { winPlayer = it }
            runFeature(Unit) { p.reset() }
            val ok = withContext(Dispatchers.IO) { prepare(p, file) }
            if (!ok || gen != winGeneration) return@launch
            runFeature(Unit) { p.start() }
        }
        scope.launch {
            kotlinx.coroutines.delay(WIN_MAX_MS)
            if (gen == winGeneration) stopWin()
        }
    }

    /**
     * Embedded SVGA audio (MP3 bytes inside the movie). Written to a scratch
     * file once so MediaPlayer can open it — same ducking / timeout as [play].
     */
    fun playBytes(bytes: ByteArray, maxMs: Long) {
        if (bytes.isEmpty() || muted) return
        current?.cancel()
        val gen = ++generation
        current = scope.launch {
            val file = withContext(Dispatchers.IO) { writeScratch(bytes) } ?: return@launch
            if (gen != generation) return@launch
            val p = player ?: newPlayer().also { player = it }
            runFeature(Unit) { p.reset() }
            val ok = withContext(Dispatchers.IO) { prepare(p, file) }
            if (!ok || gen != generation) return@launch
            runFeature(Unit) { p.start() }
        }
        if (maxMs > 0) scope.launch {
            kotlinx.coroutines.delay(maxMs + 400)
            if (gen == generation) stop()
        }
    }

    private fun start(file: File, maxMs: Long) {
        current?.cancel()
        val gen = ++generation
        current = scope.launch {
            val p = player ?: newPlayer().also { player = it }
            runFeature(Unit) { p.reset() }
            val ok = withContext(Dispatchers.IO) { prepare(p, file) }
            if (!ok || gen != generation) return@launch
            runFeature(Unit) { p.start() }
        }
        // Belt and braces: never let a long sound outlive the gift.
        if (maxMs > 0) scope.launch {
            kotlinx.coroutines.delay(maxMs + 400)
            if (gen == generation) stop()
        }
    }

    private fun writeScratch(bytes: ByteArray): File? = runFeature(null) {
        val existing = embedScratch
        val f = if (existing != null) existing else {
            val base = File(System.getProperty("java.io.tmpdir") ?: ".", "xani-gift-sfx").also { it.mkdirs() }
            File(base, "svga-embed.mp3").also { embedScratch = it }
        }
        FileOutputStream(f).use { it.write(bytes) }
        f
    }

    fun stop() {
        current?.cancel()
        current = null
        generation++
        val p = player ?: return
        runFeature(Unit) { if (p.isPlaying) p.stop() }
        runFeature(Unit) { p.reset() }
    }

    fun stopWin() {
        winJob?.cancel()
        winJob = null
        winGeneration++
        val p = winPlayer ?: return
        runFeature(Unit) { if (p.isPlaying) p.stop() }
        runFeature(Unit) { p.reset() }
    }

    /** Free the decoder when leaving the room; the next gift re-creates it. */
    fun release() {
        stop()
        stopWin()
        runFeature(Unit) { player?.release() }
        player = null
        runFeature(Unit) { winPlayer?.release() }
        winPlayer = null
    }

    private fun newPlayer(): MediaPlayer = MediaPlayer().apply {
        setAudioAttributes(
            AudioAttributes.Builder()
                .setUsage(AudioAttributes.USAGE_GAME)
                .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
                .build(),
        )
        setOnErrorListener { _, _, _ -> true }
    }

    private fun prepare(p: MediaPlayer, f: File): Boolean = runFeature(false) {
        p.setDataSource(f.absolutePath)
        p.prepare()
        true
    }
}
