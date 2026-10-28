package app.xani.core.lens

import android.net.Uri
import app.xani.core.device.DeviceClass
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/**
 * Xani Lens — the app's own real-time camera effect service.
 *
 * One immutable [LensState] describes everything the GPU applies to a frame:
 * skin work, a colour look, what replaces the background and which face masks
 * are worn. The state is data, so a filter pack from the server (or a licensed
 * B2B catalogue) is just more rows in the same tables — nothing here is an
 * enum the renderer switches on.
 *
 * Every surface that owns a camera (Create, Go Live, later 1:1 / private
 * calls) reads the state through a [LensController]; the engine that renders
 * it is chosen by the host (Camera2 → [LensEngine], libwebrtc/LiveKit → the
 * video processor). Beauty tone applies to full-body skin via a same-frame
 * GPU mask; face ML only anchors eyes/warp and the skin-tone reference.
 */
data class Beauty(
    /**
     * Glam engine strength, 0..1: the GPUPixel-ported stage (variance-guided
     * smoothing + LUT whitening) that runs on the frame before every other
     * channel. One slider drives its smoothing and whitening together — the
     * strong fair "live app" look. 0 skips the stage entirely.
     */
    val glam: Float = 0f,
    /** Edge-preserving skin smoothing, 0..1 (Face Smooth). */
    val smooth: Float = 0f,
    /** Legacy midtone lift kept for Create presets; live uses [lightening]. */
    val whiten: Float = 0f,
    /** Feature clarity / micro-contrast, 0..1 (Clarity). */
    val sharpen: Float = 0f,
    /** Eye enlargement, 0..0.3 — unused on live (reshape off). */
    val eyes: Float = 0f,
    /** Jaw slimming, 0..0.3 — unused on live (reshape off). */
    val slim: Float = 0f,
    /** Warm highlight glow, 0..1 — Create presets; mild in Auto. */
    val glow: Float = 0f,
    /** Luminous midtone brightness on skin, 0..1. */
    val brightness: Float = 0f,
    /** Complexion lightening / evenness, separate from [brightness], 0..1. */
    val lightening: Float = 0f,
    /** Reduce blotchy facial redness, 0..1. */
    val redness: Float = 0f,
    /** Subtle healthy pink blush on midtones, 0..1. */
    val pinkness: Float = 0f,
    /** Face-region contrast, 0..1 (not full-frame Looks contrast). */
    val contrast: Float = 0f,
    /** Natural pink tint on the lips only, 0..1 (Lip Pink). */
    val lips: Float = 0f,
) {
    val active: Boolean
        get() = glam > 0f || smooth > 0f || whiten > 0f || sharpen > 0f || eyes > 0f || slim > 0f || glow > 0f ||
            brightness > 0f || lightening > 0f || redness > 0f || pinkness > 0f || contrast > 0f || lips > 0f

    /**
     * Face ML still runs for tone: it seeds the skin-tone reference and the
     * mouth area for lips. Glam alone deliberately does not need it — its
     * smoothing/whitening is colour-driven, landmark-free.
     */
    val needsFace: Boolean
        get() = eyes > 0f || slim > 0f || smooth > 0f || whiten > 0f || glow > 0f ||
            brightness > 0f || lightening > 0f || redness > 0f || pinkness > 0f || contrast > 0f || lips > 0f

    fun channel(ch: BeautyChannel): Float = when (ch) {
        BeautyChannel.Glam -> glam
        BeautyChannel.Brightness -> brightness
        BeautyChannel.Lightening -> lightening
        BeautyChannel.FaceSmooth -> smooth
        BeautyChannel.Redness -> redness
        BeautyChannel.Clarity -> sharpen
        BeautyChannel.Pinkness -> pinkness
        BeautyChannel.Contrast -> contrast
        BeautyChannel.LipPink -> lips
    }

    fun withChannel(ch: BeautyChannel, value: Float): Beauty {
        val v = value.coerceIn(0f, 1f)
        return when (ch) {
            BeautyChannel.Glam -> copy(glam = v)
            BeautyChannel.Brightness -> copy(brightness = v)
            BeautyChannel.Lightening -> copy(lightening = v)
            BeautyChannel.FaceSmooth -> copy(smooth = v)
            BeautyChannel.Redness -> copy(redness = v)
            BeautyChannel.Clarity -> copy(sharpen = v)
            BeautyChannel.Pinkness -> copy(pinkness = v)
            BeautyChannel.Contrast -> copy(contrast = v)
            BeautyChannel.LipPink -> copy(lips = v)
        }
    }

    companion object {
        val Off = Beauty()
        /**
         * Live default. Every tray channel carries a visible value here —
         * tapping any circle with Auto on shows what Auto is doing, never a
         * dead 0 — and the whitening channels are strong enough to read on
         * camera, which hosts asked for explicitly.
         *
         * Glam (LUT whitening) is included MILD, not at the hard grade: the
         * reported defect classes (chalk flash, white boundary hairs, dark
         * socket rings, gate-flip pumping) all came from heavy
         * whitening-with-exclusions, so Auto stays well under that while the
         * manual slider still goes all the way up.
         */
        val Auto = Beauty(
            glam = 0.18f,
            smooth = 0.50f,
            whiten = 0f,
            sharpen = 0.12f,
            glow = 0.06f,
            brightness = 0.20f,
            lightening = 0.20f,
            redness = 0.18f,
            pinkness = 0.15f,
            contrast = 0.10f,
            lips = 0.45f,
        )

        /**
         * The Auto mix at an overall strength the tray's one slider drives.
         * 50 reproduces [Auto]'s authored values exactly, 30 is the create
         * camera's default, 100 doubles the mix (each channel clamped to its
         * 0..1 range). The slider's shown value is `smooth * 100`, so the
         * mapping round-trips. Per-channel circles still fine-tune on top.
         */
        fun autoAt(pct: Int): Beauty {
            val f = pct.coerceIn(0, 100) / 50f
            fun c(v: Float) = (v * f).coerceIn(0f, 1f)
            return Beauty(
                glam = c(Auto.glam),
                smooth = c(Auto.smooth),
                whiten = 0f,
                sharpen = c(Auto.sharpen),
                glow = c(Auto.glow),
                brightness = c(Auto.brightness),
                lightening = c(Auto.lightening),
                redness = c(Auto.redness),
                pinkness = c(Auto.pinkness),
                contrast = c(Auto.contrast),
                lips = c(Auto.lips),
            )
        }

        /**
         * Create-camera default: the Auto mix at a gentle overall strength
         * (smoothing at 30), so the first frame flatters without reading as
         * a filter. The post tray's Auto chip comes back to exactly this.
         */
        val AutoSoft = autoAt(30)
    }
}

