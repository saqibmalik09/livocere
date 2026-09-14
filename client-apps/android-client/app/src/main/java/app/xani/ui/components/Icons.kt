package app.xani.ui.components

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.Dp
import app.xani.ui.theme.Dark
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

private val Google = listOf(
    VShape.D(
        "M19.6 10.23c0-.68-.06-1.36-.18-2H10v3.79h5.44a4.65 4.65 0 01-2.02 3.05v2.53h3.27c1.91-1.76 3.01-4.36 3.01-7.37z",
        fill(Color(0xFF4285F4)),
    ),
    VShape.D(
        "M10 20c2.7 0 4.97-.9 6.62-2.4l-3.27-2.53c-.9.6-2.06.96-3.35.96-2.58 0-4.77-1.74-5.55-4.08H1.07v2.61A9.99 9.99 0 0010 20z",
        fill(Color(0xFF34A853)),
    ),
    VShape.D(
        "M4.45 11.95A6.01 6.01 0 014.14 10c0-.68.12-1.34.31-1.95V5.44H1.07A9.99 9.99 0 000 10c0 1.61.39 3.13 1.07 4.56l3.38-2.61z",
        fill(Color(0xFFFBBC05)),
    ),
    VShape.D(
        "M10 3.97c1.47 0 2.79.5 3.83 1.5l2.87-2.87C14.96.99 12.69 0 10 0A9.99 9.99 0 001.07 5.44l3.38 2.61C5.23 5.71 7.42 3.97 10 3.97z",
        fill(Color(0xFFEA4335)),
    ),
)

private val Apple = listOf(
    VShape.D(
        "M14.95 10.63c-.02-2.3 1.88-3.4 1.97-3.46-1.08-1.58-2.76-1.8-3.36-1.82-1.43-.15-2.8.84-3.53.84-.73 0-1.85-.82-3.04-.8-1.56.02-3 .91-3.8 2.3-1.63 2.82-.42 6.99 1.17 9.28.78 1.12 1.7 2.38 2.9 2.34 1.17-.05 1.61-.75 3.03-.75 1.41 0 1.81.75 3.04.73 1.26-.02 2.06-1.14 2.83-2.27a10.3 10.3 0 001.27-2.62c-.03-.01-2.44-.93-2.48-3.77zM12.57 3.52C13.24 2.71 13.7 1.6 13.57.46c-.99.04-2.2.66-2.91 1.47-.64.72-1.2 1.88-1.05 2.99 1.1.08 2.23-.56 2.96-1.4z",
        fill(Color(0xFF111111)),
    ),
)

private val Facebook = listOf(
    VShape.D(
        "M20 10C20 4.477 15.523 0 10 0S0 4.477 0 10c0 4.991 3.657 9.128 8.438 9.878V12.89H5.898V10h2.54V7.797c0-2.506 1.492-3.89 3.777-3.89 1.094 0 2.238.195 2.238.195v2.46h-1.26c-1.243 0-1.63.771-1.63 1.562V10h2.773l-.443 2.89h-2.33v6.988C16.343 19.128 20 14.991 20 10z",
        fill(Color(0xFF1877F2)),
    ),
)

@Composable fun GoogleIcon(size: Dp) = VectorCanvas(Google, 20f, Modifier.size(size))

@Composable fun AppleIcon(size: Dp) = VectorCanvas(Apple, 20f, Modifier.size(size))

@Composable fun FacebookIcon(size: Dp) = VectorCanvas(Facebook, 20f, Modifier.size(size))

@Composable
fun MailIcon(size: Dp, tint: Color = Color.White) = VectorCanvas(
    shapes = listOf(
        VShape.Box(2f, 4f, 16f, 12f, 3f, stroke(tint, 1.5f)),
        VShape.D("M2 7.5l7.2 5a1.4 1.4 0 001.6 0L18 7.5", stroke(tint, 1.5f)),
    ),
    viewport = 20f,
    modifier = Modifier.size(size),
)

@Composable
fun BackIcon(size: Dp, tint: Color = Color(0xFF333333)) = VectorCanvas(
    shapes = listOf(VShape.D("M10 3L5 8L10 13", stroke(tint, 1.8f))),
    viewport = 16f,
    modifier = Modifier.size(size),
)

