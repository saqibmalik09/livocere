package app.xani.core.lens.te

import android.content.Context
import android.content.SharedPreferences
import android.os.Build
import android.util.Log
import app.xani.BuildConfig
import app.xani.core.lens.snap.SnapBeauty
import app.xani.core.net.MediaConfig
import com.tencent.effect.beautykit.TEBeautyKit
import com.tencent.xmagic.XmagicApi
import com.tencent.xmagic.telicense.TELicenseCheck
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import java.io.File
import java.util.concurrent.CopyOnWriteArrayList

/** Where Tencent Effect beauty stands in this process; logged on every change. */
enum class TeState {
    /** Not in use: no licence, Snap owns beauty, or a verdict below. */
    OFF,

    /** The licence call is in flight; no frame has been processed yet. */
    LICENSING,

    /** Licensed; the stage builds on the next camera frame. */
    LICENSED,

    /** The engine processed a frame — Tencent beauty is what the user sees. */
    ACTIVE,

    /** Licence refused (expired, wrong package, bad key). Persisted per licence. */
    UNLICENSED,

    /** Engine or device refused it (ABI, GL, init). Persisted for this app version. */
    UNSUPPORTED,

    /** Processing failed at runtime; in-house beauty took over for this process. */
    FAILED,
}

/**
 * Tencent Effect beauty — the **stopgap** provider while Snap Camera Kit's app
 * review is pending ([SnapBeauty.HiddenPendingReview]).
 *
 * Deliberately third in line, never first:
 *  1. Snap Camera Kit, when it is configured and usable.
 *  2. Tencent Effect, when licensed and Snap is not in play.
 *  3. The in-house Camera2 + LensEngine shaders, which stay exactly as they
 *     are and remain the fallback for everything else.
 *
 * Unlike Snap (which owns its own GL context and therefore slots in at a
 * Surface boundary), Tencent's engine takes a 2D texture and returns a 2D
 * texture on *our* context, so it drops into the existing lens pipeline as one
 * more stage — no second camera, no second face tracker, no extra Surface.
 * See [TeBeautyStage].
 *
 * Beauty only. The engine's Looks, background, segmentation, makeup, gesture
 * and AR features are never touched, matching the in-app tray, which hides
 * those categories.
 *
 * Removing this provider is deleting this package, the Gradle dependency and
 * the two call sites in `LensEngine.drawFrame` / `LensRtcProcessor.process`.
 */
object TeBeauty {
    /**
     * Kill switch for the whole stopgap. Flip to false (or clear the licence on
     * the dashboard) to put every camera back on the in-house beauty without
     * an app release — the intended exit once Snap approves the review.
     */
    const val Enabled = true

    /**
     * Licence URL and key, dashboard first and the build's value as a fallback.
     * Read fresh each time rather than cached in a field: the dashboard can
     * change them mid-session, and the next camera open should pick that up.
     */
    private val licenseUrl: String get() = MediaConfig.beautyLicenseUrl
    private val licenseKey: String get() = MediaConfig.beautyLicenseKey

    /** Engine ships arm64-v8a and armeabi-v7a only; elsewhere the native load would fail. */
    private val abiSupported: Boolean
        get() = Build.SUPPORTED_ABIS.any { it == "arm64-v8a" || it == "armeabi-v7a" }

    /** A licence is on hand. Says nothing about whether it is valid — see [licensed]. */
    val configured: Boolean
        get() = Enabled && licenseUrl.isNotEmpty() && licenseKey.isNotEmpty()

    private val _state = MutableStateFlow(TeState.OFF)

    /** Current verdict; the tray collects it to decide which controls to show. */
    val state: StateFlow<TeState> = _state

    /** Device or engine cannot run this at all. Persisted for this app version. */
    @Volatile private var unsupported = false

    /**
     * Licence refused, for this process only — deliberately **not** persisted.
     *
     * A trial that is extended in the vendor's console keeps the same URL and
     * key and only moves its expiry date, so a persisted "refused" would keep
     * beauty off forever after a renewal that the dashboard cannot express.
     * Re-checking costs one request per app launch, which is nothing, and means
     * a renewal is picked up by itself on the next launch.
     */
    @Volatile private var unlicensed = false