/** Live beauty tray channels — UI 0..100 maps to [Beauty] 0..1. */
enum class BeautyChannel {
    Glam,
    Brightness,
    Lightening,
    FaceSmooth,
    Redness,
    Clarity,
    Pinkness,
    Contrast,
    LipPink,
}

/** Colour grade. All neutral at zero; `saturation`/`contrast` are deltas. */
data class Look(
    val id: String,
    val name: String,
    val exposure: Float = 0f,
    val contrast: Float = 0f,
    val saturation: Float = 0f,
    val temperature: Float = 0f,
    val tint: Float = 0f,
    val fade: Float = 0f,
    val vignette: Float = 0f,
    val hue: Float = 0f,
    /** Split toning: shadows → `shadowRgb`, highlights → `highRgb`, 0..1 strength. */
    val split: Float = 0f,
    val shadowRgb: Int = 0xFF2A4B8D.toInt(),
    val highRgb: Int = 0xFFF2B36B.toInt(),
    /** 1 = monochrome. */
    val mono: Float = 0f,
    /** Film grain, 0..1. */
    val grain: Float = 0f,
    /** Swatch shown in the tray. */
    val swatch: Int = 0xFF9CA3AF.toInt(),
) {
    val neutral: Boolean
        get() = exposure == 0f && contrast == 0f && saturation == 0f && temperature == 0f && tint == 0f &&
            fade == 0f && vignette == 0f && hue == 0f && split == 0f && mono == 0f && grain == 0f
}

