import SwiftUI

struct HomeView: View {
    let active: Bool
    let device: DeviceClass

    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.feedBottomReserve) private var reserve
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    @State private var lane: HomeLane = .forYou
    @State private var muted = false
    @State private var index = 0
    @State private var liked: Set<Int> = []
    @State private var saved: Set<Int> = []
    @State private var followed: Set<String> = ["@maya_creates", "@leo_street"]
    @State private var drag: CGFloat = 0

    var body: some View {
        let posts: [FeedPost] = {
            switch lane {
            case .live: return []
            case .following: return FeedStore.following(followed).data?.items ?? []
            case .forYou: return FeedStore.forYou().data?.items ?? []
            }
        }()
        let live = lane == .live ? (FeedStore.live().data ?? []) : []

        ZStack {
            Color.black.ignoresSafeArea()

            switch lane {
            case .live:
                LiveGridView(tiles: live)
                    .padding(.top, insets.top + 56 * scale)
            case .following, .forYou:
                if posts.isEmpty {
                    if lane == .following { emptyFollowing }
                } else {
                    pager(posts)
                    muteButton
                    dots(posts.count)
                }
            }

            topBar
        }
        .onChange(of: lane) { _ in index = 0; drag = 0 }
    }

    private var topBar: some View {
        VStack {
            HStack {
                Button(action: {}) {
                    Icon.search(22 * scale, tint: .white)
                        .frame(minWidth: 44, minHeight: 44)
                }
                .buttonStyle(PressScaleStyle())
                Spacer()
                Button(action: {}) {
                    VectorCanvas(
                        [
                            .data("M11 3C7.5 3 4.5 5.7 4.5 9v4.5L2.5 16h17l-2-2.5V9C17.5 5.7 14.5 3 11 3z", .stroke(.white, 1.8)),
                            .data("M9 17.5a2 2 0 004 0", .stroke(.white, 1.8)),
                        ],
                        viewport: 22,
                        side: 22 * scale
                    )
                    .frame(minWidth: 44, minHeight: 44)
                }
                .buttonStyle(PressScaleStyle())
            }
            .padding(.horizontal, 14 * scale)
            .overlay(
                HStack(spacing: 0) {
                    laneTab(Copy.t(.homeFollowing), .following)
                    laneTab(Copy.t(.homeForYou), .forYou, larger: true)
                    laneTab(Copy.t(.homeLive), .live, liveDot: true)
                }
            )
            .padding(.top, insets.top + 6 * scale)
            Spacer()
        }
        .allowsHitTesting(true)
    }

    private func laneTab(_ label: String, _ value: HomeLane, larger: Bool = false, liveDot: Bool = false) -> some View {
        let on = lane == value
        return Button(action: { lane = value }) {
            VStack(spacing: 4 * scale) {
                HStack(spacing: 5 * scale) {
                    if liveDot {
                        Circle().fill(Dark.accent).frame(width: 6 * scale, height: 6 * scale)
                    }
                    AppText(
                        label,
                        style: on ? Type.labelBold : Type.label,
                        color: on ? .white : Color.white.opacity(0.5),
                        sizeOverride: (on || larger) ? 16 : 14
                    )
                }
                Capsule()
                    .fill(on ? Color.white : Color.clear)
                    .frame(width: 22 * scale, height: 2.5 * scale)
            }
            .padding(.horizontal, 14 * scale)
            .frame(minHeight: 44)
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.96))
    }

    private func pager(_ posts: [FeedPost]) -> some View {
        GeometryReader { geo in
            let height = geo.size.height
            let extra = active ? device.pagerNeighbours : 0
            let start = max(0, index - extra)
            let end = min(posts.count - 1, index + extra)
            ZStack {
                ForEach(start...end, id: \.self) { i in
                    let post = posts[i]
                    FeedPageView(
                        post: post,
                        liked: liked.contains(post.id),
                        saved: saved.contains(post.id),
                        followed: followed.contains(post.creator.handle),
                        spin: active && !muted && !reduceMotion && device != .low,
                        onLike: { toggle(&liked, post.id) },
                        onSave: { toggle(&saved, post.id) },
                        onFollow: { toggle(&followed, post.creator.handle) }
                    )
                    .offset(y: CGFloat(i - index) * height + drag)
                }
            }
            .clipped()
            .gesture(pagerDrag(height: height, count: posts.count))
        }
        .ignoresSafeArea()
    }

    private func pagerDrag(height: CGFloat, count: Int) -> some Gesture {
        DragGesture()
            .onChanged { value in
                guard active else { return }
                drag = value.translation.height
            }
            .onEnded { value in
                let delta = value.translation.height
                withAnimation(.interactiveSpring(response: 0.28, dampingFraction: 0.86)) {
                    if delta < -60, index < count - 1 { index += 1 }
                    else if delta > 60, index > 0 { index -= 1 }
                    drag = 0
                }
            }
    }

    private var muteButton: some View {
        VStack {
            HStack {
                Spacer()
                Button(action: { muted.toggle() }) {
                    VectorCanvas(
                        muted
                            ? [
                                .data("M8 2.5L4 6H1v4h3l4 3.5V2.5z", .stroke(.white, 1.4)),
                                .data("M12 5L15 11M15 5L12 11", .stroke(.white, 1.4)),
                            ]
                            : [
                                .data("M8 2.5L4 6H1v4h3l4 3.5V2.5z", .stroke(.white, 1.4)),
                                .data("M11 5.5C12 6.5 12.5 7.2 12.5 8s-.5 1.5-1.5 2.5M13 3.5C15 5.5 15.5 6.7 15.5 8S15 10.5 13 12.5", .stroke(.white, 1.4)),
                            ],
                        viewport: 16,
                        side: 16 * scale
                    )
                    .frame(width: 34 * scale, height: 34 * scale)
                    .background(Color.black.opacity(0.45))
                    .clipShape(Circle())
                }
                .buttonStyle(PressScaleStyle(pressedScale: 0.92))
                .padding(.trailing, 14 * scale)
            }
            .padding(.top, insets.top + 64 * scale)
            Spacer()
        }
    }

    private func dots(_ count: Int) -> some View {
        Group {
            if count > 1 {
                HStack {
                    Spacer()
                    VStack(spacing: 4 * scale) {
                        ForEach(0..<count, id: \.self) { i in
                            Capsule()
                                .fill(i == index ? Color.white : Color.white.opacity(0.3))
                                .frame(width: 3 * scale, height: (i == index ? 16 : 4) * scale)
                        }
                    }
                    .padding(.trailing, 6 * scale)
                }
            }
        }
    }

    private var emptyFollowing: some View {
        VStack(spacing: 12 * scale) {
            VectorCanvas(
                [
                    .circle(28, 20, 12, .stroke(Color.white.opacity(0.3), 2)),
                    .data("M8 48C8 38 17 32 28 32s20 6 20 16", .stroke(Color.white.opacity(0.3), 2)),
                ],
                viewport: 56,
                side: 56 * scale
            )
            AppText(Copy.t(.homeFollowEmpty), style: Type.label, color: Color.white.opacity(0.5), alignment: .center)
                .padding(.horizontal, 32 * scale)
        }
    }
}

