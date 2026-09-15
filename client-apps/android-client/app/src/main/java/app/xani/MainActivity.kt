package app.xani

import android.content.res.Configuration
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.CompositionLocalProvider
import androidx.core.view.ViewCompat
import app.xani.feature.auth.AuthFlow
import app.xani.ui.brand.Brand
import app.xani.ui.brand.LocalBrand
import app.xani.ui.theme.XaniTheme

class MainActivity : ComponentActivity() {

    /** `reportFullyDrawn` logs a warning if called twice, so it is fired exactly once. */
    private var reportedFullyDrawn = false

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)

        // Resolved eagerly: three BuildConfig string reads, no IO, nothing that can
        // push work between process start and the first frame.
        val brand = Brand.fromBuildConfig()

        setContent {
            CompositionLocalProvider(LocalBrand provides brand) {
                XaniTheme {
                    AuthFlow(
                        onInteractive = ::reportInteractive,
                        onAuthenticated = { },
                    )
                }
            }
        }
    }

    /**
     * `configChanges` swallows rotation and density so Compose keeps its state. The
     * window must still re-apply insets — otherwise gesture ↔ 3-button switches
     * (and fold/unfold) leave the previous bottom inset on screen.
     */
    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        ViewCompat.requestApplyInsets(window.decorView)
    }

    override fun onResume() {
        super.onResume()
        ViewCompat.requestApplyInsets(window.decorView)
    }

    /**
     * Time-to-fully-drawn is what Android vitals flags as a slow cold start. Without
     * this call the platform infers it from the first frame, which here is the branded
     * splash rather than the first screen the user can act on.
     */
    private fun reportInteractive() {
        if (reportedFullyDrawn) return
        reportedFullyDrawn = true
        reportFullyDrawn()
    }
}
