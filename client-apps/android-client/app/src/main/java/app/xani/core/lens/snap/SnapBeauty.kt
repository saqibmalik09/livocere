package app.xani.core.lens.snap

import android.content.Context
import android.content.SharedPreferences
import android.graphics.SurfaceTexture
import android.os.Handler
import android.os.Looper
import android.util.Log
import android.view.Surface
import app.xani.BuildConfig
import app.xani.core.isolate.runFeature
import com.snap.camerakit.ImageProcessor
import com.snap.camerakit.LegalProcessor
import com.snap.camerakit.Session
import com.snap.camerakit.UnauthorizedApplicationException
import com.snap.camerakit.common.Consumer
import com.snap.camerakit.inputFrom
import com.snap.camerakit.lenses.LensesComponent
import com.snap.camerakit.lenses.LensesLaunchData
import com.snap.camerakit.newBuilder
import com.snap.camerakit.outputFrom
import com.snap.camerakit.supported
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import java.io.Closeable
import java.util.concurrent.CopyOnWriteArrayList

/**
 * Where the camera's beauty comes from right now. One observable value for
 * the whole process, logged on every transition under `XaniSnap` so a device
 * report reads as a timeline, never as a guess.
 */
enum class SnapState {
    /** In-house Camera2 + LensEngine path is the live one (Snap off, unavailable or fallen back). */
    IN_HOUSE_ACTIVE,

    /** A Camera Kit session is being built / its lens resolved; nothing on screen from it yet. */
    SNAP_INITIALIZING,

    /** Camera Kit rendered its first processed frame to a consumer. */
    SNAP_FIRST_FRAME_RECEIVED,

    /** Camera Kit is the viewfinder / recorder / broadcast source. */
    SNAP_ACTIVE,

    /** Camera Kit refuses this device (SDK gate / GLES). Persisted per app version. */
    SNAP_UNSUPPORTED,

    /** Init or first frame exceeded its budget — temporary verdict, retried later. */
    SNAP_TIMED_OUT,

    /** Session or SDK error. Persisted only when deterministic for this build (bad token, no engine). */
    SNAP_FAILED,

    /** Snap owner is being released so the in-house owner can take the sensor. */
    FALLBACK_SWITCHING,
}

/**
 * Snap Camera Kit beauty — the licensed, Snapchat-grade replacement for the
 * in-house beauty shaders (which stay in the codebase, gated off while a pipe
 * is active; see LensEngine.externalBeauty and LensRtcProcessor.snapSource).
 *
 * Camera Kit runs on its own GL context (shared contexts are unsupported by
 * the SDK), so it slots in at a Surface boundary: the camera renders into the
 * pipe's [SnapBeautyPipe.cameraSurface], Camera Kit applies the beauty lens,
 * and the processed frames land on the consumers' Surfaces — the viewfinder
 * TextureView and the MediaRecorder (Create/post), or LiveKit's
 * SurfaceTextureHelper (live). One render per frame, no second face tracker.
 *
 * Free at any scale: Camera Kit has no SDK cost and no MAU fees. The staging
 * token draws a small watermark; the production token (granted after Snap's
 * app review) removes it.
 *
 * Verdicts are classified, not lumped: [SnapState.SNAP_UNSUPPORTED] and a
 * deterministic [SnapState.SNAP_FAILED] persist for this app version; a
 * timeout or a runtime error is per-process, with a launch back-off after
 * three in a row so a chronically slow device does not pay the budget on
 * every camera open — and a one-off GPU stall never disables Snap for good.
 */
object SnapBeauty {
    /**
     * Whether Camera Kit's processed output is selfie-oriented (mirrored) for
     * the front camera when the input carries no mirror option. The SDK
     * exposes [ImageProcessor.Input.Option.MirrorFramesHorizontally] precisely
     * because it does not mirror by itself, so the default is "true view";
     * if a device test shows otherwise, flip this constant — it is the only
     * place the assumption lives (see [SnapBeautyPipe.mirrorFor]).
     */
    const val OutputSelfieOriented = false

