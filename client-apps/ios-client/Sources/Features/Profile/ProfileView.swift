import SwiftUI
import UIKit

struct ProfilePost: Identifiable {
    let id: Int
    let color: UInt32
    let views: String
    let rank: Float
}

struct ProfileSnapshot {
    let following: String
    let followers: String
    let likes: String
    let coins: String
    let diamonds: String
    let posts: [ProfilePost]
}

enum ProfileStore {
    static func load() -> Envelope<ProfileSnapshot> {
        .ok(
            ProfileSnapshot(
                following: "247",
                followers: "18.4K",
                likes: "1.2M",
                coins: "12,450",
                diamonds: "3,200",
                posts: [
                    ProfilePost(id: 0, color: 0x7C3AED, views: "24.3K", rank: 24.3),
                    ProfilePost(id: 1, color: 0x10B981, views: "18.1K", rank: 18.1),
                    ProfilePost(id: 2, color: 0xEC4899, views: "41.2K", rank: 41.2),
                    ProfilePost(id: 3, color: 0x0EA5E9, views: "9.7K", rank: 9.7),
                    ProfilePost(id: 4, color: 0xF59E0B, views: "32.8K", rank: 32.8),
                    ProfilePost(id: 5, color: 0x8B5CF6, views: "15.5K", rank: 15.5),
                ]
            )
        )
    }
}

enum ProfileFilter { case posts, locked, saved, liked }
enum ProfileSort { case latest, popular }

struct ProfileView: View {
    let device: DeviceClass

