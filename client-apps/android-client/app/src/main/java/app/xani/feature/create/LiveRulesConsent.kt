package app.xani.feature.create

import android.content.Context
import android.content.SharedPreferences

/**
 * First-time livestream rules: one accept per account. A new login on the same
 * phone still sees the sheet. After agree, go-live never shows it again.
 */
internal object LiveRulesConsent {
    private const val PREFS = "xani.live_rules"
    private var prefs: SharedPreferences? = null

    fun install(context: Context) {
        if (prefs != null) return
        prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
    }

    fun agreed(userId: Long): Boolean {
        if (userId == 0L) return false
        return prefs?.getBoolean(key(userId), false) == true
    }

    fun markAgreed(userId: Long) {
        if (userId == 0L) return
        prefs?.edit()?.putBoolean(key(userId), true)?.apply()
    }

    private fun key(userId: Long) = "$userId.agreed"
}