struct FeedPageView: View {
    let post: FeedPost
    let liked: Bool
    let saved: Bool
    let followed: Bool
    let spin: Bool
    let onLike: () -> Void
    let onSave: () -> Void
    let onFollow: () -> Void

    @Environment(\.uiScale) private var scale
    @Environment(\.feedBottomReserve) private var reserve

    var body: some View {
        let color = Color(rgb: post.creator.color)
        ZStack {
            LinearGradient(
                colors: [color.opacity(0.85), .black, color.opacity(0.45)],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            AppText(post.creator.initials, style: Type.wordmark, color: Color.white.opacity(0.18), sizeOverride: 96)

            VStack {
                LinearGradient(colors: [Color.black.opacity(0.72), .clear], startPoint: .top, endPoint: .bottom)
                    .frame(height: 180 * scale)
                Spacer()
                LinearGradient(
                    colors: [.clear, Color.black.opacity(0.4), Color.black.opacity(0.88)],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .frame(height: 340 * scale)
            }
            .allowsHitTesting(false)

            HStack(alignment: .bottom) {
                VStack(alignment: .leading, spacing: 5 * scale) {
                    HStack(spacing: 6 * scale) {
                        AppText(post.creator.handle, style: Type.labelBold, color: .white, sizeOverride: 15)
                        if post.creator.verified {
                            VectorCanvas(
                                [
                                    .circle(7, 7, 7, .fill(Dark.primary)),
                                    .data("M4 7l2 2 4-4", .stroke(.white, 1.6)),
                                ],
                                viewport: 14,
                                side: 14 * scale
                            )
                        }
                    }
                    AppText(
                        post.description.count > 90 ? String(post.description.prefix(90)) + "…" : post.description,
                        style: Type.caption,
                        color: Color.white.opacity(0.88)
                    )
                    HStack(spacing: 8 * scale) {
                        VectorCanvas(
                            [
                                .circle(7, 7, 5, .stroke(Color.white.opacity(0.7), 1.2)),
                                .circle(7, 7, 2, .fill(Color.white.opacity(0.7))),
                            ],
                            viewport: 14,
                            side: 14 * scale
                        )
                        AppText(post.sound, style: Type.label, color: Color.white.opacity(0.75), sizeOverride: 12, lineLimit: 1)
                    }
                }
                .padding(.leading, 14 * scale)
                Spacer(minLength: 68 * scale)
            }
            .padding(.bottom, reserve + 10 * scale)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading)

            VStack(spacing: 20 * scale) {
                ZStack(alignment: .bottom) {
                    Circle()
                        .fill(color)
                        .overlay(Circle().stroke(Color.white, lineWidth: 2 * scale))
                        .frame(width: 48 * scale, height: 48 * scale)
                        .overlay(AppText(post.creator.initials, style: Type.labelBold, color: .white, sizeOverride: 15))
                    Button(action: onFollow) {
                        Text(followed ? "✓" : "+")
                            .font(.system(size: 11 * scale, weight: .bold))
                            .foregroundColor(.white)
                            .frame(width: 20 * scale, height: 20 * scale)
                            .background(followed ? Dark.primary : Dark.accent)
                            .clipShape(Circle())
                            .overlay(Circle().stroke(Color.black, lineWidth: 2 * scale))
                    }
                    .buttonStyle(PressScaleStyle(pressedScale: 0.9))
                    .offset(y: 8 * scale)
                }
                .padding(.bottom, 4 * scale)

                action(post.likes, liked, Dark.accent, onLike) {
                    VectorCanvas(
                        [.data("M16 27S5 20 5 12.5C5 9.4 7.5 7 10.5 7c1.8 0 3.5.9 4.6 2.3a2 2 0 002.8 0C18.5 8 20.2 7 22 7c3 0 5.5 2.4 5.5 5.5C27.5 20 16 27 16 27z", liked ? .fill(Dark.accent) : .stroke(.white, 1.8))],
                        viewport: 32,
                        side: 32 * scale
                    )
                }
                action(post.comments, false, .white, {}) {
                    VectorCanvas([.data("M4 4h22v18H17l-4 4-4-4H4V4z", .stroke(.white, 1.8))], viewport: 30, side: 30 * scale)
                }
                action(post.saves, saved, Color(rgb: 0xFBBF24), onSave) {
                    VectorCanvas(
                        [.data("M3 3h20v24l-10-7L3 27V3z", saved ? .fill(Color(rgb: 0xFBBF24)) : .stroke(.white, 1.8))],
                        viewport: 26,
                        side: 26 * scale
                    )
                }
                action(post.shares, false, .white, {}) {
                    VectorCanvas(
                        [
                            .circle(20, 5, 3, .stroke(.white, 1.8)),
                            .circle(6, 14, 3, .stroke(.white, 1.8)),
                            .circle(20, 23, 3, .stroke(.white, 1.8)),
                            .data("M9 12.5l8-6M9 15.5l8 6", .stroke(.white, 1.8)),
                        ],
                        viewport: 28,
                        side: 28 * scale
                    )
                }

                ZStack {
                    Circle()
                        .fill(LinearGradient(colors: [Color(rgb: 0x1A1A2E), color], startPoint: .topLeading, endPoint: .bottomTrailing))
                    Circle()
                        .stroke(Color.white.opacity(0.12), lineWidth: 3 * scale)
                    Circle()
                        .fill(Color(rgb: 0x0D0D1A))
                        .overlay(Circle().stroke(Color.white.opacity(0.25), lineWidth: 2 * scale))
                        .frame(width: 14 * scale, height: 14 * scale)
                }
                .frame(width: 46 * scale, height: 46 * scale)
                .rotationEffect(.degrees(spin ? 360 : 0))
                .animation(spin ? .linear(duration: 8).repeatForever(autoreverses: false) : .default, value: spin)
            }
            .padding(.trailing, 10 * scale)
            .padding(.bottom, reserve + 24 * scale)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing)
        }
        .contentShape(Rectangle())
        .onTapGesture(count: 2, perform: onLike)
    }

