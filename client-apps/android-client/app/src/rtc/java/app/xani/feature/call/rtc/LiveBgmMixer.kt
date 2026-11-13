package app.xani.feature.call.rtc

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioTrack
import android.media.MediaCodec
import android.media.MediaExtractor
import android.media.MediaFormat
import android.net.Uri
import android.os.Build
import android.os.ParcelFileDescriptor
import io.livekit.android.audio.AudioBufferCallback
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import kotlin.math.max
import kotlin.math.min

/**
 * Mixes a local file into the host's published mic PCM and plays a monitor
 * so the host hears it. Decode is off the capture thread. Capture only adds
 * a full 10 ms frame in place — never a second buffer (LiveKit's mixer mixes
 * by capacity and that chops the voice) and never a partial frame (clicks).
 */
internal class LiveBgmMixer : AudioBufferCallback {

    @Volatile var gain: Float = 0.30f
        set(value) {
            field = value
            val v = monitorVol(value)
            synchronized(outLock) {
                try { outTrack?.setVolume(v) } catch (_: Throwable) {}
            }
        }

    @Volatile var paused: Boolean = false
        set(value) {
            field = value
            synchronized(outLock) {
                val t = outTrack ?: return
                try {
                    if (value) {
                        if (t.playState == AudioTrack.PLAYSTATE_PLAYING) t.pause()
                    } else if (t.playState != AudioTrack.PLAYSTATE_PLAYING) {
                        t.play()
                    }
                } catch (_: Throwable) {
                }
            }
        }

    @Volatile var loop: Boolean = false
    @Volatile var micMuted: Boolean = false

    @Volatile var onEnded: (() -> Unit)? = null
    @Volatile var onFailed: (() -> Unit)? = null

    private val running = AtomicBoolean(false)
    private val primed = AtomicBoolean(false)
    private val gen = AtomicInteger(0)

    // ~2.7 s of 48 kHz mono s16. SAF reads stall; a 300 ms ring underruns
    // and the published voice cuts with the music.
    private val ring = ShortArray(RING)
    private val wPos = AtomicInteger(0)
    private val rPos = AtomicInteger(0)
    private val pull = ShortArray(MAX_PULL)
    private var scratch = ShortArray(0)

    private val outLock = Any()
    private var outTrack: AudioTrack? = null
    private val playDirect = ByteBuffer.allocateDirect(PLAY_BYTES).order(ByteOrder.nativeOrder())
    private var worker: Thread? = null

    val active: Boolean get() = running.get()

    fun start(ctx: Context, uri: Uri): Boolean {
        stop()
        try { worker?.join(80) } catch (_: Throwable) {}
        worker = null
        if (!fitsCap(ctx, uri)) return false
        val g = gen.incrementAndGet()
        running.set(true)
        primed.set(false)
        paused = false
        wPos.set(0)
        rPos.set(0)
        val app = ctx.applicationContext
        val t = Thread({ decodeLoop(app, uri, g) }, "live-bgm")
        t.isDaemon = true
        t.uncaughtExceptionHandler = Thread.UncaughtExceptionHandler { _, _ -> fail(g) }
        worker = t
        t.start()
        return true
    }

    fun stop() {
        gen.incrementAndGet()
        running.set(false)
        primed.set(false)
        wPos.set(0)
        rPos.set(0)
        releaseMonitor()
    }

    /**
     * Always rewind [buffer] to 0. WebRTC copies `bytesRead` from position 0
     * after this returns; leaving the cursor at the end of the mic read is
     * silence for that 10 ms — the "play then cut" the viewers hear.
     */
    override fun onBuffer(
        buffer: ByteBuffer,
        audioFormat: Int,
        channelCount: Int,
        sampleRate: Int,
        bytesRead: Int,
        captureTimeNs: Long,
    ): Long {
        try {
            mixInPlace(buffer, audioFormat, channelCount.coerceAtLeast(1), sampleRate, bytesRead)
        } catch (_: Throwable) {
        } finally {
            if (buffer.capacity() > 0) {
                buffer.position(0)
                buffer.limit(buffer.capacity())
            }
        }
        return captureTimeNs
    }

