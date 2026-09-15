import SwiftUI

@main
struct AppEntry: App {
    var body: some Scene {
        WindowGroup {
            RootView()
        }
    }
}

/// The responsive factor is resolved once, above every screen, so nested layouts
/// never disagree mid-pass. Nothing else happens at launch: no network, no disk, no
/// analytics init between process start and first frame.
struct RootView: View {
    var body: some View {
        GeometryReader { geometry in
            AuthFlow(onAuthenticated: {})
                .environment(\.uiScale, Layout.scale(forWidth: geometry.size.width))
                .environment(\.brand, .current)
                .frame(width: geometry.size.width, height: geometry.size.height)
        }
        .ignoresSafeArea()
        // Fixed surfaces per screen; Dynamic Type is honoured through the responsive
        // factor rather than by letting the system rescale a pixel-matched layout.
        .dynamicTypeSize(.large ... .accessibility1)
    }
}
