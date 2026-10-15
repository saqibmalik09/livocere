package app.xani.ui.components

import android.view.View
import android.view.ViewGroup
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView

/**
 * Hosts one long-lived platform view (a video renderer the media engine owns)
 * inside Compose.
 *
 * The same renderer instance is drawn in different slots as the room changes
 * shape: full-screen when the host is alone, in a half when a PK starts, back
 * to full-screen when it ends. Compose applies the new slot's insertion before
 * the old slot's removal when the new one sits earlier in the tree, and
 * `addView` on a child that still has a parent throws — the crash at the end
 * of every PK. The factory therefore takes the view away from wherever it is
 * first; the old holder's later removal finds nothing to remove and is fine
 * with that. Keyed on the instance so a rejoin's new renderer replaces the
 * released one instead of AndroidView keeping the first it was handed.
 */
@Composable
fun NativeView(view: View, modifier: Modifier = Modifier) {
    key(view) {
        AndroidView(
            factory = { view.detachFromParent() },
            modifier = modifier,
        )
    }
}

/** Removes the view from its current parent, if any, and returns it. */
fun <V : View> V.detachFromParent(): V {
    (parent as? ViewGroup)?.removeView(this)
    return this
}
