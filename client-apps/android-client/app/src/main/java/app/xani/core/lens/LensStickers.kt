package app.xani.core.lens

import android.graphics.Bitmap
import android.graphics.BlurMaskFilter
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader

/**
 * Mask art drawn with the platform Canvas at first use: vector descriptions
 * instead of shipped PNGs, so the catalogue costs nothing in APK size and a
 * server pack can add a mask by naming shapes. Each bitmap is uploaded once
 * per GL context by the pipeline.
 */
internal object LensStickers {
    const val Sunglasses = "art.sunglasses"
    const val HeartGlasses = "art.heart_glasses"
    const val NeonGlasses = "art.neon_glasses"
    const val CatEars = "art.cat_ears"
    const val CatNose = "art.cat_nose"
    const val DogEars = "art.dog_ears"
    const val DogNose = "art.dog_nose"
    const val BunnyEars = "art.bunny_ears"
    const val Crown = "art.crown"
    const val FlowerCrown = "art.flower_crown"
    const val DevilHorns = "art.devil_horns"
    const val Moustache = "art.moustache"
    const val Blush = "art.blush"
    const val Freckles = "art.freckles"
    const val StarGlasses = "art.star_glasses"
    const val Halo = "art.halo"
    const val Sparkle = "art.sparkle"
    const val Wings = "art.wings"
    const val Bow = "art.bow"
    const val Tears = "art.tears"

    private const val W = 512

    fun draw(id: String, aspect: Float): Bitmap {
        val h = (W * aspect).toInt().coerceAtLeast(8)
        val bmp = Bitmap.createBitmap(W, h, Bitmap.Config.ARGB_8888)
        val c = Canvas(bmp)
        val w = W.toFloat()
        val hf = h.toFloat()
        when (id) {
            Sunglasses -> sunglasses(c, w, hf)
            HeartGlasses -> heartGlasses(c, w, hf)
            NeonGlasses -> neonGlasses(c, w, hf)
            CatEars -> catEars(c, w, hf)
            CatNose -> catNose(c, w, hf)
            DogEars -> dogEars(c, w, hf)
            DogNose -> dogNose(c, w, hf)
            BunnyEars -> bunnyEars(c, w, hf)
            Crown -> crown(c, w, hf)
            FlowerCrown -> flowerCrown(c, w, hf)
            DevilHorns -> devilHorns(c, w, hf)
            Moustache -> moustache(c, w, hf)
            Blush -> blush(c, w, hf)
            Freckles -> freckles(c, w, hf)
            StarGlasses -> starGlasses(c, w, hf)
            Halo -> halo(c, w, hf)
            Sparkle -> sparkle(c, w, hf)
            Wings -> wings(c, w, hf)
            Bow -> bow(c, w, hf)
            Tears -> tears(c, w, hf)
        }
        return bmp
    }

