package app.xani.ui.theme

import android.app.Activity
import androidx.compose.foundation.text.selection.LocalTextSelectionColors
import androidx.compose.foundation.text.selection.TextSelectionColors
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalView
import androidx.core.view.WindowCompat

/**
 * Reads the window width from the configuration rather than measuring with
 * `BoxWithConstraints`, so the theme root does not force a subcomposition of the
 * whole app on every launch.
 */
@Composable
fun XaniTheme(content: @Composable () -> Unit) {
    val widthDp = LocalConfiguration.current.screenWidthDp.toFloat()
    val scale = remember(widthDp) { scaleFor(widthDp) }
    val selection = remember {
        TextSelectionColors(
            handleColor = Dark.Primary,
            backgroundColor = Dark.Primary.copy(alpha = 0.28f),
        )
    }

    CompositionLocalProvider(
        LocalUiScale provides scale,
        LocalTextSelectionColors provides selection,
        content = content,
    )
}

/** Dark glyphs for the light auth screens, light glyphs for the dark ones. */
@Composable
fun SystemBarIcons(lightBackground: Boolean) {
    val view = LocalView.current
    if (view.isInEditMode) return
    val window = (view.context as? Activity)?.window ?: return
    SideEffect {
        WindowCompat.getInsetsController(window, view).apply {
            isAppearanceLightStatusBars = lightBackground
            isAppearanceLightNavigationBars = lightBackground
        }
    }
}
