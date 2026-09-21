import Foundation

/// What the UI needs to know about the signed-in state.
enum AuthState: Equatable {
    /// Before `restore()` has decided — show the splash, not the login.
    case unknown
    case signedOut
    case signedIn(AccountUser, Access)
}

/// Owns the session: tokens, identity, permissions, and the rules for renewing and
/// ending it.
///
/// Two behaviours are the whole point of this class:
///
///  1. **Silent renewal.** The access token lives ~10 minutes and is renewed in the
///     background. `renew` funnels concurrent callers into one in-flight `Task`, so
///     twenty screens that all 401 at once produce exactly one refresh call and then
///     replay — not twenty, which would trip the server's reuse detection and revoke
///     the whole family.
///
///  2. **Hard stop at refresh expiry.** Once the refresh token is past its window
///     there is no credential left on the device. `sessionExpired` flips to true and
///     the UI puts a sign-in sheet over the app that cannot be dismissed. A watchdog
///     arms on adopt so an idle app still raises the sheet at the deadline — it does
///     not wait for the next API call.
@MainActor
final class SessionManager: ObservableObject {

    @Published private(set) var state: AuthState = .unknown

    /// True while the forced, non-cancellable sign-in sheet must be shown.
    @Published private(set) var sessionExpired = false

    /// The account whose session ended, so the sheet can say who to sign back in as.
    private(set) var lastKnownUser: AccountUser?

    private let api: ApiClient
    private let store = SessionStore()
    private var tokens: Tokens?

    /// The single in-flight refresh. Everyone else awaits this task's result.
    private var refreshTask: Task<String?, Never>?
    private var expiryWatch: Task<Void, Never>?

    init(api: ApiClient) {
        self.api = api
    }

    var isSignedIn: Bool {
        if case .signedIn = state { return true }
        return false
    }

    var currentAccess: Access {
        if case let .signedIn(_, access) = state { return access }
        return .none
    }

    /// Convenience for UI gating: `if session.can("live.go_live") { … }`.
    func can(_ permission: String) -> Bool { currentAccess.can(permission) }

    func can(_ permission: String, scopeType: Int, scopeId: String) -> Bool {
        currentAccess.can(permission, scopeType: scopeType, scopeId: scopeId)
    }

    /// Restores a persisted session. Called once at startup.
    ///
    /// The cached identity is published immediately so the first frame is the real app
    /// rather than a login screen that flashes and disappears; the server is then
    /// asked for current permissions, because a role may have been granted or revoked
    /// while the app was closed.
    func restore() async {
        guard let saved = store.loadTokens() else {
            state = .signedOut
            return
        }
        if saved.isRefreshExpired() {
            let remembered = store.loadUser()?.0
            store.clear()
            if let remembered {
                lastKnownUser = remembered
                sessionExpired = true
            }
            state = .signedOut
            return
        }
        tokens = saved
        if let (user, access) = store.loadUser() {
            lastKnownUser = user
            state = .signedIn(user, access)
        }
        armExpiryWatch()
        await resync()
    }

    /// Re-reads identity and permissions from the server.
    func resync() async {
        let response = await AuthApi(api: api).me()
        if response.ok, let payload = response.value {
            lastKnownUser = payload.user
            store.save(user: payload.user, access: payload.access)
            state = .signedIn(payload.user, payload.access)
        } else if response.isSessionExpired {
            expire()
        } else if response.isTransport {
            // A transport failure is not a logout: keep the cached session and let the
            // next screen retry. Signing users out because a train went into a tunnel
            // is the worst possible reading of an offline state.
        } else if state == .unknown {
            state = .signedOut
        }
    }

    /// Adopts a freshly issued session from signup, login or Google.
    func adopt(_ session: Session) {
        tokens = session.tokens
        lastKnownUser = session.user
        store.save(session.tokens)
        store.save(user: session.user, access: session.access)
        sessionExpired = false
        state = .signedIn(session.user, session.access)
        armExpiryWatch()
    }

    /// Updates cached identity after profile completion without rotating tokens.
    func updateUser(_ user: AccountUser) {
        let access: Access
        if case let .signedIn(_, current) = state {
            access = current
        } else {
            access = .none
        }
        lastKnownUser = user
        store.save(user: user, access: access)
        state = .signedIn(user, access)
    }

    /// User-initiated sign out. Revokes the family server-side, best effort.
    func signOut() {
        let refresh = tokens?.refreshToken
        clearLocal()
        state = .signedOut
        sessionExpired = false
        if let refresh, !refresh.isEmpty {
            Task { await AuthApi(api: api).logout(refreshToken: refresh) }
        }
    }

    /// Ends the session because the credentials are gone. Unlike `signOut` this keeps
    /// the remembered identity and raises `sessionExpired`, which is what puts the
    /// blocking sign-in sheet on screen.
    func expire() {
        clearLocal()
        sessionExpired = true
        state = .signedOut
    }

    /// Called once the user signs back in through the forced sheet.
    func dismissExpiryAfterSignIn() {
        sessionExpired = false
    }

    private func clearLocal() {
        expiryWatch?.cancel()
        expiryWatch = nil
        tokens = nil
        refreshTask = nil
        store.clear()
    }

    /// Raises [expire] at the refresh deadline even when the app is idle.
    private func armExpiryWatch() {
        expiryWatch?.cancel()
        guard let deadline = tokens?.refreshExpiresAt else { return }
        let wait = max(0, deadline.timeIntervalSinceNow)
        expiryWatch = Task { [weak self] in
            try? await Task.sleep(nanoseconds: UInt64(wait * 1_000_000_000))
            guard !Task.isCancelled, let self else { return }
            if self.tokens?.isRefreshExpired() == true {
                self.expire()
            }
        }
    }
}

extension SessionManager: TokenSource {
    func accessToken() async -> String? {
        guard let current = tokens else { return nil }
        if !current.isAccessExpired() { return current.accessToken }
        // Expiring soon: renew before spending a request on a token we know is dead.
        return await renew(staleToken: current.accessToken)
    }

    func renew(staleToken: String?) async -> String? {
        // Another caller may have already renewed while this one was suspended.
        if let current = tokens, current.accessToken != staleToken, !current.isAccessExpired() {
            return current.accessToken
        }
        if let inFlight = refreshTask {
            return await inFlight.value
        }

        guard let refreshToken = tokens?.refreshToken,
              !refreshToken.isEmpty,
              tokens?.isRefreshExpired() == false
        else {
            expire()
            return nil
        }

        // `Task` inherits this method's main-actor isolation, so the mutations below
        // are serialized with everything else touching the session.
        let task = Task<String?, Never> {
            let response = await AuthApi(api: self.api).refresh(refreshToken: refreshToken)
            if response.ok, let session = response.value {
                self.adopt(session)
                return session.tokens.accessToken
            }
            if response.isTransport {
                // Offline: keep the refresh token. The window is 72 hours, so there is
                // room to succeed later; discarding it here would sign out every user
                // who opened the app on a bad connection.
                return nil
            }
            self.expire()
            return nil
        }
        refreshTask = task
        let result = await task.value
        refreshTask = nil
        return result
    }
}
