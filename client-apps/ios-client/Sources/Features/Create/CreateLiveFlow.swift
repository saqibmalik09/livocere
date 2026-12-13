import SwiftUI
import AVFoundation
import Combine
import UIKit

enum CreateGoLiveKind { case video, party }

final class CreateLiveEntry: ObservableObject {
    static let shared = CreateLiveEntry()
    @Published private(set) var gen = 0
    private(set) var kind: CreateGoLiveKind = .video
    func request(_ kind: CreateGoLiveKind) {
        self.kind = kind
        gen += 1
    }
}

private enum LiveBroadcast { case video, audio }
private enum LiveAudience { case publicRoom, friends, privateRoom }

private struct LiveRoomConfig: Equatable {
    var isVideo: Bool
    var title: String
    var audience: LiveAudience
    var password: String
    var seats: Int
    var hostSeat: Int
    var bannerTint: UInt32
    var frontCamera: Bool
}

private let TitleSuggestions = [
    "Vibing with good music",
    "Late night talk sesh",
    "Let's chat & chill",
    "Gaming with the squad",
    "Q&A — ask me anything",
    "Study with me",
    "Just hanging out",
    "Fan appreciation stream",
]

private let BannerTints: [UInt32] = [0x7C3AED, 0xEC4899, 0x06B6D4, 0xF59E0B, 0x10B981, 0x6366F1]

/// UpdatedFigma Live: lavender setup → seat arrange (audio) → live room.
///
/// Navigation contract (Figma + requested UX): closing the setup returns to
/// the Post camera (onPost), never straight home; ending a live returns to the
/// setup so back/forth toggles cleanly. Only the Post lane closes Create.
struct CreateLiveFlow: View {
    var active: Bool
    var onPost: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @EnvironmentObject private var session: SessionManager
    @ObservedObject private var entry = CreateLiveEntry.shared
    @State private var step = 0
    @State private var rulesOpen = false
    @State private var broadcast = LiveBroadcast.video
    @State private var title = ""
    @State private var audience = LiveAudience.publicRoom
    @State private var password = ""
    @State private var seats: Int? = nil
    @State private var customSeats = ""
    @State private var banner = -1
    @State private var hostSeat = 0
    @State private var frontCam = true
    @State private var suggestions: [String] = Array(TitleSuggestions.shuffled().prefix(5))
    /// What going live earns, for the role/mode the host is about to pick.
    @StateObject private var rewards = LiveRewardModel()

    private var resolvedSeats: Int {
        if seats == -1 {
            return min(45, max(1, Int(customSeats) ?? 0))
        }
        return seats ?? 0
    }

    private var canGoVideo: Bool { broadcast == .video }
    private var canNextAudio: Bool { broadcast == .audio && resolvedSeats > 0 }

    private func config(isVideo: Bool) -> LiveRoomConfig {
        LiveRoomConfig(
            isVideo: isVideo,
            title: title.isEmpty ? Copy.t(.createLiveHint) : title,
            audience: audience,
            password: password,
            seats: isVideo ? 0 : resolvedSeats,
            hostSeat: hostSeat,
            bannerTint: banner >= 0 && banner < BannerTints.count ? BannerTints[banner] : BannerTints[0],
            frontCamera: frontCam
        )
    }

    var body: some View {
        ZStack {
            switch step {
            case 1:
                SeatArrangeView(
                    seatCount: max(1, min(45, resolvedSeats)),
                    hostSeat: $hostSeat,
                    onBack: { withAnimation(.easeInOut(duration: 0.32)) { step = 0 } },
                    // Mic granted before the room opens: publishing without it is silent, not an error.
                    onStart: { CallPermissions.request(video: false) { withAnimation(.easeInOut(duration: 0.32)) { step = 2 } } }
                )
                .transition(.asymmetric(
                    insertion: .move(edge: .trailing).combined(with: .opacity),
                    removal: .move(edge: .leading).combined(with: .opacity)
                ))
            case 2:
                LiveRoomView(
                    active: active,
                    config: config(isVideo: broadcast == .video),
                    onEnd: { withAnimation(.easeInOut(duration: 0.32)) { step = 0 } }
                )
                .transition(.opacity)
            default:
                LiveSetupForm(
                    broadcast: $broadcast,
                    title: $title,
                    suggestions: suggestions,
                    audience: $audience,
                    password: $password,
                    seats: $seats,
                    customSeats: $customSeats,
                    banner: $banner,
                    canGoVideo: canGoVideo,
                    canNextAudio: canNextAudio,
                    rewards: rewards.eligibility,
                    front: frontCam,
                    previewOn: active,
                    onClose: onPost,
                    onFlipCam: { frontCam.toggle() },
                    onGoLive: { gateRules { CallPermissions.request(video: true) { withAnimation(.easeInOut(duration: 0.32)) { step = 2 } } } },
                    onNextSeats: { gateRules { withAnimation(.easeInOut(duration: 0.32)) { step = 1 } } }
                )
                .transition(.asymmetric(
                    insertion: .move(edge: .leading).combined(with: .opacity),
                    removal: .move(edge: .trailing).combined(with: .opacity)
                ))
            }
            if step == 0 && rulesOpen {
                LiveRulesModal(
                    onAgree: {
                        LiveRulesConsent.markAgreed(session.userId)
                        rulesOpen = false
                    },
                    onClose: onPost
                )
                .zIndex(20)
            }
        }
        .animation(.easeInOut(duration: 0.34), value: step)
        .onAppear {
            applyEntryKind()
            if active { rewards.start(isVideo: broadcast == .video, live: false) }
            rulesOpen = !LiveRulesConsent.agreed(session.userId)
        }
        .onChange(of: active) { on in if on && step == 0 { rewards.start(isVideo: broadcast == .video, live: false) } }
        .onChange(of: broadcast) { b in rewards.update(isVideo: b == .video) }
        .onChange(of: session.userId) { id in rulesOpen = !LiveRulesConsent.agreed(id) }
        .onChange(of: entry.gen) { _ in
            applyEntryKind()
            step = 0
        }
    }

    private func applyEntryKind() {
        broadcast = entry.kind == .party ? .audio : .video
    }

