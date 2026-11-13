package app.xani.core.lens.snap

import android.view.LayoutInflater
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.viewinterop.AndroidView
// AGP's non-transitive R classes mean app.xani.R does not carry this
// dependency's resources — the layout only exists on the library's own R,
// generated from its manifest package (com.snap.camerakit.support.attribution).
import com.snap.camerakit.support.attribution.R as SnapAttributionR

/**
 * Snap's "Powered by Snapchat" mark. Optional for a mobile app per Snap's
 * own design guide (required only for commercial public displays), but it is
 * on the production app-review checklist and the SDK ships the view for
 * free, so it is wired in rather than skipped. Renders nothing until Camera
 * Kit has actually painted a frame — Snap stays invisible on the in-house
 * path exactly as before this feature. Caller places it inside the same
 * `Box` as the camera preview, aligned to a free corner.
 */
@Composable
fun SnapAttribution(modifier: Modifier = Modifier) {
    val state by SnapBeauty.state.collectAsState()
    val visible = state == SnapState.SNAP_FIRST_FRAME_RECEIVED || state == SnapState.SNAP_ACTIVE
    if (!visible) return
    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            LayoutInflater.from(ctx).inflate(SnapAttributionR.layout.camera_kit_snap_attribution, null)
        },
    )
}
