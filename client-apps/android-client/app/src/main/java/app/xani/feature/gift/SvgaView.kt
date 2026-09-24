package app.xani.feature.gift

import android.content.Context
import android.graphics.Canvas
import android.graphics.Matrix
import android.graphics.Paint
import android.os.SystemClock
import android.view.View

/**
 * Plays one [SvgaMovie] on the hardware canvas.
 *
 * Frame index is derived from the clock, not counted: a dropped frame skips
 * forward instead of stretching the gift, so every viewer sees the same
 * three-second gift take three seconds. The draw loop allocates nothing —
 * one Matrix and one Paint are reused, sprite bitmaps are drawn straight from
 * the movie (uploaded to the GPU once by the renderer), and the transforms are
 * read from flat float arrays. Invalidation is posted per vsync via
 * [postInvalidateOnAnimation], so a view that is not attached costs nothing.
 */
internal class SvgaView(context: Context) : View(context) {
    private var movie: SvgaMovie? = null
    private var startedAt = 0L
    private var loops = 1
    private var onDone: (() -> Unit)? = null
    private var finished = false

    private val matrix = Matrix()
    private val paint = Paint(Paint.FILTER_BITMAP_FLAG or Paint.ANTI_ALIAS_FLAG)
    private var scale = 1f
    private var offsetX = 0f
    private var offsetY = 0f

    init {
        // Layer type NONE on a hardware window is the fast path: the renderer
        // uploads each sprite bitmap once and draws it as a textured quad.
        setLayerType(LAYER_TYPE_NONE, null)
        setWillNotDraw(false)
    }

    /** Start playing; [loops] <= 0 loops until [stop]. */
    fun play(m: SvgaMovie, loops: Int = 1, onDone: (() -> Unit)? = null) {
        movie = m
        this.loops = loops
        this.onDone = onDone
        finished = false
        startedAt = SystemClock.uptimeMillis()
        fit()
        postInvalidateOnAnimation()
    }

    fun stop() {
        finished = true
        movie = null
        onDone = null
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) = fit()

    /** Aspect-fit the movie's view box in our bounds, centred. */
    private fun fit() {
        val m = movie ?: return
        if (width == 0 || height == 0 || m.width <= 0f || m.height <= 0f) return
        scale = minOf(width / m.width, height / m.height)
        offsetX = (width - m.width * scale) / 2f
        offsetY = (height - m.height * scale) / 2f
    }

    override fun onDraw(canvas: Canvas) {
        val m = movie ?: return
        if (finished) return
        val elapsed = SystemClock.uptimeMillis() - startedAt
        val total = m.durationMs
        if (total <= 0L) { complete(); return }
        val loop = (elapsed / total).toInt()
        if (loops > 0 && loop >= loops) {
            drawFrame(canvas, m, m.frames - 1)
            complete()
            return
        }
        val frame = ((elapsed % total) * m.fps / 1000L).toInt().coerceIn(0, m.frames - 1)
        drawFrame(canvas, m, frame)
        postInvalidateOnAnimation()
    }

    private fun drawFrame(canvas: Canvas, m: SvgaMovie, frame: Int) {
        val sprites = m.sprites
        for (i in sprites.indices) {
            val s = sprites[i]
            val alpha = s.alpha(frame)
            if (alpha <= 0.001f) continue
            val bmp = m.bitmaps[s.imageKey] ?: continue
            val w = s.w(frame)
            val h = s.h(frame)
            // Sprite bitmap may be sub-sampled: scale it up to its layout box
            // in view-box units, then apply the frame transform, then fit.
            val sx = if (w > 0f) w / bmp.width else 1f
            val sy = if (h > 0f) h / bmp.height else 1f
            matrix.setValues(
                floats9(
                    s.a(frame) * sx, s.c(frame) * sy, s.tx(frame),
                    s.b(frame) * sx, s.d(frame) * sy, s.ty(frame),
                    0f, 0f, 1f,
                ),
            )
            matrix.postScale(scale, scale)
            matrix.postTranslate(offsetX, offsetY)
            paint.alpha = (alpha * 255f).toInt().coerceIn(0, 255)
            canvas.drawBitmap(bmp, matrix, paint)
        }
    }

    // One scratch array for Matrix.setValues; never re-allocated.
    private val scratch = FloatArray(9)
    private fun floats9(a: Float, b: Float, c: Float, d: Float, e: Float, f: Float, g: Float, h: Float, i: Float): FloatArray {
        scratch[0] = a; scratch[1] = b; scratch[2] = c
        scratch[3] = d; scratch[4] = e; scratch[5] = f
        scratch[6] = g; scratch[7] = h; scratch[8] = i
        return scratch
    }

    private fun complete() {
        if (finished) return
        finished = true
        val cb = onDone
        onDone = null
        cb?.invoke()
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        // Detached mid-play: drop references so an evicted movie can be freed.
        movie = null
        onDone = null
    }
}
