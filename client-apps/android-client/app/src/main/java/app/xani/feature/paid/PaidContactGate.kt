package app.xani.feature.paid

import android.os.SystemClock
import app.xani.core.net.PaidOverview
import app.xani.core.net.Xani
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * One cached read of `/v1/me/paid-contact` shared by the drawer row, the
 * thread banner and the earnings screen, so opening ten chats costs one
 * request, not ten. The screen itself always forces a fresh read.
 */
object PaidContactGate {
    private const val TTL_MS = 60_000L

    private val _overview = MutableStateFlow<PaidOverview?>(null)
    val overview: StateFlow<PaidOverview?> = _overview

    private val lock = Mutex()
    private var fetchedAt = 0L
    private var forUser = 0L

    /** The cached card, re-read when stale, [force]d, or the account changed. Null = unreachable. */
    suspend fun load(force: Boolean = false): PaidOverview? = lock.withLock {
        val me = Xani.session.currentUserId
        val fresh = _overview.value != null && forUser == me && SystemClock.elapsedRealtime() - fetchedAt < TTL_MS
        if (!force && fresh) return _overview.value
        val got = Xani.paid.me().value ?: return _overview.value?.takeIf { forUser == me }
        _overview.value = got
        fetchedAt = SystemClock.elapsedRealtime()
        forUser = me
        got
    }

    /** True / false once known; null while the server has not answered yet. */
    suspend fun enabled(): Boolean? = load()?.enabled

    /** Forget the card (sign-out, account switch). */
    fun reset() {
        _overview.value = null
        fetchedAt = 0L
        forUser = 0L
    }
}
