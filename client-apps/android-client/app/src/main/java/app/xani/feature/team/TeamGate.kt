package app.xani.feature.team

import android.os.SystemClock
import app.xani.core.net.TeamOverview
import app.xani.core.net.Xani
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Drawer visibility plus a short overview cache. Probe is a cheap EXISTS so
 * opening the profile menu does not walk the downline; the screen always
 * forces a fresh read for the period it is showing.
 */
object TeamGate {
    private const val TTL_MS = 60_000L

    private val lock = Mutex()
    private var eligible: Boolean? = null
    private var eligibleAt = 0L
    private var eligibleFor = 0L

    suspend fun visible(): Boolean {
        if (Xani.session.currentAccess.hasTeamRole) return true
        return lock.withLock {
            val me = Xani.session.currentUserId
            val fresh = eligible != null && eligibleFor == me && SystemClock.elapsedRealtime() - eligibleAt < TTL_MS
            if (fresh) return@withLock eligible == true
            val got = Xani.team.probe().value
                ?: return@withLock eligible == true && eligibleFor == me
            eligible = got.eligible
            eligibleAt = SystemClock.elapsedRealtime()
            eligibleFor = me
            got.eligible
        }
    }

    fun reset() {
        eligible = null
        eligibleAt = 0L
        eligibleFor = 0L
    }
}
