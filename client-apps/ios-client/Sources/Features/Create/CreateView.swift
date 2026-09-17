import SwiftUI
import AVFoundation
import Photos

private enum CreateLane { case post, live }
private enum ShootMode: CaseIterable { case tenMin, sixty, fifteen, photo, text }

private struct LensFilter: Identifiable {
    let id: Int
    let wash: Color
}

private let Lens: [LensFilter] = [
    LensFilter(id: 0, wash: .clear),
    LensFilter(id: 1, wash: Color(rgb: 0xE63946, opacity: 0.4)),
    LensFilter(id: 2, wash: Color(rgb: 0xE8944A, opacity: 0.33)),
    LensFilter(id: 3, wash: Color(rgb: 0x4A7FC1, opacity: 0.33)),
    LensFilter(id: 4, wash: Color(rgb: 0xD9AC86, opacity: 0.27)),
]

private let LiveBlue = Color(rgb: 0x2B6EF2)
private let LiveBg = Color(rgb: 0x111318)
private let LiveCard = Color(rgb: 0x1A1D24)
private let LiveLine = Color(rgb: 0x2C313C)
private let LiveMute = Color(rgb: 0x8A8F98)

struct CreateView: View {
    var active: Bool
    var onClose: () -> Void
    @State private var lane = CreateLane.post

    var body: some View {
        if lane == .live {
            GoLivePane(active: active, onClose: onClose, onPost: { lane = .post })
        } else {
            PostStudio(active: active, onClose: onClose, onLive: { lane = .live })
        }
    }
}

private struct PostStudio: View {
    var active: Bool
    var onClose: () -> Void
    var onLive: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @StateObject private var snap = CameraSnap()
    @State private var front = false
    @State private var flash = false
    @State private var mode = ShootMode.photo
    @State private var lens = 0
    @State private var more = false
    @State private var text = ""
    @State private var camOk = AVCaptureDevice.authorizationStatus(for: .video) == .authorized
    @State private var thumb: URL?
    @State private var captured: URL?
    @State private var recording = false
    @State private var elapsed = 0
    @State private var pick = false

    private var cameraNeed: Bool { active && mode != .text }
    private var capSec: Int {
        switch mode {
        case .tenMin: return 600
        case .sixty: return 60
        case .fifteen: return 15
        default: return 0
        }
    }

    var body: some View {
        ZStack {
            Color.black.ignoresSafeArea()
            if mode == .text {
                textPane
            } else {
                CameraPreview(front: front, enabled: cameraNeed && camOk, snap: snap)
                    .ignoresSafeArea()
                if lens > 0 && mode != .photo {
                    Lens[lens].wash.ignoresSafeArea().allowsHitTesting(false)
                }
                if more {
                    gridOverlay.allowsHitTesting(false)
                }
            }
            if flash {
                Color.white.opacity(0.08).ignoresSafeArea().allowsHitTesting(false)
            }
            VStack {
                topBar.padding(.top, insets.top + 10 * scale)
                Spacer(minLength: 0)
            }
            if mode != .text { sideTools }
            if recording {
                AppText(clock(elapsed), style: Type.labelBold, color: Color(rgb: 0xFE2C55), sizeOverride: 16)
                    .padding(.top, insets.top + 52 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            }
            if captured != nil {
                AppText(Copy.t(.createSaved), style: Type.label, color: .white, sizeOverride: 12)
                    .padding(.horizontal, 12 * scale)
                    .padding(.vertical, 6 * scale)
                    .background(Color.black.opacity(0.55))
                    .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
                    .padding(.top, insets.top + 52 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            }
            VStack {
                Spacer(minLength: 0)
                bottomChrome
            }
        }
        .onAppear { requestCam() }
        .onChange(of: active) { on in if on { requestCam() } }
        .task(id: recording) {
            guard recording else { return }
            let start = Date()
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 100_000_000)
                elapsed = Int(Date().timeIntervalSince(start))
                if capSec > 0 && elapsed >= capSec {
                    recording = false
                    snap.capture { captured = $0 }
                    return
                }
            }
        }
        .sheet(isPresented: $pick) {
            DeviceGallery { url in
                thumb = url
                captured = url
            }
        }
    }

