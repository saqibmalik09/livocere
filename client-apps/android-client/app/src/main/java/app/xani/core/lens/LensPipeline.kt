package app.xani.core.lens

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.net.Uri
import android.opengl.GLES11Ext
import android.opengl.GLES30
import android.opengl.Matrix
import android.os.Build
import android.os.SystemClock
import android.util.Log
import app.xani.BuildConfig
import app.xani.core.isolate.runFeature
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.nio.FloatBuffer
import java.util.concurrent.Executors
import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * A camera frame as the pipeline wants it: a texture plus the matrix that
 * maps quad texcoords onto upright, cover-cropped content (see [LensMath]).
 */
internal class LensSource(
    val tex: Int,
    val oes: Boolean,
    val texMatrix: FloatArray,
)

/**
 * The GPU half of Xani Lens. Context-agnostic: whoever calls owns an EGL
 * context current on this thread ([LensEngine] for Camera2, the RTC video
 * processor for libwebrtc/LiveKit — same path for live and later 1:1 calls).
 * All GL objects are created lazily on first use and sized to the working
 * canvas, which follows the device class.
 *
 * Per frame with effects on: source → full-res RGBA, same-frame quarter-res
 * skin mask (full body), half-res bilateral, quarter-res gaussian (background),
 * one composite pass, stickers. With everything off the caller never enters
 * [render] at all.
 *
 * Frame-synchronised effects: beauty is lag-free because its skin mask is
 * computed from the frame being drawn. Masks and background depend on ML
 * results, which — however fast the tracker — describe a frame captured a
 * couple of renders ago; drawing them on the newest frame trails every pan
 * and head turn by 2–3 frames. So with masks/background on, the source goes
 * into a small ring and the effect chain renders the frame from
 * [SyncDelay] renders back: the one the trackers analysed. Output is ~66 ms
 * behind the camera (below A/V sync detectability) and the mask sits on the
 * pixels it was measured from — the same way the AR-effects apps do it.
 */