    /** Horizontal/vertical field of view hint for the tracker; typical phone cam. */
    internal const val Fov = 59f

    internal val apiToken: String get() = BuildConfig.SNAP_API_TOKEN.trim()
    internal val groupId: String get() = BuildConfig.SNAP_LENS_GROUP_ID.trim()

    /** SNAP_LENS_GROUP_ID may list several groups, comma-separated; the carousel follows this order. */
    internal val groupIds: List<String>
        get() = groupId.split(',').map { it.trim() }.filter { it.isNotEmpty() }.distinct()
    internal val lensId: String get() = BuildConfig.SNAP_LENS_ID.trim()

    /**
     * Hold-back while Snap's app review is pending: true = Camera Kit stays
     * hidden everywhere (cameras open the in-house Camera2 + LensEngine path,
     * the tray shows the full in-house beauty — channels, Looks, Background,
     * Masks — and no Snap carousel/attribution/terms ever render), exactly as
     * for a brand without credentials. The credentials in gradle.properties
     * stay untouched. Flip to false once Snap approves the app.
     */
    const val HiddenPendingReview = true

    /** Brand carries Camera Kit credentials; empty = brand not onboarded, in-house path. */
    val configured: Boolean
        get() = !HiddenPendingReview && apiToken.isNotEmpty() && groupIds.isNotEmpty()

    private val _state = MutableStateFlow(SnapState.IN_HOUSE_ACTIVE)

    /** Current verdict; the tray collects it to decide which controls to show. */
    val state: StateFlow<SnapState> = _state

    /** True while Camera Kit owns (or is taking) the camera — the tray shows Snap controls. */
    val controlsCamera: Boolean
        get() = when (_state.value) {
            SnapState.SNAP_INITIALIZING, SnapState.SNAP_FIRST_FRAME_RECEIVED, SnapState.SNAP_ACTIVE -> true
            else -> false
        }

    // Persisted for this app version.
    @Volatile private var unsupported = false
    @Volatile private var failedHard = false

    // Per process.
    @Volatile private var failedSoft = false
    @Volatile private var timedOut = false

    /** Launch back-off in effect (three consecutive soft failures earlier). */
    @Volatile private var backingOff = false

    /**
     * Dev switch: pretend Snap is unavailable so the in-house fallback can be
     * exercised on a device where Snap works. Honoured in debug builds only.
     */
    @Volatile var debugForceInHouse = false

    val shouldUse: Boolean
        get() = configured && !unsupported && !failedHard && !failedSoft && !timedOut && !backingOff &&
            !(BuildConfig.DEBUG && debugForceInHouse)

    /** Why Snap is not in use, for the open log line; empty when it is usable. */
    val verdict: String
        get() = when {
            HiddenPendingReview -> "hidden until Snap review"
            !configured -> "not configured"
            unsupported -> "unsupported"
            failedHard -> "failed (persisted)"
            failedSoft -> "failed (process)"
            timedOut -> "timed out (process)"
            backingOff -> "launch back-off"
            BuildConfig.DEBUG && debugForceInHouse -> "debug forced in-house"
            else -> ""
        }

    @Volatile private var prefs: SharedPreferences? = null

