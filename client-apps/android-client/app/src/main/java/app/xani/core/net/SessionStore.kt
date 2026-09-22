package app.xani.core.net

import android.content.Context
import android.content.SharedPreferences

/**
 * Persists the session across process death so a cold start does not look like a
 * logout.
 *
 * Storage is app-private `SharedPreferences`. Anything stronger (keystore-wrapped
 * `EncryptedSharedPreferences`) needs `androidx.security:security-crypto`, and this
 * module deliberately ships no third-party dependencies; the mitigation that actually
 * matters is already server-side — refresh tokens rotate on every use and a replayed
 * token revokes the whole family, so a lifted token is worth one request at most.
 */
internal class SessionStore(context: Context) {

    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)

    fun load(): Tokens? {
        val access = prefs.getString(KEY_ACCESS, null) ?: return null
        val refresh = prefs.getString(KEY_REFRESH, null) ?: return null
        if (access.isBlank() || refresh.isBlank()) return null
        return Tokens(
            accessToken = access,
            refreshToken = refresh,
            accessExpiresAtMillis = prefs.getLong(KEY_ACCESS_EXP, 0L),
            refreshExpiresAtMillis = prefs.getLong(KEY_REFRESH_EXP, 0L),
        )
    }

    fun save(tokens: Tokens) {
        prefs.edit()
            .putString(KEY_ACCESS, tokens.accessToken)
            .putString(KEY_REFRESH, tokens.refreshToken)
            .putLong(KEY_ACCESS_EXP, tokens.accessExpiresAtMillis)
            .putLong(KEY_REFRESH_EXP, tokens.refreshExpiresAtMillis)
            .apply()
    }

    /** Cached identity, so the first frame after a cold start has a name to show. */
    fun saveUser(user: AccountUser, access: Access) {
        prefs.edit()
            .putLong(KEY_USER_ID, user.id)
            .putString(KEY_USERNAME, user.username)
            .putString(KEY_FULL_NAME, user.fullName)
            .putString(KEY_EMAIL, user.email)
            .putBoolean(KEY_EMAIL_VERIFIED, user.emailVerified)
            .putString(KEY_AVATAR, user.avatarUrl)
            .putBoolean(KEY_PASSWORD_LOGIN, user.passwordLoginActive)
            .putStringSet(KEY_ROLES, access.roles.toSet())
            .putStringSet(KEY_PERMISSIONS, access.permissions)
            .apply()
    }

    fun loadUser(): AccountUser? {
        val id = prefs.getLong(KEY_USER_ID, 0L)
        if (id == 0L) return null
        return AccountUser.Empty.copy(
            id = id,
            username = prefs.getString(KEY_USERNAME, "").orEmpty(),
            fullName = prefs.getString(KEY_FULL_NAME, "").orEmpty(),
            email = prefs.getString(KEY_EMAIL, "").orEmpty(),
            emailVerified = prefs.getBoolean(KEY_EMAIL_VERIFIED, false),
            avatarUrl = prefs.getString(KEY_AVATAR, "").orEmpty(),
            passwordLoginActive = prefs.getBoolean(KEY_PASSWORD_LOGIN, false),
        )
    }

    fun loadAccess(): Access = Access(
        roles = prefs.getStringSet(KEY_ROLES, emptySet())?.toList().orEmpty(),
        permissions = prefs.getStringSet(KEY_PERMISSIONS, emptySet()).orEmpty(),
    )

    fun clear() {
        prefs.edit().clear().apply()
    }

    private companion object {
        const val PREFS = "xani.session"
        const val KEY_ACCESS = "access_token"
        const val KEY_REFRESH = "refresh_token"
        const val KEY_ACCESS_EXP = "access_expires_at"
        const val KEY_REFRESH_EXP = "refresh_expires_at"
        const val KEY_USER_ID = "user_id"
        const val KEY_USERNAME = "username"
        const val KEY_FULL_NAME = "full_name"
        const val KEY_EMAIL = "email"
        const val KEY_EMAIL_VERIFIED = "email_verified"
        const val KEY_AVATAR = "avatar_url"
        const val KEY_PASSWORD_LOGIN = "password_login_active"
        const val KEY_ROLES = "roles"
        const val KEY_PERMISSIONS = "permissions"
    }
}