internal class LensPipeline(
    context: Context,
    private val controller: LensController,
    private val caps: LensCaps,
) {
    private val app = context.applicationContext
    private val analyzer = LensAnalyzer(app)
    private val io = Executors.newSingleThreadExecutor { r -> Thread(r, "lens-io").apply { isDaemon = true } }

    private var progOes: Prog? = null
    private var prog2d: Prog? = null
    private var progBilateral: Prog? = null
    private var progBlur: Prog? = null
    private var progMix: Prog? = null
    private var progSkin: Prog? = null
    private var progBeauty: Prog? = null
    private var progSticker: Prog? = null
    private var progBgPrep: Prog? = null
    private var progBoxMean: Prog? = null
    private var progGlam: Prog? = null
    private var progMix2: Prog? = null
    private var progDenoise: Prog? = null

    private var pw = 0
    private var ph = 0
    /**
     * Full-res source ring: frame N lands in slot N % [SyncRing]. With
     * masks/background on, the effect chain draws slot N - [SyncDelay] — the
     * frame the trackers analysed — so results land on their own pixels.
     * Otherwise everything uses slot 0 and there is no delay.
     */
    private val srcRing = arrayOfNulls<Target>(SyncRing)
    private val ringFrame = LongArray(SyncRing) { -1L }
    private val ringNs = LongArray(SyncRing)
    /** Capture time of the frame on screen this render (= now unless synced). */
    private var displayNs = 0L
    private var halfT: Target? = null
    private var smoothT: Target? = null
    private var qA: Target? = null
    private var qB: Target? = null
    private var outT: Target? = null
    private var anaT: Target? = null
    private var segA: Target? = null
    private var segB: Target? = null
    private var segCurIsA = true
    private var segNewTex = 0
    private var segNewW = 0
    private var segNewH = 0
    private var segUpload: ByteBuffer? = null
    /** Ping-pong full-body skin masks (R8, quarter res). */
    private var skinA: Target? = null
    private var skinB: Target? = null
    private var skinCurIsA = true
    /**
     * Ping-pong semantic (skin, hair) confidence masks from the multiclass
     * selfie segmenter (RG8, quarter res) — r = skin, g = hair. Async ML like
     * [segA]/[segB], never gated behind the sync ring: glam/composite stay
     * zero-lag for beauty, so this trails real motion by a round or two
     * (temporal-blended, same tradeoff already accepted for the skin-tone
     * chroma reference). A soft, few-frame-stale hair boundary beats adding
     * sync delay to every Auto-beauty broadcast. Null targets (caps.semantic
     * off, or the model never loaded) leave uHasSem at 0 downstream.
     */
    private var semA: Target? = null
    private var semB: Target? = null
    private var semCurIsA = true
    private var semNewTex = 0
    private var semNewW = 0
    private var semNewH = 0
    private var semUpload: ByteBuffer? = null
    /** True once at least one semantic round has landed; sticky until a camera flip. */
    private var semReady = false
    private var seenSemSerial = -1L
    /**
     * Primary face centre when the shown semantic round's frame was SUBMITTED
     * (≈ captured), not when its result arrived; NaN = no face then. The
     * distinction is the camera-open ghost: the first round takes 1–2 s
     * (segmenter init), and anchoring to the face position at arrival made
     * any movement during inference invisible to the trust fade — a fully
     * trusted mask of the old pose printed a face shadow until round two.
     */
    private var semFaceCx = Float.NaN
    private var semFaceCy = Float.NaN
    /** Primary face centre recorded when the in-flight round was submitted. */
    private var semSubmitCx = Float.NaN
    private var semSubmitCy = Float.NaN
    /**
     * Per-frame trust in the semantic mask, 0..1 — how far the primary face
     * has moved since [semFaceCx]/[semFaceCy] were anchored. A still face is
     * 1 (full semantic gating); past ~4% of the frame it is 0 and the shaders
     * run on their same-frame fallback gates, so the stale mask can never
     * whiten the wall behind a moving head or shadow the newly exposed skin.
     * In the dark the tracker can lose the face entirely while the person
     * still moves; with no way to measure, trust decays instead of holding.
     */
    private var semTrust = 0f
    /**
     * Eased mean luma of the frame, 0..1 — sampled sparsely from the analysis
     * readback already mapped for ML, so measuring it costs no extra GPU work
     * or readback. Drives the low-light assist (shader toe lift, stronger
     * bilateral denoise, reduced sharpen/whiten so sensor noise and grey wash
     * are not amplified in the dark). Starts at daylight so nothing fires
     * before the first real measurement.
     */
    private var sceneLuma = 0.5f
    /** Rendered low-light factor, eased per frame — see the render() note on AE hunting. */
    private var lowLightShown = 0f
    /**
     * Denoiser-only strength, eased MUCH faster than [lowLightShown]. The
     * brightness lift needs the slow ~10 s ramp so it never races AE and
     * pumps; averaging more or fewer frames has no such flicker risk, so a
     * ~1–2 s ramp here was pure left-over caution — in practice it meant a
     * clip filmed right after walking into a dark room never reached full
     * noise reduction before the user already judged it ("still grainy").
     */
    private var denoiseStrength = 0f
    /** Hysteresis state for the low-light assist: engaged or not. */
    private var lowLightOn = false
    /**
     * Tracker-INDEPENDENT motion: mean |Δluma| of the same readback samples
     * against the previous round. The face tracker goes blind exactly when
     * motion is fastest (motion blur → detection fails → position is held),
     * and a trust fade measured only against that held position reads "no
     * movement" while the user is mid-turn — the stale semantic mask then
     * kept whitening the old spot until the tracker re-acquired ("whiteness
     * left behind, attaches again seconds later"). Pixels don't lie: any
     * real movement shows up here whether or not a face is being tracked.
     * Rises instantly, decays over ~4 rounds so a single clean frame mid-move
     * can't restore trust early.
     */
    private var frameMotion = 0f
    /**
     * Slow baseline of [frameMotion] — the sensor-noise floor of the frame
     * diff, which in a dark room (high ISO) sits well above any fixed
     * threshold. Trust cuts fire on motion ABOVE this baseline, so noise
     * alone can never flutter the semantic gates while the face is still.
     * Rises slowly (so real motion barely inflates it), falls quickly.
     */
    private var motionBase = 0f
    private var lumaPrev: FloatArray? = null
    private var lumaPrevValid = false
    /** captureNs of the semantic round on screen — stale rounds lose trust by age too. */
    private var semShownCaptureNs = 0L
    /** When glam first crossed [SemGlamFloor]; 0 while below. Debounces the model start. */
    private var semFloorSinceNs = 0L
    /** Previous render() entry time, for the stall watchdog. */
    private var lastRenderNs = 0L
    /** Consecutive renders whose gap exceeded [SlowFrameMs] while semantic was wanted. */
    private var slowStreak = 0
    /** Sticky for this session: the semantic model froze this device and stays off. */
    private var semBenched = false
    /** Eighth-res local skin tone (mask, Y, Cb, Cr × mask), widely blurred, same frame. */
    private var toneA: Target? = null
    private var toneB: Target? = null
    private var toneReady = false
    /** Glam (GPUPixel port) output, full res; null until targets exist. */
    private var glamT: Target? = null
    /** Low-light denoiser ping-pong history, full work res — see [denoise]. */
    private var denoiseA: Target? = null
    private var denoiseB: Target? = null
    private var denoiseCurIsA = true
    /** False until the first dark frame has seeded the history (avoids blending garbage). */
    private var denoiseReady = false
    /** For the one-line engage/disengage log — never logs on an unchanged state. */
    private var denoiseWasOn = false
    /** Whitening-grade LUTs from assets/lens (Apache-2.0, pixpark/gpupixel). 0 until loaded. */
    private var lutGray = 0
    private var lutOrigin = 0
    private var lutSkin = 0
    private var lutCustom = 0
    private var lutsTried = false
    private var whiteTex = 0
    /** Eased personal skin Cb/Cr for the GPU mask; NaN until first face sample. */
    private var skinRefCb = Float.NaN
    private var skinRefCr = Float.NaN
    private var bodyFade = 0f

    private var pbo = 0
    private var pboPending = false
    /** GPU fence after glReadPixels: lets the end of the same render hand the frame to the trackers without a stall. */
    private var readFence = 0L
    /** Two bitmaps so a new readback can land while a tracker still owns the other. */
    private var anaBmpA: Bitmap? = null
    private var anaBmpB: Bitmap? = null
    /** Newest mapped frame waiting for a tracker; null none. Prefer newest when behind. */
    private var pendingSubmitA: Boolean? = null
    private var pendingCaptureNs = 0L
    /** Wall time glReadPixels was issued for the in-flight PBO readback — not map time. */
    private var readbackCaptureNs = 0L
    /** Which buffer (A/true, B/false) each tracker currently holds; null = neither. Independent
     *  so a slow segmentation round never forces an overwrite of the frame face is still reading. */
    private var faceHoldsA: Boolean? = null
    private var segHoldsA: Boolean? = null
    private var semHoldsA: Boolean? = null
    private var frame = 0L
    private var seenFaceSerial = -1L
    private var seenSegSerial = -1L
    /** Most recent face displacement, for segmentation's blend-mix heuristic — may be a frame
     *  or two stale against the seg round it's applied to now that the two are decoupled. */
    private var lastFaceMotion = 0f
    private var faces: List<FaceInfo> = emptyList()
    /** 1 = full beauty mask; fades to 0 after a short hold when tracking drops. */
    private var faceFade = 1f

    // Render-rate face smoothing. The analyzer delivers raw measurements at
    // ~10–25 Hz; aiming each rendered frame at the measurement plus a short
    // velocity lead (position + scale), with a time constant that collapses
    // under motion, is what keeps a mask glued to a moving face.
    private var targetFaces: List<FaceInfo> = emptyList()
    private var shownFaces: List<FaceInfo> = emptyList()
    private var holdFaces: List<FaceInfo> = emptyList()
    private var holdUntilNs = 0L
    /** Per id: vx, vy, vrx, vry in uv/sec. */
    private val faceVel = HashMap<Int, FloatArray>()
    private var lastTargetNs = 0L
    private var lastCaptureNs = 0L
    private var lastStepNs = 0L
    private var appliedAgeNs = 0L
    private var lostCount = 0
    private var lastTraceNs = 0L
    private var traceFrames = 0
    private var traceDetects = 0
    private var traceSyncFrames = 0
    private var traceSyncHits = 0

    private val stickerTex = HashMap<String, Int>()
    private val quad: FloatBuffer = ByteBuffer.allocateDirect(16 * 4).order(ByteOrder.nativeOrder()).asFloatBuffer()
    private val faceArr = FloatArray(12)
    private val eyeLArr = FloatArray(6)
    private val eyeRArr = FloatArray(6)
    private val chinArr = FloatArray(6)
    private val mouthArr = FloatArray(6)

    private var bgImageUri: Uri? = null
    private var bgImageTex = 0
    private var bgImageW = 1
    private var bgImageH = 1
    @Volatile private var bgDecoded: Pair<Uri, Bitmap>? = null
    @Volatile private var bgDecoding: Uri? = null

    /** Working canvas size for an output of this aspect (w/h). */
    fun workSize(aspect: Float): Pair<Int, Int> {
        val long = caps.workLongEdge
        return if (aspect < 1f) Pair(round16((long * aspect).roundToInt()), round16(long))
        else Pair(round16(long), round16((long / aspect).roundToInt()))
    }

    /**
     * Copy the source straight to the bound framebuffer — the identity path,
     * one draw, no intermediate. Viewport must already be set.
     */
    fun blitSource(src: LensSource) {
        val p = if (src.oes) oes() else twoD()
        p.use()
        p.setMat4("uTexMatrix", src.texMatrix)
        GlKit.bind(0, if (src.oes) GLES11Ext.GL_TEXTURE_EXTERNAL_OES else GLES30.GL_TEXTURE_2D, src.tex, p.u("uTex"))
        GlKit.drawQuad(p.aPos, p.aTex)
    }

    /** Draw a 2D texture to the bound framebuffer through [texMatrix]. */
    fun blit2D(tex: Int, texMatrix: FloatArray = GlKit.IDENTITY) {
        val p = twoD()
        p.use()
        p.setMat4("uTexMatrix", texMatrix)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, tex, p.u("uTex"))
        GlKit.drawQuad(p.aPos, p.aTex)
    }

    /**
     * Compile the programs and size the targets before the first effect frame,
     * so switching from passthrough to a look costs one frame, not a compile.
     *
     * Every program, not just the common three: a lazily compiled shader runs
     * on the frame thread at the exact moment the user taps the filter that
     * needs it — the beauty composite alone is a few hundred milliseconds on a
     * mid chip, which reads as the whole phone hanging mid-broadcast. Paying
     * all of them here moves that cost behind the camera-open / connect phase,
     * where nobody is watching frames yet.
     */
    fun prewarm(aspect: Float) {
        for (step in prewarmSteps(aspect)) runFeature(Unit) { step() }
    }

    /**
     * The same prewarm as individually runnable pieces, cheapest first. The
     * multi-second ones (MediaPipe model load + GPU delegate build) are only
     * QUEUED from here — the analyzer builds them on its own `lens-ml`
     * thread, because even one such block on the frame thread starves
     * `updateTexImage`, fills the camera's buffer queue and wedges the HAL
     * (seen as a whole-phone freeze at go-live on a weak chip).
     *
     * Running the whole prewarm as one block on the frame thread holds every
     * camera frame behind it: on a budget chip (slow shader compiler, memory
     * pressure) that is a viewfinder that stays black for tens of seconds —
     * seen live on a Snapdragon 662. Hosts run these one message / one frame
     * at a time instead, so the passthrough blit (which only needs [oes]) is
     * on screen within the first frames while the rest compiles in the gaps.
     * Each getter stays lazy, so a filter tapped mid-warm still works.
     */
    fun prewarmSteps(aspect: Float): List<() -> Unit> = buildList {
        add { oes() }
        add { twoD() }
        add { beautyProg() }
        add { bilateral() }
        add { blur() }
        add { mix() }
        add { skinProg() }
        add { sticker() }
        add { bgPrep() }
        add { boxMean() }
        add { glamProg() }
        add { mix2() }
        add { denoiseProg() }
        // LUT PNG decode + upload (~0.5 MB once) behind camera-open, not on
        // the first glam frame mid-broadcast.
        add { ensureLuts() }
        add {
            val (w, h) = workSize(aspect)
            ensureTargets(w, h)
        }
        // Queue the MediaPipe face build on the analyzer's own thread (see
        // the kdoc above) so it starts behind camera-open instead of on the
        // first frame a face is tracked — but never runs here. The semantic
        // model is deliberately NOT prewarmed: Auto never uses it (see the
        // needSem gate in render) and its multi-second build is pure waste —
        // it builds lazily, async, if glam is ever raised past the floor.
        add { analyzer.prewarmFace() }
    }

    /**
     * Run the effect chain for the current state. Returns the result texture
     * (sized [workSize]) — valid until the next [render] or [release].
     */
    fun render(src: LensSource, aspect: Float): Int {
        val state = controller.value
        val beauty = state.beauty
        // Low-light factor 0..1. Most hosts stream in dim rooms — in the dark
        // the shaders lift the toe gently while sharpen/whiten throttle and
        // the bilateral denoises harder.
        //
        // The assist MUST NOT race the camera's own auto-exposure. The old
        // "fall fast / rise slow" shape lost that race the other way: AE
        // brightened → our lift dropped in ~1 s → sudden dim → AE eased off
        // → our lift climbed back → bright↔dim pump forever (the live report).
        // Two states only — off, or fully on — with a wide hysteresis band
        // and a slow equal-rate ramp (~10 s full swing at 10 fps). The
        // earlier continuous mapping made the lift track every AE wobble,
        // which on skin reads as the filter itself pulsing bright and dim.
        // state.lowLight is Camera2's own ISO×exposure dark flag (see
        // Camera2Session.adapt) — authoritative, and the ONLY signal
        // available the moment identity lifts for darkness alone (every
        // slider at 0): sceneLuma below still sits at its startup default
        // because analyze() never runs without a beauty/face/background need.
        // It force-engages low-light mode; sceneLuma keeps its own wider
        // band on top once ML analysis is also running for another reason.
        val lowRaw = ((0.18f - sceneLuma) / 0.12f).coerceIn(0f, 1f)
        if (lowRaw > 0.60f || state.lowLight) lowLightOn = true
        else if (lowRaw < 0.15f && !state.lowLight) lowLightOn = false
        val lowTarget = if (lowLightOn) 1f else 0f
        lowLightShown += (lowTarget - lowLightShown).coerceIn(-0.008f, 0.008f)
        val lowLight = lowLightShown
        // Denoiser strength rides the same on/off flag but ramps in ~1–2 s
        // instead of ~10 — see the field doc on why that is safe here.
        denoiseStrength += (lowTarget - denoiseStrength).coerceIn(-0.05f, 0.05f)
        val (w, h) = workSize(aspect)
        ensureTargets(w, h)
        frame++
        val now = System.nanoTime()

        // Gate for the semantic (hair/skin) analyzer round — caps.semantic
        // keeps Low-tier chips off it entirely; otherwise it runs only when
        // glam is raised MANUALLY past the Auto default. The 256px class mask
        // exists to keep LUT whitening off hair, which matters at the hard
        // grades; at Auto's mild glam the colour-heuristic gates are enough,
        // and a third continuously-running ML model is exactly the load that
        // melted the weak-GPU devices (render fps 4–9, heat, system freeze
        // mid-broadcast). The same-frame skin mask and tone map (not this
        // model) carry all default-path beauty.
        //
        // Two protections on top of the caps gate (device classing is
        // RAM-based and cannot see a weak GPU):
        //  · Debounce — the slider must REST past the floor before the model
        //    starts. A drag across 35% must not kick off a multi-second GPU
        //    model build mid-gesture; that build contends with the camera and
        //    the system compositor, which is the "whole phone froze when I
        //    changed glam" report.
        //  · Watchdog below — once running, sustained render stalls bench it.
        val glamWantsSem = caps.semantic && !semBenched && beauty.glam >= SemGlamFloor
        if (glamWantsSem) {
            if (semFloorSinceNs == 0L) semFloorSinceNs = now
        } else {
            semFloorSinceNs = 0L
        }
        val needSem = glamWantsSem && now - semFloorSinceNs >= SemDebounceNs

        // Watchdog: if frames stall hard while the semantic model is wanted
        // (building or running), the GPU is past its budget on this device —
        // bench the model for the session and free the GPU. Glam falls back
        // to its colour-heuristic gates (mild visual difference); the phone
        // stops freezing. Self-healing beats a 30-second system freeze and an
        // ANR kill. Six consecutive >150 ms gaps ≈ one second of real misery
        // — far above anything the dark-room 15 fps camera mode produces.
        if (lastRenderNs != 0L && (needSem || analyzer.isSemBusy)) {
            val gapMs = (now - lastRenderNs) / 1_000_000
            slowStreak = if (gapMs > SlowFrameMs) slowStreak + 1 else 0
            if (slowStreak >= SlowFrameStreak) {
                slowStreak = 0
                semBenched = true
                analyzer.benchSem("render stalled: $SlowFrameStreak gaps >${SlowFrameMs}ms (last ${gapMs}ms)")
            }
        } else {
            slowStreak = 0
        }
        lastRenderNs = now

        // 1. Source → full-res working frame, into this frame's ring slot.
        // Only masks/background pay the sync delay; beauty alone is already
        // same-frame and stays at zero latency.
        val needsSync = (state.masks.isNotEmpty() && caps.masks) ||
            (state.background != Background.None && caps.background)
        val curSlot = if (needsSync) (frame % SyncRing).toInt() else 0
        val cur = srcRing[curSlot]!!
        cur.bind()
        blitSource(src)
        ringFrame[curSlot] = frame
        ringNs[curSlot] = now

        // The frame the effect chain draws: SyncDelay renders back when the
        // ring has it, else the newest (first frames after a toggle / flip).
        var s = cur
        displayNs = now
        if (needsSync) {
            traceSyncFrames++
            val shownFrame = frame - SyncDelay
            val slot = (shownFrame % SyncRing).toInt()
            if (shownFrame >= 1 && ringFrame[slot] == shownFrame) {
                s = srcRing[slot]!!
                displayNs = ringNs[slot]
            }
        }

        // Low-light temporal + chroma denoise: the actual fix for sensor
        // grain ("dancing ants" in a dark room), not just hiding it by
        // dimming or softening one frame. Runs even with every beauty slider
        // at 0 — see LensState.identity / lowLight — because noise cleanup
        // is not a "filter" from the host's point of view. No-op, zero GPU
        // cost once denoiseStrength eases back to 0 in a brighter room.
        s = denoise(s, denoiseStrength)

        // 2. ML analysis on a small copy of the *newest* frame. Face,
        // segmentation and the semantic glam mask are each bounded to one
        // round in flight, independently.
        if (state.needsFace || state.needsSegmentation || needSem) {
            analyze(state, cur, now, needSem)
            consumeFaces()
            consumeSeg()
            consumeSem()
            advanceFaces()
        } else {
            faces = emptyList()
            targetFaces = emptyList()
            shownFaces = emptyList()
            holdFaces = emptyList()
            faceFade = 0f
            bodyFade = 0f
            faceVel.clear()
        }

        // 2b. Semantic trust for this frame, led by the AI face tracker's own
        // state — not just anchor distance. The old check compared against
        // `faces`, but under fast motion the tracker goes blind (motion blur
        // → detection fails → position is HELD), the held position reads "no
        // movement", and the stale mask kept full trust: whiteness stayed
        // printed at the old spot until the tracker re-acquired seconds
        // later. Every signal the tracker produces now caps trust:
        //   anchor   — AI-measured face displacement since the shown round's
        //              frame (only meaningful while measurements are fresh);
        //   speed    — the tracker's measured velocity: it survives into the
        //              hold, so "lost while moving fast" is known even blind;
        //   hold     — the tracker is coasting on a held position, its anchor
        //              comparison is fiction, fade with the hold;
        //   fresh    — no accepted measurement recently → don't trust it;
        //   age      — the shown semantic round itself is too old;
        //   pixels   — last-resort frame diff for when the tracker is fully
        //              blind (no face, no velocity) but the scene is moving.
        // The same-frame fallback gates take over whenever this drops, so
        // beauty itself never detaches — only the stale refinement lets go.
        // needSem gate: once glam turns off, any mask left from earlier in
        // the session is stale and unrefreshed — trust must read zero so the
        // composite's hair cut never consumes it.
        semTrust = if (!semReady || !needSem) {
            0f
        } else {
            val f = faces.firstOrNull()
            val anchor = if (f == null || semFaceCx.isNaN()) {
                // Nothing to measure against (tracker lost the face — common
                // in the dark, exactly when prints were reported): decay
                // fast instead of holding yesterday's trust.
                (semTrust - 0.30f).coerceAtLeast(0f)
            } else {
                val moved = hypot(f.cx - semFaceCx, f.cy - semFaceCy)
                (1f - (moved - 0.010f) / 0.030f).coerceIn(0f, 1f)
            }
            val vel = f?.let { faceVel[it.id] }
            val speed = if (vel == null) 0f else hypot(vel[0], vel[1])
            val speedCut = 1f - ((speed - 0.06f) / 0.20f).coerceIn(0f, 1f)
            val holdCut = if (targetFaces.isEmpty()) faceFade * faceFade else 1f
            val sinceMeasure = (now - lastTargetNs) / 1e9f
            val freshCut = 1f - ((sinceMeasure - 0.35f) / 0.35f).coerceIn(0f, 1f)
            val sinceShown = (now - semShownCaptureNs) / 1e9f
            // The two still-face cuts must NEVER flutter at rest — each
            // flutter flips the shaders between the semantic and fallback
            // gates, whose coverage differs, and the face visibly pumps.
            // Age: generous 1.2 s floor (dark-room analyzer cadence hiccups
            // past shorter caps while the face hasn't moved at all).
            // Pixels: floor rides the measured noise baseline instead of a
            // constant — a dark room's sensor noise sits wherever it sits,
            // and only motion clearly above it counts.
            val ageCut = 1f - ((sinceShown - 1.20f) / 0.60f).coerceIn(0f, 1f)
            val pixelFloor = 0.03f + motionBase * 1.6f
            val pixelCut = 1f - ((frameMotion - pixelFloor) / 0.05f).coerceIn(0f, 1f)
            val target = minOf(anchor, speedCut, holdCut, freshCut, ageCut, pixelCut)
            // Fall instantly (ghost safety) but RISE slowly: a recovery after
            // a flutter fades the semantic gates back in over ~0.5 s instead
            // of snapping — the remaining dips are too gradual to see.
            if (target < semTrust) target else min(target, semTrust + 0.06f)
        }

        // 3. Same-frame full-body skin mask (quarter res) — before bilateral so
        // tone edges follow this frame, not an ML oval from N ms ago.
        val needBeauty = beauty.smooth > 0f || beauty.sharpen > 0f || beauty.whiten > 0f || beauty.glow > 0f ||
            beauty.brightness > 0f || beauty.lightening > 0f || beauty.contrast > 0f ||
            beauty.redness > 0f || beauty.pinkness > 0f || beauty.lips > 0f
        if (needBeauty) buildSkinMask(s)

        // 3b. Glam stage (GPUPixel port): smoothing + LUT whitening on the
        // source frame. Everything after this — bilateral, composite,
        // background — reads the glam output, so the in-house channels layer
        // on top of it. The skin mask above stays on the raw frame: its
        // personal chroma reference was sampled by ML from raw colours, and
        // the mask is positional, so it applies to the graded frame as-is.
        // At glam = 0 this is a no-op and the chain is exactly the old one.
        // toneReady is same-frame only when buildSkinMask ran this render;
        // otherwise the glam hair guard falls back to its plain luma gate.
        val sb = if (beauty.glam > 0f) glamPass(s, beauty.glam, toneReady && needBeauty, lowLight) ?: s else s

        // 4. Half-res bilateral (any channel that needs smooth/detail).
        val needSmooth = beauty.smooth > 0f || beauty.sharpen > 0f || beauty.whiten > 0f || beauty.glow > 0f ||
            beauty.brightness > 0f || beauty.lightening > 0f || beauty.contrast > 0f
        if (needSmooth) {
            halfT!!.bind()
            blit2D(sb.tex)
            val bp = bilateral()
            smoothT!!.bind()
            bp.use()
            bp.set("uTexel", 1f / halfT!!.w, 1f / halfT!!.h)
            // Wider range in the dark: low-light frames are dominated by
            // sensor noise, which the edge-preserving bilateral removes for
            // free once the range tolerance covers the noise amplitude.
            bp.set("uRange", 0.08f + 0.08f * beauty.smooth.coerceAtLeast(0.25f) + 0.05f * lowLight)
            GlKit.bind(0, GLES30.GL_TEXTURE_2D, halfT!!.tex, bp.u("uTex"))
            bp.setMat4("uTexMatrix", GlKit.IDENTITY)
            GlKit.drawQuad(bp.aPos, bp.aTex)
        }

        // 5. Background layer.
        val bg = state.background
        var bgMode = 0
        var bgTex = whiteTex
        when (bg) {
            Background.None -> Unit
            Background.Blur -> {
                bgMode = 1
                bgTex = blurBackground(sb)
            }
            is Background.Gradient -> bgMode = 2
            is Background.Image -> {
                bgMode = 3
                bgTex = imageBackground(bg.uri) ?: run { bgMode = 2; whiteTex }
            }
        }

        // 6. Composite: reshape, full-body skin, background, grade.
        val look = LensCatalog.look(state.lookId) ?: LensCatalog.look(LensCatalog.NaturalLook)!!
        val out = outT!!
        out.bind()
        val p = beautyProg()
        p.use()
        p.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, sb.tex, p.u("uSrc"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, smoothT?.tex ?: sb.tex, p.u("uSmooth"))
        GlKit.bind(2, GLES30.GL_TEXTURE_2D, segCur().tex, p.u("uSeg"))
        GlKit.bind(3, GLES30.GL_TEXTURE_2D, bgTex, p.u("uBg"))
        GlKit.bind(4, GLES30.GL_TEXTURE_2D, if (needBeauty) skinCur().tex else whiteTex, p.u("uSkinMask"))
        val toneTex = if (needBeauty && toneReady) toneA?.tex else null
        val evenOn = toneTex != null
        GlKit.bind(5, GLES30.GL_TEXTURE_2D, toneTex ?: whiteTex, p.u("uTone"))
        // Semantic data reaches the composite only while the sem rounds are
        // actually being refreshed (needSem); a sticky semReady from an
        // earlier glam session must not feed a stale mask to the hair cut.
        val semOn = semReady && needSem
        GlKit.bind(8, GLES30.GL_TEXTURE_2D, if (semOn) semCur().tex else whiteTex, p.u("uSemMask"))
        p.set("uHasSem", if (semOn) 1f else 0f)
        p.set("uSemTrust", semTrust)
        p.set("uSize", w.toFloat(), h.toFloat())
        p.set("uSmoothAmt", beauty.smooth)
        p.set("uWhiten", beauty.whiten)
        // Sharpen throttled in the dark — the high-pass otherwise amplifies
        // sensor noise into visible grain exactly when hosts need help most.
        p.set("uSharpen", beauty.sharpen * (1f - 0.6f * lowLight))
        p.set("uLowLift", lowLight)
        p.set("uEyes", if (faces.isEmpty()) 0f else beauty.eyes)
        p.set("uSlim", if (faces.isEmpty()) 0f else beauty.slim)
        p.set("uGlow", beauty.glow)
        p.set("uBrightness", beauty.brightness)
        p.set("uLightening", beauty.lightening)
        p.set("uRedness", beauty.redness)
        p.set("uPinkness", beauty.pinkness)
        p.set("uFaceContrast", beauty.contrast)
        p.set("uBodyFade", if (needBeauty) bodyFade else 0f)
        // Eye-area evenness follows the whitening sliders; both at 0 is off.
        val whitening = beauty.lightening > 0f || beauty.brightness > 0f
        // Higher base (0.45) since the conservative Auto retune: evenness is
        // the channel that conceals dark circles / under-brow shadow toward
        // the local tone, and it must not weaken just because the whitening
        // sliders came down — it targets gaps, not absolute brightness.
        val even = if (evenOn && whitening) {
            (0.45f + 0.55f * beauty.lightening + 0.25f * beauty.brightness).coerceAtMost(0.85f)
        } else {
            0f
        }
        p.set("uEven", even)
        p.set("uGlamGain", 1f + 0.30f * beauty.glam)
        p.set("uLips", if (evenOn && faces.isNotEmpty()) beauty.lips else 0f)
        pushFaces(p)
        p.set("uBgMode", bgMode)
        if (bg is Background.Gradient) {
            p.setColor("uBgTop", bg.top)
            p.setColor("uBgBottom", bg.bottom)
        } else {
            p.set("uBgTop", 0.05f, 0.05f, 0.08f)
            p.set("uBgBottom", 0f, 0f, 0f)
        }
        p.set("uBgEdge", 0.10f)
        bgRect(p, w, h)
        p.set("uExposure", look.exposure)
        p.set("uContrast", look.contrast)
        p.set("uSaturation", look.saturation)
        p.set("uTemp", look.temperature)
        p.set("uTint", look.tint)
        p.set("uFade", look.fade)
        p.set("uVignette", look.vignette)
        p.set("uHue", look.hue)
        p.set("uSplit", look.split)
        p.set("uMono", look.mono)
        p.set("uGrain", look.grain)
        p.set("uTime", (SystemClock.uptimeMillis() % 100_000L) / 1000f)
        p.setColor("uShadow", look.shadowRgb)
        p.setColor("uHigh", look.highRgb)
        GlKit.drawQuad(p.aPos, p.aTex)

        // 7. Face masks.
        if (state.masks.isNotEmpty() && faces.isNotEmpty()) drawMasks(state, w, h)

        // 7b. Debug builds only: replace the frame with an internal texture so
        // the gates can be tuned by looking at what they actually see, instead
        // of guessing from the finished frame. Red = skin confidence (R8),
        // red/green = semantic skin/hair (RG8), colour = the tone map.
        if (BuildConfig.DEBUG && LensDebug.view != 0) {
            out.bind()
            val dbgTex = when (LensDebug.view) {
                1 -> if (needBeauty) skinCur().tex else whiteTex
                2 -> if (needBeauty && toneReady) toneA?.tex ?: whiteTex else whiteTex
                else -> if (semReady) semCur().tex else whiteTex
            }
            blit2D(dbgTex)
        }

        // 8. If the GPU has already finished this frame's readback, hand it to
        // the trackers now instead of at the top of the next render — buys the
        // ML a full frame of headroom, so its result is ready when this frame
        // reaches the screen SyncDelay renders from now. Never blocks.
        if (state.needsFace || state.needsSegmentation || needSem) drainReadback(state, needSem, opportunistic = true)

        GLES30.glBindFramebuffer(GLES30.GL_FRAMEBUFFER, 0)
        if (BuildConfig.DEBUG) tracePace()
        return out.tex
    }

    /**
     * Drop predicted faces and velocity. Camera flip reuses tracking ids with
     * a new geometry; keeping the old lead paints beauty on the wrong side.
     */
    fun resetTracking() {
        analyzer.dropLatest()
        faces = emptyList()
        targetFaces = emptyList()
        shownFaces = emptyList()
        holdFaces = emptyList()
        faceVel.clear()
        faceFade = 0f
        bodyFade = 0f
        skinRefCb = Float.NaN
        skinRefCr = Float.NaN
        lastTargetNs = 0L
        lastCaptureNs = 0L
        lastStepNs = 0L
        lastFaceMotion = 0f
        seenFaceSerial = -1L
        seenSegSerial = -1L
        seenSemSerial = -1L
        semReady = false
        semHoldsA = null
        semFaceCx = Float.NaN
        semFaceCy = Float.NaN
        semSubmitCx = Float.NaN
        semSubmitCy = Float.NaN
        semTrust = 0f
        semShownCaptureNs = 0L
        frameMotion = 0f
        motionBase = 0f
        lumaPrevValid = false
        // Ring holds the old camera's last frames — don't show them after a flip.
        ringFrame.fill(-1L)
        // The old camera's content is not "history" for the new one.
        denoiseReady = false
    }

    fun release() {
        analyzer.release()
        listOf(
            progOes, prog2d, progBilateral, progBlur, progMix, progSkin, progBeauty, progSticker, progBgPrep,
            progBoxMean, progGlam, progMix2, progDenoise,
        ).forEach { it?.release() }
        progOes = null; prog2d = null; progBilateral = null; progBlur = null; progMix = null
        progSkin = null; progBeauty = null; progSticker = null; progBgPrep = null
        progBoxMean = null; progGlam = null; progMix2 = null; progDenoise = null
        listOf(lutGray, lutOrigin, lutSkin, lutCustom).forEach { GlKit.deleteTexture(it) }
        lutGray = 0; lutOrigin = 0; lutSkin = 0; lutCustom = 0
        lutsTried = false
        dropTargets()
        stickerTex.values.forEach { GlKit.deleteTexture(it) }
        stickerTex.clear()
        GlKit.deleteTexture(bgImageTex)
        bgImageTex = 0
        GlKit.deleteTexture(whiteTex)
        whiteTex = 0
        if (pbo != 0) {
            GLES30.glDeleteBuffers(1, intArrayOf(pbo), 0)
            pbo = 0
        }
        deleteFence()
        pboPending = false
        anaBmpA?.recycle(); anaBmpA = null
        anaBmpB?.recycle(); anaBmpB = null
        pendingSubmitA = null
        faceHoldsA = null
        segHoldsA = null
        semHoldsA = null
        skinRefCb = Float.NaN
        skinRefCr = Float.NaN
        bodyFade = 0f
        io.shutdownNow()
    }

    // ─── programs ────────────────────────────────────────────────────────────

    private fun oes() = progOes ?: Prog(LensShaders.VERT, LensShaders.FRAG_OES).also { progOes = it }
    private fun twoD() = prog2d ?: Prog(LensShaders.VERT, LensShaders.FRAG_2D).also { prog2d = it }
    private fun bilateral() = progBilateral ?: Prog(LensShaders.VERT, LensShaders.FRAG_BILATERAL).also { progBilateral = it }
    private fun blur() = progBlur ?: Prog(LensShaders.VERT, LensShaders.FRAG_BLUR).also { progBlur = it }
    private fun mix() = progMix ?: Prog(LensShaders.VERT, LensShaders.FRAG_MIX).also { progMix = it }
    private fun skinProg() = progSkin ?: Prog(LensShaders.VERT, LensShaders.FRAG_SKIN).also { progSkin = it }
    private fun beautyProg() = progBeauty ?: Prog(LensShaders.VERT, LensShaders.FRAG_BEAUTY).also { progBeauty = it }
    private fun sticker() = progSticker ?: Prog(LensShaders.VERT_STICKER, LensShaders.FRAG_STICKER).also { progSticker = it }
    private fun bgPrep() = progBgPrep ?: Prog(LensShaders.VERT, LensShaders.FRAG_BGPREP).also { progBgPrep = it }
    private fun boxMean() = progBoxMean ?: Prog(LensShaders.VERT, LensShaders.FRAG_BOXMEAN).also { progBoxMean = it }
    private fun glamProg() = progGlam ?: Prog(LensShaders.VERT, LensShaders.FRAG_GLAM).also { progGlam = it }
    private fun mix2() = progMix2 ?: Prog(LensShaders.VERT, LensShaders.FRAG_MIX2).also { progMix2 = it }
    private fun denoiseProg() = progDenoise ?: Prog(LensShaders.VERT, LensShaders.FRAG_DENOISE).also { progDenoise = it }

    // ─── glam (GPUPixel port) ────────────────────────────────────────────────

    /** Decode and upload the four whitening LUTs once per GL context. */
    private fun ensureLuts() {
        if (lutsTried) return
        lutsTried = true
        lutGray = lutTexture("lens/lookup_gray.png")
        lutOrigin = lutTexture("lens/lookup_origin.png")
        lutSkin = lutTexture("lens/lookup_skin.png")
        lutCustom = lutTexture("lens/lookup_light.png")
    }

    private fun lutTexture(path: String): Int = runFeature(0) {
        app.assets.open(path).use { BitmapFactory.decodeStream(it) }?.let { bmp ->
            GlKit.textureFrom(bmp, mipmap = false).also { bmp.recycle() }
        } ?: 0
    }

    /**
     * GPUPixel-ported beauty on the source frame: separable box mean at half
     * res (radius 4, spaced to match GPUPixel's full-res footprint), then one
     * full-res pass doing variance-guided smoothing plus the LUT whitening
     * grade. Uses halfT/smoothT as scratch — both are rebuilt by the
     * bilateral step right after, so nothing downstream sees stale data.
     * Returns null (caller falls back to the raw frame) if the LUTs are
     * missing, so a bad asset can never black out the camera.
     */
    private fun glamPass(src: Target, glam: Float, toneOk: Boolean, lowLight: Float): Target? {
        ensureLuts()
        if (lutGray == 0 || lutOrigin == 0 || lutSkin == 0 || lutCustom == 0) return null
        val out = glamT ?: return null
        val half = halfT ?: return null
        val scratch = smoothT ?: return null

        half.bind()
        blit2D(src.tex)
        val bm = boxMean()
        bm.use()
        bm.setMat4("uTexMatrix", GlKit.IDENTITY)
        scratch.bind()
        bm.set("uDir", 2.0f / half.w, 0f)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, half.tex, bm.u("uTex"))
        GlKit.drawQuad(bm.aPos, bm.aTex)
        half.bind()
        bm.set("uDir", 0f, 2.0f / half.h)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, scratch.tex, bm.u("uTex"))
        GlKit.drawQuad(bm.aPos, bm.aTex)

        out.bind()
        val p = glamProg()
        p.use()
        p.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, src.tex, p.u("uSrc"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, half.tex, p.u("uMean"))
        GlKit.bind(2, GLES30.GL_TEXTURE_2D, lutGray, p.u("uLutGray"))
        GlKit.bind(3, GLES30.GL_TEXTURE_2D, lutOrigin, p.u("uLutOrigin"))
        GlKit.bind(4, GLES30.GL_TEXTURE_2D, lutSkin, p.u("uLutSkin"))
        GlKit.bind(5, GLES30.GL_TEXTURE_2D, lutCustom, p.u("uLutCustom"))
        // Same-frame skin mask + blurred skin tone drive the whitening gates:
        // the grade lands on skin only (background keeps its colour) and
        // stops exactly where the beard/brows/hairline start.
        val toneTex = if (toneOk) toneA?.tex else null
        GlKit.bind(6, GLES30.GL_TEXTURE_2D, toneTex ?: whiteTex, p.u("uTone"))
        GlKit.bind(7, GLES30.GL_TEXTURE_2D, if (toneOk) skinCur().tex else whiteTex, p.u("uSkinMask"))
        // Semantic (hair/skin) confidence, once at least one round has
        // landed this session — stays off (uHasSem = 0) on Low tier, before
        // the first round, or if the bundled model ever fails to load, so
        // the gates below fall back to the colour-only heuristics.
        GlKit.bind(8, GLES30.GL_TEXTURE_2D, if (semReady) semCur().tex else whiteTex, p.u("uSemMask"))
        p.set("uHasSem", if (semReady) 1f else 0f)
        p.set("uSemTrust", semTrust)
        p.set("uHasTone", if (toneTex != null) 1f else 0f)
        p.set("uGlamBody", bodyFade.coerceIn(0f, 1f))
        p.set("uTexel", 1f / out.w, 1f / out.h)
        p.set("uSize", out.w.toFloat(), out.h.toFloat())
        // Eye landmarks only relax the darkness guard near lids/under-eye
        // (shader-eye fix below); glam itself stays landmark-free otherwise.
        pushFaces(p)
        // One slider drives the package: whitening leads (the look hosts
        // want), smoothing slightly behind it, a touch of high-pass so the
        // result stays crisp. GPUPixel's own demo caps whiten at 0.5 — the
        // top of our slider goes beyond it on purpose.
        p.set("uBlurAlpha", (glam * 0.9f).coerceAtMost(1f))
        // Both throttled in low light: the whitening grade reads grey/washed
        // on a dark noisy frame (the low-light assist in the composite lifts
        // luma properly instead), and sharpening would amplify sensor noise.
        // Manual-opt-in ceiling (0.85): glam is no longer in the Auto default,
        // and even a slider at 100 must not reach the full chalk grade whose
        // exclusion seams caused every reported boundary defect.
        p.set("uWhiten", (glam * 0.85f * (1f - 0.30f * lowLight)).coerceIn(0f, 1f))
        p.set("uSharpen", glam * 0.24f * (1f - 0.6f * lowLight))
        GlKit.drawQuad(p.aPos, p.aTex)
        return out
    }

    /**
     * Low-light spatial + temporal denoise ("3DNR"): an edge-aware
     * neighbour average within this frame, then blended against the
     * PREVIOUS OUTPUT of this same pass, motion-adaptive so random sensor
     * noise is averaged away while a real moving edge is never trailed by a
     * ghost — see [LensShaders.FRAG_DENOISE]. [strength] is [denoiseStrength]
     * (fast-eased 0..1 off [lowLightOn]), so it ramps in within ~1–2 s and
     * back out the same way — no separate state machine needed here.
     *
     * Returns [src] itself (no GPU work at all) once [strength] is back to
     * 0, and seeds the history with one plain copy the first time it turns
     * on instead of blending against stale/garbage pixels.
     */
    private fun denoise(src: Target, strength: Float): Target {
        if (strength <= 0f) {
            if (denoiseWasOn) {
                Log.i("XaniLens", "low-light denoiser disengaged")
                denoiseWasOn = false
            }
            denoiseReady = false
            return src
        }
        val a = denoiseA ?: return src
        val b = denoiseB ?: return src
        val next = if (denoiseCurIsA) b else a
        if (!denoiseReady) {
            next.bind()
            blit2D(src.tex)
            denoiseReady = true
            denoiseCurIsA = !denoiseCurIsA
            if (!denoiseWasOn) {
                Log.i("XaniLens", "low-light denoiser engaged")
                denoiseWasOn = true
            }
            return next
        }
        val hist = if (denoiseCurIsA) a else b
        next.bind()
        val p = denoiseProg()
        p.use()
        p.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, src.tex, p.u("uCur"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, hist.tex, p.u("uHist"))
        p.set("uTexel", 1f / next.w, 1f / next.h)
        // Spatial stage: edge-aware 4-neighbour luma average, the piece a
        // purely-temporal filter was missing — grain between NEIGHBOURING
        // pixels in one still frame needs a spatial pass, not a time axis.
        p.set("uSpatial", DenoiseSpatialMax * strength)
        p.set("uSpatialEdge", DenoiseSpatialEdge)
        // Temporal stage: current-frame weight floor at rest. 1.0
        // (pass-through) the instant strength crosses above 0, easing down
        // to DenoiseTemporalFloor at full strength — the fade-in/out IS
        // [denoiseStrength]'s own ramp, so there is no separate transition
        // to get wrong here.
        p.set("uTemporalMin", 1f - (1f - DenoiseTemporalFloor) * strength)
        p.set("uMotionLo", DenoiseMotionLo)
        p.set("uMotionHi", DenoiseMotionHi)
        p.set("uChroma", DenoiseChromaMax * strength)
        GlKit.drawQuad(p.aPos, p.aTex)
        denoiseCurIsA = !denoiseCurIsA
        return next
    }

    // ─── targets ─────────────────────────────────────────────────────────────

    private fun ensureTargets(w: Int, h: Int) {
        if (w == pw && h == ph && srcRing[0] != null) return
        dropTargets()
        pw = w
        ph = h
        for (i in 0 until SyncRing) srcRing[i] = Target(w, h)
        ringFrame.fill(-1L)
        outT = Target(w, h)
        glamT = Target(w, h)
        denoiseA = Target(w, h)
        denoiseB = Target(w, h)
        denoiseCurIsA = true
        denoiseReady = false
        halfT = Target(w / 2, h / 2)
        smoothT = Target(w / 2, h / 2)
        qA = Target(w / 4, h / 4)
        qB = Target(w / 4, h / 4)
        val aw = 256
        val ah = ((256f * h / w).roundToInt() / 2) * 2
        anaT = Target(aw, ah)
        anaBmpA?.recycle()
        anaBmpB?.recycle()
        anaBmpA = Bitmap.createBitmap(aw, ah, Bitmap.Config.ARGB_8888)
        anaBmpB = Bitmap.createBitmap(aw, ah, Bitmap.Config.ARGB_8888)
        pendingSubmitA = null
        faceHoldsA = null
        segHoldsA = null
        if (pbo == 0) {
            val ids = IntArray(1)
            GLES30.glGenBuffers(1, ids, 0)
            pbo = ids[0]
        }
        GLES30.glBindBuffer(GLES30.GL_PIXEL_PACK_BUFFER, pbo)
        GLES30.glBufferData(GLES30.GL_PIXEL_PACK_BUFFER, aw * ah * 4, null, GLES30.GL_STREAM_READ)
        GLES30.glBindBuffer(GLES30.GL_PIXEL_PACK_BUFFER, 0)
        deleteFence()
        pboPending = false
        segA = Target(256, 256, GLES30.GL_R8, GLES30.GL_RED).also { clearWhite(it) }
        segB = Target(256, 256, GLES30.GL_R8, GLES30.GL_RED).also { clearWhite(it) }
        segCurIsA = true
        val sw = (w / 4).coerceAtLeast(64)
        val sh = (h / 4).coerceAtLeast(64)
        skinA = Target(sw, sh, GLES30.GL_R8, GLES30.GL_RED).also { clearBlack(it) }
        skinB = Target(sw, sh, GLES30.GL_R8, GLES30.GL_RED).also { clearBlack(it) }
        skinCurIsA = true
        // (0, 0) = no skin / no hair signal yet; uHasSem stays 0 until the
        // first round lands (semReady), so glam/composite never read this as
        // real data before then. Allocated regardless of caps.semantic — a
        // quarter-res RG8 pair is trivial memory, and it keeps this lifecycle
        // identical to skinA/skinB instead of a conditional one.
        semA = Target(sw, sh, GLES30.GL_RG8, GLES30.GL_RG).also { clearBlack(it) }
        semB = Target(sw, sh, GLES30.GL_RG8, GLES30.GL_RG).also { clearBlack(it) }
        semCurIsA = true
        semReady = false
        toneA = Target((w / 8).coerceAtLeast(32), (h / 8).coerceAtLeast(32)).also { clearBlack(it) }
        toneB = Target((w / 8).coerceAtLeast(32), (h / 8).coerceAtLeast(32)).also { clearBlack(it) }
        if (whiteTex == 0) {
            whiteTex = GlKit.texture2D(1, 1)
            GLES30.glBindTexture(GLES30.GL_TEXTURE_2D, whiteTex)
            GLES30.glTexSubImage2D(
                GLES30.GL_TEXTURE_2D, 0, 0, 0, 1, 1, GLES30.GL_RGBA, GLES30.GL_UNSIGNED_BYTE,
                ByteBuffer.allocateDirect(4).put(byteArrayOf(-1, -1, -1, -1)).also { it.position(0) },
            )
            GLES30.glBindTexture(GLES30.GL_TEXTURE_2D, 0)
        }
        GLES30.glBindFramebuffer(GLES30.GL_FRAMEBUFFER, 0)
    }

    private fun clearWhite(t: Target) {
        t.bind()
        GLES30.glClearColor(1f, 1f, 1f, 1f)
        GLES30.glClear(GLES30.GL_COLOR_BUFFER_BIT)
    }

    private fun clearBlack(t: Target) {
        t.bind()
        GLES30.glClearColor(0f, 0f, 0f, 1f)
        GLES30.glClear(GLES30.GL_COLOR_BUFFER_BIT)
    }

    private fun dropTargets() {
        listOf(
            outT, glamT, halfT, smoothT, qA, qB, anaT, segA, segB, skinA, skinB, toneA, toneB, semA, semB,
            denoiseA, denoiseB,
        ).forEach { it?.release() }
        for (i in 0 until SyncRing) {
            srcRing[i]?.release()
            srcRing[i] = null
        }
        ringFrame.fill(-1L)
        outT = null; glamT = null; halfT = null; smoothT = null; qA = null; qB = null; anaT = null
        segA = null; segB = null; skinA = null; skinB = null; toneA = null; toneB = null
        semA = null; semB = null
        denoiseA = null; denoiseB = null; denoiseReady = false
        toneReady = false
        semReady = false
        semFaceCx = Float.NaN
        semFaceCy = Float.NaN
        semSubmitCx = Float.NaN
        semSubmitCy = Float.NaN
        semTrust = 0f
        semShownCaptureNs = 0L
        frameMotion = 0f
        motionBase = 0f
        // Sample positions depend on the analysis target size — invalid now.
        lumaPrev = null
        lumaPrevValid = false
        GlKit.deleteTexture(segNewTex)
        segNewTex = 0
        segNewW = 0
        segNewH = 0
        GlKit.deleteTexture(semNewTex)
        semNewTex = 0
        semNewW = 0
        semNewH = 0
    }

    private fun segCur(): Target = if (segCurIsA) segA!! else segB!!
    private fun skinCur(): Target = if (skinCurIsA) skinA!! else skinB!!
    /** Always the current ping-pong slot, same as [segCur]/[skinCur]; callers gate trust on [semReady]. */
    private fun semCur(): Target = if (semCurIsA) semA!! else semB!!

    /**
     * Build a same-frame full-body skin mask at quarter resolution.
     * Uses personal Cb/Cr when ML has sampled cheeks; otherwise a wide gate.
     * Temporal mix is current-heavy (≥0.62) so the edge cannot lag motion.
     * Reuses qA/qB only as scratch — blurBackground overwrites them later.
     */
    private fun buildSkinMask(src: Target) {
        val a = qA ?: return
        val b = qB ?: return
        val prev = skinCur()
        val next = if (skinCurIsA) skinB!! else skinA!!
        val hasRef = skinRefCb.isFinite() && skinRefCr.isFinite()
        // Ease body fade in once we have a skin ref or a tracked face.
        // A sticky skin ref keeps want at 1 even across brief tracker misses —
        // otherwise a MediaPipe gap of a few hundred ms pulled bodyFade toward
        // 0 (rate 0.28) and beauty visibly dimmed then flashed back, which
        // read as the bright↔dark pump on a still face.
        val want = when {
            hasRef -> 1f
            faces.isNotEmpty() -> 0.85f
            else -> 0f
        }
        val ease = if (want >= bodyFade) 0.28f else 0.06f
        bodyFade += (want - bodyFade) * ease
        toneReady = false
        if (bodyFade < 0.02f && want <= 0f) {
            bodyFade = 0f
            return
        }

        a.bind()
        val sp = skinProg()
        sp.use()
        sp.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, src.tex, sp.u("uTex"))
        if (hasRef) {
            sp.set("uSkinRef", skinRefCb, skinRefCr)
            sp.set("uSkinTol", 0.055f)
            sp.set("uHasRef", 1f)
        } else {
            sp.set("uSkinRef", 0.45f, 0.58f)
            sp.set("uSkinTol", 0.08f)
            sp.set("uHasRef", 0f)
        }
        GlKit.drawQuad(sp.aPos, sp.aTex)

        // Two separable blur rounds: a smooth mask means every adjustment
        // fades gradually across the face, so dark features keep their shape
        // instead of getting hard, posterized outlines.
        val bp = blur()
        bp.use()
        bp.setMat4("uTexMatrix", GlKit.IDENTITY)
        repeat(2) {
            b.bind()
            bp.set("uDir", 1.6f / a.w, 0f)
            GlKit.bind(0, GLES30.GL_TEXTURE_2D, a.tex, bp.u("uTex"))
            GlKit.drawQuad(bp.aPos, bp.aTex)
            a.bind()
            bp.set("uDir", 0f, 1.6f / a.h)
            GlKit.bind(0, GLES30.GL_TEXTURE_2D, b.tex, bp.u("uTex"))
            GlKit.drawQuad(bp.aPos, bp.aTex)
        }

        // Local skin tone: downsample to eighth res, then a wide blur (about
        // 9% of frame width) so each pixel sees the skin around its eye area.
        // No temporal blend, so it follows motion with zero lag.
        val ta = toneA
        val tb = toneB
        if (ta != null && tb != null) {
            ta.bind()
            blit2D(a.tex)
            bp.use()
            bp.setMat4("uTexMatrix", GlKit.IDENTITY)
            repeat(3) {
                tb.bind()
                bp.set("uDir", 2.0f / ta.w, 0f)
                GlKit.bind(0, GLES30.GL_TEXTURE_2D, ta.tex, bp.u("uTex"))
                GlKit.drawQuad(bp.aPos, bp.aTex)
                ta.bind()
                bp.set("uDir", 0f, 2.0f / ta.h)
                GlKit.bind(0, GLES30.GL_TEXTURE_2D, tb.tex, bp.u("uTex"))
                GlKit.drawQuad(bp.aPos, bp.aTex)
            }
            toneReady = true
        }

        next.bind()
        val m = mix()
        m.use()
        m.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, prev.tex, m.u("uPrev"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, a.tex, m.u("uNext"))
        // Current-heavy under motion (never lag the leading edge of a moving
        // arm/face); history-heavy at rest, where frame-to-frame mask jitter
        // from sensor noise is the only thing changing and shows up as the
        // face brightening/dimming on its own. Motion comes from the pixel
        // diff, not the tracker, so it is right even when ML is slow.
        val moving = ((frameMotion - (0.03f + motionBase * 1.6f)) / 0.05f).coerceIn(0f, 1f)
        m.set("uMix", 0.30f + 0.38f * moving)
        m.set("uFlipNext", 0)
        GlKit.drawQuad(m.aPos, m.aTex)
        skinCurIsA = !skinCurIsA
    }

    private fun round16(v: Int): Int = ((v + 8) / 16 * 16).coerceAtLeast(64)

    // ─── analysis ────────────────────────────────────────────────────────────

    /**
     * Drain last frame's readback (if the end-of-frame pass did not already),
     * then start this frame's: a 256px flipped copy of [cur] read back through
     * the PBO, tagged with [captureNs] so the smoother knows the frame's age.
     */
    private fun analyze(state: LensState, cur: Target, captureNs: Long, needSem: Boolean) {
        val ana = anaT ?: return
        drainReadback(state, needSem, opportunistic = false)
        // Start a new readback while trackers work — latest-frame pipeline.
        if (pboPending) return
        if (frame % caps.analyzeEvery != 0L) return
        // Flip V so the bitmap comes out row-0-top for the detectors.
        ana.bind()
        blit2D(cur.tex, FLIP_V)
        GLES30.glBindBuffer(GLES30.GL_PIXEL_PACK_BUFFER, pbo)
        GLES30.glReadBuffer(GLES30.GL_COLOR_ATTACHMENT0)
        readbackCaptureNs = captureNs
        GLES30.glReadPixels(0, 0, ana.w, ana.h, GLES30.GL_RGBA, GLES30.GL_UNSIGNED_BYTE, 0)
        GLES30.glBindBuffer(GLES30.GL_PIXEL_PACK_BUFFER, 0)
        deleteFence()
        readFence = runFeature(0L) { GLES30.glFenceSync(GLES30.GL_SYNC_GPU_COMMANDS_COMPLETE, 0) }
        pboPending = true
    }

    /** True when the GPU has completed everything up to the fence. Never waits (timeout 0). */
    private fun fenceSignaled(): Boolean {
        if (readFence == 0L) return false
        val r = GLES30.glClientWaitSync(readFence, 0, 0L)
        return r == GLES30.GL_ALREADY_SIGNALED || r == GLES30.GL_CONDITION_SATISFIED
    }

    private fun deleteFence() {
        if (readFence != 0L) {
            GLES30.glDeleteSync(readFence)
            readFence = 0L
        }
    }

    /**
     * Map the finished PBO readback into a free bitmap and hand it to whichever
     * tracker is idle. [opportunistic] (end of render) only maps once the GPU
     * fence has signalled — never a stall; the start-of-render call maps
     * unconditionally, by which point the copy is long done.
     */
    private fun drainReadback(state: LensState, needSem: Boolean, opportunistic: Boolean) {
        val ana = anaT ?: return
        val a = anaBmpA ?: return
        val b = anaBmpB ?: return
        // Finish last readback even while a tracker is busy — blocking here
        // was the main stall (PBO held until busy cleared, so no newer capture).
        if (pboPending && (!opportunistic || fenceSignaled())) {
            deleteFence()
            GLES30.glBindBuffer(GLES30.GL_PIXEL_PACK_BUFFER, pbo)
            val mapped = GLES30.glMapBufferRange(
                GLES30.GL_PIXEL_PACK_BUFFER, 0, ana.w * ana.h * 4, GLES30.GL_MAP_READ_BIT,
            ) as? ByteBuffer
            if (mapped != null) {
                // Scene luma (low-light assist) and frame motion (semantic
                // trust) from ~128 sparse RGBA samples of the buffer we
                // already have mapped. Absolute get() never touches position,
                // so the copy below is safe.
                val px = ana.w * ana.h
                val step = (px / SceneSamples).coerceAtLeast(1)
                val prev = lumaPrev ?: FloatArray(SceneSamples).also {
                    lumaPrev = it
                    lumaPrevValid = false
                }
                var lum = 0f
                var diff = 0f
                var n = 0
                var i = step / 2
                while (i < px && n < SceneSamples) {
                    val o = i * 4
                    val y = (0.299f * (mapped.get(o).toInt() and 0xFF) +
                        0.587f * (mapped.get(o + 1).toInt() and 0xFF) +
                        0.114f * (mapped.get(o + 2).toInt() and 0xFF)) / 255f
                    lum += y
                    diff += abs(y - prev[n])
                    prev[n] = y
                    i += step
                    n++
                }
                if (n > 0) {
                    // Eased per ML round (~10–25 Hz): settles within a second,
                    // never flickers the lift on a single dark/bright frame.
                    // Slow ease: AE hunting must not yank sceneLuma (and the
                    // low-light assist) every ML round — that was half of the
                    // bright↔dim pump in dim rooms.
                    sceneLuma += (lum / n - sceneLuma) * 0.08f
                    // Motion rises instantly, decays 0.75×/round (~4 rounds
                    // to clear) — see [frameMotion]. The baseline trails it
                    // slowly upward / quickly downward — see [motionBase].
                    if (lumaPrevValid) {
                        val d = diff / n
                        frameMotion = max(d, frameMotion * 0.75f)
                        motionBase += (d - motionBase) * (if (d < motionBase) 0.25f else 0.02f)
                    }
                    lumaPrevValid = true
                }
                // A buffer is off-limits while a tracker is mid-flight on it,
                // or while it still holds a capture some requested tracker
                // has not had a turn at yet. Face and seg clear their own
                // hold independently (below), so a slow segmentation round
                // never forces an overwrite of the frame face is still
                // reading — drop this readback entirely on the rare frame
                // where both buffers are spoken for, rather than corrupt one
                // a detector is actively processing.
                val aHeld = faceHoldsA == true || segHoldsA == true || semHoldsA == true || pendingSubmitA == true
                val bHeld = faceHoldsA == false || segHoldsA == false || semHoldsA == false || pendingSubmitA == false
                if (!aHeld || !bHeld) {
                    val intoA = !aHeld
                    val dest = if (intoA) a else b
                    runFeature(Unit) {
                        mapped.order(ByteOrder.nativeOrder())
                        mapped.position(0)
                        dest.copyPixelsFromBuffer(mapped)
                    }
                    pendingSubmitA = intoA
                    // The frame's own capture time (stamped in analyze() when
                    // glReadPixels was issued), not map time — mapping can
                    // trail the GPU copy by a frame, which under-counted
                    // staleness and left the dead-reckoning lead a frame
                    // short of the face's true position.
                    pendingCaptureNs = readbackCaptureNs
                }
                GLES30.glUnmapBuffer(GLES30.GL_PIXEL_PACK_BUFFER)
            }
            GLES30.glBindBuffer(GLES30.GL_PIXEL_PACK_BUFFER, 0)
            pboPending = false
        }
        // Hand the newest pending frame to whichever tracker is free; drop
        // older by overwrite. Each tracker clears its own hold independently
        // (including after a stale reject that never published a new
        // serial), so segmentation's cadence never throttles face.
        if (!analyzer.isFaceBusy) faceHoldsA = null
        if (!analyzer.isSegBusy) segHoldsA = null
        if (!analyzer.isSemBusy) semHoldsA = null
        val pending = pendingSubmitA
        if (pending != null) {
            val bmp = if (pending) a else b
            val needContours = state.masks.isNotEmpty() ||
                state.beauty.eyes > 0f || state.beauty.slim > 0f
            var faceTook = false
            var segTook = false
            var semTook = false
            if (state.needsFace && !analyzer.isFaceBusy) {
                if (analyzer.submitFace(bmp, needContours, pendingCaptureNs)) {
                    faceHoldsA = pending
                    faceTook = true
                }
            }
            if (state.needsSegmentation && caps.background && !analyzer.isSegBusy) {
                if (analyzer.submitSeg(bmp, pendingCaptureNs)) {
                    segHoldsA = pending
                    segTook = true
                }
            }
            if (needSem && !analyzer.isSemBusy) {
                if (analyzer.submitSem(bmp, pendingCaptureNs)) {
                    semHoldsA = pending
                    semTook = true
                    // Face position belonging to THIS frame (within a frame
                    // or two of its capture) — becomes the trust anchor when
                    // the round lands, however long inference takes.
                    val f = faces.firstOrNull()
                    semSubmitCx = f?.cx ?: Float.NaN
                    semSubmitCy = f?.cy ?: Float.NaN
                }
            }
            val faceDone = !state.needsFace || faceTook
            val segDone = !(state.needsSegmentation && caps.background) || segTook
            val semDone = !needSem || semTook
            if (faceDone && segDone && semDone) pendingSubmitA = null
        }
    }

    /** Consume the latest independently-published face round, if newer than the last one shown. */
    private fun consumeFaces() {
        val a = analyzer.latestFaces ?: return
        if (a.serial <= seenFaceSerial) return
        seenFaceSerial = a.serial
        faceHoldsA = null
        traceDetects++
        val now = System.nanoTime()
        appliedAgeNs = now - a.captureNs
        val dtA = if (lastCaptureNs == 0L) {
            0.08f
        } else {
            ((a.captureNs - lastCaptureNs) / 1e9f).coerceIn(0.02f, 0.3f)
        }
        lastCaptureNs = a.captureNs
        lastTargetNs = now
        var motion = 0f
        val prevTargets = targetFaces
        faceVel.clear()
        for (t in a.faces) {
            val p = prevTargets.firstOrNull { it.id == t.id } ?: continue
            val dx = t.cx - p.cx
            val dy = t.cy - p.cy
            val drx = t.rx - p.rx
            val dry = t.ry - p.ry
            motion = max(motion, hypot(dx, dy))
            faceVel[t.id] = floatArrayOf(
                (dx / dtA).coerceIn(-2f, 2f),
                (dy / dtA).coerceIn(-2f, 2f),
                (drx / dtA).coerceIn(-1f, 1f),
                (dry / dtA).coerceIn(-1f, 1f),
            )
        }
        lastFaceMotion = motion
        targetFaces = a.faces
        if (a.faces.isNotEmpty()) {
            holdFaces = a.faces
            holdUntilNs = now + FaceHoldNs
            faceFade = 1f
        }
        if (a.hasSkinRef) {
            if (!skinRefCb.isFinite()) {
                skinRefCb = a.skinCb
                skinRefCr = a.skinCr
            } else {
                // The reference gates the skin mask at ±0.055 chroma. A
                // noisy sample (dim room, 3 Hz tracker) that moved the ref
                // 22 % per round shifted mask coverage every round, and the
                // brightness / whitening lifts followed it — the "still face
                // pumps bright and dim" report. Ease slowly, and ignore a
                // single sample far from the running ref outright.
                val dCb = a.skinCb - skinRefCb
                val dCr = a.skinCr - skinRefCr
                if (hypot(dCb, dCr) < SkinRefOutlier) {
                    skinRefCb += dCb * SkinRefEase
                    skinRefCr += dCr * SkinRefEase
                }
            }
        }
    }

    /** Consume the latest independently-published segmentation round, if newer than the last one shown. */
    private fun consumeSeg() {
        val a = analyzer.latestSeg ?: return
        if (a.serial <= seenSegSerial) return
        seenSegSerial = a.serial
        segHoldsA = null
        if (a.segW <= 0 || a.segH <= 0 || a.seg.size < a.segW * a.segH) return
        if (segNewTex == 0 || segNewW != a.segW || segNewH != a.segH) {
            GlKit.deleteTexture(segNewTex)
            segNewTex = GlKit.texture2D(a.segW, a.segH, GLES30.GL_R8, GLES30.GL_RED)
            segNewW = a.segW
            segNewH = a.segH
            segUpload = ByteBuffer.allocateDirect(a.segW * a.segH).order(ByteOrder.nativeOrder())
        }
        val buf = segUpload ?: return
        buf.clear()
        buf.put(a.seg, 0, a.segW * a.segH)
        buf.position(0)
        GLES30.glPixelStorei(GLES30.GL_UNPACK_ALIGNMENT, 1)
        GLES30.glBindTexture(GLES30.GL_TEXTURE_2D, segNewTex)
        GLES30.glTexSubImage2D(GLES30.GL_TEXTURE_2D, 0, 0, 0, a.segW, a.segH, GLES30.GL_RED, GLES30.GL_UNSIGNED_BYTE, buf)
        GLES30.glBindTexture(GLES30.GL_TEXTURE_2D, 0)
        GLES30.glPixelStorei(GLES30.GL_UNPACK_ALIGNMENT, 4)
        val prev = segCur()
        val next = if (segCurIsA) segB!! else segA!!
        next.bind()
        val m = mix()
        m.use()
        m.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, prev.tex, m.u("uPrev"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, segNewTex, m.u("uNext"))
        // Current-frame heavy, and almost entirely current under motion: the
        // temporal blend exists to calm edge flicker at rest, but any held
        // history is a stale silhouette the moment the person moves — the
        // "background smears behind me" lag. Flicker is invisible in motion.
        // Uses the latest known face motion, which may be a round or two
        // stale now that face and seg are decoupled — fine for a heuristic.
        m.set("uMix", if (targetFaces.isEmpty()) 0.85f else (0.66f + lastFaceMotion * 8f).coerceAtMost(0.97f))
        m.set("uFlipNext", 1)
        GlKit.drawQuad(m.aPos, m.aTex)
        segCurIsA = !segCurIsA
    }

    /**
     * Consume the latest independently-published semantic round, if newer
     * than the last one shown. Raw class-index bytes → (skin, hair) packing
     * happens here, once per round (a handful of Hz), never per rendered
     * frame — the ping-pong blend below is what every frame actually samples.
     */
    private fun consumeSem() {
        val a = analyzer.latestSem ?: return
        if (a.serial <= seenSemSerial) return
        seenSemSerial = a.serial
        semHoldsA = null
        if (a.semW <= 0 || a.semH <= 0 || a.cls.size < a.semW * a.semH) return
        val sA = semA ?: return
        val sB = semB ?: return
        if (semNewTex == 0 || semNewW != a.semW || semNewH != a.semH) {
            GlKit.deleteTexture(semNewTex)
            semNewTex = GlKit.texture2D(a.semW, a.semH, GLES30.GL_RG8, GLES30.GL_RG)
            semNewW = a.semW
            semNewH = a.semH
            semUpload = ByteBuffer.allocateDirect(a.semW * a.semH * 2).order(ByteOrder.nativeOrder())
        }
        val buf = semUpload ?: return
        buf.clear()
        // selfie_multiclass_256x256 class index → (skin, hair): 2 body-skin
        // and 3 face-skin both count as skin; 1 is hair; everything else
        // (background, clothes, accessories) is neither.
        val n = a.semW * a.semH
        for (i in 0 until n) {
            val cls = a.cls[i].toInt() and 0xFF
            buf.put(if (cls == 2 || cls == 3) SEM_ON else SEM_OFF)
            buf.put(if (cls == 1) SEM_ON else SEM_OFF)
        }
        buf.position(0)
        GLES30.glPixelStorei(GLES30.GL_UNPACK_ALIGNMENT, 1)
        GLES30.glBindTexture(GLES30.GL_TEXTURE_2D, semNewTex)
        GLES30.glTexSubImage2D(GLES30.GL_TEXTURE_2D, 0, 0, 0, a.semW, a.semH, GLES30.GL_RG, GLES30.GL_UNSIGNED_BYTE, buf)
        GLES30.glBindTexture(GLES30.GL_TEXTURE_2D, 0)
        GLES30.glPixelStorei(GLES30.GL_UNPACK_ALIGNMENT, 4)
        val prev = semCur()
        val next = if (semCurIsA) sB else sA
        next.bind()
        val m = mix2()
        m.use()
        m.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, prev.tex, m.u("uPrev"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, semNewTex, m.u("uNext"))
        // Same current-heavy blend as the binary person mask: calms flicker
        // at rest, tracks real hair/head motion without a stale boundary.
        // The first round snaps fully — the previous ping-pong target has
        // never been written, so blending any of it in showed undefined
        // content for the first moments after camera open.
        m.set(
            "uMix",
            when {
                !semReady -> 1f
                targetFaces.isEmpty() -> 0.85f
                else -> (0.66f + lastFaceMotion * 8f).coerceAtMost(0.97f)
            },
        )
        m.set("uFlipNext", 1)
        GlKit.drawQuad(m.aPos, m.aTex)
        semCurIsA = !semCurIsA
        semReady = true
        // Anchor for the motion-trust fade: where the face was when this
        // round's frame was SUBMITTED, not where it is now. Any movement
        // that happened while inference ran (1–2 s on the first round after
        // camera open) then shows up as anchor distance and drops trust,
        // instead of being erased by re-anchoring to the current position.
        semFaceCx = semSubmitCx
        semFaceCy = semSubmitCy
        semShownCaptureNs = a.captureNs
    }

    /**
     * Render-rate smoother: ease toward the latest measurement dead-reckoned
     * (position + scale velocity) from its capture time to *this* rendered
     * frame. The old fixed per-detection lead left the aim standing still
     * between ML rounds, so a mask trailed a moving face by most of the
     * detection interval; re-extrapolating every frame keeps the sticker on
     * the face the way the same-frame GPU mask keeps beauty on the skin. At
     * rest velocity is ~0, so nothing jitters. Rest tau ~45 ms; under motion
     * ~10 ms; large jumps snap. On brief track loss, hold then fade — never
     * invent a full-frame beauty region.
     */
    private fun advanceFaces() {
        val now = System.nanoTime()
        val dt = if (lastStepNs == 0L) 0.033f else ((now - lastStepNs) / 1e9f).coerceIn(0.004f, 0.1f)
        lastStepNs = now
        if (targetFaces.isEmpty()) {
            if (holdFaces.isNotEmpty() && now < holdUntilNs) {
                // Stay at full strength for almost the whole hold; only the
                // last FaceFadeTailNs eases out. The old linear fade over the
                // entire hold made every brief MediaPipe miss (common at 3 Hz
                // with 400–600 ms age) dim beauty on a face that never left.
                val leftNs = holdUntilNs - now
                faceFade = if (leftNs >= FaceFadeTailNs) 1f
                else (leftNs / FaceFadeTailNs.toFloat()).coerceIn(0f, 1f)
                faces = holdFaces
                shownFaces = holdFaces
            } else {
                if (holdFaces.isNotEmpty()) lostCount++
                faces = emptyList()
                shownFaces = emptyList()
                holdFaces = emptyList()
                faceFade = 0f
                faceVel.clear()
            }
            return
        }
        faceFade = 1f
        // Measurement capture → the frame on screen. Frame-synced (masks /
        // background) that is the same frame, so lead is 0 and the sticker sits
        // exactly where it was measured; unsynced (beauty warp) it is capture →
        // now. Slightly damped so a stop never overshoots; capped so an ML stall
        // cannot fling the prediction.
        if (displayNs == lastCaptureNs) traceSyncHits++
        val lead = ((displayNs - lastCaptureNs) / 1e9f).coerceIn(0f, 0.16f) * 0.85f
        val prev = shownFaces.associateBy { it.id }
        faces = targetFaces.map { t ->
            val v = faceVel[t.id]
            val aim = if (v != null) {
                t.predict(v[0] * lead, v[1] * lead, v[2] * lead, v[3] * lead)
            } else {
                t
            }
            val p = prev[t.id] ?: return@map aim
            val d = hypot(aim.cx - p.cx, aim.cy - p.cy)
            // Snap when displacement is clearly a turn, not jitter.
            if (d > 0.045f) return@map aim
            val tau = 0.045f - 0.035f * min(1f, d * 22f)
            p.lerp(aim, 1f - exp(-dt / tau.coerceAtLeast(0.008f)))
        }
        shownFaces = faces
        holdFaces = faces
        holdUntilNs = now + FaceHoldNs
    }

    private fun pushFaces(p: Prog) {
        val n = faces.size.coerceAtMost(3)
        for (i in 0 until 3) {
            val f = faces.getOrNull(i)
            faceArr[i * 4] = f?.cx ?: 0f
            faceArr[i * 4 + 1] = f?.cy ?: 0f
            faceArr[i * 4 + 2] = f?.rx ?: 0f
            faceArr[i * 4 + 3] = f?.ry ?: 0f
            eyeLArr[i * 2] = f?.eyeL?.x ?: 0f
            eyeLArr[i * 2 + 1] = f?.eyeL?.y ?: 0f
            eyeRArr[i * 2] = f?.eyeR?.x ?: 0f
            eyeRArr[i * 2 + 1] = f?.eyeR?.y ?: 0f
            chinArr[i * 2] = f?.chin?.x ?: 0f
            chinArr[i * 2 + 1] = f?.chin?.y ?: 0f
            mouthArr[i * 2] = f?.mouth?.x ?: 0f
            mouthArr[i * 2 + 1] = f?.mouth?.y ?: 0f
        }
        p.set("uFaceCount", n)
        GLES30.glUniform4fv(p.u("uFace"), 3, faceArr, 0)
        GLES30.glUniform2fv(p.u("uEyeL"), 3, eyeLArr, 0)
        GLES30.glUniform2fv(p.u("uEyeR"), 3, eyeRArr, 0)
        GLES30.glUniform2fv(p.u("uChin"), 3, chinArr, 0)
        GLES30.glUniform2fv(p.u("uMouth"), 3, mouthArr, 0)
    }

    /** Sampled, debug-only — never logs every frame. */
    private fun tracePace() {
        traceFrames++
        val now = System.nanoTime()
        if (lastTraceNs == 0L) {
            lastTraceNs = now
            return
        }
        val dt = now - lastTraceNs
        if (dt < 2_000_000_000L) return
        val sec = dt / 1e9f
        val tracker = if (LensTracking.engine == LensTracking.Engine.MediaPipe) "mediapipe" else "mlkit"
        Log.i(
            "XaniLens",
            "ageMs=${appliedAgeNs / 1_000_000} detectHz=${traceDetects / sec} fps=${traceFrames / sec} " +
                "stale=${analyzer.staleDrops} lost=$lostCount faces=${faces.size} fade=$faceFade " +
                "body=$bodyFade skinRef=${skinRefCb.isFinite()} tracker=$tracker " +
                "sync=$traceSyncHits/$traceSyncFrames",
        )
        lastTraceNs = now
        traceFrames = 0
        traceDetects = 0
        traceSyncFrames = 0
        traceSyncHits = 0
    }

    // ─── background ──────────────────────────────────────────────────────────

    private fun blurBackground(s: Target): Int {
        val a = qA!!
        val b = qB!!
        // Knock the person out before blurring (colour premultiplied by the
        // background weight, weight in alpha). Blurring the raw frame smears
        // the person into a ghost halo around their own silhouette — the
        // single biggest "cheap portrait mode" tell. The composite divides
        // the blurred colour by the blurred weight to get pure background.
        a.bind()
        val pp = bgPrep()
        pp.use()
        pp.setMat4("uTexMatrix", GlKit.IDENTITY)
        GlKit.bind(0, GLES30.GL_TEXTURE_2D, s.tex, pp.u("uTex"))
        GlKit.bind(1, GLES30.GL_TEXTURE_2D, segCur().tex, pp.u("uSeg"))
        GlKit.drawQuad(pp.aPos, pp.aTex)
        val bp = blur()
        bp.use()
        bp.setMat4("uTexMatrix", GlKit.IDENTITY)
        repeat(3) {
            b.bind()
            bp.set("uDir", 2.0f / a.w, 0f)
            GlKit.bind(0, GLES30.GL_TEXTURE_2D, a.tex, bp.u("uTex"))
            GlKit.drawQuad(bp.aPos, bp.aTex)
            a.bind()
            bp.set("uDir", 0f, 2.0f / a.h)
            GlKit.bind(0, GLES30.GL_TEXTURE_2D, b.tex, bp.u("uTex"))
            GlKit.drawQuad(bp.aPos, bp.aTex)
        }
        return a.tex
    }

    private fun imageBackground(uri: Uri): Int? {
        if (bgImageTex != 0 && bgImageUri == uri) return bgImageTex
        bgDecoded?.let { (u, bmp) ->
            if (u == uri) {
                GlKit.deleteTexture(bgImageTex)
                bgImageTex = GlKit.textureFrom(bmp)
                bgImageW = bmp.width
                bgImageH = bmp.height
                bgImageUri = uri
                bgDecoded = null
                bmp.recycle()
                return bgImageTex
            }
        }
        if (bgDecoding != uri) {
            bgDecoding = uri
            io.execute {
                val bmp = runFeature(null) { decode(uri, 1280) }
                if (bmp != null) bgDecoded = uri to bmp
                if (bgDecoding == uri) bgDecoding = null
            }
        }
        return if (bgImageTex != 0) bgImageTex else null
    }

    private fun decode(uri: Uri, maxEdge: Int): Bitmap? {
        if (Build.VERSION.SDK_INT >= 28) {
            val source = ImageDecoder.createSource(app.contentResolver, uri)
            return ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
                val longEdge = maxOf(info.size.width, info.size.height).coerceAtLeast(1)
                decoder.setTargetSampleSize(maxOf(1, longEdge / maxEdge))
                decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
                decoder.isMutableRequired = false
            }
        }
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        app.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
        val opts = BitmapFactory.Options().apply {
            inSampleSize = maxOf(1, maxOf(bounds.outWidth, bounds.outHeight) / maxEdge)
        }
        return app.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, opts) }
    }

    private fun bgRect(p: Prog, w: Int, h: Int) {
        val work = w.toFloat() / h
        val img = bgImageW.toFloat() / bgImageH.coerceAtLeast(1)
        if (img > work) {
            val sx = work / img
            p.u("uBgRect").let { GLES30.glUniform4f(it, sx, 1f, (1f - sx) / 2f, 0f) }
        } else {
            val sy = img / work
            p.u("uBgRect").let { GLES30.glUniform4f(it, 1f, sy, 0f, (1f - sy) / 2f) }
        }
    }

    // ─── masks ───────────────────────────────────────────────────────────────

    private fun drawMasks(state: LensState, w: Int, h: Int) {
        val sp = sticker()
        sp.use()
        // Follows the tracking hold: a brief ML miss fades the mask out with
        // the beauty region instead of popping it off the face.
        sp.set("uAlpha", faceFade)
        GLES30.glEnable(GLES30.GL_BLEND)
        GLES30.glBlendFunc(GLES30.GL_ONE, GLES30.GL_ONE_MINUS_SRC_ALPHA)
        for (id in state.masks) {
            val mask = LensCatalog.mask(id) ?: continue
            for (layer in mask.layers) {
                val tex = stickerTex.getOrPut(layer.art) {
                    val bmp = LensStickers.draw(layer.art, layer.aspect)
                    GlKit.textureFrom(bmp).also { bmp.recycle() }
                }
                GlKit.bind(0, GLES30.GL_TEXTURE_2D, tex, sp.u("uTex"))
                for (f in faces) drawLayer(sp, f, layer, w, h)
            }
        }
        GLES30.glDisable(GLES30.GL_BLEND)
    }

    private fun drawLayer(sp: Prog, f: FaceInfo, layer: MaskLayer, w: Int, h: Int) {
        // Pixel space so the art keeps its shape on a non-square canvas.
        val elx = f.eyeL.x * w
        val ely = f.eyeL.y * h
        val erx = f.eyeR.x * w
        val ery = f.eyeR.y * h
        val inter = hypot(erx - elx, ery - ely).coerceAtLeast(4f)
        var ux = f.forehead.x * w - f.chin.x * w
        var uy = f.forehead.y * h - f.chin.y * h
        val ul = hypot(ux, uy)
        if (ul < 1f) {
            ux = 0f
            uy = 1f
        } else {
            ux /= ul
            uy /= ul
        }
        // Right vector from the eye line keeps glasses level with a tilted head.
        var rx = erx - elx
        var ry = ery - ely
        val rl = hypot(rx, ry).coerceAtLeast(1f)
        rx /= rl
        ry /= rl
        // Anchor art consistently regardless of which eye ML Kit called "left".
        if (rx * uy - ry * ux < 0f) {
            rx = -rx
            ry = -ry
        }
        val midX = (elx + erx) / 2f
        val midY = (ely + ery) / 2f
        var ax: Float
        var ay: Float
        when (layer.anchor) {
            MaskLayer.Anchor.EyesMid -> { ax = midX; ay = midY }
            MaskLayer.Anchor.NoseTip -> { ax = f.nose.x * w; ay = f.nose.y * h }
            MaskLayer.Anchor.Mouth -> { ax = f.mouth.x * w; ay = f.mouth.y * h }
            MaskLayer.Anchor.Forehead -> { ax = midX + ux * inter * 1.0f; ay = midY + uy * inter * 1.0f }
        }
        ax += ux * inter * layer.up
        ay += uy * inter * layer.up
        val hw = inter * layer.width / 2f
        val hh = hw * layer.aspect
        // Corners: bottom-left, bottom-right, top-left, top-right (strip order).
        fun put(i: Int, sx: Float, sy: Float, u: Float, v: Float) {
            val px = ax + rx * sx * hw + ux * sy * hh
            val py = ay + ry * sx * hw + uy * sy * hh
            quad.put(i * 4, px / w * 2f - 1f)
            quad.put(i * 4 + 1, py / h * 2f - 1f)
            quad.put(i * 4 + 2, u)
            quad.put(i * 4 + 3, v)
        }
        // Bitmap row 0 is the top of the art and lands at v = 0 after upload.
        put(0, -1f, -1f, 0f, 1f)
        put(1, 1f, -1f, 1f, 1f)
        put(2, -1f, 1f, 0f, 0f)
        put(3, 1f, 1f, 1f, 0f)
        GlKit.drawQuad(sp.aPos, sp.aTex, quad)
    }

    private companion object {
        /**
         * How long to keep the last face after ML drops it. Must cover the
         * worst MediaPipe gap on a weak chip (~600 ms age at 3 Hz) with
         * margin, otherwise a still face "loses" beauty every other miss.
         * Only the last [FaceFadeTailNs] actually fades — see advanceFaces.
         */
        const val FaceHoldNs = 1_600_000_000L

        /** Soft fade at the end of [FaceHoldNs]; the rest of the hold is full strength. */
        const val FaceFadeTailNs = 250_000_000L

        /** Per-round ease of the personal skin chroma reference (was 0.22). */
        const val SkinRefEase = 0.06f

        /** A single sample this far (Cb/Cr) from the running ref is noise; skip it. */
        const val SkinRefOutlier = 0.05f

        /**
         * Renders between a frame's capture and its display with masks /
         * background on. Two frames (~66 ms at 30 fps) covers readback + a
         * MediaPipe/ML Kit round on a mid chip, and is below the threshold at
         * which video trailing audio becomes noticeable. Ring = delay + 1.
         */
        const val SyncDelay = 2L
        const val SyncRing = 3
        val SEM_ON: Byte = 255.toByte()
        val SEM_OFF: Byte = 0.toByte()

        /** Sparse pixels sampled from the ML readback for scene luma + motion. */
        const val SceneSamples = 128

        /**
         * Glam level at which the semantic (hair/skin) model joins in. Above
         * Auto's mild default (0.18) so default beauty never runs a third ML
         * model; a manual slider past ~35 is asking for the hard grade, where
         * the hair exclusion earns its cost.
         */
        const val SemGlamFloor = 0.35f

        /** Glam must rest past the floor this long before the semantic model starts (no mid-drag builds). */
        const val SemDebounceNs = 800_000_000L

        /** A render gap above this counts as a stall for the semantic watchdog. */
        const val SlowFrameMs = 150L

        /** Consecutive stalled renders before the semantic model is benched for the session. */
        const val SlowFrameStreak = 6

        /**
         * Low-light denoiser current-frame weight floor at rest (full dark):
         * output ≈ history × (1 - this) + current × this per frame — an IIR
         * average, so this compounds over many renders, not just one blend.
         * 0.12 settles to roughly a 9-frame-equivalent average (noise std
         * down to ~sqrt(0.12/(2-0.12)) ≈ 25% of raw). Safe to run this deep
         * now that stage 1 (spatial, below) feeds it an already-cleaner
         * frame — a purely-temporal filter needed a shallower floor to avoid
         * trailing motion, since it had no other way to cut grain.
         */
        const val DenoiseTemporalFloor = 0.12f

        /**
         * Luma delta (0..1) below which a frame-to-frame change counts as
         * pure sensor noise. High-ISO grain on a budget sensor swings well
         * past a "subtle" threshold per pixel — the first pair (0.015/0.05)
         * sat inside the noise's OWN amplitude, so individual noisy pixels
         * kept tripping the "this is motion" branch on a static face and the
         * average barely accumulated. Widened to actually sit above typical
         * dark-frame grain, so only a real brightness edge counts as motion.
         */
        const val DenoiseMotionLo = 0.05f

        /** Luma delta above which a change is trusted as real motion/an edge — full current-frame weight. */
        const val DenoiseMotionHi = 0.16f

        /** Max strength of the extra spatial chroma cross-average, at full low-light. */
        const val DenoiseChromaMax = 0.75f

        /**
         * Max strength of the edge-aware spatial (within-one-frame) luma
         * average — the "2D" half of 3DNR. A purely time-based filter can
         * only catch noise a pixel shows across several frames; this catches
         * the same frame's grain BETWEEN neighbouring pixels, with zero
         * motion-trail risk since it never reads history.
         */
        const val DenoiseSpatialMax = 0.65f

        /**
         * Edge-preserving falloff for the spatial average: exp(-Δluma² × this).
         * ≈28 keeps ~50% weight for a neighbour within the noise band
         * ([DenoiseMotionHi]) and drops a true brightness edge (Δluma ≈ 0.3)
         * to ~9% weight, so real detail is not smeared away.
         */
        const val DenoiseSpatialEdge = 28f
        val FLIP_V: FloatArray = FloatArray(16).also {
            Matrix.setIdentityM(it, 0)
            Matrix.translateM(it, 0, 0f, 1f, 0f)
            Matrix.scaleM(it, 0, 1f, -1f, 1f)
        }
    }
}

