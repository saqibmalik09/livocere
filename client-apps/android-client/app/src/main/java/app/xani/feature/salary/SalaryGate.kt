package app.xani.feature.salary

import android.os.SystemClock
import app.xani.core.net.SalaryOverview
import app.xani.core.net.SalaryUnitsPage
import app.xani.core.net.Xani
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * One cached read of `/v1/me/salary` shared by the drawer row and the
 * screen. Empty programs = this user is not on any campaign, so the row
 * stays hidden. The screen always forces a fresh read.
 *
 * Team lists are cached per program, at most four entries, and dropped
 * on leave / reset.
 */
object SalaryGate {
    private const val TTL_MS = 60_000L
    private const val UNITS_MAX = 4

    private val _overview = MutableStateFlow<SalaryOverview?>(null)
    val overview: StateFlow<SalaryOverview?> = _overview

    private val lock = Mutex()
    private var fetchedAt = 0L
    private var forUser = 0L

    private data class UnitsMem(
        val userId: Long,
        val programId: Long,
        val page: SalaryUnitsPage,
        val at: Long,
    )

    private val unitsLock = Any()
    private val unitsMem = ArrayList<UnitsMem>(UNITS_MAX)

    suspend fun load(force: Boolean = false): SalaryOverview? = lock.withLock {
        val me = Xani.session.currentUserId
        if (forUser != me) clearUnits()
        val fresh = _overview.value != null && forUser == me && SystemClock.elapsedRealtime() - fetchedAt < TTL_MS
        if (!force && fresh) return _overview.value
        val got = Xani.salary.me().value ?: return _overview.value?.takeIf { forUser == me }
        _overview.value = got
        fetchedAt = SystemClock.elapsedRealtime()
        forUser = me
        got
    }

    /** True once we know this account has at least one matching program. */
    suspend fun visible(): Boolean = load()?.programs?.isNotEmpty() == true

    fun cachedUnits(programId: Long): SalaryUnitsPage? {
        val me = Xani.session.currentUserId
        val now = SystemClock.elapsedRealtime()
        synchronized(unitsLock) {
            return unitsMem.find {
                it.userId == me && it.programId == programId && now - it.at < TTL_MS
            }?.page
        }
    }

    suspend fun units(programId: Long): SalaryUnitsPage? {
        cachedUnits(programId)?.let { return it }
        val got = Xani.salary.units(programId = programId).value ?: return null
        val me = Xani.session.currentUserId
        val now = SystemClock.elapsedRealtime()
        synchronized(unitsLock) {
            unitsMem.removeAll { it.userId != me || it.programId == programId }
            if (unitsMem.size >= UNITS_MAX) unitsMem.removeAt(0)
            unitsMem.add(UnitsMem(me, programId, got, now))
        }
        return got
    }

    fun clearUnits() {
        synchronized(unitsLock) { unitsMem.clear() }
    }

    fun reset() {
        _overview.value = null
        fetchedAt = 0L
        forUser = 0L
        clearUnits()
    }
}
