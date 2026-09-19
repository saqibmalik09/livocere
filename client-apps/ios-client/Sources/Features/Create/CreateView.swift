import SwiftUI
import AVFoundation
import Photos

private enum CreateLane { case post, live }
private enum ShootMode: CaseIterable { case fifteen, sixty, fiveMin, photo, text }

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

struct CreateView: View {
    var active: Bool
    var onClose: () -> Void
    @State private var lane = CreateLane.post
    @State private var closing = false
    @State private var slide: CGFloat = 1

    var body: some View {
        GeometryReader { geo in
            ZStack {
                if lane == .live {
                    CreateLiveFlow(active: active && !closing, onClose: dismiss, onPost: { lane = .post })
                } else {
                    PostStudio(active: active && !closing, onClose: dismiss, onLive: { lane = .live })
                }
            }
            .offset(x: geo.size.width * slide)
            .opacity(0.9 + 0.1 * (1 - Double(slide)))
        }
        .ignoresSafeArea()
        .onAppear {
            withAnimation(.easeInOut(duration: 0.38)) { slide = 0 }
        }
    }

    private func dismiss() {
        guard !closing else { return }
        closing = true
        withAnimation(.easeInOut(duration: 0.36)) { slide = 1 }
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.36) { onClose() }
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
    @State private var mode = ShootMode.fifteen
    @State private var lens = 0
    @State private var more = false
    @State private var text = ""
    @State private var camOk = AVCaptureDevice.authorizationStatus(for: .video) == .authorized
    @State private var thumb: URL?
    @State private var captured: URL?
    @State private var recording = false
    @State private var elapsed = 0
    @State private var pick = false
    @State private var grid = false
    @State private var timerSec = 0
    @ObservedObject private var session = CreateSession.shared

    private var cameraNeed: Bool { active && mode != .text }
    private var capSec: Int {
        switch mode {
        case .fiveMin: return 300
        case .sixty: return 60
        case .fifteen: return 15
        default: return 0
        }
    }

