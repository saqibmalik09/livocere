package app.xani.feature.social

import android.content.Context
import android.widget.Toast
import app.xani.core.net.Xani
import app.xani.feature.notify.PushRouter
import app.xani.i18n.Copy

/**
 * Join a host's open room from profile / search / people rows — same path as
 * a live push: [PushRouter.requestLive] → Home peeks + opens [LiveViewer].
 *
 * Re-reads the room before navigating so a host who went offline between paint
 * and tap gets a toast instead of a blank hang on an ended id. A transport
 * miss still navigates: Home peeks again on the join path.
 */
object LiveJoin {
    /**
     * @return true when navigation was requested; false when the room is gone
     * (toast already shown).
     */
    suspend fun open(context: Context, roomId: Long, copy: Copy): Boolean {
        if (roomId <= 0L) return false
        val r = Xani.calls.liveGet(roomId)
        val room = r.value
        when {
            room != null && room.live -> {
                PushRouter.requestLive(room.id)
                return true
            }
            // Offline peek: still hand off to Home's join path rather than
            // stranding the tap with a false "ended".
            r.isTransport -> {
                PushRouter.requestLive(roomId)
                return true
            }
            else -> {
                Toast.makeText(context, copy.t(Copy.LiveWatchEndedTitle), Toast.LENGTH_SHORT).show()
                return false
            }
        }
    }
}
