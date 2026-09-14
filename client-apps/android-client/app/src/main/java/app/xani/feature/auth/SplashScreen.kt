package app.xani.feature.auth

import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.DarkGlow
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Dark
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.WordmarkGradient
import app.xani.ui.theme.rdp
import kotlinx.coroutines.delay

private val Ease = CubicBezierEasing(0.22f, 1f, 0.36f, 1f)

@Composable
fun SplashScreen(appName: String, onDone: () -> Unit) {
    SystemBarIcons(lightBackground = false)

    var phase by remember { mutableIntStateOf(0) }

    LaunchedEffect(Unit) {
        delay(200)
        phase = 1
        delay(500)
        phase = 2
        delay(400)
        phase = 3
        delay(1500)
        onDone()
    }

    val mark by animateFloatAsState(
        targetValue = if (phase >= 1) 1f else 0f,
        animationSpec = tween(550, easing = Ease),
        label = "mark",
    )
    val wordmark by animateFloatAsState(
        targetValue = if (phase >= 2) 1f else 0f,
        animationSpec = tween(450, easing = Ease),
        label = "wordmark",
    )
    val tagline by animateFloatAsState(
        targetValue = if (phase >= 3) 1f else 0f,
        animationSpec = tween(400),
        label = "tagline",
    )

    AuthScaffold(background = Dark.Background, glow = DarkGlow, scrollable = false) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(rdp(20)),
            ) {
                XaniMark(
                    size = rdp(88),
                    modifier = Modifier.graphicsLayer {
                        alpha = mark
                        val s = 0.72f + 0.28f * mark
                        scaleX = s
                        scaleY = s
                    },
                )

                XaniText(
                    text = appName.lowercase(),
                    style = Type.Wordmark,
                    brush = WordmarkGradient,
                    align = TextAlign.Center,
                    modifier = Modifier.graphicsLayer {
                        alpha = wordmark
                        translationY = 10.dp.toPx() * (1f - wordmark)
                    },
                )

                XaniText(
                    text = "Entertainment Reimagined",
                    style = Type.Tagline,
                    color = Dark.Faint,
                    align = TextAlign.Center,
                    modifier = Modifier.graphicsLayer {
                        alpha = tagline
                        translationY = 8.dp.toPx() * (1f - tagline)
                    },
                )
            }
        }
    }
}
