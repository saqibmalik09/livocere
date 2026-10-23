package app.xani.feature.call.rtc

import android.content.Context
import android.hardware.camera2.CameraCaptureSession
import android.hardware.camera2.CameraCharacteristics
import android.hardware.camera2.CameraDevice
import android.hardware.camera2.CameraManager
import android.hardware.camera2.CameraMetadata
import android.hardware.camera2.CaptureRequest
import android.os.Handler
import android.os.HandlerThread
import android.util.Log
import android.util.Range
import android.view.Surface
import app.xani.core.isolate.runFeature
import app.xani.core.lens.snap.SnapBeauty
import app.xani.core.lens.snap.SnapBeautyPipe
import livekit.org.webrtc.CapturerObserver
import livekit.org.webrtc.SurfaceTextureHelper
import livekit.org.webrtc.VideoCapturer

/**
 * LiveKit camera capturer with Snap Camera Kit between the sensor and the
 * track: Camera2 renders into the pipe's input, Camera Kit applies the beauty
 * lens, and the processed upright frames land on LiveKit's
 * [SurfaceTextureHelper] — from there the existing [LensRtcProcessor] runs
 * exactly as with the stock capturer (geometry, mirror, Looks, background),
 * minus the in-house beauty stage which the processor gates off via
 * [LensRtcProcessor.snapSource].
 *
 * A custom capturer because LiveKit's `track.switchCamera()` and stock
 * CameraCapturer cannot host a foreign Surface in the middle; [switchTo] is
 * the replacement flip path (LiveKitRoom calls it).
 *
 * [startCapture] throws when the pipe cannot open, so publishCamera's
 * runFeature sees the failure, disposes the track and retries — by then
 * [app.xani.core.lens.snap.SnapBeauty.broken] routes the retry to the stock
 * capturer and the in-house beauty path. The camera never stays black.
 */
