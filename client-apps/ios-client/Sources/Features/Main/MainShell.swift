import SwiftUI

enum MainTab: String, CaseIterable {
    case home, games, create, inbox, profile

    var cinematic: Bool { self == .home || self == .games || self == .create }
    var lightSurface: Bool { self == .profile || self == .inbox }
}

struct MainShell: View {
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.uiScale) private var scale
    @Environment(\.colorScheme) private var scheme

    @SceneStorage("main.tab") private var stored = MainTab.home.rawValue
    @State private var visited: Set<MainTab> = [.home]
    @State private var inboxImmersive = false
    @State private var profileImmersive = false
    @State private var inboxUnread = 0
    private let device = DeviceClass.current()

    private var tab: MainTab { MainTab(rawValue: stored) ?? .home }

    var body: some View {
        let reserve = 70 * scale + insets.bottom
        let pinOff = device.pinHomeOffTab
        let hideBar = (tab == .inbox && inboxImmersive) || tab == .create || (tab == .profile && profileImmersive)
        let chromeLight = tab.cinematic ? false : scheme != .dark

        ZStack {
            (chromeLight ? Light.background : Dark.background)
                .ignoresSafeArea()

            if pinOff || tab == .home {
                alive(.home) {
                    FeatureGate(light: false) {
                        HomeView(active: tab == .home, device: device)
                    }
                }
            }
            if keep(.games) {
                alive(.games) {
                    FeatureGate(light: chromeLight) { GamesView() }
                }
            }
            if keep(.create) {
                alive(.create) {
                    FeatureGate(light: chromeLight) {
                        CreateView(active: tab == .create, onClose: { go(.home) })
                    }
                }
            }
            if keep(.inbox) {
                alive(.inbox) {
                    FeatureGate(light: chromeLight) {
                        InboxView(
                            onImmersive: { inboxImmersive = $0 },
                            onUnread: { inboxUnread = $0 }
                        )
                    }
                }
            }
            if keep(.profile) {
                alive(.profile) {
                    FeatureGate(light: chromeLight) {
                        ProfileView(device: device, onImmersive: { profileImmersive = $0 })
                    }
                }
            }

            if !hideBar {
                VStack(spacing: 0) {
                    Spacer(minLength: 0)
                    MainBottomBar(tab: tab, inboxUnread: inboxUnread) { go($0) }
                }
                .zIndex(2)
            }

            // Posting / Posted strip follows the user across tabs; hidden while
            // the camera owns the top edge.
            if tab != .create {
                PostingStrip().zIndex(3)
            }
        }
        .environment(\.feedBottomReserve, reserve)
        .statusBar(lightBackground: tab.cinematic ? false : nil)
    }

    private func keep(_ t: MainTab) -> Bool {
        tab == t || (device.pinHomeOffTab && visited.contains(t))
    }

    private func go(_ next: MainTab) {
        guard tab != next else { return }
        inboxImmersive = false
        profileImmersive = false
        visited.insert(next)
        stored = next.rawValue
    }

    @ViewBuilder
    private func alive<V: View>(_ t: MainTab, @ViewBuilder content: () -> V) -> some View {
        let on = tab == t
        content()
            .opacity(on ? 1 : 0)
            .offset(x: on ? 0 : -10000)
            .allowsHitTesting(on)
            .zIndex(on ? 1 : 0)
    }
}

struct MainBottomBar: View {
    let tab: MainTab
    var inboxUnread: Int = 0
    let onTab: (MainTab) -> Void

    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    @Environment(\.colorScheme) private var scheme

    private var light: Bool { tab.cinematic ? false : scheme != .dark }

    var body: some View {
        VStack(spacing: 0) {
            (light ? Light.divider : Color.white.opacity(0.07)).frame(height: 1)
            HStack {
                nav(.home, Copy.t(.tabHome)) { HomeGlyph(on: tab == .home, light: light, side: 24 * scale) }
                nav(.games, Copy.t(.tabGames)) { GamesGlyph(on: tab == .games, light: light, side: 24 * scale) }
                createItem
                nav(.inbox, Copy.t(.tabInbox), badge: inboxUnread) { InboxGlyph(on: tab == .inbox, light: light, side: 24 * scale) }
                nav(.profile, Copy.t(.tabProfile)) { ProfileGlyph(on: tab == .profile, light: light, side: 24 * scale) }
            }
            .frame(height: 70 * scale)
            .padding(.horizontal, 6 * scale)
            .padding(.bottom, 2 * scale)
            Color.clear.frame(height: insets.bottom)
        }
        .background(light ? Light.background : Dark.background.opacity(0.96))
    }

    private func tabTint(_ on: Bool) -> Color {
        let ink = light ? Light.text : Color.white
        return on ? ink : ink.opacity(0.4)
    }

    private func nav<G: View>(_ item: MainTab, _ label: String, badge: Int = 0, @ViewBuilder glyph: () -> G) -> some View {
        let on = tab == item
        let tint = tabTint(on)
        return Button(action: { onTab(item) }) {
            VStack(spacing: 3 * scale) {
                ZStack(alignment: .topTrailing) {
                    glyph()
                    if badge > 0 {
                        Text(badge > 9 ? "9+" : "\(badge)")
                            .font(.system(size: 8 * scale, weight: .bold))
                            .foregroundColor(.white)
                            .frame(width: 14 * scale, height: 14 * scale)
                            .background(Dark.accent)
                            .clipShape(Circle())
                            .offset(x: 4 * scale, y: -4 * scale)
                    }
                }
                AppText(label, style: on ? Type.labelBold : Type.label, color: tint, sizeOverride: 11)
            }
            .frame(minWidth: 44, minHeight: 44)
        }
        .buttonStyle(.plain)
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
                    color: tabTint(on),
                    sizeOverride: 11
                )
            }
            .frame(minWidth: 44, minHeight: 44)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(Copy.t(.tabCreate))
    }
}

struct HomeGlyph: View {
    let on: Bool
    var light: Bool = false
    var side: CGFloat = 24
    var body: some View {
        let ink = light ? Color(rgb: 0x111111) : Color.white
        let tint: Color = on ? ink : ink.opacity(0.4)
        VectorCanvas(
            [.data("M3 12L12 4L21 12V21H15V16H9V21H3V12Z", on ? .strokedFill(tint, tint, 2) : .stroke(tint, 1.5))],
            viewport: 24,
            side: side
        )
    }
}

struct GamesGlyph: View {
    let on: Bool
    var light: Bool = false
    var side: CGFloat = 24
    var body: some View {
        let ink = light ? Color(rgb: 0x111111) : Color.white
        let tint: Color = on ? ink : ink.opacity(0.4)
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
    var light: Bool = false
    var side: CGFloat = 24
    var body: some View {
        let ink = light ? Color(rgb: 0x111111) : Color.white
        let tint: Color = on ? ink : ink.opacity(0.4)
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
    var light: Bool = false
    var side: CGFloat = 24
    var body: some View {
        let ink = light ? Color(rgb: 0x111111) : Color.white
        let tint: Color = on ? ink : ink.opacity(0.4)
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
