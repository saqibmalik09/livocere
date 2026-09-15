package app.xani.feature.inbox

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.Dp
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

/** Figma chat glyphs drawn as paths — no icon font, no emoji stand-ins. */
object ChatIco {
    @Composable
    fun Emoji(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.Circle(11f, 11f, 9f, stroke(tint, 1.5f)),
            VShape.D("M7.5 13c.8 1.2 2 2 3.5 2s2.7-0.8 3.5-2", stroke(tint, 1.4f)),
            VShape.Circle(8f, 9f, 1.1f, fill(tint)),
            VShape.Circle(14f, 9f, 1.1f, fill(tint)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Paperclip(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.D(
                "M18 11.5L10 19.5C7.8 21.7 4.3 21.7 2 19.5C-0.2 17.3-0.2 13.8 2 11.5L11 2.5C12.5 1 14.8 1 16.3 2.5C17.8 4 17.8 6.3 16.3 7.8L8.3 15.8C7.5 16.6 6.3 16.6 5.5 15.8C4.7 15 4.7 13.8 5.5 13L12.5 6",
                stroke(tint, 1.5f),
            ),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Camera(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.D("M3 7h16a1 1 0 011 1v10a1 1 0 01-1 1H3a1 1 0 01-1-1V8a1 1 0 011-1z", stroke(tint, 1.5f)),
            VShape.Circle(11f, 13f, 3f, stroke(tint, 1.4f)),
            VShape.D("M8 7l1.5-2h3L14 7", stroke(tint, 1.4f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Mic(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.Box(8f, 2f, 6f, 12f, 3f, fill(tint)),
            VShape.D("M4 11C4 15.4 7.1 19 11 19C14.9 19 18 15.4 18 11", stroke(tint, 1.8f)),
            VShape.Line(11f, 19f, 11f, 21f, stroke(tint, 1.8f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Send(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(VShape.D("M2 9L16 2l-4.5 13.5L9 9 2 9z", fill(tint))),
        18f,
        Modifier.size(size),
    )

    @Composable
    fun SendTri(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(VShape.D("M5 3L19 11 5 19z", fill(tint))),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Phone(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.D(
                "M3.5 3.5C5 2 6.5 3.5 6.5 3.5L8 5c0.7 0.7 0.7 1.8 0 2.5L7 8.5C7.8 9.8 9.2 11.2 10.5 12l1-0.9c0.7-0.7 1.8-0.7 2.5 0l1.5 1.5c1.5 1.5 0 3 0 3C8 19.5-0.5 11 3.5 3.5z",
                fill(tint),
            ),
        ),
        19f,
        Modifier.size(size),
    )

    @Composable
    fun Video(tint: Color, size: Dp = rdp(18), off: Boolean = false) = VectorCanvas(
        buildList {
            add(VShape.Box(1f, 5f, 13f, 12f, 2.5f, fill(tint, if (off) 0.35f else 0.9f)))
            add(VShape.D("M14 9l7-4v12l-7-4V9z", fill(tint, if (off) 0.35f else 0.9f)))
            if (off) add(VShape.Line(1f, 21f, 21f, 1f, stroke(tint, 2f)))
        },
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Hangup(tint: Color = Color.White, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.D(
                "M2 16.5C5.5 10 11 6 14 6C17 6 22.5 10 26 16.5L23 19C22.5 19.5 21.5 19.5 21 18.5L19.5 15.5C19 14.5 19.5 13.5 20.5 13C19 11 16.5 9.5 14 9.5C11.5 9.5 9 11 7.5 13C8.5 13.5 9 14.5 8.5 15.5L7 18.5C6.5 19.5 5.5 19.5 5 19L2 16.5Z",
                fill(tint),
            ),
        ),
        28f,
        Modifier.size(size),
    )

    @Composable
    fun Speaker(tint: Color, size: Dp = rdp(22), dim: Boolean = false) {
        val a = if (dim) 0.55f else 1f
        VectorCanvas(
            listOf(
                VShape.D("M3 8H7L13 3v16L7 14H3V8Z", fill(tint, a)),
                VShape.D("M16 8C17.5 9.5 17.5 12.5 16 14", stroke(tint, 1.7f, if (dim) 0.5f else 1f)),
                VShape.D("M19 5C22 7.5 22 14.5 19 17", stroke(tint, 1.7f, if (dim) 0.35f else 0.85f)),
            ),
            22f,
            Modifier.size(size),
        )
    }

    @Composable
    fun Mute(tint: Color, size: Dp = rdp(22), muted: Boolean = false) = VectorCanvas(
        buildList {
            add(VShape.Box(7.5f, 2f, 7f, 12f, 3.5f, fill(tint, if (muted) 0.35f else 0.9f)))
            add(VShape.D("M4 11C4 15.4 7.1 19 11 19C14.9 19 18 15.4 18 11", stroke(tint, 1.7f, if (muted) 0.35f else 0.9f)))
            add(VShape.Line(11f, 19f, 11f, 21f, stroke(tint, 1.7f, if (muted) 0.35f else 0.9f)))
            if (muted) add(VShape.Line(2f, 2f, 20f, 20f, stroke(tint, 2.2f)))
        },
        22f,
        Modifier.size(size),
    )

    @Composable
    fun MoreH(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.Circle(5.5f, 11f, 1.8f, fill(tint, 0.85f)),
            VShape.Circle(11f, 11f, 1.8f, fill(tint, 0.85f)),
            VShape.Circle(16.5f, 11f, 1.8f, fill(tint, 0.85f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun MoreV(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
        listOf(
            VShape.Circle(9f, 3.5f, 1.5f, fill(tint)),
            VShape.Circle(9f, 9f, 1.5f, fill(tint)),
            VShape.Circle(9f, 14.5f, 1.5f, fill(tint)),
        ),
        18f,
        Modifier.size(size),
    )

    @Composable
    fun Share(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.D("M13 3V17M8 8l5-5 5 5", stroke(tint, 2f, 0.75f)),
            VShape.D("M5 14V21H21V14", stroke(tint, 2f, 0.75f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun Person(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.Circle(11f, 8f, 4f, stroke(tint, 1.6f)),
            VShape.D("M3 20C3 16.5 6.6 14 11 14s8 2.5 8 6", stroke(tint, 1.6f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Search(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.Circle(9f, 9f, 6f, stroke(tint, 1.6f)),
            VShape.D("M15 15L20 20", stroke(tint, 1.6f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Bell(tint: Color, size: Dp = rdp(22), muted: Boolean = false) = VectorCanvas(
        buildList {
            add(VShape.D("M11 3C7 3 4 5.7 4 9v5l-2 2.5h18L18 14V9C18 5.7 15 3 11 3z", stroke(tint, 1.6f)))
            add(VShape.D("M9 19a2 2 0 004 0", stroke(tint, 1.6f)))
            if (muted) add(VShape.Line(3f, 3f, 19f, 19f, stroke(tint, 1.6f)))
        },
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Trash(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.D("M4 6h14M9 6V4h4v2M8 10v7M14 10v7M5 6l1 13h10L17 6", stroke(tint, 1.7f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Pause(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        listOf(
            VShape.Box(4f, 3f, 4f, 14f, 1.5f, fill(tint)),
            VShape.Box(12f, 3f, 4f, 14f, 1.5f, fill(tint)),
        ),
        20f,
        Modifier.size(size),
    )

    @Composable
    fun Close(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
        listOf(VShape.D("M4 4l8 8M12 4l-8 8", stroke(tint, 1.5f))),
        16f,
        Modifier.size(size),
    )

    @Composable
    fun DoubleTick(read: Boolean, size: Dp = rdp(16)) {
        val c = if (read) Color(0xFF3B82F6) else Color(0xFF9CA3AF)
        VectorCanvas(
            listOf(
                VShape.D("M1 5l3 3 5-7", stroke(c, 1.5f)),
                VShape.D("M5 5l3 3 5-7", stroke(c, 1.5f)),
            ),
            16f,
            Modifier.size(size),
        )
    }

    @Composable
    fun Clock(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.Circle(9f, 9f, 7f, stroke(tint, 1.4f)),
            VShape.D("M9 5v4l2.5 2.5", stroke(tint, 1.4f)),
        ),
        18f,
        Modifier.size(size),
    )

    @Composable
    fun Pencil(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.D("M13 3l2 2-8 8H5v-2L13 3z", stroke(tint, 1.4f)),
            VShape.D("M2 15h14", stroke(tint, 1.3f)),
        ),
        18f,
        Modifier.size(size),
    )

    @Composable
    fun MediaVis(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.Box(2f, 4f, 14f, 11f, 2f, stroke(tint, 1.4f)),
            VShape.D("M2 8l5 4 3-3 4 4", stroke(tint, 1.3f)),
            VShape.Circle(6f, 7f, 1.2f, fill(tint)),
        ),
        18f,
        Modifier.size(size),
    )

    @Composable
    fun CreateGroup(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        listOf(
            VShape.Circle(7f, 7f, 3f, stroke(tint, 1.5f)),
            VShape.Circle(14f, 7f, 2.5f, stroke(tint, 1.3f)),
            VShape.D("M1 17c0-3 2.7-5 6-5s6 2 6 5", stroke(tint, 1.5f)),
            VShape.D("M14 10c2 0.5 4 1.8 4 4.5", stroke(tint, 1.3f)),
            VShape.D("M17 7v4M15 9h4", stroke(tint, 1.3f)),
        ),
        20f,
        Modifier.size(size),
    )

    @Composable
    fun Chevron(tint: Color, size: Dp = rdp(14)) = VectorCanvas(
        listOf(VShape.D("M5 3l4 4-4 4", stroke(tint, 1.5f))),
        14f,
        Modifier.size(size),
    )

    @Composable
    fun AttachGallery(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Box(2f, 4f, 22f, 18f, 3f, fill(Color(0xFF4F46E5))),
            VShape.D("M2 12l7 5 5-4 5 5 5-3", stroke(Color.White, 1.6f)),
            VShape.Circle(8f, 9f, 2f, fill(Color.White, 0.8f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachCamera(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Box(2f, 5f, 22f, 17f, 3f, fill(Color(0xFFEC4899))),
            VShape.Circle(13f, 13.5f, 4.5f, stroke(Color.White, 1.8f)),
            VShape.Circle(13f, 13.5f, 2f, fill(Color.White, 0.5f)),
            VShape.D("M8 6l2-2h6l2 2", stroke(Color.White, 1.5f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachContact(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Circle(13f, 13f, 11f, fill(Color(0xFF10B981))),
            VShape.Circle(13f, 10f, 3.5f, stroke(Color.White, 1.5f)),
            VShape.D("M6 22c0-3.5 3.1-6 7-6s7 2.5 7 6", stroke(Color.White, 1.5f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachLocation(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Circle(13f, 11f, 7f, stroke(Color(0xFFEF4444), 1.8f)),
            VShape.Circle(13f, 11f, 2.5f, fill(Color(0xFFEF4444))),
            VShape.D("M13 18l-3 5h6l-3-5z", fill(Color(0xFFEF4444))),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachDocument(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Box(4f, 3f, 18f, 20f, 3f, fill(Color(0xFFF97316))),
            VShape.D("M8 9h10M8 13h10M8 17h6", stroke(Color.White, 1.6f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachPoll(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Box(3f, 5f, 20f, 16f, 3f, fill(Color(0xFF8B5CF6))),
            VShape.D("M8 11h10M8 15h6", stroke(Color.White, 1.6f)),
            VShape.Circle(6f, 11f, 1.5f, fill(Color.White)),
            VShape.Circle(6f, 15f, 1.5f, fill(Color.White)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachEvent(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Box(3f, 3f, 20f, 20f, 3f, fill(Color(0xFFEF4444))),
            VShape.Box(7f, 6f, 12f, 3f, 1f, fill(Color.White)),
            VShape.Circle(9f, 5f, 1.5f, fill(Color.White)),
            VShape.Circle(17f, 5f, 1.5f, fill(Color.White)),
            VShape.D("M7 13h12M7 17h8", stroke(Color.White, 1.5f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun AttachAi(size: Dp = rdp(26)) = VectorCanvas(
        listOf(
            VShape.Box(3f, 3f, 20f, 20f, 3f, fill(Color(0xFF06B6D4))),
            VShape.D("M8 13l3 3 7-7", stroke(Color.White, 2f)),
        ),
        26f,
        Modifier.size(size),
    )

    @Composable
    fun FlipCam(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.D("M4 11C4 7.7 7.1 5 11 5C14.9 5 18 7.7 18 11", stroke(tint, 1.6f, 0.85f)),
            VShape.D("M18 11C18 14.3 14.9 17 11 17C7.1 17 4 14.3 4 11", stroke(tint, 1.6f, 0.85f)),
            VShape.D("M15 2l3 3-3 3", stroke(tint, 1.7f)),
            VShape.D("M7 20l-3-3 3-3", stroke(tint, 1.7f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun AddPerson(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        listOf(
            VShape.Circle(9f, 8f, 4f, stroke(tint, 1.6f, 0.85f)),
            VShape.D("M2 19c0-3.3 3.1-6 7-6", stroke(tint, 1.6f, 0.85f)),
            VShape.D("M17 12v8M13 16h8", stroke(tint, 2f)),
        ),
        22f,
        Modifier.size(size),
    )
}

@Composable
fun VanishProgressRing(
    progress: Float,
    vanish: Boolean,
    modifier: Modifier = Modifier,
) {
    val accent = if (vanish) Color(0xFFEC4899) else Color(0xFF8B5CF6)
    val track = if (vanish) Color.White.copy(alpha = 0.12f) else Color.Black.copy(alpha = 0.1f)
    val glyph = if (progress > 0f) accent else track
    Canvas(modifier.size(rdp(40))) {
        val strokeW = size.minDimension * 3f / 40f
        val r = size.minDimension * 16f / 40f
        val c = Offset(size.width / 2f, size.height / 2f)
        drawCircle(color = track, radius = r, center = c, style = Stroke(width = strokeW))
        if (progress > 0f) {
            drawArc(
                color = accent,
                startAngle = -90f,
                sweepAngle = 360f * progress.coerceIn(0f, 1f),
                useCenter = false,
                topLeft = Offset(c.x - r, c.y - r),
                size = Size(r * 2f, r * 2f),
                style = Stroke(width = strokeW, cap = StrokeCap.Round),
            )
        }
        val k = size.minDimension / 40f
        if (progress >= 1f) {
            val check = androidx.compose.ui.graphics.Path().apply {
                moveTo(13f * k, 20f * k)
                lineTo(17f * k, 24f * k)
                lineTo(27f * k, 16f * k)
            }
            drawPath(check, accent, style = Stroke(width = 2f * k, cap = StrokeCap.Round, join = StrokeJoin.Round))
        } else {
            val arrow = androidx.compose.ui.graphics.Path().apply {
                moveTo(20f * k, 24f * k)
                lineTo(20f * k, 16f * k)
                moveTo(16f * k, 20f * k)
                lineTo(20f * k, 16f * k)
                lineTo(24f * k, 20f * k)
            }
            drawPath(arrow, glyph, style = Stroke(width = 1.8f * k, cap = StrokeCap.Round, join = StrokeJoin.Round))
        }
    }
}
