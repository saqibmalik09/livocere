package app.xani.feature.main

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.navigationBars
import app.xani.i18n.Copy
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.system.LocalSystemNav
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

/** Content row height (not including system-nav inset). Keep in lockstep with [feedBottomReserve]. */
private const val MainBarContentDp = 66

private val NavOn = Color(0xFFB44CFF)
private val NavOff = Color(0xFF3A3A42)

val LocalFeedBottomReserve = compositionLocalOf { MainBarContentDp.dp }

@Composable
fun feedBottomReserve(): Dp {
    val density = LocalDensity.current
    val floor = LocalSystemNav.current.bottomFloorPx
    val nav = WindowInsets.navigationBars.getBottom(density)
    val inset = with(density) { maxOf(nav, floor).toDp() }
    return rdp(MainBarContentDp) + inset
}

@Composable
fun MainBottomBar(
    tab: MainTab,
    onTab: (MainTab) -> Unit,
    copy: Copy,
    modifier: Modifier = Modifier,
    showHome: Boolean = true,
    showFeed: Boolean = true,
    showGames: Boolean = true,
    showCreate: Boolean = true,
    showInbox: Boolean = true,
    inboxUnread: Int = 0,
) {
    val density = LocalDensity.current
    val floor = LocalSystemNav.current.bottomFloorPx
    val nav = WindowInsets.navigationBars.getBottom(density)
    val inset = with(density) { maxOf(nav, floor).toDp() }

    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(Color.White),
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(1.dp)
                .background(Color(0xFFEDEDF3)),
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(rdp(MainBarContentDp))
                .padding(start = rdp(4), end = rdp(4), top = rdp(6), bottom = rdp(4)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceAround,
        ) {
            if (showHome) {
                NavItem(
                    label = copy.t(Copy.TabLive),
                    active = tab == MainTab.Home,
                    onClick = { onTab(MainTab.Home) },
                ) { tint -> LiveNavGlyph(tint) }
            }
            NavItem(
                label = copy.t(Copy.TabPartyNav),
                active = tab == MainTab.Party,
                onClick = { onTab(MainTab.Party) },
            ) { tint -> PartyNavGlyph(tint, tab == MainTab.Party) }
            if (showFeed) {
                NavItem(
                    label = copy.t(Copy.TabMoments),
                    active = tab == MainTab.Feed,
                    onClick = { onTab(MainTab.Feed) },
                ) { tint -> MomentsNavGlyph(tint) }
            }
            if (showInbox) {
                NavItem(
                    label = copy.t(Copy.TabMessage),
                    active = tab == MainTab.Inbox,
                    onClick = { onTab(MainTab.Inbox) },
                    badge = inboxUnread,
                ) { tint -> MessageNavGlyph(tint, tab == MainTab.Inbox) }
            }
            NavItem(
                label = copy.t(Copy.TabMe),
                active = tab == MainTab.Profile,
                onClick = { onTab(MainTab.Profile) },
            ) { tint -> MeNavGlyph(tint) }
        }
        Spacer(Modifier.height(inset))
    }
}

@Composable
private fun NavItem(
    label: String,
    active: Boolean,
    onClick: () -> Unit,
    badge: Int = 0,
    icon: @Composable (Color) -> Unit,
) {
    val tint = if (active) NavOn else NavOff
    Column(
        modifier = Modifier
            .sizeIn(minWidth = 60.dp, minHeight = 54.dp)
            .semantics { contentDescription = label }
            .pressable(role = Role.Tab, pressedScale = 1f, onClick = onClick),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Box(contentAlignment = Alignment.Center) {
            icon(tint)
            if (badge > 0) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .offset(x = rdp(6), y = rdp(-4))
                        .size(rdp(14))
                        .clip(RoundedCornerShape(rdp(7)))
                        .background(Color(0xFFFF4D6A)),
                    contentAlignment = Alignment.Center,
                ) {
                    XaniText(
                        text = if (badge > 9) "9+" else badge.toString(),
                        style = Type.LabelBold,
                        color = Color.White,
                        fontSizeOverride = 8f,
                    )
                }
            }
        }
        XaniText(
            label,
            Type.LabelBold,
            color = tint,
            fontSizeOverride = 11f,
            modifier = Modifier.padding(top = rdp(3)),
            maxLines = 1,
        )
    }
}