internal class SnapCameraCapturer(
    context: Context,
    initialFront: Boolean,
) : VideoCapturer {
    private val app = context.applicationContext
    private var helper: SurfaceTextureHelper? = null
    private var observer: CapturerObserver? = null

    @Volatile private var front = initialFront
    private var pipe: SnapBeautyPipe? = null
    private var outputSurface: Surface? = null
    private var device: CameraDevice? = null
    private var session: CameraCaptureSession? = null
    private var thread: HandlerThread? = null
    private var handler: Handler? = null
    private var captureW = 1280
    private var captureH = 720
    private var fps = 30

    // Bumped on every stop/switch; a stale async onOpened must release the
    // device instead of racing the new owner (same pattern as ChatCapture).
    @Volatile private var generation = 0

    /** True once Camera Kit delivered a processed frame; the watchdog reads it. */
    @Volatile private var framed = false

    override fun initialize(helper: SurfaceTextureHelper, context: Context, observer: CapturerObserver) {
        this.helper = helper
        this.observer = observer
    }

    override fun startCapture(width: Int, height: Int, framerate: Int) {
        val h = helper ?: error("not initialized")
        val obs = observer ?: error("not initialized")
        // Capture params arrive landscape (sensor-shaped); Camera Kit consumes
        // the rotation and renders upright portrait onto the helper's texture.
        captureW = maxOf(width, height)
        captureH = minOf(width, height)
        fps = framerate
        val mgr = app.getSystemService(CameraManager::class.java) ?: error("no camera service")
        val id = pick(mgr, front) ?: error("no camera for front=$front")
        val sensor = sensorOrientation(mgr, id)
        // Throws when Camera Kit cannot start: the failed track is disposed by
        // publishCamera and the retry takes the stock capturer path instead.
        val p = SnapBeautyPipe.open(app, captureW, captureH, sensor, front)
            ?: error("camera kit unavailable")
        pipe = p
        val ht = HandlerThread("snap-cam").also { it.start() }
        thread = ht
        handler = Handler(ht.looper)
        h.setTextureSize(captureH, captureW)
        val out = Surface(h.surfaceTexture)
        outputSurface = out
        p.connectOutput(out)
        h.startListening { frame ->
            framed = true
            observer?.onFrameCaptured(frame)
        }
        obs.onCapturerStarted(true)
        openCamera(mgr, id)
        // Camera capturing into Camera Kit proves nothing about frames coming
        // out the other side. If none arrive, flag Camera Kit broken so every
        // later camera open (and publish retry) takes the in-house pipeline.
        val gen = generation
        handler?.postDelayed({
            if (gen == generation && !framed) {
                Log.w(TAG, "camera kit delivered no frames, marking broken")
                SnapBeauty.broken = true
            }
        }, FrameWaitMs)
    }

    /** LiveKitRoom's flip path: same pipe and track, new sensor. */
    fun switchTo(newFront: Boolean) {
        if (newFront == front) return
        front = newFront
        generation++
        closeCamera()
        val mgr = app.getSystemService(CameraManager::class.java) ?: return
        val id = pick(mgr, newFront) ?: return
        pipe?.reconnectInput(captureW, captureH, sensorOrientation(mgr, id), newFront)
        openCamera(mgr, id)
    }

    override fun stopCapture() {
        generation++
        runFeature(Unit) { helper?.stopListening() }
        closeCamera()
        observer?.onCapturerStopped()
    }

    override fun changeCaptureFormat(width: Int, height: Int, framerate: Int) {
        // Fixed format for the broadcast; the encoder adapts bitrate, not size.
    }

    override fun dispose() {
        generation++
        closeCamera()
        runFeature(Unit) { pipe?.close() }
        pipe = null
        runFeature(Unit) { outputSurface?.release() }
        outputSurface = null
        thread?.quitSafely()
        thread = null
        handler = null
    }

    override fun isScreencast(): Boolean = false

    private fun openCamera(mgr: CameraManager, id: String) {
        val h = handler ?: return
        val target = pipe?.cameraSurface ?: return
        val gen = generation
        runFeature(Unit) {
            mgr.openCamera(id, object : CameraDevice.StateCallback() {
                override fun onOpened(camera: CameraDevice) {
                    if (gen != generation) {
                        runFeature(Unit) { camera.close() }
                        return
                    }
                    device = camera
                    startSession(camera, target, h, gen)
                }

                override fun onDisconnected(camera: CameraDevice) {
                    runFeature(Unit) { camera.close() }
                    if (gen == generation) device = null
                }

                override fun onError(camera: CameraDevice, error: Int) {
                    Log.w(TAG, "camera error=$error")
                    runFeature(Unit) { camera.close() }
                    if (gen == generation) device = null
                }
            }, h)
        }
    }

    @Suppress("DEPRECATION") // createCaptureSession(List<Surface>, ...) fits minSdk 26.
    private fun startSession(camera: CameraDevice, target: Surface, h: Handler, gen: Int) {
        runFeature(Unit) {
            camera.createCaptureSession(
                listOf(target),
                object : CameraCaptureSession.StateCallback() {
                    override fun onConfigured(s: CameraCaptureSession) {
                        if (gen != generation) {
                            runFeature(Unit) { s.close() }
                            return
                        }
                        session = s
                        runFeature(Unit) {
                            val req = camera.createCaptureRequest(CameraDevice.TEMPLATE_RECORD)
                            req.addTarget(target)
                            tune(camera.id, req)
                            s.setRepeatingRequest(req.build(), null, h)
                        }
                    }

                    override fun onConfigureFailed(s: CameraCaptureSession) {
                        Log.w(TAG, "session configure failed")
                    }
                },
                h,
            )
        }
    }

    /** AF + a fps range that will not crawl indoors; each vetted like ChatCapture. */
    private fun tune(id: String, req: CaptureRequest.Builder) {
        runFeature(Unit) {
            val chars = app.getSystemService(CameraManager::class.java)
                ?.getCameraCharacteristics(id) ?: return@runFeature
            val afModes = chars.get(CameraCharacteristics.CONTROL_AF_AVAILABLE_MODES) ?: intArrayOf()
            if (CameraMetadata.CONTROL_AF_MODE_CONTINUOUS_VIDEO in afModes) {
                req.set(CaptureRequest.CONTROL_AF_MODE, CameraMetadata.CONTROL_AF_MODE_CONTINUOUS_VIDEO)
            }
            val range = chars.get(CameraCharacteristics.CONTROL_AE_AVAILABLE_TARGET_FPS_RANGES)
                ?.filter { it.upper >= fps.coerceAtMost(24) }
                ?.minByOrNull { (it.upper - fps).let { d -> d * d } * 100 + (it.upper - it.lower) }
            if (range != null) req.set(CaptureRequest.CONTROL_AE_TARGET_FPS_RANGE, Range(range.lower, range.upper))
        }
    }

    private fun closeCamera() {
        val s = session
        val d = device
        session = null
        device = null
        runFeature(Unit) { s?.close() }
        runFeature(Unit) { d?.close() }
    }

    private fun pick(mgr: CameraManager, front: Boolean): String? = runFeature(null) {
        val want = if (front) CameraMetadata.LENS_FACING_FRONT else CameraMetadata.LENS_FACING_BACK
        mgr.cameraIdList.firstOrNull { id ->
            mgr.getCameraCharacteristics(id).get(CameraCharacteristics.LENS_FACING) == want
        }
    }

    private fun sensorOrientation(mgr: CameraManager, id: String): Int = runFeature(90) {
        mgr.getCameraCharacteristics(id).get(CameraCharacteristics.SENSOR_ORIENTATION) ?: 90
    }

    private companion object {
        const val TAG = "XaniSnapCap"

        /** First-processed-frame deadline; includes Camera Kit native engine load. */
        const val FrameWaitMs = 5000L
    }
}
