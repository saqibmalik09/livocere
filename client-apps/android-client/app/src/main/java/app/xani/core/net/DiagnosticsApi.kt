package app.xani.core.net

/**
 * Where the app reports its own last death.
 *
 * [app.xani.core.isolate.CrashLog] has always written the reason for a crash
 * to a file on the device, but it only ever reached logcat — unreadable on a
 * user's phone, which is exactly the phone whose crash we need. This posts it
 * on the next launch instead.
 *
 * Deliberately unauthenticated: the crash most worth having is the one during
 * startup, before a session exists. The server computes the grouping key
 * itself and folds every report of one bug into a single row, so this costs a
 * row per distinct crash rather than per device.
 *
 * Nothing identifying travels: CrashLog records exception types, their
 * messages and app.xani stack frames only.
 */
class DiagnosticsApi internal constructor(private val api: ApiClient) {

    /**
     * Files one crash. The app version rides along in X-App-Version like
     * every other request, so it is not repeated in the body.
     */
    suspend fun crash(
        exception: String,
        message: String,
        frame: String,
        trace: String,
        android: String,
        device: String,
    ): ApiResponse<Unit> = api.post(
        "/v1/app/crash",
        jsonOf(
            "exception" to exception,
            "message" to message,
            "frame" to frame,
            "trace" to trace,
            "android" to android,
            "device" to device,
        ),
    )
}