sealed class Background {
    data object None : Background()

    /** Portrait-mode style: the real room, defocused. */
    data object Blur : Background()

    /** Vertical two-stop gradient, GPU-generated — zero assets. */
    data class Gradient(val id: String, val top: Int, val bottom: Int) : Background()

    /** A picture the user chose; decoded once, uploaded once. */
    data class Image(val uri: Uri) : Background()

    val isNone: Boolean get() = this is None
}

/**
 * A face-anchored overlay. Art is drawn procedurally ([LensStickers]) so a
 * mask is a few hundred bytes of description, never a bitmap download.
 */
data class Mask(
    val id: String,
    val name: String,
    val layers: List<MaskLayer>,
    /** Emoji glyph for the tray; the real art renders on the face. */
    val glyph: String,
)

/** Where a layer sits on the face, in units of the distance between the eyes. */
data class MaskLayer(
    val art: String,
    val anchor: Anchor,
    /** Width as a multiple of inter-eye distance. */
    val width: Float,
    /** Height / width of the drawn bitmap. */
    val aspect: Float,
    /** Shift along the face's up vector, in inter-eye units (+ = up). */
    val up: Float = 0f,
) {
    enum class Anchor { EyesMid, NoseTip, Mouth, Forehead }
}

data class LensState(
    /** Auto beauty on by default for live and post; Off stays one tap in the tray. */
    val beauty: Beauty = Beauty.Auto,
    val lookId: String = LensCatalog.NaturalLook,
    val background: Background = Background.None,
    val masks: List<String> = emptyList(),
    /**
     * Publish the frame flipped horizontally (selfie mirror). On by default
     * for both controllers — preview, recorded clip and published live video
     * all show the familiar selfie view, and all match each other. Hosts can
     * still flip live to true view (text legible for viewers) from the live
     * video ⋯ menu. The renderers ignore it on the rear camera.
     */
    val mirror: Boolean = false,
    /**
     * Camera2's own ISO×exposure dark-scene flag (see Camera2Session.adapt),
     * mirrored here so the GL pipeline's low-light temporal denoiser can run
     * even with every slider at 0 — "no filters" must not mean "no noise
     * cleanup". Not a beauty channel: it never gates a visible effect by
     * itself, only whether [identity] may take the free passthrough.
     */
    val lowLight: Boolean = false,
) {
    /**
     * Nothing to do: the engine copies the frame through untouched.
     * `mirror` is deliberately not part of this — it is geometry, applied on
     * the passthrough path too, never a reason to run the effect chain.
     * `lowLight` IS a reason: it is the only case where the identity frame
     * still needs a GPU pass (temporal denoise) with every slider at 0.
     */
    val identity: Boolean
        get() = !beauty.active && lookId == LensCatalog.NaturalLook && background.isNone &&
            masks.isEmpty() && !lowLight

    val needsFace: Boolean get() = beauty.needsFace || masks.isNotEmpty()
    val needsSegmentation: Boolean get() = !background.isNone
}

/**
 * What a device can run at 30 fps without dropping frames in a live room.
 * Segmentation and the smoothing kernel are the two expensive pieces.
 */
