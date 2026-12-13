import SwiftUI

private let hotGroups: [[String]] = [
    ["IN", "BD", "NP", "PK"],
    ["US", "PH", "GB"],
    ["NG", "GH", "DE", "FR"],
    ["EC", "AR", "VE", "BR"],
    ["EG", "BH", "AE", "SY"],
    ["TW", "MY", "VN"],
    ["LA", "TH"],
    ["OM", "AM", "KZ"],
]

private let hotNamed = ["BR", "SA", "US", "PH", "NG", "EG", "PK", "IN"]
private let azLetters = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZ")

private let sheetInk = Color(rgb: 0x2A2A32)
private let sheetMute = Color(rgb: 0x9A9AAA)
private let sheetPlace = Color(rgb: 0xB0B0BE)
private let sheetPill = Color(rgb: 0xF3F0F7)
private let sheetAccent = Color(rgb: 0xB44CFF)
private let sheetRail = Color(rgb: 0xC4C4CE)

func isoFlag(_ iso: String) -> String {
    let u = iso.trimmingCharacters(in: .whitespaces).uppercased()
    guard u.count == 2,
          let a = u.unicodeScalars.first,
          let b = u.unicodeScalars.dropFirst().first,
          a.value >= 65, a.value <= 90, b.value >= 65, b.value <= 90,
          let s1 = Unicode.Scalar(0x1F1E6 + (a.value - 65)),
          let s2 = Unicode.Scalar(0x1F1E6 + (b.value - 65))
    else { return "🌍" }
    return String(s1) + String(s2)
}

struct CountryFilterSheet: View {
    var selected: String
    var onSelect: (String) -> Void
    var onClose: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var query = ""
    @State private var active: Character = "#"

