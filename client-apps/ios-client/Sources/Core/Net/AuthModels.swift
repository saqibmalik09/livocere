import Foundation

/// A country carries all three identifiers at once — numeric id, ISO alpha-2 and
/// calling code — so a picker can show "Pakistan +92" and a signup can post an
/// unambiguous value without a second lookup.
struct Country: Decodable, Identifiable, Equatable {
    let id: Int
    let iso2: String
    let iso3: String
    let name: String
    let phoneCode: Int

    var dialCode: String { "+\(phoneCode)" }
}

/// Ids are strings on the wire because a snowflake exceeds the precision of a
/// JavaScript number; they stay strings here because the client only ever compares
/// and displays them.
struct AccountUser: Decodable, Equatable {
    let id: String
    let username: String
    let fullName: String
    let email: String
    let phone: String
    let emailVerified: Bool
    let avatarURL: String
    let location: String
    let bio: String
    let birthday: String
    let country: Country?
    let passwordLoginActive: Bool

    enum CodingKeys: String, CodingKey {
        case id, username, fullName, email, phone, emailVerified
        case avatarURL = "avatarUrl"
        case location, bio, birthday, country, passwordLoginActive
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = (try? container.decode(String.self, forKey: .id)) ?? ""
        username = (try? container.decode(String.self, forKey: .username)) ?? ""
        fullName = (try? container.decode(String.self, forKey: .fullName)) ?? ""
        email = (try? container.decode(String.self, forKey: .email)) ?? ""
        phone = (try? container.decode(String.self, forKey: .phone)) ?? ""
        emailVerified = (try? container.decode(Bool.self, forKey: .emailVerified)) ?? false
        avatarURL = (try? container.decode(String.self, forKey: .avatarURL)) ?? ""
        location = (try? container.decode(String.self, forKey: .location)) ?? ""
        bio = (try? container.decode(String.self, forKey: .bio)) ?? ""
        birthday = (try? container.decode(String.self, forKey: .birthday)) ?? ""
        country = try? container.decodeIfPresent(Country.self, forKey: .country)
        passwordLoginActive = (try? container.decode(Bool.self, forKey: .passwordLoginActive)) ?? false
    }

    private init() {
        id = ""; username = ""; fullName = ""; email = ""; phone = ""
        emailVerified = false; avatarURL = ""; location = ""; bio = ""; birthday = ""
        country = nil; passwordLoginActive = false
    }

    static let empty = AccountUser()
}

/// Scope ids agreed with the server (`store.Scope*`).
enum Scope {
    static let global = 1
    static let liveRoom = 2
    static let agency = 3
    static let country = 4
}

/// Permissions that apply only inside one target — one live room, one agency, one
/// country. This is how a single account can be an ordinary user everywhere and an
/// agency admin inside agency 42.
struct ScopedPermissions: Decodable, Equatable {
    let scopeType: Int
    let scopeId: String
    let permissions: [String]
}

/// What the signed-in account may do.
///
/// Roles are labels for display ("Host", "Agency Admin"); every gate in the UI checks
/// a permission instead, so adding a role on the server never needs an app release.
struct Access: Decodable, Equatable {
    let roles: [String]
    let permissions: [String]
    let scopedPermissions: [ScopedPermissions]

    // Declared explicitly: providing `init(from:)` stops the compiler synthesising
    // `CodingKeys`, and these keys are read against the *parent* container.
    private enum CodingKeys: String, CodingKey {
        case roles, permissions, scopedPermissions
    }

    init(roles: [String] = [], permissions: [String] = [], scopedPermissions: [ScopedPermissions] = []) {
        self.roles = roles
        self.permissions = permissions
        self.scopedPermissions = scopedPermissions
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        roles = (try? container.decode([String].self, forKey: .roles)) ?? []
        permissions = (try? container.decode([String].self, forKey: .permissions)) ?? []
        scopedPermissions = (try? container.decode([ScopedPermissions].self, forKey: .scopedPermissions)) ?? []
    }

    static let none = Access()

    /// Platform-wide check.
    func can(_ permission: String) -> Bool { permissions.contains(permission) }

    /// Scoped check. A permission held globally wins everywhere, which is what makes a
    /// platform moderator able to act inside a room they were never assigned to.
    func can(_ permission: String, scopeType: Int, scopeId: String) -> Bool {
        if permissions.contains(permission) { return true }
        return scopedPermissions.contains {
            $0.scopeType == scopeType && $0.scopeId == scopeId && $0.permissions.contains(permission)
        }
    }

    func hasRole(_ role: String) -> Bool { roles.contains(role) }
}

/// Tokens as the server issued them.
///
/// Expiry is computed from the server's *relative* `expiresIn` rather than its
/// absolute timestamp, because device clocks are wrong often enough that trusting
/// wall time signs people out at random.
struct Tokens: Equatable {
    let accessToken: String
    let refreshToken: String
    let accessExpiresAt: Date
    let refreshExpiresAt: Date

    func isAccessExpired(now: Date = Date(), skew: TimeInterval = 30) -> Bool {
        now >= accessExpiresAt.addingTimeInterval(-skew)
    }

    func isRefreshExpired(now: Date = Date()) -> Bool { now >= refreshExpiresAt }

    static let empty = Tokens(accessToken: "", refreshToken: "",
                              accessExpiresAt: .distantPast, refreshExpiresAt: .distantPast)
}

