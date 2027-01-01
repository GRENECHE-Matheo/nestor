package com.fanixstudio.nestor.ui

import android.content.Context
import android.content.res.Resources
import android.text.format.DateUtils
import android.text.format.Formatter
import androidx.annotation.DrawableRes
import androidx.annotation.StringRes
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.apps.AppState
import com.fanixstudio.nestor.computers.ComputerStatus
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.watch.Event
import com.fanixstudio.nestor.watch.EventKind

// What happened, said in plain words: the same sentences on the screens and in the notifications.

fun NestorError.sentence(resources: Resources): String =
    when (this) {
        is NestorError.WrongCode -> resources.getString(R.string.error_wrong_code)
        is NestorError.TooManyTries -> resources.getString(R.string.error_too_many)
        is NestorError.Unreachable -> resources.getString(R.string.error_unreachable)
        is NestorError.NotNestor -> resources.getString(R.string.error_not_nestor)
        is NestorError.NotProtected -> resources.getString(R.string.error_not_protected)
        is NestorError.NoAppOnComputer -> resources.getString(R.string.error_no_app)
        is NestorError.Unlinked -> resources.getString(R.string.removed_text)
        is NestorError.Refused -> resources.getString(R.string.error_refused, reason)
    }

/** « Jellyfin, Nextcloud and Navidrome ». */
fun Resources.listed(names: List<String>): String =
    if (names.size < 2) names.joinToString() else getString(R.string.list_and, names.dropLast(1).joinToString(), names.last())

private fun Resources.lasted(time: Long): String {
    val minutes = (time / DateUtils.MINUTE_IN_MILLIS).toInt().coerceAtLeast(1)
    val hours = minutes / 60
    return when {
        hours >= 24 -> getQuantityString(R.plurals.away_days, hours / 24, hours / 24)
        hours > 0 -> getQuantityString(R.plurals.away_hours, hours, hours)
        else -> getQuantityString(R.plurals.away_minutes, minutes, minutes)
    }
}

fun Event.title(resources: Resources): String =
    when (kind) {
        EventKind.STOPPED -> resources.getString(R.string.app_stopped, app)
        EventKind.UNHEALTHY -> resources.getString(R.string.app_unhealthy, app)
        EventKind.BACK -> resources.getString(R.string.event_back, app)
        EventKind.DISK_FULL -> resources.getString(R.string.event_disk)
        EventKind.SERVER_MEMORY -> resources.getString(R.string.event_memory)
        EventKind.SERVER_CPU -> resources.getString(R.string.event_cpu)
        EventKind.APP_MEMORY -> resources.getString(R.string.event_app_memory, app)
        EventKind.APP_CPU -> resources.getString(R.string.event_app_cpu, app)
        EventKind.TRIAL_ENDING -> resources.getString(R.string.event_trial_ending)
        EventKind.TRIAL_ENDED -> resources.getString(R.string.event_trial_ended)
        EventKind.UPDATES -> resources.getQuantityString(R.plurals.updates_waiting, names.size, names.size)
    }

fun Event.detail(context: Context): String {
    val resources = context.resources
    fun amount(bytes: Long) = Formatter.formatShortFileSize(context, bytes)
    return when (kind) {
        EventKind.STOPPED -> resources.getString(R.string.event_stopped_text)
        EventKind.UNHEALTHY -> resources.getString(R.string.event_unhealthy_text)
        EventKind.BACK -> resources.getString(R.string.event_back_text, resources.lasted(away))
        EventKind.DISK_FULL -> resources.getString(R.string.event_disk_text, amount((limit - used).coerceAtLeast(0)))
        EventKind.SERVER_MEMORY, EventKind.APP_MEMORY -> resources.getString(R.string.event_memory_text, amount(used), amount(limit))
        EventKind.SERVER_CPU -> resources.getString(R.string.event_cpu_text)
        EventKind.APP_CPU -> resources.getString(R.string.event_app_cpu_text)
        EventKind.TRIAL_ENDING, EventKind.TRIAL_ENDED -> resources.getString(R.string.event_trial_text)
        EventKind.UPDATES -> resources.listed(names)
    }
}

@DrawableRes
fun EventKind.icon(): Int =
    when (this) {
        EventKind.STOPPED, EventKind.UNHEALTHY -> R.drawable.ic_error
        EventKind.BACK -> R.drawable.ic_check_circle
        EventKind.DISK_FULL -> R.drawable.ic_disk
        EventKind.SERVER_MEMORY, EventKind.SERVER_CPU, EventKind.APP_MEMORY, EventKind.APP_CPU -> R.drawable.ic_memory
        EventKind.TRIAL_ENDING, EventKind.TRIAL_ENDED -> R.drawable.ic_timer
        EventKind.UPDATES -> R.drawable.ic_update
    }

@StringRes
fun ComputerStatus.label(): Int =
    when (this) {
        ComputerStatus.ON -> R.string.pc_on
        ComputerStatus.OFF -> R.string.pc_off
        ComputerStatus.UNKNOWN -> R.string.pc_unknown
        ComputerStatus.WAKING -> R.string.pc_waking
        ComputerStatus.STOPPING -> R.string.pc_stopping
        ComputerStatus.RESTARTING -> R.string.pc_restarting
        ComputerStatus.NO_ANSWER -> R.string.pc_no_answer
    }

@StringRes
fun AppState.label(): Int =
    when (this) {
        AppState.UP -> R.string.state_up
        AppState.STARTING -> R.string.state_starting
        AppState.UNHEALTHY -> R.string.state_unhealthy
        AppState.STOPPED -> R.string.state_stopped
        AppState.LINK -> R.string.state_link
    }
