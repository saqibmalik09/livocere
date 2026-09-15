import SwiftUI

/// Terminal state of the auth flow. The signed-in surfaces (feed, inbox, live,
/// profile) are deliberately not implemented yet.
struct AuthenticatedPlaceholderView: View {
    @Environment(\.brand) private var brand
    @Environment(\.uiScale) private var scale

    var body: some View {
        AuthScaffold(background: Dark.background, glow: true, scrollable: false) {
            Spacer(minLength: 0)

            VStack(spacing: 16 * scale) {
                BrandLockup(wordmark: brand.wordmark, markSize: 40, textSize: 40)

                AppText(
                    "Signed in to \(brand.name)",
                    style: Type.label,
                    color: Dark.mutedForeground,
                    alignment: .center
                )

                AppText(
                    "Feed, Inbox, Live and Profile arrive in the next phase.",
                    style: Type.caption,
                    color: Dark.dim,
                    alignment: .center
                )
            }
            .padding(.horizontal, 32 * scale)

            Spacer(minLength: 0)
        }
        .statusBar(lightBackground: false)
    }
}
