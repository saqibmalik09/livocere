package app.xani.feature.auth

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue

/**
 * Auth navigation is one saveable value rather than a nav-graph library: the flow is
 * linear, it survives rotation and process death, and it adds nothing to the
 * dependency graph or to cold-start cost.
 */
@Composable
fun AuthFlow(
    appName: String,
    onAuthenticated: () -> Unit,
) {
    var route by rememberSaveable { mutableStateOf(AuthRoute.Splash) }
    var otpDestination by rememberSaveable { mutableStateOf("") }

    val backTarget = when (route) {
        AuthRoute.SignUp, AuthRoute.LogIn, AuthRoute.VerifyOtp -> AuthRoute.Choice
        else -> null
    }
    BackHandler(enabled = backTarget != null) {
        backTarget?.let { route = it }
    }

    when (route) {
        AuthRoute.Splash -> SplashScreen(
            appName = appName,
            onDone = { route = AuthRoute.Onboarding },
        )

        AuthRoute.Onboarding -> OnboardingScreen(
            onDone = { route = AuthRoute.Choice },
        )

        AuthRoute.Choice -> AuthChoiceScreen(
            appName = appName,
            onEmail = { route = AuthRoute.SignUp },
            onProvider = { },
            onLogIn = { route = AuthRoute.LogIn },
        )

        AuthRoute.SignUp -> SignUpScreen(
            appName = appName,
            onBack = { route = AuthRoute.Choice },
            onContinue = { email ->
                otpDestination = maskDestination(email)
                route = AuthRoute.VerifyOtp
            },
        )

        AuthRoute.LogIn -> LogInScreen(
            appName = appName,
            onBack = { route = AuthRoute.Choice },
            onSignUp = { route = AuthRoute.SignUp },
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

        AuthRoute.Authenticated -> AuthenticatedPlaceholder(appName = appName)
    }
}
