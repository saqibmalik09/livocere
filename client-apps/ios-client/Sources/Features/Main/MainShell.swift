import SwiftUI

enum MainTab: String, CaseIterable {
    case home, party, feed, games, create, inbox, profile

    var cinematic: Bool { self == .feed || self == .games || self == .create }
    var lightSurface: Bool { self == .home || self == .party || self == .inbox || self == .profile }
}

struct MainShell: View {
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.uiScale) private var scale
    @Environment(\.colorScheme) private var scheme
    @Environment(\.scenePhase) private var scenePhase

    @SceneStorage("main.tab") private var stored = MainTab.home.rawValue
    @State private var visited: Set<MainTab> = [.home]
    @State private var inboxImmersive = false
    @State private var profileImmersive = false
    // Games/Home go full-bleed too: an open game (Games tab) and a live broadcast
    // (Home tab) each own the whole screen, so the bottom nav steps aside.
    @State private var gamesImmersive = false
    @State private var homeImmersive = false
    @State private var feedImmersive = false
    @State private var inboxUnread = 0
    @ObservedObject private var people = PersonRouter.shared
    @ObservedObject private var inbox = InboxController.shared
    @EnvironmentObject private var session: SessionManager
    private let device = DeviceClass.current()

    private var tab: MainTab { MainTab(rawValue: stored) ?? .home }

    private var myId: Int64 {
        if case let .signedIn(user, _) = session.state { return Int64(user.id) ?? 0 }
        return 0
    }

    var body: some View {
        let reserve = 66 * scale + insets.bottom
        let pinOff = device.pinHomeOffTab
        let person = people.top
        let onLiveHome = tab == .home || tab == .party
        let hideBar = (tab == .inbox && inboxImmersive) || tab == .create
            || (tab == .profile && profileImmersive)
            || (tab == .games && gamesImmersive)
            || (onLiveHome && homeImmersive)
            || (tab == .feed && feedImmersive)
            || person != nil
        let chromeLight: Bool = {
            if person != nil { return true }
            if onLiveHome { return !homeImmersive }
            if tab == .profile { return true }
            if tab.cinematic { return false }
            return scheme != .dark
        }()

        ZStack {
            (chromeLight ? Light.background : Dark.background)
                .ignoresSafeArea()

            if pinOff || onLiveHome {
                alive(.home, shown: onLiveHome) {
                    FeatureGate(light: true) {
                        HomeView(
                            active: onLiveHome,
                            device: device,
                            onImmersive: { homeImmersive = $0 },
                            audioOnly: tab == .party,
                            onGoLive: {
                                CreateLiveEntry.shared.request(tab == .party ? .party : .video)
                                go(.create)
                            }
                        )
                    }
                }
            }
            if keep(.feed) {
                alive(.feed) {
                    FeatureGate(light: false) {
                        HomeView(
                            active: tab == .feed,
                            device: device,
                            onImmersive: { feedImmersive = $0 },
                            moments: true
                        )
                    }
                }
            }
            if keep(.games) {
                alive(.games) {
                    FeatureGate(light: chromeLight) { GamesView(onImmersive: { gamesImmersive = $0 }) }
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
                            onUnread: { inboxUnread = $0 },
                            onSettings: { go(.profile) },
                            onOpenParty: { go(.party) }
                        )
                    }
                }
            }
            if keep(.profile) {
                alive(.profile) {
                    FeatureGate(light: true) {
                        ProfileView(device: device, onImmersive: { profileImmersive = $0 })
                    }
                }
            }

            // Somebody else's profile, over whichever tab is showing. It is a
            // stack because a profile leads to more profiles: back unwinds one
            // at a time, and the tab underneath is never disturbed.
            if let id = person {
                PersonProfileView(userId: id, onClose: { people.back() })
                    .id(id)
                    .transition(.opacity)
                    .zIndex(10)
            }

            if !hideBar && onLiveHome {
                VStack {
                    Spacer(minLength: 0)
                    HStack {
                        Spacer(minLength: 0)
                        LiveGoFab(party: tab == .party) {
                            CreateLiveEntry.shared.request(tab == .party ? .party : .video)
                            go(.create)
                        }
                            .padding(.trailing, 16 * scale)
                            .padding(.bottom, reserve + 10 * scale)
                    }
                }
                .zIndex(3)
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

            // Calls cover everything, including the person sheet and the bar,
            // and survive tab switches because the controller owns them.
            CallHost().zIndex(20)
        }
        .environment(\.feedBottomReserve, reserve)
        .statusBar(lightBackground: statusBarLight(overProfile: person != nil))
        .onAppear {
            if tab == .games { stored = MainTab.home.rawValue }
        }
        // "Message" on a profile: the thread lives on the Inbox tab, so the
        // shell goes there and the profile stack closes behind it.
        // One realtime socket for the whole signed-in session, owned by the
        // shell rather than by whichever screen happens to want freshness.
        //
        // This is what makes chat behave: a message, a tick or "online" has to
        // arrive while the user is on Home, and the other side has to see them
        // as online for as long as the app is in front of them — not only while
        // the inbox is the visible tab. The task dies with the scene going to
        // the background, so a phone in a pocket holds no stream.
        .task(id: scenePhase == .active) {
            guard scenePhase == .active else { return }
            inbox.attach()
            CallController.shared.attach()
            LiveSession.shared.attach()
            await LiveFeed.shared.hold()
        }
        .onChange(of: inbox.openRequest) { request in
            guard request != nil else { return }
            people.clear()
            go(.inbox)
        }
        .onChange(of: SupportRouter.shared.pendingTicketId) { id in
            guard id > 0 else { return }
            people.clear()
            go(.profile)
        }
        .onChange(of: RolesRouter.shared.pending) { signal in
            guard signal != 0 else { return }
            people.clear()
            go(.profile)
        }
        // Tapping your own handle in the feed is a request for your profile,
        // not a read-only copy of it.
        .onChange(of: people.stack) { stack in
            guard let id = stack.last, id == myId else { return }
            people.clear()
            go(.profile)
        }
    }

    /// A public profile is a light surface whichever tab it covers, so the
    /// status bar has to follow it rather than the tab underneath.
    private func statusBarLight(overProfile: Bool) -> Bool? {
        if overProfile { return true }
        if tab == .home || tab == .party { return homeImmersive ? false : true }
        if tab == .profile { return profileImmersive ? nil : true }
        return tab.cinematic ? false : nil
    }

    private func keep(_ t: MainTab) -> Bool {
        tab == t || (device.pinHomeOffTab && visited.contains(t))
    }

    private func go(_ next: MainTab) {
        people.clear()
        guard tab != next else { return }
        inboxImmersive = false
        profileImmersive = false
        feedImmersive = false
        visited.insert(next)
        stored = next.rawValue
    }

    @ViewBuilder
    private func alive<V: View>(_ t: MainTab, shown: Bool? = nil, @ViewBuilder content: () -> V) -> some View {
        let on = shown ?? (tab == t)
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

    private let navOn = Color(rgb: 0xB44CFF)
    private let navOff = Color(rgb: 0x3A3A42)

    var body: some View {
        VStack(spacing: 0) {
            Color(rgb: 0xEDEDF3).frame(height: 1)
            HStack {
                nav(.home, Copy.t(.tabLive)) { LiveNavGlyph(on: tab == .home, side: 28 * scale) }
                nav(.party, Copy.t(.tabPartyNav)) { PartyNavGlyph(on: tab == .party, side: 28 * scale) }
                nav(.feed, Copy.t(.tabMoments)) { MomentsNavGlyph(on: tab == .feed, side: 28 * scale) }
                nav(.inbox, Copy.t(.tabMessage), badge: inboxUnread) { MessageNavGlyph(on: tab == .inbox, side: 28 * scale) }
                nav(.profile, Copy.t(.tabMe)) { MeNavGlyph(on: tab == .profile, side: 28 * scale) }
            }
            .frame(height: 66 * scale)
            .padding(.horizontal, 4 * scale)
            .padding(.top, 6 * scale)
            .padding(.bottom, 4 * scale)
            Color.clear.frame(height: insets.bottom)
        }
        .background(Color.white)
    }

    private func tabTint(_ on: Bool) -> Color { on ? navOn : navOff }

    private func nav<G: View>(_ item: MainTab, _ label: String, badge: Int = 0, @ViewBuilder glyph: () -> G) -> some View {
        let on = tab == item
        let tint = tabTint(on)
        return Button(action: { onTab(item) }) {
            VStack(spacing: 2 * scale) {
                ZStack(alignment: .topTrailing) {
                    glyph()
                    if badge > 0 {
                        Text(badge > 9 ? "9+" : "\(badge)")
                            .font(.system(size: 8 * scale, weight: .bold))
                            .foregroundColor(.white)
                            .frame(width: 14 * scale, height: 14 * scale)
                            .background(Color(rgb: 0xFF4D6A))
                            .clipShape(Capsule())
                            .offset(x: 6 * scale, y: -4 * scale)
                    }
                }
                AppText(label, style: Type.labelBold, color: tint, sizeOverride: 11)
            }
            .frame(minWidth: 60, minHeight: 54)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }
}

struct LiveGoFab: View {
    var party: Bool = false
    var onClick: () -> Void
    @Environment(\.uiScale) private var scale

    var body: some View {
        Button(action: onClick) {
            HStack(spacing: 6 * scale) {
                Image(systemName: "video.fill")
                    .font(.system(size: 14 * scale, weight: .semibold))
                    .foregroundColor(.white)
                AppText(Copy.t(party ? .partyFab : .liveBadge), style: Type.labelBold, color: .white, sizeOverride: 13)
            }
            .padding(.leading, 14 * scale)
            .padding(.trailing, 16 * scale)
            .padding(.vertical, 11 * scale)
            .background(
                LinearGradient(
                    colors: party
                        ? [Color(rgb: 0xFFC44D), Color(rgb: 0xF59E0B), Color(rgb: 0xE08A14)]
                        : [Color(rgb: 0x8B5CF6), Color(rgb: 0x6D28D9)],
                    startPoint: .leading,
                    endPoint: .trailing
                )
            )
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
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

private func navTint(_ on: Bool) -> Color { on ? Color(rgb: 0xB44CFF) : Color(rgb: 0x3A3A42) }

struct LiveNavGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint = navTint(on)
        VectorCanvas(
            [
                .box(3, 5.5, 18, 12.5, 2.4, .stroke(tint, 1.7)),
                .data("M10 9.2l5.2 2.6-5.2 2.6z", .fill(tint)),
                .data("M9 19.4h6", .stroke(tint, 1.7)),
            ],
            viewport: 24,
            side: side
        )
    }
}

struct PartyNavGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint = navTint(on)
        let horn = "M3.6 9.2L14.4 5.4v13.2L3.6 14.8z"
        let handle = "M7.6 14.6l-1.8 5.6h2.6l1.6-5.6z"
        VectorCanvas(
            on
                ? [
                    .data(horn, .fill(tint)),
                    .box(2.2, 9.2, 2.4, 5.6, 1.2, .fill(tint)),
                    .data(handle, .fill(tint)),
                    .data("M16.6 8.2c1.5 1.2 1.5 6.4 0 7.6", .stroke(tint, 1.7)),
                    .data("M18.8 6.4c2.3 1.8 2.3 9.4 0 11.2", .stroke(tint, 1.7)),
                    .data("M21 4.8c3.1 2.4 3.1 12 0 14.4", .stroke(tint, 1.7)),
                ]
                : [
                    .data(horn, .stroke(tint, 1.65)),
                    .box(2.2, 9.2, 2.4, 5.6, 1.2, .stroke(tint, 1.65)),
                    .data(handle, .stroke(tint, 1.65)),
                    .data("M16.6 8.2c1.5 1.2 1.5 6.4 0 7.6", .stroke(tint, 1.55)),
                    .data("M18.8 6.4c2.3 1.8 2.3 9.4 0 11.2", .stroke(tint, 1.55)),
                ],
            viewport: 24,
            side: side
        )
    }
}

