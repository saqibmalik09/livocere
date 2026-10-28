package app.xani.core.lens

import android.content.Context
import android.graphics.Bitmap
import android.graphics.PointF
import android.util.Log
import app.xani.core.isolate.runFeature
import com.google.mediapipe.framework.image.BitmapExtractor
import com.google.mediapipe.framework.image.BitmapImageBuilder
import com.google.mediapipe.framework.image.ByteBufferExtractor
import com.google.mediapipe.framework.image.MPImage
import com.google.mediapipe.tasks.components.containers.NormalizedLandmark
import com.google.mediapipe.tasks.core.BaseOptions
import com.google.mediapipe.tasks.core.Delegate
import com.google.mediapipe.tasks.vision.core.RunningMode
import com.google.mediapipe.tasks.vision.facelandmarker.FaceLandmarker
import com.google.mediapipe.tasks.vision.facelandmarker.FaceLandmarkerResult
import com.google.mediapipe.tasks.vision.imagesegmenter.ImageSegmenter
import com.google.mediapipe.tasks.vision.imagesegmenter.ImageSegmenterResult
import com.google.mlkit.vision.common.InputImage
import com.google.mlkit.vision.face.Face
import com.google.mlkit.vision.face.FaceContour
import com.google.mlkit.vision.face.FaceDetection
import com.google.mlkit.vision.face.FaceDetector
import com.google.mlkit.vision.face.FaceDetectorOptions
import com.google.mlkit.vision.face.FaceLandmark
import com.google.mlkit.vision.segmentation.Segmentation
import com.google.mlkit.vision.segmentation.SegmentationMask
import com.google.mlkit.vision.segmentation.Segmenter
import com.google.mlkit.vision.segmentation.selfie.SelfieSegmenterOptions
import java.util.concurrent.Executor
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.math.abs
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * One tracked face in frame coordinates: u right, v up, both 0..1.
 * Everything the shaders and the sticker pass need, nothing more.
 * [id] is a tracking id stable across frames for the same face (ML Kit's own
 * id, or a nearest-centroid id we assign for MediaPipe, which has none), so
 * the render-rate smoother can match measurements to what it is showing.
 */
internal class FaceInfo(
    val id: Int,
    val cx: Float,
    val cy: Float,
    val rx: Float,
    val ry: Float,
    val eyeL: PointF,
    val eyeR: PointF,
    val nose: PointF,
    val mouth: PointF,
    val chin: PointF,
    val forehead: PointF,
) {
    fun lerp(o: FaceInfo, t: Float): FaceInfo = FaceInfo(
        o.id,
        cx + (o.cx - cx) * t, cy + (o.cy - cy) * t, rx + (o.rx - rx) * t, ry + (o.ry - ry) * t,
        eyeL.lerp(o.eyeL, t), eyeR.lerp(o.eyeR, t), nose.lerp(o.nose, t),
        mouth.lerp(o.mouth, t), chin.lerp(o.chin, t), forehead.lerp(o.forehead, t),
    )

    /** Translate the whole face: used for velocity prediction. */
    fun shift(dx: Float, dy: Float): FaceInfo = FaceInfo(
        id, cx + dx, cy + dy, rx, ry,
        PointF(eyeL.x + dx, eyeL.y + dy), PointF(eyeR.x + dx, eyeR.y + dy),
        PointF(nose.x + dx, nose.y + dy), PointF(mouth.x + dx, mouth.y + dy),
        PointF(chin.x + dx, chin.y + dy), PointF(forehead.x + dx, forehead.y + dy),
    )

    /** Translate and grow/shrink the ellipse for near/far motion. */
    fun predict(dx: Float, dy: Float, drx: Float, dry: Float): FaceInfo = FaceInfo(
        id,
        cx + dx, cy + dy,
        (rx + drx).coerceIn(0.02f, 0.9f),
        (ry + dry).coerceIn(0.02f, 0.9f),
        PointF(eyeL.x + dx, eyeL.y + dy), PointF(eyeR.x + dx, eyeR.y + dy),
        PointF(nose.x + dx, nose.y + dy), PointF(mouth.x + dx, mouth.y + dy),
        PointF(chin.x + dx, chin.y + dy), PointF(forehead.x + dx, forehead.y + dy),
    )

    private fun PointF.lerp(o: PointF, t: Float) = PointF(x + (o.x - x) * t, y + (o.y - y) * t)
}

/**
 * Result of one face-tracking round. Published independently of
 * segmentation so a slow background round never withholds a fresh face
 * position from the render-rate smoother.
 */
internal class FaceResult(
    val faces: List<FaceInfo>,
    val serial: Long,
    /** Wall time the source frame was captured (at glReadPixels, not PBO map) — for lead / age. */
    val captureNs: Long,
    /** Personal skin Cb/Cr (0..1) from cheek/forehead patches; NaN if unknown. */
    val skinCb: Float = Float.NaN,
    val skinCr: Float = Float.NaN,
) {
    val hasSkinRef: Boolean get() = skinCb.isFinite() && skinCr.isFinite()
}

/** Result of one segmentation round. `seg` is a row-major 8-bit person mask, row 0 at the TOP. */
internal class SegResult(
    val seg: ByteArray,
    val segW: Int,
    val segH: Int,
    val serial: Long,
    val captureNs: Long,
)

/**
 * Result of one semantic (multiclass) segmentation round for the glam gates:
 * `cls` is a row-major class-index byte per pixel, row 0 at the TOP — raw
 * `selfie_multiclass_256x256` output (0 background, 1 hair, 2 body-skin,
 * 3 face-skin, 4 clothes, 5 accessories), left unmapped here so the GL
 * thread does the (skin, hair) byte packing once per round, not per pixel
 * of the publishing thread's own work.
 */
