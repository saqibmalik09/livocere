package app.xani.feature.home

import android.content.Context
import android.content.SharedPreferences
import androidx.compose.runtime.Immutable
import app.xani.core.device.DeviceClass
import app.xani.core.isolate.runFeature
import app.xani.core.media.ImageLoader
import app.xani.core.net.ApiResponse
import app.xani.core.net.CommentData
import app.xani.core.net.LiveFeed
import app.xani.core.net.MediaConfig
import app.xani.core.net.PostData
import app.xani.core.net.PostPage
import app.xani.core.net.Xani
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.util.Locale

/**
 * The For You feed as the app sees it.
 *
 * Open: the last head page paints from disk before any request, then the network
 * page replaces it. Scroll: the next page is requested while the user is still
 * four cards away, so the pager never waits; posters for the next three cards are
 * warmed into the image cache as each page lands. Interact: like/save flip the
 * card and the count immediately, the server's true count snaps in with the ack,
 * and a failure rolls the card back. A post the user publishes arrives over the
 * live stream and is inserted at the head, so their own upload is in For You the
 * moment the ladder is ready.
 */
object FeedRepo {
    private const val PREFS = "xani.feed"
    private const val KEY_HEAD = "head"
    private const val KEY_USER = "user"
    private const val LOAD_AHEAD = 4
    private const val WARM_AHEAD = 3

    @Immutable
    data class State(
        val items: List<FeedPost> = emptyList(),
        val cursor: String = "",
        val loading: Boolean = false,
        val refreshing: Boolean = false,
        /** True when the visible page came from disk and the network has not answered yet. */
        val fromCache: Boolean = false,
        val offline: Boolean = false,
        val loaded: Boolean = false,
    )

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    private val _state = MutableStateFlow(State())
    val state: StateFlow<State> = _state.asStateFlow()

    private val _comments = MutableStateFlow<Map<Long, List<FeedComment>>>(emptyMap())
    val comments: StateFlow<Map<Long, List<FeedComment>>> = _comments.asStateFlow()

    @Volatile
    private var prefs: SharedPreferences? = null

    @Volatile
    private var maxVideoHeight = 720

    @Volatile
    private var userId = 0L
    private var loadJob: Job? = null

    /** Rung ceiling per device class: a Low phone decodes 360p, not 1080p. */
    private fun rungFor(device: DeviceClass) = when (device) {
        DeviceClass.Low -> 360
        DeviceClass.Mid -> 480
        DeviceClass.High -> 720
    }

    fun attach(context: Context) {
        if (prefs != null) return
        synchronized(this) {
            if (prefs != null) return
            val app = context.applicationContext
            ImageLoader.attach(app)
            maxVideoHeight = rungFor(DeviceClass.read(app))
            val p = app.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            prefs = p
            userId = p.getLong(KEY_USER, 0L)
            restore(p)
            scope.launch { LiveFeed.posts.collect(::onPostEvent) }
        }
    }

    /** Called by the session: the head cache belongs to one account. */
    fun signedIn(id: Long) {
        if (userId != 0L && userId != id) {
            _state.value = State()
            prefs?.edit()?.remove(KEY_HEAD)?.apply()
        }
        userId = id
        prefs?.edit()?.putLong(KEY_USER, id)?.apply()
    }

    fun signedOut() {
        userId = 0L
        _state.value = State()
        _comments.value = emptyMap()
        prefs?.edit()?.remove(KEY_HEAD)?.remove(KEY_USER)?.apply()
    }

    /** First composition of Home: paint cache, then revalidate the head once. */
    fun ensureLoaded() {
        if (_state.value.loaded || _state.value.refreshing) return
        refresh()
    }

    fun refresh() {
        if (_state.value.refreshing) return
        _state.update { it.copy(refreshing = true) }
        scope.launch {
            val r = Xani.media.feed()
            val page = r.value
            if (page != null) {
                prefs?.edit()?.putString(KEY_HEAD, page.raw)?.apply()
                val items = page.items.map(::toCard)
                _state.update {
                    it.copy(items = items, cursor = page.next, refreshing = false, fromCache = false, offline = false, loaded = true)
                }
                warm(items, 0)
            } else {
                _state.update { it.copy(refreshing = false, offline = r.isOffline, loaded = it.items.isNotEmpty()) }
            }
        }
    }

