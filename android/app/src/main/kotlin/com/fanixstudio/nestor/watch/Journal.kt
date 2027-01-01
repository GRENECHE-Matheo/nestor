package com.fanixstudio.nestor.watch

import com.fanixstudio.nestor.apps.App
import com.fanixstudio.nestor.apps.AppSection
import com.fanixstudio.nestor.apps.AppState
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.UsageAlert
import kotlinx.serialization.Serializable

/** What Nestor last said, kept on the phone so that the app and the widget open with something to show. */
@Serializable
data class Snapshot(
    val at: Long = 0,
    val owner: String = "",
    val permissions: List<String> = emptyList(),
    /** Null when the phone may not see them. */
    val sections: List<AppSection>? = null,
    val computers: List<Computer>? = null,
    val usage: List<UsageAlert> = emptyList(),
    /** Names of the apps that have a newer version. */
    val updates: List<String> = emptyList()
) {
    val apps: List<App> get() = sections.orEmpty().flatMap { it.apps }.filter { it.state != AppState.LINK }
}

@Serializable
enum class EventKind {
    STOPPED,
    UNHEALTHY,
    BACK,
    DISK_FULL,
    SERVER_MEMORY,
    SERVER_CPU,
    APP_MEMORY,
    APP_CPU,
    TRIAL_ENDING,
    TRIAL_ENDED,
    UPDATES
}

@Serializable
data class Event(
    val at: Long,
    val kind: EventKind,
    val appId: String = "",
    val app: String = "",
    /** Bytes used and available, for what runs out. */
    val used: Long = 0,
    val limit: Long = 0,
    /** How long the app was away, when it comes back. */
    val away: Long = 0,
    val names: List<String> = emptyList()
)

/** What happened, the latest first, and what was already told. */
@Serializable
data class Journal(
    val events: List<Event> = emptyList(),
    /** Apps just seen with a problem, and since when: an update also stops an app for a few seconds. */
    val doubts: Map<String, Long> = emptyMap(),
    /** When each alert about the server was last told. */
    val told: Map<String, Long> = emptyMap(),
    val updates: Set<String> = emptySet(),
    val readUntil: Long = 0
) {
    val unread: Int get() = events.count { it.at > readUntil && it.kind != EventKind.BACK }

    /** What is new since the last time Nestor was asked. */
    fun news(now: Snapshot): Journal {
        val fresh = mutableListOf<Event>()
        val doubts = mutableMapOf<String, Long>()
        for (app in now.apps) {
            val last = events.find { it.appId == app.id }
            val problem = problemOf(app)
            when {
                problem != null && problem != last?.kind -> {
                    val since = this.doubts[app.id] ?: now.at
                    if (now.at - since >= SURE) fresh += Event(since, problem, app.id, app.name) else doubts[app.id] = since
                }

                app.state == AppState.UP && last != null && last.kind != EventKind.BACK ->
                    fresh += Event(now.at, EventKind.BACK, app.id, app.name, away = now.at - last.at)
            }
        }
        // An alert that comes and goes is told once a day, as Nestor itself does.
        val told = this.told.filterValues { now.at - it < ONE_DAY }.toMutableMap()
        for (alert in now.usage) {
            val kind = USAGE_KINDS[alert.code] ?: continue
            val ofAnApp = kind == EventKind.APP_MEMORY || kind == EventKind.APP_CPU
            // The app that uses the most of the server may change: the alert stays the same.
            val key = if (ofAnApp) "${alert.code}/${alert.projectId}" else alert.code
            if (key in told) continue
            told[key] = now.at
            fresh += Event(now.at, kind, app = if (ofAnApp) alert.name else "", used = alert.used, limit = alert.limit)
        }
        val lastUpdates = events.find { it.kind == EventKind.UPDATES }?.at ?: 0
        val tellUpdates = now.updates.any { it !in updates } && now.at - lastUpdates > ONE_DAY
        if (tellUpdates) fresh += Event(now.at, EventKind.UPDATES, names = now.updates)
        return copy(
            events = (fresh.sortedByDescending { it.at } + events).take(KEPT),
            doubts = doubts,
            told = told,
            updates = if (tellUpdates) now.updates.toSet() else updates.intersect(now.updates.toSet())
        )
    }

    private fun problemOf(app: App): EventKind? = when {
        !app.broken -> null
        app.state == AppState.UNHEALTHY -> EventKind.UNHEALTHY
        else -> EventKind.STOPPED
    }

    companion object {
        /** How long a problem must last before it is told. */
        const val SURE = 20_000L
        private const val KEPT = 100
        private const val ONE_DAY = 20 * 60 * 60 * 1_000L
        private val USAGE_KINDS =
            mapOf(
                "disk-full" to EventKind.DISK_FULL,
                "server-memory" to EventKind.SERVER_MEMORY,
                "server-cpu" to EventKind.SERVER_CPU,
                "app-memory" to EventKind.APP_MEMORY,
                "app-cpu" to EventKind.APP_CPU,
                "trial-ending" to EventKind.TRIAL_ENDING,
                "trial-ended" to EventKind.TRIAL_ENDED
            )
    }
}
