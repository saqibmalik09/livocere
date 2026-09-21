import SwiftUI

/// Auth navigation is one enum rather than a `NavigationStack`: the flow is linear,
/// `NavigationStack` needs iOS 16, and a switch keeps exactly one screen alive at a
/// time instead of retaining a back stack of view state.
struct AuthFlow: View {
    let onAuthenticated: () -> Void

    @Environment(\.brand) private var brand
    @EnvironmentObject private var session: SessionManager
    @StateObject private var controller = AuthController()

    @SceneStorage("auth.route") private var storedRoute: String = AuthRoute.splash.rawValue
    @SceneStorage("auth.help") private var help: String = ""

    private var route: AuthRoute {
        AuthRoute(rawValue: storedRoute) ?? .splash
    }

    var body: some View {
        Group {
            if let helpRoute = HelpRoute(rawValue: help) {
                HelpFlow(start: helpRoute, onClose: { help = "" })
            } else {
                content
            }
        }
        .animation(nil, value: storedRoute)
        .onChange(of: session.state) { state in
            // Restoring a saved session is a network round trip, so it can land after
            // the splash has already moved on. Onboarding is the only route that
            // auto-advances: past it the user is deliberately on a form, and signup
            // adopts a session of its own that must not skip the verification step.
            //
            // Sign-out from Profile/Settings flips to signedOut while we are still on
            // authenticated — send the user back to the auth wall.
            switch state {
            case .signedIn where route == .onboarding:
                enterApp()
            case .signedOut where route == .authenticated:
                go(.choice)
            default:
                break
            }
        }
    }

    @ViewBuilder
    private var content: some View {
        switch route {
        case .splash:
            SplashView {
                // A returning user with a live session goes straight in; onboarding and
                // the auth screens are for people who have no session at all.
                if session.isSignedIn {
                    enterApp()
                } else {
                    go(.onboarding)
                }
            }

        case .onboarding:
            OnboardingView { go(.choice) }

        case .choice:
            AuthChoiceView(
                busy: controller.busy,
                error: controller.error,
                onEmail: { go(.signUp) },
                onProvider: { provider in start(provider) },
                onLogIn: { go(.logIn) },
                onHelp: { help = HelpRoute.faq.rawValue }
            )

        case .signUp:
            SignUpView(
                busy: controller.busy,
                error: controller.error,
                onBack: { go(.choice) },
                onHelp: { help = HelpRoute.faq.rawValue },
                onSubmit: { form in
                    controller.signUp(form) { _ in go(.verifyOtp) }
                }
            )

        case .logIn:
            LogInView(
                busy: controller.busy,
                error: controller.error,
                onBack: { go(.choice) },
                onSignUp: { go(.signUp) },
                onHelp: { help = HelpRoute.faq.rawValue },
                onRecover: { go(.resetPassword) },
                onProvider: { provider in start(provider) },
                onSubmit: { identifier, password in
                    controller.logIn(identifier: identifier, password: password) {
                        enterApp()
                    }
                }
            )

        case .resetPassword:
            PasswordResetView(
                busy: controller.busy,
                error: controller.error,
                destination: controller.codeDestination,
                onBack: { go(.logIn) },
                onRequestCode: { identifier in
                    controller.requestPasswordReset(identifier: identifier) {}
                },
                onSubmit: { identifier, code, password, confirm in
                    controller.resetPassword(
                        identifier: identifier,
                        code: code,
                        newPassword: password,
                        confirmPassword: confirm
                    ) {
                        enterApp()
                    }
                }
            )

        case .verifyOtp:
            OtpView(
                destination: controller.codeDestination,
                busy: controller.busy,
                error: controller.error,
                notice: controller.notice,
                secondsLeft: controller.resendSeconds,
                onTick: controller.tickResend,
                onVerify: { code in controller.verifyEmail(code: code) { enterApp() } },
                onResend: controller.resendCode,
                onSkip: { enterApp() }
            )

        case .completeProfile:
            CompleteProfileView(
                user: {
                    if case let .signedIn(user, _) = session.state { return user }
                    return session.lastKnownUser ?? .empty
                }(),
                busy: controller.busy,
                error: controller.error,
                onSubmit: { form in
                    controller.completeSocialProfile(form) { enterApp() }
                }
            )

        case .authenticated:
            MainShell()
        }
    }

    private func start(_ provider: String) {
        guard provider == "google" else {
            controller.reportUnsupportedProvider(provider)
            return
        }
        controller.signInWithGoogle { created in
            if created {
                go(.completeProfile)
            } else {
                enterApp()
            }
        }
    }

    private func enterApp() {
        go(.authenticated)
        onAuthenticated()
    }

    private func go(_ next: AuthRoute) {
        controller.clearMessages()
        storedRoute = next.rawValue
    }
}
