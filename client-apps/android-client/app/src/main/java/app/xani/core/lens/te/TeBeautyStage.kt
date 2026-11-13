package app.xani.core.lens.te

import android.content.Context
import android.opengl.GLES30
import android.os.SystemClock
import android.util.Log
import app.xani.core.device.DeviceClass
import com.tencent.effect.beautykit.TEBeautyKit
import com.tencent.xmagic.XmagicApi

/**
 * One camera's Tencent Effect leg: the engine instance plus the per-frame
 * texture call, living on the GL thread that owns the lens context.
 *
 * The engine takes a GL_TEXTURE_2D in and hands a GL_TEXTURE_2D back on the
 * caller's current context, so there is no second context, no second camera
 * and no extra Surface — it is one more stage in the pipeline that is already
 * running. Every entry point is guarded: any failure returns the input texture
 * unchanged, which is the un-beautified frame rather than a black viewfinder,
 * and hands the rest of the process back to the in-house shaders.
 *
 * Threading: [process], [build] and [release] must all be called on the GL
 * thread with the lens context current. The one thing that reaches the engine
 * from elsewhere is the vendor's panel, through [kit] on the main thread.
 */
internal class TeBeautyStage private constructor(
    private val api: XmagicApi,
    /**
     * The vendor's own wrapper around [api], and the object its beauty panel
     * drives. Constructed from an existing engine rather than letting the
     * wrapper build one, which is what keeps the camera, the EGL context and
     * the render thread this app's: that constructor only stores the reference
     * — it starts no thread, registers no sensor and creates no GL object.
     *
     * The panel calls into it from the main thread while [process] runs here on
     * the GL thread, which is the arrangement the vendor's own sample uses.
     */
    val kit: TEBeautyKit,
    private val where: String,
) {
    @Volatile private var released = false

    private var firstFrame = false
    private var errorStreak = 0

    /** When this stage was built, for the start-up grace window in [process]. */
    private val builtAt = SystemClock.elapsedRealtime()

    init {
        TeBeauty.register(this)
    }

    /**
     * Beautify [tex] in place in the pipeline. Returns the processed texture, or
     * [tex] itself when the engine could not run this frame.
     *
     * [w] and [h] must match the texture's dimensions; the engine reads them to
     * size its own targets and silently produces garbage if they disagree.
     */
    fun process(tex: Int, w: Int, h: Int): Int {
        if (released || tex == 0 || w <= 0 || h <= 0) return tex
        // Beauty off: hand the frame straight back. Nothing is torn down and the
        // panel keeps its levels, so the Off chip costs one branch and coming
        // back on costs nothing.
        if (!TeBeauty.enabled) return tex
        val out = try {
            api.process(tex, w, h)
        } catch (t: Throwable) {
            // UnsatisfiedLinkError on a stripped ABI, or an engine assertion.
            TeBeauty.markFailed("process threw", t)
            restoreGl()
            return tex
        }
        restoreGl()
        if (out <= 0) {
            // The engine reports per-frame trouble through getLatestProcessError
            // rather than an exception. It also returns nothing at all for about
            // a second after it is built while it loads its models, so a plain
            // count of consecutive bad frames measures frame rate, not health:
            // a one-second warm-up is 30 frames at 30fps and 60 at 60fps, and
            // any count low enough to catch a real failure would condemn a
            // perfectly good engine on a fast preview. Hence the grace window —
            // inside it a run of empty frames is start-up, outside it the engine
            // is not going to recover and the camera goes back to the in-house
            // shaders rather than freeze on the last good frame.
            errorStreak++
            val warming = SystemClock.elapsedRealtime() - builtAt < WarmupGraceMs
            if (!warming && errorStreak >= MaxErrorStreak) {
                TeBeauty.markFailed("process returned $out x$errorStreak (err=${api.latestProcessError})")
            }
            return tex
        }
        errorStreak = 0
        if (!firstFrame) {
            firstFrame = true
            Log.i(TeBeauty.TAG, "first processed frame ${w}x$h ($where)")
            TeBeauty.markActive(where)
        }
        return out
    }

    /**
     * Put back the context state the lens pipeline assumes on entry.
     *
     * The engine renders through its own framebuffers and leaves its last one
     * bound. Our caller then draws to a window surface, and a draw with a
     * foreign framebuffer still bound goes into that framebuffer instead of the
     * screen — a black viewfinder with nothing in logcat to explain it. Binding
     * 0 costs one call per frame and removes the entire class of problem;
     * blend and the active unit are reset for the same reason.
     */
    private fun restoreGl() {
        GLES30.glBindFramebuffer(GLES30.GL_FRAMEBUFFER, 0)
        GLES30.glDisable(GLES30.GL_BLEND)
        GLES30.glActiveTexture(GLES30.GL_TEXTURE0)
    }

    fun release() {
        if (released) return
        released = true
        TeBeauty.unregister(this)
        // The engine is destroyed through XmagicApi, not through the wrapper.
        // TEBeautyKit.onDestroy would reach the same engine, but it is called
        // from wherever the panel happens to live, and this teardown has to stay
        // on the GL thread that owns the context the engine built its objects on.
        // The wrapper itself owns nothing to free in the constructor this stage
        // uses, so dropping the reference is the whole of its cleanup.
        runCatching { api.onDestroy() }
            .onFailure { Log.w(TeBeauty.TAG, "onDestroy failed", it) }
        Log.i(TeBeauty.TAG, "stage released ($where)")
    }

    companion object {
        /**
         * Consecutive failed frames, once past [WarmupGraceMs], before the camera
         * gives up on the engine.
         */
        private const val MaxErrorStreak = 30

        /**
         * How long after a build empty frames mean "still loading models" rather
         * than "broken". Measured at ~1.1s on a mid-range phone; four seconds
         * leaves room for a cold cache on a slower one without leaving a genuinely
         * dead engine in the path for long.
         */
        private const val WarmupGraceMs = 4_000L

        /**
         * Build the engine for a camera. Must run on the GL thread with the lens
         * context current — the engine creates its GL objects on the current
         * context in its constructor.
         *
         * Returns null whenever the engine must not be used: no licence, licence
         * still in flight, Snap in play, unsupported device, or an init failure.
         * The caller then renders the in-house beauty exactly as before, so a
         * null here is a normal outcome and never an error for the user.
         */
        fun build(context: Context, where: String): TeBeautyStage? {
            val app = context.applicationContext
            TeBeauty.ensureInit(app)
            if (!TeBeauty.shouldUse) {
                TeBeauty.markInHouse(TeBeauty.verdict.ifEmpty { "not in use" })
                return null
            }
            // Licensing (network on a fresh install) and unpacking the engine's
            // ~10 MB of resources both run off this thread. Rather than block a
            // camera open — let alone a frame — on either, this open renders
            // in-house and the next one picks the engine up.
            val res = TeBeauty.resourcePath
            if (!TeBeauty.isLicensed || res == null) return null
            val api = try {
                XmagicApi(app, res) { key, code ->
                    // Per-property complaints (a channel this licence tier does
                    // not cover) are not fatal: the engine keeps running with
                    // the channels it does have.
                    Log.w(TeBeauty.TAG, "property refused: $key code=$code")
                }
            } catch (t: Throwable) {
                TeBeauty.markUnsupported("XmagicApi ctor threw: ${t.javaClass.simpleName}")
                return null
            }
            if (!api.isInitialized) {
                Log.w(TeBeauty.TAG, "engine init failed code=${api.initErrorCode}")
                runCatching { api.onDestroy() }
                TeBeauty.markUnsupported("init code=${api.initErrorCode}")
                return null
            }
            if (!api.isSupportBeauty) {
                runCatching { api.onDestroy() }
                TeBeauty.markUnsupported("licence does not cover beauty")
                return null
            }
            // Cheap phones cannot carry the engine's full pipeline at frame
            // rate; the engine's own downgrade path costs less than letting it
            // drop frames, and the device class is already decided elsewhere.
            if (DeviceClass.read(app) == DeviceClass.Low) {
                runCatching { api.setDowngradePerformance() }
            }
            val kit = TEBeautyKit(api)
            // Replay whatever the panel last exported straight into this engine.
            //
            // A camera surface is torn down and rebuilt on every resize, flip and
            // mode change, and each rebuild is a brand-new engine with no effect
            // applied — so without this the face snaps back to bare every couple
            // of seconds. The vendor's own export string is handed back verbatim:
            // it parses it, and this app never has to know what is in it.
            //
            // The panel does its own restore too, but only into the first engine
            // it is handed — it drops that list once applied. This is what covers
            // every engine after it.
            runCatching { kit.setLastParamList(TeBeauty.savedParams) }
                .onFailure { Log.w(TeBeauty.TAG, "restoring panel params failed", it) }
            Log.i(TeBeauty.TAG, "engine built v${XmagicApi.VERSION} ($where)")
            return TeBeautyStage(api, kit, where)
        }
    }
}
