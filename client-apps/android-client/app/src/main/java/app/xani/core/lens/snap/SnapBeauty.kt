package app.xani.core.lens.snap

import android.content.Context
import android.content.SharedPreferences
import android.graphics.SurfaceTexture
import android.util.Log
import android.view.Surface
import app.xani.BuildConfig
import app.xani.core.isolate.runFeature
import com.snap.camerakit.ImageProcessor
import com.snap.camerakit.Session
import com.snap.camerakit.inputFrom
import com.snap.camerakit.lenses.LensesComponent
import com.snap.camerakit.newBuilder
import com.snap.camerakit.outputFrom
import com.snap.camerakit.supported
import java.io.Closeable
import java.util.concurrent.CopyOnWriteArrayList

/**
 * Snap Camera Kit beauty — the licensed, Snapchat-grade replacement for the
 * in-house beauty shaders (which stay in the codebase, gated off while a pipe
 * is active; see LensEngine.externalBeauty and LensRtcProcessor.snapSource).
 *
 * Camera Kit runs on its own GL context (shared contexts are unsupported by
 * the SDK), so it slots in at a Surface boundary: the camera renders into the
 * pipe's [SnapBeautyPipe.cameraSurface], Camera Kit applies the beauty lens,
 * and the processed frames land on whatever Surface the consumer provided —
 * the LensEngine input (Create/post) or LiveKit's SurfaceTextureHelper (live).
 * Everything downstream (aspect, mirror, Looks, masks, host-side baking for
 * viewers) is the exact pipeline that already shipped.
 *
 * Free at any scale: Camera Kit has no SDK cost and no MAU fees. The staging
 * token draws a small watermark; the production token (granted after Snap's
 * app review) removes it.
 */
object SnapBeauty {
    /**
     * Whether Camera Kit's processed output is selfie-oriented (mirrored) for
     * the front camera, like a Camera2 front viewfinder. Chosen once here so
     * both camera hosts bake the mirror consistently; if a device test shows
     * the self-view flipped relative to the mirror toggle, flip this constant
     * — it is the only place the assumption lives.
     */
    const val OutputSelfieOriented = true

    /** Horizontal/vertical field of view hint for the tracker; typical phone cam. */
    internal const val Fov = 59f

    internal val apiToken: String get() = BuildConfig.SNAP_API_TOKEN.trim()
    internal val groupId: String get() = BuildConfig.SNAP_LENS_GROUP_ID.trim()
    internal val lensId: String get() = BuildConfig.SNAP_LENS_ID.trim()

    /** Brand carries Camera Kit credentials; empty = brand not onboarded, in-house path. */
    val configured: Boolean get() = apiToken.isNotEmpty() && groupId.isNotEmpty()

    /**
     * Set when Camera Kit cannot deliver on this device: session creation
     * fails, or it accepts frames but renders none (seen on low-end Adreno
     * chips, where its GL work takes seconds per frame and wedges the whole
     * process). From then on every camera open takes the in-house path —
     * beauty degrades, the camera never goes black.
     *
     * Persisted: the no-output failure is a device trait, and merely booting
     * Camera Kit stalls the GPU for everything (camera, UI) for tens of
     * seconds — a bad device must not re-try on every app start. A new app
     * version (potentially a new Camera Kit) clears the flag for one retry.
     */
    @Volatile internal var broken = false
        set(value) {
            field = value
            if (value) prefs?.edit()?.putBoolean(KeyBroken, true)?.apply()
        }

    val shouldUse: Boolean get() = configured && !broken

    @Volatile private var prefs: SharedPreferences? = null

    /** Load the persisted [broken] flag; cheap no-op after the first call. */
    fun ensureInit(context: Context) {
        if (prefs != null) return
        val p = context.applicationContext
            .getSharedPreferences("xani_snap_beauty", Context.MODE_PRIVATE)
        if (p.getInt(KeyVersion, -1) != BuildConfig.VERSION_CODE) {
            p.edit().putInt(KeyVersion, BuildConfig.VERSION_CODE).remove(KeyBroken).apply()
        } else if (p.getBoolean(KeyBroken, false)) {
            broken = true
        }
        prefs = p
    }

