package app.xani.core.media

import android.graphics.Bitmap
import android.graphics.Canvas
import app.xani.core.isolate.runFeature
import com.caverock.androidsvg.SVG
import java.io.ByteArrayInputStream
import kotlin.math.roundToInt
import kotlin.math.sqrt

/**
 * Turns an uploaded SVG into the only currency the image pipeline deals in: an
 * `ARGB_8888` [Bitmap] at the edge the caller budgeted for.
 *
 * The dashboard accepts SVG for frames, badges, toast banners, stickers and the
 * game-win strip, and `BitmapFactory` has never understood a text format, so
 * those uploads used to resolve to null and draw nothing. [ImageLoader]'s
 * decode hands the bytes here instead, which means an SVG inherits everything
 * a PNG already has: the same `(url, maxEdge)` cache key, the same memory LRU, the
 * same disk file, prefetch, singleflight, and the same lane workers — no
 * caller learns the source was vector.
 *
 * Only reached when [looksLikeSvg] says so, so neither this object nor the
 * renderer behind it is loaded at startup, or on a phone that never sees one.
 */
internal object SvgRaster {

    /**
     * What the server sniffs (512 bytes) — stay in step with
     * `backend-services/identity/internal/media/giftasset.go`.
     */
    private const val HEAD = 512

    /**
     * The biggest document we will parse at all. Real frames and banners are a
     * few kB of text; past this the file is not artwork, and parse cost grows
     * with its length.
     */
    private const val MAX_BYTES = 2 * 1024 * 1024

    /** Longest edge we will rasterise, whatever edge a caller asks for. */
    private const val MAX_EDGE = 1600

    /**
     * Pixel ceiling, which is the real memory bound: 2M px of ARGB_8888 is 8 MB,
     * the same order as the largest JPEG the raster path decodes today. A long
     * thin banner is capped by this rather than by its edge.
     */
    private const val MAX_PIXELS = 2_000_000L

    /**
     * True when these bytes are the SVG the server decided they were.
     *
     * Mirrors `sniffMagic`: the binary magics are tested first and win, exactly
     * as they do in Go, so a PNG that happens to carry `<svg` in a text chunk
     * is still a PNG on both sides. A `.svg` name and a declared
     * `image/svg+xml` are never consulted — both can lie, and the file the
     * device downloaded is the only thing that cannot.
     */
    fun looksLikeSvg(bytes: ByteArray): Boolean {
        if (bytes.size < 4 || binaryMagic(bytes)) return false
        // Latin-1 maps bytes to chars one for one, so a head cut mid-UTF-8 can
        // never throw; `<svg` is ASCII, so the match is the server's match.
        val head = String(bytes, 0, minOf(bytes.size, HEAD), Charsets.ISO_8859_1)
        return head.contains("<svg", ignoreCase = true)
    }

