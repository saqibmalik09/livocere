package app.xani.feature.commission

import android.os.SystemClock
import app.xani.core.net.CommissionOverview
import app.xani.core.net.Xani
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * One cached read of `/v1/me/commission` shared by the drawer row and the
 * screen. Empty programs = this user is not on any campaign, so the row
 * stays hidden. The screen always forces a fresh read.
 */
object CommissionGate {
    private const val TTL_MS = 60_000L

    private val _overview = MutableStateFlow<CommissionOverview?>(null)
    val overview: StateFlow<CommissionOverview?> = _overview

    private val lock = Mutex()
    private var fetchedAt = 0L
    private var forUser = 0L

    suspend fun load(force: Boolean = false): CommissionOverview? = lock.withLock {
        val me = Xani.session.currentUserId
        val fresh = _overview.value != null && forUser == me && SystemClock.elapsedRealtime() - fetchedAt < TTL_MS
        if (!force && fresh) return _overview.value
        val got = Xani.commission.me().value ?: return _overview.value?.takeIf { forUser == me }
        _overview.value = got
        fetchedAt = SystemClock.elapsedRealtime()
        forUser = me
        got
    }

    /** True once we know this account has at least one matching program. */
    suspend fun visible(): Boolean = load()?.programs?.isNotEmpty() == true

    fun reset() {
        _overview.value = null
        fetchedAt = 0L
        forUser = 0L
    }
}
