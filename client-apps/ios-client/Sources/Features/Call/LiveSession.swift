import AVFoundation
import Foundation
import SwiftUI
import UIKit

enum LiveRole: Equatable { case host, guest, viewer }
enum LivePhase: Equatable { case connecting, live, reconnecting, ended }

struct LiveUi: Equatable {
    var roomId: Int64
    var role: LiveRole
    var phase: LivePhase
    var room: LiveRoomData
    /// sfu | hls — how this device receives (viewers) or sends (host/guest).
    var transport: String
    /// CDN playlist for HLS viewers; empty on the SFU path.
    var hlsUrl = ""
    var viewers: Int64 = 0
    var muted = false
    var cameraOff = false
    var endReason = ""
}

/// One live room at a time on this device: hosting, sitting as a guest, or
/// watching. The host and the first N viewers ride the SFU; the crowd rides
/// LL-HLS from the CDN, which is how a million people watch without a million
/// media sessions. Viewer counts and guest invites arrive on the user stream.
@MainActor
final class LiveSession: ObservableObject {
    static let shared = LiveSession()

    @Published private(set) var state: LiveUi?

    private var engine: RtcEngine?
    private var room: RtcRoom?
    private var hold: Task<Void, Never>?
    private var attached = false
    private var session = 0

    private init() {}

    func attach() {
        guard !attached else { return }
        attached = true
        LiveFeed.shared.listenCall { [weak self] ev in self?.onEvent(ev) }
    }

    /// Start broadcasting. Fails closed with an explicit reason instead of a dead camera.
    func goLive(video: Bool, title: String) {
        if let s = state, s.phase != .ended { return }
        session += 1
        let mine = session
        var seed = LiveRoomData(); seed.kind = video ? "video" : "audio"; seed.title = title
        state = LiveUi(roomId: 0, role: .host, phase: .connecting, room: seed, transport: "sfu")
        hold = Task { await LiveFeed.shared.hold() }
        Task {
            let r = await Xani.calls.liveStart(kind: video ? "video" : "audio", title: title)
            guard mine == session else { return }
            guard r.ok, let data = r.value else { fail(r.code == "already_live" ? "already_live" : (r.code.isEmpty ? "failed" : r.code)); return }
            update { $0.roomId = data.room.id; $0.room = data.room; $0.hlsUrl = data.hlsUrl }
            guard let sfu = data.sfu else { fail("live_unavailable"); return }
            join(sfu, publish: true, video: video)
        }
    }

    /// Watch. The server picks SFU or HLS; the UI renders whichever it got.
    func watch(roomId: Int64) {
        if let s = state, s.roomId == roomId, s.phase != .ended { return }
        leave()
        session += 1
        let mine = session
        var seed = LiveRoomData(); seed.id = roomId
        state = LiveUi(roomId: roomId, role: .viewer, phase: .connecting, room: seed, transport: "hls")
        hold = Task { await LiveFeed.shared.hold() }
        Task {
            let r = await Xani.calls.liveJoin(roomId)
            guard mine == session else { return }
            guard r.ok, let data = r.value else { fail(r.statusCode == 410 ? "live_ended" : (r.code.isEmpty ? "failed" : r.code)); return }
            update { $0.room = data.room; $0.viewers = data.room.viewers; $0.transport = data.mode; $0.hlsUrl = data.hlsUrl }
            if data.mode == "sfu", let sfu = data.sfu {
                join(sfu, publish: false, video: true)
            } else if data.hlsUrl.isEmpty {
                fail("live_unavailable")
            } else {
                // HLS: the player view owns playback; the session is live once the URL is known.
                update { $0.phase = .live }
            }
        }
    }

    /// Host ends for everyone; guest/viewer just leaves.
    func leave() {
        guard let ui = state else { return }
        teardown()
        state = nil
        guard ui.roomId != 0 else { return }
        Task {
            if ui.role == .host { await Xani.calls.liveEnd(ui.roomId) } else { await Xani.calls.liveLeave(ui.roomId, mode: ui.transport) }
        }
    }

    func toggleMute() {
        guard let ui = state, ui.role != .viewer else { return }
        update { $0.muted = !ui.muted }
        room?.setMuted(!ui.muted)
    }

    func toggleCamera() {
        guard let ui = state, ui.role != .viewer else { return }
        update { $0.cameraOff = !ui.cameraOff }
        room?.setVideoEnabled(ui.cameraOff)
    }