@Composable
private fun CreateItem(
    label: String,
    active: Boolean,
    light: Boolean,
    onClick: () -> Unit,
) {
    val goldHi = if (active) Color(0xFFFFF8D6) else Color(0xFFFFF1A0)
    val goldMid = if (active) Color(0xFFFFD54F) else Color(0xFFF5C14A)
    val goldLo = if (active) Color(0xFFF59E0B) else Color(0xFFE08A14)
    val goldDeep = if (active) Color(0xFFB45309) else Color(0xFFC2410C)
    val redHi = if (light) Color(0xFFFB7185) else Color(0xFFF43F5E)
    val redMid = if (light) Color(0xFFE11D48) else Color(0xFFBE123C)
    val redDeep = Color(0xFF9F1239)
    val interaction = remember { MutableInteractionSource() }
    val petalPath = remember { Path() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.96f else 1f,
        animationSpec = spring(dampingRatio = 0.78f, stiffness = 2800f),
        label = "createPress",
    )
    Box(
        modifier = Modifier
            .sizeIn(minWidth = 56.dp, minHeight = 48.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier.size(rdp(44.2f)),
            contentAlignment = Alignment.Center,
        ) {
            Canvas(Modifier.size(rdp(44.2f))) {
                val glow = size.minDimension * 0.5f
                drawCircle(
                    brush = Brush.radialGradient(
                        colorStops = arrayOf(
                            0.00f to Color(0x40F5C14A),
                            0.58f to Color(0x18E08A14),
                            1.00f to Color.Transparent,
                        ),
                        center = center,
                        radius = glow,
                    ),
                    radius = glow,
                )
                drawCreateMedallion(
                    goldHi = goldHi,
                    goldMid = goldMid,
                    goldLo = goldLo,
                    goldDeep = goldDeep,
                    redHi = redHi,
                    redMid = redMid,
                    redDeep = redDeep,
                    plusHi = Color(0xFFFFFBE6),
                    plusLo = Color(0xFFFBBF24),
                    petal = petalPath,
                )
            }
            JewelSpark(
                color = Color.White,
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .size(rdp(10))
                    .offset(x = rdp(1), y = rdp(1)),
            )
            JewelSpark(
                color = Color(0xFFFFF3C4),
                modifier = Modifier
                    .align(Alignment.TopStart)
                    .size(rdp(7))
                    .offset(x = rdp(3), y = rdp(9)),
            )
            JewelSpark(
                color = Color(0xFFFFE082),
                modifier = Modifier
                    .align(Alignment.CenterEnd)
                    .size(rdp(6))
                    .offset(x = rdp(1), y = rdp(11)),
            )
        }
        Box(
            Modifier
                .size(rdp(38))
                .clip(CircleShape)
                .semantics { contentDescription = label }
                .clickable(
                    interactionSource = interaction,
                    indication = null,
                    role = Role.Tab,
                    onClick = onClick,
                ),
        )
    }
}

@Composable
private fun JewelSpark(color: Color, modifier: Modifier) {
    VectorCanvas(
        shapes = listOf(
            VShape.D("M7 1l1.4 3.4L12 5.8 8.4 7.2 7 10.6 5.6 7.2 2 5.8l3.6-1.4z", fill(color)),
        ),
        viewport = 14f,
        modifier = modifier,
    )
}