internal class SemResult(
    val cls: ByteArray,
    val semW: Int,
    val semH: Int,
    val serial: Long,
    val captureNs: Long,
)

/**
 * Face tracking (MediaPipe Face Landmarker by default, ML Kit as the
 * automatic fallback) + ML Kit selfie segmentation on a small RGBA readback
 * of the frame. Face and segmentation are independent in-flight rounds —
 * each has its own busy flag and publishes its own result the instant it
 * finishes, so a slow segmentation pass never delays a fresh face position
 * reaching the render-rate smoother. Results are published through volatiles
 * and picked up by the GL thread on its next frame — no cross-thread GL.
 *
 * Beauty alone uses a landmarks-only detector (no contours): contours are
 * expensive and were paid for every beauty frame while the beauty mask only
 * used the AABB. Contours (ML Kit fallback path only — MediaPipe always
 * returns full 478-point geometry) turn on when masks/warp need
 * forehead/oval points.
 *
 * Skin-tone reference is sampled on the detector's own thread from
 * cheek/forehead patches so the same-frame GPU body mask stays tight on this
 * person and does not brighten walls or clothes. The detector itself stays
 * fast/lean — lag-free beauty comes from the GPU skin pass, not from slower
 * ML.
 */
internal class LensAnalyzer(context: Context) {
    private val context = context.applicationContext

    @Volatile var latestFaces: FaceResult? = null
        private set

    @Volatile var latestSeg: SegResult? = null
        private set

    @Volatile var latestSem: SemResult? = null
        private set

    private val busyFace = AtomicBoolean(false)
    private val busySeg = AtomicBoolean(false)
    private val busySem = AtomicBoolean(false)
    private val faceSerial = AtomicInteger(0)
    private val acceptedFaceSerial = AtomicLong(0)
    private val segSerial = AtomicInteger(0)
    private val acceptedSegSerial = AtomicLong(0)
    private val semSerial = AtomicInteger(0)
    private val acceptedSemSerial = AtomicLong(0)
    private val staleFace = AtomicInteger(0)
    private val staleSeg = AtomicInteger(0)
    private val staleSem = AtomicInteger(0)
    private val executor: Executor = Executors.newSingleThreadExecutor { r -> Thread(r, "lens-ml").apply { isDaemon = true } }
    /**
     * Model load + GPU-delegate build. MUST stay off [executor]: ML Kit's
     * success/failure callbacks also land there, and a multi-tens-of-seconds
     * MediaPipe build on the same queue wedges every in-flight ML Kit result
     * behind it — busyFace stuck, detectHz=0 for the whole build, then a
     * 48-second-stale first face result (seen live on go-live).
     */
    private val buildExecutor: Executor = Executors.newSingleThreadExecutor { r -> Thread(r, "lens-ml-build").apply { isDaemon = true } }
    private var faceFast: FaceDetector? = null
    private var faceFull: FaceDetector? = null
    private var segmenter: Segmenter? = null
    @Volatile private var faceLandmarker: FaceLandmarker? = null
    @Volatile private var imageSegmenter: ImageSegmenter? = null
    /** One async build in flight per model, ever — see [buildFaceAsync]. */
    private val faceBuilding = AtomicBoolean(false)
    private val semBuilding = AtomicBoolean(false)
    /**
     * Consecutive MediaPipe results whose age exceeds [SlowAgeMs]. A healthy
     * GPU landmarker stays under ~100 ms; this chip was publishing at
     * 350–600 ms / 3 Hz and the beauty hold kept dropping. Eight in a row
     * benches MediaPipe for the session — ML Kit on CPU is faster here and
     * frees the GPU for the beauty shaders (render fps was stuck at ~10).
     */
    private val slowHits = AtomicInteger(0)
    /** EMA of MediaPipe result age in ms; written only on MediaPipe's callback thread. */
    @Volatile private var slowAvgMs = 0f
    /**
     * Consecutive stalled rounds with zero results. A healthy model never
     * stalls twice in a row; a zombie GPU delegate (loads, accepts frames,
     * never answers — seen live: detectHz=0.0 for 14 s while render fps fell
     * to 4 and the phone heated until it froze) stalls every round while its
     * internal queue keeps the GPU saturated. Three in a row benches the
     * model for the session: face falls back to ML Kit (CPU), semantic falls
     * back to the glam colour-heuristic gates.
     */
    private val faceStalls = AtomicInteger(0)
    private val semStalls = AtomicInteger(0)
    @Volatile private var mpUnavailable = false
    @Volatile private var semUnavailable = false
    @Volatile private var released = false

    // Only one MediaPipe (or ML Kit face) call is ever in flight — guarded by
    // busyFace — so these are safe to read in the result/error callback
    // without a map; @Volatile for cross-thread visibility (MediaPipe calls
    // back on its own internal thread, not the submitting GL thread).
    @Volatile private var pendingFaceSerial = 0L
    @Volatile private var pendingFaceCaptureNs = 0L
    private var lastMpTsMs = 0L
    private var busyFaceSinceNs = 0L

    // Same cross-thread contract as the face fields above: one call ever in
    // flight (guarded by busySem), so these are safe without a map.
    @Volatile private var pendingSemSerial = 0L
    @Volatile private var pendingSemCaptureNs = 0L
    private var lastSemTsMs = 0L
    private var busySemSinceNs = 0L

    /** Nearest-centroid id assignment: MediaPipe has no built-in tracking id. */
    private val mpTracks = HashMap<Int, PointF>()
    private var nextMpId = 0

