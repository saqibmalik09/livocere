package app.xani.feature.profile

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp
import app.xani.R
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

internal object ProfileIco {
    @Composable
    fun Foot(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Ellipse(12f, 19f, 5.5f, 3.5f, fill(tint.copy(alpha = 0.85f))),
            VShape.Ellipse(7.5f, 11.5f, 2.2f, 2.8f, fill(tint.copy(alpha = 0.85f))),
            VShape.Ellipse(10.8f, 9.5f, 1.7f, 2.4f, fill(tint.copy(alpha = 0.85f))),
            VShape.Ellipse(13.8f, 9.8f, 1.5f, 2.1f, fill(tint.copy(alpha = 0.85f))),
            VShape.Ellipse(16.4f, 11f, 1.3f, 1.9f, fill(tint.copy(alpha = 0.85f))),
            VShape.Ellipse(18.2f, 12.8f, 1.1f, 1.6f, fill(tint.copy(alpha = 0.85f))),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Hamburger(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(2f, 5f, 18f, 2f, 1f, fill(tint)),
            VShape.Box(2f, 10f, 18f, 2f, 1f, fill(tint)),
            VShape.Box(2f, 15f, 18f, 2f, 1f, fill(tint)),
        ),
        viewport = 22f,
        modifier = Modifier.size(size),
    )