private fun DrawScope.drawCreateMedallion(
    goldHi: Color,
    goldMid: Color,
    goldLo: Color,
    goldDeep: Color,
    redHi: Color,
    redMid: Color,
    redDeep: Color,
    plusHi: Color,
    plusLo: Color,
    petal: Path,
) {
    val minD = size.minDimension
    val cx = size.width * 0.5f
    val cy = size.height * 0.5f
    val origin = Offset(cx, cy)
    val outerR = minD * 0.42f
    val innerR = minD * 0.30f
    val redR = minD * 0.248f
    val goldSun = Brush.radialGradient(
        colorStops = arrayOf(
            0.00f to goldHi,
            0.42f to goldMid,
            0.78f to goldLo,
            1.00f to goldDeep,
        ),
        center = origin,
        radius = outerR,
    )
    drawCircle(
        brush = Brush.radialGradient(
            colors = listOf(goldMid, goldDeep),
            center = origin,
            radius = innerR * 1.12f,
        ),
        radius = innerR * 1.08f,
        center = origin,
    )
    for (i in 0 until 12) {
        rotate(degrees = i * 30f, pivot = origin) {
            petal.rewind()
            petal.moveTo(cx, cy - innerR * 0.52f)
            petal.cubicTo(
                cx + minD * 0.11f, cy - innerR * 0.82f,
                cx + minD * 0.10f, cy - outerR * 0.78f,
                cx, cy - outerR,
            )
            petal.cubicTo(
                cx - minD * 0.10f, cy - outerR * 0.78f,
                cx - minD * 0.11f, cy - innerR * 0.82f,
                cx, cy - innerR * 0.52f,
            )
            petal.close()
            drawPath(petal, goldSun)
            drawPath(
                petal,
                goldDeep.copy(alpha = 0.55f),
                style = Stroke(width = minD * 0.012f, join = StrokeJoin.Round),
            )
        }
    }
    drawCircle(
        brush = Brush.radialGradient(
            colors = listOf(goldHi, goldMid, goldLo),
            center = Offset(cx - innerR * 0.18f, cy - innerR * 0.22f),
            radius = innerR * 1.15f,
        ),
        radius = innerR,
        center = origin,
    )
    drawCircle(
        color = goldDeep,
        radius = innerR,
        center = origin,
        style = Stroke(width = minD * 0.02f),
    )
    drawCircle(
        color = goldHi.copy(alpha = 0.8f),
        radius = innerR - minD * 0.016f,
        center = origin,
        style = Stroke(width = minD * 0.01f),
    )
    drawCircle(
        brush = Brush.radialGradient(
            colors = listOf(redHi, redMid, redDeep),
            center = Offset(cx - redR * 0.22f, cy - redR * 0.28f),
            radius = redR * 1.35f,
        ),
        radius = redR,
        center = origin,
    )
    drawCircle(
        color = Color(0x66000000),
        radius = redR,
        center = origin,
        style = Stroke(width = minD * 0.01f),
    )
    drawArc(
        color = Color.White.copy(alpha = 0.38f),
        startAngle = 200f,
        sweepAngle = 78f,
        useCenter = false,
        topLeft = Offset(cx - redR * 0.72f, cy - redR * 0.72f),
        size = Size(redR * 1.44f, redR * 1.44f),
        style = Stroke(width = minD * 0.018f, cap = StrokeCap.Round),
    )
    val arm = redR * 0.58f
    val plusW = minD * 0.078f
    drawLine(plusLo, Offset(cx, cy - arm), Offset(cx, cy + arm), plusW * 1.15f, StrokeCap.Round)
    drawLine(plusLo, Offset(cx - arm, cy), Offset(cx + arm, cy), plusW * 1.15f, StrokeCap.Round)
    drawLine(plusHi, Offset(cx, cy - arm), Offset(cx, cy + arm), plusW, StrokeCap.Round)
    drawLine(plusHi, Offset(cx - arm, cy), Offset(cx + arm, cy), plusW, StrokeCap.Round)
    drawLine(
        Color.White.copy(alpha = 0.45f),
        Offset(cx - plusW * 0.18f, cy - arm * 0.82f),
        Offset(cx - plusW * 0.18f, cy + arm * 0.12f),
        plusW * 0.28f,
        StrokeCap.Round,
    )
}

@Composable
private fun LiveNavGlyph(tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.Box(3f, 5.5f, 18f, 12.5f, 2.4f, stroke(tint, 1.7f)),
            VShape.D("M10 9.2l5.2 2.6-5.2 2.6z", fill(tint)),
            VShape.D("M9 19.4h6", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(rdp(28)),
    )
}

