package app.xani.feature.social

import android.content.Context
import android.content.SharedPreferences
import androidx.compose.foundation.layout.requiredHeight
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import app.xani.core.media.AnimatedRemoteImage
import app.xani.core.net.LevelData
import app.xani.core.net.LiveFeed
import app.xani.core.net.MediaConfig
import app.xani.core.net.WearEvent
import app.xani.feature.gift.LottieLoader
import app.xani.feature.gift.SvgaLoader
import app.xani.feature.gift.SvgaPlayer
import app.xani.feature.gift.SvgaPlayerState
import app.xani.feature.profile.ProfileStore
import com.airbnb.lottie.compose.LottieAnimation
import com.airbnb.lottie.compose.LottieConstants
import com.airbnb.lottie.compose.animateLottieCompositionAsState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.json.JSONArray

/**
 * Who is wearing which avatar frame (and name badge), by user id — the one map
 * every avatar on every surface reads. Payloads that carry frame fields (people
 * lists, live rosters, profile reads, a purchase ack) teach it; an avatar that
 * only knows the user id still draws the right ring. Values are storage keys or
 * absolute URLs, resolved at draw time like avatars are.
 *
 * The maps persist across process death: the ring on your own profile header
 * draws on the first frame after a cold start, not seconds later when the
 * network read lands.
 */
object FrameStore {
    data class Frame(val url: String, val mime: String)

    private val _frames = MutableStateFlow<Map<Long, Frame>>(emptyMap())
    val frames: StateFlow<Map<Long, Frame>> = _frames.asStateFlow()

    /** Badges worn next to the name, same contract as frames. */
    private val _badges = MutableStateFlow<Map<Long, Frame>>(emptyMap())
    val badges: StateFlow<Map<Long, Frame>> = _badges.asStateFlow()

    /**
     * The entry this account plays on go-live and on room entry. Not a frame:
     * profile avatars never draw it.
     */
    data class EntranceWear(
        val url: String,
        val mime: String,
        val durationMs: Int,
        val soundKey: String,
        /** The room already announces kind "entrance"; this device must not play it twice. */
        val serverAnnounced: Boolean,
    )

    private val _entranceAssets = MutableStateFlow<Set<String>>(emptySet())
    val entranceAssets: StateFlow<Set<String>> = _entranceAssets.asStateFlow()

    private val _entranceWear = MutableStateFlow<EntranceWear?>(null)
    val entranceWearFlow: StateFlow<EntranceWear?> = _entranceWear.asStateFlow()

    private var prefs: SharedPreferences? = null
    private var listening = false
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    /** One cheap SharedPreferences read at process start; safe to call twice. */
    fun attach(context: Context) {
        if (prefs == null) {
            val p = context.applicationContext.getSharedPreferences("xani.worn", Context.MODE_PRIVATE)
            prefs = p
            val keys = loadEntranceKeys(p)
            _entranceAssets.value = keys
            _entranceWear.value = loadWear(p)
            // What the network taught this session already wins over the disk copy.
            // An entry asset saved into the frame slot is not a frame.
            _frames.update { fresh ->
                val loaded = load(p, "frames").mapValues { (_, f) ->
                    if (f.url.isNotEmpty() && f.url in keys) Frame("", "") else f
                }
                loaded + fresh
            }
            _badges.update { fresh -> load(p, "badges") + fresh }
        }
        listenWear()
    }

    /** Dashboard expire/revoke and self activate/park land here while signed in. */
    private fun listenWear() {
        if (listening) return
        listening = true
        scope.launch {
            LiveFeed.wear.collect { applyWear(it) }
        }
    }

    /** Apply a server wear snapshot; empty urls clear the matching slot. */
    fun applyWear(ev: WearEvent) {
        val id = ev.userId.takeIf { it > 0L } ?: ProfileStore.currentUserId
        if (id == 0L) return
        if (ev.entranceUrl.isNotEmpty()) noteEntrances(listOf(ev.entranceUrl))
        learn(id, ev.frameUrl, ev.frameMime)
        learnBadge(id, ev.badgeUrl, ev.badgeMime)
        if (id == ProfileStore.currentUserId) {
            setEntranceWear(
                if (ev.entranceUrl.isEmpty()) null
                else EntranceWear(
                    url = ev.entranceUrl,
                    mime = ev.entranceMime,
                    durationMs = ev.entranceMs,
                    soundKey = ev.entranceSound,
                    serverAnnounced = false,
                ),
            )
        }
    }

    /** True when [url] is an entrance effect, so a profile ring must not draw it. */
    fun isEntranceAsset(url: String): Boolean = url.isNotEmpty() && url in _entranceAssets.value