    /**
     * Settings cog: eight even teeth and a punched hub. One filled contour so
     * the hole is a winding cut, not a stroked blob of a fill-only path.
     */
    @Composable
    fun Gear(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M9.26 5.39L10.6 2.05L13.4 2.05L14.74 5.39L18.05 3.97L20.03 5.95L18.61 9.26L21.95 10.6L21.95 13.4L18.61 14.74L20.03 18.05L18.05 20.03L14.74 18.61L13.4 21.95L10.6 21.95L9.26 18.61L5.95 20.03L3.97 18.05L5.39 14.74L2.05 13.4L2.05 10.6L5.39 9.26L3.97 5.95L5.95 3.97Z " +
                    "M12 8.7C10.18 8.7 8.7 10.18 8.7 12C8.7 13.82 10.18 15.3 12 15.3C13.82 15.3 15.3 13.82 15.3 12C15.3 10.18 13.82 8.7 12 8.7Z",
                fill(tint),
            ),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Wallet beans chip. */
    @Composable
    fun Bean(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M7 5c4.2-1.6 10 1.2 11.2 6.4 1.2 5.2-2.4 9.8-7.2 10.2C6.4 22 3 17.6 3.6 12.2 4 8.4 5.4 5.8 7 5z", fill(tint.copy(alpha = 0.18f))),
            VShape.D("M7 5c4.2-1.6 10 1.2 11.2 6.4 1.2 5.2-2.4 9.8-7.2 10.2C6.4 22 3 17.6 3.6 12.2 4 8.4 5.4 5.8 7 5z", stroke(tint, 1.6f)),
            VShape.D("M9 8c2.4 1.6 4.6 4.2 5.4 7.4", stroke(tint, 1.4f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** My Props tile: sparkle wand. */
    @Composable
    fun Wand(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M5 19l9.2-9.2", stroke(tint, 1.8f)),
            VShape.D("M14.8 8.4l2.4-2.4 1.6 1.6-2.4 2.4z", fill(tint)),
            VShape.D("M16.2 3.2l.7 1.7 1.7.7-1.7.7-.7 1.7-.7-1.7-1.7-.7 1.7-.7z", fill(tint)),
            VShape.D("M20.4 9.2l.5 1.2 1.2.5-1.2.5-.5 1.2-.5-1.2-1.2-.5 1.2-.5z", fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Medal list row. */
    @Composable
    fun Medal(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M8 3h8l-2.2 6.2H10.2z", stroke(tint, 1.6f)),
            VShape.Circle(12f, 15.2f, 5.2f, fill(tint.copy(alpha = 0.16f))),
            VShape.Circle(12f, 15.2f, 5.2f, stroke(tint, 1.6f)),
            VShape.D("M12 12.6l1 2 2.2.3-1.6 1.5.4 2.2L12 17.5l-2 1.1.4-2.2-1.6-1.5 2.2-.3z", fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Share(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(18f, 5f, 3f, stroke(tint, 1.8f)),
            VShape.Circle(6f, 12f, 3f, stroke(tint, 1.8f)),
            VShape.Circle(18f, 19f, 3f, stroke(tint, 1.8f)),
            VShape.D("M8.59 13.51l6.83 3.98M15.41 6.51l-6.82 3.98", stroke(tint, 1.8f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun ShareMini(tint: Color, size: Dp = rdp(14)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(10f, 2f, 2f, stroke(tint, 1.3f)),
            VShape.Circle(2f, 7f, 2f, stroke(tint, 1.3f)),
            VShape.Circle(10f, 12f, 2f, stroke(tint, 1.3f)),
            VShape.D("M4 6l4-3M4 8l4 3", stroke(tint, 1.3f)),
        ),
        viewport = 14f,
        modifier = Modifier.size(size),
    )

    /** Keep the share card: arrow into a tray. */
    @Composable
    fun Download(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M12 3v11m0 0l-4.2-4.2M12 14l4.2-4.2", stroke(tint, 1.8f)),
            VShape.D("M4 16v2.5A2.5 2.5 0 006.5 21h11a2.5 2.5 0 002.5-2.5V16", stroke(tint, 1.8f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Verified(size: Dp = rdp(11)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(5.5f, 5.5f, 5.5f, fill(ProfileTokens.Accent)),
            VShape.D("M3 5.5l1.8 1.8 3.2-3.6", stroke(Color.White, 1.5f)),
        ),
        viewport = 11f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Chevron(tint: Color, size: Dp = rdp(15)) = VectorCanvas(
        shapes = listOf(VShape.D("M5 3l5 4.5L5 12", stroke(tint, 1.6f))),
        viewport = 15f,
        modifier = Modifier.size(size),
    )

    /**
     * Wallet row: a stack of coins. Plural reads as a balance, and three flat
     * ellipses stay crisp where a medallion's engraved glyph turns to mush.
     */
    @Composable
    fun Coin(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M4.4 8.4v7.2c0 1.5 3.4 2.7 7.6 2.7s7.6-1.2 7.6-2.7V8.4z", fill(tint.copy(alpha = 0.16f))),
            VShape.D("M4.4 8.4v7.2c0 1.5 3.4 2.7 7.6 2.7s7.6-1.2 7.6-2.7V8.4", stroke(tint, 1.7f)),
            VShape.Ellipse(12f, 8.4f, 7.6f, 2.7f, fill(tint.copy(alpha = 0.22f))),
            VShape.Ellipse(12f, 8.4f, 7.6f, 2.7f, stroke(tint, 1.7f)),
            VShape.D("M4.4 12c0 1.5 3.4 2.7 7.6 2.7s7.6-1.2 7.6-2.7", stroke(tint, 1.4f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Gold coin used on the Me wallet and gifting/sending totals. */
    @Composable
    fun ProfileCoin(size: Dp = rdp(22)) = Image(
        painter = painterResource(R.drawable.profile_coin),
        contentDescription = null,
        modifier = Modifier.size(size),
        contentScale = ContentScale.Fit,
    )

    /** Pink gem used wherever receiving / earnings diamonds are shown. */
    @Composable
    fun ReceiveDiamond(size: Dp = rdp(22)) = Image(
        painter = painterResource(R.drawable.receive_diamond),
        contentDescription = null,
        modifier = Modifier.size(size),
        contentScale = ContentScale.Fit,
    )

    /** Wallet row: brilliant-cut gem — crown, girdle, pavilion to a point. */
    @Composable
    fun Diamond(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M7.6 4.4h8.8L20 9.6 12 20.4 4 9.6z", fill(tint.copy(alpha = 0.16f))),
            VShape.D("M7.6 4.4h8.8L20 9.6 12 20.4 4 9.6z", stroke(tint, 1.7f)),
            VShape.D("M4 9.6h16", stroke(tint, 1.5f)),
            VShape.D("M7.6 4.4l2.2 5.2L12 20.4l2.2-10.8 2.2-5.2", stroke(tint, 1.3f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /**
     * Wallet tile: a wallet with a coin in its card pocket — money kept, not a
     * card reader. Same geometry the shelf's Wallet box draws, so the two read
     * as one thing.
     */
    @Composable
    fun Wallet(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(3f, 6f, 18f, 13f, 3.2f, fill(tint, 0.16f)),
            VShape.Box(3f, 6f, 18f, 13f, 3.2f, stroke(tint, 1.8f)),
            VShape.D("M3 9.6h12.5", stroke(tint, 1.5f)),
            VShape.Box(13.5f, 10.6f, 7.5f, 4.6f, 1.8f, stroke(tint, 1.6f)),
            VShape.Circle(17.2f, 12.9f, 1.2f, fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Store / My Bag: shopping bag with simple geometry (no nested arcs). */
    @Composable
    fun Store(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(5f, 9f, 14f, 11f, 2f, stroke(tint, 1.6f)),
            VShape.D("M9 9V7.2C9 5.5 10.3 4.2 12 4.2S15 5.5 15 7.2V9", stroke(tint, 1.6f)),
            VShape.D("M5 12.5h14", stroke(tint, 1.4f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Back(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(VShape.D("M14 4L7 11l7 7", stroke(tint, 2f))),
        viewport = 22f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Close(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        shapes = listOf(VShape.D("M4 4l12 12M16 4L4 16", stroke(tint, 1.8f))),
        viewport = 20f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Edit(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z",
                stroke(tint, 1.7f),
            ),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Camera(tint: Color, size: Dp = rdp(14)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M23 19a2 2 0 01-2 2H3a2 2 0 01-2-2V8a2 2 0 012-2h4l2-3h6l2 3h4a2 2 0 012 2z", stroke(tint, 1.8f)),
            VShape.Circle(12f, 13f, 4f, stroke(tint, 1.8f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** My Live tile: video camera body + lens wedge. */
    @Composable
    fun Live(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(2.8f, 6.4f, 12.4f, 11.2f, 2.6f, fill(tint, 0.16f)),
            VShape.Box(2.8f, 6.4f, 12.4f, 11.2f, 2.6f, stroke(tint, 1.8f)),
            VShape.D("M15.2 10.2l5.4-2.9v9.4l-5.4-2.9z", fill(tint, 0.16f)),
            VShape.D("M15.2 10.2l5.4-2.9v9.4l-5.4-2.9z", stroke(tint, 1.8f)),
            VShape.Circle(6.4f, 12f, 1.5f, fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Rewards tile: cup, handles, stem. */
    @Composable
    fun Trophy(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M7 5h10v4.2c0 3.2-2.2 5.3-5 5.3S7 12.4 7 9.2z", fill(tint, 0.16f)),
            VShape.D("M7 5h10v4.2c0 3.2-2.2 5.3-5 5.3S7 12.4 7 9.2z", stroke(tint, 1.7f)),
            VShape.D("M7 6.2H5.2A2.2 2.2 0 003 8.4c0 1.6 1.1 2.6 2.8 2.6H7", stroke(tint, 1.6f)),
            VShape.D("M17 6.2h1.8A2.2 2.2 0 0121 8.4c0 1.6-1.1 2.6-2.8 2.6H17", stroke(tint, 1.6f)),
            VShape.D("M12 14.5v3", stroke(tint, 1.7f)),
            VShape.D("M8.5 20h7", stroke(tint, 2f)),
            VShape.D("M9.6 17.5h4.8", stroke(tint, 1.5f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Check(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(VShape.D("M5 13l4 4L19 7", stroke(tint, 2.2f))),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Orange ID-card mark on live profile sheets. */
    @Composable
    fun IdMark(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(3f, 5f, 18f, 14f, 2.4f, stroke(tint, 1.7f)),
            VShape.Ellipse(8.4f, 12f, 2.3f, 2.3f, fill(tint)),
            VShape.Box(12.2f, 9.2f, 6.4f, 1.5f, 0.7f, fill(tint)),
            VShape.Box(12.2f, 12.2f, 5.2f, 1.5f, 0.7f, fill(tint)),
            VShape.Box(12.2f, 15.2f, 4.2f, 1.5f, 0.7f, fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun CopyLink(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(9f, 9f, 13f, 13f, 2f, stroke(tint, 1.7f)),
            VShape.D("M5 15H4a2 2 0 01-2-2V4a2 2 0 012-2h9a2 2 0 012 2v1", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Logout(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D(
                "M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1",
                stroke(tint, 1.7f),
            ),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Play(tint: Color, size: Dp = rdp(10)) = VectorCanvas(
        shapes = listOf(VShape.D("M2 1L9 5 2 9z", fill(tint))),
        viewport = 10f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun HeartSmall(tint: Color, size: Dp = rdp(10)) = VectorCanvas(
        shapes = listOf(VShape.D(HeartPath, fill(tint))),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Profile visits: who has been looking. */
    @Composable
    fun Eye(tint: Color, size: Dp = rdp(20)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12z", stroke(tint, 1.7f)),
            VShape.Circle(12f, 12f, 2.8f, stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Message(tint: Color, size: Dp = rdp(16)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M21 11.5a8.4 8.4 0 01-9 8.4 9.5 9.5 0 01-2.7-.4L4 21l1.5-4.2A8.2 8.2 0 013 11.5C3 6.8 7 3 12 3s9 3.8 9 8.5z", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun Path(d: String, tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(VShape.D(d, stroke(tint, 1.7f))),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Face verification: head and shoulders — circle plus a cubic curve, no arcs. */
    @Composable
    fun Face(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(12f, 8.2f, 3.6f, stroke(tint, 1.6f)),
            VShape.D("M4.8 20C5.6 16.7 8.5 14.7 12 14.7C15.5 14.7 18.4 16.7 19.2 20", stroke(tint, 1.6f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** History: a clock face wound back by an arrow — "what happened before". */
    @Composable
    fun History(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8", stroke(tint, 1.7f)),
            VShape.D("M3 3v5h5", stroke(tint, 1.7f)),
            VShape.D("M12 7v5l4 2", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Transaction history: a receipt — rounded slip, zigzag foot, three lines. */
    @Composable
    fun Receipt(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M6 3h12v18l-2-1.6-2 1.6-2-1.6-2 1.6-2-1.6L6 21z", stroke(tint, 1.6f)),
            VShape.Line(9f, 8f, 15f, 8f, stroke(tint, 1.5f)),
            VShape.Line(9f, 11.5f, 15f, 11.5f, stroke(tint, 1.5f)),
            VShape.Line(9f, 15f, 13f, 15f, stroke(tint, 1.5f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Roles: an org chart — one node over two, joined by a bracket. */
    @Composable
    fun Roles(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(9f, 3f, 6f, 5f, 1.5f, stroke(tint, 1.6f)),
            VShape.Box(3f, 16f, 6f, 5f, 1.5f, stroke(tint, 1.6f)),
            VShape.Box(15f, 16f, 6f, 5f, 1.5f, stroke(tint, 1.6f)),
            VShape.D("M12 8v4M6 16v-4h12v4", stroke(tint, 1.6f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    /** Find friends: two people — a near head and shoulders, a second behind. */
    @Composable
    fun People(tint: Color, size: Dp = rdp(18)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(9f, 8f, 3.4f, stroke(tint, 1.6f)),
            VShape.D("M2.5 20c0-3.6 2.9-6 6.5-6s6.5 2.4 6.5 6", stroke(tint, 1.6f)),
            VShape.D("M15.5 4.9c1.6.4 2.6 1.7 2.6 3.1s-1 2.7-2.6 3.1", stroke(tint, 1.6f)),
            VShape.D("M17.3 14.3c2.5.6 4.2 2.7 4.2 5.7", stroke(tint, 1.6f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun GridTab(tint: Color) = VectorCanvas(
        shapes = listOf(
            VShape.Box(2f, 2f, 6f, 6f, 1f, stroke(tint, 1.4f)),
            VShape.Box(10f, 2f, 6f, 6f, 1f, stroke(tint, 1.4f)),
            VShape.Box(2f, 10f, 6f, 6f, 1f, stroke(tint, 1.4f)),
            VShape.Box(10f, 10f, 6f, 6f, 1f, stroke(tint, 1.4f)),
        ),
        viewport = 18f,
        modifier = Modifier.size(rdp(18)),
    )

    @Composable
    fun LockTab(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(7f, 11f, 10f, 9f, 1.8f, stroke(tint, 1.6f)),
            VShape.D("M9.2 11V8.4C9.2 6.9 10.4 5.6 12 5.6C13.6 5.6 14.8 6.9 14.8 8.4V11", stroke(tint, 1.6f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun SaveTab(tint: Color) = VectorCanvas(
        shapes = listOf(VShape.D("M6 3h12v18l-6-4-6 4V3z", stroke(tint, 1.6f))),
        viewport = 24f,
        modifier = Modifier.size(rdp(22)),
    )

    @Composable
    fun HeartTab(tint: Color) = VectorCanvas(
        shapes = listOf(VShape.D(HeartPath, stroke(tint, 1.6f))),
        viewport = 24f,
        modifier = Modifier.size(rdp(22)),
    )

    /** Me colorful grid: Task / Rewards. */
    @Composable
    fun MeCalendar(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(4.2f, 6.2f, 15.6f, 13.6f, 2.8f, fill(Color.White)),
            VShape.Box(8.2f, 3.4f, 1.8f, 4.4f, 0.8f, fill(Color.White)),
            VShape.Box(14f, 3.4f, 1.8f, 4.4f, 0.8f, fill(Color.White)),
            VShape.Box(7.2f, 12.2f, 3.2f, 2.4f, 0.6f, fill(Color(0x33FFFFFF))),
            VShape.Box(11.4f, 12.2f, 3.2f, 2.4f, 0.6f, fill(Color(0x33FFFFFF))),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeGem(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(VShape.D("M12 3.2L20.4 12 12 20.8 3.6 12z", fill(Color.White))),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeHeart(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(VShape.D(HeartPath, fill(Color.White))),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MePad(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(2.8f, 9f, 18.4f, 9.2f, 4.4f, fill(Color.White)),
            VShape.Circle(8.2f, 13.6f, 1.3f, fill(Color(0x332563EB))),
            VShape.Circle(16.4f, 12.4f, 1.1f, fill(Color(0x332563EB))),
            VShape.Circle(18.2f, 14.4f, 1.1f, fill(Color(0x332563EB))),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MePack(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(6f, 7.6f, 12f, 13.2f, 3.2f, fill(Color.White)),
            VShape.D("M9.2 7.6V6.2C9.2 4.6 10.4 3.6 12 3.6s2.8 1 2.8 2.6v1.4", stroke(Color.White, 1.8f)),
            VShape.Box(10.4f, 12.2f, 3.2f, 4.4f, 1f, fill(Color(0x337C3AED))),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeShop(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M3.6 10.2L12 4.2l8.4 6H3.6z", fill(Color.White)),
            VShape.Box(5.6f, 10.2f, 12.8f, 10.2f, 1.6f, fill(Color.White)),
            VShape.Box(10.2f, 14.4f, 3.6f, 6f, 0.8f, fill(Color(0x330EA5E9))),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeHost(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(11.2f, 8f, 3.4f, fill(Color.White)),
            VShape.D("M4.6 20c.6-3.6 3.4-5.6 6.6-5.6s6 2 6.6 5.6H4.6z", fill(Color.White)),
            VShape.D("M17.6 5.2l.9 1.8 2 .3-1.4 1.4.3 2-1.8-1-1.8 1 .3-2-1.4-1.4 2-.3z", fill(Color.White)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeFlag(size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M6.4 3.6v16.8", stroke(Color.White, 2f)),
            VShape.D("M6.8 4.2h11.2l-2.4 4.2 2.4 4.2H6.8z", fill(Color.White)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeMedal(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M8.2 3.4h7.6L14 10H10z", stroke(tint, 1.6f)),
            VShape.Circle(12f, 15.2f, 5f, stroke(tint, 1.6f)),
            VShape.D("M12 12.8l1 2 2.2.3-1.6 1.5.4 2.1L12 17.6l-2 1.1.4-2.1-1.6-1.5 2.2-.3z", stroke(tint, 1.3f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeShield(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M12 3.4l8 3.2v6.4c0 4.6-3.4 7.4-8 9-4.6-1.6-8-4.4-8-9V6.6z", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeJoin(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(3.6f, 5.2f, 9.6f, 13.6f, 1.8f, stroke(tint, 1.6f)),
            VShape.D("M13.6 12h6.4m0 0l-2.4-2.4M20 12l-2.4 2.4", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeSmile(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(12f, 12f, 7.4f, stroke(tint, 1.6f)),
            VShape.Circle(9.2f, 10.2f, 0.9f, fill(tint)),
            VShape.Circle(14.8f, 10.2f, 0.9f, fill(tint)),
            VShape.D("M8.6 14.2c1 1.6 2.6 2.4 3.4 2.4s2.4-.8 3.4-2.4", stroke(tint, 1.5f)),
            VShape.D("M17.6 5.4l.6 1.2 1.3.2-1 1 .2 1.3-1.1-.6-1.1.6.2-1.3-1-1 1.3-.2z", fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeHelp(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Circle(12f, 12f, 8f, stroke(tint, 1.6f)),
            VShape.D("M9.4 9.2c.4-1.6 1.8-2.5 3.4-2.5 1.8 0 3.2 1.1 3.2 2.8 0 1.6-1.2 2.3-2.4 2.9-1 .5-1.4 1-1.4 2", stroke(tint, 1.6f)),
            VShape.Circle(12.2f, 17.4f, 0.9f, fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeHeadset(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.D("M5.2 13.2V12A6.8 6.8 0 0112 5.2 6.8 6.8 0 0118.8 12v1.2", stroke(tint, 1.7f)),
            VShape.Box(3.4f, 12.4f, 3.8f, 6.2f, 1.6f, stroke(tint, 1.6f)),
            VShape.Box(16.8f, 12.4f, 3.8f, 6.2f, 1.6f, stroke(tint, 1.6f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeHex(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(VShape.D("M12 3.4L20.2 8v8L12 20.6 3.8 16V8z", stroke(tint, 1.7f))),
        viewport = 24f,
        modifier = Modifier.size(size),
    )

    @Composable
    fun MeDevice(tint: Color, size: Dp = rdp(22)) = VectorCanvas(
        shapes = listOf(
            VShape.Box(3.4f, 4.8f, 17.2f, 11.6f, 2f, stroke(tint, 1.6f)),
            VShape.D("M8.4 19.4h7.2M12 16.4v3", stroke(tint, 1.6f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )
}

private const val HeartPath =
    "M12 20.2C6.4 15.6 3.8 12.9 3.8 9.4C3.8 6.9 5.7 5.1 8.1 5.1C9.6 5.1 11 5.9 12 7.3C13 5.9 14.4 5.1 15.9 5.1C18.3 5.1 20.2 6.9 20.2 9.4C20.2 12.9 17.6 15.6 12 20.2Z"
