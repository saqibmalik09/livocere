package app.xani.feature.gamerank

import android.os.SystemClock
import app.xani.core.net.ApiResponse
import app.xani.core.net.GameRankClaimResult
import app.xani.core.net.GameRankOverview
import app.xani.core.net.Xani
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * One cached read of `/v1/me/game-rank` shared by the profile progress pane
 * and anything else that shows the player's winning level. No configured
 * levels = nothing is drawn, so the surface simply does not appear until an
 * operator sets a ladder up.
 *
 * Mirrors CommissionGate: a short TTL, one in-flight read, and state keyed to
 * the signed-in account so a switch never shows the previous player's level.
 */
object GameRankGate {
    private const val TTL_MS = 60_000L

    private val _overview = MutableStateFlow<GameRankOverview?>(null)
    val overview: StateFlow<GameRankOverview?> = _overview

    private val lock = Mutex()
    private var fetchedAt = 0L
    private var forUser = 0L

    suspend fun load(force: Boolean = false): GameRankOverview? = lock.withLock {
        val me = Xani.session.currentUserId
        if (forUser != me) {
            _overview.value = null
            fetchedAt = 0L
        }
        val fresh = _overview.value != null && SystemClock.elapsedRealtime() - fetchedAt < TTL_MS
        if (!force && fresh) return _overview.value
        val got = Xani.gameRank.me().value ?: return _overview.value
        _overview.value = got
        fetchedAt = SystemClock.elapsedRealtime()
        forUser = me
        got
    }

    /** True once we know this account has a ladder or a reward to show. */
    suspend fun visible(): Boolean = load()?.visible == true

    /**
     * Claim every open reward and refresh the cached standing, so the profile
     * pane and the rewards pane agree the moment either one claims. The
     * server keys the payout on [clientId], so a retry credits once; the
     * caller keeps one key per attempt and mints a new one on success.
     */
    suspend fun claim(clientId: String): ApiResponse<GameRankClaimResult> {
        val r = Xani.gameRank.claim(clientId)
        if (r.ok) load(force = true)
        return r
    }

    fun reset() {
        _overview.value = null
        fetchedAt = 0L
        forUser = 0L
    }
}
