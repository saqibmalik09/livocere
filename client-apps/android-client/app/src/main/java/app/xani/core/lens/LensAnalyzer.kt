package app.xani.core.lens

import android.graphics.Bitmap
import android.graphics.PointF
import app.xani.core.isolate.runFeature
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
 * [id] is ML Kit's tracking id, stable across frames for the same face, so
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

/** Result of one analysis round. `seg` is a row-major 8-bit person mask, row 0 at the TOP. */
internal class Analysis(
    val faces: List<FaceInfo>,
    val seg: ByteArray?,
    val segW: Int,
    val segH: Int,
    val serial: Long,
    /** Wall time when this frame was handed to ML — for lead / age. */
    val captureNs: Long,
    /** Personal skin Cb/Cr (0..1) from cheek/forehead patches; NaN if unknown. */
    val skinCb: Float = Float.NaN,
    val skinCr: Float = Float.NaN,
) {
    val hasSkinRef: Boolean get() = skinCb.isFinite() && skinCr.isFinite()
}

/**
 * ML Kit face + selfie segmentation on a small RGBA readback of the frame.
 * Bundled models, no download, works offline. Strictly one round in flight:
 * when the chip is slow the frame rate stays, the mask just updates less
 * often. Results are published through a volatile and picked up by the GL
 * thread on its next frame — no cross-thread GL.
 *
 * Beauty alone uses a landmarks-only detector (no contours): contours are
 * expensive and were paid for every beauty frame while the beauty mask only
 * used the AABB. Contours turn on when masks/warp need forehead/oval points.
 *
 * Skin-tone reference is sampled on the ML thread from cheek/forehead
 * patches so the same-frame GPU body mask stays tight on this person and
 * does not brighten walls or clothes. The detector itself stays FAST —
 * lag-free beauty comes from the GPU skin pass, not from slower ML.
 */
internal class LensAnalyzer {
    @Volatile var latest: Analysis? = null
        private set

    private val busy = AtomicBoolean(false)
    private val serial = AtomicInteger(0)
    private val acceptedSerial = AtomicLong(0)
    private val executor: Executor = Executors.newSingleThreadExecutor { r -> Thread(r, "lens-ml").apply { isDaemon = true } }
    private var faceFast: FaceDetector? = null
    private var faceFull: FaceDetector? = null
    private var segmenter: Segmenter? = null
    @Volatile private var released = false
    /** Last good personal skin ref — survives brief face misses. */
    private var holdSkinCb = Float.NaN
    private var holdSkinCr = Float.NaN
    val isBusy: Boolean get() = busy.get()
    /** Completions skipped because a newer serial was already published. */
    val staleDrops: Int get() = stale.get()
    private val stale = AtomicInteger(0)

    /** Forget the last result — camera flipped or the host tore the session down. */
    fun dropLatest() {
        latest = null
        holdSkinCb = Float.NaN
        holdSkinCr = Float.NaN
    }

    /**
     * Analyse [bitmap] (upright, row 0 top). The bitmap is read until the
     * callbacks complete — the caller must not reuse it while [isBusy].
     * [contours] true when masks need oval points; beauty-only leaves it false.
     */
    fun submit(bitmap: Bitmap, faces: Boolean, seg: Boolean, contours: Boolean = false, captureNs: Long = System.nanoTime()): Boolean {
        if (released || (!faces && !seg)) return false
        if (!busy.compareAndSet(false, true)) return false
        val image = runFeature(null) { InputImage.fromBitmap(bitmap, 0) }
        if (image == null) {
            busy.set(false)
            return false
        }
        val pending = AtomicInteger((if (faces) 1 else 0) + (if (seg) 1 else 0))
        val id = serial.incrementAndGet().toLong()
        var faceOut: List<FaceInfo> = emptyList()
        var segOut: ByteArray? = null
        var segW = 0
        var segH = 0
        var skinCb = Float.NaN
        var skinCr = Float.NaN
        val w = bitmap.width
        val h = bitmap.height
        fun done() {
            if (pending.decrementAndGet() == 0) {
                // Reject out-of-order / stale completions: only the newest
                // accepted serial advances the published result.
                var prev: Long
                do {
                    prev = acceptedSerial.get()
                    if (id <= prev) {
                        stale.incrementAndGet()
                        busy.set(false)
                        return
                    }
                } while (!acceptedSerial.compareAndSet(prev, id))
                if (skinCb.isFinite() && skinCr.isFinite()) {
                    holdSkinCb = skinCb
                    holdSkinCr = skinCr
                } else if (holdSkinCb.isFinite()) {
                    skinCb = holdSkinCb
                    skinCr = holdSkinCr
                }
                latest = Analysis(faceOut, segOut, segW, segH, id, captureNs, skinCb, skinCr)
                busy.set(false)
            }
        }
        if (faces) {
            val det = if (contours) {
                faceFull ?: buildFaces(contours = true).also { faceFull = it }
            } else {
                faceFast ?: buildFaces(contours = false).also { faceFast = it }
            }
            det.process(image)
                .addOnSuccessListener(executor) { list ->
                    runFeature(Unit) {
                        faceOut = list.take(3).mapIndexed { i, f -> toInfo(f, i, w, h) }
                        val primary = faceOut.firstOrNull()
                        if (primary != null) {
                            val ref = sampleSkinRef(bitmap, primary)
                            if (ref != null) {
                                skinCb = ref[0]
                                skinCr = ref[1]
                            }
                        }
                    }
                    done()
                }
                .addOnFailureListener(executor) { done() }
        }
        if (seg) {
            val s = segmenter ?: buildSegmenter().also { segmenter = it }
            s.process(image)
                .addOnSuccessListener(executor) { mask ->
                    runFeature(Unit) {
                        val bytes = toBytes(mask)
                        segOut = bytes
                        segW = mask.width
                        segH = mask.height
                    }
                    done()
                }
                .addOnFailureListener(executor) { done() }
        }
        return true
    }

    fun release() {
        released = true
        runFeature(Unit) { faceFast?.close() }
        runFeature(Unit) { faceFull?.close() }
        runFeature(Unit) { segmenter?.close() }
        faceFast = null
        faceFull = null
        segmenter = null
        holdSkinCb = Float.NaN
        holdSkinCr = Float.NaN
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

    private fun buildSegmenter(): Segmenter = Segmentation.getClient(
        SelfieSegmenterOptions.Builder()
            .setDetectorMode(SelfieSegmenterOptions.STREAM_MODE)
            .enableRawSizeMask()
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

    /**
     * Average Cb/Cr from cheek + forehead patches on the analysis bitmap.
     * Bitmap is row-0-top; FaceInfo uv has v=0 at bottom — convert before sample.
     * Cheap (≤45 pixels) and runs only on the ML executor.
     */
    private fun sampleSkinRef(bmp: Bitmap, face: FaceInfo): FloatArray? {
        val w = bmp.width
        val h = bmp.height
        if (w < 8 || h < 8) return null
        fun px(u: Float, vUp: Float): Int {
            val x = (u * (w - 1)).roundToInt().coerceIn(0, w - 1)
            val y = ((1f - vUp) * (h - 1)).roundToInt().coerceIn(0, h - 1)
            return bmp.getPixel(x, y)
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
}