data class LensCaps(
    val background: Boolean,
    val masks: Boolean,
    /** Long edge of the processing canvas. */
    val workLongEdge: Int,
    /** Run the ML analysis every Nth frame. */
    val analyzeEvery: Int,
    /**
     * Run the semantic (hair/skin) segmenter that gates glam whitening.
     * Independent, one-round-in-flight, so it never blocks a frame — this
     * flag exists purely to keep a third ML model off Low-tier chips, which
     * keep today's colour-heuristic-only glam gates unchanged.
     */
    val semantic: Boolean = false,
) {
    companion object {
        // analyzeEvery leans on the analyzer's one-round-in-flight guard: a
        // frame offered while ML is still chewing is simply skipped, so "every
        // frame" self-throttles to what the chip can do — and a fast chip gets
        // the freshest tracking instead of a fixed stale cadence.
        fun forDevice(tier: DeviceClass): LensCaps = when (tier) {
            // Beauty-only no longer pays for contours; every-frame analysis is
            // cheaper than every-2nd-frame with CONTOUR_MODE_ALL.
            DeviceClass.Low -> LensCaps(background = false, masks = true, workLongEdge = 640, analyzeEvery = 1, semantic = false)
            DeviceClass.Mid -> LensCaps(background = true, masks = true, workLongEdge = 960, analyzeEvery = 1, semantic = true)
            DeviceClass.High -> LensCaps(background = true, masks = true, workLongEdge = 1280, analyzeEvery = 1, semantic = true)
        }
    }
}

/**
 * Shared, observable effect state for one camera surface. UI writes, the
 * renderer reads the latest value on every frame — no callbacks into GL.
 */
class LensController(private val initial: LensState = LensState()) {
    private val _state = MutableStateFlow(initial)
    val state: StateFlow<LensState> = _state

    /** Device limits, applied at write time so the renderer never sees a request it cannot serve. */
    @Volatile var caps: LensCaps = LensCaps.forDevice(DeviceClass.High)

    val value: LensState get() = _state.value

    fun setBeauty(b: Beauty) = update { it.copy(beauty = b) }

    /** Independent live channel write; does not rewrite other channels. */
    fun setBeautyChannel(ch: BeautyChannel, value01: Float) = update {
        it.copy(beauty = it.beauty.withChannel(ch, value01))
    }

    fun setLook(id: String) = update { it.copy(lookId = if (LensCatalog.look(id) != null) id else LensCatalog.NaturalLook) }

    fun setBackground(bg: Background) = update { it.copy(background = if (caps.background || bg.isNone) bg else it.background) }

    fun setMirror(on: Boolean) = update { it.copy(mirror = on) }

    /** Driven by Camera2Session's own dark-scene detector; see [LensState.lowLight]. */
    fun setLowLight(on: Boolean) = update { it.copy(lowLight = on) }

    /**
     * One mask at a time, like every live app's tray: tapping a mask replaces
     * the one being worn, tapping the worn one takes it off. Stacked ears +
     * glasses + crown read as a glitch, not a feature.
     */
    fun toggleMask(id: String) = update { s ->
        if (!caps.masks || LensCatalog.mask(id) == null) return@update s
        s.copy(masks = if (id in s.masks) emptyList() else listOf(id))
    }

    fun clearMasks() = update { it.copy(masks = emptyList()) }

    /** Back to this controller's defaults (including its selfie-mirror default). */
    fun reset() = update { initial }

    private inline fun update(f: (LensState) -> LensState) {
        while (true) {
            val cur = _state.value
            val next = f(cur)
            if (cur == next || _state.compareAndSet(cur, next)) return
        }
    }
}

/**
 * Debug-build-only pipeline introspection: which internal texture the
 * renderer draws instead of the finished frame. Tuning the beauty gates
 * blind (one APK per guess) is what made every fix break something else —
 * this makes the skin mask, tone map and semantic mask visible on-device.
 * 0 = off, 1 = same-frame skin mask, 2 = skin-tone map, 3 = semantic
 * hair/skin mask. Release builds never read it (guarded by BuildConfig.DEBUG).
 */
object LensDebug {
    const val Views = 4
    @Volatile var view: Int = 0
}