    /** Load the persisted verdicts; cheap no-op after the first call. */
    fun ensureInit(context: Context) {
        if (prefs != null) return
        val p = context.applicationContext
            .getSharedPreferences(PrefsName, Context.MODE_PRIVATE)
        if (p.getInt(KeyVersion, -1) != BuildConfig.VERSION_CODE) {
            // New build, possibly a new Camera Kit: every verdict gets a retry.
            p.edit().clear().putInt(KeyVersion, BuildConfig.VERSION_CODE).apply()
        } else {
            unsupported = p.getBoolean(KeyUnsupported, false)
            failedHard = p.getBoolean(KeyFailed, false)
            val skip = p.getInt(KeySkipLaunches, 0)
            if (skip > 0) {
                backingOff = true
                p.edit().putInt(KeySkipLaunches, skip - 1).apply()
                Log.i(TAG, "launch back-off: skipping Snap this launch ($skip left)")
            }
        }
        // A user preference, not a verdict: survives even the per-version clear
        // above reading its default, so a fresh install/update just starts at
        // the default strength rather than erroring.
        _intensity.value = p.getFloat(KeyIntensity, DefaultIntensity)
        prefs = p
    }

    internal fun markInitializing(where: String) = transition(SnapState.SNAP_INITIALIZING, where)

    /** Camera Kit painted a frame for a consumer: Snap is the camera from here. */
    internal fun markFirstFrame(where: String) {
        if (_state.value == SnapState.SNAP_ACTIVE) return
        transition(SnapState.SNAP_FIRST_FRAME_RECEIVED, where)
        transition(SnapState.SNAP_ACTIVE, where)
        prefs?.edit()?.putInt(KeySoftFailures, 0)?.apply()
    }

    internal fun markUnsupported(reason: String) {
        unsupported = true
        prefs?.edit()?.putBoolean(KeyUnsupported, true)?.apply()
        transition(SnapState.SNAP_UNSUPPORTED, reason)
    }

    /**
     * [hard] = deterministic for this build (unauthorized token, engine did
     * not load): persisted until the next version. Anything else is a
     * per-process verdict counted toward the launch back-off.
     */
    internal fun markFailed(reason: String, hard: Boolean, error: Throwable? = null) {
        if (error != null) Log.w(TAG, "camera kit error: $reason", error)
        if (hard) {
            failedHard = true
            prefs?.edit()?.putBoolean(KeyFailed, true)?.apply()
        } else {
            failedSoft = true
            countSoftFailure()
        }
        transition(SnapState.SNAP_FAILED, if (hard) "$reason [persisted]" else reason)
        rememberVerdict("failed: $reason")
    }

    /** Budget exceeded (init, first frame, lens). Never persisted as such. */
    internal fun markTimedOut(reason: String) {
        timedOut = true
        countSoftFailure()
        transition(SnapState.SNAP_TIMED_OUT, reason)
        rememberVerdict("timed out: $reason")
    }

    // Some OEM builds (ColorOS) drop app logcat; the last reason Snap gave up
    // stays readable via `run-as <pkg> cat shared_prefs/xani_snap_beauty_v2.xml`.
    private fun rememberVerdict(reason: String) {
        prefs?.edit()?.putString(KeyLastVerdict, reason.take(200))?.apply()
    }

    internal fun markSwitching(reason: String) = transition(SnapState.FALLBACK_SWITCHING, reason)

    /** An in-house camera path just opened; [why] names the verdict that led here. */
    internal fun markInHouse(why: String) = transition(SnapState.IN_HOUSE_ACTIVE, why)

    private fun countSoftFailure() {
        val p = prefs ?: return
        val n = p.getInt(KeySoftFailures, 0) + 1
        if (n >= SoftFailuresBeforeBackoff) {
            p.edit().putInt(KeySoftFailures, 0).putInt(KeySkipLaunches, BackoffLaunches).apply()
            Log.w(TAG, "$n consecutive soft failures: Snap skipped for the next $BackoffLaunches launches")
        } else {
            p.edit().putInt(KeySoftFailures, n).apply()
        }
    }

    private fun transition(to: SnapState, reason: String) {
        val from = _state.value
        _state.value = to
        if (from != to) Log.i(TAG, "state $from -> $to ($reason)")
    }

    /**
     * Host's beauty switch: Auto chip = on (lens applied), Off chip = off
     * (lens cleared, raw frames pass through Camera Kit untouched). Process
     * scoped, defaults on — live beauty has always defaulted to Auto.
     */
    @Volatile var enabled: Boolean = true
        private set

