package app.xani.feature.call.rtc

import android.content.Context
import android.graphics.Matrix
import android.opengl.GLES30
import android.os.Handler
import android.os.Looper
import app.xani.core.device.DeviceClass
import app.xani.core.isolate.runFeature
import app.xani.core.lens.Lens
import app.xani.core.lens.LensCaps
import app.xani.core.lens.LensController
import app.xani.core.lens.LensPipeline
import app.xani.core.lens.LensSource
import app.xani.core.lens.Target
import livekit.org.webrtc.RendererCommon
import livekit.org.webrtc.TextureBufferImpl
import livekit.org.webrtc.VideoFrame
import livekit.org.webrtc.VideoProcessor
import livekit.org.webrtc.VideoSink
import livekit.org.webrtc.YuvConverter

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
    private var pipeline: LensPipeline? = null
    private var yuv: YuvConverter? = null
    private var toI420: Handler? = null

    // Output textures, reused frame to frame. A slot stays busy until the
    // encoder releases the wrapped buffer — recycling earlier hands the
    // encoder a texture we are already overwriting.
    private class Slot {
        var target: Target? = null
        @Volatile var busy = false
    }

    private val pool = Array(3) { Slot() }

    init {
        controller.caps = caps
    }

    override fun setSink(sink: VideoSink?) {
        this.sink = sink
    }

    override fun onCapturerStarted(success: Boolean) = Unit

    override fun onCapturerStopped() = Unit

    override fun onFrameCaptured(frame: VideoFrame) {
        val out = if (controller.value.identity) {
            frame
        } else {
            runFeature(null) { process(frame) } ?: frame
        }
        sink?.onFrame(out)
        if (out !== frame) out.release()
    }

    private fun process(frame: VideoFrame): VideoFrame? {
        val tb = frame.buffer as? VideoFrame.TextureBuffer ?: return null
        val looper = Looper.myLooper() ?: return null
        if (toI420 == null) toI420 = Handler(looper)
        val pipe = pipeline ?: LensPipeline(app, controller, caps).also { pipeline = it }
        val converter = yuv ?: YuvConverter().also { yuv = it }
        val handler = toI420 ?: Handler(looper).also { toI420 = it }
        val oes = tb.type == VideoFrame.TextureBuffer.Type.OES
        val mat = RendererCommon.convertMatrixFromAndroidGraphicsMatrix(tb.transformMatrix)
        val aspect = tb.width.toFloat() / tb.height.coerceAtLeast(1)
        val src = LensSource(tb.textureId, oes, mat)
        val work = pipe.render(src, aspect)
        val (w, h) = pipe.workSize(aspect)
        val slot = nextSlot(w, h) ?: return null
        val dst = slot.target ?: return null
        dst.bind()
        pipe.blit2D(work)
        GLES30.glFlush()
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
        return VideoFrame(wrapped, frame.rotation, frame.timestampNs)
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

    fun release() {
        runFeature(Unit) {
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