    private var textPane: some View {
        ZStack {
            Color(rgb: 0x0A0A0C).ignoresSafeArea()
            ZStack {
                if text.isEmpty {
                    AppText(Copy.t(.createTextHint), style: Type.h2, color: Color.white.opacity(0.35), alignment: .center)
                }
                TextField("", text: $text)
                    .font(.system(size: 26 * scale, weight: .bold))
                    .foregroundColor(.white)
                    .multilineTextAlignment(.center)
            }
            .padding(.horizontal, 28 * scale)
        }
    }

    private var topBar: some View {
        HStack {
            hit { onClose() } icon: { ChatIco.close(.white, side: 18 * scale) }
            Spacer()
            HStack(spacing: 6 * scale) {
                CreateIco.music(.white, side: 14 * scale)
                AppText(Copy.t(.createAddSound), style: Type.label, color: .white, sizeOverride: 12)
            }
            .padding(.horizontal, 14 * scale)
            .padding(.vertical, 7 * scale)
            .background(Color.white.opacity(0.16))
            .clipShape(Capsule())
            Spacer()
            hit { front.toggle() } icon: { ChatIco.flipCam(.white, side: 20 * scale) }
        }
        .padding(.horizontal, 14 * scale)
    }

    private var sideTools: some View {
        VStack(spacing: 18 * scale) {
            hit { flash.toggle() } icon: { CreateIco.flash(.white, side: 20 * scale, off: !flash) }
            Capsule().fill(Color.white.opacity(0.4)).frame(width: 16 * scale, height: 1)
            hit {} icon: { ChatIco.clock(.white, side: 20 * scale) }
            hit {} icon: { CreateIco.grid(.white, side: 20 * scale) }
            hit {} icon: { CreateIco.speed(.white, side: 20 * scale) }
            hit {} icon: { ChatIco.emoji(.white, side: 20 * scale) }
            hit { more.toggle() } icon: { ChatIco.moreH(.white, side: 18 * scale) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
        .padding(.top, insets.top + 56 * scale)
        .padding(.trailing, 10 * scale)
    }

    private var bottomChrome: some View {
        VStack(spacing: 12 * scale) {
            modeRail
            if mode != .photo && mode != .text {
                HStack(spacing: 14 * scale) {
                    ForEach(Lens) { f in
                        let on = lens == f.id
                        Circle()
                            .fill(f.id == 0 ? Color(rgb: 0xEEEEEE) : f.wash.opacity(1))
                            .frame(width: (on ? 52 : 34) * scale, height: (on ? 52 : 34) * scale)
                            .overlay(Circle().stroke(Color.white, lineWidth: on ? 3 * scale : 0))
                            .onTapGesture { lens = f.id }
                    }
                }
            }
            Button(action: onLive) {
                AppText(Copy.t(.createGoLive), style: Type.labelBold, color: .white, sizeOverride: 20)
                    .padding(.horizontal, 28 * scale)
                    .padding(.vertical, 10 * scale)
            }
            .buttonStyle(PressScaleStyle(pressedScale: 0.96))
            HStack {
                ZStack {
                    RoundedRectangle(cornerRadius: 8 * scale, style: .continuous).fill(Color(rgb: 0x333333))
                    if let thumb { FileThumb(url: thumb) }
                }
                .frame(width: 36 * scale, height: 36 * scale)
                .clipShape(RoundedRectangle(cornerRadius: 8 * scale, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 8 * scale, style: .continuous)
                        .stroke(Color(rgb: 0x555555), lineWidth: 1)
                )
                .onTapGesture { pick = true }
                Spacer()
                Button(action: shutter) {
                    ZStack {
                        Circle().stroke(Color.white, lineWidth: 4 * scale)
                        RoundedRectangle(cornerRadius: recording ? 6 * scale : 29 * scale, style: .continuous)
                            .fill((recording || (mode != .photo && mode != .text)) ? Color(rgb: 0xFE2C55) : Color.white)
                            .frame(width: (recording ? 28 : 58) * scale, height: (recording ? 28 : 58) * scale)
                    }
                    .frame(width: 74 * scale, height: 74 * scale)
                }
                .buttonStyle(PressScaleStyle(pressedScale: 0.92))
                Spacer()
                Color.clear.frame(width: 36 * scale, height: 36 * scale)
            }
            .padding(.horizontal, 28 * scale)
            AppText(Copy.t(.createPost), style: Type.label, color: Color.white.opacity(0.45), sizeOverride: 13)
        }
        .padding(.bottom, insets.bottom + 10 * scale)
        .padding(.top, 16 * scale)
        .frame(maxWidth: .infinity)
        .background(
            LinearGradient(colors: [.clear, Color.black.opacity(0.78)], startPoint: .top, endPoint: .bottom)
        )
    }

    private var modeRail: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 14 * scale) {
                ForEach(ShootMode.allCases, id: \.self) { m in
                    let on = mode == m
                    AppText(modeLabel(m), style: Type.label, color: on ? .black : Color.white.opacity(0.55), sizeOverride: 12)
                        .padding(.horizontal, 10 * scale)
                        .padding(.vertical, 4 * scale)
                        .background(on ? Color.white : Color.clear)
                        .clipShape(Capsule())
                        .onTapGesture { mode = m; recording = false; if m == .photo { lens = 0 } }
                }
            }
            .padding(.horizontal, 12 * scale)
        }
    }

    private var gridOverlay: some View {
        VStack(spacing: 0) {
            ForEach(0..<3, id: \.self) { _ in
                HStack(spacing: 0) {
                    ForEach(0..<3, id: \.self) { _ in
                        Rectangle().stroke(Color.white.opacity(0.28), lineWidth: 0.5)
                    }
                }
            }
        }
        .ignoresSafeArea()
    }

    private func hit(action: @escaping () -> Void, @ViewBuilder icon: () -> some View) -> some View {
        Button(action: action) {
            icon().frame(width: 36 * scale, height: 36 * scale)
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.92))
    }

    private func modeLabel(_ m: ShootMode) -> String {
        switch m {
        case .tenMin: return Copy.t(.create10m)
        case .sixty: return Copy.t(.create60s)
        case .fifteen: return Copy.t(.create15s)
        case .photo: return Copy.t(.createPhoto)
        case .text: return Copy.t(.createText)
        }
    }

    private func shutter() {
        switch mode {
        case .text:
            captured = nil
        case .photo:
            snap.capture { captured = $0 }
        default:
            if recording {
                recording = false
                snap.capture { captured = $0 }
            } else {
                elapsed = 0
                recording = true
            }
        }
    }

    private func requestCam() {
        guard cameraNeed else { return }
        AVCaptureDevice.requestAccess(for: .video) { ok in
            DispatchQueue.main.async { camOk = ok }
        }
    }

    private func clock(_ sec: Int) -> String {
        String(format: "%d:%02d", sec / 60, sec % 60)
    }
}