    var body: some View {
        ZStack {
            CreateTokens.scrim.ignoresSafeArea()
            // Figma viewfinder: below top chrome, rounded top — resizeAspectFill stays sharp.
            VStack(spacing: 0) {
                Color.clear.frame(height: insets.top + 56 * scale)
                Group {
                    if mode == .text {
                        textPane
                    } else {
                        ZStack {
                            CameraPreview(front: front, enabled: cameraNeed && camOk, snap: snap)
                            if lens > 0 && mode != .photo {
                                Lens[lens].wash.allowsHitTesting(false)
                            }
                            if grid {
                                gridOverlay.allowsHitTesting(false)
                            }
                        }
                    }
                }
                .clipShape(RoundedRectangle(cornerRadius: 20 * scale, style: .continuous))
                .clipped()
            }
            .ignoresSafeArea(edges: .bottom)

            if flash {
                Color.white.opacity(0.08).ignoresSafeArea().allowsHitTesting(false)
            }
            VStack(spacing: 0) {
                topBar.padding(.top, insets.top + 6 * scale)
                Spacer(minLength: 0)
            }
            if mode != .text && !recording { sideTools }
            if recording {
                AppText(clock(elapsed), style: Type.labelBold, color: .white, sizeOverride: 16)
                    .padding(.horizontal, 18 * scale)
                    .padding(.vertical, 6 * scale)
                    .background(CreateTokens.chipFill)
                    .clipShape(Capsule())
                    .padding(.top, insets.top + 100 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            }
            if captured != nil {
                AppText(Copy.t(.createSaved), style: Type.label, color: .white, sizeOverride: 12)
                    .padding(.horizontal, 12 * scale)
                    .padding(.vertical, 6 * scale)
                    .background(Color.black.opacity(0.55))
                    .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
                    .padding(.top, insets.top + 100 * scale)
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
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                elapsed = Int(Date().timeIntervalSince(start))
                if capSec > 0 && elapsed >= capSec {
                    recording = false
                    snap.capture { url in
                        captured = url
                        session.submit(CreateDraft(kind: .video, localURL: url, durationSec: elapsed, lensId: lens))
                    }
                    return
                }
            }
        }
        .sheet(isPresented: $pick) {
            DeviceGallery { url in
                thumb = url
                captured = url
                session.submit(CreateDraft(kind: mode == .photo ? .photo : .video, localURL: url, lensId: lens))
            }
        }
    }

    private var textPane: some View {
        ZStack {
            Color(rgb: 0x0A0A0C)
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
            hit { onClose() } icon: { CreateIco.close(.white, side: 18 * scale) }
            Spacer()
            HStack(spacing: 7 * scale) {
                CreateIco.music(.white, side: 14 * scale)
                AppText(Copy.t(.createAddSound), style: Type.label, color: .white, sizeOverride: 13)
            }
            .padding(.horizontal, 16 * scale)
            .padding(.vertical, 9 * scale)
            .background(CreateTokens.glass)
            .clipShape(Capsule())
            Spacer()
            hit { front.toggle() } icon: { CreateIco.flipCam(.white, side: 20 * scale) }
        }
        .padding(.horizontal, 16 * scale)
        .padding(.vertical, 8 * scale)
        .background(CreateTokens.topBarScrim)
    }

    private var sideTools: some View {
        VStack(spacing: 18 * scale) {
            labeledTool(Copy.t(flash ? .createFlashOn : .createFlashOff), active: flash) {
                flash.toggle()
            } icon: { CreateIco.flash(.white, side: 22 * scale, off: !flash) }
            labeledTool(Copy.t(.createTimer), active: timerSec > 0) {
                timerSec = timerSec == 0 ? 3 : (timerSec == 3 ? 10 : 0)
            } icon: { CreateIco.timer(.white, side: 22 * scale) }
            labeledTool(Copy.t(.createGrid), active: grid) {
                grid.toggle()
            } icon: { CreateIco.grid(grid ? .white : CreateTokens.toolDim, side: 22 * scale) }
            labeledTool(Copy.t(.createSpeed)) { } icon: { CreateIco.speed(.white, side: 22 * scale) }
            labeledTool(Copy.t(.createBeauty)) { more.toggle() } icon: { CreateIco.beauty(.white, side: 22 * scale) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
        .padding(.top, insets.top + 108 * scale)
        .padding(.trailing, 12 * scale)
    }

    private var bottomChrome: some View {
        VStack(spacing: 12 * scale) {
            if !recording { modeRail }
            ZStack {
                if !recording {
                    ZStack {
                        Circle().fill(Color(rgb: 0x333333))
                        if let thumb { FileThumb(url: thumb) }
                    }
                    .frame(width: 52 * scale, height: 52 * scale)
                    .clipShape(Circle())
                    .overlay(Circle().stroke(CreateTokens.galleryRing, lineWidth: 2.5 * scale))
                    .onTapGesture { pick = true }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                HStack(spacing: 12 * scale) {
                    if mode != .photo && mode != .text {
                        ForEach(Lens.filter { $0.id != 0 }.prefix(2)) { f in
                            let on = lens == f.id
                            Circle()
                                .fill(f.wash.opacity(1))
                                .frame(width: (on ? 44 : 36) * scale, height: (on ? 44 : 36) * scale)
                                .overlay(Circle().stroke(Color.white, lineWidth: on ? 2.5 * scale : 0))
                                .onTapGesture { lens = f.id }
                        }
                    }
                    Button(action: shutter) {
                        ZStack {
                            if recording && capSec > 0 {
                                Circle()
                                    .stroke(Color.white.opacity(0.2), lineWidth: 3.5 * scale)
                                    .frame(width: 84 * scale, height: 84 * scale)
                                Circle()
                                    .trim(from: 0, to: CGFloat(elapsed) / CGFloat(capSec))
                                    .stroke(Color.white.opacity(0.65), style: StrokeStyle(lineWidth: 3.5 * scale, lineCap: .round))
                                    .rotationEffect(.degrees(-90))
                                    .frame(width: 84 * scale, height: 84 * scale)
                                    .animation(.linear(duration: 1), value: elapsed)
                            }
                            if recording {
                                Circle().fill(CreateTokens.recordWash)
                                RoundedRectangle(cornerRadius: 5 * scale, style: .continuous)
                                    .fill(Color.white.opacity(0.92))
                                    .frame(width: 22 * scale, height: 22 * scale)
                            } else {
                                Circle().stroke(Color.white, lineWidth: (mode == .photo || mode == .text ? 7 : 6) * scale)
                                if mode != .photo && mode != .text {
                                    Circle().fill(CreateTokens.recordAccent)
                                        .frame(width: 44 * scale, height: 44 * scale)
                                }
                            }
                        }
                        .frame(width: 92 * scale, height: 92 * scale)
                    }
                    .buttonStyle(PressScaleStyle(pressedScale: 0.92))
                    if mode != .photo && mode != .text {
                        let clearOn = lens == 0
                        Circle()
                            .fill(Color(rgb: 0xEEEEEE))
                            .frame(width: (clearOn ? 44 : 36) * scale, height: (clearOn ? 44 : 36) * scale)
                            .overlay(Circle().stroke(Color.white, lineWidth: clearOn ? 2.5 * scale : 0))
                            .onTapGesture { lens = 0 }
                        if let f = Lens.first(where: { $0.id == 3 }) {
                            let on = lens == f.id
                            Circle()
                                .fill(f.wash.opacity(1))
                                .frame(width: (on ? 44 : 36) * scale, height: (on ? 44 : 36) * scale)
                                .overlay(Circle().stroke(Color.white, lineWidth: on ? 2.5 * scale : 0))
                                .onTapGesture { lens = f.id }
                        }
                    }
                }
            }
            .padding(.horizontal, 28 * scale)
            .frame(height: 88 * scale)

            if !recording {
                HStack(spacing: 36 * scale) {
                    laneTab(Copy.t(.createPost), active: true) {}
                    laneTab(Copy.t(.createGoLive), active: false, onClick: onLive)
                }
                .padding(.top, 4 * scale)
            } else {
                Color.clear.frame(height: 36 * scale)
            }
        }
        .padding(.bottom, insets.bottom + 8 * scale)
        .padding(.top, 16 * scale)
        .frame(maxWidth: .infinity)
        .background(CreateTokens.bottomFade)
    }

    private var modeRail: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 4 * scale) {
                ForEach(ShootMode.allCases, id: \.self) { m in
                    let on = mode == m
                    AppText(modeLabel(m), style: on ? Type.labelBold : Type.label, color: on ? CreateTokens.modeOnFg : CreateTokens.modeOffFg, sizeOverride: on ? 15 : 14)
                        .padding(.horizontal, (on ? 14 : 10) * scale)
                        .padding(.vertical, 5 * scale)
                        .background(on ? CreateTokens.modeOnBg : Color.clear)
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
                        Rectangle().stroke(CreateTokens.gridLine, lineWidth: 0.5)
                    }
                }
            }
        }
    }