    private func action<G: View>(
        _ label: String,
        _ on: Bool,
        _ color: Color,
        _ tap: @escaping () -> Void,
        @ViewBuilder glyph: () -> G
    ) -> some View {
        Button(action: tap) {
            VStack(spacing: 4 * scale) {
                glyph()
                AppText(label, style: Type.labelBold, color: on ? color : .white, sizeOverride: 12)
            }
            .frame(minWidth: 44, minHeight: 44)
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.92))
    }
}

struct LiveGridView: View {
    let tiles: [LiveTile]
    @Environment(\.uiScale) private var scale
    @Environment(\.feedBottomReserve) private var reserve

    private let columns = [GridItem(.flexible(), spacing: 3), GridItem(.flexible(), spacing: 3)]

    var body: some View {
        ScrollView {
            LazyVGrid(columns: columns, spacing: 3 * scale) {
                ForEach(tiles) { tile in
                    let color = Color(rgb: tile.color)
                    ZStack(alignment: .bottomLeading) {
                        LinearGradient(colors: [color, .black], startPoint: .top, endPoint: .bottom)
                        LinearGradient(colors: [.clear, Color.black.opacity(0.75)], startPoint: .center, endPoint: .bottom)
                        VStack(alignment: .leading, spacing: 2 * scale) {
                            AppText(tile.name, style: Type.labelBold, color: .white, sizeOverride: 13)
                            AppText(tile.category, style: Type.caption, color: Color.white.opacity(0.65), sizeOverride: 11)
                        }
                        .padding(8 * scale)
                        VStack {
                            HStack {
                                AppText(Copy.t(.liveBadge), style: Type.labelBold, color: .white, sizeOverride: 10)
                                    .padding(.horizontal, 7 * scale)
                                    .padding(.vertical, 2 * scale)
                                    .background(Dark.accent)
                                    .clipShape(RoundedRectangle(cornerRadius: 5 * scale, style: .continuous))
                                Spacer()
                                AppText(tile.viewers, style: Type.caption, color: .white, sizeOverride: 10)
                                    .padding(.horizontal, 7 * scale)
                                    .padding(.vertical, 2 * scale)
                                    .background(Color.black.opacity(0.55))
                                    .clipShape(Capsule())
                            }
                            .padding(8 * scale)
                            Spacer()
                        }
                    }
                    .aspectRatio(9 / 14, contentMode: .fit)
                    .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                }
            }
            .padding(.horizontal, 3 * scale)
            .padding(.bottom, reserve)
        }
    }
}

private func toggle<T: Hashable>(_ set: inout Set<T>, _ value: T) {
    if set.contains(value) { set.remove(value) } else { set.insert(value) }
}