    func switchCamera() { room?.switchCamera() }

    /// Host invites a viewer up as a guest (they get `live_guest` with an SFU seat).
    func inviteGuest(_ userId: Int64) {
        guard let ui = state, ui.role == .host, ui.roomId != 0 else { return }
        Task { await Xani.calls.liveGuest(ui.roomId, userId: userId) }
    }

    func localView() -> UIView? { room?.localView() }

    /// Host's stream for SFU viewers/guests; nil on the HLS path.
    func hostView() -> UIView? {
        guard let hostId = state?.room.hostId, hostId != 0 else { return nil }
        return room?.remoteView(userId: hostId)
    }

    // MARK: - internals

    private func onEvent(_ e: CallEvent) {
        guard let ui = state else { return }
        switch e {
        case .liveViewers(let roomId, let viewers):
            if roomId == ui.roomId { update { $0.viewers = viewers } }
        case .liveEnded(let roomId, let reason):
            if roomId == ui.roomId {
                teardown()
                update { $0.phase = .ended; $0.endReason = reason.isEmpty ? "ended" : reason }
            }
        case .liveGuest(let roomId, let sfu):
            if roomId == ui.roomId, ui.role == .viewer {
                // Promoted: swap the viewer seat for a publishing one.
                room?.close(); room = nil
                update { $0.role = .guest; $0.transport = "sfu"; $0.phase = .connecting }
                join(sfu, publish: true, video: ui.room.kind == "video")
            }
        default:
            break
        }
    }

    private func join(_ sfu: RoomJoinData, publish: Bool, video: Bool) {
        guard let eng = engine ?? RtcEngineFactory.create() else { fail("live_unavailable"); return }
        engine = eng
        room = eng.joinRoom(url: sfu.url, token: sfu.token, video: video, publish: publish, listener: self)
    }

    private func fail(_ reason: String) {
        teardown()
        update { $0.phase = .ended; $0.endReason = reason }
    }

    private func teardown() {
        session += 1
        hold?.cancel(); hold = nil
        room?.close(); room = nil
    }

    private func update(_ f: (inout LiveUi) -> Void) {
        guard var s = state else { return }
        f(&s)
        state = s
    }
}

extension LiveSession: RtcRoomListener {
    nonisolated func room(_ room: RtcRoom, link: RtcLink) {
        Task { @MainActor in
            guard self.room === room else { return }
            switch link {
            case .connected: self.update { $0.phase = .live }
            case .disconnected, .failed: self.update { $0.phase = .reconnecting }
            case .closed: if self.state?.phase != .ended { self.update { $0.phase = .ended; $0.endReason = "lost" } }
            case .new, .connecting: break
            }
        }
    }

    nonisolated func room(_ room: RtcRoom, participants: [Int64]) {}
    nonisolated func room(_ room: RtcRoom, userId: Int64, remoteVideo present: Bool) {}
}

/// Plays the CDN live playlist with AVPlayer: hardware-decoded, no third-party
/// player. A live playlist has no position to resume, so a stall re-arms at the
/// live edge instead of seeking.
struct HlsPlayerView: UIViewRepresentable {
    let url: String

    final class PlayerView: UIView {
        override class var layerClass: AnyClass { AVPlayerLayer.self }
        var playerLayer: AVPlayerLayer { layer as! AVPlayerLayer }
        var player: AVPlayer? {
            didSet {
                playerLayer.player = player
                playerLayer.videoGravity = .resizeAspectFill
            }
        }
        var stallToken: NSObjectProtocol?
        deinit {
            if let t = stallToken { NotificationCenter.default.removeObserver(t) }
            player?.pause()
        }
    }

    func makeUIView(context: Context) -> PlayerView {
        let v = PlayerView()
        guard let u = URL(string: url) else { return v }
        let item = AVPlayerItem(url: u)
        item.preferredForwardBufferDuration = 2
        let player = AVPlayer(playerItem: item)
        player.automaticallyWaitsToMinimizeStalling = true
        v.player = player
        v.stallToken = NotificationCenter.default.addObserver(forName: .AVPlayerItemPlaybackStalled, object: item, queue: .main) { _ in
            player.seek(to: .positiveInfinity) { _ in player.play() }
        }
        player.play()
        return v
    }

    func updateUIView(_ uiView: PlayerView, context: Context) {}

    static func dismantleUIView(_ uiView: PlayerView, coordinator: ()) {
        uiView.player?.pause()
        uiView.player = nil
    }
}