    private func hit(action: @escaping () -> Void, @ViewBuilder icon: () -> some View) -> some View {
        Button(action: action) {
            icon()
                .frame(width: 40 * scale, height: 40 * scale)
                .background(CreateTokens.glass)
                .clipShape(Circle())
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.92))
    }

    private func labeledTool(
        _ label: String,
        active: Bool = false,
        action: @escaping () -> Void,
        @ViewBuilder icon: () -> some View
    ) -> some View {
        Button(action: action) {
            VStack(spacing: 4 * scale) {
                icon()
                AppText(label, style: Type.micro, color: active ? .white : CreateTokens.toolMuted, sizeOverride: 10)
            }
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.92))
    }

    private func laneTab(_ label: String, active: Bool, onClick: @escaping () -> Void) -> some View {
        Button(action: onClick) {
            VStack(spacing: 3 * scale) {
                AppText(label, style: active ? Type.labelBold : Type.label, color: active ? CreateTokens.laneActive : CreateTokens.laneIdle, sizeOverride: active ? 17 : 15)
                Capsule()
                    .fill(active ? Color.white : Color.clear)
                    .frame(width: 20 * scale, height: 2.5 * scale)
            }
            .padding(.horizontal, 8 * scale)
            .padding(.vertical, 4 * scale)
        }
        .buttonStyle(.plain)
    }

    private func modeLabel(_ m: ShootMode) -> String {
        switch m {
        case .fiveMin: return Copy.t(.create5m)
        case .sixty: return Copy.t(.create60s)
        case .fifteen: return Copy.t(.create15s)
        case .photo: return Copy.t(.createPhoto)
        case .text: return Copy.t(.createText)
        }
    }

    private func shutter() {
        switch mode {
        case .text:
            guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
            session.submit(CreateDraft(kind: .text, text: text.trimmingCharacters(in: .whitespacesAndNewlines)))
            captured = nil
        case .photo:
            snap.capture { url in
                captured = url
                session.submit(CreateDraft(kind: .photo, localURL: url, lensId: lens))
            }
        default:
            if recording {
                recording = false
                snap.capture { url in
                    captured = url
                    session.submit(CreateDraft(kind: .video, localURL: url, durationSec: elapsed, lensId: lens))
                }
            } else if timerSec > 0 {
                elapsed = 0
                DispatchQueue.main.asyncAfter(deadline: .now() + Double(timerSec)) {
                    if active { recording = true }
                }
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
                    CreateIco.close(.white, side: 18 * scale).frame(width: 36 * scale, height: 36 * scale)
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
            var list: [PHAsset] = []
            result.enumerateObjects { asset, _, _ in list.append(asset) }
            DispatchQueue.main.async { assets = list }
        }
    }
}
