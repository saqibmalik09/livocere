package app.xani.feature.commission

import android.os.SystemClock
import app.xani.core.net.CommissionHostsPage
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
 *
 * Team sending lists are cached per bucket (day/week/month/period) for the
 * current program, at most four entries, and dropped on leave / reset.
 */
object CommissionGate {
    private const val TTL_MS = 60_000L
    private const val HOSTS_MAX = 4

    private val _overview = MutableStateFlow<CommissionOverview?>(null)
    val overview: StateFlow<CommissionOverview?> = _overview

    private val lock = Mutex()
    private var fetchedAt = 0L
    private var forUser = 0L

    private data class HostsMem(
        val userId: Long,
        val programId: Long,
        val bucket: String,
        val page: CommissionHostsPage,
        val at: Long,
    )

    private val hostsLock = Any()
    private val hostsMem = ArrayList<HostsMem>(HOSTS_MAX)

    suspend fun load(force: Boolean = false): CommissionOverview? = lock.withLock {
        val me = Xani.session.currentUserId
        if (forUser != me) clearHosts()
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

    fun cachedHosts(programId: Long, bucket: String): CommissionHostsPage? {
        val me = Xani.session.currentUserId
        val now = SystemClock.elapsedRealtime()
        synchronized(hostsLock) {
            return hostsMem.find {
                it.userId == me && it.programId == programId && it.bucket == bucket && now - it.at < TTL_MS
            }?.page
        }
    }

    suspend fun hosts(programId: Long, bucket: String): CommissionHostsPage? {
        cachedHosts(programId, bucket)?.let { return it }
        val got = Xani.commission.hosts(programId = programId, bucket = bucket).value ?: return null
        val me = Xani.session.currentUserId
        val now = SystemClock.elapsedRealtime()
        synchronized(hostsLock) {
            hostsMem.removeAll { it.userId != me || it.programId != programId || it.bucket == bucket }
            if (hostsMem.size >= HOSTS_MAX) hostsMem.removeAt(0)
            hostsMem.add(HostsMem(me, programId, bucket, got, now))
        }
        return got
    }

    fun clearHosts() {
        synchronized(hostsLock) { hostsMem.clear() }
    }

    fun reset() {
        _overview.value = null
        fetchedAt = 0L
        forUser = 0L
        clearHosts()
    }
}
