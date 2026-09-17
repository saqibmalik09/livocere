import SwiftUI

struct GamesView: View {
    var body: some View { ReservedPane(title: Copy.t(.gamesTitle), bodyText: Copy.t(.gamesBody), mark: .games) }
}

private enum ReservedMark { case games, inbox }

private struct ReservedPane: View {
    let title: String
    let bodyText: String
    let mark: ReservedMark

    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.feedBottomReserve) private var reserve

    var body: some View {
        VStack(spacing: 16 * scale) {
            glyph
            AppText(title, style: Type.h1, color: Dark.foreground)
            AppText(bodyText, style: Type.caption, color: Dark.dim, alignment: .center)
                .padding(.horizontal, 32 * scale)
            AppText(Copy.t(.comingSoon), style: Type.labelBold, color: Dark.primarySoft, sizeOverride: 12)
                .padding(.horizontal, 20 * scale)
                .padding(.vertical, 8 * scale)
                .background(Dark.primary.opacity(0.15))
                .overlay(
                    Capsule().stroke(Dark.primary.opacity(0.3), lineWidth: 1 * scale)
                )
                .clipShape(Capsule())
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Dark.background.ignoresSafeArea())
        .padding(.top, insets.top)
        .padding(.bottom, reserve)
    }

    @ViewBuilder
    private var glyph: some View {
        switch mark {
        case .games: GamesGlyph(on: true, side: 52 * scale)
        case .inbox: InboxGlyph(on: true, side: 52 * scale)
        }
    }
}
