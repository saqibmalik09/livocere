package app.xani.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import app.xani.core.net.AuthState
import app.xani.core.net.Xani
import app.xani.feature.auth.help.HelpFlow
import app.xani.feature.auth.help.HelpRoute
import app.xani.feature.main.MainShell
import app.xani.ui.brand.LocalBrand
import app.xani.ui.brand.PromoBannerStore

/**
 * Auth navigation is one saveable value rather than a nav-graph library: the flow is
 * linear, it survives rotation and process death, and it adds nothing to the
 * dependency graph or to cold-start cost.
 *
 * The starting route is decided by the restored session, not by a fixed constant. An
 * already-signed-in user goes straight to the app: the splash covers the restore, and
 * Get Started is the first wall a signed-out user sees.
 *
 * @param onInteractive fired once, when the first screen the user can act on is
 *   composed. Drives `reportFullyDrawn`.
 */
@Composable
fun AuthFlow(
    onInteractive: () -> Unit = { },
    onAuthenticated: () -> Unit,
) {
    val brand = LocalBrand.current
    val context = LocalContext.current
    val controller = rememberAuthController()
    val authState by Xani.session.state.collectAsState()
    val sessionExpired by Xani.session.sessionExpired.collectAsState()

    var route by rememberSaveable { mutableStateOf(AuthRoute.Splash) }
    var agreed by rememberSaveable { mutableStateOf(false) }
    var otpDestination by rememberSaveable { mutableStateOf("") }
    var help by rememberSaveable { mutableStateOf("") }
    var resetCodeSent by rememberSaveable { mutableStateOf(false) }
    var completeProfileUserId by rememberSaveable { mutableStateOf(0L) }

    LaunchedEffect(route != AuthRoute.Splash) {
        if (route != AuthRoute.Splash) onInteractive()
    }

    fun enterApp() {
        route = AuthRoute.Authenticated
        onAuthenticated()
    }

    // Where Onboarding (the pre-sign-in promo) leads once it finishes — it
    // now plays once for every user, signed in or not, so the destination
    // depends on whatever the session says at that moment rather than on
    // what it said back when the splash decided to show the promo. Also the
    // fallback below when Onboarding is reached with no promo configured.
    fun exitPromo() {
        if (authState is AuthState.SignedIn) enterApp() else route = AuthRoute.Choice
    }

    // Play Services binds its credential provider on first use, so on a fresh
    // install the first "Continue with Google" was the tap that paid for it —
    // and the one that failed with "no account on this device". Prepare it on
    // Get Started / login: no UI, no sign-in, once per process.
    //
    // Onboarding (= pre-sign-in promo) is only entered when a dashboard
    // banner is configured — PromoScreen handles its own advance via
    // exitPromo(). A route restored from process death with no promo
    // configured (or one cleared mid-flight) resolves the same way.
    LaunchedEffect(route) {
        if (route == AuthRoute.Onboarding && !PromoBannerStore.hasAny()) {
            exitPromo()
            return@LaunchedEffect
        }
        if (route == AuthRoute.Choice || route == AuthRoute.LogIn) {
            controller.warmUpGoogle(context)
        }
    }

    fun startProvider(provider: String) {
        if (provider == "google") {
            controller.signInWithGoogle(context) { created ->
                if (created) {
                    completeProfileUserId = Xani.session.lastKnownUser?.id ?: 0L
                    route = AuthRoute.CompleteProfile
                } else {
                    enterApp()
                }
            }
        } else {
            controller.reportUnsupportedProvider(provider)
        }
    }

    // Restoring a saved session is a network round trip, so it can land after the
    // splash has already moved on. Get Started auto-advances when a session lands:
    // past it the user is deliberately on a form, and signup adopts a session of its
    // own that must not skip the verification step.
    //
    // Sign-out from Profile/Settings flips to SignedOut while we are still on
    // Authenticated — send the user back to the auth wall without losing the flow.
    // Keep Authenticated under the expiry card; only leave for a deliberate sign-out.
    // Adding another account must not treat adopt as "leave login" mid-overlay.
    val addingAccount by Xani.session.addingAccount.collectAsState()

    LaunchedEffect(authState, route, sessionExpired, addingAccount, completeProfileUserId) {
        when {
            route == AuthRoute.Authenticated && authState is AuthState.SignedOut && !sessionExpired && !addingAccount -> {
                controller.clearMessages()
                route = AuthRoute.Choice
            }
            route == AuthRoute.Choice && authState is AuthState.SignedIn && !addingAccount -> enterApp()
            route == AuthRoute.LogIn && authState is AuthState.SignedIn && !addingAccount -> enterApp()
            // Sign out from Complete Profile: no other saved login → the wall.
            route == AuthRoute.CompleteProfile && authState is AuthState.SignedOut && !sessionExpired && !addingAccount -> {
                controller.clearMessages()
                completeProfileUserId = 0L
                route = AuthRoute.Choice
            }
            // Sign out from Complete Profile: another saved login became active.
            route == AuthRoute.CompleteProfile && authState is AuthState.SignedIn &&
                completeProfileUserId != 0L &&
                (authState as AuthState.SignedIn).user.id != completeProfileUserId &&
                !addingAccount -> {
                completeProfileUserId = 0L
                enterApp()
            }
        }
    }

    if (help.isNotEmpty()) {
        HelpFlow(
            start = HelpRoute.entries.find { it.name == help } ?: HelpRoute.Faq,
            onClose = { help = "" },
        )
        return
    }

    val backTarget = when (route) {
        // Get Started is the signed-out wall. Mail opens LogIn; back returns to
        // Choice so Choice ↔ LogIn cannot loop. System back on Choice leaves.
        AuthRoute.LogIn -> AuthRoute.Choice
        AuthRoute.SignUp -> AuthRoute.Choice
        AuthRoute.ResetPassword -> AuthRoute.LogIn
        // Verification is post-signup: the account exists and the session is live, so
        // "back" means "do it later", not "undo the signup".
        AuthRoute.VerifyOtp -> AuthRoute.Authenticated
        else -> null
    }
    BackHandler(enabled = backTarget != null) {
        backTarget?.let {
            controller.clearMessages()
            if (it == AuthRoute.Authenticated) enterApp() else route = it
        }
    }

    // Route Onboarding to the promo when a dashboard banner is configured;
    // otherwise collapse to wherever exitPromo() would send this session
    // (no empty intermediate screen).
    val shown = if (route == AuthRoute.Onboarding && !PromoBannerStore.hasAny()) {
        if (authState is AuthState.SignedIn) AuthRoute.Authenticated else AuthRoute.Choice
    } else {
        route
    }
    when (shown) {
        AuthRoute.Splash -> SplashScreen(
            onDone = {
                // Restore has had the splash's minimum duration to finish. The
                // promo now plays once for every session — signed in or not —
                // before landing on Home or Get Started; see exitPromo(). Only
                // a dashboard with no promo configured skips it outright,
                // which is byte-identical to the pre-feature behaviour.
                route = when {
                    PromoBannerStore.hasAny() -> AuthRoute.Onboarding
                    authState is AuthState.SignedIn -> {
                        onAuthenticated()
                        AuthRoute.Authenticated
                    }
                    else -> AuthRoute.Choice
                }
            },
        )

        // Pre-sign-in promo, shown once per launch to every session. Advances
        // itself via onDone → exitPromo(), which reads the live auth state at
        // that moment: Home for a signed-in session, Get Started otherwise.
        // Auto-skipped above when no banner is configured.
        AuthRoute.Onboarding -> PromoScreen(onDone = { exitPromo() })

        AuthRoute.Choice -> AuthChoiceScreen(
            appName = brand.name,
            busy = controller.busy,
            busyProvider = controller.busyProvider,
            error = controller.error,
            agreed = agreed,
            onAgree = { agreed = true },
            onMail = {
                controller.clearMessages()
                route = AuthRoute.LogIn
            },
            onProvider = { provider -> startProvider(provider) },
        )

        AuthRoute.SignUp -> SignUpScreen(
            appName = brand.name,
            busy = controller.busy,
            error = controller.error,
            onBack = { route = AuthRoute.Choice },
            onHelp = { help = HelpRoute.Faq.name },
            onLogIn = {
                controller.clearMessages()
                route = AuthRoute.LogIn
            },
            onSubmit = { form ->
                controller.signUp(context, form) { email ->
                    otpDestination = maskDestination(email)
                    route = AuthRoute.VerifyOtp
                }
            },
        )

        AuthRoute.LogIn -> LogInScreen(
            appName = brand.name,
            busy = controller.busy,
            busyProvider = controller.busyProvider,
            error = controller.error,
            agreed = agreed,
            onAgree = { agreed = true },
            onBack = { route = AuthRoute.Choice },
            onSignUp = {
                controller.clearMessages()
                route = AuthRoute.SignUp
            },
            onHelp = { help = HelpRoute.Faq.name },
            onRecover = {
                controller.clearMessages()
                resetCodeSent = false
                route = AuthRoute.ResetPassword
            },
            onProvider = { provider -> startProvider(provider) },
            // Password login needs no second factor: the server already verified the
            // credential, the device and the ban state in that one call.
            onSubmit = { identifier, password ->
                controller.logIn(identifier, password) { enterApp() }
            },
        )

        AuthRoute.ResetPassword -> PasswordResetScreen(
            busy = controller.busy,
            error = controller.error,
            maskedDestination = controller.codeDestination,
            codeSent = resetCodeSent,
            onBack = { route = AuthRoute.LogIn },
            onRequestCode = { identifier ->
                controller.requestPasswordReset(identifier) { resetCodeSent = true }
            },
            onSubmit = { identifier, code, password, confirm ->
                controller.resetPassword(identifier, code, password, confirm) {
                    resetCodeSent = false
                    enterApp()
                }
            },
        )

        AuthRoute.VerifyOtp -> OtpScreen(
            destination = otpDestination.ifEmpty { controller.codeDestination },
            busy = controller.busy,
            error = controller.error,
            notice = controller.notice,
            secondsLeft = controller.resendSeconds,
            onTick = controller::tickResend,
            onVerify = { code -> controller.verifyEmail(code) { enterApp() } },
            onResend = controller::resendCode,
            onSkip = { enterApp() },
        )

        AuthRoute.CompleteProfile -> {
            val signedIn = authState as? AuthState.SignedIn
            CompleteProfileScreen(
                appName = brand.name,
                user = signedIn?.user ?: Xani.session.lastKnownUser ?: app.xani.core.net.AccountUser.Empty,
                busy = controller.busy,
                error = controller.error,
                onSignOut = {
                    controller.clearMessages()
                    Xani.session.signOut()
                },
                onSubmit = { form ->
                    controller.completeSocialProfile(form) { enterApp() }
                },
            )
        }

        AuthRoute.Authenticated -> {
            Box {
                MainShell()
                if (addingAccount) {
                    BackHandler { Xani.session.cancelAddAccount(); controller.clearMessages() }
                    val startSignup by Xani.session.addAccountStartSignup.collectAsState()
                    AddAccountGate(
                        controller = controller,
                        context = context,
                        brandName = brand.name,
                        initialStep = if (startSignup) "signup" else "login",
                        onCancel = {
                            Xani.session.cancelAddAccount()
                            controller.clearMessages()
                        },
                    )
                }
            }
        }
    }
}

