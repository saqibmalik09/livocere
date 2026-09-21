package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/** A resumable upload session as the server sees it. */
@Immutable
data class UploadSession(
    val id: Long,
    val chunkSize: Int,
    val parts: Int,
    val received: Set<Int>,
    val state: String,
    val postId: Long = 0,
) {
    companion object {
        fun from(json: JSONObject): UploadSession {
            val arr = json.optJSONArray("received")
            val received = HashSet<Int>(arr?.length() ?: 0)
            if (arr != null) for (i in 0 until arr.length()) received.add(arr.optInt(i))
            return UploadSession(
                id = json.id("id"),
                chunkSize = json.int("chunk_size"),
                parts = json.int("parts"),
                received = received,
                state = json.str("state", "open"),
                postId = json.id("post_id"),
            )
        }
    }
}

/** One produced file. [key] is relative; prefix with `MediaConfig.baseUrl`. */
@Immutable
data class Rendition(
    val key: String,
    val mime: String,
    val width: Int = 0,
    val height: Int = 0,
    val bytes: Long = 0,
    val kbps: Int = 0,
) {
    companion object {
        fun from(json: JSONObject) = Rendition(
            key = json.str("key"),
            mime = json.str("mime"),
            width = json.int("w"),
            height = json.int("h"),
            bytes = json.long("bytes"),
            kbps = json.int("kbps"),
        )
    }
}

/** A post: what the author sees while it processes and what the feed plays. */
@Immutable
data class PostData(
    val id: Long,
    val kind: String,
    val state: String, // processing | live | failed | hidden | removed
    val caption: String,
    val visibility: String,
    val createdAt: String,
    val mediaState: String = "",
    val width: Int = 0,
    val height: Int = 0,
    val durationMs: Int = 0,
    val renditions: Map<String, Rendition> = emptyMap(),
    val error: String = "",
) {
    val isLive: Boolean get() = state == "live"
    val isFailed: Boolean get() = state == "failed"

    /** Best still for a grid cell. */
    val thumbKey: String? get() = renditions["thumb"]?.key ?: renditions["poster"]?.key ?: renditions["md"]?.key

    companion object {
        fun from(json: JSONObject): PostData {
            val media = json.obj("media")
            val rends = LinkedHashMap<String, Rendition>()
            media?.obj("renditions")?.let { r ->
                val keys = r.keys()
                while (keys.hasNext()) {
                    val name = keys.next()
                    r.optJSONObject(name)?.let { rends[name] = Rendition.from(it) }
                }
            }
            return PostData(
                id = json.id("id"),
                kind = json.str("kind"),
                state = json.str("state", "processing"),
                caption = json.str("caption"),
                visibility = json.str("visibility", "public"),
                createdAt = json.str("created_at"),
                mediaState = media?.str("state").orEmpty(),
                width = media?.int("w") ?: 0,
                height = media?.int("h") ?: 0,
                durationMs = media?.int("duration_ms") ?: 0,
                renditions = rends,
                error = media?.str("error").orEmpty(),
            )
        }
    }
}

/** Everything the client declares before the first byte. */
data class UploadDeclaration(
    val idem: String,
    val kind: String, // video | image
    val mime: String,
    val size: Long,
    val width: Int,
    val height: Int,
    val durationMs: Int,
    val capturedAt: String?, // RFC3339 or null
)

/** The post form. */
data class PostForm(
    val caption: String,
    val visibility: String = "public",
    val allowComments: Boolean = true,
    val allowDuet: Boolean = true,
)

/**
 * Typed media endpoints. The upload protocol is: [open] → [putPart] for every
 * part (parallel, any order, retried individually) → [complete]. [status] is the
 * resume read after a relaunch.
 */
class MediaApi internal constructor(private val api: ApiClient) {

    suspend fun open(d: UploadDeclaration): ApiResponse<UploadSession> = api.post(
        "/v1/media/uploads",
        jsonOf(
            "idem" to d.idem,
            "kind" to d.kind,
            "mime" to d.mime,
            "size" to d.size,
            "width" to d.width,
            "height" to d.height,
            "duration_ms" to d.durationMs,
            "captured_at" to d.capturedAt,
        ),
        authenticated = true,
    ) { UploadSession.from(it.obj("upload") ?: JSONObject()) }

    suspend fun status(id: Long): ApiResponse<UploadSession> =
        api.get("/v1/media/uploads/$id", authenticated = true) {
            UploadSession.from(it.obj("upload") ?: JSONObject())
        }

    suspend fun putPart(id: Long, n: Int, bytes: ByteArray, sha256Hex: String): ApiResponse<UploadSession> =
        api.putBytes("/v1/media/uploads/$id/parts/$n", bytes, sha256Hex) {
            UploadSession.from(it.obj("upload") ?: JSONObject())
        }

    suspend fun complete(id: Long, form: PostForm): ApiResponse<PostData> = api.post(
        "/v1/media/uploads/$id/complete",
        jsonOf(
            "caption" to form.caption,
            "visibility" to form.visibility,
            "allow_comments" to form.allowComments,
            "allow_duet" to form.allowDuet,
        ),
        authenticated = true,
    ) { PostData.from(it.obj("post") ?: JSONObject()) }

    suspend fun abort(id: Long): ApiResponse<Unit> =
        api.post("/v1/media/uploads/$id/abort", JSONObject(), authenticated = true)

    suspend fun post(id: Long): ApiResponse<PostData> =
        api.get("/v1/posts/$id", authenticated = true) { PostData.from(it.obj("post") ?: JSONObject()) }

    suspend fun mine(before: Long = 0, limit: Int = 24): ApiResponse<List<PostData>> = api.get(
        "/v1/posts/mine",
        buildMap {
            put("limit", limit.toString())
            if (before > 0) put("before", before.toString())
        },
        authenticated = true,
    ) { data -> data.objects("items").map(PostData::from) }
}
