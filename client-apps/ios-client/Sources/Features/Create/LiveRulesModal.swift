import SwiftUI

private let cardBg = Color(rgb: 0xFFFBEB)
private let ruleWash = Color(rgb: 0xFFF3C4)
private let ink = Color(rgb: 0x1A1A1A)
private let sub = Color(rgb: 0x6B6278)
private let gold = Color(rgb: 0xF5C44D)
private let markRed = Color(rgb: 0xE11D48)
private let ctaOn = [Color(rgb: 0xF472B6), Color(rgb: 0xC026D3), Color(rgb: 0xA855F7)]
private let ctaOff = [Color(rgb: 0xE9D5FF), Color(rgb: 0xD8B4FE)]

struct LiveRulesModal: View {
    var onAgree: () -> Void
    var onClose: () -> Void
    @Environment(\.brand) private var brand
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @State private var checked = false

    private var brandLabel: String {
        let n = brand.name.trimmingCharacters(in: .whitespacesAndNewlines)
        return (n.isEmpty ? "LIVE" : n).uppercased()
    }

    var body: some View {
        GeometryReader { geo in
            ZStack {
                Color.black.opacity(0.48)
                    .ignoresSafeArea()
                    .contentShape(Rectangle())
                    .onTapGesture {}

                VStack(alignment: .leading, spacing: 0) {
                    HStack(spacing: 10 * scale) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 10 * scale, style: .continuous)
                                .fill(
                                    LinearGradient(
                                        colors: [Color(rgb: 0xE9A4FF), Color(rgb: 0xA855F7)],
                                        startPoint: .topLeading,
                                        endPoint: .bottomTrailing
                                    )
                                )
                            crownMark(20 * scale)
                        }
                        .frame(width: 36 * scale, height: 36 * scale)
                        AppText(brandLabel, style: Type.labelBold, color: ink, sizeOverride: 16)
                            .lineLimit(1)
                        Spacer(minLength: 0)
                    }
                    AppText(
                        Copy.t(.liveRulesTitle),
                        style: Type.labelBold,
                        color: ink,
                        alignment: .center,
                        sizeOverride: 17
                    )
                    .frame(maxWidth: .infinity)
                    .padding(.top, 14 * scale)
                    .padding(.bottom, 12 * scale)

                    ScrollView(.vertical, showsIndicators: false) {
                        VStack(spacing: 10 * scale) {
                            ruleCard(1, Copy.t(.liveRules1Title), Copy.t(.liveRules1Body)) { ageMark("18+") }
                            ruleCard(2, Copy.t(.liveRules2Title), Copy.t(.liveRules2Body)) { ageMark("18") }
                            ruleCard(3, Copy.t(.liveRules3Title), Copy.t(.liveRules3Body)) { privacyMark }
                            ruleCard(4, Copy.t(.liveRules4Title), Copy.t(.liveRules4Body)) { alertMark }
                            ruleCard(5, Copy.t(.liveRules5Title), Copy.t(.liveRules5Body)) { banMark }
                            Button(action: { checked.toggle() }) {
                                HStack(alignment: .top, spacing: 8 * scale) {
                                    ZStack {
                                        Circle()
                                            .fill(checked ? Color(rgb: 0xA855F7) : Color.clear)
                                        Circle()
                                            .stroke(checked ? Color(rgb: 0xA855F7) : Color(rgb: 0xC4B5D6), lineWidth: 1.5)
                                        if checked {
                                            VectorCanvas(
                                                [.data("M3.2 8.4l3.2 3.4 6.6-7", .stroke(.white, 1.8))],
                                                viewport: 16,
                                                side: 12 * scale
                                            )
                                        }
                                    }
                                    .frame(width: 20 * scale, height: 20 * scale)
                                    AppText(Copy.t(.liveRulesCheck), style: Type.caption, color: ink, sizeOverride: 12)
                                    Spacer(minLength: 0)
                                }
                            }
                            .buttonStyle(.plain)
                            .padding(.top, 6 * scale)
                        }
                    }

                    Button(action: { if checked { onAgree() } }) {
                        AppText(Copy.t(.liveRulesBtn), style: Type.labelBold, color: .white, sizeOverride: 15)
                            .frame(maxWidth: .infinity)
                            .frame(height: 48 * scale)
                            .background(
                                LinearGradient(
                                    colors: checked ? ctaOn : ctaOff,
                                    startPoint: .leading,
                                    endPoint: .trailing
                                )
                            )
                            .clipShape(Capsule())
                    }
                    .buttonStyle(PressScaleStyle(pressedScale: 0.97))
                    .padding(.top, 10 * scale)
                }
                .padding(.horizontal, 16 * scale)
                .padding(.vertical, 18 * scale)
                .frame(maxWidth: .infinity)
                .frame(maxHeight: geo.size.height * 0.78)
                .background(cardBg)
                .clipShape(RoundedRectangle(cornerRadius: 22 * scale, style: .continuous))
                .padding(.horizontal, 18 * scale)
            }
            .overlay(alignment: .topTrailing) {
                Button(action: onClose) {
                    CreateIco.close(.white, side: 18 * scale)
                        .frame(width: 36 * scale, height: 36 * scale)
                }
                .buttonStyle(.plain)
                .padding(.top, insets.top + 10 * scale)
                .padding(.trailing, 16 * scale)
            }
        }
        .ignoresSafeArea()
    }

    private func ruleCard<Mark: View>(_ n: Int, _ title: String, _ body: String, @ViewBuilder mark: () -> Mark) -> some View {
        HStack(alignment: .center, spacing: 10 * scale) {
            ZStack {
                Circle().fill(gold)
                AppText("\(n)", style: Type.labelBold, color: .white, sizeOverride: 12)
            }
            .frame(width: 22 * scale, height: 22 * scale)
            VStack(alignment: .leading, spacing: 4 * scale) {
                AppText(title, style: Type.labelBold, color: ink, sizeOverride: 13)
                AppText(body, style: Type.caption, color: sub, sizeOverride: 11)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            mark()
                .frame(width: 36 * scale, height: 36 * scale)
        }
        .padding(.horizontal, 12 * scale)
        .padding(.vertical, 12 * scale)
        .background(ruleWash)
        .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
    }

    private func crownMark(_ side: CGFloat) -> some View {
        VectorCanvas([
            .data("M4 16.4h16L18.2 8.6l-3.6 2.4L12 5.2 9.4 11 5.8 8.6z", .fill(Color(rgb: 0xFFE082))),
            .box(5.2, 16.4, 13.6, 2.2, 0.8, .fill(Color(rgb: 0xFFE082))),
        ], viewport: 24, side: side)
    }

    private func ageMark(_ label: String) -> some View {
        ZStack {
            Circle().stroke(markRed, lineWidth: 1.6)
            AppText(label, style: Type.labelBold, color: markRed, sizeOverride: label.count > 2 ? 10 : 12)
                .lineLimit(1)
        }
        .frame(width: 34 * scale, height: 34 * scale)
    }

    private var privacyMark: some View {
        ZStack {
            Circle().stroke(markRed, lineWidth: 1.8)
            VectorCanvas(
                [.data("M5.5 12.5l4 4 9-10", .stroke(markRed, 2.2))],
                viewport: 24,
                side: 18 * scale
            )
        }
        .frame(width: 34 * scale, height: 34 * scale)
    }

    private var alertMark: some View {
        ZStack {
            Circle().stroke(markRed, lineWidth: 1.8)
            VectorCanvas([
                .data("M12 6.4v9", .stroke(markRed, 2.2)),
                .circle(12, 18.4, 1.3, .fill(markRed)),
            ], viewport: 24, side: 18 * scale)
        }
        .frame(width: 34 * scale, height: 34 * scale)
    }

    private var banMark: some View {
        VectorCanvas([
            .circle(12, 12, 9.2, .stroke(markRed, 2)),
            .data("M5.8 5.8l12.4 12.4", .stroke(markRed, 2)),
        ], viewport: 24, side: 34 * scale)
    }
}
