import SwiftUI
import UIKit

struct ProfileView: View {
    let device: DeviceClass
    var onImmersive: (Bool) -> Void = { _ in }

    @Environment(\.brand) private var brand
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.feedBottomReserve) private var reserve
    @EnvironmentObject private var session: SessionManager
    @StateObject private var store = ProfileStore.shared
    @ObservedObject private var mine = MyPosts.shared

    @State private var filter: ProfileFilter = .posts
    @State private var sort: ProfileSort = .latest
    @State private var statusSheet = false
    /// Camera or gallery for the profile picture.
    @State private var photoSheet = false
    @State private var pictureOpen = false
    @State private var toast = ""
    @State private var drawer = false
    @State private var accountSheet = false
    @State private var boundUserId = ""
    @State private var route: ProfileRoute = .home
    @State private var statsKind: ProfileStatsKind = .following
    @State private var helpTicketId: Int64 = 0
    @ObservedObject private var supportRouter = SupportRouter.shared
    /// Role request to land on inside the Roles surface; 0 = roles home.
    @State private var roleRequestId: Int64 = 0
    @ObservedObject private var rolesRouter = RolesRouter.shared
    /// A grid cell opened full-screen.
    @State private var viewing: PostData?
    /// Long-pressed cell: the author's own edit / delete actions.
    @State private var acting: PostData?
    /// The post whose caption and audience are being edited.
    @State private var editing: PostData?

    private var handle: String { "@\(store.snapshot.username)" }

    private var immersive: Bool {
        drawer || route != .home || statusSheet || photoSheet || pictureOpen || accountSheet
            || viewing != nil || acting != nil || editing != nil
    }

    private var signedInID: String {
        if case let .signedIn(user, _) = session.state { return user.id }
        return ""
    }

    private var posts: [ProfilePost] {
        let raw: [ProfilePost]
        switch filter {
        case .posts: raw = mine.items.filter { !$0.isPrivate }
        case .locked: raw = mine.items.filter { $0.isPrivate }
        default: raw = []
        }
        return sort == .popular ? raw.sorted { $0.rank > $1.rank } : raw
    }

    var body: some View {
        ZStack {
        ScrollView(showsIndicators: false) {
            header
                .padding(.bottom, reserve + 12 * scale)
        }
        .background(
            LinearGradient(
                colors: [Color(rgb: 0xFFEAF4), Color(rgb: 0xFFF6FB), .white],
                startPoint: .top,
                endPoint: .bottom
            )
            .ignoresSafeArea()
        )

            if drawer {
                ProfileDrawer(
                    store: store,
                    onClose: { drawer = false },
                    onSettings: { drawer = false; route = .settings },
                    onHelp: { drawer = false; helpTicketId = 0; route = .help },
                    onReport: { drawer = false; route = .report },
                    onTerms: { drawer = false; route = .terms },
                    onRoles: { drawer = false; roleRequestId = 0; route = .roles },
                    onRewards: { drawer = false; route = .rewards },
                    onLogout: {
                        drawer = false
                        Xani.session.signOut()
                    }
                )
                .transition(.opacity)
                .zIndex(20)
            }

            switch route {
            case .edit:
                ProfileEditView(store: store, onBack: { route = .home })
                .transition(.move(edge: .trailing))
                .zIndex(30)
            case .settings:
                ProfileSettingsView(
                    onBack: { route = .home },
                    onLogout: { Xani.session.signOut() },
                    onPassword: { route = .password },
                    onSwitchAccounts: { accountSheet = true },
                    onHelp: { helpTicketId = 0; route = .help },
                    onTerms: { route = .terms },
                    passwordLoginActive: Xani.session.lastKnownUser?.passwordLoginActive == true
                )
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .password:
                ProfilePasswordView(onBack: { route = .settings })
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .stats:
                ProfileStatsView(store: store, kind: statsKind, onBack: { route = .home })
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .visits:
                ProfileVisitsView(store: store, onBack: { route = .home })
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .help:
                HelpCentreView(
                    onBack: { route = .home; helpTicketId = 0 },
                    start: helpTicketId > 0 ? .ticket(helpTicketId) : .home
                )
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .report:
                HelpCentreView(onBack: { route = .home }, start: .report)
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .terms:
                TermsPoliciesView(onBack: { route = .home })
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .roles:
                RolesView(onBack: { route = .home; roleRequestId = 0 }, startRequestId: roleRequestId)
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .rewards:
                MyRewardsView(onBack: { route = .home })
                    .transition(.move(edge: .trailing))
                    .zIndex(30)
            case .home:
                EmptyView()
            }

            if statusSheet {
                ProfileStatusSheet(
                    displayName: store.snapshot.displayName,
                    initial: store.snapshot.status,
                    onClose: { statusSheet = false }
                )
                .transition(.move(edge: .trailing))
                .zIndex(40)
            }

            if photoSheet {
                AvatarPickerSheet(onClose: { photoSheet = false })
                    .transition(.opacity)
                    .zIndex(42)
            }

            if pictureOpen {
                MyPicturePane(handle: handle, onClose: { pictureOpen = false })
                    .transition(.opacity)
                    .zIndex(43)
            }

            if let raw = viewing {
                PostViewerView(initial: raw, onClose: { viewing = nil })
                    .transition(.opacity)
                    .zIndex(45)
            }

            if let raw = acting {
                ProfilePostActionsSheet(
                    post: raw,
                    onEdit: { editing = raw },
                    onDeleted: {
                        // The grid drops the cell from the post bus; close
                        // anything still pointing at it.
                        acting = nil
                        if viewing?.id == raw.id { viewing = nil }
                    },
                    onClose: { acting = nil }
                )
                .zIndex(46)
            }

            if let raw = editing {
                ProfilePostEditSheet(post: raw, onClose: { editing = nil })
                    .transition(.move(edge: .trailing))
                    .zIndex(47)
            }

            if accountSheet {
                AccountSwitcherSheet(
                    onClose: { accountSheet = false },
                    onCreateAccount: {
                        accountSheet = false
                        Xani.session.beginAddAccount(startSignup: true)
                    },
                    onAddAccount: {
                        accountSheet = false
                        Xani.session.beginAddAccount(startSignup: false)
                    }
                )
                .transition(.opacity)
                .zIndex(48)
            }

            if !toast.isEmpty {
                AppText(toast, style: Type.labelBold, color: .white, sizeOverride: 13)
                    .padding(.horizontal, 16 * scale)
                    .padding(.vertical, 8 * scale)
                    .background(Color.black.opacity(0.9))
                    .clipShape(Capsule())
                    .padding(.bottom, reserve + 24 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                    .zIndex(50)
                    .transition(.opacity)
            }
        }
        .animation(.easeInOut(duration: 0.28), value: route)
        .animation(.easeInOut(duration: 0.28), value: statusSheet)
        .animation(.easeOut(duration: 0.18), value: toast)
        .animation(.easeOut(duration: 0.2), value: viewing?.id)
        .onAppear { syncAccount() }
        .onChange(of: session.state) { _ in syncAccount() }
        // Live profile and balance updates, held only while this screen is on screen.
        // Keyed on the account, not the session: a silent token renew must not drop
        // the stream.
        .task(id: signedInID) {
            guard !signedInID.isEmpty else { return }
            await store.observeLive()
        }
        .onChange(of: drawer) { _ in onImmersive(immersive) }
        .onChange(of: route) { _ in onImmersive(immersive) }
        .onChange(of: statusSheet) { _ in onImmersive(immersive) }
        .onChange(of: photoSheet) { _ in onImmersive(immersive) }
        .onChange(of: viewing?.id) { _ in onImmersive(immersive) }
        .onChange(of: acting?.id) { _ in onImmersive(immersive) }
        .onChange(of: editing?.id) { _ in onImmersive(immersive) }
        .onChange(of: accountSheet) { _ in onImmersive(immersive) }
        .onChange(of: supportRouter.pendingTicketId) { id in
            guard id > 0 else { return }
            let ticket = supportRouter.consume()
            guard ticket > 0 else { return }
            drawer = false
            accountSheet = false
            helpTicketId = ticket
            route = .help
        }
        .onChange(of: rolesRouter.pending) { _ in openPendingRole() }
        .onAppear { openPendingRole() }
        // A post can go away while the app is showing it — deleted here, or on
        // the user's other device. Close whatever is pointing at it rather than
        // leave a viewer playing a post that no longer exists.
        .onChange(of: mine.raw.count) { _ in
            if let v = viewing, mine.raw[v.id] == nil { viewing = nil }
            if let a = acting, mine.raw[a.id] == nil { acting = nil }
            if let e = editing, mine.raw[e.id] == nil { editing = nil }
        }
        .onChange(of: toast) { text in
            guard !text.isEmpty else { return }
            DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) { toast = "" }
        }
        // Saves are optimistic, so the only thing left to say is when one was refused.
        .onChange(of: store.notice) { notice in
            guard let notice else { return }
            switch notice {
            case .usernameLocked(let days):
                toast = Copy.t(.profileUsernameAgainIn, ["n": "\(days)"])
            case .usernameTaken(let username):
                toast = Copy.t(.profileUsernameTaken, ["u": username])
            case .saveFailed:
                toast = Copy.t(.profileSaveFailed)
            }
            store.notice = nil
        }
        .onChange(of: session.switchError) { err in
            guard !err.isEmpty else { return }
            toast = err
            session.clearSwitchError()
        }
    }

    /// Push tap or inbox notice asked for the Roles surface. Consumes the signal
    /// so a later re-mount of this tab does not reopen it.
    private func openPendingRole() {
        guard rolesRouter.pending != 0 else { return }
        let request = rolesRouter.consume()
        drawer = false
        accountSheet = false
        roleRequestId = request
        route = .roles
    }

    private func syncAccount() {
        switch session.state {
        case .signedIn(let user, _):
            // Account switch: clear the previous account's surfaces before binding
            // the new one so coins, grid and avatar never flash the wrong person.
            if !boundUserId.isEmpty && boundUserId != user.id {
                AvatarStore.shared.signedOut()
                InboxController.shared.signedOut()
                PersonRouter.shared.clear()
                store.signedOut()
            }
            boundUserId = user.id
            store.signedIn(user: user)
            mine.bind(Int64(user.id) ?? 0)
            // Rebind inbox after a switch (attach is otherwise scene-phase only).
            InboxController.shared.attach()
        case .signedOut:
            boundUserId = ""
            store.signedOut()
            mine.signedOut()
            PersonRouter.shared.clear()
            AvatarStore.shared.signedOut()
            InboxController.shared.signedOut()
        default: break
        }
    }

    private var header: some View {
        let snap = store.snapshot
        let uid = Xani.currentUserId
        let flag = isoFlag(countryIso)
        return VStack(spacing: 12 * scale) {
            HStack(spacing: 12 * scale) {
                MyAvatar(size: 64, onPick: { photoSheet = true }, onHold: { pictureOpen = true })
                VStack(alignment: .leading, spacing: 4 * scale) {
                    Button(action: { route = .edit }) {
                        VStack(alignment: .leading, spacing: 4 * scale) {
                            AppText(snap.displayName.isEmpty ? handle : snap.displayName, style: Type.labelBold, color: Color(rgb: 0x1A1A1A), sizeOverride: 18, lineLimit: 1)
                            HStack(spacing: 6 * scale) {
                                if !flag.isEmpty {
                                    AppText(flag, style: Type.label, sizeOverride: 14)
                                }
                                genderChip(snap.gender)
                                if snap.verified {
                                    VectorCanvas(
                                        [
                                            .circle(5.5, 5.5, 5.5, .fill(Color(rgb: 0x7C3AED))),
                                            .data("M3 5.5l1.8 1.8 3.2-3.6", .stroke(.white, 1.5)),
                                        ],
                                        viewport: 11,
                                        side: 14 * scale
                                    )
                                }
                            }
                        }
                    }
                    .buttonStyle(.plain)
                    Button(action: {
                        UIPasteboard.general.string = "\(uid)"
                        toast = Copy.t(.profileCopied)
                    }) {
                        HStack(spacing: 4 * scale) {
                            AppText("ID: \(uid)", style: Type.caption, color: Color(rgb: 0x8A8A9A), sizeOverride: 12)
                            Image(systemName: "square.on.square")
                                .font(.system(size: 11 * scale, weight: .medium))
                                .foregroundColor(Color(rgb: 0x8A8A9A))
                        }
                    }
                    .buttonStyle(.plain)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                Button(action: { route = .edit }) {
                    Image(systemName: "chevron.right")
                        .font(.system(size: 14 * scale, weight: .semibold))
                        .foregroundColor(Color(rgb: 0xB0B0BE))
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 16 * scale)
            .padding(.top, insets.top + 10 * scale)

            HStack {
                meStat(snap.friends, Copy.t(.profileFriends))
                meStat(snap.following, Copy.t(.profileFollow)) { statsKind = .following; route = .stats }
                meStat(snap.followers, Copy.t(.profileFollowers)) { statsKind = .followers; route = .stats }
                meStat(snap.profileViews, Copy.t(.profileVisitors)) { route = .visits }
            }
            .padding(.horizontal, 8 * scale)

            VStack(spacing: 12 * scale) {
                HStack(spacing: 10 * scale) {
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                        .fill(Color.white.opacity(0.2))
                        .frame(width: 36 * scale, height: 36 * scale)
                        .overlay(
                            VectorCanvas([.data("M7.6 4.4h8.8L20 9.6 12 20.4 4 9.6z", .fill(Color(rgb: 0xE8C36A)))], viewport: 24, side: 20 * scale)
                        )
                    VStack(alignment: .leading, spacing: 2 * scale) {
                        AppText(Copy.t(.storeKindVip), style: Type.labelBold, color: .white, sizeOverride: 15)
                        AppText(Copy.t(.profileVipSub), style: Type.caption, color: Color.white.opacity(0.78), sizeOverride: 11, lineLimit: 1)
                    }
                    Spacer(minLength: 8 * scale)
                    Button(action: { route = .settings }) {
                        AppText(Copy.t(.profileActivate), style: Type.labelBold, color: .white, sizeOverride: 12)
                            .padding(.horizontal, 14 * scale)
                            .padding(.vertical, 7 * scale)
                            .background(LinearGradient(colors: [Color(rgb: 0xF6C453), Color(rgb: 0xE08A14)], startPoint: .leading, endPoint: .trailing))
                            .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }
                .padding(14 * scale)
                .background(LinearGradient(colors: [Color(rgb: 0x5C3D16), Color(rgb: 0x8A5A1A), Color(rgb: 0xC9A227)], startPoint: .leading, endPoint: .trailing))
                .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
                .shadow(color: Color.black.opacity(0.08), radius: 8 * scale, y: 3 * scale)

                HStack(spacing: 10 * scale) {
                    walletCard(amount: snap.coins, action: Copy.t(.profileRecharge), wash: [Color(rgb: 0xFFF6E0), Color(rgb: 0xFFE7B8)], actionColors: [Color(rgb: 0xFBBF24), Color(rgb: 0xF59E0B)], coin: true) {
                        route = .settings
                    }
                    walletCard(amount: snap.diamonds, action: Copy.t(.balanceWithdraw), wash: [Color(rgb: 0xF3E8FF), Color(rgb: 0xE9D5FF)], actionColors: [Color(rgb: 0xC084FC), Color(rgb: 0x7C3AED)], coin: false) {
                        route = .settings
                    }
                }

                Button(action: { route = .settings }) {
                    ZStack {
                        LinearGradient(colors: [Color(rgb: 0x1A1208), Color(rgb: 0x3D2A12), Color(rgb: 0x1A1208)], startPoint: .leading, endPoint: .trailing)
                        HStack {
                            ProfileCoin(side: 22 * scale)
                            Spacer()
                            ProfileCoin(side: 22 * scale)
                        }
                        .padding(.horizontal, 12 * scale)
                        AppText(Copy.t(.profileInviteBanner), style: Type.labelBold, color: Color(rgb: 0xE8C36A), alignment: .center, sizeOverride: 16)
                            .padding(.horizontal, 48 * scale)
                    }
                    .frame(maxWidth: .infinity)
                    .frame(height: 72 * scale)
                    .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
                    .shadow(color: Color.black.opacity(0.08), radius: 8 * scale, y: 3 * scale)
                }
                .buttonStyle(.plain)

                gridCard {
                    HStack(spacing: 0) {
                        gridIcon(Copy.t(.rewardsTitle), [Color(rgb: 0xFFC44D), Color(rgb: 0xFF9A1F)], "calendar") { route = .rewards }
                        gridIcon(Copy.t(.profileUserLevel), [Color(rgb: 0xFF7EB8), Color(rgb: 0xFF4F9C)], "diamond.fill") { route = .rewards }
                        gridIcon(Copy.t(.profileFans), [Color(rgb: 0xFF8EC4), Color(rgb: 0xFF5AAA)], "heart.fill") { statsKind = .followers; route = .stats }
                        gridIcon(Copy.t(.storeMall), [Color(rgb: 0x6CB0FF), Color(rgb: 0x3B7CFF)], "gamecontroller.fill") { route = .settings }
                    }
                    HStack(spacing: 0) {
                        gridIcon(Copy.t(.storeMyProps), [Color(rgb: 0xD4A4FF), Color(rgb: 0xA855F7)], "bag.fill") { route = .settings }
                        gridIcon(Copy.t(.profileShare), [Color(rgb: 0x5EEAF6), Color(rgb: 0x22C3E8)], "bag.fill") { route = .settings }
                        gridIcon(Copy.t(.profileLiveCenter), [Color(rgb: 0xE9A4FF), Color(rgb: 0xC084FC)], "person.fill") { route = .settings }
                        gridIcon(Copy.t(.rolesTitle), [Color(rgb: 0xFF8EC4), Color(rgb: 0xFF5AAA)], "flag.fill") { route = .roles }
                    }
                }

                gridCard {
                    let pale = Color(rgb: 0xF6E6F0)
                    HStack(spacing: 0) {
                        gridIcon(Copy.t(.storeKindVip), [pale, pale], "rosette", paleIcon: true) { route = .settings }
                        gridIcon(Copy.t(.rolesTitle), [pale, pale], "shield", paleIcon: true) { route = .roles }
                        gridIcon(Copy.t(.faceTitle), [pale, pale], "face.smiling", paleIcon: true) { route = .settings }
                        gridIcon(Copy.t(.profileHelpCentre), [pale, pale], "questionmark", paleIcon: true) { helpTicketId = 0; route = .help }
                    }
                    HStack(spacing: 0) {
                        gridIcon(Copy.t(.profileIncome), [pale, pale], "headphones", paleIcon: true) { route = .rewards }
                        gridIcon(Copy.t(.profileMedal), [pale, pale], "hexagon", paleIcon: true) { route = .settings }
                        gridIcon(Copy.t(.profileReportProblem), [pale, pale], "person.badge.plus", paleIcon: true) { route = .report }
                        gridIcon(Copy.t(.profileSettings), [pale, pale], "desktopcomputer", paleIcon: true) { route = .settings }
                    }
                }
            }
            .padding(.horizontal, 14 * scale)
        }
    }

    private func meStat(_ value: String, _ label: String, action: (() -> Void)? = nil) -> some View {
        Button(action: { action?() }) {
            VStack(spacing: 4 * scale) {
                AppText(value, style: Type.labelBold, color: Color(rgb: 0x5C5C6A), sizeOverride: 20)
                AppText(label, style: Type.caption, color: Color(rgb: 0x8A8A9A), sizeOverride: 11)
            }
            .frame(maxWidth: .infinity)
        }
        .buttonStyle(.plain)
        .disabled(action == nil)
    }

    private var countryIso: String {
        if !store.snapshot.countryIso.isEmpty { return store.snapshot.countryIso }
        if case let .signedIn(user, _) = session.state { return user.country?.iso2 ?? "" }
        return ""
    }

    @ViewBuilder
    private func genderChip(_ gender: ProfileGender) -> some View {
        switch gender {
        case .male:
            genderMark("♂", Color(rgb: 0x2563EB))
        case .female:
            genderMark("♀", Color(rgb: 0xEC4899))
        case .preferNot:
            EmptyView()
        }
    }

    private func genderMark(_ mark: String, _ tint: Color) -> some View {
        AppText(mark, style: Type.labelBold, color: tint, sizeOverride: 11)
            .padding(.horizontal, 6 * scale)
            .padding(.vertical, 2 * scale)
            .background(tint.opacity(0.12))
            .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
    }

    private func walletCard(amount: String, action: String, wash: [Color], actionColors: [Color], coin: Bool, tap: @escaping () -> Void) -> some View {
        Button(action: tap) {
            VStack(alignment: .leading, spacing: 8 * scale) {
                HStack {
                    if coin {
                        ProfileCoin(side: 28 * scale)
                    } else {
                        ReceiveDiamond(side: 28 * scale)
                    }
                    Spacer()
                    AppText(action, style: Type.labelBold, color: .white, sizeOverride: 11)
                        .padding(.horizontal, 10 * scale)
                        .padding(.vertical, 5 * scale)
                        .background(LinearGradient(colors: actionColors, startPoint: .leading, endPoint: .trailing))
                        .clipShape(Capsule())
                }
                AppText(amount, style: Type.labelBold, color: Color(rgb: 0x1A1A1A), sizeOverride: 18)
            }
            .padding(12 * scale)
            .frame(maxWidth: .infinity, minHeight: 92 * scale, alignment: .topLeading)
            .background(LinearGradient(colors: wash, startPoint: .topLeading, endPoint: .bottomTrailing))
            .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
            .shadow(color: Color.black.opacity(0.06), radius: 8 * scale, y: 3 * scale)
        }
        .buttonStyle(.plain)
    }

    private func gridCard<V: View>(@ViewBuilder content: () -> V) -> some View {
        VStack(spacing: 0) {
            content()
        }
        .background(Color.white)
        .clipShape(RoundedRectangle(cornerRadius: 18 * scale, style: .continuous))
        .shadow(color: Color.black.opacity(0.06), radius: 8 * scale, y: 3 * scale)
    }

    private func gridIcon(_ label: String, _ colors: [Color], _ symbol: String, paleIcon: Bool = false, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            VStack(spacing: 6 * scale) {
                RoundedRectangle(cornerRadius: 16 * scale, style: .continuous)
                    .fill(LinearGradient(colors: colors, startPoint: .top, endPoint: .bottom))
                    .frame(width: 52 * scale, height: 52 * scale)
                    .overlay(
                        Image(systemName: symbol)
                            .font(.system(size: 20 * scale, weight: paleIcon ? .medium : .semibold))
                            .foregroundColor(paleIcon ? Color(rgb: 0x5A4E68) : .white)
                    )
                AppText(label, style: Type.caption, color: Color(rgb: 0x6B6278), sizeOverride: 11, lineLimit: 1)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 10 * scale)
        }
        .buttonStyle(.plain)
    }

    /// ISO-3166 alpha-2 → regional-indicator flag. Empty when the account has none.
    private func isoFlag(_ iso: String) -> String {
        let code = iso.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        guard code.utf8.count == 2 else { return "" }
        let bytes = Array(code.utf8)
        guard let a = bytes.first, let b = bytes.last, (65...90).contains(a), (65...90).contains(b),
              let s1 = Unicode.Scalar(0x1F1E6 + UInt32(a - 65)),
              let s2 = Unicode.Scalar(0x1F1E6 + UInt32(b - 65)) else { return "" }
        return String(String.UnicodeScalarView([s1, s2]))
    }

    /// One grid tile: thumbnail over the author gradient (the gradient is what a
    /// text post or a still-processing upload shows); like count bottom-left.
    private func postCell(_ post: ProfilePost) -> some View {
        ZStack(alignment: .bottomLeading) {
            Rectangle().fill(Color(rgb: post.color))
            if let u = post.thumbURL {
                RemoteImage(url: u, contentMode: .fill, fallback: .clear)
            } else if post.kind == "text", !post.caption.isEmpty {
                AppText(post.caption, style: Type.labelBold, color: .white, alignment: .center, lineLimit: 6, sizeOverride: 11)
                    .padding(8 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            if post.state == "processing" || post.state == "failed" {
                AppText(Copy.t(post.state == "processing" ? .homePosting : .homeFailed), style: Type.labelBold, color: .white, sizeOverride: 10)
                    .padding(.horizontal, 8 * scale)
                    .padding(.vertical, 4 * scale)
                    .background(Color.black.opacity(0.55))
                    .clipShape(RoundedRectangle(cornerRadius: 8 * scale, style: .continuous))
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            HStack(spacing: 3 * scale) {
                VectorCanvas(
                    [.data("M12 20.2C6.4 15.6 3.8 12.9 3.8 9.4C3.8 6.9 5.7 5.1 8.1 5.1C9.6 5.1 11 5.9 12 7.3C13 5.9 14.4 5.1 15.9 5.1C18.3 5.1 20.2 6.9 20.2 9.4C20.2 12.9 17.6 15.6 12 20.2Z", .fill(.white))],
                    viewport: 24,
                    side: 10 * scale
                )
                AppText(post.likes, style: Type.labelBold, color: .white, sizeOverride: 10)
            }
            .padding(4 * scale)
            if post.kind == "video", post.durationMs > 0 {
                AppText(String(format: "%d:%02d", post.durationMs / 60000, (post.durationMs / 1000) % 60), style: Type.labelBold, color: .white, sizeOverride: 9)
                    .padding(4 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing)
            }
            if post.isPrivate {
                VectorCanvas(
                    [
                        .box(7, 11, 10, 9, 1.8, .stroke(.white, 1.6)),
                        .data("M9.2 11V8.4C9.2 6.9 10.4 5.6 12 5.6C13.6 5.6 14.8 6.9 14.8 8.4V11", .stroke(.white, 1.6)),
                    ],
                    viewport: 24,
                    side: 12 * scale
                )
                .padding(4 * scale)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
            }
            if post.isRestricted {
                AppText(Copy.t(.profileRestricted), style: Type.labelBold, color: .white, sizeOverride: 8)
                    .padding(.horizontal, 5 * scale)
                    .padding(.vertical, 2 * scale)
                    .background(Color.black.opacity(0.62))
                    .clipShape(RoundedRectangle(cornerRadius: 6 * scale, style: .continuous))
                    .padding(4 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            }
        }
        .clipped()
    }

    private func stat(_ value: String, _ label: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            VStack(spacing: 2 * scale) {
                AppText(value, style: Type.labelBold, color: ProfileTokens.text, sizeOverride: 18)
                AppText("\(label) ›", style: Type.caption, color: ProfileTokens.accentDeep, sizeOverride: 11)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 10 * scale)
        }
        .buttonStyle(.plain)
    }

    private func wallet(_ icon: String, _ value: String, _ label: String) -> some View {
        VStack(spacing: 2 * scale) {
            Text(icon).font(.system(size: 18 * scale))
            AppText(value, style: Type.labelBold, color: ProfileTokens.text, sizeOverride: 14)
            AppText(label, style: Type.caption, color: ProfileTokens.sub, sizeOverride: 10)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 10 * scale)
        .background(ProfileTokens.bg2)
        .overlay(
            RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                .stroke(ProfileTokens.border, lineWidth: 1 * scale)
        )
        .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
    }

    private func pill(_ title: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            AppText(title, style: Type.labelBold, color: ProfileTokens.text, sizeOverride: 13)
                .frame(maxWidth: .infinity)
                .frame(height: 38 * scale)
                .background(ProfileTokens.bg2)
                .overlay(
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                        .stroke(ProfileTokens.borderStrong, lineWidth: 1 * scale)
                )
                .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
        }
        .buttonStyle(PressScaleStyle())
    }

    private func filterTab<G: View>(_ value: ProfileFilter, @ViewBuilder glyph: () -> G) -> some View {
        Button(action: { filter = value }) {
            VStack(spacing: 6 * scale) {
                glyph()
                Rectangle()
                    .fill(filter == value ? ProfileTokens.accent : Color.clear)
                    .frame(height: 2 * scale)
            }
            .frame(maxWidth: .infinity)
            .frame(height: 40 * scale)
        }
        .buttonStyle(PressScaleStyle())
    }

    private func sortChip(_ title: String, _ on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            AppText(title, style: Type.labelBold, color: on ? ProfileTokens.accentDeep : ProfileTokens.sub, sizeOverride: 12)
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 4 * scale)
                .background(on ? ProfileTokens.accentSoft : Color.clear)
                .overlay(Capsule().stroke(on ? ProfileTokens.accent : ProfileTokens.borderStrong, lineWidth: 1 * scale))
                .clipShape(Capsule())
        }
        .buttonStyle(PressScaleStyle())
    }
}

private struct Triangle: Shape {
    func path(in rect: CGRect) -> Path {
        var path = Path()
        path.move(to: CGPoint(x: rect.midX, y: rect.maxY))
        path.addLine(to: CGPoint(x: rect.minX, y: rect.minY))
        path.addLine(to: CGPoint(x: rect.maxX, y: rect.minY))
        path.closeSubpath()
        return path
    }
}

/// Own picture, large — same centred circle as holding anyone else's.
private struct MyPicturePane: View {
    let handle: String
    var onClose: () -> Void
    @Environment(\.uiScale) private var scale
    @State private var grow: CGFloat = 0.82

    var body: some View {
        ZStack {
            Color.black.opacity(0.86).ignoresSafeArea()
            VStack(spacing: 18 * scale) {
                MyAvatar(size: 240)
                    .scaleEffect(grow)
                AppText(handle, style: Type.labelBold, color: .white, sizeOverride: 15)
            }
        }
        .contentShape(Rectangle())
        .onTapGesture { onClose() }
        .onAppear { withAnimation(.easeOut(duration: 0.2)) { grow = 1 } }
    }
}