    /**
     * Host's beauty switch: Auto chip = on (lens applied), Off chip = off
     * (lens cleared, raw frames pass through Camera Kit untouched). Process
     * scoped, defaults on — live beauty has always defaulted to Auto.
     */
    @Volatile var enabled: Boolean = true
        private set

    private val pipes = CopyOnWriteArrayList<SnapBeautyPipe>()

    /** True while any camera is flowing through Camera Kit — gates the in-house beauty shaders. */
    val active: Boolean get() = pipes.isNotEmpty()

    fun setEnabled(on: Boolean) {
        enabled = on
        for (p in pipes) p.setLens(on)
    }

    internal fun register(pipe: SnapBeautyPipe) {
        pipes.add(pipe)
    }

    internal fun unregister(pipe: SnapBeautyPipe) {
        pipes.remove(pipe)
    }

    private const val KeyBroken = "broken"
    private const val KeyVersion = "version"
}

/**
 * One camera's Camera Kit leg: session + camera-facing input + consumer
 * output + the beauty lens. Built in two phases because the consumer Surface
 * (LensEngine input / SurfaceTextureHelper) usually does not exist until the
 * consumer is told its buffer size: [open] gives the camera its Surface,
 * [connectOutput] attaches the consumer when ready.
 */
internal class SnapBeautyPipe private constructor(
    private val session: Session,
    private val inputTexture: SurfaceTexture,
    /** Hand this to Camera2 as the (only) preview target. */
    val cameraSurface: Surface,
    private var inputConnection: Closeable,
) : Closeable {
    private var outputConnection: Closeable? = null
    private var lensSubscription: Closeable? = null
    private var eventSubscription: Closeable? = null

    @Volatile private var lens: LensesComponent.Lens? = null
    @Volatile private var wantLens = SnapBeauty.enabled
    @Volatile private var applied = false
    @Volatile private var closed = false

    init {
        SnapBeauty.register(this)
        // Continuous observation: the first result needs a network round trip
        // on a fresh install; later opens serve from Camera Kit's cache. The
        // lens group is data on Snap's side — swapping the beauty lens in
        // My Lenses reaches every install with no app release.
        lensSubscription = runFeature(null) {
            val criteria = if (SnapBeauty.lensId.isNotEmpty()) {
                LensesComponent.Repository.QueryCriteria.ById(SnapBeauty.lensId, SnapBeauty.groupId)
            } else {
                LensesComponent.Repository.QueryCriteria.Available(setOf(SnapBeauty.groupId))
            }
            // 1.50 has no whenHasFirst helper — read Result.Some directly.
            session.lenses.repository.observe(criteria) { result ->
                val found = (result as? LensesComponent.Repository.Result.Some)
                    ?.lenses
                    ?.firstOrNull()
                if (found == null) {
                    Log.w(TAG, "lens group has no lenses (group=${SnapBeauty.groupId})")
                    return@observe
                }
                Log.i(TAG, "lens available: ${found.id}")
                lens = found
                if (wantLens) applyNow()
            }
        }
        // Applied / Idle / FirstFrameProcessed — the proof that frames are
        // actually moving through Camera Kit, visible in logcat as XaniSnap.
        eventSubscription = runFeature(null) {
            session.lenses.processor.observe { event ->
                Log.i(TAG, "processor event: $event")
            }
        }
    }

    /** Where the beautified frames go; [rotationDegrees] 0 = render upright for portrait. */
    fun connectOutput(surface: Surface, rotationDegrees: Int = 0) {
        if (closed) return
        outputConnection?.let { runFeature(Unit) { it.close() } }
        outputConnection = runFeature(null) {
            session.processor.connectOutput(
                outputFrom(surface, ImageProcessor.Output.Purpose.PREVIEW, rotationDegrees),
            )
        }
    }

    /** Camera flip on the same pipe: same input texture, new facing/rotation. */
    fun reconnectInput(width: Int, height: Int, rotationDegrees: Int, facingFront: Boolean) {
        if (closed) return
        runFeature(Unit) { inputConnection.close() }
        inputTexture.setDefaultBufferSize(width, height)
        inputConnection = runFeature(null) {
            session.processor.connectInput(
                inputFrom(inputTexture, width, height, rotationDegrees, facingFront, SnapBeauty.Fov, SnapBeauty.Fov),
            )
        } ?: inputConnection
    }

    fun setLens(on: Boolean) {
        wantLens = on
        if (closed) return
        if (on) applyNow() else clearNow()
    }

    private fun applyNow() {
        val l = lens ?: return
        if (applied) return
        applied = true
        runFeature(Unit) {
            session.lenses.processor.apply(l) { ok ->
                Log.i(TAG, "lens apply ${l.id} ok=$ok")
            }
        }
    }

    private fun clearNow() {
        if (!applied) return
        applied = false
        runFeature(Unit) { session.lenses.processor.clear { } }
    }

    override fun close() {
        if (closed) return
        closed = true
        SnapBeauty.unregister(this)
        runFeature(Unit) { eventSubscription?.close() }
        runFeature(Unit) { lensSubscription?.close() }
        runFeature(Unit) { outputConnection?.close() }
        runFeature(Unit) { inputConnection.close() }
        runFeature(Unit) { session.close() }
        runFeature(Unit) { cameraSurface.release() }
        runFeature(Unit) { inputTexture.release() }
        Log.i(TAG, "pipe closed")
    }

    companion object {
        private const val TAG = "XaniSnap"

        /**
         * Build the session and the camera-facing input. Null when the brand
         * has no credentials or Camera Kit cannot start on this device — the
         * caller then uses the in-house path, exactly as before this feature.
         */
        fun open(
            context: Context,
            width: Int,
            height: Int,
            rotationDegrees: Int,
            facingFront: Boolean,
        ): SnapBeautyPipe? {
            val app = context.applicationContext
            SnapBeauty.ensureInit(app)
            if (!SnapBeauty.shouldUse) return null
            // Session is an interface. The Kotlin `Session(ctx) { }` invoke DSL
            // is not on our classpath; camerakit 1.50 exposes top-level
            // newBuilder / supported (JVM facade Sessions) for headless use.
            if (!supported(app)) {
                SnapBeauty.broken = true
                Log.w(TAG, "Camera Kit unsupported on this device, in-house beauty path")
                return null
            }
            val session = runFeature(null) {
                newBuilder(app)
                    .apiToken(SnapBeauty.apiToken)
                    // Without a handler Camera Kit swallows session errors
                    // (bad token, graphics failure) and simply renders nothing
                    // — the black-viewfinder report. Surface the reason and
                    // flip to the in-house path on the next camera open.
                    .handleErrorsWith { e ->
                        Log.w(TAG, "camera kit session error", e)
                        SnapBeauty.broken = true
                    }
                    .build()
            }
            if (session == null) {
                // One strike: a failed init would fail identically on every
                // camera open, and each retry costs the user a slower camera.
                SnapBeauty.broken = true
                Log.w(TAG, "Camera Kit session failed, in-house beauty path")
                return null
            }
            // Unattached SurfaceTexture (API 26+ ctor): Camera Kit attaches it
            // to its own GL context internally — never attach it to ours.
            val tex = runFeature(null) { SurfaceTexture(false) }
            if (tex == null) {
                runFeature(Unit) { session.close() }
                SnapBeauty.broken = true
                return null
            }
            tex.setDefaultBufferSize(width, height)
            val surface = Surface(tex)
            val input = runFeature(null) {
                session.processor.connectInput(
                    inputFrom(tex, width, height, rotationDegrees, facingFront, SnapBeauty.Fov, SnapBeauty.Fov),
                )
            }
            if (input == null) {
                runFeature(Unit) { surface.release() }
                runFeature(Unit) { tex.release() }
                runFeature(Unit) { session.close() }
                SnapBeauty.broken = true
                return null
            }
            Log.i(TAG, "pipe open ${width}x$height rot=$rotationDegrees front=$facingFront")
            return SnapBeautyPipe(session, tex, surface, input)
        }
    }
}
