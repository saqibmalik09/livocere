package app.xani.core.net

import android.content.Context
import android.util.Log
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlin.math.max

/** What the UI needs to know about the signed-in state. */
sealed interface AuthState {
    /** Before [SessionManager.restore] has decided — show the splash, not the login. */
    data object Unknown : AuthState

    data object SignedOut : AuthState

    data class SignedIn(val user: AccountUser, val access: Access) : AuthState
}

/**
 * Owns the session: tokens, identity, permissions, and the rules for renewing and
 * ending it.
 *
 * Two behaviours are the whole point of this class:
 *
 *  1. **Silent renewal.** The access token lives ~10 minutes and is renewed in the
 *     background. [renew] holds a mutex, so twenty screens that all 401 at once
 *     produce exactly one refresh call and then replay — not twenty, which would
 *     trip the server's reuse detection and revoke the family.
 *
 *  2. **Hard stop at 72 hours.** Once the refresh token is past its window there is
 *     no credential left to recover with. [sessionExpired] flips to true and the UI
 *     puts a sign-in sheet over the app that cannot be dismissed, because every
 *     authenticated request from that moment on would fail anyway.
 */
class SessionManager internal constructor(
    context: Context,
    private val api: ApiClient,
) : TokenSource {

    private val store = SessionStore(context)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val refreshLock = Mutex()
    private var expiryWatch: Job? = null

    private val _state = MutableStateFlow<AuthState>(AuthState.Unknown)
    val state: StateFlow<AuthState> = _state.asStateFlow()

    private val _sessionExpired = MutableStateFlow(false)

    /** True while the forced, non-cancellable sign-in sheet must be shown. */
    val sessionExpired: StateFlow<Boolean> = _sessionExpired.asStateFlow()

    @Volatile
    private var tokens: Tokens? = null

    /** The account whose session ended, so the modal can say who to sign back in as. */
    @Volatile
    var lastKnownUser: AccountUser? = null
        private set

    val isSignedIn: Boolean get() = _state.value is AuthState.SignedIn

    val currentAccess: Access
        get() = (_state.value as? AuthState.SignedIn)?.access ?: Access.None

    /** Convenience for UI gating: `if (session.can("live.go_live")) { … }`. */
    fun can(permission: String): Boolean = currentAccess.can(permission)

    fun can(permission: String, scopeType: Int, scopeId: Long): Boolean =
        currentAccess.can(permission, scopeType, scopeId)

    /**
     * Restores a persisted session. Called once at startup, off the main thread.
     *
     * The cached identity is published immediately so the first frame is the real app
     * rather than a login screen that flashes and disappears; the server is then
     * asked for the current permissions, because a role may have been granted or
     * revoked while the app was closed.
     */
    fun restore() {
        scope.launch {
            val saved = store.load()
            if (saved == null || saved.isRefreshExpired(System.currentTimeMillis())) {
                val remembered = store.loadUser()
                if (saved != null) store.clear()
                if (remembered != null) {
                    // Hard stop while the app was closed — raise the re-sign-in sheet.
                    lastKnownUser = remembered
                    _sessionExpired.value = true
                }
                _state.value = AuthState.SignedOut
                return@launch
            }
            tokens = saved
            val cachedUser = store.loadUser()
            if (cachedUser != null) {
                lastKnownUser = cachedUser
                _state.value = AuthState.SignedIn(cachedUser, store.loadAccess())
            }
            armExpiryWatch()
            resync()
        }
    }

    /** Re-reads identity and permissions from the server. Safe to call any time. */
    suspend fun resync() {
        val response = AuthApi(api).me()
        when {
            response.ok && response.data != null -> {
                val (user, access) = response.data
                lastKnownUser = user
                store.saveUser(user, access)
                _state.value = AuthState.SignedIn(user, access)
            }
            response.isSessionExpired -> expire()
            // A transport failure is not a logout: keep the cached session and let
            // the next screen retry. Signing users out because a train went into a
            // tunnel is the worst possible reading of an offline state.
            response.isTransport -> Log.i(TAG, "resync skipped: offline")
            else -> {
                if (_state.value is AuthState.Unknown) _state.value = AuthState.SignedOut
            }
        }
    }

    /** Adopts a freshly issued session from signup, login or Google. */
    fun adopt(session: Session) {
        tokens = session.tokens
        lastKnownUser = session.user
        store.save(session.tokens)
        store.saveUser(session.user, session.access)
        _sessionExpired.value = false
        _state.value = AuthState.SignedIn(session.user, session.access)
        armExpiryWatch()
    }

    /** Updates cached identity after profile completion without rotating tokens. */
    fun updateUser(user: AccountUser) {
        val access = currentAccess
        lastKnownUser = user
        store.saveUser(user, access)
        _state.value = AuthState.SignedIn(user, access)
    }

    /** User-initiated sign out. Revokes the family server-side, best effort. */
    fun signOut() {
        val refresh = tokens?.refreshToken
        clearLocal()
        _state.value = AuthState.SignedOut
        _sessionExpired.value = false
        if (!refresh.isNullOrBlank()) {
            scope.launch { AuthApi(api).logout(refresh) }
        }
    }

    /**
     * Ends the session because the credentials are gone. Unlike [signOut] this keeps
     * the remembered identity and raises [sessionExpired], which is what puts the
     * blocking sign-in sheet on screen.
     */
    fun expire() {
        clearLocal()
        _sessionExpired.value = true
        _state.value = AuthState.SignedOut
    }

    /** Called once the user signs back in through the forced sheet. */
    fun dismissExpiryAfterSignIn() {
        _sessionExpired.value = false
    }

    private fun clearLocal() {
        expiryWatch?.cancel()
        expiryWatch = null
        tokens = null
        store.clear()
    }

    /**
     * Fires [expire] when the refresh deadline is reached, even if no API call is
     * in flight — otherwise an idle app sits signed-in forever past the TTL.
     */
    private fun armExpiryWatch() {
        expiryWatch?.cancel()
        val deadline = tokens?.refreshExpiresAtMillis ?: return
        val wait = max(0L, deadline - System.currentTimeMillis())
        expiryWatch = scope.launch {
            delay(wait)
            val current = tokens ?: return@launch
            if (current.isRefreshExpired(System.currentTimeMillis())) {
                expire()
            }
        }
    }

    // ─── TokenSource ─────────────────────────────────────────────────────────

    override suspend fun accessToken(): String? {
        val current = tokens ?: return null
        if (!current.isAccessExpired(System.currentTimeMillis())) return current.accessToken
        // Expiring soon: renew before spending a request on a token we know is dead.
        return renew(current.accessToken)
    }

    override suspend fun renew(staleToken: String?): String? = refreshLock.withLock {
        // Another coroutine may have renewed while we waited for the lock.
        val current = tokens
        if (current != null && current.accessToken != staleToken &&
            !current.isAccessExpired(System.currentTimeMillis())
        ) {
            return@withLock current.accessToken
        }

        val refreshToken = current?.refreshToken
        if (refreshToken.isNullOrBlank() || current.isRefreshExpired(System.currentTimeMillis())) {
            expire()
            return@withLock null
        }

        val response = AuthApi(api).refresh(refreshToken)
        when {
            response.ok && response.data != null -> {
                adopt(response.data)
                response.data.tokens.accessToken
            }
            // Offline: keep the refresh token. The window is 72 hours, so there is
            // plenty of room to succeed later; discarding it here would sign out
            // every user who opened the app on a bad connection.
            response.isTransport -> null
            else -> {
                expire()
                null
            }
        }
    }

    private companion object {
        const val TAG = "SessionManager"
    }
}