    @Environment(\.brand) private var brand
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.feedBottomReserve) private var reserve

    @State private var filter: ProfileFilter = .posts
    @State private var sort: ProfileSort = .latest
    @State private var showSearch = false
    @State private var query = ""
    @State private var status = Copy.t(.profileStatus)
    @State private var editing = false
    @State private var draft = Copy.t(.profileStatus)

    private let snapshot = ProfileStore.load().data

    var body: some View {
        let handle = Copy.t(.youHandle, ["wordmark": brand.wordmark])
        let posts: [ProfilePost] = {
            let raw = snapshot?.posts ?? []
            let sorted = sort == .popular ? raw.sorted { $0.rank > $1.rank } : raw
            if query.isEmpty { return sorted }
            return sorted.filter { $0.views.localizedCaseInsensitiveContains(query) }
        }()
        let columns = [GridItem(.flexible(), spacing: 2), GridItem(.flexible(), spacing: 2), GridItem(.flexible(), spacing: 2)]

        ScrollView {
            VStack(spacing: 0) {
                header(handle: handle)
                LazyVGrid(columns: columns, spacing: 2 * scale) {
                    ForEach(posts) { post in
                        ZStack(alignment: .bottomLeading) {
                            Rectangle().fill(Color(rgb: post.color))
                            HStack(spacing: 3 * scale) {
                                VectorCanvas([.data("M2 1L9 5 2 9z", .fill(.white))], viewport: 10, side: 10 * scale)
                                AppText(post.views, style: Type.labelBold, color: .white, sizeOverride: 10)
                            }
                            .padding(4 * scale)
                        }
                        .aspectRatio(9 / 14, contentMode: .fit)
                    }
                }
            }
            .padding(.bottom, reserve)
        }
        .background(Light.background.ignoresSafeArea())
        .padding(.top, insets.top)
    }

    private func header(handle: String) -> some View {
        VStack(spacing: 0) {
            HStack {
                Button(action: {}) {
                    VectorCanvas(
                        [
                            .box(2, 5, 18, 2, 1, .fill(Light.text)),
                            .box(2, 10, 18, 2, 1, .fill(Light.text)),
                            .box(2, 15, 18, 2, 1, .fill(Light.text)),
                        ],
                        viewport: 22,
                        side: 22 * scale
                    )
                    .frame(minWidth: 44, minHeight: 44)
                }
                .buttonStyle(PressScaleStyle())
                Spacer()
                AppText(handle, style: Type.labelBold, color: Light.text, sizeOverride: 16)
                Spacer()
                Button(action: {
                    showSearch.toggle()
                    if !showSearch { query = "" }
                }) {
                    Icon.search(16 * scale, tint: showSearch ? Dark.primary : Light.muted)
                        .frame(width: 34 * scale, height: 34 * scale)
                        .background(showSearch ? Dark.primary.opacity(0.1) : Light.surface)
                        .clipShape(Circle())
                        .overlay(Circle().stroke(Light.border, lineWidth: 1 * scale))
                }
                .buttonStyle(PressScaleStyle())
                Button(action: {}) {
                    VectorCanvas(
                        [
                            .circle(7, 11, 1.5, .fill(Light.text)),
                            .circle(11, 11, 1.5, .fill(Light.text)),
                            .circle(15, 11, 1.5, .fill(Light.text)),
                        ],
                        viewport: 22,
                        side: 22 * scale
                    )
                    .frame(minWidth: 44, minHeight: 44)
                }
                .buttonStyle(PressScaleStyle())
            }
            .padding(.horizontal, 20 * scale)
            .padding(.top, 14 * scale)

            if showSearch {
                HStack(spacing: 10 * scale) {
                    Icon.search(14 * scale, tint: Dark.primary)
                    TextField(Copy.t(.profileSearch), text: $query)
                        .font(.system(size: 14 * scale, weight: .medium))
                        .foregroundColor(Light.text)
                }
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 10 * scale)
                .background(Light.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                        .stroke(Light.borderStrong, lineWidth: 1 * scale)
                )
                .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
                .padding(.horizontal, 20 * scale)
                .padding(.top, 10 * scale)
            }

            VStack(spacing: 12 * scale) {
                ZStack(alignment: .bottomTrailing) {
                    Circle()
                        .fill(LinearGradient(colors: [Dark.primary, Dark.accent], startPoint: .topLeading, endPoint: .bottomTrailing))
                        .frame(width: 90 * scale, height: 90 * scale)
                        .overlay(
                            Circle()
                                .fill(Color(rgb: 0xF0EEFF))
                                .padding(3 * scale)
                                .overlay(BrandMark(side: 44 * scale))
                        )
                    Circle()
                        .fill(Color(rgb: 0x10B981))
                        .overlay(Circle().stroke(Color.white, lineWidth: 2.5 * scale))
                        .frame(width: 14 * scale, height: 14 * scale)
                        .offset(x: -4 * scale, y: -4 * scale)
                }

                HStack(spacing: 6 * scale) {
                    AppText(Copy.t(.profileName), style: Type.labelBold, color: Light.text, sizeOverride: 20)
                    HStack(spacing: 3 * scale) {
                        VectorCanvas(
                            [
                                .circle(5.5, 5.5, 5.5, .fill(Dark.primary)),
                                .data("M3 5.5l1.8 1.8 3.2-3.6", .stroke(.white, 1.5)),
                            ],
                            viewport: 11,
                            side: 11 * scale
                        )
                        AppText(Copy.t(.profileVerified), style: Type.labelBold, color: Color(rgb: 0x7C3AED), sizeOverride: 10)
                    }
                    .padding(.horizontal, 8 * scale)
                    .padding(.vertical, 2 * scale)
                    .background(Dark.primary.opacity(0.1))
                    .overlay(Capsule().stroke(Dark.primary.opacity(0.25), lineWidth: 1 * scale))
                    .clipShape(Capsule())
                }

                HStack(spacing: 6 * scale) {
                    AppText(handle, style: Type.caption, color: Light.sub)
                    Button(action: { UIPasteboard.general.string = handle }) {
                        AppText(Copy.t(.profileCopy), style: Type.labelBold, color: Color(rgb: 0x7C3AED), sizeOverride: 11)
                            .padding(.horizontal, 8 * scale)
                            .padding(.vertical, 2 * scale)
                            .background(Dark.primary.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                    }
                    .buttonStyle(PressScaleStyle())
                }

                if editing {
                    HStack(spacing: 6 * scale) {
                        TextField("", text: $draft)
                            .font(.system(size: 12 * scale))
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 10 * scale)
                            .padding(.vertical, 4 * scale)
                            .frame(width: 180 * scale)
                            .background(Light.surface)
                            .overlay(Capsule().stroke(Light.borderStrong, lineWidth: 1 * scale))
                            .clipShape(Capsule())
                            .onChange(of: draft) { value in
                                if value.count > 40 { draft = String(value.prefix(40)) }
                            }
                        Button(action: { status = draft; editing = false }) {
                            AppText(Copy.t(.profileSave), style: Type.labelBold, color: .white, sizeOverride: 11)
                                .padding(.horizontal, 10 * scale)
                                .padding(.vertical, 4 * scale)
                                .background(LinearGradient(colors: [Dark.primary, Dark.accent], startPoint: .leading, endPoint: .trailing))
                                .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                        }
                        .buttonStyle(PressScaleStyle())
                    }
                } else {
                    Button(action: { draft = status; editing = true }) {
                        AppText(status, style: Type.caption, color: Light.sub)
                            .padding(.horizontal, 12 * scale)
                            .padding(.vertical, 4 * scale)
                            .background(Light.surface)
                            .overlay(Capsule().stroke(Light.borderStrong, lineWidth: 1 * scale))
                            .clipShape(Capsule())
                    }
                    .buttonStyle(PressScaleStyle())
                }

                HStack(spacing: 0) {
                    stat(snapshot?.following ?? "", Copy.t(.profileFollowing))
                    stat(snapshot?.followers ?? "", Copy.t(.profileFollowers))
                    stat(snapshot?.likes ?? "", Copy.t(.profileLikes))
                }
                .overlay(Rectangle().fill(Light.border).frame(height: 1), alignment: .top)
                .overlay(Rectangle().fill(Light.border).frame(height: 1), alignment: .bottom)

                HStack(spacing: 10 * scale) {
                    wallet(snapshot?.coins ?? "", Copy.t(.profileCoins), Color(rgb: 0xF59E0B))
                    wallet(snapshot?.diamonds ?? "", Copy.t(.profileDiamonds), Color(rgb: 0x22D3EE))
                }

                AppText(Copy.t(.profileBio), style: Type.caption, color: Light.sub)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 14 * scale)
                    .padding(.vertical, 10 * scale)
                    .background(Light.surface)
                    .overlay(
                        RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                            .stroke(Light.border, lineWidth: 1 * scale)
                    )
                    .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))

                HStack(spacing: 8 * scale) {
                    pill(Copy.t(.profileEdit))
                    pill(Copy.t(.profileShare))
                    Button(action: {}) {
                        VectorCanvas(
                            [
                                .box(1, 1, 5, 5, 1, .stroke(Light.text, 1.3)),
                                .box(1, 10, 5, 5, 1, .stroke(Light.text, 1.3)),
                                .box(10, 1, 5, 5, 1, .stroke(Light.text, 1.3)),
                                .box(10, 10, 5, 5, 1, .stroke(Light.text, 1.3)),
                            ],
                            viewport: 16,
                            side: 16 * scale
                        )
                        .frame(width: 38 * scale, height: 38 * scale)
                        .background(Light.surface)
                        .overlay(
                            RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                                .stroke(Light.borderStrong, lineWidth: 1 * scale)
                        )
                        .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                    }
                    .buttonStyle(PressScaleStyle())
                }
            }
            .padding(.horizontal, 24 * scale)
            .padding(.top, 18 * scale)

            HStack(spacing: 0) {
                filterTab(.posts) {
                    VectorCanvas(
                        [
                            .box(2, 2, 6, 6, 1, .stroke(filter == .posts ? Dark.primary : Light.muted, 1.4)),
                            .box(10, 2, 6, 6, 1, .stroke(filter == .posts ? Dark.primary : Light.muted, 1.4)),
                            .box(2, 10, 6, 6, 1, .stroke(filter == .posts ? Dark.primary : Light.muted, 1.4)),
                            .box(10, 10, 6, 6, 1, .stroke(filter == .posts ? Dark.primary : Light.muted, 1.4)),
                        ],
                        viewport: 18,
                        side: 18 * scale
                    )
                }
                filterTab(.locked) {
                    VectorCanvas(
                        [
                            .box(5, 8, 8, 8, 2, .stroke(filter == .locked ? Dark.primary : Light.muted, 1.4)),
                            .data("M7 8V6a2 2 0 014 0v2", .stroke(filter == .locked ? Dark.primary : Light.muted, 1.4)),
                        ],
                        viewport: 18,
                        side: 18 * scale
                    )
                }
                filterTab(.saved) {
                    VectorCanvas(
                        [.data("M2 2h12v14l-6-4-6 4V2z", .stroke(filter == .saved ? Dark.primary : Light.muted, 1.4))],
                        viewport: 16,
                        side: 16 * scale
                    )
                }
                filterTab(.liked) {
                    VectorCanvas(
                        [.data("M9 15s-7-4.5-7-9A4 4 0 019 4.6 4 4 0 0116 6c0 4.5-7 9-7 9z", .stroke(filter == .liked ? Dark.primary : Light.muted, 1.4))],
                        viewport: 18,
                        side: 18 * scale
                    )
                }
            }
            .padding(.top, 14 * scale)

            if filter == .posts {
                HStack(spacing: 8 * scale) {
                    sortChip(Copy.t(.profileLatest), sort == .latest) { sort = .latest }
                    sortChip(Copy.t(.profilePopular), sort == .popular) { sort = .popular }
                    Spacer()
                }
                .padding(.horizontal, 16 * scale)
                .padding(.vertical, 8 * scale)
            }
        }
    }

    private func stat(_ value: String, _ label: String) -> some View {
        VStack(spacing: 2 * scale) {
            AppText(value, style: Type.labelBold, color: Light.text, sizeOverride: 18)
            AppText(label, style: Type.caption, color: Light.sub, sizeOverride: 11)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 10 * scale)
    }

    private func wallet(_ value: String, _ label: String, _ accent: Color) -> some View {
        VStack(spacing: 2 * scale) {
            Circle().fill(accent).frame(width: 10 * scale, height: 10 * scale)
            AppText(value, style: Type.labelBold, color: Light.text, sizeOverride: 14)
            AppText(label, style: Type.caption, color: Light.sub, sizeOverride: 10)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 10 * scale)
        .background(Light.surface)
        .overlay(
            RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                .stroke(Light.border, lineWidth: 1 * scale)
        )
        .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
    }

    private func pill(_ title: String) -> some View {
        Button(action: {}) {
            AppText(title, style: Type.labelBold, color: Light.text, sizeOverride: 13)
                .frame(maxWidth: .infinity)
                .frame(height: 38 * scale)
                .background(Light.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                        .stroke(Light.borderStrong, lineWidth: 1 * scale)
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
                    .fill(filter == value ? Dark.primary : Color.clear)
                    .frame(height: 2 * scale)
            }
            .frame(maxWidth: .infinity)
            .frame(height: 40 * scale)
        }
        .buttonStyle(PressScaleStyle())
    }

    private func sortChip(_ title: String, _ on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            AppText(title, style: Type.labelBold, color: on ? Color(rgb: 0x7C3AED) : Light.sub, sizeOverride: 12)
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 4 * scale)
                .background(on ? Dark.primary.opacity(0.08) : Color.clear)
                .overlay(
                    Capsule().stroke(on ? Dark.primary : Light.borderStrong, lineWidth: 1 * scale)
                )
                .clipShape(Capsule())
        }
        .buttonStyle(PressScaleStyle())
    }
}