    /** Last good personal skin ref — survives brief face misses. */
    private var holdSkinCb = Float.NaN
    private var holdSkinCr = Float.NaN
    val isFaceBusy: Boolean get() = busyFace.get()
    val isSegBusy: Boolean get() = busySeg.get()
    val isSemBusy: Boolean get() = busySem.get()
    val isBusy: Boolean get() = isFaceBusy || isSegBusy || isSemBusy
    /** Completions skipped because a newer serial was already published. */
    val staleDrops: Int get() = staleFace.get() + staleSeg.get() + staleSem.get()

    /**
     * Kick the model load + GPU delegate build ahead of the first frame that
     * needs a face — on the analyzer's OWN thread, never the caller's. The
     * build is multi-second on a weak chip, and running it on the GL thread
     * (as this once did) blocked `updateTexImage` for its whole duration: the
     * camera's buffer queue filled, the HAL stalled behind it, and the entire
     * phone froze while the viewfinder watchdog benched the engine as black.
     * MediaPipe doesn't need our EGL context — input is CPU bitmaps — so the
     * delegate builds its own standalone GL environment on `lens-ml`.
     * No-op once built, or if ML Kit is already the active engine.
     */
    fun prewarmFace() {
        if (LensTracking.engine == LensTracking.Engine.MediaPipe) buildFaceAsync()
    }

    /**
     * Same reasoning as [prewarmFace], for the semantic (hair/skin) model.
     * Only called by the pipeline when device caps allow the semantic pass,
     * so Low-tier devices never build it at all.
     */
    fun prewarmSem() {
        buildSemAsync()
    }

    /** Forget the last result — camera flipped or the host tore the session down. */
    fun dropLatest() {
        latestFaces = null
        latestSeg = null
        latestSem = null
        holdSkinCb = Float.NaN
        holdSkinCr = Float.NaN
        mpTracks.clear()
    }

    /**
     * Analyse [bitmap] (upright, row 0 top) for faces. The bitmap is read
     * until the result/error callback fires — the caller must not reuse it
     * while [isFaceBusy]. [contours] only matters for the ML Kit fallback
     * path; MediaPipe always returns full landmark geometry.
     */
    fun submitFace(bitmap: Bitmap, contours: Boolean, captureNs: Long): Boolean {
        if (released) return false
        if (busyFace.get() && System.nanoTime() - busyFaceSinceNs > FaceStallNs) {
            // MediaPipe/ML Kit never called back for a full second-plus —
            // a dropped live-stream frame must not freeze tracking for the
            // rest of the session. Treat it as a miss and try again — unless
            // it keeps happening: see [faceStalls].
            busyFace.set(false)
            if (LensTracking.engine == LensTracking.Engine.MediaPipe &&
                faceStalls.incrementAndGet() >= MaxModelStalls
            ) {
                mpUnavailable = true
                LensTracking.demoteToMlKit("no result after $MaxModelStalls stalled rounds")
                val lm = faceLandmarker
                faceLandmarker = null
                // Close off this thread: closing a hung graph can block.
                if (lm != null) executor.execute { runFeature(Unit) { lm.close() } }
            }
        }
        if (!busyFace.compareAndSet(false, true)) return false
        busyFaceSinceNs = System.nanoTime()
        val accepted = when (LensTracking.engine) {
            LensTracking.Engine.MediaPipe -> submitFaceMediaPipe(bitmap, contours, captureNs)
            LensTracking.Engine.MlKit -> submitFaceMlKit(bitmap, contours, captureNs)
        }
        if (!accepted) busyFace.set(false)
        return accepted
    }

    /**
     * Analyse [bitmap] for the person-segmentation mask. Independent busy
     * flag from [submitFace] — segmentation's own cadence never gates face.
     */
    fun submitSeg(bitmap: Bitmap, captureNs: Long): Boolean {
        if (released) return false
        if (!busySeg.compareAndSet(false, true)) return false
        val image = runFeature(null) { InputImage.fromBitmap(bitmap, 0) }
        if (image == null) {
            busySeg.set(false)
            return false
        }
        val id = segSerial.incrementAndGet().toLong()
            val s = segmenter ?: buildSegmenter().also { segmenter = it }
            s.process(image)
                .addOnSuccessListener(executor) { mask ->
                    runFeature(Unit) {
                        val bytes = toBytes(mask)
                    publishSeg(bytes, mask.width, mask.height, id, captureNs)
                }
                busySeg.set(false)
            }
            .addOnFailureListener(executor) { busySeg.set(false) }
        return true
    }

