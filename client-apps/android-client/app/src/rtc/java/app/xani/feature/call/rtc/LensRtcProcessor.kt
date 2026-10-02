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
    private val pool = arrayOfNulls<Target>(3)
    private var poolAt = 0
    private var poolW = 0
    private var poolH = 0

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
        sink?.onFrameCaptured(out)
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
        val dst = nextTarget(w, h) ?: return null
        dst.bind()
        pipe.blit2D(work)
        GLES30.glFlush()
        GLES30.glBindFramebuffer(GLES30.GL_FRAMEBUFFER, 0)
        val wrapped = TextureBufferImpl(
            w,
            h,
            VideoFrame.TextureBuffer.Type.RGB,
            dst.tex,
            Matrix(),
            handler,
            converter,
            Runnable { },
        )
        return VideoFrame(wrapped, frame.rotation, frame.timestampNs)
    }

    private fun nextTarget(w: Int, h: Int): Target? {
        if (w != poolW || h != poolH) {
            pool.forEach { it?.release() }
            pool.fill(null)
            poolW = w
            poolH = h
        }
        val i = poolAt
        poolAt = (poolAt + 1) % pool.size
        val existing = pool[i]
        if (existing != null) return existing
        val made = runFeature(null) { Target(w, h) } ?: return null
        pool[i] = made
        return made
    }

    fun release() {
        runFeature(Unit) {
            pipeline?.release()
            yuv?.release()
            pool.forEach { it?.release() }
        }
        pipeline = null
        yuv = null
        pool.fill(null)
    }
}
