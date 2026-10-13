package app.xani.core.lens

/**
 * Face-tracking engine selection for [LensPipeline].
 *
 * Beauty tone/smooth edges come from the same-frame GPU skin mask (full body),
 * so ML Kit only supplies landmarks (eyes/warp) and a personal skin-tone
 * reference. That keeps live + future 1:1 call filters lag-free on ML Kit
 * alone. MediaPipe Face Landmarker can be plugged in later behind the same
 * analyzer without changing the GPU path — delete its module/asset to remove.
 */
internal object LensTracking {
    enum class Engine {
        /** Google ML Kit face detection — production default, strong enough with GPU skin mask. */
        MlKit,
    }

    @Volatile
    var engine: Engine = Engine.MlKit
}