    /**
     * Analyse [bitmap] for the semantic (hair / body-skin / face-skin) mask
     * that drives the glam whitening gates. Independent busy flag — never
     * gates face or the binary background segmenter. False (never submitted)
     * once the model has failed to load on both delegates this session, so
     * the caller's fallback (Part 1 shader gates) stays in effect forever,
     * never a crash from a missing/corrupt bundled asset.
     */
    fun submitSem(bitmap: Bitmap, captureNs: Long): Boolean {
        if (released || semUnavailable) return false
        // Named distinctly from the [segmenter] field (the ML Kit binary
        // person segmenter) — different model, different type, same class.
        val imgSeg = ensureImageSegmenter() ?: return false
        if (busySem.get() && System.nanoTime() - busySemSinceNs > FaceStallNs) {
            // Same dropped-live-stream-frame recovery as submitFace: never a
            // permanent stall just because one round's callback never fired —
            // and the same zombie bench after [MaxModelStalls] in a row.
            busySem.set(false)
            if (semStalls.incrementAndGet() >= MaxModelStalls) {
                semUnavailable = true
                Log.w("XaniLens", "semantic segmenter never returns ($MaxModelStalls stalled rounds); benched, glam keeps its colour-heuristic gates")
                val seg = imageSegmenter
                imageSegmenter = null
                if (seg != null) executor.execute { runFeature(Unit) { seg.close() } }
                return false
            }
        }
        if (!busySem.compareAndSet(false, true)) return false
        busySemSinceNs = System.nanoTime()
        var tsMs = captureNs / 1_000_000L
        if (tsMs <= lastSemTsMs) tsMs = lastSemTsMs + 1
        lastSemTsMs = tsMs
        pendingSemSerial = semSerial.incrementAndGet().toLong()
        pendingSemCaptureNs = captureNs
        val image = runFeature(null) { BitmapImageBuilder(bitmap).build() }
        if (image == null) {
            busySem.set(false)
            return false
        }
        val ok = runFeature(false) {
            imgSeg.segmentAsync(image, tsMs)
            true
        }
        if (!ok) busySem.set(false)
        return ok
    }

    /**
     * Pipeline-level kill switch: the render loop measured sustained frame
     * stalls while this model was building or running — on a weak GPU the
     * 256px multiclass segmenter can starve the whole device (camera,
     * compositor, input). Bench it for the session and free the GPU; glam
     * keeps its colour-heuristic gates, exactly like the load-failure path.
     */
    fun benchSem(reason: String) {
        if (semUnavailable) return
        semUnavailable = true
        Log.w("XaniLens", "semantic segmenter benched: $reason")
        val seg = imageSegmenter
        imageSegmenter = null
        // Close off the caller's thread: closing a wedged graph can block.
        if (seg != null) buildExecutor.execute { runFeature(Unit) { seg.close() } }
        busySem.set(false)
    }

    fun release() {
        released = true
        runFeature(Unit) { faceFast?.close() }
        runFeature(Unit) { faceFull?.close() }
        runFeature(Unit) { segmenter?.close() }
        releaseFaceLandmarker()
        releaseImageSegmenter()
        faceFast = null
        faceFull = null
        segmenter = null
        holdSkinCb = Float.NaN
        holdSkinCr = Float.NaN
        mpTracks.clear()
    }

    // ─── MediaPipe face path (default) ───────────────────────────────────────

    private fun submitFaceMediaPipe(bitmap: Bitmap, contours: Boolean, captureNs: Long): Boolean {
        val landmarker = ensureFaceLandmarker() ?: return submitFaceMlKit(bitmap, contours, captureNs)
        var tsMs = captureNs / 1_000_000L
        if (tsMs <= lastMpTsMs) tsMs = lastMpTsMs + 1
        lastMpTsMs = tsMs
        pendingFaceSerial = faceSerial.incrementAndGet().toLong()
        pendingFaceCaptureNs = captureNs
        val image = runFeature(null) { BitmapImageBuilder(bitmap).build() }
        if (image == null) return false
        val ok = runFeature(false) {
            landmarker.detectAsync(image, tsMs)
            true
        }
        if (!ok) {
            LensTracking.demoteToMlKit("detectAsync threw")
            releaseFaceLandmarker()
            return submitFaceMlKit(bitmap, contours, captureNs)
        }
        return true
    }

    /**
     * The built landmarker, or null while it is still building (the caller's
     * ML Kit fallback covers those rounds). NEVER builds on the calling
     * thread: the GL thread reaches here through [submitFaceMediaPipe], and a
     * multi-second model build there starves `updateTexImage` — black
     * viewfinder, stalled camera HAL, frozen phone.
     */
    private fun ensureFaceLandmarker(): FaceLandmarker? {
        faceLandmarker?.let { return it }
        buildFaceAsync()
        return null
    }

    private fun buildFaceAsync() {
        if (faceLandmarker != null || mpUnavailable || released) return
        if (!faceBuilding.compareAndSet(false, true)) return
        buildExecutor.execute {
            runFeature(Unit) {
                // GPU delegate can fail on devices without the right GL/driver
                // support — retry once on CPU before giving up for the session.
                val built = runFeature(null) { buildFaceLandmarker(Delegate.GPU) }
                    ?: runFeature(null) { buildFaceLandmarker(Delegate.CPU) }
                when {
                    built == null -> {
                        mpUnavailable = true
                        LensTracking.demoteToMlKit("init failed (GPU and CPU delegate)")
                    }
                    released -> runFeature(Unit) { built.close() }
                    else -> {
                        faceLandmarker = built
                        Log.i("XaniLens", "face landmarker ready")
                    }
                }
            }
            faceBuilding.set(false)
        }
    }

    private fun buildFaceLandmarker(delegate: Delegate): FaceLandmarker {
        val base = BaseOptions.builder()
            .setModelAssetPath(MpModelAsset)
            .setDelegate(delegate)
            .build()
        val options = FaceLandmarker.FaceLandmarkerOptions.builder()
            .setBaseOptions(base)
            .setRunningMode(RunningMode.LIVE_STREAM)
            .setNumFaces(3)
            .setMinFaceDetectionConfidence(0.5f)
            .setMinTrackingConfidence(0.5f)
            .setMinFacePresenceConfidence(0.5f)
            .setResultListener(::onMpResult)
            .setErrorListener(::onMpError)
            .build()
        return FaceLandmarker.createFromOptions(context, options)
    }

    private fun releaseFaceLandmarker() {
        val lm = faceLandmarker
        faceLandmarker = null
        if (lm != null) runFeature(Unit) { lm.close() }
    }