    // Per process.
    @Volatile private var failed = false
    @Volatile private var licensed = false

    /**
     * Dev switch: pretend the engine is unavailable so the in-house fallback
     * can be exercised on a device where it works. Debug builds only.
     */
    @Volatile var debugForceInHouse = false

    /**
     * Whether a camera opening now should route beauty through this engine.
     *
     * Snap wins outright whenever it is configured: two beauty engines on one
     * frame would double-smooth the face and pay for two trackers, and Snap is
     * the permanent choice. This is only the gap-filler.
     */
    val shouldUse: Boolean
        get() = configured && !SnapBeauty.configured && abiSupported &&
            !unsupported && !unlicensed && !failed &&
            !(BuildConfig.DEBUG && debugForceInHouse)

    /** Why the engine is not in use, for the camera-open log line; empty when it is. */
    val verdict: String
        get() = when {
            !Enabled -> "disabled"
            licenseUrl.isEmpty() || licenseKey.isEmpty() -> "no licence"
            SnapBeauty.configured -> "snap owns beauty"
            !abiSupported -> "abi ${Build.SUPPORTED_ABIS.firstOrNull()}"
            unsupported -> "unsupported"
            unlicensed -> "licence refused"
            failed -> "failed (process)"
            BuildConfig.DEBUG && debugForceInHouse -> "debug forced in-house"
            else -> ""
        }

    @Volatile private var prefs: SharedPreferences? = null

    /**
     * Start everything the engine needs, off the caller's thread, and return at
     * once. Cheap no-op after the first call for a given licence.
     *
     * Called from camera open, which happens on the GL thread — so nothing
     * here may touch disk or the network inline. Reading preferences, unpacking
     * ten megabytes of engine resources and fetching the licence all happen on
     * one background thread; [resourcePath] and [isLicensed] report when each
     * is done, and [TeBeautyStage.build] simply declines until then. The first
     * camera of a fresh install therefore shows the in-house beauty and the
     * next one shows the engine.
     */
    fun ensureInit(context: Context) {
        if (!configured) return
        val app = context.applicationContext
        // Keyed on the licence, so a dashboard edit — a renewal, or a move to a
        // different vendor account — runs init again in the same session instead
        // of waiting for the next launch.
        val licence = "$licenseUrl|$licenseKey"
        synchronized(this) {
            if (licence == startedFor) return
            startedFor = licence
        }
        Thread({ initBlocking(app) }, "te-beauty-init").apply {
            priority = Thread.NORM_PRIORITY - 1
            start()
        }
    }

    /** The licence init last ran for; guards against running it twice. */
    @Volatile private var startedFor: String? = null

    /** True once the licence came back valid; [TeBeautyStage] refuses to build before this. */
    val isLicensed: Boolean get() = licensed

    /**
     * Writable directory holding the engine's shaders and AI models, or null
     * until the unpack has finished (or has failed, permanently).
     */
    @Volatile internal var resourcePath: String? = null
        private set

    /** Background init: preferences, resource unpack, licence. In that order. */
    private fun initBlocking(app: Context) {
        val p = app.getSharedPreferences(PrefsName, Context.MODE_PRIVATE)
        prefs = p
        // [unsupported] is the only written-down verdict, and what it describes
        // — this engine cannot run on this device — belongs to the build, not to
        // the licence. So it is cleared per app version and nothing a dashboard
        // edit does touches it. Note this must not key on the licence: a renewed
        // licence would then wipe every user's saved panel levels below.
        val stamp = BuildConfig.VERSION_CODE
        if (p.getInt(KeyStamp, -1) != stamp) {
            p.edit().putInt(KeyStamp, stamp).remove(KeyUnsupported).remove(KeyLastVerdict).apply()
            unsupported = false
        } else {
            unsupported = p.getBoolean(KeyUnsupported, false)
        }
        unlicensed = false
        failed = false
        licensed = false
        savedParams = p.getString(KeyParams, "").orEmpty()
        if (unsupported) return
        resourcePath = unpackResources(app)
        if (resourcePath == null) return
        checkLicence(app)
    }

