import Foundation

/// First-time livestream rules: one accept per account. A new login on the same
/// phone still sees the sheet. After agree, go-live never shows it again.
enum LiveRulesConsent {
    private static let prefix = "live.rules.agreed."

    static func agreed(_ userId: Int64) -> Bool {
        guard userId != 0 else { return false }
        return UserDefaults.standard.bool(forKey: key(userId))
    }

    static func markAgreed(_ userId: Int64) {
        guard userId != 0 else { return }
        UserDefaults.standard.set(true, forKey: key(userId))
    }

    private static func key(_ userId: Int64) -> String { prefix + String(userId) }
}