    private fun onMpResult(result: FaceLandmarkerResult, input: MPImage) {
        faceStalls.set(0)
        val serial = pendingFaceSerial
        // A result that took >2 s is from a readback that sat behind a
        // multi-second model build (or a GPU stall). Publishing it with its
        // original captureNs makes ageMs read in the tens of thousands and
        // the smoother's lead prediction go wild — stamp "now" instead.
        var captureNs = pendingFaceCaptureNs
        val ageNs = System.nanoTime() - captureNs
        if (ageNs > StaleResultNs) captureNs = System.nanoTime()
        // Chronically slow MediaPipe keeps beauty a half-second behind the
        // face. Judge the running AVERAGE age over a warm-up window — on the
        // reported chip rounds straddled 340–520 ms, so a "consecutive over
        // threshold" rule never fired while ML Kit (160–290 ms, 5–7 Hz) was
        // plainly the better tracker. Bench MediaPipe for the session.
        if (ageNs < StaleResultNs) {
            val ageMs = ageNs / 1_000_000f
            slowAvgMs = if (slowAvgMs <= 0f) ageMs else slowAvgMs + (ageMs - slowAvgMs) * 0.2f
            if (slowHits.incrementAndGet() >= MaxSlowHits && slowAvgMs > SlowAgeNs / 1_000_000f) {
                mpUnavailable = true
                LensTracking.demoteToMlKit("slow (avg ${slowAvgMs.toInt()}ms > ${SlowAgeNs / 1_000_000}ms)")
                val lm = faceLandmarker
                faceLandmarker = null
                if (lm != null) buildExecutor.execute { runFeature(Unit) { lm.close() } }
            }
        }
        runFeature(Unit) {
            val landmarksPerFace = result.faceLandmarks()
            val ids = matchMpIds(landmarksPerFace.map(::faceCenterMp))
            val faceOut = landmarksPerFace.mapIndexed { i, lm -> toInfoMediaPipe(lm, ids[i]) }
            var skinCb = Float.NaN
            var skinCr = Float.NaN
            val primary = faceOut.firstOrNull()
            if (primary != null) {
                val bmp = runFeature(null) { BitmapExtractor.extract(input) }
                if (bmp != null) {
                    val ref = sampleSkinRef(bmp, primary)
                    if (ref != null) {
                        skinCb = ref[0]
                        skinCr = ref[1]
                    }
                }
            }
            publishFace(faceOut, serial, captureNs, skinCb, skinCr)
        }
        busyFace.set(false)
    }

    private fun onMpError(error: RuntimeException) {
        // Runs on MediaPipe's own callback thread, not the GL thread that
        // created the landmarker — close() belongs on that thread (see
        // submitFaceMediaPipe's catch), so just demote and stop using it.
        // LensTracking.engine flips here, so ensureFaceLandmarker() is never
        // reached again this session; release() closes it at teardown.
        Log.w("XaniLens", "MediaPipe face detection error: ${error.message}")
        mpUnavailable = true
        LensTracking.demoteToMlKit("inference error: ${error.message}")
        busyFace.set(false)
    }

    // ─── semantic multiclass segmentation (hair / skin for glam) ────────────

    /**
     * The built segmenter, or null while it is still building — the round is
     * simply skipped and glam keeps its colour-heuristic gates meanwhile.
     * Same no-inline-build contract as [ensureFaceLandmarker], and no ML Kit
     * fallback: there is no equivalent model there, so permanent failure just
     * means the Part 1 gates stay in effect, never a crash.
     */
    private fun ensureImageSegmenter(): ImageSegmenter? {
        imageSegmenter?.let { return it }
        buildSemAsync()
        return null
    }

    private fun buildSemAsync() {
        if (imageSegmenter != null || semUnavailable || released) return
        if (!semBuilding.compareAndSet(false, true)) return
        buildExecutor.execute {
            runFeature(Unit) {
                val built = runFeature(null) { buildImageSegmenter(Delegate.GPU) }
                    ?: runFeature(null) { buildImageSegmenter(Delegate.CPU) }
                when {
                    built == null -> {
                        semUnavailable = true
                        Log.w("XaniLens", "Semantic segmenter unavailable (GPU and CPU delegate); glam keeps its colour-heuristic gates")
                    }
                    released -> runFeature(Unit) { built.close() }
                    else -> {
                        imageSegmenter = built
                        Log.i("XaniLens", "semantic segmenter ready")
                    }
                }
            }
            semBuilding.set(false)
        }
    }

    private fun buildImageSegmenter(delegate: Delegate): ImageSegmenter {
        val base = BaseOptions.builder()
            .setModelAssetPath(MpSemAsset)
            .setDelegate(delegate)
            .build()
        val options = ImageSegmenter.ImageSegmenterOptions.builder()
            .setBaseOptions(base)
            .setRunningMode(RunningMode.LIVE_STREAM)
            .setOutputCategoryMask(true)
            .setOutputConfidenceMasks(false)
            .setResultListener(::onSemResult)
            .setErrorListener(::onSemError)
            .build()
        return ImageSegmenter.createFromOptions(context, options)
    }

    private fun releaseImageSegmenter() {
        val seg = imageSegmenter
        imageSegmenter = null
        if (seg != null) runFeature(Unit) { seg.close() }
    }