    private var selectedCodes: Set<String> {
        guard selected != "ALL" else { return [] }
        return Set(selected.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces).uppercased() }.filter { $0.count == 2 })
    }

    private var searching: Bool { !query.trimmingCharacters(in: .whitespaces).isEmpty }
    private var sections: [CountrySection] { DialCountries.grouped(query: query) }
    private var namedHot: [DialCountry] {
        hotNamed.compactMap { iso in DialCountries.all.first { $0.iso == iso } }
    }
    private var jumpLetters: Set<Character> {
        var s: Set<Character> = searching ? [] : ["#"]
        sections.forEach { s.insert($0.letter) }
        return s
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.black.opacity(0.28).ignoresSafeArea().onTapGesture(perform: onClose)
            sheet
        }
    }

    private var sheet: some View {
        VStack(spacing: 0) {
            Capsule()
                .fill(Color(rgb: 0xD8D8E0))
                .frame(width: 36 * scale, height: 4 * scale)
                .padding(.top, 10 * scale)
                .padding(.bottom, 8 * scale)
            searchField
            ScrollViewReader { proxy in
                HStack(alignment: .top, spacing: 0) {
                    ScrollView(showsIndicators: false) {
                        LazyVStack(alignment: .leading, spacing: 10 * scale) {
                            if !searching {
                                hotBlock.id("#")
                            }
                            if sections.isEmpty {
                                AppText(Copy.t(.liveNoCountries), style: Type.caption, color: sheetMute, sizeOverride: 13, alignment: .center)
                                    .frame(maxWidth: .infinity)
                                    .padding(.vertical, 24 * scale)
                            } else {
                                ForEach(sections) { sec in
                                    AppText(String(sec.letter), style: Type.labelBold, color: sheetMute, sizeOverride: 14)
                                        .padding(.top, 6 * scale)
                                        .id(String(sec.letter))
                                    ChipFlow(items: sec.countries, spacing: 8 * scale, lineSpacing: 8 * scale) { c in
                                        namedChip(c)
                                    }
                                }
                            }
                        }
                        .padding(.leading, 16 * scale)
                        .padding(.trailing, 6 * scale)
                        .padding(.top, 8 * scale)
                        .padding(.bottom, insets.bottom + 24 * scale)
                    }
                    alphabetRail { ch in
                        active = ch
                        let id = ch == "#" ? "#" : String(ch)
                        withAnimation(.easeInOut(duration: 0.22)) {
                            proxy.scrollTo(id, anchor: .top)
                        }
                    }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color.white)
        .clipShape(RoundedRectangle(cornerRadius: 22 * scale, style: .continuous))
        .padding(.top, insets.top + 52 * scale)
        .ignoresSafeArea(edges: .bottom)
    }

    private var searchField: some View {
        HStack(spacing: 8 * scale) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 14 * scale, weight: .medium))
                .foregroundColor(sheetPlace)
            TextField(Copy.t(.liveSearchCountry), text: $query)
                .font(.system(size: 14 * scale))
                .foregroundColor(sheetInk)
        }
        .padding(.horizontal, 14 * scale)
        .frame(height: 44 * scale)
        .background(sheetPill)
        .clipShape(Capsule())
        .padding(.horizontal, 16 * scale)
        .padding(.vertical, 4 * scale)
    }

    private var hotBlock: some View {
        VStack(alignment: .leading, spacing: 10 * scale) {
            HStack(spacing: 6 * scale) {
                Text("🔥").font(.system(size: 14 * scale))
                AppText(Copy.t(.liveCountryHot), style: Type.labelBold, color: Color(rgb: 0x5C5C6A), sizeOverride: 14)
            }
            ChipFlow(
                items: hotGroups.enumerated().map { FlagGroupItem(id: $0.offset, codes: $0.element) },
                spacing: 8 * scale,
                lineSpacing: 8 * scale
            ) { group in
                flagCluster(group.codes)
            }
            ChipFlow(items: namedHot, spacing: 8 * scale, lineSpacing: 8 * scale) { c in
                namedChip(c)
            }
        }
    }

    private func flagCluster(_ codes: [String]) -> some View {
        let on = selectedCodes == Set(codes.map { $0.uppercased() })
        return Button(action: { onSelect(codes.joined(separator: ",")) }) {
            HStack(spacing: 6 * scale) {
                ForEach(codes, id: \.self) { code in
                    Text(isoFlag(code)).font(.system(size: 16 * scale))
                }
            }
            .padding(.horizontal, 10 * scale)
            .padding(.vertical, 8 * scale)
            .background(sheetPill)
            .overlay(Capsule().stroke(on ? sheetAccent : Color.clear, lineWidth: 1))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private func namedChip(_ c: DialCountry) -> some View {
        let on = selectedCodes.count == 1 && selectedCodes.contains(c.iso.uppercased())
        return Button(action: { onSelect(c.iso) }) {
            HStack(spacing: 6 * scale) {
                Text(isoFlag(c.iso)).font(.system(size: 15 * scale))
                AppText(c.name, style: Type.caption, color: on ? sheetAccent : sheetInk, sizeOverride: 13)
            }
            .padding(.horizontal, 12 * scale)
            .padding(.vertical, 8 * scale)
            .background(on ? Color(rgb: 0xF3E8FF) : sheetPill)
            .overlay(Capsule().stroke(on ? sheetAccent : Color.clear, lineWidth: 1))
            .clipShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    private func alphabetRail(jump: @escaping (Character) -> Void) -> some View {
        VStack(spacing: 0) {
            ForEach(["#"] + azLetters.map(String.init), id: \.self) { s in
                let ch: Character = s.first ?? "#"
                let on = active == ch
                let enabled = jumpLetters.contains(ch)
                Button(action: { if enabled { jump(ch) } }) {
                    Text(s)
                        .font(.system(size: 10 * scale, weight: on ? .semibold : .regular))
                        .foregroundColor(on ? sheetAccent : (enabled ? sheetRail : sheetRail.opacity(0.35)))
                        .frame(width: 16 * scale, height: 14 * scale)
                        .background(on ? sheetAccent.opacity(0.12) : Color.clear)
                        .clipShape(Circle())
                }
                .buttonStyle(.plain)
                .disabled(!enabled)
            }
        }
        .padding(.trailing, 4 * scale)
        .padding(.top, 8 * scale)
        .frame(maxHeight: .infinity)
    }
}

private struct FlagGroupItem: Identifiable {
    let id: Int
    let codes: [String]
}

/// iOS 15 wrapping chips. Height is stored so the flow does not collapse in a scroll.
private struct ChipFlow<Item: Identifiable, Content: View>: View {
    let items: [Item]
    var spacing: CGFloat
    var lineSpacing: CGFloat
    @ViewBuilder var content: (Item) -> Content
    @State private var height: CGFloat = 0

    var body: some View {
        GeometryReader { geo in
            generate(in: geo)
        }
        .frame(height: height)
    }

    private func generate(in g: GeometryProxy) -> some View {
        var x = CGFloat.zero
        var y = CGFloat.zero
        let last = items.count - 1
        return ZStack(alignment: .topLeading) {
            ForEach(Array(items.enumerated()), id: \.element.id) { index, item in
                content(item)
                    .fixedSize()
                    .alignmentGuide(.leading) { d in
                        if abs(x - d.width) > g.size.width {
                            x = 0
                            y -= d.height + lineSpacing
                        }
                        let result = x
                        if index == last {
                            x = 0
                        } else {
                            x -= d.width + spacing
                        }
                        return result
                    }
                    .alignmentGuide(.top) { d in
                        let result = y
                        if index == last {
                            y = 0
                        }
                        return result
                    }
            }
        }
        .background(
            GeometryReader { inner in
                Color.clear.preference(key: FlowHeightKey.self, value: inner.size.height)
            }
        )
        .onPreferenceChange(FlowHeightKey.self) { height = $0 }
    }
}

private struct FlowHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = max(value, nextValue()) }
}