    fun loadMore() {
        val s = _state.value
        if (s.loading || s.cursor.isEmpty() || loadJob?.isActive == true) return
        _state.update { it.copy(loading = true) }
        loadJob = scope.launch {
            val r = Xani.media.feed(cursor = s.cursor)
            val page = r.value
            if (page != null) {
                val seen = HashSet<Long>(s.items.size + page.items.size)
                _state.update { cur ->
                    cur.items.forEach { seen.add(it.id) }
                    val fresh = page.items.map(::toCard).filter { seen.add(it.id) }
                    cur.copy(items = cur.items + fresh, cursor = page.next, loading = false)
                }
                warm(_state.value.items, s.items.size)
            } else {
                _state.update { it.copy(loading = false, offline = r.isOffline) }
            }
        }
    }

    /** The pager's settled index; drives prefetch and the next page. */
    fun onPage(index: Int) {
        val s = _state.value
        if (index >= s.items.size - LOAD_AHEAD) loadMore()
        warm(s.items, index + 1)
    }

    private fun warm(items: List<FeedPost>, from: Int) {
        for (i in from until minOf(items.size, from + WARM_AHEAD)) {
            val p = items[i]
            if (p.posterUrl.isNotEmpty()) ImageLoader.prefetch(p.posterUrl, 1080)
        }
    }

    // ─── reactions ───────────────────────────────────────────────────────────

    fun toggleLike(id: Long) = react(id, like = true)

    fun toggleSave(id: Long) = react(id, like = false)

    private fun react(id: Long, like: Boolean) {
        val before = _state.value.items.firstOrNull { it.id == id } ?: return
        val on = if (like) !before.liked else !before.saved
        patch(id) { p ->
            if (like) p.copy(liked = on, likeCount = (p.likeCount + if (on) 1 else -1).coerceAtLeast(0))
            else p.copy(saved = on, saveCount = (p.saveCount + if (on) 1 else -1).coerceAtLeast(0))
        }
        scope.launch {
            val r = if (like) Xani.media.like(id, on) else Xani.media.save(id, on)
            val ack = r.value
            if (ack != null) {
                patch(id) { p -> if (like) p.copy(liked = ack.on, likeCount = ack.count) else p.copy(saved = ack.on, saveCount = ack.count) }
            } else if (!r.isSessionExpired) {
                // Roll back to what the server last told us.
                patch(id) { p ->
                    if (like) p.copy(liked = before.liked, likeCount = before.likeCount)
                    else p.copy(saved = before.saved, saveCount = before.saveCount)
                }
            }
        }
    }

    private fun patch(id: Long, fn: (FeedPost) -> FeedPost) {
        _state.update { s ->
            val i = s.items.indexOfFirst { it.id == id }
            if (i < 0) s else s.copy(items = s.items.toMutableList().also { it[i] = fn(it[i]).withCounts() })
        }
    }

    // ─── comments ────────────────────────────────────────────────────────────

    fun loadComments(postId: Long) {
        scope.launch {
            val r = Xani.media.comments(postId)
            r.value?.let { (list, _) ->
                _comments.update { it + (postId to list.map(::toComment)) }
            }
        }
    }

    fun addComment(postId: Long, body: String) {
        val text = body.trim()
        if (text.isEmpty()) return
        scope.launch {
            val r = Xani.media.comment(postId, text)
            r.value?.let { (c, count) ->
                _comments.update { m -> m + (postId to listOf(toComment(c)) + m[postId].orEmpty()) }
                patch(postId) { it.copy(commentCount = count) }
            }
        }
    }

    // ─── live ────────────────────────────────────────────────────────────────

    /** The author's own post went live: put it at the head so it shows for them at once. */
    private fun onPostEvent(post: PostData) {
        if (!post.isLive || post.visibility != "public") return
        val card = toCard(post)
        _state.update { s ->
            if (s.items.any { it.id == post.id }) s
            else s.copy(items = listOf(card) + s.items, loaded = true)
        }
    }

    // ─── mapping ─────────────────────────────────────────────────────────────