    private fun onSemResult(result: ImageSegmenterResult, input: MPImage) {
        semStalls.set(0)
        val serial = pendingSemSerial
        val captureNs = pendingSemCaptureNs
        runFeature(Unit) {
            val mask = result.categoryMask().orElse(null)
            if (mask != null) {
                val buf = ByteBufferExtractor.extract(mask)
                buf.rewind()
                val n = mask.width * mask.height
                if (buf.remaining() >= n) {
                    val cls = ByteArray(n)
                    buf.get(cls, 0, n)
                    publishSem(cls, mask.width, mask.height, serial, captureNs)
                }
            }
        }
        busySem.set(false)
    }

    private fun onSemError(error: RuntimeException) {
        // Same thread caveat as onMpError: demote permanently rather than
        // retry a detector that just threw, and never touch faceLandmarker's
        // own unavailable flag — the two models fail independently.
        Log.w("XaniLens", "Semantic segmenter error: ${error.message}")
        semUnavailable = true
        busySem.set(false)
    }

    private fun faceCenterMp(lm: List<NormalizedLandmark>): PointF {
        var minX = 1f
        var maxX = 0f
        var minY = 1f
        var maxY = 0f
        for (p in lm) {
            val x = p.x()
            val y = 1f - p.y()
            if (x < minX) minX = x
            if (x > maxX) maxX = x
            if (y < minY) minY = y
            if (y > maxY) maxY = y
        }
        return PointF((minX + maxX) * 0.5f, (minY + maxY) * 0.5f)
    }

    /** Nearest-centroid match to the previous round's ids; new/lost faces get a fresh/dropped id. */
    private fun matchMpIds(centers: List<PointF>): List<Int> {
        val consumed = HashSet<Int>()
        val ids = IntArray(centers.size)
        for ((ci, c) in centers.withIndex()) {
            var bestId = -1
            var bestDist = 0.3f
            for ((id, prev) in mpTracks) {
                if (id in consumed) continue
                val d = hypot(c.x - prev.x, c.y - prev.y)
                if (d < bestDist) {
                    bestDist = d
                    bestId = id
                }
            }
            val id = if (bestId >= 0) bestId else nextMpId++
            consumed.add(id)
            ids[ci] = id
        }
        mpTracks.clear()
        for ((ci, c) in centers.withIndex()) mpTracks[ids[ci]] = c
        return ids.toList()
    }

    /**
     * Ellipse from the full 478-point extent (MediaPipe's contour oval
     * equivalent); eyes/nose/mouth/chin/forehead from the canonical
     * landmark indices used throughout MediaPipe's own face-effects samples.
     * v-flipped to this pipeline's u-right/v-up convention.
     */
    private fun toInfoMediaPipe(lm: List<NormalizedLandmark>, id: Int): FaceInfo {
        fun n(i: Int): PointF {
            val p = lm[i]
            return PointF(p.x(), 1f - p.y())
        }
        val forehead = n(10)
        val chin = n(152)
        val nose = n(1)
        val mouth = n(17)
        val eyeLOuter = n(33)
        val eyeLInner = n(133)
        val eyeL = PointF((eyeLOuter.x + eyeLInner.x) * 0.5f, (eyeLOuter.y + eyeLInner.y) * 0.5f)
        val eyeROuter = n(362)
        val eyeRInner = n(263)
        val eyeR = PointF((eyeROuter.x + eyeRInner.x) * 0.5f, (eyeROuter.y + eyeRInner.y) * 0.5f)

        var minX = 1f
        var maxX = 0f
        var minY = 1f
        var maxY = 0f
        for (p in lm) {
            val x = p.x()
            val y = 1f - p.y()
            if (x < minX) minX = x
            if (x > maxX) maxX = x
            if (y < minY) minY = y
            if (y > maxY) maxY = y
        }

        return FaceInfo(
            id = id,
            cx = ((minX + maxX) * 0.5f).coerceIn(0.05f, 0.95f),
            cy = ((minY + maxY) * 0.5f).coerceIn(0.05f, 0.95f),
            rx = ((maxX - minX) * 0.50f).coerceIn(0.06f, 0.42f),
            ry = ((maxY - minY) * 0.50f).coerceIn(0.06f, 0.55f),
            eyeL = eyeL,
            eyeR = eyeR,
            nose = nose,
            mouth = mouth,
            chin = chin,
            forehead = forehead,
        )
    }

    // ─── ML Kit face path (automatic fallback) ───────────────────────────────

    private fun submitFaceMlKit(bitmap: Bitmap, contours: Boolean, captureNs: Long): Boolean {
        val image = runFeature(null) { InputImage.fromBitmap(bitmap, 0) }
        if (image == null) return false
        val id = faceSerial.incrementAndGet().toLong()
        val det = if (contours) {
            faceFull ?: buildFaces(contours = true).also { faceFull = it }
        } else {
            faceFast ?: buildFaces(contours = false).also { faceFast = it }
        }
        val w = bitmap.width
        val h = bitmap.height
        det.process(image)
            .addOnSuccessListener(executor) { list ->
                runFeature(Unit) {
                    val faceOut = list.take(3).mapIndexed { i, f -> toInfo(f, i, w, h) }
                    var skinCb = Float.NaN
                    var skinCr = Float.NaN
                    val primary = faceOut.firstOrNull()
                    if (primary != null) {
                        val ref = sampleSkinRef(bitmap, primary)
                        if (ref != null) {
                            skinCb = ref[0]
                            skinCr = ref[1]
                        }
                    }
                    publishFace(faceOut, id, captureNs, skinCb, skinCr)
                }
                busyFace.set(false)
            }
            .addOnFailureListener(executor) { busyFace.set(false) }
        return true
    }