    private fun fill(color: Int) = Paint(Paint.ANTI_ALIAS_FLAG).apply { this.color = color; style = Paint.Style.FILL }
    private fun stroke(color: Int, width: Float) = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        this.color = color; style = Paint.Style.STROKE; strokeWidth = width; strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND
    }

    private fun sunglasses(c: Canvas, w: Float, h: Float) {
        val lensW = w * 0.40f
        val lensH = h * 0.78f
        val top = h * 0.11f
        val gap = w * 0.06f
        val r = lensH * 0.42f
        for (side in 0..1) {
            val left = if (side == 0) w * 0.07f else w * 0.07f + lensW + gap
            val rect = RectF(left, top, left + lensW, top + lensH)
            val glass = fill(Color.BLACK).apply {
                shader = LinearGradient(rect.left, rect.top, rect.right, rect.bottom, intArrayOf(0xFF1F2937.toInt(), 0xFF030712.toInt(), 0xFF374151.toInt()), null, Shader.TileMode.CLAMP)
            }
            c.drawRoundRect(rect, r, r, glass)
            c.drawRoundRect(rect, r, r, stroke(0xFF111827.toInt(), h * 0.07f))
            // glint
            c.drawRoundRect(
                RectF(rect.left + lensW * 0.12f, rect.top + lensH * 0.14f, rect.left + lensW * 0.42f, rect.top + lensH * 0.30f),
                r * 0.4f, r * 0.4f, fill(0x55FFFFFF),
            )
        }
        val bridgeY = top + lensH * 0.32f
        c.drawLine(w * 0.47f, bridgeY, w * 0.53f, bridgeY, stroke(0xFF111827.toInt(), h * 0.09f))
        c.drawLine(w * 0.02f, bridgeY, w * 0.07f, bridgeY, stroke(0xFF111827.toInt(), h * 0.07f))
        c.drawLine(w * 0.93f, bridgeY, w * 0.98f, bridgeY, stroke(0xFF111827.toInt(), h * 0.07f))
    }

    private fun heart(path: Path, cx: Float, cy: Float, s: Float) {
        path.reset()
        path.moveTo(cx, cy + s * 0.75f)
        path.cubicTo(cx - s * 1.5f, cy - s * 0.3f, cx - s * 0.8f, cy - s * 1.3f, cx, cy - s * 0.45f)
        path.cubicTo(cx + s * 0.8f, cy - s * 1.3f, cx + s * 1.5f, cy - s * 0.3f, cx, cy + s * 0.75f)
        path.close()
    }

    private fun heartGlasses(c: Canvas, w: Float, h: Float) {
        val p = Path()
        val s = h * 0.46f
        for (side in 0..1) {
            val cx = if (side == 0) w * 0.27f else w * 0.73f
            heart(p, cx, h * 0.52f, s)
            val pink = fill(0xFFEC4899.toInt()).apply {
                shader = LinearGradient(cx - s, h * 0.1f, cx + s, h, intArrayOf(0xFFF472B6.toInt(), 0xFFDB2777.toInt()), null, Shader.TileMode.CLAMP)
            }
            c.drawPath(p, pink)
            c.drawPath(p, stroke(0xFFFFFFFF.toInt(), h * 0.045f))
            c.drawCircle(cx - s * 0.45f, h * 0.36f, s * 0.14f, fill(0x88FFFFFF.toInt()))
        }
        c.drawLine(w * 0.44f, h * 0.44f, w * 0.56f, h * 0.44f, stroke(0xFFDB2777.toInt(), h * 0.07f))
    }

    private fun neonGlasses(c: Canvas, w: Float, h: Float) {
        val lensW = w * 0.40f
        val lensH = h * 0.74f
        val top = h * 0.13f
        val r = lensH * 0.3f
        val glow = stroke(0xFF22D3EE.toInt(), h * 0.16f).apply { maskFilter = BlurMaskFilter(h * 0.18f, BlurMaskFilter.Blur.NORMAL); alpha = 150 }
        val line = stroke(0xFFE0FCFF.toInt(), h * 0.06f)
        for (side in 0..1) {
            val left = if (side == 0) w * 0.07f else w * 0.53f
            val rect = RectF(left, top, left + lensW, top + lensH)
            c.drawRoundRect(rect, r, r, glow)
            c.drawRoundRect(rect, r, r, line)
            c.drawRoundRect(rect, r, r, fill(0x2622D3EE))
        }
        c.drawLine(w * 0.47f, h * 0.42f, w * 0.53f, h * 0.42f, glow)
        c.drawLine(w * 0.47f, h * 0.42f, w * 0.53f, h * 0.42f, line)
    }

    private fun catEars(c: Canvas, w: Float, h: Float) {
        val p = Path()
        for (side in 0..1) {
            val x0 = if (side == 0) w * 0.08f else w * 0.62f
            val x1 = x0 + w * 0.30f
            val tipX = if (side == 0) x0 + w * 0.06f else x1 - w * 0.06f
            p.reset(); p.moveTo(x0, h); p.lineTo(tipX, h * 0.04f); p.lineTo(x1, h); p.close()
            c.drawPath(p, fill(0xFF1F1B24.toInt()))
            val ix0 = x0 + w * 0.07f
            val ix1 = x1 - w * 0.07f
            val itip = if (side == 0) tipX + w * 0.03f else tipX - w * 0.03f
            p.reset(); p.moveTo(ix0, h * 0.96f); p.lineTo(itip, h * 0.3f); p.lineTo(ix1, h * 0.96f); p.close()
            c.drawPath(p, fill(0xFFF9A8D4.toInt()))
        }
    }

    private fun catNose(c: Canvas, w: Float, h: Float) {
        val p = Path()
        p.moveTo(w * 0.42f, h * 0.30f); p.lineTo(w * 0.58f, h * 0.30f); p.lineTo(w * 0.5f, h * 0.50f); p.close()
        c.drawPath(p, fill(0xFFF472B6.toInt()))
        c.drawLine(w * 0.5f, h * 0.5f, w * 0.5f, h * 0.66f, stroke(0xFF1F1B24.toInt(), h * 0.035f))
        val wk = stroke(0xDDFFFFFF.toInt(), h * 0.03f)
        for (i in 0..2) {
            val y = h * (0.36f + i * 0.14f)
            val dy = (i - 1) * h * 0.12f
            c.drawLine(w * 0.38f, y, w * 0.02f, y + dy, wk)
            c.drawLine(w * 0.62f, y, w * 0.98f, y + dy, wk)
        }
    }

    private fun dogEars(c: Canvas, w: Float, h: Float) {
        for (side in 0..1) {
            val cx = if (side == 0) w * 0.16f else w * 0.84f
            val rect = RectF(cx - w * 0.15f, h * 0.02f, cx + w * 0.15f, h * 0.98f)
            val brown = fill(0xFF92400E.toInt()).apply {
                shader = LinearGradient(rect.left, rect.top, rect.left, rect.bottom, intArrayOf(0xFFB45309.toInt(), 0xFF78350F.toInt()), null, Shader.TileMode.CLAMP)
            }
            c.drawRoundRect(rect, w * 0.15f, w * 0.15f, brown)
            c.drawRoundRect(RectF(rect.left + w * 0.05f, h * 0.2f, rect.right - w * 0.05f, h * 0.9f), w * 0.1f, w * 0.1f, fill(0x33000000))
        }
    }

    private fun dogNose(c: Canvas, w: Float, h: Float) {
        c.drawOval(RectF(w * 0.2f, h * 0.3f, w * 0.8f, h * 0.9f), fill(0xCCFBE8D3.toInt()))
        c.drawOval(RectF(w * 0.32f, h * 0.08f, w * 0.68f, h * 0.52f), fill(0xFF111111.toInt()))
        c.drawOval(RectF(w * 0.38f, h * 0.14f, w * 0.5f, h * 0.26f), fill(0x77FFFFFF))
        c.drawLine(w * 0.5f, h * 0.5f, w * 0.5f, h * 0.7f, stroke(0xFF111111.toInt(), h * 0.04f))
        val p = Path()
        p.moveTo(w * 0.32f, h * 0.68f); p.quadTo(w * 0.5f, h * 0.85f, w * 0.68f, h * 0.68f)
        c.drawPath(p, stroke(0xFF111111.toInt(), h * 0.04f))
    }

    private fun bunnyEars(c: Canvas, w: Float, h: Float) {
        for (side in 0..1) {
            val cx = if (side == 0) w * 0.3f else w * 0.7f
            c.save()
            c.rotate(if (side == 0) -8f else 8f, cx, h * 0.95f)
            c.drawOval(RectF(cx - w * 0.13f, h * 0.02f, cx + w * 0.13f, h * 0.98f), fill(0xFFFAFAFA.toInt()))
            c.drawOval(RectF(cx - w * 0.07f, h * 0.12f, cx + w * 0.07f, h * 0.86f), fill(0xFFF9A8D4.toInt()))
            c.restore()
        }
    }

    private fun crown(c: Canvas, w: Float, h: Float) {
        val p = Path()
        p.moveTo(w * 0.08f, h * 0.95f)
        p.lineTo(w * 0.05f, h * 0.30f)
        p.lineTo(w * 0.27f, h * 0.55f)
        p.lineTo(w * 0.5f, h * 0.06f)
        p.lineTo(w * 0.73f, h * 0.55f)
        p.lineTo(w * 0.95f, h * 0.30f)
        p.lineTo(w * 0.92f, h * 0.95f)
        p.close()
        val gold = fill(0xFFF59E0B.toInt()).apply {
            shader = LinearGradient(0f, 0f, 0f, h, intArrayOf(0xFFFDE68A.toInt(), 0xFFF59E0B.toInt(), 0xFFB45309.toInt()), null, Shader.TileMode.CLAMP)
        }
        c.drawPath(p, gold)
        c.drawPath(p, stroke(0xFF92400E.toInt(), h * 0.03f))
        c.drawRect(RectF(w * 0.08f, h * 0.78f, w * 0.92f, h * 0.95f), fill(0xFFB45309.toInt()))
        val gems = intArrayOf(0xFFEF4444.toInt(), 0xFF3B82F6.toInt(), 0xFF10B981.toInt())
        for (i in 0..2) {
            val x = w * (0.27f + i * 0.23f)
            c.drawCircle(x, h * 0.86f, h * 0.06f, fill(gems[i]))
            c.drawCircle(x - h * 0.02f, h * 0.84f, h * 0.02f, fill(0x99FFFFFF.toInt()))
        }
        c.drawCircle(w * 0.5f, h * 0.06f, h * 0.06f, fill(0xFFFDE68A.toInt()))
    }

    private fun flowerCrown(c: Canvas, w: Float, h: Float) {
        val leaf = fill(0xFF34D399.toInt())
        c.drawRoundRect(RectF(w * 0.02f, h * 0.55f, w * 0.98f, h * 0.72f), h * 0.1f, h * 0.1f, leaf)
        val colors = intArrayOf(0xFFF472B6.toInt(), 0xFFFBBF24.toInt(), 0xFFA78BFA.toInt(), 0xFFFB7185.toInt(), 0xFF60A5FA.toInt(), 0xFFF472B6.toInt(), 0xFFFBBF24.toInt())
        val n = colors.size
        for (i in 0 until n) {
            val cx = w * (0.08f + i * (0.84f / (n - 1)))
            val cy = h * (if (i % 2 == 0) 0.5f else 0.42f)
            val r = h * 0.17f
            for (k in 0 until 5) {
                val a = Math.toRadians((k * 72).toDouble())
                c.drawCircle(cx + (r * 0.8f * Math.cos(a)).toFloat(), cy + (r * 0.8f * Math.sin(a)).toFloat(), r * 0.55f, fill(colors[i]))
            }
            c.drawCircle(cx, cy, r * 0.42f, fill(0xFFFEF3C7.toInt()))
        }
    }

    private fun devilHorns(c: Canvas, w: Float, h: Float) {
        val p = Path()
        for (side in 0..1) {
            val base = if (side == 0) w * 0.22f else w * 0.78f
            val dir = if (side == 0) -1f else 1f
            p.reset()
            p.moveTo(base - w * 0.09f, h)
            p.quadTo(base + dir * w * 0.14f, h * 0.55f, base + dir * w * 0.16f, h * 0.04f)
            p.quadTo(base + dir * w * 0.02f, h * 0.45f, base + w * 0.09f, h)
            p.close()
            val red = fill(0xFFDC2626.toInt()).apply {
                shader = LinearGradient(0f, 0f, 0f, h, intArrayOf(0xFFF87171.toInt(), 0xFF991B1B.toInt()), null, Shader.TileMode.CLAMP)
            }
            c.drawPath(p, red)
            c.drawPath(p, stroke(0xFF7F1D1D.toInt(), h * 0.03f))
        }
    }

    private fun moustache(c: Canvas, w: Float, h: Float) {
        val p = Path()
        p.moveTo(w * 0.5f, h * 0.45f)
        p.cubicTo(w * 0.40f, h * 0.15f, w * 0.18f, h * 0.20f, w * 0.04f, h * 0.55f)
        p.cubicTo(w * 0.12f, h * 0.72f, w * 0.26f, h * 0.70f, w * 0.34f, h * 0.60f)
        p.cubicTo(w * 0.40f, h * 0.80f, w * 0.46f, h * 0.84f, w * 0.5f, h * 0.84f)
        p.cubicTo(w * 0.54f, h * 0.84f, w * 0.60f, h * 0.80f, w * 0.66f, h * 0.60f)
        p.cubicTo(w * 0.74f, h * 0.70f, w * 0.88f, h * 0.72f, w * 0.96f, h * 0.55f)
        p.cubicTo(w * 0.82f, h * 0.20f, w * 0.60f, h * 0.15f, w * 0.5f, h * 0.45f)
        p.close()
        c.drawPath(p, fill(0xFF1C1917.toInt()))
        c.drawPath(p, stroke(0xFF44403C.toInt(), h * 0.025f))
    }

    private fun blush(c: Canvas, w: Float, h: Float) {
        for (side in 0..1) {
            val cx = if (side == 0) w * 0.2f else w * 0.8f
            val r = h * 0.5f
            val p = fill(0xFFF472B6.toInt()).apply {
                shader = RadialGradient(cx, h * 0.5f, r, intArrayOf(0x7AFB7185, 0x30FB7185, 0x00FB7185), floatArrayOf(0f, 0.6f, 1f), Shader.TileMode.CLAMP)
            }
            c.drawCircle(cx, h * 0.5f, r, p)
        }
    }

    private fun freckles(c: Canvas, w: Float, h: Float) {
        val p = fill(0x9A8B5A2B.toInt())
        var seed = 7
        fun rnd(): Float {
            seed = (seed * 1103515245 + 12345) and 0x7fffffff
            return (seed % 10000) / 10000f
        }
        for (side in 0..1) {
            val x0 = if (side == 0) w * 0.04f else w * 0.58f
            repeat(14) {
                val x = x0 + rnd() * w * 0.38f
                val y = h * 0.2f + rnd() * h * 0.6f
                c.drawCircle(x, y, h * (0.025f + rnd() * 0.03f), p)
            }
        }
        repeat(6) {
            c.drawCircle(w * 0.44f + rnd() * w * 0.12f, h * 0.35f + rnd() * h * 0.3f, h * 0.025f, p)
        }
    }

    private fun starGlasses(c: Canvas, w: Float, h: Float) {
        val gold = fill(0xFFFBBF24.toInt())
        val rim = stroke(0xFFFDE68A.toInt(), h * 0.05f)
        for (side in 0..1) {
            val cx = if (side == 0) w * 0.28f else w * 0.72f
            val cy = h * 0.52f
            val r = h * 0.38f
            star(c, cx, cy, r, gold)
            star(c, cx, cy, r, rim)
        }
        c.drawLine(w * 0.42f, h * 0.48f, w * 0.58f, h * 0.48f, stroke(0xFFFBBF24.toInt(), h * 0.06f))
    }

    private fun star(c: Canvas, cx: Float, cy: Float, r: Float, paint: Paint) {
        val p = Path()
        for (i in 0 until 10) {
            val a = Math.toRadians((-90 + i * 36).toDouble())
            val rad = if (i % 2 == 0) r else r * 0.42f
            val x = cx + (rad * Math.cos(a)).toFloat()
            val y = cy + (rad * Math.sin(a)).toFloat()
            if (i == 0) p.moveTo(x, y) else p.lineTo(x, y)
        }
        p.close()
        c.drawPath(p, paint)
    }

    private fun halo(c: Canvas, w: Float, h: Float) {
        val glow = stroke(0x66FDE68A, h * 0.22f).apply { maskFilter = BlurMaskFilter(h * 0.16f, BlurMaskFilter.Blur.NORMAL) }
        val ring = stroke(0xFFFDE68A.toInt(), h * 0.08f)
        val oval = RectF(w * 0.12f, h * 0.28f, w * 0.88f, h * 0.72f)
        c.drawOval(oval, glow)
        c.drawOval(oval, ring)
        c.drawOval(RectF(w * 0.18f, h * 0.34f, w * 0.82f, h * 0.66f), stroke(0x88FFFFFF.toInt(), h * 0.03f))
    }

    private fun sparkle(c: Canvas, w: Float, h: Float) {
        val dots = fill(0xFFFDE68A.toInt())
        val positions = floatArrayOf(
            0.12f, 0.22f, 0.28f, 0.18f, 0.72f, 0.2f, 0.88f, 0.28f,
            0.18f, 0.55f, 0.82f, 0.52f, 0.08f, 0.78f, 0.92f, 0.74f,
            0.48f, 0.12f, 0.52f, 0.88f, 0.35f, 0.4f, 0.65f, 0.38f,
        )
        var i = 0
        while (i < positions.size) {
            val r = h * if (i % 4 == 0) 0.045f else 0.028f
            c.drawCircle(w * positions[i], h * positions[i + 1], r, dots)
            c.drawCircle(w * positions[i] - r * 0.3f, h * positions[i + 1] - r * 0.3f, r * 0.35f, fill(0xAAFFFFFF.toInt()))
            i += 2
        }
    }

    private fun wings(c: Canvas, w: Float, h: Float) {
        val p = Path()
        val feather = fill(0xFFF8FAFC.toInt()).apply {
            shader = LinearGradient(0f, 0f, 0f, h, intArrayOf(0xFFFFFFFF.toInt(), 0xFFCBD5E1.toInt()), null, Shader.TileMode.CLAMP)
        }
        val line = stroke(0xFF94A3B8.toInt(), h * 0.02f)
        for (side in 0..1) {
            val dir = if (side == 0) -1f else 1f
            val base = w * 0.5f
            p.reset()
            p.moveTo(base, h * 0.55f)
            p.cubicTo(base + dir * w * 0.08f, h * 0.2f, base + dir * w * 0.32f, h * 0.05f, base + dir * w * 0.46f, h * 0.22f)
            p.cubicTo(base + dir * w * 0.38f, h * 0.4f, base + dir * w * 0.28f, h * 0.55f, base + dir * w * 0.42f, h * 0.82f)
            p.cubicTo(base + dir * w * 0.22f, h * 0.72f, base + dir * w * 0.1f, h * 0.7f, base, h * 0.62f)
            p.close()
            c.drawPath(p, feather)
            c.drawPath(p, line)
        }
    }

    private fun bow(c: Canvas, w: Float, h: Float) {
        val fillP = fill(0xFFFB7185.toInt()).apply {
            shader = LinearGradient(0f, 0f, 0f, h, intArrayOf(0xFFFDA4AF.toInt(), 0xFFE11D48.toInt()), null, Shader.TileMode.CLAMP)
        }
        val line = stroke(0xFF9F1239.toInt(), h * 0.03f)
        val left = Path()
        left.moveTo(w * 0.5f, h * 0.5f)
        left.cubicTo(w * 0.42f, h * 0.08f, w * 0.08f, h * 0.12f, w * 0.06f, h * 0.5f)
        left.cubicTo(w * 0.1f, h * 0.9f, w * 0.4f, h * 0.88f, w * 0.5f, h * 0.5f)
        left.close()
        val right = Path()
        right.moveTo(w * 0.5f, h * 0.5f)
        right.cubicTo(w * 0.58f, h * 0.08f, w * 0.92f, h * 0.12f, w * 0.94f, h * 0.5f)
        right.cubicTo(w * 0.9f, h * 0.9f, w * 0.6f, h * 0.88f, w * 0.5f, h * 0.5f)
        right.close()
        c.drawPath(left, fillP)
        c.drawPath(right, fillP)
        c.drawPath(left, line)
        c.drawPath(right, line)
        c.drawCircle(w * 0.5f, h * 0.5f, h * 0.14f, fill(0xFFF43F5E.toInt()))
        c.drawCircle(w * 0.5f, h * 0.5f, h * 0.14f, line)
    }

    private fun tears(c: Canvas, w: Float, h: Float) {
        val drop = fill(0xAA7DD3FC.toInt())
        val rim = stroke(0xCC38BDF8.toInt(), h * 0.03f)
        for (side in 0..1) {
            val cx = if (side == 0) w * 0.28f else w * 0.72f
            val p = Path()
            p.moveTo(cx, h * 0.08f)
            p.cubicTo(cx - w * 0.08f, h * 0.42f, cx - w * 0.07f, h * 0.78f, cx, h * 0.92f)
            p.cubicTo(cx + w * 0.07f, h * 0.78f, cx + w * 0.08f, h * 0.42f, cx, h * 0.08f)
            p.close()
            c.drawPath(p, drop)
            c.drawPath(p, rim)
            c.drawCircle(cx - w * 0.02f, h * 0.38f, h * 0.05f, fill(0x88FFFFFF.toInt()))
        }
    }
}
