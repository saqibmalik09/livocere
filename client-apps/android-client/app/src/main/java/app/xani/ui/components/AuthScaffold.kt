package app.xani.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import app.xani.ui.theme.ContentMaxWidthDp
import app.xani.ui.theme.Dark

/**
 * Shared frame for every auth screen: system insets respected, keyboard handled, and
 * content capped in width so tablets and unfolded foldables keep phone-like line
 * lengths instead of stretching the layout.
 *
 * `scrollable` screens must not use `Modifier.weight`, since a scrolling column has
 * no bounded height to distribute.
 */
@Composable
fun AuthScaffold(
    background: Color,
    modifier: Modifier = Modifier,
    glow: Brush? = null,
    scrollable: Boolean = true,
    content: @Composable ColumnScope.() -> Unit,
) {
    Box(
        modifier = modifier
            .fillMaxSize()
            .background(background),
    ) {
        glow?.let {
            Box(
                Modifier
                    .fillMaxSize()
                    .background(it),
            )
        }

        Box(
            modifier = Modifier
                .fillMaxSize()
                .windowInsetsPadding(WindowInsets.safeDrawing)
                .imePadding(),
            contentAlignment = Alignment.TopCenter,
        ) {
            val width = Modifier
                .fillMaxWidth()
                .widthIn(max = ContentMaxWidthDp.dp)

            if (scrollable) {
                Column(
                    modifier = width.verticalScroll(rememberScrollState()),
                    content = content,
                )
            } else {
                Column(
                    modifier = width.fillMaxHeight(),
                    content = content,
                )
            }
        }
    }
}

val DarkGlow: Brush = Brush.radialGradient(
    colors = listOf(Dark.Primary.copy(alpha = 0.18f), Color.Transparent),
    radius = 900f,
)