extension Tokens: Decodable {
    private enum CodingKeys: String, CodingKey {
        case accessToken, refreshToken, accessExpiresIn, refreshExpiresIn
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        let now = Date()
        accessToken = (try? container.decode(String.self, forKey: .accessToken)) ?? ""
        refreshToken = (try? container.decode(String.self, forKey: .refreshToken)) ?? ""
        let accessIn = (try? container.decode(Double.self, forKey: .accessExpiresIn)) ?? 600
        let refreshIn = (try? container.decode(Double.self, forKey: .refreshExpiresIn)) ?? 72 * 3600
        accessExpiresAt = now.addingTimeInterval(accessIn)
        refreshExpiresAt = now.addingTimeInterval(refreshIn)
    }
}

/// One response that carries identity, authority and credentials.
struct Session: Decodable {
    let user: AccountUser
    let access: Access
    let tokens: Tokens
    let created: Bool

    private enum CodingKeys: String, CodingKey {
        case user, tokens, created
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        user = (try? container.decode(AccountUser.self, forKey: .user)) ?? .empty
        tokens = (try? container.decode(Tokens.self, forKey: .tokens)) ?? .empty
        created = (try? container.decode(Bool.self, forKey: .created)) ?? false
        // Roles and permissions sit beside `user` at the root of `data`, not inside it.
        access = (try? Access(from: decoder)) ?? .none
    }
}

/// Current identity and authority, without minting new tokens.
struct MeResponse: Decodable {
    let user: AccountUser
    let access: Access

    private enum CodingKeys: String, CodingKey { case user }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        user = (try? container.decode(AccountUser.self, forKey: .user)) ?? .empty
        access = (try? Access(from: decoder)) ?? .none
    }
}

/// Result of post-Google profile completion.
struct CompleteSocialPayload: Decodable {
    let user: AccountUser
}

/// Server bootstrap: the app name and which sign-in methods are live.
///
/// Every field is defaulted rather than required. This is the first call the app makes
/// and it must survive a server that has grown or dropped a key, otherwise a config
/// deploy bricks every installed build.
struct AppConfig: Decodable {
    let appName: String
    let signupEnabled: Bool
    let googleEnabled: Bool
    let sessionHours: Int
    let codeResendSeconds: Int
    let maxAccountsPerDevice: Int
    /// Where relative media keys resolve. Never stored with a key; combined at render.
    let mediaBaseUrl: String
    let maxVideoSeconds: Int
    let maxVideoMb: Int
    let maxImageMb: Int
    let maxCaption: Int

    private enum CodingKeys: String, CodingKey {
        case appName, signupEnabled, googleEnabled, sessionHours
        case codeResendSeconds, maxAccountsPerDevice
        case mediaBaseUrl, mediaMaxVideoSeconds, mediaMaxVideoMb, mediaMaxImageMb, mediaMaxCaption
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        appName = (try? container.decode(String.self, forKey: .appName)) ?? ""
        signupEnabled = (try? container.decode(Bool.self, forKey: .signupEnabled)) ?? true
        googleEnabled = (try? container.decode(Bool.self, forKey: .googleEnabled)) ?? false
        sessionHours = (try? container.decode(Int.self, forKey: .sessionHours)) ?? 72
        codeResendSeconds = (try? container.decode(Int.self, forKey: .codeResendSeconds)) ?? 60
        maxAccountsPerDevice = (try? container.decode(Int.self, forKey: .maxAccountsPerDevice)) ?? 3
        mediaBaseUrl = (try? container.decode(String.self, forKey: .mediaBaseUrl)) ?? ""
        maxVideoSeconds = (try? container.decode(Int.self, forKey: .mediaMaxVideoSeconds)) ?? 600
        maxVideoMb = (try? container.decode(Int.self, forKey: .mediaMaxVideoMb)) ?? 2048
        maxImageMb = (try? container.decode(Int.self, forKey: .mediaMaxImageMb)) ?? 25
        maxCaption = (try? container.decode(Int.self, forKey: .mediaMaxCaption)) ?? 2200
    }
}

/// Answer to "which account is this?" — a masked hint, never a yes/no.
struct AccountHint: Decodable {
    let found: Bool
    let maskedTo: String
    let channel: String
    let hasSocial: Bool
}

/// Result of asking for a verification or reset code.
struct CodeIssued: Decodable {
    let sent: Bool
    let maskedTo: String
    let retryAfterSeconds: Int
    let expiresInSeconds: Int

    private enum CodingKeys: String, CodingKey {
        case sent, maskedTo, retryAfterSeconds, expiresInSeconds
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        sent = (try? container.decode(Bool.self, forKey: .sent)) ?? false
        maskedTo = (try? container.decode(String.self, forKey: .maskedTo)) ?? ""
        retryAfterSeconds = (try? container.decode(Int.self, forKey: .retryAfterSeconds)) ?? 60
        expiresInSeconds = (try? container.decode(Int.self, forKey: .expiresInSeconds)) ?? 900
    }
}

/// Collections arrive as `data.items`, never as a bare array, so a list response can
/// gain fields without breaking the client.
struct ItemsResponse<Element: Decodable>: Decodable {
    let items: [Element]
    let nextCursor: String?

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        items = (try? container.decode([Element].self, forKey: .items)) ?? []
        nextCursor = try? container.decodeIfPresent(String.self, forKey: .nextCursor)
    }

    private enum CodingKeys: String, CodingKey { case items, nextCursor }
}
