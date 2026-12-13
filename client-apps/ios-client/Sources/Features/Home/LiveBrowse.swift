import SwiftUI

enum LiveCategory: String, CaseIterable {
    case follow, explore, nearby, browse, party
}

private enum PartyLane {
    case popular, pk, event
}

struct LiveBrowsePane: View {
    let tiles: [LiveTile]
    var audioOnly: Bool = false
    var onOpen: (LiveTile) -> Void
    var onSearch: () -> Void = {}
    var onRanking: () -> Void = {}
    var onGoLive: () -> Void = {}

    @Environment(\.uiScale) private var scale
    @Environment(\.feedBottomReserve) private var reserve
    @Environment(\.systemSafeInsets) private var insets
    @ObservedObject private var bannerStore = BannerStore.shared
    @State private var category: LiveCategory = .follow
    @State private var country = "ALL"
    @State private var countryOpen = false
    @State private var bannerIdx = 0
    @State private var partyLane: PartyLane = .popular

    private let cols = [GridItem(.flexible(), spacing: 10), GridItem(.flexible(), spacing: 10)]
    private let purple = Color(rgb: 0xB44CFF)

    private var homeIso: String {
        if #available(iOS 16.0, *) {
            return Locale.current.region?.identifier.uppercased() ?? ""
        }
        return Locale.current.regionCode?.uppercased() ?? ""
    }

    private var selectedCodes: Set<String> {
        guard country != "ALL" else { return [] }
        return Set(country.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces).uppercased() }.filter { $0.count == 2 })
    }

    private var filtered: [LiveTile] {
        let nearby = category == .nearby && homeIso.count == 2
        return tiles.filter { t in
            let countryOk: Bool
            if nearby {
                countryOk = t.country.uppercased() == homeIso
            } else if selectedCodes.isEmpty {
                countryOk = true
            } else {
                countryOk = selectedCodes.contains(t.country.uppercased())
            }
            guard countryOk else { return false }
            switch category {
            case .follow:
                return false
            case .explore:
                return t.kind == .video || t.kind == .audio
            case .nearby, .browse:
                return t.kind == .video
            case .party:
                guard t.kind == .audio else { return false }
                switch partyLane {
                case .popular: return true
                case .pk: return t.pk
                case .event: return t.category.localizedCaseInsensitiveContains("event")
                }
            }
        }
    }

    private var chipCountries: [LiveCountry] {
        FeedStore.countries.filter { $0.code != "ALL" }
    }

    private var banners: [BannerData] { bannerStore.items }
    private var showPromo: Bool { true }

    var body: some View {
        ZStack(alignment: .top) {
            Color.white.ignoresSafeArea()
            LinearGradient(
                colors: [Color(rgb: 0xFFEAF4), Color(rgb: 0xFFF6FB), .white],
                startPoint: .top,
                endPoint: .bottom
            )
            .frame(height: 220 * scale)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .ignoresSafeArea(edges: .top)

            VStack(spacing: 0) {
                header
                ScrollView(showsIndicators: false) {
                    VStack(spacing: 0) {
                        if showPromo {
                            Group {
                                if banners.isEmpty {
                                    welcomeBanner
                                } else {
                                    banner
                                }
                            }
                            .padding(.horizontal, 12 * scale)
                            .padding(.top, 10 * scale)
                        }
                        countryRow
                            .padding(.top, 8 * scale)
                            .padding(.bottom, 4 * scale)
                        if category != .follow && !audioOnly {
                            HStack {
                                AppText(sectionTitle, style: Type.labelBold, color: Color(rgb: 0x1A1A1A), sizeOverride: 15)
                                Spacer()
                                AppText(Copy.t(.liveCount, ["n": "\(filtered.count)"]), style: Type.labelBold, color: purple, sizeOverride: 12)
                            }
                            .padding(.horizontal, 16 * scale)
                            .padding(.vertical, 4 * scale)
                        }
                        if filtered.isEmpty {
                            FollowEmptyCard(
                                title: audioOnly ? Copy.t(.partyNone) : (category == .follow ? Copy.t(.liveNoneMy) : Copy.t(.liveNoneLive)),
                                sub: audioOnly ? Copy.t(.partyNoneSub) : (category == .follow ? Copy.t(.liveNoneMySub) : Copy.t(.liveNoneLiveSub)),
                                showGoLive: category == .follow || audioOnly,
                                party: audioOnly,
                                onGoLive: onGoLive
                            )
                            .padding(.horizontal, 12 * scale)
                            .padding(.top, 8 * scale)
                        } else {
                            LazyVGrid(columns: cols, spacing: 10 * scale) {
                                ForEach(filtered) { tile in
                                    LiveCardView(tile: tile, showPk: tile.pk) { onOpen(tile) }
                                }
                            }
                            .padding(.horizontal, 12 * scale)
                        }
                    }
                    .padding(.bottom, reserve + 20 * scale)
                }
            }

            if countryOpen {
                CountryFilterSheet(
                    selected: country,
                    onSelect: { country = $0; countryOpen = false },
                    onClose: { countryOpen = false }
                )
                .zIndex(20)
            }
        }
        .onAppear {
            if audioOnly { category = .party }
        }
        .onChange(of: audioOnly) { on in
            category = on ? .party : (category == .party ? .follow : category)
        }
        .task { await bannerStore.load() }
        .task(id: banners.count) {
            guard !banners.isEmpty else { return }
            if bannerIdx >= banners.count { bannerIdx = 0 }
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 3_200_000_000)
                guard !banners.isEmpty else { return }
                bannerIdx = (bannerIdx + 1) % banners.count
            }
        }
    }

    private var sectionTitle: String {
        switch category {
        case .explore, .browse: return Copy.t(.liveTrendingNow)
        case .follow: return Copy.t(.liveFollow)
        case .party: return Copy.t(.liveParty)
        case .nearby: return Copy.t(.liveNearby)
        }
    }

    private var header: some View {
        HStack(spacing: 0) {
            if audioOnly {
                followTab(Copy.t(.tabMe), .follow)
                followTab(Copy.t(.liveParty), .party)
                Spacer(minLength: 0)
            } else {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 0) {
                        followTab(Copy.t(.liveFollow), .follow)
                        followTab(Copy.t(.liveExplore), .explore)
                        followTab(Copy.t(.liveNearby), .nearby)
                        followTab(Copy.t(.liveBrowse), .browse)
                    }
                }
            }
            Button(action: onSearch) {
                Image(systemName: "magnifyingglass")
                    .font(.system(size: 18 * scale, weight: .medium))
                    .foregroundColor(Color(rgb: 0x1A1A1A))
                    .frame(width: 36 * scale, height: 36 * scale)
            }
            .buttonStyle(.plain)
            Button(action: onRanking) {
                Image("HomeTrophy")
                    .renderingMode(.original)
                    .resizable()
                    .scaledToFit()
                    .frame(width: 30 * scale, height: 30 * scale)
                    .frame(width: 36 * scale, height: 36 * scale)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 8 * scale)
        .padding(.top, 4 * scale)
    }

    private func followTab(_ label: String, _ value: LiveCategory) -> some View {
        let on = category == value
        return Button(action: { category = value }) {
            VStack(spacing: 4 * scale) {
                AppText(
                    label,
                    style: Type.labelBold,
                    color: on ? Color(rgb: 0x1A1A1A) : Color(rgb: 0xB0B0BE),
                    sizeOverride: on ? 22 : 16
                )
                Capsule()
                    .fill(on ? purple : Color.clear)
                    .frame(width: on ? 22 * scale : 0, height: 3 * scale)
            }
            .padding(.horizontal, 10 * scale)
            .padding(.vertical, 6 * scale)
        }
        .buttonStyle(.plain)
    }

    private var countryRow: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8 * scale) {
                if audioOnly {
                    partyChip(Copy.t(.livePopular), partyLane == .popular, Color(rgb: 0xB44CFF)) {
                        partyLane = .popular
                        country = "ALL"
                    }
                    partyChip(Copy.t(.livePkBattle), partyLane == .pk, Color(rgb: 0xFF5AAA), "bolt.fill") {
                        partyLane = .pk
                    }
                    partyChip(Copy.t(.partyEventChip), partyLane == .event, Color(rgb: 0xFF5AAA), "flag.fill") {
                        partyLane = .event
                    }
                    if let home = chipCountries.first(where: { $0.code.uppercased() == homeIso }) {
                        Button(action: { country = home.code }) {
                            Text(home.flag)
                                .font(.system(size: 16 * scale))
                                .frame(width: 34 * scale, height: 34 * scale)
                                .background(Color.white)
                                .overlay(Circle().stroke(country == home.code ? purple : Color(rgb: 0xE6E6EE), lineWidth: 1))
                                .clipShape(Circle())
                        }
                        .buttonStyle(.plain)
                    }
                } else {
                    popularChip
                    ForEach(Array(chipCountries.chunked(4).enumerated()), id: \.offset) { _, group in
                        flagGroup(group)
                    }
                }
                Button(action: { countryOpen.toggle() }) {
                    Image(systemName: "line.horizontal.3.decrease")
                        .font(.system(size: 13 * scale, weight: .semibold))
                        .foregroundColor(Color(rgb: 0x6B6B7A))
                        .frame(width: 34 * scale, height: 34 * scale)
                        .background(Color(rgb: 0xF4F4F8))
                        .clipShape(Circle())
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 12 * scale)
        }
    }

    private func partyChip(_ label: String, _ on: Bool, _ tint: Color, _ symbol: String? = nil, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 5 * scale) {
                if let symbol {
                    Image(systemName: symbol)
                        .font(.system(size: 11 * scale, weight: .semibold))
                        .foregroundColor(on ? purple : tint)
                }
                AppText(label, style: Type.labelBold, color: on ? purple : tint, sizeOverride: 13)
            }
            .padding(.horizontal, 12 * scale)
            .padding(.vertical, 7 * scale)
            .background(on ? Color(rgb: 0xF3E8FF) : Color.white)
            .overlay(Capsule().stroke(on ? purple : Color(rgb: 0xE6E6EE), lineWidth: 1))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private var popularChip: some View {
        let on = country == "ALL"
        return Button(action: { country = "ALL" }) {
            AppText(Copy.t(.livePopular), style: Type.labelBold, color: on ? purple : Color(rgb: 0x5C5C6A), sizeOverride: 13)
                .padding(.horizontal, 14 * scale)
                .padding(.vertical, 7 * scale)
                .background(on ? Color.white : Color(rgb: 0xF4F4F8))
                .overlay(Capsule().stroke(on ? purple : Color(rgb: 0xE6E6EE), lineWidth: on ? 1.5 : 1))
                .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private func flagGroup(_ group: [LiveCountry]) -> some View {
        let codes = group.map(\.code).joined(separator: ",")
        let selected = selectedCodes
        let groupCodes = Set(group.map { $0.code.uppercased() })
        let on = country != "ALL" && (selected == groupCodes || (selected.count == 1 && groupCodes.contains(selected.first ?? "")))
        return Button(action: { country = codes }) {
            HStack(spacing: 6 * scale) {
                ForEach(Array(group.prefix(4)), id: \.code) { c in
                    Text(c.flag)
                        .font(.system(size: 16 * scale))
                }
            }
            .padding(.horizontal, 10 * scale)
            .padding(.vertical, 7 * scale)
            .background(Color(rgb: 0xF3F0F7))
            .overlay(Capsule().stroke(on ? purple : Color.clear, lineWidth: 1))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private var welcomeBanner: some View {
        let brand = Brand.current
        let tag = brand.tagline.trimmingCharacters(in: .whitespaces).isEmpty ? Copy.t(.liveWelcomeTag) : brand.tagline
        return ZStack {
            LinearGradient(
                colors: [Color(rgb: 0xD8B4FE), Color(rgb: 0xA855F7), Color(rgb: 0x7C3AED)],
                startPoint: .leading,
                endPoint: .trailing
            )
            HStack {
                VStack(alignment: .leading, spacing: 2 * scale) {
                    HStack(spacing: 4 * scale) {
                        Image(systemName: "crown.fill").foregroundColor(Color(rgb: 0xFFE082)).font(.system(size: 12 * scale))
                        AppText(Copy.t(.liveWelcomeLead), style: Type.labelBold, color: .white, sizeOverride: 13)
                    }
                    AppText(brand.name, style: Type.labelBold, color: .white, sizeOverride: 26)
                    AppText(tag, style: Type.caption, color: Color.white.opacity(0.88), sizeOverride: 11)
                }
                Spacer(minLength: 8 * scale)
                BrandMark(side: 46 * scale)
                    .frame(width: 64 * scale, height: 64 * scale)
                    .background(Color(rgb: 0x6D28D9))
                    .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
            }
            .padding(.horizontal, 18 * scale)
            HStack(spacing: 4 * scale) {
                Capsule().fill(Color.white).frame(width: 14 * scale, height: 5 * scale)
                ForEach(0..<3, id: \.self) { _ in
                    Circle().fill(Color.white.opacity(0.4)).frame(width: 5 * scale, height: 5 * scale)
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing)
            .padding(10 * scale)
        }
        .frame(height: 92 * scale)
        .clipShape(RoundedRectangle(cornerRadius: 18 * scale, style: .continuous))
    }

    private var banner: some View {
        ZStack(alignment: .bottomTrailing) {
            Color(rgb: 0x7C3AED)
            ForEach(Array(banners.enumerated()), id: \.element.id) { i, b in
                RemoteImage(url: bannerStore.imageURL(b.imageKey), contentMode: .fill, fallback: Color(rgb: 0x7C3AED))
                    .opacity(i == bannerIdx ? 1 : 0)
                    .animation(.easeInOut(duration: 0.7), value: bannerIdx)
            }
            if banners.count > 1 {
                HStack(spacing: 5 * scale) {
                    ForEach(0..<banners.count, id: \.self) { i in
                        Capsule()
                            .fill(i == bannerIdx ? Color.white : Color.white.opacity(0.38))
                            .frame(width: (i == bannerIdx ? 18 : 6) * scale, height: 6 * scale)
                            .onTapGesture { bannerIdx = i }
                    }
                }
                .padding(12 * scale)
            }
        }
        .frame(height: 92 * scale)
        .clipShape(RoundedRectangle(cornerRadius: 18 * scale, style: .continuous))
    }

}

private struct FollowEmptyCard: View {
    let title: String
    let sub: String
    var showGoLive: Bool = true
    var party: Bool = false
    var onGoLive: () -> Void
    @Environment(\.uiScale) private var scale
    private let purple = Color(rgb: 0x7C3AED)
    private let orange = Color(rgb: 0xFF9A1F)

    var body: some View {
        VStack(spacing: 0) {
            if party {
                HStack(spacing: 4 * scale) {
                    ForEach([10, 18, 12, 16], id: \.self) { h in
                        RoundedRectangle(cornerRadius: 3 * scale, style: .continuous)
                            .fill(orange)
                            .frame(width: 5 * scale, height: CGFloat(h) * scale)
                    }
                }
                .padding(.bottom, 16 * scale)
            } else {
                Image(systemName: "video.fill")
                    .font(.system(size: 28 * scale))
                    .foregroundColor(purple)
                    .padding(.bottom, 16 * scale)
            }
            AppText(title, style: Type.labelBold, color: Color(rgb: 0x1A1A1A), sizeOverride: 16, alignment: .center)
            AppText(sub, style: Type.caption, color: Color(rgb: 0x8A8A9A), sizeOverride: 13, alignment: .center)
                .padding(.top, 8 * scale)
                .padding(.horizontal, 12 * scale)
            if showGoLive {
                Button(action: onGoLive) {
                    AppText(Copy.t(party ? .partyStart : .liveGoNow), style: Type.labelBold, color: .white, sizeOverride: 14)
                        .padding(.horizontal, 28 * scale)
                        .padding(.vertical, 12 * scale)
                        .background(party ? orange : purple)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
                .padding(.top, 20 * scale)
            }
        }
        .padding(.horizontal, 22 * scale)
        .padding(.vertical, 36 * scale)
        .frame(maxWidth: .infinity)
        .background(Color.white)
        .clipShape(RoundedRectangle(cornerRadius: 22 * scale, style: .continuous))
        .shadow(color: Color(rgb: 0x6D28D9).opacity(0.10), radius: 16, y: 6)
    }
}

private struct LiveCardView: View {
    let tile: LiveTile
    let showPk: Bool
    var onOpen: () -> Void
    @Environment(\.uiScale) private var scale

    var body: some View {
        let color = Color(rgb: tile.color)
        Button(action: onOpen) {
            VStack(alignment: .leading, spacing: 0) {
                ZStack(alignment: .bottomLeading) {
                    LinearGradient(colors: [color, Color(rgb: 0x0A0514)], startPoint: .topLeading, endPoint: .bottomTrailing)
                    LinearGradient(colors: [.clear, Color(rgb: 0x0A0514).opacity(0.9)], startPoint: .center, endPoint: .bottom)
                    HStack {
                        HStack(spacing: 4 * scale) {
                            Circle().fill(Color.white.opacity(0.85)).frame(width: 4 * scale, height: 4 * scale)
                            AppText(Copy.t(.liveBadge), style: Type.labelBold, color: .white, sizeOverride: 9)
                        }
                        .padding(.horizontal, 8 * scale)
                        .padding(.vertical, 3 * scale)
                        .background(Color(rgb: 0xEC4899).opacity(0.9))
                        .clipShape(RoundedRectangle(cornerRadius: 6 * scale, style: .continuous))
                        Spacer()
                    }
                    .padding(8 * scale)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)

                    if showPk || tile.pk {
                        AppText("⚔ PK", style: Type.labelBold, color: .white, sizeOverride: 11)
                            .padding(.horizontal, 10 * scale)
                            .padding(.vertical, 4 * scale)
                            .background(LinearGradient(colors: [Color(rgb: 0x8B5CF6), Color(rgb: 0xEC4899)], startPoint: .leading, endPoint: .trailing))
                            .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
                            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
                    }

                    HStack(spacing: 3 * scale) {
                        Image(systemName: "eye").font(.system(size: 9 * scale)).foregroundColor(.white)
                        AppText(tile.viewers, style: Type.labelBold, color: .white, sizeOverride: 9)
                    }
                    .padding(.horizontal, 7 * scale)
                    .padding(.vertical, 3 * scale)
                    .background(Color.black.opacity(0.5))
                    .clipShape(Capsule())
                    .padding(8 * scale)
                }
                .aspectRatio(1, contentMode: .fit)

                VStack(alignment: .leading, spacing: 4 * scale) {
                    HStack(spacing: 6 * scale) {
                        Circle().fill(color).frame(width: 20 * scale, height: 20 * scale)
                            .overlay(AppText(tile.initials, style: Type.labelBold, color: .white, sizeOverride: 9))
                        VStack(alignment: .leading, spacing: 0) {
                            AppText(tile.name, style: Type.labelBold, color: Color(rgb: 0x1A1A1A), sizeOverride: 11, lineLimit: 1)
                            AppText(tile.host, style: Type.caption, color: Color(rgb: 0x8A8A9A), sizeOverride: 9, lineLimit: 1)
                        }
                        Spacer(minLength: 4 * scale)
                        HStack(spacing: 2 * scale) {
                            AppText("💎", style: Type.caption, sizeOverride: 10)
                            AppText(tile.diamonds, style: Type.labelBold, color: Color(rgb: 0x7C3AED), sizeOverride: 10, lineLimit: 1)
                        }
                        .fixedSize()
                        .layoutPriority(1)
                    }
                    AppText(tile.category, style: Type.caption, color: Color(rgb: 0x8A8A9A), sizeOverride: 9.5, lineLimit: 1)
                        .padding(.horizontal, 7 * scale)
                        .padding(.vertical, 1.5 * scale)
                        .background(Color(rgb: 0xF4F4F8))
                        .clipShape(RoundedRectangle(cornerRadius: 6 * scale, style: .continuous))
                }
                .frame(height: 66 * scale, alignment: .center)
                .padding(.horizontal, 9 * scale)
            }
            .background(Color.white)
            .overlay(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous).stroke(Color(rgb: 0xEDEDF3), lineWidth: 1))
            .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.97))
    }
}

private extension Array {
    func chunked(_ size: Int) -> [[Element]] {
        guard size > 0 else { return [] }
        var out: [[Element]] = []
        var i = 0
        while i < count {
            out.append(Array(self[i..<Swift.min(i + size, count)]))
            i += size
        }
        return out
    }
}