/**
 * Full-screen login over the app so the user can add another account without
 * signing out of the current one. Back cancels and returns to the previous account.
 */
@Composable
private fun AddAccountGate(
    controller: AuthController,
    context: android.content.Context,
    brandName: String,
    initialStep: String = "login",
    onCancel: () -> Unit,
) {
    // Local step so signup/recovery stays inside the overlay.
    var step by remember(initialStep) { mutableStateOf(initialStep) }
    var resetCodeSent by rememberSaveable { mutableStateOf(false) }
    var agreed by rememberSaveable { mutableStateOf(false) }

    when (step) {
        "signup" -> SignUpScreen(
            appName = brandName,
            busy = controller.busy,
            error = controller.error,
            onBack = { step = "login" },
            onHelp = { },
            onSubmit = { form ->
                controller.signUp(context, form) {
                    // New account is adopted; addingAccount clears in adopt().
                    controller.clearMessages()
                }
            },
        )
        "reset" -> PasswordResetScreen(
            busy = controller.busy,
            error = controller.error,
            maskedDestination = controller.codeDestination,
            codeSent = resetCodeSent,
            onBack = { step = "login" },
            onRequestCode = { identifier ->
                controller.requestPasswordReset(identifier) { resetCodeSent = true }
            },
            onSubmit = { identifier, code, password, confirm ->
                controller.resetPassword(identifier, code, password, confirm) {
                    resetCodeSent = false
                    controller.clearMessages()
                }
            },
        )
        else -> LogInScreen(
            appName = brandName,
            busy = controller.busy,
            busyProvider = controller.busyProvider,
            error = controller.error,
            agreed = agreed,
            onAgree = { agreed = true },
            onBack = onCancel,
            onSignUp = {
                controller.clearMessages()
                step = "signup"
            },
            onHelp = { },
            onRecover = {
                controller.clearMessages()
                resetCodeSent = false
                step = "reset"
            },
            onProvider = { provider ->
                if (provider == "google") {
                    controller.signInWithGoogle(context) { _ ->
                        controller.clearMessages()
                    }
                } else {
                    controller.reportUnsupportedProvider(provider)
                }
            },
            onSubmit = { identifier, password ->
                controller.logIn(identifier, password) {
                    controller.clearMessages()
                }
            },
        )
    }
}
