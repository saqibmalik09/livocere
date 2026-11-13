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
import app.xani.R
import app.xani.i18n.Copy
import app.xani.ui.components.RoyalIcon
import app.xani.ui.components.XaniText
import app.xani.ui.components.pressable
import app.xani.ui.system.LocalSystemNav
import app.xani.ui.theme.Colors
import app.xani.ui.theme.Dark
import app.xani.ui.theme.Type
import app.xani.ui.theme.rdp
import app.xani.ui.vector.VShape
import app.xani.ui.vector.VectorCanvas
import app.xani.ui.vector.fill
import app.xani.ui.vector.stroke

/** Content row height (not including system-nav inset). Keep in lockstep with [feedBottomReserve]. */
private const val MainBarContentDp = 51

/**
 * Live-directory copper wash, darkened into the bar. Top of the fill is a
 * warm brown (same 9A3412 / 7C2D12 family as the Home Live top fade); it
 * sinks into [Dark.Background] at the system-nav edge. Alpha stays ~0.96 so
 * Chat's light list cannot read as a white slab. Same brush on every tab.
 */
private val MainBarFill = Brush.verticalGradient(
    0.00f to Color(0xF53E1A10),
    0.22f to Color(0xF524140E),
    0.55f to Color(0xF50E0A0C),
    1.00f to Dark.Background.copy(alpha = 0.96f),
)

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
    // Always Home-dark chrome. Inbox is a light list; switching this bar to
    // Colors.Background made Chat look like a white slab under a black Create blob.
    val light = false

    Column(
        modifier = modifier
            .fillMaxWidth()
            .background(MainBarFill),
    ) {
        Box(
            Modifier
                .fillMaxWidth()
                .height(1.dp)
                .background(Color(0x33F5C14A)),
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .height(rdp(MainBarContentDp))
                .padding(start = rdp(6), end = rdp(6), bottom = rdp(2)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceAround,
        ) {
            if (showHome) {
                NavItem(
                    label = copy.t(Copy.TabHome),
                    active = tab == MainTab.Home,
                    light = light,
                    onClick = { onTab(MainTab.Home) },
                ) { tint, on -> HomeGlyph(tint, on) }
            }

            if (showFeed) {
                NavItem(
                    label = copy.t(Copy.TabFeed),
                    active = tab == MainTab.Feed,
                    light = light,
                    onClick = { onTab(MainTab.Feed) },
                ) { tint, on -> FeedGlyph(tint, on) }
            }

            if (showGames) {
                NavItem(
                    label = copy.t(Copy.TabGames),
                    active = tab == MainTab.Games,
                    light = light,
                    onClick = { onTab(MainTab.Games) },
                ) { tint, _ -> GamesGlyph(tint) }
            }

            if (showCreate) {
                CreateItem(
                    label = copy.t(Copy.TabCreate),
                    active = tab == MainTab.Create,
                    light = light,
                    onClick = { onTab(MainTab.Create) },
                )
            }

            if (showInbox) {
                NavItem(
                    label = copy.t(Copy.TabInbox),
                    active = tab == MainTab.Inbox,
                    light = light,
                    onClick = { onTab(MainTab.Inbox) },
                    badge = inboxUnread,
                ) { tint, on -> InboxGlyph(tint, on) }
            }

            NavItem(
                label = copy.t(Copy.TabProfile),
                active = tab == MainTab.Profile,
                light = light,
                onClick = { onTab(MainTab.Profile) },
            ) { tint, _ -> ProfileGlyph(tint) }
        }
        Spacer(Modifier.height(inset))
    }
}

@Composable
private fun NavItem(
    label: String,
    active: Boolean,
    light: Boolean,
    onClick: () -> Unit,
    badge: Int = 0,
    icon: @Composable (Color, Boolean) -> Unit,
) {
    val on = if (light) Colors.Text else Color.White
    val tint = if (active) Dark.Gold else on.copy(alpha = 0.42f)
    Box(
        modifier = Modifier
            .sizeIn(minWidth = 48.dp, minHeight = 48.dp)
            .semantics { contentDescription = label }
            .pressable(role = Role.Tab, pressedScale = 1f, onClick = onClick)
            .padding(vertical = rdp(2)),
        contentAlignment = Alignment.Center,
    ) {
        Box(contentAlignment = Alignment.Center) {
            icon(tint, active)
            if (badge > 0) {
                Box(
                    Modifier
                        .align(Alignment.TopEnd)
                        .size(rdp(14))
                        .clip(RoundedCornerShape(rdp(7)))
                        .background(Dark.Accent),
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
private fun HomeGlyph(tint: Color, filled: Boolean) {
    RoyalIcon(R.drawable.royal_icon_crown, rdp(28))
}

/** Reel / play-in-a-frame glyph for the Feed tab (For You / Following reels). */
@Composable
private fun FeedGlyph(tint: Color, filled: Boolean) {
    RoyalIcon(R.drawable.royal_icon_planet, rdp(26))
}

@Composable
private fun GamesGlyph(tint: Color) {
    RoyalIcon(R.drawable.royal_icon_game, rdp(28))
}

@Composable
private fun InboxGlyph(tint: Color, active: Boolean) {
    RoyalIcon(R.drawable.royal_icon_chat, rdp(26))
}

@Composable
private fun ProfileGlyph(tint: Color) {
    RoyalIcon(R.drawable.royal_icon_smile, rdp(26))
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
