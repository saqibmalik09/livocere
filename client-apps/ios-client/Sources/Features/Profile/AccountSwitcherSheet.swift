import SwiftUI

/// TikTok-style account picker: saved accounts on this device, tap to switch,
/// or create / log in to another without signing out of the current one.
struct AccountSwitcherSheet: View {
    var onClose: () -> Void
    var onCreateAccount: () -> Void
    var onAddAccount: () -> Void

    @EnvironmentObject private var session: SessionManager
    @Environment(\.uiScale) private var scale
    @Environment(\.systemSafeInsets) private var insets

    private var activeId: String {
        if case let .signedIn(user, _) = session.state { return user.id }
        return ""
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            ProfileTokens.sheetScrim
                .ignoresSafeArea()
                .onTapGesture(perform: onClose)

            VStack(spacing: 0) {
                Capsule()
                    .fill(Color(rgb: 0xE0E0E0))
                    .frame(width: 36 * scale, height: 4 * scale)
                    .padding(.top, 12 * scale)
                    .padding(.bottom, 16 * scale)

                AppText(
                    Copy.t(.profileSwitchAccounts),
                    style: Type.labelBold,
                    color: ProfileTokens.text,
                    sizeOverride: 17
                )
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 16 * scale)
                .padding(.bottom, 12 * scale)

                if !session.switchError.isEmpty {
                    AppText(
                        session.switchError,
                        style: Type.caption,
                        color: ProfileTokens.danger,
                        sizeOverride: 12
                    )
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 16 * scale)
                    .padding(.bottom, 8 * scale)
                }

                ScrollView {
                    VStack(spacing: 6 * scale) {
                        ForEach(session.accounts) { account in
                            accountRow(account)
                        }
                    }
                    .padding(.horizontal, 16 * scale)
                }
                .frame(maxHeight: 240 * scale)

                actionButton(Copy.t(.profileCreateAccount), filled: false) {
                    onClose()
                    onCreateAccount()
                }
                .padding(.top, 10 * scale)

                actionButton(Copy.t(.profileAddAccount), filled: true) {
                    onClose()
                    onAddAccount()
                }
                .padding(.top, 8 * scale)
                .padding(.bottom, insets.bottom + 20 * scale)
            }
            .frame(maxWidth: .infinity)
            .background(
                LinearGradient(
                    colors: [Color.white, Color(rgb: 0xF7F7F8)],
                    startPoint: .top,
                    endPoint: .bottom
                )
            )
            .clipShape(RoundedRectangle(cornerRadius: 20 * scale, style: .continuous))
        }
        .onAppear { session.clearSwitchError() }
    }

    private func actionButton(_ label: String, filled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            AppText(
                label,
                style: Type.labelBold,
                color: ProfileTokens.accent,
                sizeOverride: 14
            )
            .frame(maxWidth: .infinity)
            .padding(.vertical, 14 * scale)
            .background(filled ? ProfileTokens.accentSoft : Color.white)
            .overlay(
                RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                    .stroke(filled ? Color.clear : ProfileTokens.hairline, lineWidth: 1 * scale)
            )
            .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
        }
        .buttonStyle(PressScaleStyle(pressedScale: 0.97))
        .padding(.horizontal, 16 * scale)
    }

    private func accountRow(_ account: SavedAccount) -> some View {
        let active = account.userId == activeId
        return HStack(spacing: 12 * scale) {
            avatar(account)
            VStack(alignment: .leading, spacing: 2 * scale) {
                AppText(
                    account.fullName.isEmpty ? account.username : account.fullName,
                    style: Type.labelBold,
                    color: ProfileTokens.text,
                    sizeOverride: 14
                )
                AppText(
                    "@\(account.username)",
                    style: Type.caption,
                    color: ProfileTokens.sub,
                    sizeOverride: 12
                )
            }
            Spacer(minLength: 0)
            if active {
                AppText("✓", style: Type.labelBold, color: ProfileTokens.accent, sizeOverride: 16)
            } else {
                Button(action: {
                    let only = session.accounts.count <= 1
                    session.removeAccount(account.userId)
                    if only { onClose() }
                }) {
                    AppText(Copy.t(.inboxRemove), style: Type.caption, color: ProfileTokens.sub, sizeOverride: 11)
                        .padding(.horizontal, 8 * scale)
                        .padding(.vertical, 6 * scale)
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 12 * scale)
        .padding(.vertical, 10 * scale)
        .background(active ? ProfileTokens.accentSoft : Color.white)
        .overlay(
            RoundedRectangle(cornerRadius: 12 * scale, style: .continuous)
                .stroke(
                    active ? ProfileTokens.accent.opacity(0.35) : ProfileTokens.hairline,
                    lineWidth: 1 * scale
                )
        )
        .clipShape(RoundedRectangle(cornerRadius: 12 * scale, style: .continuous))
        .contentShape(Rectangle())
        .onTapGesture {
            if account.userId != activeId {
                session.switchTo(account.userId)
            }
            onClose()
        }
    }

    private func avatar(_ account: SavedAccount) -> some View {
        let url = MediaConfig.shared.url(account.avatarURL.isEmpty ? nil : account.avatarURL)
        let initial = String((account.fullName.isEmpty ? account.username : account.fullName).prefix(1)).uppercased()
        return ZStack {
            Circle().fill(Color(rgb: 0xEEEEEE))
            if url != nil {
                RemoteImage(url: url, contentMode: .fill, fallback: .clear)
                    .clipShape(Circle())
            } else {
                AppText(initial, style: Type.labelBold, color: ProfileTokens.text, sizeOverride: 16)
            }
        }
        .frame(width: 44 * scale, height: 44 * scale)
        .clipShape(Circle())
    }
}