    private func gateRules(_ then: @escaping () -> Void) {
        guard LiveRulesConsent.agreed(session.userId) else {
            rulesOpen = true
            return
        }
        then()
    }
}

private struct LiveSetupForm: View {
    @Binding var broadcast: LiveBroadcast
    @Binding var title: String
    var suggestions: [String]
    @Binding var audience: LiveAudience
    @Binding var password: String
    @Binding var seats: Int?
    @Binding var customSeats: String
    @Binding var banner: Int
    var canGoVideo: Bool
    var canNextAudio: Bool
    var rewards: RewardEligibility?
    var front: Bool
    var previewOn: Bool
    var onClose: () -> Void
    var onFlipCam: () -> Void
    var onGoLive: () -> Void
    var onNextSeats: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.brand) private var brand
    @State private var beauty = false
    @State private var moreOpen = false
    @State private var pickCover = false
    @State private var coverImage: UIImage?

    private var isVideo: Bool { broadcast == .video }
    private var shownTitle: String { title.isEmpty ? brand.name : title }
    private let liveCta = [Color(rgb: 0xF472B6), Color(rgb: 0xC026D3), Color(rgb: 0xA855F7)]

    var body: some View {
        ZStack {
            if isVideo {
                CameraPreview(front: front, enabled: previewOn, lens: LensStore.live)
                    .ignoresSafeArea()
            } else {
                PartyLiveBackdrop()
            }
            VStack(spacing: 0) {
                HStack(spacing: 8 * scale) {
                    Spacer(minLength: 0)
                    if isVideo {
                        roundTool(onFlipCam) { CreateIco.flip(.white, side: 18 * scale) }
                    }
                    roundTool({ moreOpen.toggle() }) { CreateIco.dots(.white, side: 16 * scale) }
                    roundTool(onClose) { CreateIco.close(.white, side: 14 * scale) }
                }
                .padding(.horizontal, 14 * scale)
                .padding(.top, insets.top + 8 * scale)

                if isVideo {
                    coverTitleCard
                    Spacer(minLength: 0)
                    if beauty {
                        LensTray(controller: LensStore.live, compact: true, initial: .beauty, beautyOnly: false)
                            .padding(.vertical, 8 * scale)
                            .background(Color.black.opacity(0.46))
                            .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
                    }
                    HStack(spacing: 44 * scale) {
                        Button(action: presentShare) {
                            VStack(spacing: 6 * scale) {
                                CreateIco.nodesShare(.white, side: 26 * scale)
                                AppText(Copy.t(.inboxShare), style: Type.caption, color: .white, sizeOverride: 12)
                            }
                        }
                        .buttonStyle(.plain)
                        VStack(spacing: 6 * scale) {
                            CreateIco.heart(.white, side: 26 * scale)
                            AppText(Copy.t(.createFansClub), style: Type.caption, color: .white, sizeOverride: 12)
                        }
                    }
                    .padding(.bottom, 18 * scale)
                    HStack(spacing: 12 * scale) {
                        Button(action: onGoLive) {
                            AppText(Copy.t(.createGoLive), style: Type.labelBold, color: .white, sizeOverride: 17)
                                .frame(maxWidth: .infinity)
                                .frame(height: 50 * scale)
                                .background(LinearGradient(colors: liveCta, startPoint: .leading, endPoint: .trailing))
                                .clipShape(Capsule())
                        }
                        .buttonStyle(PressScaleStyle(pressedScale: 0.97))
                        .disabled(!canGoVideo)
                        Button(action: { beauty.toggle() }) {
                            CreateIco.wand(.white, side: 22 * scale)
                                .frame(width: 48 * scale, height: 48 * scale)
                                .background(
                                    LinearGradient(
                                        colors: beauty ? liveCta : [Color(rgb: 0xC084FC), Color(rgb: 0xA855F7)],
                                        startPoint: .topLeading,
                                        endPoint: .bottomTrailing
                                    )
                                )
                                .clipShape(Circle())
                        }
                        .buttonStyle(PressScaleStyle(pressedScale: 0.97))
                    }
                    .padding(.horizontal, 28 * scale)
                } else {
                    ScrollView(.vertical, showsIndicators: false) {
                        VStack(alignment: .leading, spacing: 18 * scale) {
                            section(Copy.t(.createBanner))
                            ScrollView(.horizontal, showsIndicators: false) {
                                HStack(spacing: 8 * scale) {
                                    ForEach(Array(BannerTints.enumerated()), id: \.offset) { i, tint in
                                        RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                                            .fill(Color(rgb: tint))
                                            .frame(width: 88 * scale, height: 54 * scale)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                                                    .stroke(banner == i ? Color.white : Color.white.opacity(0.2), lineWidth: banner == i ? 2 : 1)
                                            )
                                            .onTapGesture { banner = i }
                                    }
                                }
                            }
                            section(Copy.t(.createTitleField))
                            TextField("", text: $title)
                                .font(.system(size: 15 * scale, weight: .medium))
                                .foregroundColor(.white)
                                .padding(.horizontal, 14 * scale)
                                .padding(.vertical, 12 * scale)
                                .background(Color.white.opacity(0.12))
                                .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
                            section(Copy.t(.createSpeakerSeats))
                            HStack(spacing: 8 * scale) {
                                ForEach([4, 6, 8, 10, -1], id: \.self) { n in
                                    let on = seats == n
                                    AppText(
                                        n == -1 ? Copy.t(.createCustom) : "\(n)",
                                        style: on ? Type.labelBold : Type.label,
                                        color: .white,
                                        sizeOverride: n == -1 ? 11 : 14
                                    )
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 13 * scale)
                                    .background(on ? Color.white.opacity(0.28) : Color.white.opacity(0.1))
                                    .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
                                    .onTapGesture { seats = n }
                                }
                            }
                        }
                        .padding(.horizontal, 18 * scale)
                        .padding(.top, 14 * scale)
                    }
                    Button(action: onNextSeats) {
                        AppText(Copy.t(.partyStart), style: Type.labelBold, color: .white, sizeOverride: 16)
                            .frame(maxWidth: .infinity)
                            .frame(height: 50 * scale)
                            .background(LinearGradient(colors: liveCta, startPoint: .leading, endPoint: .trailing))
                            .clipShape(Capsule())
                    }
                    .buttonStyle(PressScaleStyle(pressedScale: 0.97))
                    .disabled(!canNextAudio)
                    .padding(.horizontal, 28 * scale)
                    .padding(.vertical, 12 * scale)
                }

                HStack(spacing: 28 * scale) {
                    goLiveTab(Copy.t(.tabPartyNav), on: !isVideo) {
                        beauty = false
                        broadcast = .audio
                    }
                    goLiveTab(Copy.t(.tabLive), on: isVideo) { broadcast = .video }
                }
                .padding(.top, 10 * scale)
                .padding(.bottom, insets.bottom + 6 * scale)
            }

            if moreOpen {
                Color.black.opacity(0.35).ignoresSafeArea().onTapGesture { moreOpen = false }
                VStack(alignment: .leading, spacing: 0) {
                    moreRow(Copy.t(.createAudiencePublic), .publicRoom)
                    moreRow(Copy.t(.createAudienceFriends), .friends)
                }
                .frame(width: 168 * scale)
                .background(Color(rgb: 0x1A1A1A).opacity(0.95))
                .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
                .padding(.top, insets.top + 52 * scale)
                .padding(.trailing, 14 * scale)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
            }
        }
        .onAppear {
            if title.isEmpty { title = String(brand.name.prefix(30)) }
            if isVideo { CallPermissions.request(video: true) {} }
        }
        .onChange(of: isVideo) { v in if v { CallPermissions.request(video: true) {} } }
        .sheet(isPresented: $pickCover) {
            MediaPicker(source: .photoLibrary) { url in
                coverImage = UIImage(contentsOfFile: url.path)
                pickCover = false
            }
        }
    }

    private var coverTitleCard: some View {
        HStack(spacing: 12 * scale) {
            ZStack {
                LinearGradient(colors: [Color(rgb: 0xC084FC), Color(rgb: 0x7C3AED)], startPoint: .topLeading, endPoint: .bottomTrailing)
                if let coverImage {
                    Image(uiImage: coverImage).resizable().scaledToFill()
                } else {
                    VStack(spacing: 2 * scale) {
                        CreateIco.coverGlyph(.white, side: 20 * scale)
                        AppText(Copy.t(.createCoverChip), style: Type.micro, color: .white, sizeOverride: 10)
                    }
                }
            }
            .frame(width: 56 * scale, height: 56 * scale)
            .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
            .onTapGesture { pickCover = true }
            TextField("", text: $title)
                .font(.system(size: 16 * scale, weight: .semibold))
                .foregroundColor(.white)
                .onChange(of: title) { v in
                    if v.count > 30 { title = String(v.prefix(30)) }
                }
            AppText("\(shownTitle.count)/30", style: Type.micro, color: Color.white.opacity(0.55), sizeOverride: 11)
        }
        .padding(10 * scale)
        .background(Color.white.opacity(0.22))
        .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
        .padding(.horizontal, 16 * scale)
    }

    private func presentShare() {
        let text = "Watch me live on \(brand.name)"
        let ac = UIActivityViewController(activityItems: [text], applicationActivities: nil)
        guard let scene = UIApplication.shared.connectedScenes.first as? UIWindowScene,
              let root = scene.windows.first(where: \.isKeyWindow)?.rootViewController else { return }
        var top = root
        while let shown = top.presentedViewController { top = shown }
        top.present(ac, animated: true)
    }

    private func roundTool(_ action: @escaping () -> Void, @ViewBuilder icon: () -> some View) -> some View {
        Button(action: action) {
            icon()
                .frame(width: 36 * scale, height: 36 * scale)
                .background(Color.white.opacity(0.22))
                .clipShape(Circle())
        }
        .buttonStyle(.plain)
    }

    private func goLiveTab(_ label: String, on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            VStack(spacing: 4 * scale) {
                AppText(label, style: on ? Type.labelBold : Type.label, color: on ? .white : Color.white.opacity(0.55), sizeOverride: 15)
                Capsule()
                    .fill(on ? Color(rgb: 0xF472B6) : Color.clear)
                    .frame(width: 18 * scale, height: 3 * scale)
            }
            .padding(.horizontal, 8 * scale)
        }
        .buttonStyle(.plain)
    }

    private func moreRow(_ label: String, _ kind: LiveAudience) -> some View {
        Button(action: { audience = kind; moreOpen = false }) {
            AppText(label, style: audience == kind ? Type.labelBold : Type.label, color: .white, sizeOverride: 14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 10 * scale)
        }
        .buttonStyle(.plain)
    }

    private func section(_ text: String) -> some View {
        AppText(text.uppercased(), style: Type.micro, color: CreateTokens.liveAccent.opacity(0.55), sizeOverride: 11)
    }

    private func chip(_ label: String, on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            AppText(label, style: Type.labelBold, color: on ? .white : CreateTokens.liveSub, sizeOverride: 13)
                .padding(.horizontal, 18 * scale)
                .padding(.vertical, 8 * scale)
                .background(on ? CreateTokens.liveAccent : Color.clear)
                .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private func softHit(_ action: @escaping () -> Void, @ViewBuilder icon: () -> some View) -> some View {
        Button(action: action) {
            icon().frame(width: 40 * scale, height: 40 * scale)
                .background(CreateTokens.liveSoft)
                .clipShape(Circle())
                .overlay(Circle().stroke(CreateTokens.liveAccent.opacity(0.15), lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private func audienceBtn(_ key: LiveAudience, _ label: CopyKey, _ sub: CopyKey) -> some View {
        let on = audience == key
        return Button(action: { audience = key }) {
            VStack(spacing: 4 * scale) {
                AppText(Copy.t(label), style: Type.labelBold, color: on ? .white : CreateTokens.liveChip, sizeOverride: 13)
                AppText(Copy.t(sub), style: Type.micro, color: on ? Color.white.opacity(0.65) : CreateTokens.liveSub.opacity(0.45), sizeOverride: 10)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 12 * scale)
            .background(on ? CreateTokens.liveAccent : Color.white)
            .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 14 * scale, style: .continuous)
                    .stroke(on ? CreateTokens.liveAccent : CreateTokens.liveAccent.opacity(0.15), lineWidth: 1.5)
            )
        }
        .buttonStyle(.plain)
    }
}

private struct SeatArrangeView: View {
    var seatCount: Int
    @Binding var hostSeat: Int
    var onBack: () -> Void
    var onStart: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Button(action: onBack) {
                    CreateIco.chevron(.white, side: 18 * scale).frame(width: 40 * scale, height: 40 * scale)
                }
                .buttonStyle(.plain)
                Spacer()
                VStack(spacing: 2 * scale) {
                    AppText(Copy.t(.createArrangeRoom), style: Type.labelBold, color: .white, sizeOverride: 17)
                    AppText(Copy.t(.createArrangeHint, ["n": "\(seatCount)"]), style: Type.micro, color: Color.white.opacity(0.35), sizeOverride: 12)
                }
                Spacer()
                Color.clear.frame(width: 40 * scale, height: 40 * scale)
            }
            .padding(.horizontal, 18 * scale)
            .padding(.top, insets.top + 10 * scale)

            AudioSeatsGrid(
                total: max(1, min(45, seatCount)),
                light: false,
                hostSeat: hostSeat,
                onTapSeat: { hostSeat = $0 }
            )
            .padding(.horizontal, 12 * scale)
            .padding(.top, 12 * scale)
            .frame(maxHeight: .infinity)

            Button(action: onStart) {
                AppText(Copy.t(.createStartAudioRoom), style: Type.labelBold, color: .white, sizeOverride: 16)
                    .frame(maxWidth: .infinity)
                    .frame(height: 54 * scale)
                    .background(CreateTokens.liveCta)
                    .clipShape(Capsule())
            }
            .buttonStyle(PressScaleStyle(pressedScale: 0.97))
            .padding(.horizontal, 18 * scale)
            .padding(.bottom, insets.bottom + 14 * scale)
        }
        .background(PartyLiveBackdrop())
        .onAppear { hostSeat = 0 }
    }
}

