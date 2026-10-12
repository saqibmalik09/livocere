package app.xani.feature.call

import android.view.View
import android.view.ViewGroup
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.widget.FrameLayout
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView
import app.xani.core.isolate.runFeature

/**
 * Mounts an engine-owned video renderer.
 *
 * LiveKit hands out one renderer per person. The full-screen host tile, a
 * PK half, a co-host card — any two of those can compose the new home
 * before Compose has disposed the old `AndroidView`. Returning the renderer
 * itself from `factory` made that `addView` a RuntimeException ("child
 * already has a parent") that took the whole app down: a viewer walking
 * into a PK, or the host's own arena replacing the full-screen preview,
 * crashed on the apply thread, which [runFeature] cannot catch.
 *
 * Each [AndroidView] now owns a private [FrameLayout]. The renderer is
 * stolen into that container in `update`, so two surfaces of the same
 * person fight over the child, never over `addView` of the AndroidView
 * itself. The engine still owns the renderer; unmounting only detaches it.
 */
@Composable
fun VideoSurface(view: View, modifier: Modifier = Modifier) {
    AndroidView(
        factory = { FrameLayout(it) },
        update = { box ->
            // Two surfaces of the same person can compose in one frame (full
            // screen → PK half on first accept). removeView is sync, but a
            // sibling AndroidView may still hold the child until its own
            // update runs — retry on the next pulse instead of leaving an
            // empty half or throwing on addView.
            fun attach(attempt: Int) {
                runFeature(Unit) {
                    if (view.parent === box) return@runFeature
                    (view.parent as? ViewGroup)?.removeView(view)
                    if (view.parent != null) {
                        if (attempt < 8) box.post { attach(attempt + 1) }
                        return@runFeature
                    }
                    box.removeAllViews()
                    box.addView(view, MATCH_PARENT, MATCH_PARENT)
                }
            }
            attach(0)
        },
        modifier = modifier,
    )
}
