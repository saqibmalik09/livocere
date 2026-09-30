package app.xani.feature.call

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.graphics.Color
import app.xani.MainActivity
import app.xani.R
import app.xani.core.isolate.runFeature
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/**
 * Tray notification for account notices (e.g. video restricted). Uses the
 * monochrome [R.drawable.ic_stat_brand] status icon and the dashboard favicon
 * (or launcher mark) as the large icon so branding stays dynamic.
 *
 * Creating the channel needs no runtime permission; on API 33+ the OS may
 * suppress the tray until [android.permission.POST_NOTIFICATIONS] is granted.
 */
object NoticeNotifier {
    private const val NOTIFICATION_BASE = 5100
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    fun show(context: Context, title: String, body: String) = runFeature(Unit) {
        val app = context.applicationContext
        val nm = app.getSystemService(NotificationManager::class.java) ?: return@runFeature
        PushRegistrar.ensureNoticeChannel(app)
        val id = NOTIFICATION_BASE + (title.hashCode() and 0xFF)
        val open = PendingIntent.getActivity(
            app,
            0,
            Intent(app, MainActivity::class.java)
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        fun build(large: android.graphics.Bitmap?): Notification {
            val b = Notification.Builder(app, PushRegistrar.NOTICE_CHANNEL)
                .setSmallIcon(R.drawable.ic_stat_brand)
                .setColor(Color.parseColor("#7C3AED"))
                .setContentTitle(title.ifBlank { "Notice" })
                .setContentText(body)
                .setStyle(Notification.BigTextStyle().bigText(body))
                .setAutoCancel(true)
                .setContentIntent(open)
                .setCategory(Notification.CATEGORY_STATUS)
            if (large != null) b.setLargeIcon(large)
            return b.build()
        }
        nm.notify(id, build(null))
        scope.launch {
            val large = BrandNotifyIcon.large(app) ?: return@launch
            nm.notify(id, build(large))
        }
    }
}