    private val pipes = CopyOnWriteArrayList<SnapBeautyPipe>()

    private val _intensity = MutableStateFlow(DefaultIntensity)

    /**
     * Beauty strength (0..1) the tray slider drives; the lens reads it as
     * launch data (`beauty`) and scales its own retouch channels — see
     * `docs/SNAP_BEAUTY_LENS.md`. A user preference, persisted across launches.
     */
    val intensity: StateFlow<Float> = _intensity

    private val intensityHandler = Handler(Looper.getMainLooper())
    private val applyIntensity = Runnable {
        prefs?.edit()?.putFloat(KeyIntensity, _intensity.value)?.apply()
        for (p in pipes) p.reapplyIntensity()
    }

    /**
     * Slider calls this on every drag position: the displayed value (bound to
     * [intensity]) updates immediately, but the actual re-apply to the lens —
     * an async Camera Kit call, not a cheap per-frame write — is debounced so
     * dragging across the track does not re-run the lens's script 60 times.
     */
    fun setIntensity(v: Float) {
        _intensity.value = v.coerceIn(0f, 1f)
        intensityHandler.removeCallbacks(applyIntensity)
        intensityHandler.postDelayed(applyIntensity, IntensityDebounceMs)
    }

    internal fun launchData(): LensesComponent.Lens.LaunchData =
        LensesLaunchData.newBuilder().putNumber(LaunchKeyBeauty, _intensity.value).build()

    // --- Terms of Service (required before a Lens can run in some regions) ---

    /** Snap's own text (HTML) and id for the agreement currently awaiting an answer. */
    data class LegalPrompt(val id: String, val html: String)

    private val _legalPrompt = MutableStateFlow<LegalPrompt?>(null)

    /** Null when nothing is pending; a Compose dialog collects this and shows it. */
    val legalPrompt: StateFlow<LegalPrompt?> = _legalPrompt

    @Volatile private var legalAnswer: ((Boolean) -> Unit)? = null

    /** Called by [SnapLegal] when Camera Kit needs the user's decision before a Lens can run. */
    internal fun requestLegalAnswer(id: String, html: String, onAnswer: (Boolean) -> Unit) {
        legalAnswer = onAnswer
        _legalPrompt.value = LegalPrompt(id, html)
    }

    /** The dialog calls this once the host accepts or declines. */
    fun answerLegalPrompt(accepted: Boolean) {
        val cb = legalAnswer ?: return
        legalAnswer = null
        _legalPrompt.value = null
        Log.i(TAG, "legal prompt ${if (accepted) "accepted" else "declined"}")
        cb(accepted)
    }

    // --- Lens carousel (Snapchat-style picker over the brand's lens group) ---

    /** One lens of the group as the tray draws it; [iconUrl] is Snap's own icon (may be empty). */
    data class SnapLens(val id: String, val name: String, val iconUrl: String)

    private val _lenses = MutableStateFlow<List<SnapLens>>(emptyList())

    /** Every lens Camera Kit serves for [groupIds], groups in configured order; empty until the first result. */
    val lenses: StateFlow<List<SnapLens>> = _lenses

    // A configured SNAP_LENS_ID (a brand's own beauty lens) is the starting
    // pick; otherwise the camera starts with no lens, as Snapchat does.
    private val _selectedLensId = MutableStateFlow(BuildConfig.SNAP_LENS_ID.trim().ifEmpty { null })

    /** The carousel's pick, shared by every camera surface; null = no lens. */
    val selectedLensId: StateFlow<String?> = _selectedLensId

    /** Tray tap: the pick goes on every open camera now and on each camera opened later. */
    fun selectLens(id: String?) {
        _selectedLensId.value = id
        for (p in pipes) p.applySelection()
    }

