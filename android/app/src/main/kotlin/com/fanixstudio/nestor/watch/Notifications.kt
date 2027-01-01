package com.fanixstudio.nestor.watch

import android.annotation.SuppressLint
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import com.fanixstudio.nestor.MainActivity
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.inChosenLanguage
import com.fanixstudio.nestor.ui.detail
import com.fanixstudio.nestor.ui.title

class Notifications(private val context: Context) {
    private val manager = NotificationManagerCompat.from(context)

    fun allowed() = manager.areNotificationsEnabled()

    fun createChannels() {
        val texts = context.inChosenLanguage()
        val problems = NotificationChannel(PROBLEMS, texts.getString(R.string.channel_problems), NotificationManager.IMPORTANCE_HIGH)
        problems.description = texts.getString(R.string.channel_problems_text)
        val updates = NotificationChannel(UPDATES, texts.getString(R.string.channel_updates), NotificationManager.IMPORTANCE_LOW)
        updates.description = texts.getString(R.string.channel_updates_text)
        manager.createNotificationChannels(listOf(problems, updates))
    }

    /** One notification per app or per subject: what comes next about it replaces what was said. */
    @SuppressLint("MissingPermission")
    fun tell(events: List<Event>) {
        if (!allowed() || events.isEmpty()) return
        val texts = context.inChosenLanguage()
        for (event in events.sortedBy { it.at }) {
            val channel = if (event.kind == EventKind.UPDATES) UPDATES else PROBLEMS
            val notification =
                NotificationCompat.Builder(context, channel)
                    .setSmallIcon(R.drawable.ic_notification)
                    .setColor(context.getColor(R.color.turquoise))
                    .setContentTitle(event.title(texts.resources))
                    .setContentText(event.detail(texts))
                    .setStyle(NotificationCompat.BigTextStyle())
                    .setWhen(event.at)
                    .setShowWhen(true)
                    // Good news does not ring.
                    .setSilent(event.kind == EventKind.BACK)
                    .setAutoCancel(true)
                    .setContentIntent(openAlerts())
                    .setGroup(GROUP)
                    .setGroupAlertBehavior(NotificationCompat.GROUP_ALERT_CHILDREN)
                    .build()
            manager.notify(event.appId.ifEmpty { event.kind.name + event.app }, 1, notification)
        }
        // Without one of ours, Android groups them itself and a tap opens the home instead of the alerts.
        val group =
            NotificationCompat.Builder(context, PROBLEMS)
                .setSmallIcon(R.drawable.ic_notification)
                .setColor(context.getColor(R.color.turquoise))
                .setAutoCancel(true)
                .setContentIntent(openAlerts())
                .setGroup(GROUP)
                .setGroupSummary(true)
                .setGroupAlertBehavior(NotificationCompat.GROUP_ALERT_CHILDREN)
                .build()
        manager.notify(GROUP, 0, group)
    }

    fun clear() = manager.cancelAll()

    private fun openAlerts() = PendingIntent.getActivity(
        context,
        0,
        MainActivity.open(context, Tab.ALERTS),
        PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
    )

    private companion object {
        const val PROBLEMS = "problems"
        const val UPDATES = "updates"
        const val GROUP = "alerts"
    }
}
