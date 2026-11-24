package app.xani.feature.call

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import app.xani.MainActivity
import app.xani.R
import app.xani.core.isolate.runFeature
import app.xani.i18n.Copy
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import java.util.Locale

/**
 * Keeps a host's (or on-stage co-host's) capture alive while they leave the
 * app. Android 14+ kills background camera/mic without a typed foreground
 * service; this is it. It carries no live logic: it mirrors [LiveSession.state]
 * into one ongoing notification and stops itself when the person is no longer
 * on stage.
 *
 * Verified time is the server's, so the notification refreshes on each ack
 * (every heartbeat), never on a one-second timer — a background clock would
 * only drain the battery to show the same number.
 *
 * Sticky host session: room id + client_id are persisted so a process the OS
 * kills (or a task swipe) does **not** end the live. The next launch resumes
 * as host with the same client_id; only an explicit End / X clears the sticky
 * row and calls liveEnd.
 */
class LiveHostService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var observe: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val ui = LiveSession.state.value
        if (ui == null || ui.over || !ui.onStage) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (!startForegroundCompat(build(ui))) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (observe == null) {
            observe = scope.launch {
                // The notice only says the app is on air; it never carries the
                // time figure, so it is rebuilt solely when the role changes
                // (host ↔ guest), not on every heartbeat.
                var shown = ui.role
                LiveSession.state.collectLatest { s ->
                    if (s == null || s.over || !s.onStage) {
                        stopForeground(STOP_FOREGROUND_REMOVE)
                        stopSelf()
                    } else if (s.role != shown) {
                        shown = s.role
                        notify(build(s))
                    }
                }
            }
        }
        return START_NOT_STICKY
    }

    /**
     * The user swiped the app away while on air. Keep-open hosts park via
     * leave(); other hosts keep sticky prefs so the next launch resumes.
     * Co-hosts stand. Ending is only End Live.
     */
    override fun onTaskRemoved(rootIntent: Intent?) {
        runFeature(Unit) {
            val ui = LiveSession.state.value
            when {
                ui == null || ui.over -> Unit
                ui.role == LiveRole.Host && ui.keepOpen && ui.keepOpenAllowed -> LiveSession.parkLeave()
                ui.role == LiveRole.Host -> Unit // sticky host: do not endLive
                ui.onStage -> LiveSession.leave()
            }
        }
        super.onTaskRemoved(rootIntent)
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    private fun startForegroundCompat(n: Notification): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val both = ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE or ServiceInfo.FOREGROUND_SERVICE_TYPE_CAMERA
            val typed = runFeature(false) {
                startForeground(NOTIFICATION_ID, n, both)
                true
            }
            if (typed) return true
            // Camera type is refused when the app is not visible; the mic type alone keeps audio alive.
            val mic = runFeature(false) {
                startForeground(NOTIFICATION_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE)
                true
            }
            if (mic) return true
        }
        return runFeature(false) {
            startForeground(NOTIFICATION_ID, n)
            true
        }
    }

    private fun notify(n: Notification) = runFeature(Unit) {
        getSystemService(NotificationManager::class.java)?.notify(NOTIFICATION_ID, n)
    }

    private fun build(ui: LiveUi): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val copy = Copy(Locale.getDefault().language)
        // Title only — the system requires a visible notice for a camera /
        // microphone foreground service; the verified time stays on the HUD
        // and in My Live, never in a notification.
        val title = copy.t(if (ui.role == LiveRole.Host) Copy.LiveNotifHosting else Copy.LiveNotifOnStage)
        return Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_brand)
            .setColor(BRAND_COLOR)
            .setContentTitle(title)
            .setContentIntent(open)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setShowWhen(false)
            .setCategory(Notification.CATEGORY_SERVICE)
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .build()
    }

    /**
     * Sticky host row left from a kill / swipe; empty [roomId] when none.
     * Nested on the service (not the companion) so [LiveSession] can resolve
     * `LiveHostService.StickyHost`.
     */
    data class StickyHost(
        val roomId: Long = 0L,
        val clientId: String = "",
        val kind: String = "video",
        val title: String = "",
        val video: Boolean = true,
        val seats: Int = 0,
        val audience: String = "public",
        val coverUrl: String = "",
        val tint: String = "",
        val requests: Boolean = true,
        val password: String = "",
    ) {
        val present: Boolean get() = roomId != 0L && clientId.isNotEmpty()
    }

    companion object {
        /** Minimum-importance channel: no sound, no peek, collapsed in the shade. */
        private const val CHANNEL = "live_quiet"
        private const val LEGACY_CHANNEL = "live"
        private const val NOTIFICATION_ID = 4202
        private const val PREFS = "xani.live"
        private const val KEY_HOSTING = "hosting_room"
        private const val KEY_KEEP_OPEN = "hosting_keep_open"
        private const val KEY_CLIENT = "hosting_client"
        private const val KEY_KIND = "hosting_kind"
        private const val KEY_TITLE = "hosting_title"
        private const val KEY_VIDEO = "hosting_video"
        private const val KEY_SEATS = "hosting_seats"
        private const val KEY_AUDIENCE = "hosting_audience"
        private const val KEY_COVER = "hosting_cover"
        private const val KEY_TINT = "hosting_tint"
        private const val KEY_REQUESTS = "hosting_requests"
        private const val KEY_PASSWORD = "hosting_password"

        /**
         * Start (or keep) the service for the person now on stage. [sticky]
         * is persisted for the host only: room + client_id so a kill resumes
         * the same go-live instead of ending it.
         */
        fun ensureRunning(context: Context, roomId: Long, sticky: StickyHost? = null) = runFeature(Unit) {
            val app = context.applicationContext
            if (sticky != null && sticky.roomId != 0L && sticky.clientId.isNotEmpty()) {
                saveSticky(app, sticky)
            } else if (roomId != 0L) {
                // Legacy path: keep the room id; client_id may already be on disk.
                app.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putLong(KEY_HOSTING, roomId).apply()
            }
            ensureChannel(app)
            val intent = Intent(app, LiveHostService::class.java)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) app.startForegroundService(intent) else app.startService(intent)
        }

        /** The room ended on purpose (or the server ended it): forget it. */
        fun clearHostingRoom(context: Context) = runFeature(Unit) {
            val p = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            p.edit()
                .remove(KEY_HOSTING)
                .remove(KEY_KEEP_OPEN)
                .remove(KEY_CLIENT)
                .remove(KEY_KIND)
                .remove(KEY_TITLE)
                .remove(KEY_VIDEO)
                .remove(KEY_SEATS)
                .remove(KEY_AUDIENCE)
                .remove(KEY_COVER)
                .remove(KEY_TINT)
                .remove(KEY_REQUESTS)
                .remove(KEY_PASSWORD)
                .apply()
        }

        fun setKeepOpenFlag(context: Context, on: Boolean) = runFeature(Unit) {
            context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
                .edit().putBoolean(KEY_KEEP_OPEN, on).apply()
        }

        /** Host walked out with leave-room-open: keep sticky client_id for resume. */
        fun markKeepOpen(context: Context, roomId: Long) = runFeature(Unit) {
            context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
                .edit().putLong(KEY_HOSTING, roomId).putBoolean(KEY_KEEP_OPEN, true).apply()
        }

        /** Peek without clearing — My / Recent and attach use this. */
        fun peekSticky(context: Context): StickyHost = runFeature(StickyHost()) {
            val p = context.applicationContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
            StickyHost(
                roomId = p.getLong(KEY_HOSTING, 0L),
                clientId = p.getString(KEY_CLIENT, "").orEmpty(),
                kind = p.getString(KEY_KIND, "video").orEmpty().ifBlank { "video" },
                title = p.getString(KEY_TITLE, "").orEmpty(),
                video = p.getBoolean(KEY_VIDEO, true),
                seats = p.getInt(KEY_SEATS, 0),
                audience = p.getString(KEY_AUDIENCE, "public").orEmpty().ifBlank { "public" },
                coverUrl = p.getString(KEY_COVER, "").orEmpty(),
                tint = p.getString(KEY_TINT, "").orEmpty(),
                requests = p.getBoolean(KEY_REQUESTS, true),
                password = p.getString(KEY_PASSWORD, "").orEmpty(),
            )
        }

        /** @deprecated Use [peekSticky]; kept so older call sites compile during edit. */
        fun takeHostingRoom(context: Context): Long = peekSticky(context).roomId

        private fun saveSticky(app: Context, sticky: StickyHost) {
            app.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit()
                .putLong(KEY_HOSTING, sticky.roomId)
                .putString(KEY_CLIENT, sticky.clientId)
                .putString(KEY_KIND, sticky.kind)
                .putString(KEY_TITLE, sticky.title)
                .putBoolean(KEY_VIDEO, sticky.video)
                .putInt(KEY_SEATS, sticky.seats)
                .putString(KEY_AUDIENCE, sticky.audience)
                .putString(KEY_COVER, sticky.coverUrl)
                .putString(KEY_TINT, sticky.tint)
                .putBoolean(KEY_REQUESTS, sticky.requests)
                .putString(KEY_PASSWORD, sticky.password)
                .apply()
        }

        private fun ensureChannel(context: Context) {
            val nm = context.getSystemService(NotificationManager::class.java) ?: return
            // The earlier channel showed the running time; a channel's
            // importance cannot be lowered in place, so it is retired.
            if (nm.getNotificationChannel(LEGACY_CHANNEL) != null) nm.deleteNotificationChannel(LEGACY_CHANNEL)
            if (nm.getNotificationChannel(CHANNEL) != null) return
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL, Copy(Locale.getDefault().language).t(Copy.LiveChannel), NotificationManager.IMPORTANCE_MIN).apply {
                    setShowBadge(false)
                    setSound(null, null)
                    enableVibration(false)
                    enableLights(false)
                },
            )
        }
    }
}