    internal fun publishLenses(found: List<LensesComponent.Lens>) {
        _lenses.value = found.map { SnapLens(it.id, it.name.orEmpty(), iconOf(it)) }
    }

    private fun iconOf(lens: LensesComponent.Lens): String =
        lens.icons.orEmpty().firstNotNullOfOrNull {
            when (it) {
                is LensesComponent.Lens.Media.Image.Png -> it.uri
                is LensesComponent.Lens.Media.Image.Webp -> it.uri
            }
        } ?: lens.iconUri.orEmpty()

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

    private const val TAG = "XaniSnap"
    private const val PrefsName = "xani_snap_beauty_v2"
    private const val KeyVersion = "version"
    private const val KeyUnsupported = "unsupported"
    private const val KeyFailed = "failed"
    private const val KeySoftFailures = "soft_failures"
    private const val KeySkipLaunches = "skip_launches"
    private const val KeyIntensity = "intensity"
    private const val KeyLastVerdict = "last_verdict"
    private const val SoftFailuresBeforeBackoff = 3
    private const val BackoffLaunches = 3
    private const val DefaultIntensity = 0.7f
    private const val IntensityDebounceMs = 150L
    private const val LaunchKeyBeauty = "beauty"
}

/**
 * Our presentation of Snap's Terms of Service prompt. Every Camera Kit
 * session here is built from an Application context (headless, shared across
 * Create/live/live-setup), so the SDK's own Activity-based prompt cannot be
 * relied on to launch cleanly from it; providing this [LegalProcessor.Input]
 * replaces it with a Compose dialog ([app.xani.core.lens.snap.SnapTermsDialog])
 * that works from any screen. Camera Kit calls [subscribeTo] whenever a Lens
 * needs the user's decision; the agreement text and language are Snap's —
 * only where/when it is shown is ours to control.
 */
internal class SnapLegal : LegalProcessor.Input {
    override fun subscribeTo(
        prompt: LegalProcessor.Input.Prompt,
        requestUpdate: LegalProcessor.Input.RequestUpdate,
        onResult: Consumer<LegalProcessor.Input.Result>,
    ): Closeable {
        SnapBeauty.requestLegalAnswer(prompt.id, prompt.message) { accepted ->
            onResult.accept(
                if (accepted) LegalProcessor.Input.Result.Accepted else LegalProcessor.Input.Result.Dismissed,
            )
        }
        // Nothing to cancel: the dialog always resolves (Accept or the X),
        // and SnapBeauty clears the pending prompt once it does.
        return Closeable {}
    }
}

/**
 * One camera's Camera Kit leg: session + camera-facing input + consumer
 * outputs + the beauty lens. Built in two phases because the consumer
 * Surfaces usually do not exist until the consumer is told its buffer size:
 * [open] gives the camera its Surface, [connectOutput] attaches the
 * viewfinder / helper, [connectRecording] the encoder while a clip is taken.
 */
