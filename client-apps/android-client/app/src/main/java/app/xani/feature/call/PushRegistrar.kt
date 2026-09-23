package app.xani.feature.call

import android.content.Context
import android.content.SharedPreferences
import app.xani.core.isolate.runFeature
import app.xani.core.net.AuthState
import app.xani.core.net.Xani
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.tasks.await
import org.json.JSONObject

/**
 * Keeps this install's FCM token registered with the identity service so a
 * closed app can still ring. Firebase is optional at build time: without
 * `google-services.json` the SDK never initialises and [sync] is a no-op,
 * which is the same failure mode as "push not configured on the server".
 */
object PushRegistrar {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var prefs: SharedPreferences
    private var attached = false

    fun attach(context: Context) {
        if (attached) return
        attached = true
        prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        scope.launch {
            Xani.session.state.collect { state ->
                when (state) {
                    is AuthState.SignedIn -> sync()
                    is AuthState.SignedOut -> clearLocal()
                    else -> Unit
                }
            }
        }
    }

    /** Fetch the current token (or use [token] if the MessagingService just got one) and POST it. */
    fun sync(token: String? = null) {
        if (!attached) return
        scope.launch {
            if (Xani.session.state.value !is AuthState.SignedIn) return@launch
            val t = token?.takeIf { it.isNotBlank() } ?: fetchToken() ?: return@launch
            if (t == prefs.getString(KEY_TOKEN, null) && prefs.getBoolean(KEY_SENT, false)) return@launch
            val r = Xani.api.post(
                "/v1/devices/push-token",
                JSONObject().put("token", t).put("platform", "android"),
                authenticated = true,
            )
            if (r.ok) {
                prefs.edit().putString(KEY_TOKEN, t).putBoolean(KEY_SENT, true).apply()
            }
        }
    }

    private suspend fun fetchToken(): String? = runFeature(null) {
        FirebaseMessaging.getInstance().token.await()?.takeIf { it.isNotBlank() }
    }

    private fun clearLocal() {
        prefs.edit().remove(KEY_TOKEN).putBoolean(KEY_SENT, false).apply()
    }

    private const val PREFS = "xani.push"
    private const val KEY_TOKEN = "token"
    private const val KEY_SENT = "sent"
}
