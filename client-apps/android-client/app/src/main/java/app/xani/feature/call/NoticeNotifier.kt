package app.xani.feature.call

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import app.xani.MainActivity
import app.xani.core.isolate.runFeature

/**
 * Tray notification for account notices (e.g. video restricted). Used when the
 * process is alive and FCM delivers a data/notice message to
 * [XaniMessagingService]; the system tray also shows FCM `notification`
 * payloads when the app is backgrounded and the user has allowed notices.
 *
 * Creating the channel and posting do not require a prior permission prompt on
 * API &lt; 33; on 33+ the OS simply suppresses the tray entry until the user
 * grants [android.permission.POST_NOTIFICATIONS] — the FCM token itself is
 * still registered without that grant.
 */
object NoticeNotifier {
    private const val NOTIFICATION_BASE = 5100

    fun show(context: Context, title: String, body: String) = runFeature(Unit) {
        val app = context.applicationContext
        val nm = app.getSystemService(NotificationManager::class.java) ?: return@runFeature
        PushRegistrar.ensureNoticeChannel(app)
        val open = PendingIntent.getActivity(
            app,
            0,
            Intent(app, MainActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val n = Notification.Builder(app, PushRegistrar.NOTICE_CHANNEL)
            .setSmallIcon(android.R.drawable.stat_notify_chat)
            .setContentTitle(title.ifBlank { "Notice" })
            .setContentText(body)
            .setStyle(Notification.BigTextStyle().bigText(body))
            .setAutoCancel(true)
            .setContentIntent(open)
            .setCategory(Notification.CATEGORY_STATUS)
            .build()
        nm.notify(NOTIFICATION_BASE + (title.hashCode() and 0xFF), n)
    }
}
