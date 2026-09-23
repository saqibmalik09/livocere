package app.xani.feature.call

import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

/**
 * Data-only FCM for incoming calls. The server never puts a notification
 * payload on Android call invites (see identity `SendCallInvite`), so the
 * system tray is ours: [IncomingCallNotifier] with Answer / Decline, then
 * [CallController.ringFromPush] hydrates the call once the process is up.
 *
 * Without `google-services.json` this class is never instantiated; the
 * background ring still works over the SSE stream while the app is alive.
 */
class XaniMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        PushRegistrar.sync(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val data = message.data
        if (data["type"] != "call_invite") return
        val callId = data["call_id"]?.toLongOrNull() ?: return
        val name = data["name"].orEmpty()
        val video = data["kind"] == "video"
        CallController.ringFromPush(callId, name, video)
    }
}
