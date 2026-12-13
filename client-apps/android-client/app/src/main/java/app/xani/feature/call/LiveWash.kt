package app.xani.feature.call

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import app.xani.R
import app.xani.core.media.RemoteImage
import app.xani.core.net.MediaConfig

/**
 * The live room's tinted backdrop — one recipe for every surface that paints
 * a room's colour: the viewer's canvas behind an audio room, the host's own
 * room once they repaint it mid-broadcast, and the background sheet's
 * swatches. The gradient always sinks into [Ink], so white chat lines, gift
 * banners and the HUD keep their contrast on every swatch in [Palette].
 */
object LiveWash {
    /** The near-black every wash settles into; the viewer canvas's base. */
    val Ink = Color(0xFF07070F)

    /**
     * Banner swatches, go-live form and the in-room background sheet alike.
     * The first six are the original palette — rooms started before the
     * expansion keep their exact colour — the rest are the premium additions.
     */
    val Palette: List<Long> = listOf(
        0xFF7C3AED, 0xFFEC4899, 0xFF06B6D4, 0xFFF59E0B, 0xFF10B981, 0xFF6366F1,
        0xFFF43F5E, 0xFF2563EB, 0xFF14B8A6, 0xFFEA580C, 0xFFC026D3, 0xFF475569,
    )

    /** `#RRGGBB` / `#AARRGGBB` → [Color]; null for anything else. */
    fun parse(s: String): Color? {
        if (!s.startsWith("#")) return null
        val hex = s.substring(1)
        if (hex.length != 6 && hex.length != 8) return null
        val v = hex.toLongOrNull(16) ?: return null
        return Color(if (hex.length == 6) 0xFF000000L or v else v)
    }

    /**
     * The wash's colour stops: the tint glowing at the start, ink in the
     * middle, a faint echo at the end. Composited opaque so the gradient
     * looks the same on any surface — no base layer needed under it.
     * Brush-ready on their own for bounds-sized fills (swatches).
     */
    fun colors(tint: Color): List<Color> = listOf(
        tint.copy(alpha = 0.75f).compositeOver(Ink),
        Ink,
        tint.copy(alpha = 0.35f).compositeOver(Ink),
    )

    /** The premium wash across a known canvas, top-left to bottom-right. */
    fun brush(tint: Color, width: Float, height: Float): Brush = Brush.linearGradient(
        colors = colors(tint),
        start = Offset.Zero,
        end = Offset(width, height),
    )
}

/**
 * Default audio / party-room wallpaper: the chandelier lounge. A host who
 * picks their own photo replaces this; until then every audio room shows it.
 */
@Composable
fun RoyalCrystalBackdrop(modifier: Modifier = Modifier) {
    Box(modifier.clipToBounds()) {
        Image(
            painter = painterResource(R.drawable.party_live_bg),
            contentDescription = null,
            modifier = Modifier.matchParentSize(),
            contentScale = ContentScale.Crop,
        )
        Box(Modifier.matchParentSize().background(Color.Black.copy(alpha = 0.28f)))
    }
}

/**
 * Audio-room photo the host picked from their device. Sits on top of the
 * wash so a slow load still has colour; a light ink veil keeps white HUD
 * readable on a bright picture. Empty [bgUrl] draws nothing.
 */
@Composable
fun LivePhotoBackdrop(bgUrl: String, modifier: Modifier = Modifier) {
    if (bgUrl.isEmpty()) return
    val url = if (bgUrl.startsWith("http")) bgUrl else MediaConfig.url(bgUrl)
    if (url.isEmpty()) return
    Box(modifier) {
        RemoteImage(
            url = url,
            modifier = Modifier.matchParentSize(),
            contentScale = ContentScale.Crop,
            maxEdge = 1280,
            fallback = Color.Transparent,
        )
        Box(Modifier.matchParentSize().background(LiveWash.Ink.copy(alpha = 0.28f)))
    }
}
