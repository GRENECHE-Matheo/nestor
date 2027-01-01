package com.fanixstudio.nestor.watch

import android.content.Context
import androidx.glance.appwidget.GlanceAppWidgetManager
import androidx.glance.appwidget.updateAll
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.fanixstudio.nestor.NestorApp
import com.fanixstudio.nestor.widget.ComputerWidget
import java.util.concurrent.TimeUnit
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.delay

private const val WATCH = "watch"
private const val FOLLOW = "follow"

/** Android decides of the exact moment and may space the checks out when the phone is not used. */
private const val MINUTES_BETWEEN_CHECKS = 15L

/** Checks the server from time to time, as long as the person wants the alerts or has the widget. */
suspend fun planWatch(app: NestorApp) {
    val useful = app.preferences.choices.value.alerts || GlanceAppWidgetManager(app).getGlanceIds(ComputerWidget::class.java).isNotEmpty()
    val work = WorkManager.getInstance(app)
    if (app.nestor.state.value.link == null || !useful) {
        work.cancelUniqueWork(WATCH)
        return
    }
    val request =
        PeriodicWorkRequestBuilder<WatchWorker>(MINUTES_BETWEEN_CHECKS, TimeUnit.MINUTES)
            .setInitialDelay(MINUTES_BETWEEN_CHECKS, TimeUnit.MINUTES)
            .setConstraints(Constraints(requiredNetworkType = NetworkType.CONNECTED))
            .build()
    work.enqueueUniquePeriodicWork(WATCH, ExistingPeriodicWorkPolicy.KEEP, request)
}

class WatchWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result {
        val app = applicationContext as NestorApp
        check(app)
        if (app.nestor.state.value.journal.doubts.isNotEmpty()) {
            delay(Journal.SURE.milliseconds + 2.seconds)
            check(app)
        }
        ComputerWidget().updateAll(app)
        return Result.success()
    }

    /** What is new is told at once: Android may stop this work at any moment, and news is only given once. */
    private suspend fun check(app: NestorApp) {
        val news = app.nestor.refresh()
        if (app.preferences.choices.value.alerts) app.notifications.tell(news)
    }
}

/** Follows a PC that was just asked something, until it is done. */
fun followComputers(context: Context) {
    WorkManager.getInstance(
        context
    ).enqueueUniqueWork(FOLLOW, ExistingWorkPolicy.REPLACE, OneTimeWorkRequestBuilder<FollowWorker>().build())
}

class FollowWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    override suspend fun doWork(): Result {
        val nestor = (applicationContext as NestorApp).nestor
        repeat(TRIES) {
            if (nestor.state.value.waiting.values.none { it.moving }) return Result.success()
            delay(5.seconds)
            nestor.refreshComputers()
            ComputerWidget().updateAll(applicationContext)
        }
        return Result.success()
    }

    private companion object {
        const val TRIES = 50
    }
}
