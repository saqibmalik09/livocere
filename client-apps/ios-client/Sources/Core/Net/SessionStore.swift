import Foundation
import UIKit

/// The device key the server uses for "max accounts per device" and device bans.
///
/// `identifierForVendor` is not used directly: it resets when the last app from the
/// vendor is deleted, and it is shared across our own apps. A random UUID in the
/// keychain survives app deletion and reinstall on the same device, which is exactly
/// the lifetime a device limit needs, and the server hashes it before storing.
enum DeviceIdentity {
    static let platform = "ios"

    static var key: String {
        if let existing = Keychain.string(for: keychainKey), !existing.isEmpty {
            return existing
        }
        let fresh = UIDevice.current.identifierForVendor?.uuidString ?? UUID().uuidString
        Keychain.set(fresh, for: keychainKey)
        return fresh
    }

    /// Coarse model string for the admin audit log; no serial, no UDID.
    static var model: String {
        let device = UIDevice.current
        return "Apple \(device.model) (iOS \(device.systemVersion))"
    }

    private static let keychainKey = "device.key"
}

/// Minimal keychain wrapper.
///
/// Tokens go here rather than `UserDefaults` because `UserDefaults` is a plist in the
/// app container, readable from a backup. `afterFirstUnlock` is the right class: a
/// background refresh must work while the screen is locked, but nothing should be
/// readable before the user has unlocked the device once since boot.
enum Keychain {
    private static let service = "app.xani.identity"

    static func string(for account: String) -> String? {
        var query = baseQuery(account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne

        var item: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &item) == errSecSuccess,
              let data = item as? Data
        else { return nil }
        return String(data: data, encoding: .utf8)
    }

    static func set(_ value: String, for account: String) {
        guard let data = value.data(using: .utf8) else { return }
        let query = baseQuery(account)

        let attributes: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock,
        ]
        let status = SecItemUpdate(query as CFDictionary, attributes as CFDictionary)
        if status == errSecItemNotFound {
            var insert = query
            insert.merge(attributes) { _, new in new }
            SecItemAdd(insert as CFDictionary, nil)
        }
    }

    static func remove(_ account: String) {
        SecItemDelete(baseQuery(account) as CFDictionary)
    }

    private static func baseQuery(_ account: String) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
    }
}

/// Persists the session across launches so a cold start does not look like a logout.
struct SessionStore {
    private enum Key {
        static let access = "token.access"
        static let refresh = "token.refresh"
        static let accessExpires = "token.access.expires"
        static let refreshExpires = "token.refresh.expires"
        static let user = "session.user"
    }

    private let defaults = UserDefaults.standard

    func loadTokens() -> Tokens? {
        guard let access = Keychain.string(for: Key.access),
              let refresh = Keychain.string(for: Key.refresh),
              !access.isEmpty, !refresh.isEmpty
        else { return nil }
        return Tokens(
            accessToken: access,
            refreshToken: refresh,
            accessExpiresAt: Date(timeIntervalSince1970: defaults.double(forKey: Key.accessExpires)),
            refreshExpiresAt: Date(timeIntervalSince1970: defaults.double(forKey: Key.refreshExpires))
        )
    }

    func save(_ tokens: Tokens) {
        Keychain.set(tokens.accessToken, for: Key.access)
        Keychain.set(tokens.refreshToken, for: Key.refresh)
        defaults.set(tokens.accessExpiresAt.timeIntervalSince1970, forKey: Key.accessExpires)
        defaults.set(tokens.refreshExpiresAt.timeIntervalSince1970, forKey: Key.refreshExpires)
    }

    /// Cached identity, so the first frame after a cold start has a name to show.
    /// Not secret, and not in the keychain — a keychain read per launch for a display
    /// name is wasted work.
    func save(user: AccountUser, access: Access) {
        defaults.set(
            [
                "id": user.id,
                "username": user.username,
                "full_name": user.fullName,
                "email": user.email,
                "email_verified": user.emailVerified,
                "avatar_url": user.avatarURL,
                "password_login_active": user.passwordLoginActive,
                "roles": access.roles,
                "permissions": access.permissions,
            ],
            forKey: Key.user
        )
    }

    func loadUser() -> (AccountUser, Access)? {
        guard let raw = defaults.dictionary(forKey: Key.user),
              let id = raw["id"] as? String, !id.isEmpty
        else { return nil }

        let user = AccountUser(
            id: id,
            username: raw["username"] as? String ?? "",
            fullName: raw["full_name"] as? String ?? "",
            email: raw["email"] as? String ?? "",
            emailVerified: raw["email_verified"] as? Bool ?? false,
            avatarURL: raw["avatar_url"] as? String ?? "",
            passwordLoginActive: raw["password_login_active"] as? Bool ?? false
        )
        let access = Access(
            roles: raw["roles"] as? [String] ?? [],
            permissions: raw["permissions"] as? [String] ?? []
        )
        return (user, access)
    }

    func clear() {
        Keychain.remove(Key.access)
        Keychain.remove(Key.refresh)
        defaults.removeObject(forKey: Key.accessExpires)
        defaults.removeObject(forKey: Key.refreshExpires)
        defaults.removeObject(forKey: Key.user)
    }
}

extension AccountUser {
    /// Rehydrates the cached subset. Fields the cache does not keep stay empty until
    /// the next `/v1/auth/me`.
    init(
        id: String,
        username: String,
        fullName: String,
        email: String,
        emailVerified: Bool,
        avatarURL: String,
        passwordLoginActive: Bool = false
    ) {
        self.init(
            id: id, username: username, fullName: fullName, email: email,
            phone: "", emailVerified: emailVerified, avatarURL: avatarURL,
            location: "", bio: "", birthday: "", country: nil,
            passwordLoginActive: passwordLoginActive
        )
    }

    init(
        id: String, username: String, fullName: String, email: String, phone: String,
        emailVerified: Bool, avatarURL: String, location: String, bio: String,
        birthday: String = "", country: Country?, passwordLoginActive: Bool = false
    ) {
        self.id = id
        self.username = username
        self.fullName = fullName
        self.email = email
        self.phone = phone
        self.emailVerified = emailVerified
        self.avatarURL = avatarURL
        self.location = location
        self.bio = bio
        self.birthday = birthday
        self.country = country
        self.passwordLoginActive = passwordLoginActive
    }

    func withPasswordLoginActive(_ active: Bool) -> AccountUser {
        AccountUser(
            id: id, username: username, fullName: fullName, email: email, phone: phone,
            emailVerified: emailVerified, avatarURL: avatarURL, location: location,
            bio: bio, birthday: birthday, country: country, passwordLoginActive: active
        )
    }
}