/** Process-wide controllers: one per camera owner, so Create's picks do not leak into a live room. */
object Lens {
    // Selfie mirror ON by default on both: the cameras behave like every
    // camera app's selfie view (your right hand shows on the screen side your
    // right hand is on), and what is recorded/published matches the preview
    // exactly (the renderers draw the same frame everywhere). Hosts can still
    // flip live to true view from the live video ⋯ menu.
    //
    // Post starts with beauty on at a gentle strength (AutoSoft ≈ 30); the
    // tray's Beauty toggle switches Off ↔ AutoSoft. Live keeps the full Auto
    // default. Camera Kit still owns the camera either way when it's the
    // active path — Off only means no lens is applied, frames pass through
    // untouched — so Snap's pipeline is unaffected by this default.
    val post = LensController(LensState(mirror = true, beauty = Beauty.AutoSoft))
    val live = LensController(LensState(mirror = true))
}

/**
 * Built-in catalogue. Server-delivered packs merge into these lists at
 * runtime; ids are stable strings so a saved draft keeps its look.
 */
object LensCatalog {
    const val NaturalLook = "look.natural"

    enum class Category { Beauty, Looks, Background, Masks }

    data class BeautyPreset(val id: String, val name: String, val beauty: Beauty, val glyph: String)

    // Named presets kept for server packs / saved drafts; the tray on every
    // surface now shows Off, Auto and per-channel 0–100 circles instead.
    // No preset moves geometry (eyes / slim stay 0).
    val beauty: List<BeautyPreset> = listOf(
        BeautyPreset("b.off", "Off", Beauty.Off, "○"),
        BeautyPreset("b.auto", "Auto", Beauty.Auto, "🪄"),
        BeautyPreset("b.soft", "Soft", Beauty(smooth = 0.48f, whiten = 0.10f, sharpen = 0.16f, glow = 0.06f, brightness = 0.20f, lightening = 0.12f), "✦"),
        BeautyPreset("b.natural", "Natural", Beauty(smooth = 0.56f, whiten = 0.14f, sharpen = 0.22f, glow = 0.10f, brightness = 0.28f, lightening = 0.18f), "✧"),
        BeautyPreset("b.glow", "Glow", Beauty(smooth = 0.62f, whiten = 0.14f, sharpen = 0.20f, glow = 0.42f, brightness = 0.36f, lightening = 0.22f, pinkness = 0.10f), "✨"),
        BeautyPreset("b.glam", "Glam", Beauty(smooth = 0.72f, whiten = 0.22f, sharpen = 0.26f, glow = 0.28f, brightness = 0.40f, lightening = 0.30f, redness = 0.18f, pinkness = 0.14f, contrast = 0.14f), "💄"),
        BeautyPreset("b.porcelain", "Porcelain", Beauty(smooth = 0.82f, whiten = 0.26f, sharpen = 0.22f, glow = 0.30f, brightness = 0.42f, lightening = 0.40f, redness = 0.24f, pinkness = 0.10f, contrast = 0.12f), "🤍"),
        BeautyPreset("b.sculpt", "Sculpt", Beauty(smooth = 0.50f, whiten = 0.10f, sharpen = 0.48f, glow = 0.08f, brightness = 0.22f, contrast = 0.28f), "🪞"),
    )