    private fun buildFaces(contours: Boolean): FaceDetector = FaceDetection.getClient(
        FaceDetectorOptions.Builder()
            .setPerformanceMode(FaceDetectorOptions.PERFORMANCE_MODE_FAST)
            .setContourMode(
                if (contours) FaceDetectorOptions.CONTOUR_MODE_ALL
                else FaceDetectorOptions.CONTOUR_MODE_NONE,
            )
            .setLandmarkMode(FaceDetectorOptions.LANDMARK_MODE_ALL)
            .setClassificationMode(FaceDetectorOptions.CLASSIFICATION_MODE_NONE)
            // Slightly smaller min face: mid-shot / arm's-length live still tracks.
            .setMinFaceSize(0.08f)
            .enableTracking()
            .build(),
    )

    /**
     * Whole-face ellipse from landmarks (and contour oval when present), not
     * the inflated AABB that spilled beauty onto hair and walls. Forehead→chin
     * sets vertical coverage so the mask is the face, not a cheek blotch.
     */
    private fun toInfo(face: Face, index: Int, w: Int, h: Int): FaceInfo {
        fun n(p: PointF): PointF = PointF(p.x / w, 1f - p.y / h)
        val box = face.boundingBox
        val oval = face.getContour(FaceContour.FACE)?.points
        val forehead = oval?.getOrNull(0)?.let(::n)
            ?: PointF(box.exactCenterX() / w, 1f - (box.top + box.height() * 0.08f) / h)
        val chin = oval?.getOrNull(18)?.let(::n)
            ?: PointF(box.exactCenterX() / w, 1f - box.bottom.toFloat() / h)
        val eyeL = (face.getLandmark(FaceLandmark.LEFT_EYE)?.position ?: centroid(face.getContour(FaceContour.LEFT_EYE)?.points))
            ?.let(::n) ?: PointF(box.left + box.width() * 0.32f, box.top + box.height() * 0.4f).let(::n)
        val eyeR = (face.getLandmark(FaceLandmark.RIGHT_EYE)?.position ?: centroid(face.getContour(FaceContour.RIGHT_EYE)?.points))
            ?.let(::n) ?: PointF(box.left + box.width() * 0.68f, box.top + box.height() * 0.4f).let(::n)
        val nose = (face.getLandmark(FaceLandmark.NOSE_BASE)?.position ?: centroid(face.getContour(FaceContour.NOSE_BOTTOM)?.points))
            ?.let(::n) ?: PointF(box.exactCenterX(), box.top + box.height() * 0.6f).let(::n)
        val mouth = (face.getLandmark(FaceLandmark.MOUTH_BOTTOM)?.position ?: centroid(face.getContour(FaceContour.UPPER_LIP_TOP)?.points))
            ?.let(::n) ?: PointF(box.exactCenterX(), box.top + box.height() * 0.78f).let(::n)

        val eyeMidX = (eyeL.x + eyeR.x) * 0.5f
        val eyeMidY = (eyeL.y + eyeR.y) * 0.5f
        val ie = hypot(eyeL.x - eyeR.x, eyeL.y - eyeR.y).coerceAtLeast(0.04f)
        var cx: Float
        var cy: Float
        var rx: Float
        var ry: Float
        // When the oval is present (masks / warp), hull extents are the face,
        // not an inflated AABB. Beauty-only has no contour — landmarks below.
        if (oval != null && oval.size >= 8) {
            var minX = 1f
            var maxX = 0f
            var minY = 1f
            var maxY = 0f
            for (p in oval) {
                val q = n(p)
                minX = min(minX, q.x)
                maxX = max(maxX, q.x)
                minY = min(minY, q.y)
                maxY = max(maxY, q.y)
            }
            cx = ((minX + maxX) * 0.5f).coerceIn(0.05f, 0.95f)
            cy = ((minY + maxY) * 0.5f).coerceIn(0.05f, 0.95f)
            rx = ((maxX - minX) * 0.50f).coerceIn(0.06f, 0.42f)
            ry = ((maxY - minY) * 0.50f).coerceIn(0.06f, 0.55f)
        } else {
            val top = max(forehead.y, eyeMidY + ie * 0.85f)
            val bot = min(chin.y, mouth.y - ie * 0.35f)
            cy = ((top + bot) * 0.5f).coerceIn(0.05f, 0.95f)
            ry = (abs(top - bot) * 0.52f).coerceIn(0.06f, 0.55f)
            rx = (ie * 1.15f).coerceIn(0.06f, 0.42f).coerceAtMost(box.width() * 0.45f / w)
            cx = eyeMidX.coerceIn(0.05f, 0.95f)
        }

        return FaceInfo(
            id = face.trackingId ?: (-1 - index),
            cx = cx,
            cy = cy.coerceIn(0.05f, 0.95f),
            rx = rx,
            ry = ry,
            eyeL = eyeL,
            eyeR = eyeR,
            nose = nose,
            mouth = mouth,
            chin = chin,
            forehead = forehead,
        )
    }

    private fun centroid(points: List<PointF>?): PointF? {
        if (points.isNullOrEmpty()) return null
        var x = 0f
        var y = 0f
        for (p in points) {
            x += p.x
            y += p.y
        }
        return PointF(x / points.size, y / points.size)
    }

    // ─── shared publishing / skin sample / segmentation ──────────────────────

    private fun publishFace(faces: List<FaceInfo>, serial: Long, captureNs: Long, skinCb: Float, skinCr: Float) {
        var prev: Long
        do {
            prev = acceptedFaceSerial.get()
            if (serial <= prev) {
                staleFace.incrementAndGet()
                return
            }
        } while (!acceptedFaceSerial.compareAndSet(prev, serial))
        var cb = skinCb
        var cr = skinCr
        if (cb.isFinite() && cr.isFinite()) {
            holdSkinCb = cb
            holdSkinCr = cr
        } else if (holdSkinCb.isFinite()) {
            cb = holdSkinCb
            cr = holdSkinCr
        }
        latestFaces = FaceResult(faces, serial, captureNs, cb, cr)
    }