    /**
     * Copy the engine's resources out of assets, once per install. It loads
     * them from a writable directory, not from assets, so this cannot be
     * skipped; a stamp file keeps later launches to one [File.exists] check,
     * and an app update re-unpacks because the engine's resources travel with
     * the SDK inside it.
     */
    private fun unpackResources(app: Context): String? {
        val dir = File(app.filesDir, ResDirName)
        val path = dir.absolutePath
        // The build's own version code, not PackageInfo.longVersionCode, which
        // needs API 28 while this app ships to 26.
        val done = File(dir, ".unpacked_${BuildConfig.VERSION_CODE}")
        if (done.exists()) return path
        if (!dir.exists() && !dir.mkdirs()) {
            markUnsupported("cannot create $path")
            return null
        }
        return runCatching {
            for (root in AssetRoots) unpack(app, root, File(dir, root))
            // Registers the AI models the engine then memory-maps. Its own copy
            // is a no-op where the files above already landed; a non-zero code
            // is logged rather than treated as fatal, because XmagicApi's own
            // isInitialized is the authoritative answer on whether it can run.
            val code = XmagicApi.addAiModeFilesFromAssets(app, path)
            if (code != 0) Log.w(TAG, "addAiModeFilesFromAssets code=$code")
            done.createNewFile()
            path
        }.onFailure {
            markUnsupported("resource unpack failed: ${it.javaClass.simpleName}")
        }.getOrNull()
    }

    /** Recursive assets → files copy; [src] is an assets-relative path. */
    private fun unpack(app: Context, src: String, dst: File) {
        val children = app.assets.list(src).orEmpty()
        if (children.isEmpty()) {
            dst.parentFile?.mkdirs()
            app.assets.open(src).use { input ->
                dst.outputStream().use { output -> input.copyTo(output) }
            }
            return
        }
        dst.mkdirs()
        for (child in children) unpack(app, "$src/$child", File(dst, child))
    }

    /** Named for clarity, and so it never reads as Kotlin's stdlib `check`. */
    private fun checkLicence(app: Context) {
        transition(TeState.LICENSING, "setTELicense")
        runCatching {
            TELicenseCheck.getInstance().setTELicense(app, licenseUrl, licenseKey) { code, msg ->
                if (code == TELicenseCheck.ERROR_OK) {
                    licensed = true
                    transition(TeState.LICENSED, "licence ok")
                } else {
                    // Expired, wrong package, bad key, or a licence file that
                    // could not be fetched. Off for this process, retried on
                    // the next launch — see [unlicensed] for why this one is
                    // not written down.
                    licensed = false
                    unlicensed = true
                    rememberVerdict("licence $code: ${msg.orEmpty().take(160)}")
                    transition(TeState.UNLICENSED, "code=$code $msg")
                }
            }
        }.onFailure {
            // The engine's own classes failed to load (stripped ABI, missing
            // native lib): not something another open will fix.
            markUnsupported("setTELicense threw: ${it.javaClass.simpleName}")
        }
    }

    /** Device or engine cannot run this at all; persisted until the next build. */
    internal fun markUnsupported(reason: String) {
        unsupported = true
        prefs?.edit()?.putBoolean(KeyUnsupported, true)?.apply()
        rememberVerdict("unsupported: $reason")
        transition(TeState.UNSUPPORTED, reason)
    }

    /** Runtime failure; in-house beauty takes the rest of this process. */
    internal fun markFailed(reason: String, error: Throwable? = null) {
        if (error != null) Log.w(TAG, "engine error: $reason", error)
        failed = true
        rememberVerdict("failed: $reason")
        transition(TeState.FAILED, reason)
    }

    /** The engine returned a processed texture: this is what the user is seeing. */
    internal fun markActive(where: String) {
        if (_state.value == TeState.ACTIVE) return
        transition(TeState.ACTIVE, where)
    }

