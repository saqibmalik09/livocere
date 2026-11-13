package app.xani.feature.call.rtc

import android.content.Context
import android.graphics.Matrix
import android.opengl.GLES30
import android.os.Handler
import android.os.Looper
import android.util.Log
import app.xani.core.debug.AgentDebugLog
import app.xani.core.device.DeviceClass
import app.xani.core.isolate.runFeature
import app.xani.core.lens.Beauty
import app.xani.core.lens.Lens
import app.xani.core.lens.LensCaps
import app.xani.core.lens.LensController
import app.xani.core.lens.LensMath
import app.xani.core.lens.LensPipeline
import app.xani.core.lens.LensSource
import app.xani.core.lens.Target
import app.xani.core.lens.te.TeBeautyStage
import livekit.org.webrtc.RendererCommon
import livekit.org.webrtc.TextureBufferImpl
import livekit.org.webrtc.VideoFrame
import livekit.org.webrtc.VideoProcessor
import livekit.org.webrtc.VideoSink
import livekit.org.webrtc.YuvConverter
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicInteger

/**
 * Host-side GPU processor: the same [LensPipeline] Create uses, applied to the
 * LiveKit camera track before encode. Viewers receive already-composited
 * frames — millions of seats never run a shader. Identity is a passthrough
 * (zero extra GPU). A failed wrap or missing EGL falls back to the raw frame
 * so a live never goes black because of a filter.
 */
