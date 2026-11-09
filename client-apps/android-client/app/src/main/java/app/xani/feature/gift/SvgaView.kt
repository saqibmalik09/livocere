package app.xani.feature.gift

import android.graphics.Bitmap
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.Shader
import androidx.compose.foundation.layout.Spacer
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import app.xani.core.isolate.runFeature
import app.xani.core.media.ImageLoader
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * Plays one [SvgaMovie] straight onto the Compose hardware canvas.
 *
 * Why not a View: a full-screen `AndroidView` is a pointer-input node, and in
 * Compose the topmost sibling under the finger takes the touch — it would
 * swallow every tap on the broadcast beneath it. A `drawBehind` surface has
 * no pointer input at all, so the chrome under a playing gift stays live.
 *
 * Frame index is derived from the clock, not counted: a dropped frame skips
 * forward instead of stretching the gift, so every viewer sees the same
 * three-second gift take three seconds. The draw allocates nothing — one
 * Matrix and one Paint are reused, sprite bitmaps are drawn straight from the
 * movie (uploaded to the GPU once), transforms are read from flat float arrays.
 * Only the draw phase re-runs per frame; nothing recomposes.
 */
@Stable
internal class SvgaPlayerState {
    var movie by mutableStateOf<SvgaMovie?>(null)
        private set
    private var frame by mutableIntStateOf(0)

    private val matrix = Matrix()
    private val paint = Paint(Paint.FILTER_BITMAP_FLAG or Paint.ANTI_ALIAS_FLAG)
    private val scratch = FloatArray(9)

    /**
     * Sprite bitmaps this playback draws instead of the movie's own, by image
     * key. A decoded movie is shared by every player in every room, so a face
     * injected for one win can never be written into [SvgaMovie.bitmaps] — it
     * lives here, for this playback only, and the draw loop reads it first.
     */
    private var overrides: Map<String, Bitmap> = emptyMap()

    /**
     * Plays [m] for [loops] passes (≤ 0 = until cancelled) and returns when
     * done. Cancelling the caller stops the gift at once. [inject] replaces
     * sprites by image key for this playback (see [SvgaInjection]); the caller
     * owns those bitmaps and releases them after this returns.
     */
    suspend fun play(m: SvgaMovie, loops: Int = 1, inject: Map<String, Bitmap> = emptyMap()) {
        val total = m.durationMs
        if (total <= 0L || m.frames <= 0) return
        overrides = inject
        movie = m
        frame = 0
        try {
            var start = -1L
            while (true) {
                val now = withFrameNanos { it } / 1_000_000L
                if (start < 0L) start = now
                val elapsed = now - start
                val loop = (elapsed / total).toInt()
                if (loops > 0 && loop >= loops) { frame = m.frames - 1; break }
                frame = ((elapsed % total) * m.fps / 1000L).toInt().coerceIn(0, m.frames - 1)
            }
        } finally {
            // Only if this playback is still the one on screen: a cancelled
            // player whose finally lands late must not blank the next gift.
            if (movie === m) {
                movie = null
                overrides = emptyMap()
            }
        }
    }

    fun stop() {
        movie = null
        overrides = emptyMap()
    }

    internal fun draw(canvas: android.graphics.Canvas, size: Size) {
        val m = movie ?: return
        val f = frame
        if (size.width <= 0f || size.height <= 0f || m.width <= 0f || m.height <= 0f) return
        val scale = minOf(size.width / m.width, size.height / m.height)
        val offsetX = (size.width - m.width * scale) / 2f
        val offsetY = (size.height - m.height * scale) / 2f
        val over = overrides
        val sprites = m.sprites
        for (i in sprites.indices) {
            val s = sprites[i]
            val alpha = s.alpha(f)
            if (alpha <= 0.001f) continue
            // One map read per sprite, no allocation: the injected bitmap when
            // the dashboard mapped this key, otherwise the movie's own sprite.
            val sub = if (over.isEmpty()) null else over[s.imageKey]
            val bmp = sub ?: m.bitmaps[s.imageKey] ?: continue
            if (bmp.isRecycled) continue
            val w = s.w(f)
            val h = s.h(f)
            val a = s.a(f)
            val b = s.b(f)
            val c = s.c(f)
            val d = s.d(f)
            // Sub-sampled sprite → its layout box in view-box units → frame
            // transform → aspect-fit into our bounds.
            var sx = if (w > 0f) w / bmp.width else 1f
            var sy = if (h > 0f) h / bmp.height else 1f
            var tx = s.tx(f)
            var ty = s.ty(f)
            if (sub != null && w > 0f && h > 0f) {
                // An injected picture is not the placeholder's shape. One scale
                // for both axes and centred in the slot, so no face is squashed.
                val k = minOf(sx, sy)
                sx = k
                sy = k
                val padX = (w - bmp.width * k) / 2f
                val padY = (h - bmp.height * k) / 2f
                tx += a * padX + c * padY
                ty += b * padX + d * padY
            }
            scratch[0] = a * sx; scratch[1] = c * sy; scratch[2] = tx
            scratch[3] = b * sx; scratch[4] = d * sy; scratch[5] = ty
            scratch[6] = 0f; scratch[7] = 0f; scratch[8] = 1f
            matrix.setValues(scratch)
            matrix.postScale(scale, scale)
            matrix.postTranslate(offsetX, offsetY)
            paint.alpha = (alpha * 255f).toInt().coerceIn(0, 255)
            canvas.drawBitmap(bmp, matrix, paint)
        }
    }
}

