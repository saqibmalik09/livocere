package app.xani.core.net

import androidx.compose.runtime.Immutable
import org.json.JSONObject

/**
 * Face verification: server-issued liveness challenge, one multipart capture
 * upload, and the status/poll reads. The server owns every decision — this
 * class only moves bytes and parses the envelope.
 */
class FaceApi internal constructor(private val api: ApiClient) {

    /** Asks the server for a single-use liveness challenge. */
    suspend fun challenge(): ApiResponse<FaceChallengeData> =
        api.post("/v1/face/challenge", jsonOf(), authenticated = true, map = FaceChallengeData::from)

    /**
     * Uploads the capture: the final frame plus the challenge keyframes, as
     * one multipart body (no second round trips on a weak network). [idem]
     * makes a retried upload land on the same attempt.
     */
    suspend fun verify(
        challengeId: String,
        idem: String,
        finalJpeg: ByteArray,
        keyframes: List<ByteArray>,
    ): ApiResponse<FaceVerifyData> {
        val boundary = "xani-face-" + System.nanoTime()
        val body = buildMultipart(
            boundary,
            fields = listOf("challenge_id" to challengeId, "idem" to idem),
            files = buildList {
                add(Triple("final", "final.jpg", finalJpeg))
                keyframes.take(3).forEachIndexed { i, b -> add(Triple("frame$i", "frame$i.jpg", b)) }
            },
        )
        return api.putBytes(
            "/v1/face/verify",
            body,
            contentType = "multipart/form-data; boundary=$boundary",
            method = "POST",
            map = FaceVerifyData::from,
        )
    }

    /** Polls one attempt while the server works through a burst. */
    suspend fun attempt(id: String): ApiResponse<FaceVerifyData> =
        api.get("/v1/face/attempts/$id", authenticated = true, map = FaceVerifyData::from)

    /** Where the caller stands: none | pending | verified | review | duplicate | rejected. */
    suspend fun status(): ApiResponse<FaceStatusData> =
        api.get("/v1/face/status", authenticated = true, map = FaceStatusData::from)

    private fun buildMultipart(
        boundary: String,
        fields: List<Pair<String, String>>,
        files: List<Triple<String, String, ByteArray>>,
    ): ByteArray {
        val out = java.io.ByteArrayOutputStream()
        val crlf = "\r\n".toByteArray()
        fun writeLine(s: String) {
            out.write(s.toByteArray()); out.write(crlf)
        }
        for ((name, value) in fields) {
            writeLine("--$boundary")
            writeLine("Content-Disposition: form-data; name=\"$name\"")
            writeLine("")
            writeLine(value)
        }
        for ((name, filename, bytes) in files) {
            writeLine("--$boundary")
            writeLine("Content-Disposition: form-data; name=\"$name\"; filename=\"$filename\"")
            writeLine("Content-Type: image/jpeg")
            writeLine("")
            out.write(bytes)
            out.write(crlf)
        }
        writeLine("--$boundary--")
        return out.toByteArray()
    }
}

@Immutable
data class FaceChallengeData(val id: String, val sequence: List<String>) {
    companion object {
        fun from(json: JSONObject) = FaceChallengeData(
            id = json.str("challenge_id"),
            sequence = json.strings("sequence"),
        )
    }
}

@Immutable
data class FaceVerifyData(
    val attemptId: String,
    val done: Boolean,
    /** ok | pending | review | duplicate | mismatch | spoof | challenge_failed |
     *  no_face | multi_face | low_quality | error | "" (processing) */
    val outcome: String,
    /** The account's face status after this attempt. */
    val status: String,
) {
    companion object {
        fun from(json: JSONObject) = FaceVerifyData(
            attemptId = json.str("attempt_id"),
            done = json.bool("done"),
            outcome = json.str("outcome"),
            status = json.str("status"),
        )
    }
}

@Immutable
data class FaceStatusData(
    val enabled: Boolean,
    val status: String,
    val faceVerified: Boolean,
    // Filled only when status == "duplicate" (accountsLimit > 0 marks them
    // present): the per-face account cap, how many accounts already use this
    // face, and how many slots remain. Remaining > 0 means a re-check can
    // succeed (e.g. an admin raised the cap since the verdict).
    val accountsLimit: Int = 0,
    val accountsUsed: Int = 0,
    val accountsRemaining: Int = 0,
) {
    companion object {
        fun from(json: JSONObject) = FaceStatusData(
            enabled = json.bool("enabled"),
            status = json.str("status"),
            faceVerified = json.bool("face_verified"),
            accountsLimit = json.int("accounts_limit"),
            accountsUsed = json.int("accounts_used"),
            accountsRemaining = json.int("accounts_remaining"),
        )
    }
}