internal class SnapBeautyPipe private constructor(
    private val session: Session,
    private val inputTexture: SurfaceTexture,
    /** Hand this to Camera2 as the (only) preview target. */
    val cameraSurface: Surface,
    private var inputConnection: Closeable,
    private var inW: Int,
    private var inH: Int,
    private var inRot: Int,
    private var inFront: Boolean,
    private var inMirror: Boolean,
) : Closeable {
    private var outputConnection: Closeable? = null
    private var recordConnection: Closeable? = null
    private var lensSubscription: Closeable? = null
    private var eventSubscription: Closeable? = null
    private var legalConnection: Closeable? = null
    private val main = Handler(Looper.getMainLooper())

    @Volatile private var lensesById: Map<String, LensesComponent.Lens> = emptyMap()
    @Volatile private var wantLens = SnapBeauty.enabled

    /** Lens on the processor now; null = raw camera passing through Camera Kit. */
    @Volatile private var appliedId: String? = null
    @Volatile private var closed = false
    @Volatile private var fallbackFired = false

    /** The lens group resolved (cache or network); false means passthrough frames so far. */
    val lensResolved: Boolean get() = lensesById.isNotEmpty()

    /**
     * Owner's hook for a verdict reached inside the pipe (session error, lens
     * never resolved): release this pipe and open the in-house path. Called
     * at most once, on the main thread; null after [close].
     */
    @Volatile var onFallback: (() -> Unit)? = null

    private val lensDeadline = Runnable {
        if (closed || lensesById.isNotEmpty()) return@Runnable
        SnapBeauty.markTimedOut("lens group unresolved after ${LensWaitMs}ms (offline first run?)")
        fireFallback()
    }

    init {
        SnapBeauty.register(this)
        // Continuous observation: the first result needs a network round trip
        // on a fresh install; later opens serve from Camera Kit's cache. The
        // lens group is data on Snap's side — adding or removing a lens in
        // My Lenses reaches every install's carousel with no app release.
        // The whole group, not one lens: the tray lists every lens in it.
        lensSubscription = runFeature(null) {
            val groups = SnapBeauty.groupIds
            val criteria = LensesComponent.Repository.QueryCriteria.Available(groups.toSet())
            // 1.50 has no whenHasFirst helper — read Result.Some directly.
            session.lenses.repository.observe(criteria) { result ->
                // The same lens can sit in two groups; the carousel keys rows by lens id.
                val found = (result as? LensesComponent.Repository.Result.Some)?.lenses.orEmpty()
                    .distinctBy { it.id }
                    .sortedBy { groups.indexOf(it.groupId).let { i -> if (i < 0) Int.MAX_VALUE else i } }
                if (found.isEmpty()) {
                    Log.w(TAG, "lens groups have no lenses yet (groups=$groups)")
                    return@observe
                }
                Log.i(
                    TAG,
                    "lens group resolved: ${found.size} lenses " +
                        found.groupingBy { it.groupId }.eachCount(),
                )
                lensesById = found.associateBy { it.id }
                SnapBeauty.publishLenses(found)
                applySelection()
            }
        }
        // Applied / Idle / FirstFrameProcessed — the proof that frames are
        // actually moving through Camera Kit, visible in logcat as XaniSnap.
        eventSubscription = runFeature(null) {
            session.lenses.processor.observe { event ->
                Log.i(TAG, "processor event: $event")
            }
        }
        // Our own Terms-of-Service presentation (see SnapLegal) instead of
        // the SDK's Activity-based default, which this headless, Application-
        // context session cannot launch reliably.
        legalConnection = runFeature(null) { session.processor.connectInput(SnapLegal()) }
        // Required by Snap: resolve the agreement before the first lens runs,
        // not lazily on whatever frame happens to need it. WHEN_DISMISSED_OR_MISSING
        // re-prompts only if the host never answered (or declined) before —
        // an acceptance from a previous open is never asked again.
        runFeature(Unit) {
            session.processor.waitFor(LegalProcessor.Input.RequestUpdate.WHEN_DISMISSED_OR_MISSING) { result ->
                Log.i(TAG, "legal status: $result")
            }
        }
        // The camera starts with no lens anyway, so a slow lens list is not a
        // reason to leave Camera Kit; the in-house fallback is reserved for a
        // camera that cannot show frames (see FallBackWithoutLenses).
        if (FallBackWithoutLenses) main.postDelayed(lensDeadline, LensWaitMs)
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

    /**
     * Second consumer for the clip encoder. RECORDING purpose: Camera Kit
     * renders the same processed frame to it, so a take never reconfigures
     * the camera (legacy HALs refuse a second stream with -38).
     */
    fun connectRecording(surface: Surface): Boolean {
        if (closed) return false
        disconnectRecording()
        recordConnection = runFeature(null) {
            session.processor.connectOutput(
                outputFrom(surface, ImageProcessor.Output.Purpose.RECORDING, 0),
            )
        }
        return recordConnection != null
    }

    fun disconnectRecording() {
        val c = recordConnection ?: return
        recordConnection = null
        runFeature(Unit) { c.close() }
    }

    /** Camera flip on the same pipe: same input texture, new facing/rotation. */
    fun reconnectInput(width: Int, height: Int, rotationDegrees: Int, facingFront: Boolean, mirror: Boolean) {
        if (closed) return
        inW = width
        inH = height
        inRot = rotationDegrees
        inFront = facingFront
        inMirror = mirror
        runFeature(Unit) { inputConnection.close() }
        inputTexture.setDefaultBufferSize(width, height)
        inputConnection = runFeature(null) {
            connect(session, inputTexture, width, height, rotationDegrees, facingFront, mirror)
        } ?: inputConnection
    }

    /** Mirror toggle: same camera, input re-attached with/without the mirror option. */
    fun setMirror(mirror: Boolean) {
        if (closed || mirror == inMirror) return
        reconnectInput(inW, inH, inRot, inFront, mirror)
    }

    fun setLens(on: Boolean) {
        wantLens = on
        applySelection()
    }

    /**
     * Puts the carousel's pick ([SnapBeauty.selectedLensId]) on this camera,
     * or clears it. Called from the tray (main thread) and from the lens
     * repository callback (Camera Kit's thread), hence synchronized.
     */
    @Synchronized
    fun applySelection() {
        if (closed) return
        val pick = SnapBeauty.selectedLensId.value?.takeIf { wantLens }?.let { lensesById[it] }
        if (pick == null) {
            clearNow()
            return
        }
        if (appliedId == pick.id) return
        appliedId = pick.id
        runFeature(Unit) {
            session.lenses.processor.apply(pick, SnapBeauty.launchData(), false) { ok ->
                Log.i(TAG, "lens apply ${pick.id} ok=$ok")
            }
        }
    }

    /**
     * Beauty slider moved: same lens, new launch data. `reset = false` keeps
     * the lens's own state (face lock, any internal animation) across the
     * re-apply — only the retouch strength the lens reads changes.
     */
    @Synchronized
    fun reapplyIntensity() {
        if (closed) return
        val l = appliedId?.let { lensesById[it] } ?: return
        runFeature(Unit) {
            session.lenses.processor.apply(l, SnapBeauty.launchData(), false) { ok ->
                Log.i(TAG, "lens intensity=${SnapBeauty.intensity.value} ok=$ok")
            }
        }
    }

    private fun clearNow() {
        if (appliedId == null) return
        appliedId = null
        runFeature(Unit) { session.lenses.processor.clear { } }
    }

    private fun fireFallback() {
        if (fallbackFired) return
        fallbackFired = true
        val cb = onFallback ?: return
        if (Looper.myLooper() == Looper.getMainLooper()) cb() else main.post { if (!closed) cb() }
    }

    override fun close() {
        if (closed) return
        closed = true
        onFallback = null
        main.removeCallbacks(lensDeadline)
        SnapBeauty.unregister(this)
        runFeature(Unit) { eventSubscription?.close() }
        runFeature(Unit) { lensSubscription?.close() }
        runFeature(Unit) { legalConnection?.close() }
        runFeature(Unit) { recordConnection?.close() }
        runFeature(Unit) { outputConnection?.close() }
        runFeature(Unit) { inputConnection.close() }
        runFeature(Unit) { session.close() }
        runFeature(Unit) { cameraSurface.release() }
        runFeature(Unit) { inputTexture.release() }
        Log.i(TAG, "pipe closed")
    }

    companion object {
        private const val TAG = "XaniSnap"

        /** Lens resolution budget after which passthrough Snap yields to in-house beauty. */
        const val LensWaitMs = 8000L

        /** Off: a lens list that is slow or empty keeps Camera Kit as the camera (no lens). */
        const val FallBackWithoutLenses = false

        /**
         * Which input mirror option gives the user's choice on screen.
         * [mirrorWanted] = LensState.mirror (selfie view); the rear camera is
         * never mirrored. Single place that reconciles the user's setting
         * with [SnapBeauty.OutputSelfieOriented].
         */
        fun mirrorFor(front: Boolean, mirrorWanted: Boolean): Boolean =
            front && (mirrorWanted != SnapBeauty.OutputSelfieOriented)

        private fun connect(
            session: Session,
            tex: SurfaceTexture,
            width: Int,
            height: Int,
            rotationDegrees: Int,
            facingFront: Boolean,
            mirror: Boolean,
        ): Closeable {
            val input = inputFrom(tex, width, height, rotationDegrees, facingFront, SnapBeauty.Fov, SnapBeauty.Fov)
            return if (mirror) {
                session.processor.connectInput(input, setOf(ImageProcessor.Input.Option.MirrorFramesHorizontally))
            } else {
                session.processor.connectInput(input)
            }
        }

        /**
         * Build the session and the camera-facing input. Null when the brand
         * has no credentials or Camera Kit cannot start on this device — the
         * caller then uses the in-house path, exactly as before this feature.
         * Every null carries a classified verdict in [SnapBeauty.state].
         */
        fun open(
            context: Context,
            width: Int,
            height: Int,
            rotationDegrees: Int,
            facingFront: Boolean,
            mirror: Boolean = false,
            where: String = "camera",
        ): SnapBeautyPipe? {
            val app = context.applicationContext
            SnapBeauty.ensureInit(app)
            if (!SnapBeauty.shouldUse) return null
            // Session is an interface. The Kotlin `Session(ctx) { }` invoke DSL
            // is not on our classpath; camerakit 1.50 exposes top-level
            // newBuilder / supported (JVM facade Sessions) for headless use.
            if (!supported(app)) {
                SnapBeauty.markUnsupported("Sessions.supported() = false")
                return null
            }
            SnapBeauty.markInitializing(where)
            val handle = arrayOfNulls<SnapBeautyPipe>(1)
            val session = runFeature(null) {
                newBuilder(app)
                    .apiToken(SnapBeauty.apiToken)
                    // Without a handler Camera Kit swallows session errors
                    // (bad token, graphics failure) and simply renders nothing
                    // — the black-viewfinder report. Classify and hand the
                    // camera to the in-house path.
                    .handleErrorsWith { e ->
                        val hard = e is UnauthorizedApplicationException
                        SnapBeauty.markFailed(e.javaClass.simpleName, hard, e)
                        handle[0]?.fireFallback()
                    }
                    .build()
            }
            if (session == null) {
                // Deterministic for this build: the native engine or token
                // setup fails identically on every open.
                SnapBeauty.markFailed("session build failed", hard = true)
                return null
            }
            // Unattached SurfaceTexture (API 26+ ctor): Camera Kit attaches it
            // to its own GL context internally — never attach it to ours.
            val tex = runFeature(null) { SurfaceTexture(false) }
            if (tex == null) {
                runFeature(Unit) { session.close() }
                SnapBeauty.markFailed("input SurfaceTexture", hard = false)
                return null
            }
            tex.setDefaultBufferSize(width, height)
            val surface = Surface(tex)
            val input = runFeature(null) { connect(session, tex, width, height, rotationDegrees, facingFront, mirror) }
            if (input == null) {
                runFeature(Unit) { surface.release() }
                runFeature(Unit) { tex.release() }
                runFeature(Unit) { session.close() }
                SnapBeauty.markFailed("connectInput", hard = false)
                return null
            }
            Log.i(TAG, "pipe open ${width}x$height rot=$rotationDegrees front=$facingFront mirror=$mirror ($where)")
            return SnapBeautyPipe(session, tex, surface, input, width, height, rotationDegrees, facingFront, mirror)
                .also { handle[0] = it }
        }
    }
}
