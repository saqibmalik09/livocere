package app.xani.feature.call

import android.Manifest
import android.app.Activity
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.content.SharedPreferences
import android.content.pm.PackageManager
import android.os.Build
import android.util.Log
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import app.xani.core.isolate.runFeature
import app.xani.core.net.AuthState
import app.xani.core.net.FirebaseWebConfig
import app.xani.core.net.MediaConfig
import app.xani.core.net.Xani
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.tasks.await
import org.json.JSONObject

/**
 * Keeps this install's FCM token registered with the identity service.
 *
 * Token fetch does **not** need [Manifest.permission.POST_NOTIFICATIONS] — that
 * only gates showing a tray alert on API 33+. Registration runs for every
 * signed-in session (including accounts that signed up before push existed), so
 * restrict / call / campaign pushes get a live `device_push_tokens` row.
 *
 * Firebase is started from `/v1/config` → `firebase_web` when the APK has no
 * `google-services.json`. Until that config is saved in Settings → Firebase,
 * [sync] cannot obtain a token.
 */
object PushRegistrar {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val initLock = Mutex()
    private lateinit var prefs: SharedPreferences
    private var appCtx: Context? = null
    private var attached = false

    @Volatile private var lastSentToken: String? = null
    @Volatile private var lastSentUser: Long = 0L
    @Volatile private var noticePermAsked = false

    fun attach(context: Context) {
        if (attached) return
        attached = true
        val app = context.applicationContext
        appCtx = app
        prefs = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        ensureNoticeChannel(app)
        scope.launch {
            Xani.session.state.collect { state ->
                when (state) {
                    is AuthState.SignedIn -> {
                        if (state.user.id != lastSentUser) {
                            lastSentToken = null
                            prefs.edit().putBoolean(KEY_SENT, false).apply()
                        }
                        sync()
                    }
                    is AuthState.SignedOut -> clearLocal()
                    else -> Unit
                }
            }
        }
    }

    /**
     * Fetch / reuse the FCM token and POST it. Safe to call often — same
     * user+token in one process is skipped after a successful send.
     */
    fun sync(token: String? = null) {
        if (!attached) return
        scope.launch { syncOnce(token) }
    }

    /**
     * Soft-ask once for tray permission after a token is on the server. Token
     * registration itself never waits on this.
     */
    fun maybeAskNoticePermission(activity: Activity) {
        if (Build.VERSION.SDK_INT < 33) return
        if (noticePermAsked || prefs.getBoolean(KEY_PERM_ASKED, false)) return
        if (ContextCompat.checkSelfPermission(activity, Manifest.permission.POST_NOTIFICATIONS)
            == PackageManager.PERMISSION_GRANTED
        ) {
            return
        }
        // Only ask after we actually have a registered token (or are about to).
        if (!prefs.getBoolean(KEY_SENT, false) && lastSentToken == null) return
        noticePermAsked = true
        prefs.edit().putBoolean(KEY_PERM_ASKED, true).apply()
        ActivityCompat.requestPermissions(
            activity,
            arrayOf(Manifest.permission.POST_NOTIFICATIONS),
            REQ_NOTICE,
        )
    }

    private suspend fun syncOnce(token: String?) {
        val signed = Xani.session.state.value as? AuthState.SignedIn ?: return
        if (!ensureFirebase()) {
            Log.w(TAG, "firebase not ready — save Settings → Firebase web config, or add google-services.json")
            return
        }
        val t = token?.takeIf { it.isNotBlank() } ?: fetchTokenWithRetry()
        if (t.isNullOrBlank()) {
            Log.w(TAG, "no FCM token after retries")
            return
        }
        if (t == lastSentToken && signed.user.id == lastSentUser) return
        val r = Xani.api.post(
            "/v1/devices/push-token",
            JSONObject().put("token", t).put("platform", "android"),
            authenticated = true,
        )
        if (r.ok) {
            lastSentToken = t
            lastSentUser = signed.user.id
            prefs.edit()
                .putString(KEY_TOKEN, t)
                .putBoolean(KEY_SENT, true)
                .putLong(KEY_USER, signed.user.id)
                .apply()
            Log.i(TAG, "push token registered for user ${signed.user.id}")
        } else {
            prefs.edit().putBoolean(KEY_SENT, false).apply()
            lastSentToken = null
            Log.w(TAG, "push-token POST failed: ${r.statusCode} ${r.code} ${r.message}")
        }
    }

    private suspend fun ensureFirebase(): Boolean = initLock.withLock {
        val ctx = appCtx ?: return false
        if (firebaseReady()) return true
        // Prefer live /v1/config; fall back to the cached MediaConfig row.
        var cfg = MediaConfig.firebaseWeb
        if (cfg == null) {
            MediaConfig.refresh()
            cfg = MediaConfig.firebaseWeb
        }
        if (cfg == null) return false
        return initFromWeb(ctx, cfg)
    }

    private fun initFromWeb(ctx: Context, cfg: FirebaseWebConfig): Boolean = runFeature(false) {
        if (FirebaseApp.getApps(ctx).isNotEmpty()) return@runFeature true
        val appId = cfg.androidAppId.ifBlank { cfg.appId }
        if (cfg.apiKey.isBlank() || appId.isBlank() || cfg.projectId.isBlank()) return@runFeature false
        val sender = cfg.messagingSenderId.ifBlank {
            appId.split(':').getOrNull(1).orEmpty()
        }
        if (sender.isBlank()) return@runFeature false
        val b = FirebaseOptions.Builder()
            .setApiKey(cfg.apiKey)
            .setApplicationId(appId)
            .setProjectId(cfg.projectId)
            .setGcmSenderId(sender)
        if (cfg.storageBucket.isNotBlank()) b.setStorageBucket(cfg.storageBucket)
        FirebaseApp.initializeApp(ctx, b.build())
        true
    }

    private fun firebaseReady(): Boolean = runFeature(false) {
        FirebaseApp.getApps(appCtx ?: return@runFeature false).isNotEmpty()
    }

    private suspend fun fetchTokenWithRetry(): String? {
        repeat(5) { attempt ->
            val t = fetchToken()
            if (!t.isNullOrBlank()) return t
            delay(500L * (attempt + 1))
        }
        return null
    }

    private suspend fun fetchToken(): String? = runFeature(null) {
        FirebaseMessaging.getInstance().token.await()?.takeIf { it.isNotBlank() }
    }

    private fun clearLocal() {
        lastSentToken = null
        lastSentUser = 0L
        prefs.edit()
            .remove(KEY_TOKEN)
            .putBoolean(KEY_SENT, false)
            .remove(KEY_USER)
            .apply()
    }

    /** Channel referenced by FCM `android.notification.channel_id` — no runtime permission. */
    fun ensureNoticeChannel(context: Context) = runFeature(Unit) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return@runFeature
        val nm = context.getSystemService(NotificationManager::class.java) ?: return@runFeature
        if (nm.getNotificationChannel(NOTICE_CHANNEL) != null) return@runFeature
        nm.createNotificationChannel(
            NotificationChannel(NOTICE_CHANNEL, "Notices", NotificationManager.IMPORTANCE_DEFAULT).apply {
                description = "Account and moderation notices"
                setShowBadge(true)
            },
        )
    }

    const val NOTICE_CHANNEL = "xani_notices"

    private const val TAG = "XaniPush"
    private const val PREFS = "xani.push"
    private const val KEY_TOKEN = "token"
    private const val KEY_SENT = "sent"
    private const val KEY_USER = "user"
    private const val KEY_PERM_ASKED = "perm_asked"
    private const val REQ_NOTICE = 4721
}