    /**
     * The document rasterised to at most [maxEdge] on its long side with its
     * aspect ratio kept, transparent where the artwork is — these are rings and
     * banners drawn over other content, so a background would be a visible bug.
     *
     * Null for anything that does not come out as a bitmap: too large to parse,
     * malformed XML, no usable dimensions, a renderer throw, or a heap refusal.
     * That is the same null `BitmapFactory` returns for a broken PNG, so the
     * caller falls back exactly as it already does.
     */
    fun rasterize(bytes: ByteArray, maxEdge: Int): Bitmap? {
        if (bytes.isEmpty() || bytes.size > MAX_BYTES) return null
        return runFeature<Bitmap?>(null) {
            // Entity expansion is the one cheap way a small file becomes a huge
            // one in memory, and nothing the dashboard exports needs it.
            SVG.setInternalEntitiesEnabled(false)
            val svg = SVG.getFromInputStream(ByteArrayInputStream(bytes))
            val box = svg.documentViewBox
            var w = svg.documentWidth
            var h = svg.documentHeight
            if (w <= 0f || h <= 0f) {
                // No width/height, or a percentage one: the view box is the size.
                w = box?.width() ?: 0f
                h = box?.height() ?: 0f
            }
            val sized = w > 0f && h > 0f
            // Unsized files have no intrinsic aspect, so they get a square
            // viewport and draw at user units, which is what a browser does.
            val edge = if (sized) fit(w, h, maxEdge) else fit(1f, 1f, maxEdge)
            val tw = (edge shr 32).toInt()
            val th = edge.toInt()
            // The renderer only scales artwork when the document has a view
            // box; without one it would draw at user units and ignore the size
            // we asked for, so give it the box the file implies.
            if (sized && box == null) svg.setDocumentViewBox(0f, 0f, w, h)
            // The render viewport is the document's own size, so this pair is
            // what lifts a 24 px frame to the edge the caller budgeted for.
            svg.setDocumentWidth(tw.toFloat())
            svg.setDocumentHeight(th.toFloat())
            val bmp = Bitmap.createBitmap(tw, th, Bitmap.Config.ARGB_8888)
            // A fresh ARGB_8888 bitmap starts fully transparent and the
            // renderer paints no background, so alpha survives untouched.
            svg.renderToCanvas(Canvas(bmp))
            bmp
        }
    }

    /**
     * The pixel size to rasterise a [w] x [h] document at: [maxEdge] on the
     * long side, aspect kept, both edges at least one pixel, and the area
     * capped. Packed as width in the high int and height in the low one to
     * keep one allocation out of every decode.
     */
    private fun fit(w: Float, h: Float, maxEdge: Int): Long {
        val cap = if (maxEdge > 0) minOf(maxEdge, MAX_EDGE) else MAX_EDGE
        var tw = if (w >= h) cap else (cap * (w / h)).roundToInt()
        var th = if (w >= h) (cap * (h / w)).roundToInt() else cap
        tw = tw.coerceAtLeast(1)
        th = th.coerceAtLeast(1)
        val px = tw.toLong() * th.toLong()
        if (px > MAX_PIXELS) {
            val s = sqrt(MAX_PIXELS.toDouble() / px.toDouble()).toFloat()
            tw = (tw * s).toInt().coerceAtLeast(1)
            th = (th * s).toInt().coerceAtLeast(1)
        }
        return (tw.toLong() shl 32) or th.toLong()
    }

    /**
     * True for a format with a binary signature the server recognises ahead of
     * SVG, in the order it recognises them: JPEG, PNG, GIF, WebP, ICO, and the
     * zip an SVGA 1.x file is.
     */
    private fun binaryMagic(b: ByteArray): Boolean {
        if (b.size >= 3 && b.u(0) == 0xFF && b.u(1) == 0xD8 && b.u(2) == 0xFF) return true
        if (b.size >= 8 && b.u(0) == 0x89 && b.c(1) == 'P' && b.c(2) == 'N' && b.c(3) == 'G') return true
        if (b.size >= 6 && b.c(0) == 'G' && b.c(1) == 'I' && b.c(2) == 'F' && b.c(3) == '8') return true
        if (b.size >= 12 && b.ascii(0, "RIFF") && b.ascii(8, "WEBP")) return true
        if (b.size >= 4 && b.u(0) == 0 && b.u(1) == 0 && b.u(2) == 1 && b.u(3) == 0) return true
        if (b.size >= 4 && b.c(0) == 'P' && b.c(1) == 'K' && (b.u(2) == 3 || b.u(2) == 5 || b.u(2) == 7)) return true
        return false
    }

    private fun ByteArray.u(i: Int): Int = this[i].toInt() and 0xFF

    private fun ByteArray.c(i: Int): Char = (this[i].toInt() and 0xFF).toChar()

    private fun ByteArray.ascii(at: Int, s: String): Boolean {
        for (i in s.indices) if (c(at + i) != s[i]) return false
        return true
    }
}
