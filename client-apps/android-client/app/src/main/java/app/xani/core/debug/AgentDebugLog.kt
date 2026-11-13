package app.xani.core.debug

import android.util.Log
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/** Debug-session ingest; always mirrors to logcat tag AgentDbg. */
object AgentDebugLog {
    private const val TAG = "AgentDbg"
    private const val SESSION = "f45a4d"
    private const val INGEST = "http://127.0.0.1:7840/ingest/d056e666-b12a-49a4-97bc-32283e08dc06"

    fun log(hypothesisId: String, location: String, message: String, data: Map<String, Any?> = emptyMap()) {
        Log.i(TAG, "$hypothesisId $location $message $data")
        val payload = JSONObject().apply {
            put("sessionId", SESSION)
            put("hypothesisId", hypothesisId)
            put("location", location)
            put("message", message)
            put("timestamp", System.currentTimeMillis())
            put("data", JSONObject(data.mapValues { it.value?.toString() ?: "null" }))
        }
        Thread {
            runCatching {
                (URL(INGEST).openConnection() as HttpURLConnection).apply {
                    requestMethod = "POST"
                    setRequestProperty("Content-Type", "application/json")
                    setRequestProperty("X-Debug-Session-Id", SESSION)
                    doOutput = true
                    connectTimeout = 1200
                    readTimeout = 1200
                    outputStream.use { it.write(payload.toString().toByteArray()) }
                    inputStream.use { it.readBytes() }
                    disconnect()
                }
            }
        }.start()
    }
}
