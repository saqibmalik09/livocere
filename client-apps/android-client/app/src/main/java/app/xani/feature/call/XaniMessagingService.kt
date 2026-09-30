package app.xani.feature.call

import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

/**
 * FCM entry point. Call invites are data-only (see identity `SendCallInvite`)
 * so the tray is ours via [IncomingCallNotifier]. Account notices may arrive as
 * notification+data; when the process is already up, [onMessageReceived] still
 * runs and we mirror a tray entry so restrict / campaign pushes are visible
 * without waiting for the inbox poll.
 *
 * Without `google-services.json` this class is never instantiated.
 */
class XaniMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        PushRegistrar.sync(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val data = message.data
        when (data["type"]) {
            "call_invite" -> {
                val callId = data["call_id"]?.toLongOrNull() ?: return
                val name = data["name"].orEmpty()
                val video = data["kind"] == "video"
                CallController.ringFromPush(callId, name, video)
            }
            "notice", "admin" -> {
                val title = data["title"]
                    ?: message.notification?.title
                    ?: return
                val body = data["body"]
                    ?: message.notification?.body
                    ?: return
                NoticeNotifier.show(this, title, body)
            }
            else -> {
                // Notification-only payloads (no type) — still surface title/body.
                val title = message.notification?.title ?: return
                val body = message.notification?.body ?: return
                NoticeNotifier.show(this, title, body)
            }
        }
    }
}