    private fun mixInPlace(
        buffer: ByteBuffer,
        audioFormat: Int,
        ch: Int,
        sampleRate: Int,
        bytesRead: Int,
    ) {
        val n = min(bytesRead, buffer.capacity())
        if (n <= 0) return
        buffer.order(ByteOrder.nativeOrder())
        buffer.position(0)
        buffer.limit(n)
        if (micMuted) zero(buffer, n)

        val frames = when (audioFormat) {
            AudioFormat.ENCODING_PCM_FLOAT -> n / (4 * ch)
            AudioFormat.ENCODING_PCM_16BIT, AudioFormat.ENCODING_DEFAULT -> n / (2 * ch)
            else -> return
        }
        if (frames <= 0 || frames > MAX_PULL) return
        if (!running.get() || paused || !primed.get()) return
        // Full frame or skip. A short mix into the start of the mic buffer
        // is a click on every underrun — voice and music both "stick".
        if (pullRing(pull, frames, sampleRate.coerceAtLeast(8_000)) != frames) return
        val g = gain.coerceIn(0.05f, 0.70f)
        if (audioFormat == AudioFormat.ENCODING_PCM_FLOAT) {
            addFloat(buffer, pull, frames, ch, g)
        } else {
            add16(buffer, pull, frames, ch, g)
        }
    }

    private fun decodeLoop(ctx: Context, uri: Uri, g: Int) {
        var extractor: MediaExtractor? = null
        var codec: MediaCodec? = null
        var pfd: ParcelFileDescriptor? = null
        try {
            unmuteMusic(ctx)
            synchronized(outLock) { outTrack = openMonitor() }
            val ex = MediaExtractor()
            extractor = ex
            val scheme = uri.scheme?.lowercase()
            if (scheme == "http" || scheme == "https") {
                // A server library track: stream it. MediaExtractor pulls byte
                // ranges over the network, so the whole file is never held in
                // memory; a stall underruns the ring and the track fails
                // gracefully (onFailed) without touching the room's own audio.
                ex.setDataSource(ctx, uri, null)
            } else {
                // A file already on this phone (content:// / file://) — the
                // original, unchanged local path.
                pfd = ctx.contentResolver.openFileDescriptor(uri, "r")
                if (pfd != null) ex.setDataSource(pfd.fileDescriptor)
                else ex.setDataSource(ctx, uri, null)
            }
            val idx = (0 until ex.trackCount).firstOrNull { i ->
                ex.getTrackFormat(i).getString(MediaFormat.KEY_MIME)?.startsWith("audio/") == true
            }
            if (idx == null) {
                fail(g)
                return
            }
            ex.selectTrack(idx)
            var format = ex.getTrackFormat(idx)
            val mime = format.getString(MediaFormat.KEY_MIME) ?: run { fail(g); return }
            val dec = MediaCodec.createDecoderByType(mime)
            codec = dec
            dec.configure(format, null, null, 0)
            dec.start()
            val info = MediaCodec.BufferInfo()
            var srcRate = format.intOr(MediaFormat.KEY_SAMPLE_RATE, RING_HZ)
            var srcCh = format.intOr(MediaFormat.KEY_CHANNEL_COUNT, 1).coerceIn(1, 8)
            var srcFloat = pcmFloat(format)
            while (gen.get() == g) {
                var inEos = false
                var outEos = false
                var produced = false
                while (gen.get() == g && !outEos) {
                    if (!inEos) {
                        val inIx = dec.dequeueInputBuffer(4_000)
                        if (inIx >= 0) {
                            val inBuf = dec.getInputBuffer(inIx)
                            val n = if (inBuf == null) -1 else ex.readSampleData(inBuf, 0)
                            if (n < 0) {
                                dec.queueInputBuffer(inIx, 0, 0, 0L, MediaCodec.BUFFER_FLAG_END_OF_STREAM)
                                inEos = true
                            } else {
                                dec.queueInputBuffer(inIx, 0, n, ex.sampleTime, 0)
                                ex.advance()
                            }
                        }
                    }
                    val outIx = dec.dequeueOutputBuffer(info, 4_000)
                    when {
                        outIx == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED -> {
                            format = dec.outputFormat
                            srcRate = format.intOr(MediaFormat.KEY_SAMPLE_RATE, srcRate)
                            srcCh = format.intOr(MediaFormat.KEY_CHANNEL_COUNT, srcCh).coerceIn(1, 8)
                            srcFloat = pcmFloat(format)
                        }
                        outIx >= 0 -> {
                            if (info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0) outEos = true
                            val out = dec.getOutputBuffer(outIx)
                            if (out != null && info.size > 0 && gen.get() == g) {
                                produced = true
                                pushPcm(out, info.offset, info.size, srcRate, srcCh, srcFloat, g)
                            }
                            dec.releaseOutputBuffer(outIx, false)
                        }
                    }
                    while (gen.get() == g && filled() > RING - RING / 8) {
                        Thread.sleep(4)
                    }
                }
                if (gen.get() != g) return
                if (loop && running.get() && produced) {
                    try {
                        ex.seekTo(0, MediaExtractor.SEEK_TO_CLOSEST_SYNC)
                        dec.flush()
                        continue
                    } catch (_: Throwable) {
                        break
                    }
                }
                break
            }
            running.set(false)
            if (gen.get() == g) onEnded?.invoke()
        } catch (_: Throwable) {
            fail(g)
        } finally {
            releaseMonitor()
            try { codec?.stop() } catch (_: Throwable) {}
            try { codec?.release() } catch (_: Throwable) {}
            try { extractor?.release() } catch (_: Throwable) {}
            try { pfd?.close() } catch (_: Throwable) {}
        }
    }