@Composable
fun HelpIcon(size: Dp, tint: Color = Color(0xFF888888)) = VectorCanvas(
    shapes = listOf(
        VShape.Circle(7f, 7f, 6f, stroke(tint, 1.3f)),
        VShape.D(
            "M5.5 5.3C5.5 4.45 6.17 3.8 7 3.8s1.5.65 1.5 1.5c0 .7-.45 1.15-1 1.4-.4.18-.5.4-.5.8",
            stroke(tint, 1.3f),
        ),
        VShape.Circle(7f, 10f, 0.7f, fill(tint)),
    ),
    viewport = 14f,
    modifier = Modifier.size(size),
)

@Composable
fun EyeIcon(size: Dp, tint: Color) = VectorCanvas(
    shapes = listOf(
        VShape.Ellipse(10f, 10f, 3.5f, 2.5f, stroke(tint, 1.4f)),
        VShape.D(
            "M1 10C3 6.4 6.5 4 10 4s7 2.4 9 6c-2 3.6-5.5 6-9 6s-7-2.4-9-6z",
            stroke(tint, 1.4f),
        ),
    ),
    viewport = 20f,
    modifier = Modifier.size(size),
)

@Composable
fun EyeOffIcon(size: Dp, tint: Color) = VectorCanvas(
    shapes = listOf(
        VShape.D("M2 2L18 18", stroke(tint, 1.4f)),
        VShape.D("M8.5 8.6A2.5 2.5 0 0011.4 11.5", stroke(tint, 1.4f)),
        VShape.D(
            "M6 5.4C4 6.8 2.4 8.2 1 10c2 3.6 5.5 6 9 6 1.6 0 3.2-.5 4.6-1.4",
            stroke(tint, 1.4f),
        ),
        VShape.D(
            "M9 4.1C9.3 4 9.7 4 10 4c3.5 0 7 2.4 9 6-0.6 1.1-1.4 2.2-2.4 3",
            stroke(tint, 1.4f),
        ),
    ),
    viewport = 20f,
    modifier = Modifier.size(size),
)

@Composable
fun ArrowRightIcon(size: Dp, tint: Color) = VectorCanvas(
    shapes = listOf(VShape.D("M3 8h10M9 4l4 4-4 4", stroke(tint, 1.8f))),
    viewport = 16f,
    modifier = Modifier.size(size),
)

@Composable
fun CheckIcon(size: Dp, tint: Color) = VectorCanvas(
    shapes = listOf(VShape.D("M2.5 7L5.5 10L11.5 4", stroke(tint, 1.8f))),
    viewport = 14f,
    modifier = Modifier.size(size),
)

@Composable
fun ChevronDownIcon(size: Dp, tint: Color) = VectorCanvas(
    shapes = listOf(VShape.D("M1 1l7 7 7-7", stroke(tint, 1.8f))),
    viewport = 16f,
    modifier = Modifier.size(size),
)

@Composable
fun OtpBadgeIcon(size: Dp) = VectorCanvas(
    shapes = listOf(
        VShape.Box(4f, 8f, 28f, 20f, 5f, stroke(Dark.PrimarySoft, 1.5f)),
        VShape.D("M4 15h28", stroke(Dark.PrimarySoft, 1.5f)),
        VShape.Circle(11f, 22f, 2f, fill(Dark.MarkStart)),
        VShape.Circle(18f, 22f, 2f, fill(Dark.MarkEnd)),
        VShape.Circle(25f, 22f, 2f, fill(Dark.MarkEnd)),
    ),
    viewport = 36f,
    modifier = Modifier.size(size),
)

@Composable
fun Spinner(size: Dp, tint: Color = Color.White) {
    val rotation = rememberInfiniteTransition(label = "spinner").animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(tween(900, easing = LinearEasing)),
        label = "spin",
    )
    Canvas(
        Modifier
            .size(size)
            .graphicsLayer { rotationZ = rotation.value },
    ) {
        val width = this.size.minDimension * 0.1f
        val inset = width / 2f
        drawArc(
            color = tint.copy(alpha = 0.3f),
            startAngle = 0f,
            sweepAngle = 360f,
            useCenter = false,
            topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
            size = androidx.compose.ui.geometry.Size(
                this.size.width - width,
                this.size.height - width,
            ),
            style = Stroke(width = width, cap = StrokeCap.Round),
        )
        drawArc(
            color = tint,
            startAngle = -90f,
            sweepAngle = 90f,
            useCenter = false,
            topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
            size = androidx.compose.ui.geometry.Size(
                this.size.width - width,
                this.size.height - width,
            ),
            style = Stroke(width = width, cap = StrokeCap.Round),
        )
    }
}
