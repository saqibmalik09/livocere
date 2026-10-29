package app.xani.feature.call

import app.xani.core.net.Xani
import app.xani.feature.notify.PushNotifier
import app.xani.feature.notify.PushRouter
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

/**
 * FCM entry point. Call invites are data-only (the ring is ours via
 * [IncomingCallNotifier]). Typed notes (`type = notify`) carry both a
 * notification block — drawn by the OS when the app is closed — and data with
 * the route; while the process is alive FCM hands them here and
 * [PushNotifier] draws the same entry into the same channel.
 *
 * A call push can start this process with no Activity. [Xani.init] must run
 * before [CallController.ringFromPush] so the session, notifier and ringtone
 * exist — otherwise a killed app never rings even though the network is up.
 */
class XaniMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        ensureReady()
        PushRegistrar.sync(token)
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val data = message.data
        when (data["type"]) {
            "call_invite" -> {
                val callId = data["call_id"]?.toLongOrNull() ?: return
                val name = data["name"].orEmpty()
                val video = data["kind"] == "video"
                ensureReady()
                CallController.ringFromPush(callId, name, video)
            }
            "notify" -> {
                ensureReady()
                // An account or device ban: the live socket only reaches a
                // session connected at the moment of the ban, so this is the
                // only delivery for a backgrounded or killed app. "uid" names
                // which saved account to drop — never the merely-active one.
                if (data[PushRouter.EXTRA_DEST] == "session_end") {
                    data[PushRouter.EXTRA_UID]?.toLongOrNull()?.let(Xani.session::expireAccount)
                }
                PushNotifier.show(this, data)
            }
            else -> {
                val title = data["title"] ?: message.notification?.title ?: return
                val body = data["body"] ?: message.notification?.body.orEmpty()
                ensureReady()
                PushNotifier.showNotice(this, title, body)
            }
        }
    }

    private fun ensureReady() {
        // Idempotent. Bootstraps Firebase options, session restore and the
        // call controller when FCM woke a process that never opened MainActivity.
        runCatching { Xani.init(applicationContext) }
        IncomingCallNotifier.warm(applicationContext)
    }
}
