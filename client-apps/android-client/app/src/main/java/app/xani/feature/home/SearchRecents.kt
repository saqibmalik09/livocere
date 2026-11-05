package app.xani.feature.home

import android.content.Context
import android.content.SharedPreferences
import app.xani.core.net.PersonData
import org.json.JSONArray
import org.json.JSONObject

/**
 * Searches this account actually ran, and profiles they actually opened from
 * search. Stored on device, per account. Nothing here is a sample.
 *
 * UI thread only: the list is a handful of short rows, read once when search
 * opens and rewritten on a tap.
 */
internal object SearchRecents {
    private const val PREFS = "xani.search.recents"
    /** How many rows the page shows before "See more". */
    const val PREVIEW = 5
    private const val MAX = 20

    data class Entry(
        /** 0 for a text query. */
        val personId: Long,
        val text: String,
        val username: String,
        val avatarUrl: String,
    ) {
        val isPerson: Boolean get() = personId > 0L
        val key: String get() = if (isPerson) "p:$personId" else "q:${text.lowercase()}"
    }

    private var prefs: SharedPreferences? = null
    private var userId = 0L
    private var items: List<Entry> = emptyList()

    fun load(context: Context, userId: Long): List<Entry> {
        ensure(context)
        if (this.userId != userId) {
            this.userId = userId
            items = read()
        }
        return items
    }

    /** A query the user submitted (Search) or used to open a person. */
    fun rememberQuery(context: Context, userId: Long, query: String): List<Entry> {
        val text = query.trim().take(80)
        if (text.length < 2) return load(context, userId)
        return push(context, userId, Entry(personId = 0L, text = text, username = "", avatarUrl = ""))
    }

    /** A profile opened from a search hit or from this list. */
    fun rememberPerson(context: Context, userId: Long, person: PersonData): List<Entry> {
        if (person.id <= 0L) return load(context, userId)
        val handle = person.username.trim().removePrefix("@").take(40)
        val name = person.fullName.trim().take(80).ifBlank { handle }
        if (name.isBlank()) return load(context, userId)
        return push(
            context,
            userId,
            Entry(personId = person.id, text = name, username = handle, avatarUrl = person.avatarUrl.take(512)),
        )
    }

    /** Move a row the user tapped back to the top. */
    fun touch(context: Context, userId: Long, entry: Entry): List<Entry> = push(context, userId, entry)

    fun remove(context: Context, userId: Long, entry: Entry): List<Entry> {
        load(context, userId)
        if (this.userId == 0L) return emptyList()
        if (items.none { it.key == entry.key }) return items
        items = items.filterNot { it.key == entry.key }
        write()
        return items
    }

    private fun push(context: Context, userId: Long, entry: Entry): List<Entry> {
        load(context, userId)
        if (this.userId == 0L || entry.text.isBlank()) return items
        val next = ArrayList<Entry>(MAX)
        next.add(entry)
        for (e in items) {
            if (next.size >= MAX) break
            if (e.key != entry.key) next.add(e)
        }
        items = next
        write()
        return items
    }

    private fun ensure(context: Context) {
        if (prefs != null) return
        prefs = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
    }

    private fun read(): List<Entry> {
        if (userId == 0L) return emptyList()
        val raw = prefs?.getString(key(userId), null) ?: return emptyList()
        val parsed = runCatching {
            val arr = JSONArray(raw)
            buildList {
                for (i in 0 until arr.length()) {
                    val o = arr.optJSONObject(i) ?: continue
                    // Ids are strings: a JSON number past 2^53 would round the account.
                    val id = o.optString("id", "").toLongOrNull() ?: o.optLong("id", 0L)
                    val text = o.optString("t", "").trim().take(80)
                    if (id > 0L) {
                        val handle = o.optString("u", "").trim().take(40)
                        val name = text.ifBlank { handle }
                        if (name.isNotBlank()) add(Entry(id, name, handle, o.optString("a", "").take(512)))
                    } else if (text.length >= 2) {
                        add(Entry(0L, text, "", ""))
                    }
                }
            }
        }.getOrDefault(emptyList())
        return parsed.distinctBy { it.key }.take(MAX)
    }

    private fun write() {
        val uid = userId
        val p = prefs ?: return
        if (uid == 0L) return
        val arr = JSONArray()
        for (e in items) {
            val o = JSONObject()
            o.put("t", e.text)
            if (e.isPerson) {
                o.put("id", e.personId.toString())
                o.put("u", e.username)
                o.put("a", e.avatarUrl)
            }
            arr.put(o)
        }
        p.edit().putString(key(uid), arr.toString()).apply()
    }

    private fun key(userId: Long) = "u$userId"
}
