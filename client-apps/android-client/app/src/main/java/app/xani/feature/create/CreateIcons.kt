package app.xani.feature.create

import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

object CreateIco {
    @Composable
    fun Music(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.D("M8 16.5V5.5l10-2v9", stroke(tint, 1.6f)),
            VShape.Circle(6.5f, 16.5f, 2.4f, fill(tint)),
            VShape.Circle(16.5f, 12.5f, 2.4f, fill(tint)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Flash(tint: Color, size: Dp = rdp(20), off: Boolean = false) = VectorCanvas(
        buildList {
            add(VShape.D("M12 2L6 13h5l-1 9 8-13h-5L12 2z", fill(tint)))
            if (off) add(VShape.Line(4f, 4f, 18f, 18f, stroke(tint, 1.8f)))
        },
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Grid(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        listOf(
            VShape.Box(3f, 3f, 6.5f, 6.5f, 1.2f, stroke(tint, 1.5f)),
            VShape.Box(12.5f, 3f, 6.5f, 6.5f, 1.2f, stroke(tint, 1.5f)),
            VShape.Box(3f, 12.5f, 6.5f, 6.5f, 1.2f, stroke(tint, 1.5f)),
            VShape.Box(12.5f, 12.5f, 6.5f, 6.5f, 1.2f, stroke(tint, 1.5f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Speed(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        listOf(
            VShape.D("M4 16a8 8 0 1 1 14 0", stroke(tint, 1.6f)),
            VShape.D("M11 16L16 9", stroke(tint, 1.7f)),
            VShape.Circle(11f, 16f, 1.4f, fill(tint)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Users(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.Circle(8f, 8f, 3.2f, stroke(tint, 1.5f)),
            VShape.D("M3 18c0-2.6 2.2-4.5 5-4.5s5 1.9 5 4.5", stroke(tint, 1.5f)),
            VShape.Circle(15.5f, 8.5f, 2.4f, stroke(tint, 1.4f)),
            VShape.D("M14 18c.4-2 2-3.4 4.2-3.4 1.2 0 2.2.4 3 1", stroke(tint, 1.4f)),
        ),
        22f,
        Modifier.size(size),
    )

    @Composable
    fun Photo(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        listOf(
            VShape.Box(3f, 5.5f, 16f, 12f, 2.2f, stroke(tint, 1.5f)),
            VShape.Circle(11f, 11.5f, 3.2f, stroke(tint, 1.5f)),
            VShape.D("M7 5.5l1.6-2h4.8L15 5.5", stroke(tint, 1.5f)),
        ),
        22f,
        Modifier.size(size),
    )
}
