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
import app.xani.core.lens.LensController
import app.xani.core.lens.snap.SnapBeauty
import app.xani.core.lens.snap.SnapBeautyPipe
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import livekit.org.webrtc.CapturerObserver
import livekit.org.webrtc.SurfaceTextureHelper
import livekit.org.webrtc.VideoCapturer

/**
 * LiveKit camera capturer with Snap Camera Kit between the sensor and the
 * track: Camera2 renders into the pipe's input, Camera Kit applies the beauty
 * lens, and the processed upright frames land on LiveKit's
 * [SurfaceTextureHelper] — from there the existing [LensRtcProcessor] runs
 * exactly as with the stock capturer (geometry, Looks, background), minus the
 * in-house beauty stage and the mirror flip, which the processor gates off via
 * [LensRtcProcessor.snapSource]. The outgoing track's frames are therefore
 * Camera Kit's output; nothing raw reaches the wire while this capturer runs.
 *
 * A custom capturer because LiveKit's `track.switchCamera()` and stock
 * CameraCapturer cannot host a foreign Surface in the middle; [switchTo] is
 * the replacement flip path (LiveKitRoom calls it).
 *
 * [startCapture] throws when the pipe cannot open, so publishCamera's
 * runFeature sees the failure, disposes the track and retries — by then
 * [SnapBeauty.shouldUse] is false and the retry takes the stock capturer and
 * the in-house beauty path. A pipe that opens but never delivers (or reports
 * an error later) calls [onFallback] once; the room republishes with the
 * stock capturer. The broadcast never stays black.
 */
internal class SnapCameraCapturer(
    context: Context,
    initialFront: Boolean,
    /** Live lens state; only its mirror flag is read here (input option). */
    private val controller: LensController,
    /** Camera Kit gave up after capture started: the room must republish in-house. */
    private val onFallback: () -> Unit,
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
    private var mirrorScope: CoroutineScope? = null
    private var captureW = 1280
    private var captureH = 720
    private var fps = 30

    // Bumped on every stop/switch; a stale async onOpened must release the
    // device instead of racing the new owner (same pattern as ChatCapture).
    @Volatile private var generation = 0

    /** True once Camera Kit delivered a processed frame; the watchdog reads it. */
    @Volatile private var framed = false

    /** The camera HAL completed a capture into the pipe (Snap's input side is alive). */
    @Volatile private var cameraFramed = false

    @Volatile private var fallbackFired = false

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
        val p = SnapBeautyPipe.open(
            app,
            captureW,
            captureH,
            sensor,
            front,
            SnapBeautyPipe.mirrorFor(front, controller.value.mirror),
            where = "live",
        ) ?: error("camera kit unavailable")
        pipe = p
        p.onFallback = { fallback("pipe verdict") }
        val ht = HandlerThread("snap-cam").also { it.start() }
        thread = ht
        handler = Handler(ht.looper)
        h.setTextureSize(captureH, captureW)
        val out = Surface(h.surfaceTexture)
        outputSurface = out
        p.connectOutput(out)
        h.startListening { frame ->
            if (!framed) {
                framed = true
                SnapBeauty.markFirstFrame("live capturer")
            }
            observer?.onFrameCaptured(frame)
        }
        obs.onCapturerStarted(true)
        Log.i(TAG, "start ${captureW}x$captureH fps=$fps front=$front hal=${halLevel(mgr, id)}")
        openCamera(mgr, id)
        val gen = generation
        watch(gen, 1)
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
        mirrorScope = scope
        scope.launch {
            controller.state.map { it.mirror }.distinctUntilChanged().collect { m ->
                if (gen == generation) pipe?.setMirror(SnapBeautyPipe.mirrorFor(front, m))
            }
        }
    }

    /**
     * Camera capturing into Camera Kit proves nothing about frames coming out
     * the other side. Each check waits [FrameWaitMs]; once the HAL is
     * producing (or after [MaxChecks] regardless) a helper still silent is a
     * Camera Kit timeout — per process — and the room republishes in-house.
     */
    private fun watch(gen: Int, check: Int) {
        handler?.postDelayed({
            if (gen != generation || framed) return@postDelayed
            if (cameraFramed || check >= MaxChecks) {
                SnapBeauty.markTimedOut("live: no processed frame after ${check * FrameWaitMs}ms (camera framed=$cameraFramed)")
                fallback("no frames")
            } else {
                watch(gen, check + 1)
            }
        }, FrameWaitMs)
    }

    private fun fallback(why: String) {
        if (fallbackFired) return
        fallbackFired = true
        Log.w(TAG, "fallback: $why")
        runFeature(Unit) { onFallback() }
    }

    /** LiveKitRoom's flip path: same pipe and track, new sensor. */
    fun switchTo(newFront: Boolean) {
        if (newFront == front) return
        front = newFront
        generation++
        closeCamera()
        val mgr = app.getSystemService(CameraManager::class.java) ?: return
        val id = pick(mgr, newFront) ?: return
        pipe?.reconnectInput(
            captureW,
            captureH,
            sensorOrientation(mgr, id),
            newFront,
            SnapBeautyPipe.mirrorFor(newFront, controller.value.mirror),
        )
        openCamera(mgr, id)
    }

    override fun stopCapture() {
        generation++
        mirrorScope?.cancel()
        mirrorScope = null
        runFeature(Unit) { helper?.stopListening() }
        closeCamera()
        observer?.onCapturerStopped()
    }

    override fun changeCaptureFormat(width: Int, height: Int, framerate: Int) {
        // Fixed format for the broadcast; the encoder adapts bitrate, not size.
    }

    override fun dispose() {
        generation++
        mirrorScope?.cancel()
        mirrorScope = null
        closeCamera()
        pipe?.onFallback = null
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
        cameraFramed = false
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
                            s.setRepeatingRequest(req.build(), frameMark, h)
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

    private val frameMark = object : CameraCaptureSession.CaptureCallback() {
        override fun onCaptureCompleted(
            s: CameraCaptureSession,
            request: CaptureRequest,
            result: android.hardware.camera2.TotalCaptureResult,
        ) {
            if (!cameraFramed) cameraFramed = true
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

    private fun halLevel(mgr: CameraManager, id: String): Int = runFeature(-1) {
        mgr.getCameraCharacteristics(id).get(CameraCharacteristics.INFO_SUPPORTED_HARDWARE_LEVEL) ?: -1
    }

    private companion object {
        const val TAG = "XaniSnapCap"

        /** One watchdog check; includes Camera Kit native engine load on the first. */
        const val FrameWaitMs = 5000L

        /** Checks before a camera that never framed is treated as a Snap timeout anyway. */
        const val MaxChecks = 3
    }
}