struct MomentsNavGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint = navTint(on)
        VectorCanvas(
            [
                .circle(12, 12, 8.2, .stroke(tint, 1.7)),
                .data("M12 12l4.2-4.2M12 12l-1.6 5", .stroke(tint, 1.7)),
                .circle(12, 12, 1.3, .fill(tint)),
            ],
            viewport: 24,
            side: side
        )
    }
}

struct MessageNavGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint = navTint(on)
        let body = "M4.4 6.2h15.2c1.3 0 2.4 1.1 2.4 2.4v8c0 1.3-1.1 2.4-2.4 2.4H10.2L4.4 21.6V8.6c0-1.3 1.1-2.4 2.4-2.4z"
        VectorCanvas(
            on ? [.data(body, .fill(tint))] : [.data(body, .stroke(tint, 1.7))],
            viewport: 24,
            side: side
        )
    }
}

struct MeNavGlyph: View {
    let on: Bool
    var side: CGFloat = 24
    var body: some View {
        let tint = navTint(on)
        VectorCanvas(
            [
                .circle(12, 8, 3.2, .stroke(tint, 1.7)),
                .data("M5.5 19.2c.6-3.4 3.2-5.2 6.5-5.2s5.9 1.8 6.5 5.2", .stroke(tint, 1.7)),
            ],
            viewport: 24,
            side: side
        )
    }
}