@Composable
private fun PartyNavGlyph(tint: Color, on: Boolean) {
    val horn = "M3.6 9.2L14.4 5.4v13.2L3.6 14.8z"
    val handle = "M7.6 14.6l-1.8 5.6h2.6l1.6-5.6z"
    VectorCanvas(
        shapes = if (on) {
            listOf(
                VShape.D(horn, fill(tint)),
                VShape.Box(2.2f, 9.2f, 2.4f, 5.6f, 1.2f, fill(tint)),
                VShape.D(handle, fill(tint)),
                VShape.D("M16.6 8.2c1.5 1.2 1.5 6.4 0 7.6", stroke(tint, 1.7f)),
                VShape.D("M18.8 6.4c2.3 1.8 2.3 9.4 0 11.2", stroke(tint, 1.7f)),
                VShape.D("M21 4.8c3.1 2.4 3.1 12 0 14.4", stroke(tint, 1.7f)),
            )
        } else {
            listOf(
                VShape.D(horn, stroke(tint, 1.65f)),
                VShape.Box(2.2f, 9.2f, 2.4f, 5.6f, 1.2f, stroke(tint, 1.65f)),
                VShape.D(handle, stroke(tint, 1.65f)),
                VShape.D("M16.6 8.2c1.5 1.2 1.5 6.4 0 7.6", stroke(tint, 1.55f)),
                VShape.D("M18.8 6.4c2.3 1.8 2.3 9.4 0 11.2", stroke(tint, 1.55f)),
            )
        },
        viewport = 24f,
        modifier = Modifier.size(rdp(28)),
    )
}

@Composable
private fun MomentsNavGlyph(tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(12f, 12f, 8.2f, stroke(tint, 1.7f)),
            VShape.D("M12 12l4.2-4.2M12 12l-1.6 5", stroke(tint, 1.7f)),
            VShape.Circle(12f, 12f, 1.3f, fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(rdp(28)),
    )
}

@Composable
private fun MessageNavGlyph(tint: Color, on: Boolean) {
    val body = "M4.4 6.2h15.2c1.3 0 2.4 1.1 2.4 2.4v8c0 1.3-1.1 2.4-2.4 2.4H10.2L4.4 21.6V8.6c0-1.3 1.1-2.4 2.4-2.4z"
    VectorCanvas(
        shapes = if (on) {
            listOf(VShape.D(body, fill(tint)))
        } else {
            listOf(VShape.D(body, stroke(tint, 1.7f)))
        },
        viewport = 24f,
        modifier = Modifier.size(rdp(28)),
    )
}

@Composable
private fun MeNavGlyph(tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.Circle(12f, 8f, 3.2f, stroke(tint, 1.7f)),
            VShape.D("M5.5 19.2c.6-3.4 3.2-5.2 6.5-5.2s5.9 1.8 6.5 5.2", stroke(tint, 1.7f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(rdp(28)),
    )
}

@Composable
internal fun GamesMark(size: Dp, tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.Box(2f, 7f, 20f, 12f, 4f, stroke(tint, 1.5f)),
            VShape.D("M9 11v4M7 13h4", stroke(tint, 1.5f)),
            VShape.Circle(15f, 13f, 1.2f, fill(tint)),
            VShape.Circle(17.5f, 11f, 1f, fill(tint)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )
}

@Composable
internal fun CreateMark(size: Dp, tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.D("M12 5.4v13.2M5.4 12h13.2", stroke(tint, 2.55f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )
}

@Composable
internal fun LiveGoFab(copy: Copy, onClick: () -> Unit, modifier: Modifier = Modifier, party: Boolean = false) {
    val wash = if (party) listOf(Color(0xFFFFC44D), Color(0xFFF59E0B), Color(0xFFE08A14))
    else listOf(Color(0xFF8B5CF6), Color(0xFF6D28D9))
    Row(
        modifier
            .clip(RoundedCornerShape(rdp(28)))
            .background(Brush.horizontalGradient(wash))
            .pressable(onClick = onClick)
            .padding(start = rdp(14), end = rdp(16), top = rdp(11), bottom = rdp(11)),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(rdp(6)),
    ) {
        VectorCanvas(
            shapes = listOf(
                VShape.Box(3f, 5f, 18f, 14f, 3f, stroke(Color.White, 1.6f)),
                VShape.D("M10 9.2l6 2.8-6 2.8z", fill(Color.White)),
            ),
            viewport = 24f,
            modifier = Modifier.size(rdp(18)),
        )
        XaniText(
            if (party) copy.t(Copy.PartyFab) else copy.t(Copy.LiveBadge),
            Type.LabelBold,
            color = Color.White,
            fontSizeOverride = 13f,
        )
    }
}

@Composable
internal fun InboxMark(size: Dp, tint: Color) {
    VectorCanvas(
        shapes = listOf(
            VShape.D("M4 4h16v12H4z", stroke(tint, 1.5f)),
            VShape.D("M4 4l8 8 8-8", stroke(tint, 1.5f)),
        ),
        viewport = 24f,
        modifier = Modifier.size(size),
    )
}
