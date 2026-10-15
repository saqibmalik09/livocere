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

/**
 * Two renderers of the same picture in one container: [live] underneath,
 * [frozen] over it.
 *
 * A connection swap (viewer ↔ co-host) hands the outgoing room's renderer
 * over as [frozen] while the new room's [live] is built beneath it. A
 * TextureView loses its picture the instant it leaves the window, so the
 * two cannot be separate [VideoSurface]s: the moment the live slot changed
 * renderer its `removeAllViews` detached the frozen one, and the viewer got
 * the wash anyway. Here the frozen view is never removed and re-added — the
 * live one is inserted under it, and the frozen one simply goes once the
 * live one has painted. Stealing from another container follows the same
 * rules as [VideoSurface].
 */
@Composable
fun LayeredVideoSurface(live: View?, frozen: View?, modifier: Modifier = Modifier) {
    AndroidView(
        factory = { FrameLayout(it) },
        update = { box ->
            fun attach(attempt: Int) {
                runFeature(Unit) {
                    val want = listOfNotNull(live, frozen)
                    for (i in box.childCount - 1 downTo 0) {
                        if (box.getChildAt(i) !in want) box.removeViewAt(i)
                    }
                    var busy = false
                    want.forEachIndexed { index, v ->
                        if (v.parent === box) return@forEachIndexed
                        (v.parent as? ViewGroup)?.removeView(v)
                        if (v.parent != null) { busy = true; return@forEachIndexed }
                        box.addView(v, index.coerceAtMost(box.childCount), FrameLayout.LayoutParams(MATCH_PARENT, MATCH_PARENT))
                    }
                    // The frozen frame draws last. bringChildToFront reorders
                    // in place — no detach, so its picture survives.
                    if (frozen != null && frozen.parent === box && box.indexOfChild(frozen) != box.childCount - 1) {
                        box.bringChildToFront(frozen)
                    }
                    if (busy && attempt < 8) box.post { attach(attempt + 1) }
                }
            }
            attach(0)
        },
        modifier = modifier,
    )
}