private struct LiveRoomView: View {
    var active: Bool
    var config: LiveRoomConfig
    var onEnd: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    /// Verified seconds from the ledger (see `LiveUi.verifiedMs`), and whether
    /// the server is crediting right now. Never how long this view has existed.
    @State private var elapsed = 0
    @State private var counting = true
    @State private var endCard = false
    // The broadcast itself: the session owns the room, the SFU seat and the
    // camera once it publishes; this screen renders it.
    @ObservedObject private var live = LiveSession.shared
    private var viewers: Int { Int(live.state?.viewers ?? 0) }
    private var micOn: Bool { live.state?.muted != true }
    private var camOn: Bool { live.state?.cameraOff != true }
    private var publishing: Bool { live.state?.phase == .live || live.state?.phase == .reconnecting }
    private var notCountingKey: CopyKey {
        switch live.state?.time?.pauseReason {
        case "mic": return .liveTimeNotCountingMic
        case "camera": return .liveTimeNotCountingCamera
        default: return .liveTimeNotCounting
        }
    }
    @State private var draft = ""
    /// The room's real lines — what every viewer sees too.
    private var messages: [LiveChatData] { live.state?.chat ?? [] }
    private static let chatTints: [Color] = [
        Color(rgb: 0xA78BFA), Color(rgb: 0xF472B6), Color(rgb: 0x34D399),
        Color(rgb: 0x60A5FA), Color(rgb: 0xFBBF24), Color(rgb: 0xF87171),
    ]
    private func chatTint(_ userId: Int64) -> Color { Self.chatTints[Int(userId % Int64(Self.chatTints.count))] }
    private func sendChat() {
        let t = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty else { return }
        LiveSession.shared.sendChat(t)
        draft = ""
    }
    @StateObject private var games = LiveGamesModel()
    @StateObject private var giftOverlay = GiftOverlayModel(roomId: 0)
    @State private var giftSheet = false
    @State private var lensOpen = false
    @State private var exitSheet = false
    /// Next reward on the verified clock, plus the toast when one lands.
    @StateObject private var rewards = LiveRewardModel()