/** Texture-matrix arithmetic shared by every host of the pipeline. */
internal object LensMath {
    /**
     * Compose the SurfaceTexture transform with crop / rotate / mirror so quad
     * texcoords land on upright content covering an output of [outAspect].
     *
     * @param st 4×4 transform from `SurfaceTexture.getTransformMatrix`, or identity.
     * @param uprightW/H content size after that transform (sensor buffer swapped by sensor orientation).
     * @param rotationDeg extra rotation (display rotation) applied to texcoords, counter-clockwise.
     * @param mirror flip horizontally (selfie preview).
     */
    fun sourceMatrix(
        st: FloatArray,
        uprightW: Int,
        uprightH: Int,
        outAspect: Float,
        rotationDeg: Int,
        mirror: Boolean,
    ): FloatArray {
        val swap = rotationDeg % 180 != 0
        val cw = (if (swap) uprightH else uprightW).toFloat().coerceAtLeast(1f)
        val ch = (if (swap) uprightW else uprightH).toFloat().coerceAtLeast(1f)
        val contentAspect = cw / ch
        var sx = 1f
        var sy = 1f
        if (contentAspect > outAspect) sx = outAspect / contentAspect else sy = contentAspect / outAspect
        val adj = FloatArray(16)
        Matrix.setIdentityM(adj, 0)
        Matrix.translateM(adj, 0, 0.5f, 0.5f, 0f)
        // android.opengl.Matrix post-multiplies, so on a texcoord this scale
        // runs *after* the rotation below — in the texture's own axes, not the
        // upright output's. A 90°/270° turn swaps which texture axis is the
        // upright width, so the crop must be swapped with it. Without this a
        // 4:3 sensor buffer (what Camera2 hands Mid/Low phones for a 960x540
        // or 640x360 request) is trimmed on its height instead of its sides
        // and lands in the 9:16 canvas 1.78x taller than wide: the "host's
        // face is stretched" report. 16:9 buffers have sx = sy = 1 either way.
        if (swap) Matrix.scaleM(adj, 0, sy, sx, 1f) else Matrix.scaleM(adj, 0, sx, sy, 1f)
        if (rotationDeg != 0) Matrix.rotateM(adj, 0, rotationDeg.toFloat(), 0f, 0f, 1f)
        if (mirror) Matrix.scaleM(adj, 0, -1f, 1f, 1f)
        Matrix.translateM(adj, 0, -0.5f, -0.5f, 0f)
        val out = FloatArray(16)
        Matrix.multiplyMM(out, 0, st, 0, adj, 0)
        return out
    }

    /** Cover-crop a [srcAspect] texture onto a [dstAspect] viewport (identity when equal). */
    fun coverMatrix(srcAspect: Float, dstAspect: Float): FloatArray {
        val m = FloatArray(16)
        Matrix.setIdentityM(m, 0)
        if (kotlin.math.abs(srcAspect - dstAspect) < 1e-3f) return m
        var sx = 1f
        var sy = 1f
        if (srcAspect > dstAspect) sx = dstAspect / srcAspect else sy = srcAspect / dstAspect
        Matrix.translateM(m, 0, 0.5f, 0.5f, 0f)
        Matrix.scaleM(m, 0, sx, sy, 1f)
        Matrix.translateM(m, 0, -0.5f, -0.5f, 0f)
        return m
    }
}
