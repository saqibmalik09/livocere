import SwiftUI

/// Auth navigation is one enum rather than a `NavigationStack`: the flow is linear,
/// `NavigationStack` needs iOS 16, and a switch keeps exactly one screen alive at a
/// time instead of retaining a back stack of view state.
struct AuthFlow: View {
    let onAuthenticated: () -> Void

    @Environment(\.brand) private var brand

    @SceneStorage("auth.route") private var storedRoute: String = AuthRoute.splash.rawValue
    @State private var otpDestination = ""

    private var route: AuthRoute {
        AuthRoute(rawValue: storedRoute) ?? .splash
    }

    var body: some View {
        content
            .animation(nil, value: storedRoute)
    }

    @ViewBuilder
    private var content: some View {
        switch route {
        case .splash:
            SplashView { go(.onboarding) }

        case .onboarding:
            OnboardingView { go(.choice) }

        case .choice:
            AuthChoiceView(
                onEmail: { go(.signUp) },
                onProvider: { _ in },
                onLogIn: { go(.logIn) }
            )

        case .signUp:
            SignUpView(
                onBack: { go(.choice) },
                onContinue: { email in
                    otpDestination = maskDestination(email)
                    go(.verifyOtp)
                }
            )

        case .logIn:
            LogInView(
                onBack: { go(.choice) },
                onSignUp: { go(.signUp) },
                onProvider: { _ in },
                onSuccess: { identifier in
                    otpDestination = maskDestination(identifier)
                    go(.verifyOtp)
                }
            )

        case .verifyOtp:
            OtpView(destination: otpDestination) {
                go(.authenticated)
                onAuthenticated()
            }

        case .authenticated:
            AuthenticatedPlaceholderView()
        }
    }

    private func go(_ next: AuthRoute) {
        storedRoute = next.rawValue
    }
}