    /** A camera opened on the in-house path; [why] names the verdict that led there. */
    internal fun markInHouse(why: String) {
        if (_state.value == TeState.OFF) return
        transition(TeState.OFF, why)
    }

    // Some OEM builds drop app logcat; the last reason stays readable via
    // `run-as <pkg> cat shared_prefs/xani_te_beauty.xml`.
    private fun rememberVerdict(reason: String) {
        prefs?.edit()?.putString(KeyLastVerdict, reason.take(200))?.apply()
    }

    private fun transition(to: TeState, reason: String) {
        val from = _state.value
        _state.value = to
        if (from != to) Log.i(TAG, "state $from -> $to ($reason)")
    }

    // ─────────────── the engine's own panel (see TeBeautyPanel) ───────────────

    /**
     * Beauty on/off for the whole engine. Process scoped and defaulted on, to
     * match the in-house beauty the camera has always opened with.
     *
     * Off skips [TeBeautyStage.process] entirely rather than zeroing parameters
     * or tearing the engine down: the frame comes through untouched, the panel
     * keeps every level the user picked, and turning it back on is one frame
     * away instead of a rebuild.
     */
    @Volatile var enabled: Boolean = true
        private set

    fun setEnabled(on: Boolean) {
        enabled = on
    }

    private val _kit = MutableStateFlow<TEBeautyKit?>(null)

    /**
     * The engine wrapper the vendor's panel drives, or null while no camera is
     * open. Published by [TeBeautyStage] on the GL thread and collected by
     * [TeBeautyPanel] on the main thread.
     *
     * This changes several times a minute, because every camera resize, flip or
     * mode change tears the surface down and builds a new engine. The panel
     * rebinds to whatever is current; the levels themselves survive through
     * [savedParams], which each new engine replays on build.
     */
    val kit: StateFlow<TEBeautyKit?> = _kit

    /**
     * The panel's current parameters, in the vendor's own export format, or
     * empty before anything has been touched.
     *
     * Stored as the vendor's JSON rather than as parsed values on purpose: this
     * app does not have a list of the engine's parameters and must not grow one,
     * so whatever the panel exports is written back verbatim and handed to the
     * next engine verbatim. It also survives the vendor adding or renaming a
     * parameter in a later SDK, which a typed copy would not.
     */
    @Volatile internal var savedParams: String = ""
        private set

    /**
     * The panel changed something. Called on the main thread from the panel's
     * own callback, which fires once per committed change, not per touch event
     * — so this is not on a drag path and needs no debounce.
     */
    internal fun saveParams(json: String?) {
        val value = json.orEmpty()
        if (value == savedParams) return
        savedParams = value
        prefs?.edit()?.putString(KeyParams, value)?.apply()
    }

    private val stages = CopyOnWriteArrayList<TeBeautyStage>()

    internal fun register(stage: TeBeautyStage) {
        stages.add(stage)
        _kit.value = stage.kit
    }

    internal fun unregister(stage: TeBeautyStage) {
        stages.remove(stage)
        // Prefer a surviving engine over null — two cameras overlap briefly
        // during a flip — and fall to null only once none is left. Called from
        // the stage's release *before* the engine is destroyed, so the panel is
        // pointed away from it while it is still valid.
        if (_kit.value === stage.kit) _kit.value = stages.lastOrNull()?.kit
        if (stages.isEmpty() && _state.value == TeState.ACTIVE) transition(TeState.LICENSED, "no stage")
    }

    internal const val TAG = "XaniTeBeauty"
    private const val PrefsName = "xani_te_beauty"
    private const val KeyStamp = "stamp"
    private const val KeyUnsupported = "unsupported"
    private const val KeyLastVerdict = "last_verdict"
    private const val KeyParams = "panel_params"
    private const val ResDirName = "te_beauty_res"

    /** Engine resources inside the SDK's own assets: shaders, AI models, device tables. */
    private val AssetRoots = listOf("LightCore", "benchmark")
}
