package app.xani.feature.social

import androidx.compose.runtime.mutableStateOf

/**
 * When Inbox opens a host DM from inside a live, arm this with the room id so
 * ChatThread's back returns to that broad instead of stranding the user on
 * the Inbox tab (bottom-nav Home was the only way back).
 */
object LiveWatchReturn {
    val roomId = mutableStateOf(0L)

    fun arm(id: Long) {
        if (id > 0L) roomId.value = id
    }

    /** Clears and returns the armed room, or 0 when none. */
    fun take(): Long {
        val id = roomId.value
        roomId.value = 0L
        return id
    }

    fun clear() {
        roomId.value = 0L
    }
}