    fun entranceWear(): EntranceWear? = _entranceWear.value

    /** Remember entrance assets so a later profile read cannot wear them as a frame. */
    fun noteEntrances(urls: Iterable<String>) {
        val add = ArrayList<String>(4)
        for (u in urls) if (u.isNotEmpty()) add.add(u)
        if (add.isEmpty()) return
        val before = _entranceAssets.value
        if (add.all { it in before }) return
        val next = LinkedHashSet(before)
        next.addAll(add)
        while (next.size > 128) {
            val it = next.iterator()
            if (!it.hasNext()) break
            it.next()
            it.remove()
        }
        if (next == before) return
        _entranceAssets.value = next
        saveEntranceKeys(next)
    }

    /**
     * A frame or badge that was once remembered as an entry is a frame or badge.
     * Drop those keys so the profile ring and the name badge can draw them.
     */
    fun releaseEntrances(urls: Iterable<String>) {
        val drop = HashSet<String>(4)
        for (u in urls) if (u.isNotEmpty()) drop.add(u)
        if (drop.isEmpty()) return
        val before = _entranceAssets.value
        if (drop.none { it in before }) return
        val next = LinkedHashSet(before)
        next.removeAll(drop)
        if (next == before) return
        _entranceAssets.value = next
        saveEntranceKeys(next)
    }

    fun setEntranceWear(wear: EntranceWear?) {
        val next = wear?.takeIf { it.url.isNotEmpty() }
        if (_entranceWear.value == next) return
        _entranceWear.value = next
        saveWear(next)
    }

    /**
     * Record what [id] is wearing. An empty [url] means "none" and clears a
     * stale ring — an expiry or a swap seen by any surface updates all of them.
     */
    fun learn(id: Long, url: String, mime: String) {
        if (id == 0L) return
        // An entry is not an avatar frame. Keep the real ring if one is already
        // stored; never write the entry asset into the frame slot.
        if (url.isNotEmpty() && isEntranceAsset(url)) {
            val cur = _frames.value[id]
            if (cur != null && cur.url.isNotEmpty() && !isEntranceAsset(cur.url)) return
            if (cur == null || cur.url.isEmpty()) return
            _frames.update { it + (id to Frame("", "")) }
            save("frames", _frames.value)
            return
        }
        val cur = _frames.value[id]
        if (cur != null && cur.url == url && cur.mime == mime) return
        _frames.update { it + (id to Frame(url, mime)) }
        save("frames", _frames.value)
    }

    /** Record the badge [id] wears next to their name; empty [url] clears it. */
    fun learnBadge(id: Long, url: String, mime: String) {
        if (id == 0L) return
        val cur = _badges.value[id]
        if (cur != null && cur.url == url && cur.mime == mime) return
        _badges.update { it + (id to Frame(url, mime)) }
        save("badges", _badges.value)
    }

    fun signedOut() {
        _frames.value = emptyMap()
        _badges.value = emptyMap()
        _entranceAssets.value = emptySet()
        _entranceWear.value = null
        prefs?.edit()?.clear()?.apply()
    }

    /** Flat [id, url, mime, …] triples; bounded so the file never grows past a page. */
    private fun save(key: String, map: Map<Long, Frame>) {
        val p = prefs ?: return
        val arr = JSONArray()
        var left = 64
        for ((id, f) in map) {
            if (left-- <= 0) break
            arr.put(id.toString()).put(f.url).put(f.mime)
        }
        p.edit().putString(key, arr.toString()).apply()
    }

    private fun saveEntranceKeys(keys: Set<String>) {
        val p = prefs ?: return
        val arr = JSONArray()
        for (k in keys) arr.put(k)
        p.edit().putString("entrance_assets", arr.toString()).apply()
    }

    private fun loadEntranceKeys(p: SharedPreferences): Set<String> = runCatching {
        val arr = JSONArray(p.getString("entrance_assets", "") ?: "")
        val out = LinkedHashSet<String>()
        for (i in 0 until arr.length()) {
            val s = arr.optString(i)
            if (s.isNotEmpty()) out.add(s)
        }
        out
    }.getOrDefault(emptySet())

    private fun saveWear(wear: EntranceWear?) {
        val p = prefs ?: return
        if (wear == null) {
            p.edit().remove("entrance_wear").apply()
            return
        }
        val arr = JSONArray().put(wear.url).put(wear.mime).put(wear.durationMs).put(wear.soundKey)
            .put(if (wear.serverAnnounced) 1 else 0)
        p.edit().putString("entrance_wear", arr.toString()).apply()
    }

