import SwiftUI
import WebKit

/// Wave Games full-mode catalog. Listing tiles come from the identity proxy of
/// Wave's admin list; a tap opens the game WebView with the signed-in access
/// token substituted for `{token}` so Wave's userInfo/submitFlow hit this app's
/// coin balance.
struct GamesView: View {
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets
    @Environment(\.feedBottomReserve) private var reserve

    @State private var games: [GameCard] = []
    @State private var loading = true
    @State private var failed = false
    @State private var playing: GameCard?
    @State private var playURL: String = ""

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12),
    ]

    var body: some View {
        Group {
            if playing != nil, !playURL.isEmpty {
                GameWebPane(title: playing?.name ?? "", url: playURL) {
                    playing = nil
                    playURL = ""
                    Task { await refresh() }
                }
            } else {
                catalogBody
            }
        }
        .task { await refresh() }
    }

    private var catalogBody: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10 * scale) {
                GamesGlyph(on: true, side: 28 * scale)
                AppText(Copy.t(.gamesTitle), style: Type.labelBold, color: Dark.foreground, sizeOverride: 20)
                Spacer()
                Button(action: { Task { await refresh() } }) {
                    AppText(Copy.t(.gamesRefresh), style: Type.labelBold, color: Dark.primarySoft, sizeOverride: 12)
                        .padding(.horizontal, 12 * scale)
                        .padding(.vertical, 7 * scale)
                        .background(Dark.primary.opacity(0.12))
                        .clipShape(RoundedRectangle(cornerRadius: 10 * scale, style: .continuous))
                }
                .buttonStyle(PressScaleStyle())
            }
            .padding(.horizontal, 20 * scale)
            .padding(.vertical, 14 * scale)

            if loading && games.isEmpty {
                Spacer()
                AppText(Copy.t(.gamesLoading), style: Type.caption, color: Dark.dim)
                Spacer()
            } else if failed && games.isEmpty {
                Spacer()
                AppText(Copy.t(.gamesUnavailable), style: Type.caption, color: Dark.dim, alignment: .center)
                    .padding(.horizontal, 32 * scale)
                Button(action: { Task { await refresh() } }) {
                    AppText(Copy.t(.gamesRetry), style: Type.labelBold, color: Dark.primarySoft, sizeOverride: 13)
                        .padding(.horizontal, 18 * scale)
                        .padding(.vertical, 10 * scale)
                        .background(Dark.primary.opacity(0.18))
                        .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
                }
                .buttonStyle(PressScaleStyle())
                .padding(.top, 12 * scale)
                Spacer()
            } else if games.isEmpty {
                Spacer()
                AppText(Copy.t(.gamesEmpty), style: Type.caption, color: Dark.dim, alignment: .center)
                Spacer()
            } else {
                ScrollView {
                    LazyVGrid(columns: columns, spacing: 14 * scale) {
                        ForEach(games) { game in
                            GameTile(game: game) {
                                Task {
                                    guard let token = await Xani.session.accessToken(), !token.isEmpty else { return }
                                    playURL = game.openUrl(accessToken: token)
                                    playing = game
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 14 * scale)
                    .padding(.vertical, 8 * scale)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Dark.background.ignoresSafeArea())
        .padding(.top, insets.top)
        .padding(.bottom, reserve)
    }

    private func refresh() async {
        loading = true
        failed = false
        if let page = await Xani.games.catalog().value {
            games = page.games
            failed = false
        } else {
            failed = games.isEmpty
        }
        loading = false
    }
}

private struct GameTile: View {
    let game: GameCard
    var onOpen: () -> Void
    @Environment(\.uiScale) private var scale

    var body: some View {
        Button(action: onOpen) {
            VStack(alignment: .leading, spacing: 8 * scale) {
                ZStack {
                    Color(rgb: 0x1A1A2E)
                    if !game.listingImage.isEmpty {
                        RemoteImage(url: URL(string: game.listingImage), contentMode: .fill, fallback: Color(rgb: 0x1A1A2E))
                    } else {
                        GamesGlyph(on: true, side: 36 * scale)
                    }
                }
                .aspectRatio(1, contentMode: .fit)
                .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))

                AppText(game.name, style: Type.labelBold, color: Dark.foreground, sizeOverride: 13, lineLimit: 2)
                    .padding(.horizontal, 2 * scale)
                    .padding(.bottom, 4 * scale)
            }
            .padding(8 * scale)
            .background(Color(rgb: 0x12121C))
            .overlay(
                RoundedRectangle(cornerRadius: 16 * scale, style: .continuous)
                    .stroke(Color.white.opacity(0.06), lineWidth: 1 * scale)
            )
            .clipShape(RoundedRectangle(cornerRadius: 16 * scale, style: .continuous))
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.97))
    }
}

private struct GameWebPane: View {
    let title: String
    let url: String
    var onClose: () -> Void
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10 * scale) {
                Button(action: onClose) {
                    Text("←")
                        .font(.system(size: 16 * scale, weight: .bold))
                        .foregroundColor(.white)
                        .frame(width: 36 * scale, height: 36 * scale)
                        .background(Color.white.opacity(0.1))
                        .clipShape(Circle())
                }
                .buttonStyle(PressScaleStyle())
                AppText(title, style: Type.labelBold, color: .white, sizeOverride: 15, lineLimit: 1)
                Spacer()
            }
            .padding(.horizontal, 12 * scale)
            .padding(.vertical, 10 * scale)
            .padding(.top, insets.top)

            GameWebView(url: url)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .background(Color.black.ignoresSafeArea())
    }
}

private struct GameWebView: UIViewRepresentable {
    let url: String

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.allowsInlineMediaPlayback = true
        config.mediaTypesRequiringUserActionForPlayback = []
        let view = WKWebView(frame: .zero, configuration: config)
        view.isOpaque = false
        view.backgroundColor = .black
        view.scrollView.backgroundColor = .black
        if let u = URL(string: url) {
            view.load(URLRequest(url: u))
        }
        return view
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {
        guard let u = URL(string: url) else { return }
        if uiView.url?.absoluteString != url {
            uiView.load(URLRequest(url: u))
        }
    }
}