private struct GoLivePane: View {
    var active: Bool
    var onClose: () -> Void
    var onPost: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var title = ""
    @State private var audio = true
    @State private var seats = 8
    @State private var custom = ""
    @State private var cover: URL?
    @State private var live = false
    @State private var layout = false
    @State private var pick = false
    private let chips: [CopyKey] = [.createChipCode, .createChipAma, .createChipStudy]

    private var total: Int {
        let typed = Int(custom)
        return min(16, max(2, typed ?? seats))
    }

    var body: some View {
        if layout {
            SeatLayoutView(count: total, onBack: { layout = false })
        } else if live {
            liveHud
        } else {
            form
        }
    }

    private var liveHud: some View {
        ZStack {
            Color.black.ignoresSafeArea()
            if audio {
                LiveBg.ignoresSafeArea()
                CreateIco.users(.white, side: 48 * scale)
            } else {
                CameraPreview(front: true, enabled: active).ignoresSafeArea()
            }
            VStack {
                HStack {
                    Button(action: { live = false }) {
                        ChatIco.close(.white, side: 18 * scale).frame(width: 36 * scale, height: 36 * scale)
                    }
                    .buttonStyle(.plain)
                    Spacer()
                    AppText(Copy.t(.liveBadge), style: Type.labelBold, color: .white, sizeOverride: 11)
                        .padding(.horizontal, 8 * scale)
                        .padding(.vertical, 4 * scale)
                        .background(Color(rgb: 0xFE2C55))
                        .clipShape(RoundedRectangle(cornerRadius: 6 * scale, style: .continuous))
                }
                .padding(.horizontal, 16 * scale)
                .padding(.top, insets.top + 8 * scale)
                Spacer()
                Button(action: { live = false }) {
                    AppText(Copy.t(.createEndLive), style: Type.labelBold, color: .white, sizeOverride: 15)
                        .frame(maxWidth: .infinity)
                        .frame(height: 48 * scale)
                        .background(Color(rgb: 0xFE2C55))
                        .clipShape(Capsule())
                }
                .buttonStyle(PressScaleStyle(pressedScale: 0.96))
                .padding(.horizontal, 20 * scale)
                .padding(.bottom, insets.bottom + 20 * scale)
            }
        }
    }