    private fun restore(p: SharedPreferences) {
        val raw = p.getString(KEY_HEAD, null) ?: return
        val page = runFeature<PostPage?>(null) { PostPage.from(JSONObject(raw)) } ?: return
        val items = page.items.map(::toCard)
        _state.value = State(items = items, cursor = page.next, fromCache = true, loaded = items.isNotEmpty())
    }

    internal fun toCard(p: PostData): FeedPost {
        val a = p.author
        val handle = if (a.username.isNotEmpty()) "@${a.username}" else "@user"
        val name = a.fullName.ifBlank { a.username }
        val kind = when (p.kind) {
            "photo" -> FeedKind.Photo
            "text" -> FeedKind.Text
            else -> FeedKind.Video
        }
        return FeedPost(
            id = p.id,
            creator = Creator(
                handle = handle,
                name = name,
                verified = a.verified,
                initials = initials(name.ifBlank { a.username }),
                color = paletteFor(p.authorId),
            ),
            description = p.caption,
            sound = if (kind == FeedKind.Video) "Original sound – $handle" else "",
            likes = "", comments = "", shares = "", saves = "",
            kind = kind,
            authorId = p.authorId,
            posterUrl = MediaConfig.url(p.posterKey),
            videoUrl = if (kind == FeedKind.Video) MediaConfig.url(p.videoKey(maxVideoHeight)) else "",
            aspect = p.aspect,
            liked = p.liked,
            saved = p.saved,
            likeCount = p.counts.likes,
            commentCount = p.counts.comments,
            saveCount = p.counts.saves,
            shareCount = p.counts.shares,
            allowComments = p.allowComments,
        ).withCounts()
    }

    private fun FeedPost.withCounts() = copy(
        likes = compact(likeCount.toLong()),
        comments = compact(commentCount.toLong()),
        saves = compact(saveCount.toLong()),
        shares = compact(shareCount.toLong()),
    )

    private fun toComment(c: CommentData) = FeedComment(
        id = c.id,
        user = c.author.username.ifBlank { "user" },
        text = c.body,
        time = relativeTime(c.createdAt),
        likes = c.likes,
        color = paletteFor(c.author.id),
    )

    private val palette = longArrayOf(0xFF7C3AED, 0xFFEC4899, 0xFF0EA5E9, 0xFFF59E0B, 0xFF10B981, 0xFF6366F1, 0xFFEF4444, 0xFFF472B6)

    internal fun paletteFor(id: Long): Long = palette[((id ushr 7) % palette.size).toInt().coerceAtLeast(0)]

    internal fun initials(name: String): String {
        val parts = name.trim().split(' ', '_', '.').filter { it.isNotEmpty() }
        return when {
            parts.isEmpty() -> "•"
            parts.size == 1 -> parts[0].take(2).uppercase()
            else -> (parts[0].take(1) + parts[1].take(1)).uppercase()
        }
    }

    /** 847300 → "847.3K", 1200000 → "1.2M", 0 → "0". */
    internal fun compact(n: Long): String = when {
        n < 1_000 -> n.toString()
        n < 1_000_000 -> trim1(n / 1_000.0) + "K"
        n < 1_000_000_000 -> trim1(n / 1_000_000.0) + "M"
        else -> trim1(n / 1_000_000_000.0) + "B"
    }

    private fun trim1(v: Double): String {
        val s = String.format(Locale.US, "%.1f", v)
        return if (s.endsWith(".0")) s.dropLast(2) else s
    }

    /** RFC3339 → "2h"; the sheet renders it verbatim. */
    internal fun relativeTime(rfc3339: String): String {
        val t = runFeature(0L) { java.time.Instant.parse(rfc3339).toEpochMilli() }
        if (t == 0L) return ""
        val d = (System.currentTimeMillis() - t).coerceAtLeast(0) / 1000
        return when {
            d < 60 -> "now"
            d < 3600 -> "${d / 60}m"
            d < 86400 -> "${d / 3600}h"
            d < 86400 * 7 -> "${d / 86400}d"
            else -> "${d / (86400 * 7)}w"
        }
    }

    private val <T> ApiResponse<T>.isOffline: Boolean get() = isTransport
}
