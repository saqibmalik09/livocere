package app.xani

import android.content.Intent
import android.content.res.Configuration
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.unit.LayoutDirection
import app.xani.i18n.AppLang
import androidx.core.view.ViewCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import app.xani.core.isolate.CrashLog
import app.xani.core.net.AppForeground
import app.xani.core.net.AppGate
import app.xani.core.net.AuthState
import app.xani.core.net.CredentialGoogleSignIn
import app.xani.core.net.DeviceIdentity
import app.xani.core.net.Xani
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import app.xani.feature.auth.AuthFlow
import app.xani.feature.auth.SessionExpiredGate
import app.xani.feature.call.CallController
import app.xani.feature.call.IncomingCallNotifier
import app.xani.feature.call.PushRegistrar
import app.xani.feature.notify.PushRouter
import app.xani.feature.social.FrameStore
import app.xani.feature.system.VersionWall
import app.xani.feature.upload.UploadManager
import app.xani.ui.brand.BrandStore
import app.xani.ui.brand.LocalBrand
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import app.xani.ui.theme.XaniTheme

class MainActivity : ComponentActivity() {

    /** `reportFullyDrawn` logs a warning if called twice, so it is fired exactly once. */
    private var reportedFullyDrawn = false

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
            navigationBarStyle = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT),
        )
        super.onCreate(savedInstanceState)

        // Cheap on the main thread: one SharedPreferences read for the device key and
        // object construction. The session restore it kicks off — and the /v1/auth/me
        // that follows — runs on a background dispatcher, so the splash still draws
        // immediately and the network never sits between process start and frame one.
        Xani.init(this, googleProvider = CredentialGoogleSignIn())

        // App-version gate: check this build against the dashboard's released
        // list and keep it live. A retired build is walled off over everything.
        AppGate.start()

        // Screenshots and screen recording are blocked for everyone by default.
        // FLAG_SECURE comes off only while the signed-in session actually holds
        // screen.capture — granted to a role, or to this one account, from the
        // dashboard or in-app moderation. The flow re-fires on every session
        // refresh, so a revoke flips the window back to secure while it is open.
        window.setFlags(WindowManager.LayoutParams.FLAG_SECURE, WindowManager.LayoutParams.FLAG_SECURE)
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.CREATED) {
                Xani.session.state.collectLatest { state ->
                    val allowed = (state as? AuthState.SignedIn)?.access?.can("screen.capture") == true
                    if (allowed) {
                        window.clearFlags(WindowManager.LayoutParams.FLAG_SECURE)
                    } else {
                        window.setFlags(WindowManager.LayoutParams.FLAG_SECURE, WindowManager.LayoutParams.FLAG_SECURE)
                    }
                }
            }
        }

        // The frame/badge this account wears, off disk: the profile header's
        // ring draws on the first frame after a cold start, not when the
        // network read lands seconds later.
        FrameStore.attach(this)

        // If the process died last time, say why — to logcat for anyone on adb
        // (`adb logcat -s XaniCrash`), and to the server, because the phone we
        // most need a trace from is the one we can never attach to.
        reportPreviousDeath()

        // A tapped notification that started (or re-created) the activity.
        routeIntent(intent)

        setContent {
            // The dashboard brand, cached on disk by MediaConfig.attach (inside
            // Xani.init) so the first frame already carries it; a refresh that
            // renames or re-logos the app recomposes every branded surface.
            val brand by BrandStore.brand.collectAsState()
            val lang by AppLang.current.collectAsState()
            CompositionLocalProvider(
                LocalBrand provides brand,
                LocalLayoutDirection provides if (AppLang.rtl(lang)) LayoutDirection.Rtl else LayoutDirection.Ltr,
            ) {
                XaniTheme {
                    // Outermost: a retired build is walled off above everything,
                    // including the sign-in sheet, and cannot be navigated past.
                    VersionWall {
                        // Wraps everything: a session that dies while the user is deep in
                        // the app raises the sign-in sheet in place, rather than throwing
                        // them back to the auth flow and losing where they were.
                        SessionExpiredGate {
                            AuthFlow(
                                onInteractive = ::reportInteractive,
                                onAuthenticated = { },
                            )
                        }
                    }
                }
            }
        }
    }

    /**
     * `configChanges` swallows rotation and density so Compose keeps its state. The
     * window must still re-apply insets — otherwise gesture ↔ 3-button switches
     * (and fold/unfold) leave the previous bottom inset on screen.
     */
    /** singleTask: a notification tap while running arrives here, not in onCreate. */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        routeIntent(intent)
    }

    private fun routeIntent(intent: Intent?) {
        val callId = intent?.getLongExtra(IncomingCallNotifier.EXTRA_CALL_ID, 0L) ?: 0L
        if (callId != 0L) {
            val action = intent?.getStringExtra(IncomingCallNotifier.EXTRA_ACTION) ?: IncomingCallNotifier.ACTION_OPEN
            intent?.removeExtra(IncomingCallNotifier.EXTRA_CALL_ID)
            CallController.openFromNotification(callId, action)
            return
        }
        PushRouter.handle(intent)
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        ViewCompat.requestApplyInsets(window.decorView)
    }

    /**
     * Started/stopped is what "the user has this app in front of them" means,
     * and it is what the realtime socket — and therefore "online" — follows.
     */
    override fun onStart() {
        super.onStart()
        AppForeground.onStart()
    }

    override fun onStop() {
        AppForeground.onStop()
        super.onStop()
    }

    override fun onResume() {
        super.onResume()
        ViewCompat.requestApplyInsets(window.decorView)
        // A post that was processing while we were away: one read, then the
        // stream takes over again.
        UploadManager.resume()
        // FCM token registration needs no notification permission — only a
        // signed-in session + Firebase (from google-services or /v1/config).
        // Re-POST so already-registered users without a device_push_tokens row
        // recover as soon as they open the app.
        PushRegistrar.sync()
        PushRegistrar.maybeAskNoticePermission(this)
    }

    /**
     * Time-to-fully-drawn is what Android vitals flags as a slow cold start. Without
     * this call the platform infers it from the first frame, which here is the branded
     * splash rather than the first screen the user can act on.
     */
    private fun reportInteractive() {
        if (reportedFullyDrawn) return
        reportedFullyDrawn = true
        reportFullyDrawn()
    }

    /**
     * Files the last process death, if there was one.
     *
     * Peek-then-clear rather than consume: the record is only dropped once the
     * server has it, so a phone that crashed with no signal still reports on a
     * later launch instead of losing the one thing worth having. The server
     * folds every report of the same bug into one row, so re-reporting after a
     * failure costs nothing.
     *
     * Off the main thread and never awaited: a crash report must not add a
     * millisecond to startup, and a failure is not something the user can act
     * on. CrashLog records exception types, their messages and app.xani frames
     * only — no message bodies, tokens or anything typed.
     */
    private fun reportPreviousDeath() {
        val text = CrashLog.peek() ?: return
        Log.e("XaniCrash", "previous death:\n$text")
        val report = CrashLog.parse(text) ?: run {
            // Unparseable: nothing to group on, so drop it rather than retry
            // it on every launch forever.
            CrashLog.clear()
            return
        }
        lifecycleScope.launch(Dispatchers.IO) {
            val sent = Xani.diagnostics.crash(
                exception = report.exception,
                message = report.message,
                frame = report.frame,
                trace = report.trace,
                android = Build.VERSION.RELEASE.orEmpty(),
                device = DeviceIdentity.model,
            )
            if (sent.ok) CrashLog.clear()
        }
    }
}
