package app.xani.feature.call

import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.Context
import android.content.SharedPreferences
import android.os.Build
import app.xani.core.isolate.runFeature
import app.xani.core.net.AuthState
import app.xani.core.net.Xani
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.tasks.await
import org.json.JSONObject

/**
 * Keeps this install's FCM token registered with the identity service.
 *
 * Token fetch does **not** need [android.permission.POST_NOTIFICATIONS] — that
 * permission only gates showing a tray notification on API 33+. Registration
 * runs on every sign-in and whenever the messaging service rotates the token,
 * so restrict / call / campaign pushes have a live row without waiting for a
 * permission prompt.
 *
 * Without `google-services.json` Firebase never initialises and [sync] is a
 * quiet no-op (same as "push not configured on the server").
 */
object PushRegistrar {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var prefs: SharedPreferences
    private var appCtx: Context? = null
    private var attached = false

    @Volatile private var lastSentToken: String? = null
    @Volatile private var lastSentUser: Long = 0L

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
                        // New account on this phone must re-POST even if the
                        // FCM string is unchanged.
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
     * Fetch the current token (or use [token] if MessagingService just got one)
     * and POST it. Safe to call often — duplicates for the same user are skipped.
     */
    fun sync(token: String? = null) {
        if (!attached) return
        scope.launch { syncOnce(token) }
    }

    private suspend fun syncOnce(token: String?) {
        val signed = Xani.session.state.value as? AuthState.SignedIn ?: return
        if (!firebaseReady()) return
        val t = token?.takeIf { it.isNotBlank() } ?: fetchTokenWithRetry() ?: return
        // One POST per process for a given user+token is enough; a cold start
        // always re-registers so a wiped `device_push_tokens` row recovers.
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
        } else {
            prefs.edit().putBoolean(KEY_SENT, false).apply()
            lastSentToken = null
        }
    }

    private fun firebaseReady(): Boolean = runFeature(false) {
        FirebaseApp.getApps(appCtx ?: return@runFeature false).isNotEmpty()
    }

    private suspend fun fetchTokenWithRetry(): String? {
        repeat(4) { attempt ->
            val t = fetchToken()
            if (!t.isNullOrBlank()) return t
            delay(400L * (attempt + 1))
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

    /** Channel referenced by FCM `android.notification.channel_id` — creating it needs no runtime permission. */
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

    private const val PREFS = "xani.push"
    private const val KEY_TOKEN = "token"
    private const val KEY_SENT = "sent"
    private const val KEY_USER = "user"
}