    private var form: some View {
        VStack(spacing: 0) {
            HStack {
                Button(action: onClose) {
                    ChatIco.close(.white, side: 18 * scale).frame(width: 36 * scale, height: 36 * scale)
                }
                .buttonStyle(.plain)
                Spacer()
                AppText(Copy.t(.createGoLiveTitle), style: Type.labelStrong, color: .white, sizeOverride: 16)
                Spacer()
                ChatIco.moreH(.white, side: 20 * scale).frame(width: 36 * scale, height: 36 * scale)
            }
            .padding(.horizontal, 16 * scale)
            .padding(.top, insets.top + 8 * scale)
            .padding(.bottom, 12 * scale)

            VStack(alignment: .leading, spacing: 10 * scale) {
                HStack(spacing: 12 * scale) {
                    ZStack(alignment: .bottomTrailing) {
                        ZStack {
                            LinearGradient(colors: [Color(rgb: 0x3A4A63), Color(rgb: 0x12151C)], startPoint: .topLeading, endPoint: .bottomTrailing)
                            if let cover { FileThumb(url: cover) }
                            else { CreateIco.photo(Color.white.opacity(0.85), side: 18 * scale) }
                        }
                        .frame(width: 56 * scale, height: 56 * scale)
                        .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                                .stroke(LiveLine, lineWidth: 1)
                        )
                        ChatIco.pencil(.white, side: 9 * scale)
                            .frame(width: 18 * scale, height: 18 * scale)
                            .background(LiveBlue)
                            .clipShape(Circle())
                            .overlay(Circle().stroke(LiveBg, lineWidth: 2))
                            .offset(x: 4 * scale, y: 4 * scale)
                    }
                    .onTapGesture { pick = true }
                    VStack(alignment: .leading, spacing: 2 * scale) {
                        AppText(Copy.t(.createCover), style: Type.label, color: .white, sizeOverride: 13)
                        AppText(Copy.t(.createCoverHint), style: Type.micro, color: LiveMute, sizeOverride: 11)
                    }
                }
                ZStack(alignment: .leading) {
                    if title.isEmpty {
                        AppText(Copy.t(.createLiveHint), style: Type.label, color: Color.white.opacity(0.45), sizeOverride: 13)
                    }
                    TextField("", text: $title)
                        .font(.system(size: 13 * scale))
                        .foregroundColor(.white)
                }
                .padding(.horizontal, 12 * scale)
                .padding(.vertical, 12 * scale)
                .background(LiveCard)
                .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous).stroke(LiveLine, lineWidth: 1)
                )
                HStack(spacing: 6 * scale) {
                    ForEach(chips, id: \.self) { key in
                        let label = Copy.t(key)
                        AppText(label, style: Type.micro, color: Color(rgb: 0x9FB4E8), sizeOverride: 11)
                            .padding(.horizontal, 10 * scale)
                            .padding(.vertical, 6 * scale)
                            .background(Color(rgb: 0x1E222B))
                            .clipShape(Capsule())
                            .overlay(Capsule().stroke(LiveLine, lineWidth: 1))
                            .onTapGesture { if title.isEmpty { title = label } }
                    }
                }
                HStack(spacing: 3 * scale) {
                    modeChip(false)
                    modeChip(true)
                }
                .padding(3 * scale)
                .background(LiveCard)
                .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous).stroke(LiveLine, lineWidth: 1)
                )
                AppText(Copy.t(.createRoomSize), style: Type.micro, color: LiveMute, sizeOverride: 12)
                HStack(spacing: 8 * scale) {
                    ForEach([4, 6, 8, 10], id: \.self) { n in
                        let on = seats == n && custom.isEmpty
                        AppText("\(n)", style: Type.labelStrong, color: .white, sizeOverride: 13)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10 * scale)
                            .background(on ? Color(rgb: 0x1E2C4D) : LiveCard)
                            .clipShape(RoundedRectangle(cornerRadius: 8 * scale, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 8 * scale, style: .continuous)
                                    .stroke(on ? LiveBlue : LiveLine, lineWidth: on ? 1.5 : 1)
                            )
                            .onTapGesture { seats = n; custom = "" }
                    }
                }
                HStack(spacing: 8 * scale) {
                    CreateIco.users(LiveMute, side: 16 * scale)
                    AppText(Copy.t(.createSeats), style: Type.caption, color: LiveMute, sizeOverride: 13)
                    Spacer()
                    ZStack(alignment: .trailing) {
                        if custom.isEmpty {
                            AppText(Copy.t(.createSeatsHint), style: Type.micro, color: Color(rgb: 0x5B6270), sizeOverride: 12)
                        }
                        TextField("", text: $custom)
                            .keyboardType(.numberPad)
                            .multilineTextAlignment(.trailing)
                            .font(.system(size: 13 * scale))
                            .foregroundColor(Color(rgb: 0x5B6270))
                            .frame(width: 56 * scale)
                            .onChange(of: custom) { v in
                                custom = String(v.filter(\.isNumber).prefix(3))
                            }
                    }
                }
                .padding(.horizontal, 12 * scale)
                .padding(.vertical, 10 * scale)
                .background(LiveCard)
                .clipShape(RoundedRectangle(cornerRadius: 8 * scale, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 8 * scale, style: .continuous).stroke(LiveLine, lineWidth: 1)
                )
                HStack(spacing: 8 * scale) {
                    CreateIco.users(.white, side: 16 * scale)
                    VStack(alignment: .leading, spacing: 2 * scale) {
                        AppText(Copy.t(.createSeatLayout), style: Type.label, color: .white, sizeOverride: 13)
                        AppText(Copy.t(.createSeatCount, ["n": "\(total)"]), style: Type.micro, color: LiveMute, sizeOverride: 11)
                    }
                    Spacer()
                    Icon.chevronRight(16 * scale, tint: Color.white.opacity(0.85))
                }
                .padding(.horizontal, 12 * scale)
                .padding(.vertical, 12 * scale)
                .background(Color(rgb: 0x1E2C4D))
                .clipShape(RoundedRectangle(cornerRadius: 8 * scale, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 8 * scale, style: .continuous)
                        .stroke(LiveBlue.opacity(0.55), lineWidth: 1)
                )
                .onTapGesture { layout = true }
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 16 * scale)

            VStack(spacing: 12 * scale) {
                HStack(spacing: 26 * scale) {
                    Button(action: onPost) {
                        AppText(Copy.t(.createPost), style: Type.label, color: Color.white.opacity(0.5), sizeOverride: 14)
                    }
                    .buttonStyle(.plain)
                    AppText(Copy.t(.createGoLive), style: Type.labelStrong, color: .white, sizeOverride: 14)
                }
                Button(action: { live = true }) {
                    AppText(Copy.t(.createGoLiveBtn), style: Type.labelBold, color: .white, sizeOverride: 15)
                        .frame(maxWidth: .infinity)
                        .frame(height: 48 * scale)
                        .background(LiveBlue)
                        .clipShape(Capsule())
                }
                .buttonStyle(PressScaleStyle(pressedScale: 0.96))
            }
            .padding(.horizontal, 16 * scale)
            .padding(.bottom, insets.bottom + 14 * scale)
        }
        .background(LiveBg.ignoresSafeArea())
        .sheet(isPresented: $pick) {
            DeviceGallery { url in cover = url }
        }
    }

    private func modeChip(_ audioOnly: Bool) -> some View {
        let on = audio == audioOnly
        return Button(action: { audio = audioOnly }) {
            AppText(
                Copy.t(audioOnly ? .createAudioOnly : .createVideo),
                style: Type.label,
                color: on ? .white : LiveMute,
                sizeOverride: 13
            )
            .frame(maxWidth: .infinity)
            .padding(.vertical, 8 * scale)
            .background(on ? LiveBlue : Color.clear)
            .clipShape(RoundedRectangle(cornerRadius: 8 * scale, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

private struct FileThumb: View {
    let url: URL
    @State private var image: UIImage?

    var body: some View {
        Group {
            if let image {
                Image(uiImage: image).resizable().scaledToFill()
            }
        }
        .onAppear {
            DispatchQueue.global(qos: .userInitiated).async {
                let loaded = UIImage(contentsOfFile: url.path)
                DispatchQueue.main.async { image = loaded }
            }
        }
    }
}

private let SeatCols = 4
private let SeatRows = 4
private let SeatSlots = 16

private struct SeatLayoutView: View {
    let count: Int
    var onBack: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var occ: [Int] = Array(repeating: 0, count: SeatSlots)
    @State private var lift = -1
    @State private var drag = CGSize.zero

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Button(action: onBack) {
                    ChatIco.close(.white, side: 18 * scale).frame(width: 36 * scale, height: 36 * scale)
                }
                .buttonStyle(.plain)
                Spacer()
                AppText(Copy.t(.createOrderSeats), style: Type.labelStrong, color: .white, sizeOverride: 16)
                Spacer()
                Button(action: onBack) {
                    AppText(Copy.t(.createDone), style: Type.labelBold, color: .white, sizeOverride: 13)
                        .padding(.horizontal, 14 * scale)
                        .padding(.vertical, 6 * scale)
                        .background(LiveBlue)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top + 8 * scale)
            AppText(Copy.t(.createOrderSeatsHint), style: Type.micro, color: LiveMute, sizeOverride: 12)
                .padding(.horizontal, 20 * scale)
                .padding(.vertical, 6 * scale)
            VStack(spacing: 12 * scale) {
                ForEach(0..<SeatRows, id: \.self) { row in
                    HStack(spacing: 12 * scale) {
                        ForEach(0..<SeatCols, id: \.self) { col in
                            let slot = row * SeatCols + col
                            let seat = occ.indices.contains(slot) ? occ[slot] : 0
                            seatCell(slot: slot, seat: seat)
                        }
                    }
                }
            }
            .padding(16 * scale)
            .background(LiveCard)
            .clipShape(RoundedRectangle(cornerRadius: 20 * scale, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 20 * scale, style: .continuous).stroke(LiveLine, lineWidth: 1)
            )
            .padding(.horizontal, 16 * scale)
            .onAppear { fillOcc() }
            AppText(Copy.t(.createSeatCount, ["n": "\(count)"]), style: Type.caption, color: LiveMute, sizeOverride: 13)
                .padding(.top, 10 * scale)
                .padding(.bottom, insets.bottom + 12 * scale)
        }
        .background(LiveBg.ignoresSafeArea())
    }

    private func fillOcc() {
        let n = min(SeatSlots, max(1, count))
        occ = (0..<SeatSlots).map { $0 < n ? $0 + 1 : 0 }
    }

    private func seatCell(slot: Int, seat: Int) -> some View {
        let dragging = lift == slot && seat != 0
        return ZStack {
            Circle()
                .fill(seat == 0 ? Color(rgb: 0x161A22) : seat == 1 ? LiveBlue : Color(rgb: 0x2A3140))
            Circle()
                .stroke(seat == 0 ? LiveLine : seat == 1 ? Color.white : Color(rgb: 0x3A4250), lineWidth: 1.5)
            if seat != 0 {
                AppText(
                    seat == 1 ? Copy.t(.createSeatHost) : "\(seat)",
                    style: Type.labelBold,
                    color: .white,
                    sizeOverride: seat == 1 ? 10 : 15
                )
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .aspectRatio(1, contentMode: .fit)
        .offset(dragging ? drag : .zero)
        .scaleEffect(dragging ? 1.08 : 1)
        .zIndex(dragging ? 8 : 1)
        .gesture(seat == 0 ? nil : DragGesture()
            .onChanged { v in
                lift = slot
                drag = v.translation
            }
            .onEnded { v in
                let cell = 70 * scale
                let dc = Int((v.translation.width / cell).rounded())
                let dr = Int((v.translation.height / cell).rounded())
                let dest = min(SeatSlots - 1, max(0, slot + dc + dr * SeatCols))
                if dest != slot {
                    let a = occ[slot]
                    occ[slot] = occ[dest]
                    occ[dest] = a
                }
                lift = -1
                drag = .zero
            }
        )
    }
}

private struct DeviceGallery: View {
    var onPick: (URL) -> Void
    @Environment(\.presentationMode) private var presentation
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var assets: [PHAsset] = []

    private let cols = [GridItem(.flexible(), spacing: 3), GridItem(.flexible(), spacing: 3), GridItem(.flexible(), spacing: 3), GridItem(.flexible(), spacing: 3)]

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Button(action: { presentation.wrappedValue.dismiss() }) {
                    ChatIco.close(.white, side: 18 * scale).frame(width: 36 * scale, height: 36 * scale)
                }
                .buttonStyle(.plain)
                Spacer()
                AppText(Copy.t(.inboxGallery), style: Type.labelStrong, color: .white, sizeOverride: 16)
                Spacer()
                Color.clear.frame(width: 36 * scale, height: 36 * scale)
            }
            .padding(.horizontal, 12 * scale)
            .padding(.top, insets.top + 8 * scale)
            ScrollView {
                LazyVGrid(columns: cols, spacing: 3) {
                    ForEach(assets, id: \.localIdentifier) { asset in
                        GalleryThumbView(asset: asset, edge: 220)
                            .aspectRatio(1, contentMode: .fill)
                            .clipped()
                            .onTapGesture {
                                if asset.mediaType == .video {
                                    PHImageManager.default().requestAVAsset(forVideo: asset, options: nil) { av, _, _ in
                                        guard let url = (av as? AVURLAsset)?.url else { return }
                                        DispatchQueue.main.async {
                                            onPick(url)
                                            presentation.wrappedValue.dismiss()
                                        }
                                    }
                                } else {
                                    exportPhotoAsset(asset) { url in
                                        onPick(url)
                                        presentation.wrappedValue.dismiss()
                                    }
                                }
                            }
                    }
                }
                .padding(6 * scale)
            }
        }
        .background(Color(rgb: 0x0C0C0E).ignoresSafeArea())
        .onAppear { load() }
    }

    private func load() {
        PHPhotoLibrary.requestAuthorization(for: .readWrite) { status in
            guard status == .authorized || status == .limited else { return }
            let opts = PHFetchOptions()
            opts.sortDescriptors = [NSSortDescriptor(key: "creationDate", ascending: false)]
            opts.fetchLimit = 160
            let result = PHAsset.fetchAssets(with: opts)
            var out: [PHAsset] = []
            result.enumerateObjects { asset, _, _ in out.append(asset) }
            DispatchQueue.main.async { assets = out }
        }
    }
}

