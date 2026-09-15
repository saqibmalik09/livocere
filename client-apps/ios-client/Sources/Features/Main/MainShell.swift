import SwiftUI

enum MainTab: String, CaseIterable {
    case home, games, create, inbox, profile

    var lightSurface: Bool { self == .profile }
}

struct MainShell: View {
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.uiScale) private var scale

    @SceneStorage("main.tab") private var stored = MainTab.home.rawValue
    private let device = DeviceClass.current()

    private var tab: MainTab { MainTab(rawValue: stored) ?? .home }

    var body: some View {
        let reserve = 76 * scale + insets.bottom
        let pinHome = device.pinHomeOffTab || tab == .home

        ZStack {
            (tab.lightSurface ? Light.background : Dark.background)
                .ignoresSafeArea()

            if pinHome {
                FeatureGate(light: false) {
                    HomeView(active: tab == .home, device: device)
                }
            }

            if tab != .home {
                FeatureGate(light: tab.lightSurface) {
                    switch tab {
                    case .games: GamesView()
                    case .create: CreateView()
                    case .inbox: InboxView()
                    case .profile: ProfileView(device: device)
                    case .home: EmptyView()
                    }
                }
            }

            VStack(spacing: 0) {
                Spacer(minLength: 0)
                MainBottomBar(tab: tab) { stored = $0.rawValue }
            }
        }
        .environment(\.feedBottomReserve, reserve)
        .statusBar(lightBackground: tab.lightSurface)
    }
}

struct MainBottomBar: View {
    let tab: MainTab
    let onTab: (MainTab) -> Void

    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        VStack(spacing: 0) {
            Dark.background.opacity(0.07).frame(height: 1)
            HStack {
                nav(.home, Copy.t(.tabHome)) { HomeGlyph(on: tab == .home, side: 24 * scale) }
                nav(.games, Copy.t(.tabGames)) { GamesGlyph(on: tab == .games, side: 24 * scale) }
                createItem
                nav(.inbox, Copy.t(.tabInbox)) { InboxGlyph(on: tab == .inbox, side: 24 * scale) }
                nav(.profile, Copy.t(.tabProfile)) { ProfileGlyph(on: tab == .profile, side: 24 * scale) }
            }
            .frame(height: 76 * scale)
            .padding(.horizontal, 6 * scale)
            .padding(.bottom, 8 * scale)
            Color.clear.frame(height: insets.bottom)
        }
        .background(Dark.background.opacity(0.96))
    }

    private func nav<G: View>(_ item: MainTab, _ label: String, @ViewBuilder glyph: () -> G) -> some View {
        let on = tab == item
        let tint = on ? Color.white : Color.white.opacity(0.4)
        return Button(action: { onTab(item) }) {
            VStack(spacing: 3 * scale) {
                glyph()
                AppText(label, style: on ? Type.labelBold : Type.label, color: tint, sizeOverride: 10)
            }
            .frame(minWidth: 44, minHeight: 44)
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.94))
        .accessibilityLabel(label)
    }

    private var createItem: some View {
        let on = tab == .create
        return Button(action: { onTab(.create) }) {
            VStack(spacing: 3 * scale) {
                ZStack {
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                        .fill(Dark.primary)
                        .padding(.trailing, 5 * scale)
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                        .fill(Dark.accent)
                        .padding(.leading, 5 * scale)
                    RoundedRectangle(cornerRadius: 8 * scale, style: .continuous)
                        .fill(Color.white)
                        .padding(.horizontal, 3 * scale)
                    AppText("+", style: Type.h1, color: Color(rgb: 0x111111), sizeOverride: 20)
                }
                .frame(width: 50 * scale, height: 34 * scale)
                AppText(
                    Copy.t(.tabCreate),
                    style: on ? Type.labelBold : Type.label,
                    color: on ? .white : Color.white.opacity(0.4),
                    sizeOverride: 10
                )
            }
            .frame(minWidth: 44, minHeight: 44)
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.94))
        .accessibilityLabel(Copy.t(.tabCreate))
    }
}

struct HomeGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint: Color = on ? .white : .white.opacity(0.4)
        VectorCanvas(
            [.data("M3 12L12 4L21 12V21H15V16H9V21H3V12Z", on ? .strokedFill(tint, tint, 2) : .stroke(tint, 1.5))],
            viewport: 24,
            side: side
        )
    }
}

struct GamesGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint: Color = on ? .white : .white.opacity(0.4)
        VectorCanvas(
            [
                .box(2, 7, 20, 12, 4, .stroke(tint, 1.5)),
                .data("M9 11v4M7 13h4", .stroke(tint, 1.5)),
                .circle(15, 13, 1.2, .fill(tint)),
                .circle(17.5, 11, 1, .fill(tint)),
            ],
            viewport: 24,
            side: side
        )
    }
}

struct InboxGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint: Color = on ? .white : .white.opacity(0.4)
        VectorCanvas(
            [
                .data("M4 4h16v12H4z", .stroke(tint, 1.5)),
                .data("M4 4l8 8 8-8", .stroke(tint, 1.5)),
            ],
            viewport: 24,
            side: side
        )
    }
}

struct ProfileGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint: Color = on ? .white : .white.opacity(0.4)
        VectorCanvas(
            [
                .circle(12, 8, 4, .stroke(tint, 1.5)),
                .data("M4 20C4 16.7 7.6 14 12 14s8 2.7 8 6", .stroke(tint, 1.5)),
            ],
            viewport: 24,
            side: side
        )
    }
}