internal class LensRtcProcessor(
    context: Context,
    private val controller: LensController = Lens.live,
) : VideoProcessor {
    private val app = context.applicationContext
    private val caps = LensCaps.forDevice(DeviceClass.read(app))
    private var sink: VideoSink? = null

    /**
     * Which camera feeds this processor; written by the room on publish and on
     * every switch. The mirror preference only ever applies to the selfie
     * camera — a mirrored rear camera shows the world flipped, which nobody
     * means by "mirror".
     */
    @Volatile var front = true
        set(value) {
            if (field != value) pipeline?.resetTracking()
            field = value
        }

    /**
     * Frames come from [SnapCameraCapturer] (Snap Camera Kit already applied
     * beauty, upright, and the user's mirror choice at its input) instead of
     * LiveKit's stock camera capturer. The in-house beauty stage is gated to
     * identity and the mirror flip is skipped — NOT removed, both are the
     * automatic fallback path. Looks, masks and background still run here
     * unchanged when selected.
     */
    @Volatile var snapSource = false

    /**
     * The host's own renderer. It cannot read the published track: LiveKit
     * feeds track renderers from the capture dispatch, upstream of this
     * processor, so the host would watch an ungraded picture while viewers get
     * the filtered one — and after a capturer restart that dispatch is dead
     * and the host sees nothing at all. Fed from the processor output instead,
     * the self-view is frame-for-frame what goes on the wire.
     */
    private val mirrors = CopyOnWriteArrayList<VideoSink>()
    private var pipeline: LensPipeline? = null

    /**
     * Stopgap third-party beauty stage while Snap's review is pending, or null
     * whenever the in-house shaders own beauty (the normal case).
     */
    private var teStage: TeBeautyStage? = null
    private var teTried = false
    private var yuv: YuvConverter? = null
    private var toI420: Handler? = null

    /** Remaining prewarm pieces, consumed one per captured frame; null = done. */
    private var warmSteps: ArrayDeque<() -> Unit>? = null

    // Output textures, reused frame to frame. A slot stays busy until the
    // encoder releases the wrapped buffer — recycling earlier hands the
    // encoder a texture we are already overwriting.
    private class Slot {
        var target: Target? = null
        @Volatile var busy = false
    }

    // Encoder + host self-view hold a slot each; a thermal/encoder stall holds
    // more. Under live+beauty the old size of 6 ran dry every few hundred ms
    // (busySlots=6) and the raw fallback flashed un-mirrored / un-graded
    // frames — the "mirror on flickers" report. Extra slots are cheap (~2 MB);
    // a dry pool now drops the frame instead of undoing geometry.
    private val pool = Array(12) { Slot() }
    // #region agent log
    private val dbgFrames = AtomicInteger(0)
    private val dbgRawWhileMirror = AtomicInteger(0)
    private val dbgPoolDry = AtomicInteger(0)
    private var dbgLastPath = ""
    // #endregion
    // Capture geometry last logged (w shl 32 | h shl 9 | rot); one line per
    // change, so a stretched-face report can be matched to the sensor mode
    // Camera2 actually handed us without any per-frame cost.
    private var loggedGeometry = -1L

    init {
        controller.caps = caps
    }

    override fun setSink(sink: VideoSink?) {
        this.sink = sink
    }

    /** Show the host what is being published. Safe to call repeatedly. */
    fun addMirror(sink: VideoSink) {
        if (!mirrors.contains(sink)) mirrors.add(sink)
    }

    fun removeMirror(sink: VideoSink) {
        mirrors.remove(sink)
    }

    override fun onCapturerStarted(success: Boolean) = Unit

    override fun onCapturerStopped() = Unit

    override fun onFrameCaptured(frame: VideoFrame) {
        val out = runFeature(null) { process(frame) }
        val st = controller.value
        // `process` always bakes upright crop (+ optional mirror / look). Raw
        // undoes that: with mirror on, pool-dry fallback flipped L/R every
        // missed slot (the on/off flicker). Same class as the virtual-
        // background leak — drop the frame; one miss at 30 fps is invisible.
        if (out == null) {
            // #region agent log
            val n = dbgFrames.incrementAndGet()
            if (st.mirror && front) dbgRawWhileMirror.incrementAndGet()
            if (dbgLastPath != "drop") {
                dbgLastPath = "drop"
                AgentDebugLog.log(
                    "H1",
                    "LensRtcProcessor.onFrameCaptured",
                    "drop_instead_of_raw",
                    mapOf(
                        "mirror" to st.mirror,
                        "front" to front,
                        "frame" to n,
                        "poolDry" to dbgPoolDry.get(),
                        "busySlots" to pool.count { it.busy },
                        "runId" to "post-fix",
                    ),
                )
            }
            // #endregion
            return
        }
        // #region agent log
        val n = dbgFrames.incrementAndGet()
        if (dbgLastPath != "processed") {
            dbgLastPath = "processed"
            AgentDebugLog.log(
                "H1",
                "LensRtcProcessor.onFrameCaptured",
                "path_switch",
                mapOf(
                    "path" to "processed",
                    "mirror" to st.mirror,
                    "front" to front,
                    "frame" to n,
                    "poolDry" to dbgPoolDry.get(),
                    "runId" to "post-fix",
                ),
            )
        } else if (n % 90 == 0) {
            AgentDebugLog.log(
                "H1",
                "LensRtcProcessor.onFrameCaptured",
                "heartbeat",
                mapOf(
                    "path" to "processed",
                    "mirror" to st.mirror,
                    "front" to front,
                    "frame" to n,
                    "poolDry" to dbgPoolDry.get(),
                    "runId" to "post-fix",
                ),
            )
        }
        // #endregion
        // Encoder first: the wire must not wait on a local renderer, and a
        // renderer that throws must not cost viewers a frame.
        sink?.onFrame(out)
        for (m in mirrors) runFeature(Unit) { m.onFrame(out) }
        out.release()
    }

    /**
     * Rotate, cover-crop and grade the capture into an upright portrait frame.
     *
     * Runs on every frame, not only when a look is selected, because the
     * geometry matters on its own. The capturer hands over a landscape sensor
     * buffer plus a "rotate me" tag, and anything downstream that does not act
     * on that tag paints a 16:9 picture into a 9:16 window — a roughly 4x
     * centre crop, which is the "host looks zoomed in" report. Standing the
     * frame up here and publishing it at rotation 0 leaves nothing to
     * interpret, spends no encoded pixels on the sides every full-screen
     * viewer would crop away anyway, and frames the broadcast like the host's
     * own viewfinder. With no look selected it costs one copy.
     */
    private fun process(frame: VideoFrame): VideoFrame? {
        val tb = frame.buffer as? VideoFrame.TextureBuffer ?: return null
        val looper = Looper.myLooper() ?: return null
        if (toI420 == null) toI420 = Handler(looper)
        // Built on this capture thread, which owns the GL context the engine
        // puts its objects on. Tried once; build() returns null for every "not
        // in use" verdict, including "Snap owns beauty".
        if (!teTried && !snapSource) {
            teTried = true
            teStage = TeBeautyStage.build(app, "live")
        }
        val te = teStage
        val pipe = pipeline ?: LensPipeline(app, controller, caps).also {
            pipeline = it
            // Compile every shader and allocate the render targets during the
            // broadcast's connect phase — without this the first filter tap
            // mid-broadcast pays the compiles on this same capture thread,
            // stalling both the encoder and the host's self-view: the "phone
            // hangs when I change filters" report. One step per captured frame
            // (below), never one block: a monolithic prewarm holds every frame
            // behind it, which on a slow chip is a self-view that stays black
            // for tens of seconds.
            // Snap source: Camera Kit tracks the face and does the beauty, and
            // the tray offers no Looks/masks while it runs — compiling those
            // shaders and loading a second face model would be pure cost.
            // Same reasoning for the stopgap engine: it does the beauty and the
            // tracking, so compiling the beauty shaders and loading a second
            // face model behind it would be pure cost. Looks/masks shaders are
            // still prewarmed there, because the tray still offers them.
            warmSteps = if (snapSource) null else ArrayDeque(it.prewarmSteps(Portrait))
        }
        warmSteps?.let { steps ->
            val step = steps.removeFirstOrNull()
            if (step == null) warmSteps = null else runFeature(Unit) { step() }
        }
        val converter = yuv ?: YuvConverter().also { yuv = it }
        val handler = toI420 ?: Handler(looper).also { toI420 = it }
        val oes = tb.type == VideoFrame.TextureBuffer.Type.OES
        val st = RendererCommon.convertMatrixFromAndroidGraphicsMatrix(tb.transformMatrix)
        // Clockwise degrees that stand this buffer up, per the capturer.
        val rot = ((frame.rotation % 360) + 360) % 360
        // Snap source: beauty already applied upstream by Camera Kit, so the
        // in-house beauty shaders run as identity (kept in code as fallback).
        val raw = controller.value
        val state = if (snapSource || te != null) raw.copy(beauty = Beauty.Off) else raw
        // Front LiveKit buffers are not pre-mirrored; [mirror] true = selfie
        // on the wire, false = true camera. Baked here so self-view, viewers,
        // and recording agree. Snap source: the capturer already applied the
        // user's choice at Camera Kit's input (SnapBeautyPipe.mirrorFor), so
        // one decision, never a double flip.
        val flip = !snapSource && front && state.mirror
        val src = LensSource(
            tb.textureId,
            oes,
            LensMath.sourceMatrix(st, tb.width, tb.height, Portrait, rot, flip),
        )
        val (w, h) = pipe.workSize(Portrait)
        // A look that fails to render still publishes upright, just ungraded —
        // geometry is not something a filter gets to break.
        // With the stopgap engine on, the pipeline must produce a 2D working
        // texture even with every in-house effect off, because that texture is
        // what the engine beautifies.
        var work = if (state.identity && te == null) 0 else runFeature(0) { pipe.render(src, Portrait) }
        // Returns its input untouched on any failure, so a bad frame publishes
        // un-beautified rather than black — and the broadcast never stops.
        if (te != null && work != 0) work = te.process(work, w, h)
        val geometry = (tb.width.toLong() shl 32) or (tb.height.toLong() shl 9) or rot.toLong()
        if (geometry != loggedGeometry) {
            loggedGeometry = geometry
            Log.i(TAG, "capture ${tb.width}x${tb.height} rot=$rot front=$front -> ${w}x$h")
        }
        val slot = nextSlot(w, h)
        if (slot == null) {
            // #region agent log
            dbgPoolDry.incrementAndGet()
            // #endregion
            return null
        }
        val dst = slot.target ?: return null
        dst.bind()
        if (work == 0) pipe.blitSource(src) else pipe.blit2D(work)
        // Finish, not flush: the encoder and the self-view read this texture
        // from their own GL contexts on other threads. A flush only queues
        // the work — minutes into a broadcast, with the chip hot and the
        // effect chain at its longest (segmented background), the read can
        // land before the write completes and torn half-rendered frames
        // glitch through the replaced background. Finishing pins the cost
        // here on the capture thread, single-digit ms at the working size.
        GLES30.glFinish()
        GLES30.glBindFramebuffer(GLES30.GL_FRAMEBUFFER, 0)
        slot.busy = true
        val wrapped = TextureBufferImpl(
            w,
            h,
            VideoFrame.TextureBuffer.Type.RGB,
            dst.tex,
            Matrix(),
            handler,
            converter,
            Runnable { slot.busy = false },
        )
        return VideoFrame(wrapped, 0, frame.timestampNs)
    }

    /** A free slot at this size, or null — the caller then sends the raw frame. */
    private fun nextSlot(w: Int, h: Int): Slot? {
        for (slot in pool) {
            if (slot.busy) continue
            val t = slot.target
            if (t != null && (t.w != w || t.h != h)) {
                runFeature(Unit) { t.release() }
                slot.target = null
            }
            if (slot.target == null) {
                slot.target = runFeature(null) { Target(w, h) } ?: return null
            }
            return slot
        }
        return null
    }

    private companion object {
        /**
         * Broadcast shape. 9:16 rather than the host's own screen aspect: a
         * taller frame only gives every 16:9 viewer something to crop, and
         * portrait video is what a full-screen live is watched in.
         */
        const val Portrait = 9f / 16f
        const val TAG = "XaniLens"
    }

    fun release() {
        mirrors.clear()
        runFeature(Unit) {
            // Before the pipeline: the engine holds GL objects on this context.
            teStage?.release()
            teStage = null
            pipeline?.release()
            yuv?.release()
            pool.forEach { it.target?.release() }
        }
        pipeline = null
        yuv = null
        pool.forEach {
            it.target = null
            it.busy = false
        }
    }
}
