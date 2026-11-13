package app.xani.feature.home

import android.content.Context
import android.content.SharedPreferences
import app.xani.core.net.LiveRoomData
import app.xani.feature.profile.ProfileStore
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import org.json.JSONArray
import org.json.JSONObject

/**
 * Rooms this account joined (viewer or host), newest first. Each room id
 * appears once; an entry older than [TTL_MS] is dropped. Capped so a long
 * session cannot grow the list. Host go-lives additionally keep only the
 * latest room for that host so audio→video / close→reopen does not stack
 * My → Recent tiles. Viewer joins of other hosts still accumulate (24h).
 * The My tab's Recent pill reads [rooms]. A room still in the live
 * directory is drawn from that fresher card. SharedPreferences outlive
 * process death; kill does not wipe history.
 */
internal object LiveJoinHistory {
    private const val PREFS = "live_join_history"
    private const val KEY = "rooms"
    private const val CAP = 20
    /** How long a join stays on Recent after the last successful enter. */
    private const val TTL_MS = 24L * 60L * 60L * 1000L

    private val _rooms = MutableStateFlow<List<LiveTile>>(emptyList())
    val rooms: StateFlow<List<LiveTile>> = _rooms

    private var prefs: SharedPreferences? = null

    fun install(context: Context) {
        if (prefs != null) return
        val p = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        prefs = p
        _rooms.value = decode(p.getString(KEY, null))
    }

    /**
     * Successful enter (viewer join or host go-live / resume). One row per
     * [LiveTile.roomId]: re-entering the same live moves it to the front and
     * refreshes the 24h clock. When [asHost] is true, prior rows for the
     * same [LiveTile.hostId] are dropped so repeated go-lives leave a single
     * Recent tile. Viewer joins leave other hosts' rooms untouched.
     */
    fun note(room: LiveRoomData, asHost: Boolean = false) {
        if (room.id == 0L) return
        val now = System.currentTimeMillis()
        val tile = room.toTile()
        val next = ArrayList<LiveTile>(CAP)
        next.add(tile)
        val keepUntil = now - TTL_MS
        val dropHostId = if (asHost && tile.hostId != 0L) tile.hostId else 0L
        for (old in _rooms.value) {
            if (next.size >= CAP) break
            if (old.roomId == tile.roomId) continue
            if (dropHostId != 0L && old.hostId == dropHostId) continue
            val at = joinedAt[old.roomId] ?: keepUntil
            if (at < keepUntil) continue
            next.add(old)
        }
        joinedAt[tile.roomId] = now
        // Drop clocks for rooms no longer listed.
        val keep = next.map { it.roomId }.toHashSet()
        joinedAt.keys.retainAll(keep)
        publish(next)
    }

    /**
     * Drop entries older than 24h and collapse stacked self-hosted rooms to
     * the newest one (list is newest-first). Call when the Recent pill is shown.
     */
    fun prune() {
        val now = System.currentTimeMillis()
        val keepUntil = now - TTL_MS
        val cur = _rooms.value
        val me = ProfileStore.currentUserId
        var keptSelfHost = false
        val next = ArrayList<LiveTile>(cur.size)
        for (t in cur) {
            if ((joinedAt[t.roomId] ?: 0L) < keepUntil) continue
            if (me != 0L && t.hostId == me) {
                if (keptSelfHost) continue
                keptSelfHost = true
            }
            next.add(t)
        }
        if (next.size == cur.size) return
        val keep = next.map { it.roomId }.toHashSet()
        joinedAt.keys.retainAll(keep)
        publish(next)
    }

    private val joinedAt = HashMap<Long, Long>()

    private fun publish(next: List<LiveTile>) {
        _rooms.value = next
        val arr = JSONArray()
        for (t in next) {
            val at = joinedAt[t.roomId] ?: System.currentTimeMillis()
            arr.put(encode(t, at))
        }
        prefs?.edit()?.putString(KEY, arr.toString())?.apply()
    }

    private fun encode(t: LiveTile, joinedAtMs: Long): JSONObject = JSONObject()
        .put("id", t.roomId)
        .put("hostId", t.hostId)
        .put("host", t.host)
        .put("name", t.name)
        .put("category", t.category)
        .put("initials", t.initials)
        .put("color", t.color)
        .put("flag", t.flag)
        .put("country", t.country)
        .put("kind", if (t.kind == LiveKind.Audio) "audio" else "video")
        .put("avatar", t.avatarUrl)
        .put("cover", t.coverUrl)
        .put("locked", t.locked)
        .put("friends", t.friendsOnly)
        .put("joinedAt", joinedAtMs)

    private fun decode(raw: String?): List<LiveTile> {
        if (raw.isNullOrBlank()) return emptyList()
        return try {
            val arr = JSONArray(raw)
            val out = ArrayList<LiveTile>(arr.length().coerceAtMost(CAP))
            val now = System.currentTimeMillis()
            val keepUntil = now - TTL_MS
            val seenRooms = HashSet<Long>()
            joinedAt.clear()
            for (i in 0 until arr.length()) {
                if (out.size >= CAP) break
                val o = arr.optJSONObject(i) ?: continue
                val id = o.optLong("id")
                if (id == 0L || !seenRooms.add(id)) continue
                // Missing joinedAt (older builds): treat as "just now" so a
                // one-time upgrade does not wipe the whole Recent list.
                val at = o.optLong("joinedAt", now)
                if (at < keepUntil) continue
                joinedAt[id] = at
                out.add(
                    LiveTile(
                        id = id,
                        host = o.optString("host"),
                        name = o.optString("name").ifBlank { "Live" },
                        viewers = "",
                        category = o.optString("category"),
                        initials = o.optString("initials"),
                        color = o.optLong("color", 0xFF7C3AED),
                        flag = o.optString("flag").ifBlank { "🌍" },
                        country = o.optString("country").ifBlank { "ALL" },
                        kind = if (o.optString("kind") == "audio") LiveKind.Audio else LiveKind.Video,
                        roomId = id,
                        hostId = o.optLong("hostId"),
                        avatarUrl = o.optString("avatar"),
                        coverUrl = o.optString("cover"),
                        locked = o.optBoolean("locked"),
                        friendsOnly = o.optBoolean("friends"),
                    ),
                )
            }
            out
        } catch (_: Exception) {
            emptyList()
        }
    }
}
