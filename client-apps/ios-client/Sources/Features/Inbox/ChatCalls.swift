import SwiftUI
import AVFoundation

struct AudioCallView: View {
    let chat: InboxChat
    let onEnd: () -> Void
    let onVideo: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var muted = false
    @State private var speaker = false
    @State private var secs = 0

    var body: some View {
        VStack {
            HStack {
                Button(action: onEnd) {
                    Circle().fill(Color.white.opacity(0.12)).frame(width: 44 * scale, height: 44 * scale)
                        .overlay(Image(systemName: "chevron.left").foregroundColor(.white))
                }
                Spacer()
                VStack {
                    AppText(chat.name, style: Type.labelBold, color: .white, sizeOverride: 17)
                    AppText(Copy.t(.inboxEncrypted), style: Type.micro, color: Color.white.opacity(0.45), sizeOverride: 11)
                }
                Spacer()
                Circle().fill(Color.white.opacity(0.12)).frame(width: 44 * scale, height: 44 * scale)
            }
            .padding(.horizontal, 16 * scale)
            .padding(.top, insets.top)
            Spacer()
            initials(chat.initials, color: chat.color, group: false, size: 140 * scale)
            AppText(secs < 2 ? Copy.t(.inboxCalling) : String(format: "%02d:%02d", secs / 60, secs % 60), style: Type.label, color: Color.white.opacity(0.55))
                .padding(.top, 16 * scale)
            Spacer()
            VStack(spacing: 16 * scale) {
                HStack {
                    callBtn(Copy.t(.inboxSpeaker), speaker, action: { speaker.toggle(); applyAudio() }) {
                        ChatIco.speaker(.white, side: 26 * scale, dim: !speaker)
                    }
                    callBtn(Copy.t(.inboxVideo), false, action: onVideo) {
                        ChatIco.video(.white, side: 26 * scale)
                    }
                    callBtn(muted ? Copy.t(.inboxUnmute) : Copy.t(.inboxMute), muted, action: { muted.toggle(); applyAudio() }) {
                        ChatIco.mute(.white, side: 26 * scale, muted: muted)
                    }
                }
                HStack {
                    callBtn(Copy.t(.inboxMore), false) {} icon: { ChatIco.moreH(.white, side: 26 * scale) }
                    callBtn(Copy.t(.inboxShare), false) {} icon: { ChatIco.share(.white, side: 26 * scale) }
                    callBtn(Copy.t(.inboxEnd), false, red: true, action: onEnd) {
                        ChatIco.hangup(.white, side: 28 * scale)
                    }
                }
            }
            .padding(20 * scale)
            .background(Color.white.opacity(0.07))
            .clipShape(RoundedRectangle(cornerRadius: 28 * scale))
            .padding(.horizontal, 12 * scale)
            .padding(.bottom, insets.bottom + 16 * scale)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(rgb: 0x1A1F2E).ignoresSafeArea())
        .onAppear { applyAudio() }
        .onDisappear {
            let s = AVAudioSession.sharedInstance()
            try? s.setActive(false, options: .notifyOthersOnDeactivation)
        }
        .onReceive(Timer.publish(every: 1, on: .main, in: .common).autoconnect()) { _ in secs += 1 }
    }

    private func applyAudio() {
        let s = AVAudioSession.sharedInstance()
        try? s.setCategory(.playAndRecord, mode: .voiceChat, options: speaker ? [.defaultToSpeaker] : [])
        try? s.setActive(true)
    }

    private func callBtn<V: View>(_ label: String, _ active: Bool, red: Bool = false, action: @escaping () -> Void, @ViewBuilder icon: () -> V) -> some View {
        Button(action: action) {
            VStack(spacing: 8 * scale) {
                Circle()
                    .fill(red ? Color(rgb: 0xEF4444) : (active ? Color.white.opacity(0.25) : Color.white.opacity(0.12)))
                    .frame(width: 64 * scale, height: 64 * scale)
                    .overlay(icon())
                AppText(label, style: Type.caption, color: Color.white.opacity(0.75), sizeOverride: 12)
            }
            .frame(maxWidth: .infinity)
        }
    }
}

struct VideoCallView: View {
    let chat: InboxChat
    let onEnd: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var muted = false
    @State private var camOff = false
    @State private var speaker = true
    @State private var front = true
    @State private var secs = 0
    @State private var camOk = false

    var body: some View {
        ZStack {
            if camOk && !camOff {
                CameraPreview(front: front, enabled: true).ignoresSafeArea()
            } else {
                Color(rgb: chat.color).opacity(0.18).ignoresSafeArea()
            }
            VStack {
                HStack(alignment: .top) {
                    VStack(alignment: .leading) {
                        AppText(chat.name, style: Type.labelBold, color: .white, sizeOverride: 17)
                        AppText(Copy.t(.inboxEncrypted), style: Type.micro, color: Color.white.opacity(0.5), sizeOverride: 11)
                    }
                    Spacer()
                    Color(rgb: chat.color)
                        .frame(width: 80 * scale, height: 112 * scale)
                        .clipShape(RoundedRectangle(cornerRadius: 14 * scale))
                        .overlay(AppText(chat.initials, style: Type.labelBold, color: .white, sizeOverride: 16))
                        .overlay(RoundedRectangle(cornerRadius: 14 * scale).stroke(Color.white.opacity(0.18), lineWidth: 2))
                        .onTapGesture { front.toggle() }
                }
                .padding(.horizontal, 16 * scale)
                .padding(.top, insets.top + 8 * scale)
                Spacer()
                HStack {
                    videoBtn { } icon: { ChatIco.moreH(.white, side: 22 * scale) }
                    videoBtn { camOff.toggle() } icon: { ChatIco.video(.white, side: 22 * scale, off: camOff) }
                    videoBtn(active: speaker) { speaker.toggle() } icon: {
                        ChatIco.speaker(speaker ? Color(rgb: 0x111111) : .white, side: 22 * scale, dim: !speaker)
                    }
                    videoBtn { muted.toggle() } icon: { ChatIco.mute(.white, side: 22 * scale, muted: muted) }
                    Button(action: onEnd) {
                        Circle().fill(Color(rgb: 0xEF4444)).frame(width: 52 * scale, height: 52 * scale)
                            .overlay(ChatIco.hangup(.white, side: 26 * scale))
                    }
                }
                .padding(12 * scale)
                .background(Color(rgb: 0x232323).opacity(0.95))
                .clipShape(Capsule())
                .padding(.horizontal, 12 * scale)
                .padding(.bottom, insets.bottom + 16 * scale)
            }
        }
        .onAppear {
            AVCaptureDevice.requestAccess(for: .video) { ok in
                DispatchQueue.main.async { camOk = ok }
            }
            AVCaptureDevice.requestAccess(for: .audio) { _ in }
        }
        .onReceive(Timer.publish(every: 1, on: .main, in: .common).autoconnect()) { _ in secs += 1 }
    }

    private func videoBtn<V: View>(active: Bool = false, action: @escaping () -> Void, @ViewBuilder icon: () -> V) -> some View {
        Button(action: action) {
            Circle()
                .fill(active ? Color.white : Color.white.opacity(0.1))
                .frame(width: 52 * scale, height: 52 * scale)
                .overlay(icon())
        }
    }
}