    val looks: List<Look> = listOf(
        Look(NaturalLook, "Natural", swatch = 0xFFE5E7EB.toInt()),
        Look("look.vivid", "Vivid", contrast = 0.16f, saturation = 0.40f, exposure = 0.04f, swatch = 0xFFF97316.toInt()),
        Look("look.clarity", "Clarity", contrast = 0.26f, saturation = 0.12f, exposure = 0.07f, swatch = 0xFF60A5FA.toInt()),
        Look("look.golden", "Golden Hour", temperature = 0.30f, tint = 0.05f, exposure = 0.06f, contrast = 0.10f, fade = 0.06f, split = 0.42f, shadowRgb = 0xFF4A3A7E.toInt(), highRgb = 0xFFFFC66B.toInt(), swatch = 0xFFF59E0B.toInt()),
        Look("look.teal", "Teal & Orange", split = 0.66f, shadowRgb = 0xFF0E6B74.toInt(), highRgb = 0xFFFF9D5C.toInt(), contrast = 0.16f, saturation = 0.14f, swatch = 0xFF14B8A6.toInt()),
        Look("look.film.warm", "Warm Film", temperature = 0.19f, fade = 0.20f, contrast = -0.06f, saturation = -0.06f, grain = 0.24f, vignette = 0.24f, swatch = 0xFFD97706.toInt()),
        Look("look.film.cool", "Cool Film", temperature = -0.21f, tint = -0.05f, fade = 0.18f, saturation = -0.08f, grain = 0.24f, vignette = 0.24f, swatch = 0xFF3B82F6.toInt()),
        Look("look.pastel", "Pastel", fade = 0.28f, saturation = -0.14f, exposure = 0.11f, contrast = -0.14f, swatch = 0xFFF9A8D4.toInt()),
        Look("look.rose", "Rosé", tint = 0.18f, temperature = 0.08f, saturation = 0.14f, fade = 0.08f, swatch = 0xFFFB7185.toInt()),
        Look("look.peach", "Peach", temperature = 0.17f, tint = 0.11f, exposure = 0.06f, saturation = 0.16f, swatch = 0xFFFDBA74.toInt()),
        Look("look.cinematic", "Cinema", contrast = 0.26f, saturation = -0.04f, fade = 0.10f, vignette = 0.30f, split = 0.48f, shadowRgb = 0xFF1E3A5F.toInt(), highRgb = 0xFFE8C9A0.toInt(), swatch = 0xFF1F2937.toInt()),
        Look("look.drama", "Drama", contrast = 0.38f, saturation = 0.18f, exposure = -0.05f, vignette = 0.26f, swatch = 0xFF7C3AED.toInt()),
        Look("look.ice", "Ice", temperature = -0.32f, tint = -0.06f, contrast = 0.14f, saturation = 0.10f, exposure = 0.08f, swatch = 0xFF67E8F9.toInt()),
        Look("look.cherry", "Cherry", tint = 0.24f, temperature = 0.11f, saturation = 0.26f, contrast = 0.12f, swatch = 0xFFE11D48.toInt()),
        Look("look.cyber", "Cyber", contrast = 0.32f, saturation = 0.55f, temperature = -0.15f, split = 0.75f, shadowRgb = 0xFF4C1D95.toInt(), highRgb = 0xFF22D3EE.toInt(), vignette = 0.26f, swatch = 0xFF7C3AED.toInt()),
        Look("look.sunset", "Sunset", temperature = 0.36f, tint = 0.08f, exposure = 0.05f, split = 0.58f, shadowRgb = 0xFF7C2D12.toInt(), highRgb = 0xFFFDBA74.toInt(), swatch = 0xFFEA580C.toInt()),
        Look("look.neon", "Neon Night", contrast = 0.26f, saturation = 0.46f, temperature = -0.10f, split = 0.52f, shadowRgb = 0xFF3B0764.toInt(), highRgb = 0xFF22D3EE.toInt(), vignette = 0.32f, swatch = 0xFFA855F7.toInt()),
        Look("look.vintage", "Vintage", fade = 0.26f, temperature = 0.14f, saturation = -0.20f, contrast = -0.05f, vignette = 0.36f, grain = 0.32f, swatch = 0xFFB45309.toInt()),
        Look("look.noir", "Noir", mono = 1f, contrast = 0.34f, exposure = -0.02f, vignette = 0.40f, grain = 0.26f, swatch = 0xFF374151.toInt()),
        Look("look.silver", "Silver", mono = 1f, contrast = 0.12f, exposure = 0.09f, fade = 0.13f, swatch = 0xFF9CA3AF.toInt()),
        Look("look.sepia", "Sepia", mono = 1f, split = 0.92f, shadowRgb = 0xFF3F2A14.toInt(), highRgb = 0xFFE4C590.toInt(), contrast = 0.10f, vignette = 0.24f, swatch = 0xFF92400E.toInt()),
        Look("look.punch", "Punch", contrast = 0.32f, saturation = 0.50f, exposure = 0.05f, swatch = 0xFFEF4444.toInt()),
        Look("look.matte", "Matte", fade = 0.32f, contrast = -0.10f, saturation = -0.10f, vignette = 0.20f, swatch = 0xFF78716C.toInt()),
        Look("look.forest", "Forest", temperature = -0.07f, tint = -0.12f, saturation = 0.22f, contrast = 0.14f, split = 0.40f, shadowRgb = 0xFF14532D.toInt(), highRgb = 0xFFBBF7D0.toInt(), swatch = 0xFF16A34A.toInt()),
        Look("look.candy", "Candy", saturation = 0.46f, tint = 0.18f, temperature = 0.10f, exposure = 0.07f, swatch = 0xFFF472B6.toInt()),
    )