    private fun fail(g: Int) {
        if (gen.get() != g) return
        running.set(false)
        primed.set(false)
        onFailed?.invoke()
    }

    private fun pushPcm(
        buf: ByteBuffer,
        offset: Int,
        size: Int,
        srcRate: Int,
        srcCh: Int,
        floatPcm: Boolean,
        g: Int,
    ) {
        if (gen.get() != g) return
        val pcm = buf.duplicate()
        pcm.order(ByteOrder.nativeOrder())
        pcm.position(offset)
        pcm.limit(offset + size)
        val bpe = if (floatPcm) 4 else 2
        val srcFrames = size / (bpe * srcCh)
        if (srcFrames <= 0) return
        val rate = srcRate.coerceAtLeast(8_000)
        if (!floatPcm && rate == RING_HZ && srcCh == 1) {
            val n = min(srcFrames, RING)
            val tmp = shorts(n)
            pcm.asShortBuffer().get(tmp, 0, n)
            writeRing(tmp, n, g)
            writeMonitor(tmp, n)
            return
        }
        val dstFrames = max(1, (srcFrames.toLong() * RING_HZ / rate).toInt())
        val n = min(dstFrames, RING)
        val mono = shorts(n)
        val last = srcFrames - 1
        var i = 0
        while (i < n) {
            val s = (i.toLong() * srcFrames / dstFrames).toInt().coerceIn(0, last)
            val pos = offset + s * srcCh * bpe
            if (pos + bpe * srcCh > offset + size) {
                mono[i] = 0
                i++
                continue
            }
            pcm.position(pos)
            if (floatPcm) {
                var acc = 0f
                var c = 0
                while (c < srcCh) {
                    acc += pcm.float
                    c++
                }
                mono[i] = ((acc / srcCh) * 32767f).toInt().coerceIn(-32768, 32767).toShort()
            } else {
                var acc = 0
                var c = 0
                while (c < srcCh) {
                    acc += pcm.short.toInt()
                    c++
                }
                mono[i] = (acc / srcCh).toShort()
            }
            i++
        }
        writeRing(mono, n, g)
        writeMonitor(mono, n)
    }