    private fun loadWear(p: SharedPreferences): EntranceWear? = runCatching {
        val raw = p.getString("entrance_wear", "") ?: return@runCatching null
        if (raw.isEmpty()) return@runCatching null
        val arr = JSONArray(raw)
        val url = arr.optString(0)
        if (url.isEmpty()) null
        else EntranceWear(url, arr.optString(1), arr.optInt(2), arr.optString(3), arr.optInt(4) == 1)
    }.getOrNull()

    private fun load(p: SharedPreferences, key: String): Map<Long, Frame> = runCatching {
        val arr = JSONArray(p.getString(key, "") ?: "")
        val out = HashMap<Long, Frame>(arr.length() / 3)
        var i = 0
        while (i + 2 < arr.length()) {
            val id = arr.optString(i).toLongOrNull() ?: 0L
            if (id != 0L) out[id] = Frame(arr.optString(i + 1), arr.optString(i + 2))
            i += 3
        }
        out as Map<Long, Frame>
    }.getOrDefault(emptyMap())
}

/** Frames are drawn a third larger than the avatar so the ring wraps it. */
private const val FRAME_SCALE = 1.34f

/**
 * The ring itself, centered on (and overflowing) an avatar of [size]. Static
 * images draw at once; SVGA loops on the gift player (draw-phase only, no
 * recomposition per frame); Lottie loops on its own runtime. All three come
 * through the same caches the gift pipeline warms, so a frame seen once is
 * free everywhere after.
 */
@Composable
fun AvatarFrame(url: String, mime: String, size: Dp) {
    if (url.isEmpty()) return
    AssetAnimation(url, mime, Modifier.requiredSize(size * FRAME_SCALE))
}

/**
 * A badge worn next to the name — same animation stack as the frame ring,
 * boxed to a small square so a lavish SVGA cannot shove the name aside.
 */
@Composable
fun NameBadge(url: String, mime: String, size: Dp) {
    if (url.isEmpty()) return
    AssetAnimation(url, mime, Modifier.requiredSize(size))
}

/**
 * The gifting-level picture next to a name: the rung's still or animated
 * asset in a small box. Draws nothing for `null` — a person below the first
 * rung, or a ladder the dashboard has not set up — so no surface has to ask.
 * Level pictures are wider than tall on most ladders; the box keeps the
 * height and lets the width follow (capped at two heights).
 */
@Composable
fun LevelMark(level: LevelData?, height: Dp) {
    if (level == null || level.assetUrl.isEmpty()) return
    AssetAnimation(
        level.assetUrl,
        level.assetMime,
        Modifier
            .requiredHeight(height)
            .widthIn(min = height, max = height * 2),
        maxEdge = 160,
    )
}

/**
 * One store asset playing forever inside [modifier]'s bounds: SVGA on the
 * gift player (draw-phase only, no recomposition per frame), Lottie on its
 * own runtime, animated WebP / GIF / APNG on the platform decoder, and a
 * plain still draws once. Frames, badges, and entrance effects all come
 * through here, so every surface shares the same caches and quirks.
 */
@Composable
fun AssetAnimation(url: String, mime: String, modifier: Modifier, maxEdge: Int = 480) {
    if (url.isEmpty()) return
    val resolved = if (url.startsWith("http")) url else MediaConfig.url(url)
    if (resolved.isEmpty()) return
    val isSvga = mime.contains("svga") || url.endsWith(".svga", ignoreCase = true)
    val isLottie = !isSvga &&
        (mime == "application/json" || mime.contains("lottie") || url.endsWith(".json", ignoreCase = true))
    when {
        isSvga -> {
            val state = remember { SvgaPlayerState() }
            LaunchedEffect(resolved) {
                val movie = SvgaLoader.load(resolved) ?: return@LaunchedEffect
                state.play(movie, loops = 0) // until this surface leaves the screen
            }
            SvgaPlayer(state, modifier)
        }
        isLottie -> {
            var comp by remember(resolved) { mutableStateOf(LottieLoader.cached(resolved)) }
            if (comp == null) {
                LaunchedEffect(resolved) { comp = LottieLoader.load(resolved) }
            }
            comp?.let { c ->
                val progress by animateLottieCompositionAsState(c, iterations = LottieConstants.IterateForever)
                LottieAnimation(c, { progress }, modifier = modifier)
            }
        }
        else -> AnimatedRemoteImage(url = resolved, modifier = modifier, maxEdge = maxEdge, fallback = Color.Transparent)
    }
}