    val backgrounds: List<Background> = listOf(
        Background.None,
        Background.Blur,
        Background.Gradient("bg.studio", 0xFF111827.toInt(), 0xFF000000.toInt()),
        Background.Gradient("bg.sunset", 0xFFFF7E5F.toInt(), 0xFFFEB47B.toInt()),
        Background.Gradient("bg.ocean", 0xFF2193B0.toInt(), 0xFF6DD5ED.toInt()),
        Background.Gradient("bg.candy", 0xFFEC4899.toInt(), 0xFF8B5CF6.toInt()),
        Background.Gradient("bg.mint", 0xFF10B981.toInt(), 0xFFA7F3D0.toInt()),
        Background.Gradient("bg.midnight", 0xFF0F172A.toInt(), 0xFF4C1D95.toInt()),
        Background.Gradient("bg.gold", 0xFFB45309.toInt(), 0xFFFDE68A.toInt()),
        Background.Gradient("bg.aurora", 0xFF022C22.toInt(), 0xFF6D28D9.toInt()),
        Background.Gradient("bg.stage", 0xFF111111.toInt(), 0xFF7C3AED.toInt()),
        Background.Gradient("bg.sky", 0xFF38BDF8.toInt(), 0xFFE0F2FE.toInt()),
        Background.Gradient("bg.rose", 0xFF9F1239.toInt(), 0xFFFDA4AF.toInt()),
        Background.Gradient("bg.neon", 0xFF0F172A.toInt(), 0xFFDB2777.toInt()),
        Background.Gradient("bg.forest", 0xFF052E16.toInt(), 0xFF166534.toInt()),
        Background.Gradient("bg.lava", 0xFF7C2D12.toInt(), 0xFFF97316.toInt()),
        Background.Gradient("bg.snow", 0xFFE2E8F0.toInt(), 0xFFF8FAFC.toInt()),
    )