    private fun publishSeg(seg: ByteArray, w: Int, h: Int, serial: Long, captureNs: Long) {
        var prev: Long
        do {
            prev = acceptedSegSerial.get()
            if (serial <= prev) {
                staleSeg.incrementAndGet()
                return
            }
        } while (!acceptedSegSerial.compareAndSet(prev, serial))
        latestSeg = SegResult(seg, w, h, serial, captureNs)
    }

    private fun publishSem(cls: ByteArray, w: Int, h: Int, serial: Long, captureNs: Long) {
        var prev: Long
        do {
            prev = acceptedSemSerial.get()
            if (serial <= prev) {
                staleSem.incrementAndGet()
                return
            }
        } while (!acceptedSemSerial.compareAndSet(prev, serial))
        latestSem = SemResult(cls, w, h, serial, captureNs)
    }

    private fun buildSegmenter(): Segmenter = Segmentation.getClient(
        SelfieSegmenterOptions.Builder()
            .setDetectorMode(SelfieSegmenterOptions.STREAM_MODE)
            .enableRawSizeMask()
            .build(),
    )

    /**
     * Average Cb/Cr from cheek + forehead patches on the analysis bitmap.
     * Bitmap is row-0-top; FaceInfo uv has v=0 at bottom — convert before sample.
     * Cheap (≤45 pixels) and runs only on the detector's own callback thread.
     */
    private fun sampleSkinRef(bmp: Bitmap, face: FaceInfo): FloatArray? {
        val w = bmp.width
        val h = bmp.height
        if (w < 8 || h < 8) return null
        // 3×3 patch mean per point, not one pixel: a single pixel of a 256px
        // readback in a dim room is mostly sensor noise, and a ref that
        // jumps round to round moves the skin mask with it.
        fun px(u: Float, vUp: Float): Int {
            val cx = (u * (w - 1)).roundToInt().coerceIn(1, w - 2)
            val cy = ((1f - vUp) * (h - 1)).roundToInt().coerceIn(1, h - 2)
            var r = 0
            var g = 0
            var b = 0
            for (dy in -1..1) for (dx in -1..1) {
                val p = bmp.getPixel(cx + dx, cy + dy)
                r += (p shr 16) and 0xFF
                g += (p shr 8) and 0xFF
                b += p and 0xFF
            }
            return ((r / 9) shl 16) or ((g / 9) shl 8) or (b / 9)
        }
        // Mid-cheek left/right + forehead — avoid eyes/lips/hair.
        val midY = (face.eyeL.y + face.nose.y) * 0.5f
        val cheekSpread = face.rx * 0.55f
        val samples = intArrayOf(
            px(face.cx - cheekSpread, midY),
            px(face.cx + cheekSpread, midY),
            px(face.forehead.x, face.forehead.y - face.ry * 0.12f),
            px(face.cx - cheekSpread * 0.55f, midY - face.ry * 0.08f),
            px(face.cx + cheekSpread * 0.55f, midY - face.ry * 0.08f),
        )
        var sumCb = 0.0
        var sumCr = 0.0
        var n = 0
        for (argb in samples) {
            val r = ((argb shr 16) and 0xFF) / 255.0
            val g = ((argb shr 8) and 0xFF) / 255.0
            val b = (argb and 0xFF) / 255.0
            val y = 0.299 * r + 0.587 * g + 0.114 * b
            // Skip near-black / clipped highlights (shadows, glare).
            if (y < 0.12 || y > 0.92) continue
            val cb = 0.564 * (b - y) + 0.5
            val cr = 0.713 * (r - y) + 0.5
            // Keep only skin-like chroma so hair/bg patches cannot poison the ref.
            if (cb < 0.30 || cb > 0.58 || cr < 0.48 || cr > 0.78) continue
            sumCb += cb
            sumCr += cr
            n++
        }
        if (n < 2) return null
        return floatArrayOf((sumCb / n).toFloat(), (sumCr / n).toFloat())
    }

    private fun toBytes(mask: SegmentationMask): ByteArray {
        val buf = mask.buffer
        buf.rewind()
        val n = mask.width * mask.height
        val out = ByteArray(n)
        for (i in 0 until n) {
            val f = buf.getFloat()
            out[i] = (f * 255f).toInt().coerceIn(0, 255).toByte()
        }
        return out
    }

    private companion object {
        const val MpModelAsset = "face_landmarker.task"

        /**
         * Google's free multi-class selfie segmenter (Apache-2.0):
         * 0 background, 1 hair, 2 body-skin, 3 face-skin, 4 clothes,
         * 5 accessories/others. Bundled sibling of [MpModelAsset].
         */
        const val MpSemAsset = "selfie_multiclass_256x256.tflite"

        /** Treat a dropped live-stream frame as a miss, not a permanent stall. */
        const val FaceStallNs = 1_500_000_000L

        /** Consecutive no-result stalls before a model is benched for the session. */
        const val MaxModelStalls = 3

        /** Average result age above which MediaPipe is demoted to ML Kit. */
        const val SlowAgeNs = 320_000_000L

        /** MediaPipe rounds observed before the average is trusted. */
        const val MaxSlowHits = 10

        /** Capture timestamps older than this are rewritten to "now". */
        const val StaleResultNs = 2_000_000_000L
    }
}
