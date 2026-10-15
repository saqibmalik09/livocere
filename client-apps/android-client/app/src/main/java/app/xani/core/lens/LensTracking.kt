package app.xani.core.lens

import android.util.Log
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Face-tracking engine selection for [LensPipeline].
 *
 * Beauty tone/smooth edges come from the same-frame GPU skin mask (full body),
 * so the tracker only supplies landmarks (eyes/warp/masks) and a personal
 * skin-tone reference. MediaPipe Face Landmarker (GPU delegate, LIVE_STREAM,
 * 478 landmarks) is the default — the AR-effects-grade tracker that stays
 * locked to fast head motion and large rotation where ML Kit's contour
 * detector lags, which is what masks need to stay glued to the face.
 *
 * [LensAnalyzer] demotes to [Engine.MlKit] automatically, same session no
 * restart, the moment the MediaPipe model fails to load or its detector
 * throws — so deleting the bundled `face_landmarker.task` asset still leaves
 * a fully working app on ML Kit alone.
 */
internal object LensTracking {
    enum class Engine {
        /** Google AI Edge Face Landmarker — low-latency, robust to tilt/rotation; default. */
        MediaPipe,

        /** Google ML Kit face detection — automatic fallback, still production-grade. */
        MlKit,
    }

    @Volatile
    var engine: Engine = Engine.MediaPipe

    private val loggedDemotion = AtomicBoolean(false)

    /** Called by [LensAnalyzer] the first time MediaPipe fails to init or infer this session. */
    fun demoteToMlKit(reason: String) {
        engine = Engine.MlKit
        if (loggedDemotion.compareAndSet(false, true)) {
            Log.w("XaniLens", "MediaPipe face tracking unavailable, falling back to ML Kit: $reason")
        }
    }
}