    // Widths sized to the face, not over it: glasses ≈ 2.1× the inter-eye
    // distance (real frames are barely wider than the temples), headwear a
    // touch more. The earlier catalogue ran ~25% larger and read as the art
    // swallowing the face.
    val masks: List<Mask> = listOf(
        Mask("m.shades", "Shades", listOf(MaskLayer(LensStickers.Sunglasses, MaskLayer.Anchor.EyesMid, 2.15f, 0.42f)), "🕶️"),
        Mask("m.hearts", "Heart Eyes", listOf(MaskLayer(LensStickers.HeartGlasses, MaskLayer.Anchor.EyesMid, 2.3f, 0.5f)), "😍"),
        Mask("m.neon", "Neon", listOf(MaskLayer(LensStickers.NeonGlasses, MaskLayer.Anchor.EyesMid, 2.2f, 0.42f)), "🟦"),
        Mask("m.cat", "Kitty", listOf(
            MaskLayer(LensStickers.CatEars, MaskLayer.Anchor.Forehead, 2.4f, 0.5f, up = 0.7f),
            MaskLayer(LensStickers.CatNose, MaskLayer.Anchor.NoseTip, 1.25f, 0.55f, up = -0.1f),
        ), "🐱"),
        Mask("m.puppy", "Puppy", listOf(
            MaskLayer(LensStickers.DogEars, MaskLayer.Anchor.Forehead, 2.7f, 0.62f, up = 0.35f),
            MaskLayer(LensStickers.DogNose, MaskLayer.Anchor.NoseTip, 0.95f, 0.72f, up = -0.05f),
        ), "🐶"),
        Mask("m.bunny", "Bunny", listOf(MaskLayer(LensStickers.BunnyEars, MaskLayer.Anchor.Forehead, 1.9f, 1.1f, up = 1.2f)), "🐰"),
        Mask("m.crown", "Crown", listOf(MaskLayer(LensStickers.Crown, MaskLayer.Anchor.Forehead, 2.0f, 0.62f, up = 0.85f)), "👑"),
        Mask("m.flowers", "Flower Crown", listOf(MaskLayer(LensStickers.FlowerCrown, MaskLayer.Anchor.Forehead, 2.55f, 0.4f, up = 0.55f)), "🌸"),
        Mask("m.devil", "Devil", listOf(MaskLayer(LensStickers.DevilHorns, MaskLayer.Anchor.Forehead, 2.1f, 0.6f, up = 0.9f)), "😈"),
        Mask("m.stache", "Moustache", listOf(MaskLayer(LensStickers.Moustache, MaskLayer.Anchor.Mouth, 1.5f, 0.42f, up = 0.28f)), "🥸"),
        Mask("m.blush", "Blush", listOf(MaskLayer(LensStickers.Blush, MaskLayer.Anchor.NoseTip, 2.5f, 0.34f, up = -0.05f)), "☺️"),
        Mask("m.freckles", "Freckles", listOf(MaskLayer(LensStickers.Freckles, MaskLayer.Anchor.NoseTip, 2.1f, 0.4f, up = 0.1f)), "🙂"),
        Mask("m.stars", "Star Eyes", listOf(MaskLayer(LensStickers.StarGlasses, MaskLayer.Anchor.EyesMid, 2.2f, 0.48f)), "⭐"),
        Mask("m.angel", "Angel", listOf(MaskLayer(LensStickers.Halo, MaskLayer.Anchor.Forehead, 1.9f, 0.45f, up = 1.05f)), "😇"),
        Mask("m.sparkle", "Sparkle", listOf(MaskLayer(LensStickers.Sparkle, MaskLayer.Anchor.EyesMid, 2.7f, 0.7f, up = 0.15f)), "✨"),
        Mask("m.wings", "Wings", listOf(MaskLayer(LensStickers.Wings, MaskLayer.Anchor.Forehead, 3.4f, 0.7f, up = 0.2f)), "🪽"),
        Mask("m.bow", "Bow", listOf(MaskLayer(LensStickers.Bow, MaskLayer.Anchor.Forehead, 1.3f, 0.85f, up = 1.0f)), "🎀"),
        Mask("m.tears", "Tears", listOf(MaskLayer(LensStickers.Tears, MaskLayer.Anchor.EyesMid, 2.1f, 0.7f, up = -0.3f)), "😢"),
    )

    private val lookIndex = looks.associateBy { it.id }
    private val maskIndex = masks.associateBy { it.id }
    private val beautyIndex = beauty.associateBy { it.id }

    fun look(id: String): Look? = lookIndex[id]
    fun mask(id: String): Mask? = maskIndex[id]
    fun beautyPreset(id: String): BeautyPreset? = beautyIndex[id]

    /** The preset whose values match, for tray selection; null for a custom slider mix. */
    fun beautyPresetOf(b: Beauty): BeautyPreset? = beauty.firstOrNull { it.beauty == b }

    fun backgroundId(bg: Background): String = when (bg) {
        Background.None -> "bg.none"
        Background.Blur -> "bg.blur"
        is Background.Gradient -> bg.id
        is Background.Image -> "bg.image"
    }
}