    private fun writeRing(src: ShortArray, n: Int, g: Int) {
        var w = wPos.get()
        var i = 0
        while (i < n) {
            if (gen.get() != g) return
            if (filled() >= RING - 1) break
            ring[w and RING_MASK] = src[i]
            w++
            i++
        }
        if (gen.get() != g) return
        wPos.set(w)
        if (!primed.get() && filled() >= PRIME) primed.set(true)
    }

    private fun writeMonitor(src: ShortArray, n: Int) {
        if (paused || n <= 0) return
        synchronized(outLock) {
            val t = outTrack ?: return
            if (t.playState != AudioTrack.PLAYSTATE_PLAYING) return
            var off = 0
            while (off < n) {
                val chunk = min(n - off, playDirect.capacity() / 2)
                playDirect.clear()
                playDirect.asShortBuffer().put(src, off, chunk)
                playDirect.limit(chunk * 2)
                playDirect.position(0)
                val w = t.write(playDirect, chunk * 2, AudioTrack.WRITE_NON_BLOCKING)
                if (w < 2) break
                off += w / 2
            }
        }
    }

    private fun pullRing(dst: ShortArray, frames: Int, outRate: Int): Int {
        val have = filled()
        if (have <= 0) return 0
        val rate = outRate.coerceAtLeast(8_000)
        if (rate == RING_HZ) {
            if (have < frames) return 0
            var r = rPos.get()
            var i = 0
            while (i < frames) {
                dst[i] = ring[r and RING_MASK]
                r++
                i++
            }
            rPos.set(r)
            return frames
        }
        val needSrc = max(1, (frames.toLong() * RING_HZ / rate).toInt())
        if (have < needSrc) return 0
        var r = rPos.get()
        val last = needSrc - 1
        var i = 0
        while (i < frames) {
            val src = (i.toLong() * needSrc / frames).toInt().coerceIn(0, last)
            dst[i] = ring[(r + src) and RING_MASK]
            i++
        }
        rPos.set(r + needSrc)
        return frames
    }

    private fun filled(): Int {
        val d = wPos.get() - rPos.get()
        return if (d < 0) 0 else min(d, RING - 1)
    }

    private fun shorts(n: Int): ShortArray {
        if (scratch.size < n) scratch = ShortArray(n)
        return scratch
    }

    private fun releaseMonitor() {
        synchronized(outLock) {
            val t = outTrack ?: return
            outTrack = null
            try { if (t.playState == AudioTrack.PLAYSTATE_PLAYING) t.pause() } catch (_: Throwable) {}
            try { t.stop() } catch (_: Throwable) {}
            try { t.release() } catch (_: Throwable) {}
        }
    }