    var body: some View {
        ZStack {
            if config.isVideo && camOn {
                if let host = LiveSession.shared.localView() {
                    // The engine owns the camera while publishing; paint its preview.
                    PlatformView(view: host).ignoresSafeArea()
                } else {
                    CameraPreview(front: config.frontCamera, enabled: active && !publishing, lens: LensStore.live)
                        .ignoresSafeArea()
                }
            } else if !config.isVideo {
                PartyLiveBackdrop()
            } else {
                Color(rgb: 0x0D0D12).ignoresSafeArea()
                CreateIco.cam(Color.white.opacity(0.4), side: 40 * scale, off: true)
            }

            // Chandelier wallpaper is dark, so the HUD stays the white-on-photo variant.
            let light = false
            let pill = light ? Color.white.opacity(0.72) : CreateTokens.livePill
            let pillBorder = light ? CreateTokens.liveBorder : Color.white.opacity(0.14)
            let ink = light ? CreateTokens.liveInk : Color.white
            let sub = light ? CreateTokens.liveSub : Color.white.opacity(0.6)

            VStack(spacing: 0) {
                // Row 1 — host pill (title + clock) · coins · end (X)
                HStack(spacing: 8 * scale) {
                    HStack(spacing: 8 * scale) {
                        Circle()
                            .fill(CreateTokens.liveCta)
                            .frame(width: 34 * scale, height: 34 * scale)
                            .overlay(CreateIco.users(.white, side: 16 * scale))
                        VStack(alignment: .leading, spacing: 1) {
                            AppText(config.title, style: Type.labelBold, color: ink, lineLimit: 1, sizeOverride: 12)
                            HStack(spacing: 4 * scale) {
                                // Amber and still while the server is not crediting:
                                // the host sees the exact number the record holds.
                                if !counting {
                                    Circle().fill(Color(rgb: 0xF59E0B)).frame(width: 6 * scale, height: 6 * scale)
                                }
                                AppText(clock(elapsed), style: Type.micro, color: counting ? sub : Color(rgb: 0xF59E0B), sizeOverride: 10)
                                if !counting {
                                    AppText(Copy.t(notCountingKey), style: Type.micro, color: Color(rgb: 0xF59E0B), lineLimit: 1, sizeOverride: 10)
                                }
                            }
                            if (live.state?.roomId ?? 0) != 0, let line = rewardHudText(rewards.eligibility, verifiedMs: Int64(elapsed) * 1000) {
                                AppText(line, style: Type.micro, color: Color(rgb: 0xD97706), lineLimit: 1, sizeOverride: 10)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        CreateIco.chevron(sub, side: 12 * scale)
                    }
                    .padding(.leading, 5 * scale)
                    .padding(.trailing, 12 * scale)
                    .padding(.vertical, 5 * scale)
                    .background(pill)
                    .clipShape(Capsule())
                    .overlay(Capsule().stroke(pillBorder, lineWidth: 1))

                    HStack(spacing: 4 * scale) {
                        Circle()
                            .fill(Color(rgb: 0xF59E0B))
                            .overlay(Circle().stroke(Color(rgb: 0xD97706), lineWidth: 2 * scale))
                            .frame(width: 12 * scale, height: 12 * scale)
                        AppText(formatCoins(live.state?.roomCoins ?? 0), style: Type.labelBold, color: Color(rgb: 0xD97706), sizeOverride: 12)
                    }
                    .padding(.horizontal, 10 * scale)
                    .padding(.vertical, 6 * scale)
                    .background(pill)
                    .clipShape(Capsule())
                    .overlay(Capsule().stroke(pillBorder, lineWidth: 1))

                    if live.state?.keepOpenAllowed == true {
                        Button(action: { LiveSession.shared.setKeepOpen(!(live.state?.keepOpen == true)) }) {
                            HStack(spacing: 6 * scale) {
                                Circle()
                                    .fill(live.state?.keepOpen == true ? Color(rgb: 0x34D399) : Color(rgb: 0xEF4444))
                                    .frame(width: 8 * scale, height: 8 * scale)
                                AppText(Copy.t(.liveKeepOpen), style: Type.micro, color: ink, lineLimit: 1, sizeOverride: 10)
                            }
                            .padding(.horizontal, 10 * scale)
                            .padding(.vertical, 8 * scale)
                            .background(pill)
                            .clipShape(Capsule())
                            .overlay(Capsule().stroke(pillBorder, lineWidth: 1))
                        }
                        .buttonStyle(.plain)
                    }

                    Button(action: {
                        if live.state?.keepOpen == true && live.state?.keepOpenAllowed == true {
                            exitSheet = true
                        } else {
                            LiveSession.shared.endLive()
                        }
                    }) {
                        CreateIco.close(ink, side: 14 * scale)
                            .frame(width: 36 * scale, height: 36 * scale)
                            .background(pill)
                            .clipShape(Circle())
                            .overlay(Circle().stroke(pillBorder, lineWidth: 1))
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 14 * scale)
                .padding(.top, insets.top + 10 * scale)

                // Row 2 — viewers pill · co-host stack
                HStack {
                    HStack(spacing: 5 * scale) {
                        CreateIco.users(ink, side: 13 * scale)
                        AppText(viewerLabel, style: Type.labelBold, color: ink, sizeOverride: 11)
                    }
                    .padding(.horizontal, 11 * scale)
                    .padding(.vertical, 5 * scale)
                    .background(pill)
                    .clipShape(Capsule())
                    .overlay(Capsule().stroke(pillBorder, lineWidth: 1))
                    Spacer()
                    AppText(Copy.t(.createCoHosts), style: Type.label, color: sub, sizeOverride: 10)
                    HStack(spacing: -8 * scale) {
                        ForEach(0..<2, id: \.self) { i in
                            Circle()
                                .fill(
                                    LinearGradient(
                                        colors: i == 0
                                            ? [Color(rgb: 0xF59E0B), Color(rgb: 0xEF4444)]
                                            : [Color(rgb: 0x10B981), Color(rgb: 0x3B82F6)],
                                        startPoint: .topLeading, endPoint: .bottomTrailing
                                    )
                                )
                                .overlay(Circle().stroke(light ? Color.white.opacity(0.9) : Color.black.opacity(0.6), lineWidth: 2 * scale))
                                .frame(width: 30 * scale, height: 30 * scale)
                        }
                    }
                }
                .padding(.horizontal, 14 * scale)
                .padding(.top, 8 * scale)

                if !config.isVideo {
                    AudioSeatsGrid(
                        total: max(2, min(45, config.seats)),
                        light: light,
                        hostSeat: 0,
                        hostName: ProfileStore.shared.snapshot.displayName,
                        hostAvatar: ProfileStore.shared.snapshot.avatarUrl,
                        hostId: Xani.currentUserId
                    )
                    .padding(.horizontal, 10 * scale)
                    .padding(.top, 10 * scale)
                    .frame(maxHeight: .infinity)
                } else {
                    Spacer(minLength: 0)
                }

                ScrollViewReader { proxy in
                    ScrollView(showsIndicators: false) {
                        LazyVStack(alignment: .leading, spacing: 6 * scale) {
                            ForEach(messages, id: \.stableKey) { m in
                                let name = m.user.displayName.isEmpty ? "…" : m.user.displayName
                                HStack(spacing: 6 * scale) {
                                    AppText(name, style: Type.labelBold, color: chatTint(m.user.id), lineLimit: 1, sizeOverride: 12)
                                    AppText(m.text, style: Type.caption, color: Color.white.opacity(m.id == 0 ? 0.6 : 0.92), sizeOverride: 12)
                                }
                                .padding(.horizontal, 10 * scale)
                                .padding(.vertical, 6 * scale)
                                .background(CreateTokens.livePill)
                                .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
                                .id(m.stableKey)
                            }
                        }
                        .padding(.horizontal, 12 * scale)
                    }
                    .onChange(of: messages.last?.stableKey) { key in
                        if let key { withAnimation(.easeOut(duration: 0.18)) { proxy.scrollTo(key, anchor: .bottom) } }
                    }
                }
                .frame(height: (lensOpen && config.isVideo ? 96 : 160) * scale)

                if lensOpen && config.isVideo {
                    LensTray(controller: LensStore.live, compact: true, initial: .beauty, beautyOnly: true)
                        .padding(.bottom, 4 * scale)
                }

                HStack(spacing: 8 * scale) {
                    ZStack(alignment: .leading) {
                        if draft.isEmpty {
                            AppText(Copy.t(.createLiveChatHint), style: Type.caption, color: Color.white.opacity(0.45), sizeOverride: 13)
                        }
                        TextField("", text: $draft)
                            .font(.system(size: 13 * scale))
                            .foregroundColor(.white)
                            .submitLabel(.send)
                            .onSubmit(sendChat)
                    }
                    .padding(.horizontal, 14 * scale)
                    .padding(.vertical, 10 * scale)
                    .background(CreateTokens.livePill)
                    .clipShape(Capsule())

                    toolBtn(active: true) { games.showSheet = true } icon: {
                        GamesGlyph(on: true, side: 20 * scale)
                    }
                    toolBtn(active: true) {
                        if (live.state?.roomId ?? 0) != 0 { withAnimation(.spring(response: 0.38, dampingFraction: 0.86)) { giftSheet = true } }
                    } icon: {
                        AppText("💎", style: Type.label, sizeOverride: 16)
                    }
                    toolBtn(active: micOn) { LiveSession.shared.toggleMute() } icon: {
                        CreateIco.mic(micOn ? .white : Color.white.opacity(0.35), side: 18 * scale, off: !micOn)
                    }
                    if config.isVideo {
                        toolBtn(active: camOn) { LiveSession.shared.toggleCamera() } icon: {
                            CreateIco.cam(camOn ? .white : Color.white.opacity(0.35), side: 18 * scale, off: !camOn)
                        }
                        toolBtn(active: lensOpen) { lensOpen.toggle() } icon: {
                            CreateIco.beauty(.white, side: 18 * scale)
                        }
                    }
                    toolBtn(active: true) { sendChat() } icon: {
                        CreateIco.music(.white, side: 16 * scale)
                    }
                }
                .padding(.horizontal, 12 * scale)
                .padding(.bottom, insets.bottom + 10 * scale)
            }

            // Gifts landing in the room, over the picture and chrome.
            GiftOverlay(model: giftOverlay)

            // A reward landed: once per ledger id, over the HUD.
            if let t = rewards.toast {
                VStack {
                    RewardToastView(t: t)
                        .padding(.horizontal, 16 * scale)
                        .padding(.top, insets.top + 62 * scale)
                    Spacer()
                }
                .transition(.move(edge: .top).combined(with: .opacity))
                .zIndex(3)
            }

            // Half-mode games layer over the broadcast — catalog sheet + game sheet.
            LiveGamesOverlay(model: games)

            if giftSheet, let id = live.state?.roomId, id != 0 {
                // The host gifts guests: the receiver row excludes themself.
                LiveGiftSheet(roomId: id, hostId: live.state?.room.hostId ?? 0,
                              onClose: { withAnimation(.easeIn(duration: 0.22)) { giftSheet = false } })
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                    .zIndex(2)
            }

            // Reconnecting: the room is still open for viewers while the
            // server's grace runs; the host sees that — and whether the clock
            // is still being credited — not an ending.
            if live.state?.phase == .reconnecting {
                VStack {
                    AppText(Copy.t(counting ? .callReconnecting : notCountingKey), style: Type.labelBold, color: .white, sizeOverride: 12)
                        .padding(.horizontal, 14 * scale)
                        .padding(.vertical, 6 * scale)
                        .background(Color(rgb: 0xF59E0B).opacity(0.9))
                        .clipShape(Capsule())
                        .padding(.top, insets.top + 64 * scale)
                    Spacer()
                }
                .zIndex(3)
            }

            if exitSheet {
                Color.black.opacity(0.45).ignoresSafeArea()
                    .onTapGesture { exitSheet = false }
                    .zIndex(5)
                VStack(spacing: 10 * scale) {
                    Spacer()
                    VStack(alignment: .leading, spacing: 10 * scale) {
                        AppText(Copy.t(.liveHostExitTitle), style: Type.labelBold, color: .white, sizeOverride: 17)
                            .frame(maxWidth: .infinity, alignment: .center)
                        Button(action: {
                            exitSheet = false
                            LiveSession.shared.leave()
                            onEnd()
                        }) {
                            VStack(alignment: .leading, spacing: 2 * scale) {
                                AppText(Copy.t(.liveHostLeaveKeep), style: Type.labelBold, color: Color(rgb: 0x34D399), sizeOverride: 15)
                                AppText(Copy.t(.liveHostLeaveKeepSub), style: Type.micro, color: Color.white.opacity(0.6), sizeOverride: 12)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(14 * scale)
                            .background(Color.white.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        Button(action: {
                            exitSheet = false
                            LiveSession.shared.endLive()
                        }) {
                            VStack(alignment: .leading, spacing: 2 * scale) {
                                AppText(Copy.t(.liveHostEnd), style: Type.labelBold, color: Color(rgb: 0xEF4444), sizeOverride: 15)
                                AppText(Copy.t(.liveHostEndSub), style: Type.micro, color: Color.white.opacity(0.6), sizeOverride: 12)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(14 * scale)
                            .background(Color.white.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        Button(action: { exitSheet = false }) {
                            AppText(Copy.t(.liveHostStay), style: Type.labelBold, color: .white, sizeOverride: 15)
                                .frame(maxWidth: .infinity, alignment: .center)
                                .padding(14 * scale)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(18 * scale)
                    .background(Color(rgb: 0x17112B))
                    .clipShape(RoundedRectangle(cornerRadius: 20 * scale, style: .continuous))
                    .padding(.horizontal, 16 * scale)
                    .padding(.bottom, insets.bottom + 12 * scale)
                }
                .zIndex(6)
            }

            // The end card: the ledger's number and the server's counters.
            if endCard, let ui = live.state {
                LiveEndCard(isVideo: config.isVideo, ui: ui) {
                    LiveSession.shared.dismiss()
                    onEnd()
                }
                .zIndex(4)
            }
        }
        // The clock is the ledger's: verified seconds from the last server ack,
        // advanced on the monotonic clock while the server is counting and
        // frozen by itself once the last ack is older than the allowance. Ticks
        // land on second boundaries so the digits never skip or stutter.
        .task(id: live.state?.timeAtMs) {
            while !Task.isCancelled {
                let ui = live.state
                let ms = ui?.verifiedMs() ?? 0
                elapsed = Int(ms / 1000)
                counting = ui.map { $0.time == nil || $0.timeCounting() } ?? true
                if ui?.over == true { return }
                try? await Task.sleep(nanoseconds: UInt64(1000 - (ms % 1000)) * 1_000_000)
            }
        }
        // Hosting holds the screen awake: a sleeping phone stops the camera
        // and freezes the broadcast for everyone watching.
        .keepScreenAwake()
        .animation(.easeInOut(duration: 0.24), value: rewards.toast)
        .onAppear {
            if config.isVideo { LensStore.live.setBackground(.none) }
            LiveSession.shared.goLive(video: config.isVideo, title: config.title, seats: config.seats)
            rewards.start(isVideo: config.isVideo, live: true)
        }
        .onDisappear {
            rewards.stop()
            LiveSession.shared.leave()
            LensStore.live.reset()
        }
        .onChange(of: live.state == nil) { gone in
            if gone && !endCard { onEnd() }
        }
        // Over: a start that never opened a room just leaves; a room that ran
        // shows its card first, whichever side ended it.
        .onChange(of: live.state?.phase) { phase in
            guard phase == .ended || phase == .ending else { return }
            if (live.state?.roomId ?? 0) == 0 && phase == .ended && live.state?.endReason == "host_ended" {
                LiveSession.shared.dismiss()
                onEnd()
            } else {
                endCard = true
            }
        }
    }

    private func toolBtn(active: Bool, action: @escaping () -> Void, @ViewBuilder icon: () -> some View) -> some View {
        Button(action: action) {
            icon()
                .frame(width: 42 * scale, height: 42 * scale)
                .background(active ? CreateTokens.livePill : Color.black.opacity(0.35))
                .clipShape(Circle())
                .overlay(Circle().stroke(Color.white.opacity(0.18), lineWidth: 1))
        }
        .buttonStyle(.plain)
    }

    private var viewerLabel: String {
        viewers >= 1000 ? String(format: "%.1fK", Double(viewers) / 1000) : "\(viewers)"
    }

    private func clock(_ sec: Int) -> String { liveClock(sec) }
}

private func liveClock(_ sec: Int) -> String {
    let h = sec / 3600
    let m = (sec % 3600) / 60
    let s = sec % 60
    if h > 0 { return String(format: "%d:%02d:%02d", h, m, s) }
    return String(format: "%02d:%02d", m, s)
}

/// The host's end card. The headline is the ledger's figure — the server's
/// when it answered, else the last verified number the HUD showed. Wall time
/// and silence not counted are secondary lines, shown only when they differ;
/// the day's running total closes it. The same lines My Live and the
/// dashboard show, so nothing here can be argued with later.
private struct LiveEndCard: View {
    var isVideo: Bool
    var ui: LiveUi
    var onOk: () -> Void
    @Environment(\.uiScale) private var scale

    var body: some View {
        let summary = ui.summary
        let settled = ui.phase == .ended
        let failed = ui.roomId == 0
        let verifiedMs = summary.flatMap { $0.verifiedMs >= 0 ? $0.verifiedMs : nil } ?? ui.verifiedMs()
        let seconds = Int(verifiedMs / 1000)
        let wallSeconds = summary?.durationSeconds ?? 0
        let pausedMs = summary?.pausedMs ?? ui.pausedMs
        let todayMs = summary?.todayMs ?? -1
        let reason = summary?.reason ?? ui.endReason
        ZStack {
            Color.black.opacity(0.66).ignoresSafeArea()
            VStack(spacing: 0) {
                Circle()
                    .fill(CreateTokens.liveCta)
                    .frame(width: 64 * scale, height: 64 * scale)
                    .overlay(isVideo ? AnyView(CreateIco.cam(.white, side: 28 * scale)) : AnyView(CreateIco.mic(.white, side: 28 * scale)))
                AppText(Copy.t(failed ? .callFailed : .liveSummaryTitle), style: Type.labelBold, color: .white, sizeOverride: 18)
                    .padding(.top, 14 * scale)
                if !failed, reason == "lost" || reason == "host_lost" {
                    AppText(Copy.t(.liveSummaryLost), style: Type.caption, color: Color.white.opacity(0.6), alignment: .center, sizeOverride: 12)
                        .multilineTextAlignment(.center)
                        .padding(.top, 6 * scale)
                }
                if !failed, reason == "camera_off" {
                    AppText(Copy.t(.liveSummaryCameraOff), style: Type.caption, color: Color.white.opacity(0.6), alignment: .center, sizeOverride: 12)
                        .multilineTextAlignment(.center)
                        .padding(.top, 6 * scale)
                }
                if !failed {
                    AppText(liveClock(seconds), style: Type.wordmark, color: .white, sizeOverride: 40)
                        .padding(.top, 16 * scale)
                    AppText(Copy.t(.liveSummaryVerified), style: Type.caption, color: Color.white.opacity(0.55), sizeOverride: 12)
                    VStack(spacing: 2 * scale) {
                        if wallSeconds - seconds > 1 {
                            AppText(Copy.t(.liveSummaryWall, ["t": liveClock(wallSeconds)]), style: Type.caption, color: Color.white.opacity(0.7), sizeOverride: 12)
                        }
                        if pausedMs >= 1000 {
                            AppText(Copy.t(.liveSummaryPaused, ["t": liveClock(Int(pausedMs / 1000))]), style: Type.caption, color: Color.white.opacity(0.7), alignment: .center, sizeOverride: 12)
                                .multilineTextAlignment(.center)
                        }
                        if todayMs >= 0 {
                            AppText(Copy.t(.liveSummaryToday, ["t": liveClock(Int(todayMs / 1000))]), style: Type.caption, color: Color.white.opacity(0.7), sizeOverride: 12)
                        }
                    }
                    .padding(.top, 10 * scale)
                    HStack(spacing: 10 * scale) {
                        stat(Copy.t(.liveSummaryPeak), "\(summary?.peakViewers ?? Int(ui.peakViewers))")
                        stat(Copy.t(.liveSummaryJoins), "\(summary?.totalJoins ?? 0)")
                    }
                    .padding(.top, 18 * scale)
                }
                Button(action: onOk) {
                    AppText(settled ? Copy.t(.liveOk) : "…", style: Type.labelBold, color: .white, sizeOverride: 15)
                        .frame(maxWidth: .infinity)
                        .frame(height: 46 * scale)
                        .background(
                            settled
                                ? AnyShapeStyle(LinearGradient(colors: [Color(rgb: 0x8B5CF6), Color(rgb: 0xEC4899)], startPoint: .leading, endPoint: .trailing))
                                : AnyShapeStyle(Color.white.opacity(0.12))
                        )
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
                .disabled(!settled)
                .padding(.top, 22 * scale)
            }
            .padding(.horizontal, 22 * scale)
            .padding(.vertical, 24 * scale)
            .background(Color(rgb: 0x17112B))
            .clipShape(RoundedRectangle(cornerRadius: 24 * scale, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 24 * scale, style: .continuous).stroke(Color(rgb: 0x8B5CF6).opacity(0.25), lineWidth: 1))
            .padding(.horizontal, 28 * scale)
        }
    }

    private func stat(_ label: String, _ value: String) -> some View {
        VStack(spacing: 2 * scale) {
            AppText(value, style: Type.labelBold, color: .white, sizeOverride: 20)
            AppText(label, style: Type.caption, color: Color.white.opacity(0.5), sizeOverride: 11)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 12 * scale)
        .background(Color.white.opacity(0.06))
        .clipShape(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 14 * scale, style: .continuous).stroke(Color.white.opacity(0.08), lineWidth: 1))
    }
}

/// Host is seat 0, top-left. Guests follow left → right, then the next row.
/// 6 across when each cell stays ≥ 52 pt, otherwise 5. Scrolls so 45 seats
/// never shove chat off screen.
struct AudioSeatsGrid: View {
    var total: Int
    var light: Bool
    var hostSeat: Int = 0
    var hostName: String = ""
    var hostAvatar: String = ""
    var hostId: Int64 = 0
    var onTapSeat: ((Int) -> Void)? = nil
    @Environment(\.uiScale) private var scale

    var body: some View {
        GeometryReader { geo in
            let gap: CGFloat = 8 * scale
            let width = max(1, geo.size.width)
            let cols = (width - gap * 5) / 6 >= 52 ? 6 : 5
            let n = max(1, min(45, total))
            let columns = Array(repeating: GridItem(.flexible(), spacing: gap, alignment: .top), count: cols)
            ScrollView(showsIndicators: false) {
                LazyVGrid(columns: columns, alignment: .leading, spacing: gap) {
                    ForEach(0..<n, id: \.self) { seat in
                        AudioSeatCell(
                            seat: seat,
                            isHost: seat == hostSeat,
                            taken: seat == hostSeat,
                            light: light,
                            name: seat == hostSeat ? hostName : "",
                            avatarUrl: seat == hostSeat ? hostAvatar : "",
                            userId: seat == hostSeat ? hostId : 0
                        )
                        .aspectRatio(1 / 1.28, contentMode: .fit)
                        .onTapGesture { onTapSeat?(seat) }
                    }
                }
            }
            .frame(width: width, height: geo.size.height, alignment: .top)
        }
    }
}

private struct AudioSeatCell: View {
    var seat: Int
    var isHost: Bool
    var taken: Bool
    var light: Bool
    var name: String
    var avatarUrl: String
    var userId: Int64
    @Environment(\.uiScale) private var scale

    var body: some View {
        let corner = 14 * scale
        let ink = light ? Color(rgb: 0x1E1B3A) : Color.white
        let sub = ink.opacity(0.55)
        let dash = light ? Color(rgb: 0x7C3AED).opacity(0.45) : Color.white.opacity(0.35)
        ZStack {
            RoundedRectangle(cornerRadius: corner, style: .continuous)
                .fill(light ? Color.white.opacity(taken ? 0.78 : 0.45) : Color.white.opacity(taken ? 0.08 : 0.05))
            if taken {
                RoundedRectangle(cornerRadius: corner, style: .continuous)
                    .stroke(isHost ? CreateTokens.liveAccent.opacity(0.8) : (light ? Color(rgb: 0xDDD6FE) : Color.white.opacity(0.14)), lineWidth: 1)
            } else {
                RoundedRectangle(cornerRadius: corner, style: .continuous)
                    .stroke(dash, style: StrokeStyle(lineWidth: 1.5, dash: [8, 6]))
            }
            if taken {
                VStack(spacing: 3 * scale) {
                    if userId != 0 || !avatarUrl.isEmpty || !name.isEmpty {
                        PersonAvatar(id: userId, name: name.isEmpty ? Copy.t(.createSeatHost) : name, avatarUrl: avatarUrl, size: 28 * scale)
                    } else {
                        CreateIco.users(isHost ? Color(rgb: 0xA78BFA) : Color.white.opacity(0.45), side: 18 * scale)
                            .frame(width: 28 * scale, height: 28 * scale)
                            .background((isHost ? CreateTokens.liveAccent : Color.white).opacity(0.12))
                            .clipShape(Circle())
                    }
                    AppText(
                        name.isEmpty ? Copy.t(.createSeatHost) : name,
                        style: Type.micro,
                        color: ink,
                        lineLimit: 1,
                        sizeOverride: 9
                    )
                }
                .padding(.horizontal, 3 * scale)
                if isHost {
                    VStack {
                        Spacer()
                        HStack {
                            Spacer()
                            AppText(Copy.t(.createSeatHost), style: Type.micro, color: .white, sizeOverride: 7)
                                .padding(.horizontal, 4 * scale)
                                .padding(.vertical, 1 * scale)
                                .background(CreateTokens.liveAccent)
                                .clipShape(RoundedRectangle(cornerRadius: 6 * scale, style: .continuous))
                        }
                    }
                    .padding(3 * scale)
                }
            } else {
                VStack(spacing: 4 * scale) {
                    AppText("+", style: Type.labelBold, color: sub, sizeOverride: 18)
                        .frame(width: 28 * scale, height: 28 * scale)
                        .background(light ? Color(rgb: 0x7C3AED).opacity(0.12) : Color.white.opacity(0.08))
                        .clipShape(Circle())
                    AppText(isHost ? Copy.t(.createSeatHost) : "\(seat)", style: Type.micro, color: sub, sizeOverride: 9)
                }
            }
        }
    }
}