/**
 * The pictures one playback draws in place of the artwork's own placeholders:
 * a winner's face in the avatar slot, a game's listing picture in the game slot.
 *
 * Decoded movies are shared by every player in every room, so nothing here
 * touches [SvgaMovie.bitmaps] — the map is handed to [SvgaPlayerState.play]
 * and read in the draw loop. Sources come from [ImageLoader]'s cache and are
 * left alone; what this owns is the small square masked copy it made, freed by
 * [close] when the strip leaves. A win happens in every live room, so one
 * short-lived bitmap per slot is the whole cost.
 */
internal class SvgaInjection private constructor(
    val bitmaps: Map<String, Bitmap>,
    private val owned: List<Bitmap>,
) {
    /** Frees the masked copies. Safe to call twice; never touches the sources. */
    fun close() {
        for (i in owned.indices) {
            val b = owned[i]
            if (!b.isRecycled) b.recycle()
        }
    }

    /** One replaceable sprite: its image key, the picture, and the mask shape. */
    class Slot(
        val key: String,
        /** Empty, or a picture that fails to load, leaves the slot empty. */
        val url: String,
        val edgePx: Int,
        /** Corner radius as a fraction of the edge; 0.5 is a circle. */
        val corner: Float,
    )

    companion object {
        val None = SvgaInjection(emptyMap(), emptyList())

        /**
         * A slot that must draw nothing: one shared, immutable transparent
         * pixel. Never recycled — a missing face leaves the bar's artwork
         * clean instead of showing the placeholder blob under it.
         */
        private val Empty: Bitmap = Bitmap.createBitmap(1, 1, Bitmap.Config.ARGB_8888)

        /** Loads and masks every slot off the main thread. */
        suspend fun of(slots: List<Slot>): SvgaInjection {
            if (slots.isEmpty()) return None
            val bitmaps = HashMap<String, Bitmap>(slots.size * 2)
            val owned = ArrayList<Bitmap>(slots.size)
            try {
                for (slot in slots) {
                    if (slot.key.isEmpty()) continue
                    val src = if (slot.url.isEmpty()) null else ImageLoader.load(slot.url, slot.edgePx)
                    val masked = if (src == null) null else {
                        withContext(Dispatchers.Default) { mask(src, slot.edgePx, slot.corner) }
                    }
                    if (masked != null) {
                        bitmaps[slot.key] = masked
                        owned.add(masked)
                    } else {
                        bitmaps[slot.key] = Empty
                    }
                }
            } catch (t: Throwable) {
                // A caller that timed out mid-load still owns nothing to free.
                for (i in owned.indices) if (!owned[i].isRecycled) owned[i].recycle()
                throw t
            }
            if (bitmaps.isEmpty()) return None
            return SvgaInjection(bitmaps, owned)
        }

        /** Centre-crops [src] into a square of [edge] px with rounded corners. */
        private fun mask(src: Bitmap, edge: Int, corner: Float): Bitmap? {
            if (src.isRecycled || src.width <= 0 || src.height <= 0) return null
            val n = edge.coerceIn(32, 256)
            return runFeature<Bitmap?>(null) {
                val out = Bitmap.createBitmap(n, n, Bitmap.Config.ARGB_8888)
                val k = maxOf(n.toFloat() / src.width, n.toFloat() / src.height)
                val fit = Matrix()
                fit.setScale(k, k)
                fit.postTranslate((n - src.width * k) / 2f, (n - src.height * k) / 2f)
                val shader = BitmapShader(src, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP)
                shader.setLocalMatrix(fit)
                val brush = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
                brush.shader = shader
                val r = (n * corner).coerceIn(0f, n / 2f)
                Canvas(out).drawRoundRect(0f, 0f, n.toFloat(), n.toFloat(), r, r, brush)
                out
            }
        }
    }
}

/** The surface: no pointer input, redraws only while a movie is playing. */
@Composable
internal fun SvgaPlayer(state: SvgaPlayerState, modifier: Modifier = Modifier) {
    Spacer(
        modifier.drawBehind {
            if (state.movie == null) return@drawBehind
            drawIntoCanvas { c -> state.draw(c.nativeCanvas, size) }
        },
    )
}