    companion object {
        private const val MAX_BYTES = 20L * 1024L * 1024L
        private const val RING_HZ = 48_000
        private const val RING = 131_072
        private const val RING_MASK = RING - 1
        private const val MAX_PULL = 4_096
        private const val PRIME = RING_HZ / 10
        private const val PLAY_BYTES = 8_192
        private val ZERO = ByteArray(256)

        private fun monitorVol(gain: Float): Float = (gain / 0.30f).coerceIn(0.40f, 1f)

        private fun fitsCap(ctx: Context, uri: Uri): Boolean {
            return try {
                ctx.contentResolver.openFileDescriptor(uri, "r")?.use { pfd ->
                    val n = pfd.statSize
                    n <= 0L || n <= MAX_BYTES
                } ?: true
            } catch (_: Throwable) {
                true
            }
        }

        private fun MediaFormat.intOr(key: String, fallback: Int): Int =
            if (containsKey(key)) getInteger(key) else fallback

        private fun pcmFloat(format: MediaFormat): Boolean =
            format.containsKey(MediaFormat.KEY_PCM_ENCODING) &&
                format.getInteger(MediaFormat.KEY_PCM_ENCODING) == AudioFormat.ENCODING_PCM_FLOAT

        private fun unmuteMusic(ctx: Context) {
            try {
                val am = ctx.getSystemService(Context.AUDIO_SERVICE) as AudioManager
                am.adjustStreamVolume(AudioManager.STREAM_MUSIC, AudioManager.ADJUST_UNMUTE, 0)
                if (am.getStreamVolume(AudioManager.STREAM_MUSIC) == 0) {
                    val max = am.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
                    am.setStreamVolume(AudioManager.STREAM_MUSIC, (max * 3 / 4).coerceAtLeast(1), 0)
                }
            } catch (_: Throwable) {
            }
        }

        private fun openMonitor(): AudioTrack? {
            val min = AudioTrack.getMinBufferSize(
                RING_HZ,
                AudioFormat.CHANNEL_OUT_MONO,
                AudioFormat.ENCODING_PCM_16BIT,
            )
            if (min <= 0) return null
            // Live publish uses MODE_IN_COMMUNICATION; STREAM_MUSIC is often
            // silent in that mode. Play on the call stream so the host hears
            // it. Digital mix is already in the mic buffer before AEC, at a
            // different delay than this monitor, so viewers keep the music.
            val attrs = AudioAttributes.Builder()
                .setUsage(AudioAttributes.USAGE_VOICE_COMMUNICATION)
                .setContentType(AudioAttributes.CONTENT_TYPE_MUSIC)
                .apply {
                    if (Build.VERSION.SDK_INT >= 29) {
                        setAllowedCapturePolicy(AudioAttributes.ALLOW_CAPTURE_BY_NONE)
                    }
                }
                .build()
            val fmt = AudioFormat.Builder()
                .setSampleRate(RING_HZ)
                .setChannelMask(AudioFormat.CHANNEL_OUT_MONO)
                .setEncoding(AudioFormat.ENCODING_PCM_16BIT)
                .build()
            return try {
                val t = AudioTrack.Builder()
                    .setAudioAttributes(attrs)
                    .setAudioFormat(fmt)
                    .setTransferMode(AudioTrack.MODE_STREAM)
                    .setBufferSizeInBytes(max(min, RING_HZ / 5 * 2))
                    .build()
                if (t.state != AudioTrack.STATE_INITIALIZED) {
                    t.release()
                    return null
                }
                t.setVolume(1f)
                t.play()
                t
            } catch (_: Throwable) {
                null
            }
        }

        private fun zero(buf: ByteBuffer, bytes: Int) {
            val pos = buf.position()
            val n = min(bytes, buf.remaining())
            var left = n
            while (left > 0) {
                val w = min(left, ZERO.size)
                buf.put(ZERO, 0, w)
                left -= w
            }
            buf.position(pos)
        }

        private fun add16(buf: ByteBuffer, src: ShortArray, frames: Int, ch: Int, g: Float) {
            val pcm = buf.duplicate().order(ByteOrder.nativeOrder())
            pcm.position(0)
            val s = pcm.asShortBuffer()
            val cap = s.remaining()
            var i = 0
            while (i < frames) {
                val add = (src[i] * g).toInt()
                var c = 0
                while (c < ch) {
                    val ix = i * ch + c
                    if (ix >= cap) return
                    val v = s.get(ix).toInt() + add
                    s.put(ix, v.coerceIn(-32768, 32767).toShort())
                    c++
                }
                i++
            }
        }

        private fun addFloat(buf: ByteBuffer, src: ShortArray, frames: Int, ch: Int, g: Float) {
            val pcm = buf.duplicate().order(ByteOrder.nativeOrder())
            pcm.position(0)
            val f = pcm.asFloatBuffer()
            val cap = f.remaining()
            var i = 0
            while (i < frames) {
                val add = (src[i] / 32768f) * g
                var c = 0
                while (c < ch) {
                    val ix = i * ch + c
                    if (ix >= cap) return
                    f.put(ix, (f.get(ix) + add).coerceIn(-1f, 1f))
                    c++
                }
                i++
            }
        }
    }
}
