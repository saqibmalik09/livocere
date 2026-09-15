package app.xani.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import app.xani.feature.auth.help.HelpFlow
import app.xani.feature.auth.help.HelpRoute
import app.xani.feature.main.MainShell
import app.xani.ui.brand.LocalBrand

/**
 * Auth navigation is one saveable value rather than a nav-graph library: the flow is
 * linear, it survives rotation and process death, and it adds nothing to the
 * dependency graph or to cold-start cost.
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

    var route by rememberSaveable { mutableStateOf(AuthRoute.Splash) }
    var otpDestination by rememberSaveable { mutableStateOf("") }
    var help by rememberSaveable { mutableStateOf("") }

    LaunchedEffect(route != AuthRoute.Splash) {
        if (route != AuthRoute.Splash) onInteractive()
    }

    if (help.isNotEmpty()) {
        HelpFlow(
            start = HelpRoute.entries.find { it.name == help } ?: HelpRoute.Faq,
            onClose = { help = "" },
        )
        return
    }

    val backTarget = when (route) {
        AuthRoute.SignUp, AuthRoute.LogIn, AuthRoute.VerifyOtp -> AuthRoute.Choice
        else -> null
    }
    BackHandler(enabled = backTarget != null) {
        backTarget?.let { route = it }
    }

    when (route) {
        AuthRoute.Splash -> SplashScreen(
            onDone = { route = AuthRoute.Onboarding },
        )

        AuthRoute.Onboarding -> OnboardingScreen(
            onDone = { route = AuthRoute.Choice },
        )

        AuthRoute.Choice -> AuthChoiceScreen(
            appName = brand.name,
            onEmail = { route = AuthRoute.SignUp },
            onProvider = { },
            onLogIn = { route = AuthRoute.LogIn },
            onHelp = { help = HelpRoute.Faq.name },
        )

        AuthRoute.SignUp -> SignUpScreen(
            appName = brand.name,
            onBack = { route = AuthRoute.Choice },
            onHelp = { help = HelpRoute.Faq.name },
            onContinue = { email ->
                otpDestination = maskDestination(email)
                route = AuthRoute.VerifyOtp
            },
        )

        AuthRoute.LogIn -> LogInScreen(
            appName = brand.name,
            onBack = { route = AuthRoute.Choice },
            onSignUp = { route = AuthRoute.SignUp },
            onHelp = { help = HelpRoute.Faq.name },
            onRecover = { help = HelpRoute.LookupEmail.name },
            onProvider = { },
            onSuccess = { identifier ->
                otpDestination = maskDestination(identifier)
                route = AuthRoute.VerifyOtp
            },
        )

        AuthRoute.VerifyOtp -> OtpScreen(
            destination = otpDestination,
            onVerified = {
                route = AuthRoute.Authenticated
                onAuthenticated()
            },
        )

        AuthRoute.Authenticated -> MainShell()
    }
}
