package com.fanixstudio.nestor.apps

import com.fanixstudio.nestor.server.AppGroup
import com.fanixstudio.nestor.server.Container
import com.fanixstudio.nestor.server.HomeApp
import com.fanixstudio.nestor.server.HomeBoard
import java.text.Normalizer
import kotlinx.serialization.Serializable

// The apps as the home page of Nestor shows them: same names, same groups, same order, same hidden ones
// (frontend/src/lib/utils/home-board.svelte.ts).

@Serializable
enum class AppState { UP, STARTING, UNHEALTHY, STOPPED, LINK }

@Serializable
data class App(
    val id: String,
    val name: String,
    val state: AppState,
    val url: String? = null,
    /** Names or addresses of its icon, the best first. */
    val icons: List<String> = emptyList(),
    val section: String = DEFAULT_SECTION,
    /** Where players connect, for a game server. */
    val address: String? = null,
    val image: String = "",
    /** It stopped today; one left aside for days is not news. */
    val justStopped: Boolean = false
) {
    /** Worth telling. */
    val broken get() = state == AppState.UNHEALTHY || (state == AppState.STOPPED && justStopped)
}

@Serializable
data class AppSection(val id: String, val name: String? = null, val apps: List<App>)

const val DEFAULT_SECTION = "apps"
const val GAMES_SECTION = "games"

private val LABEL_PREFIXES = listOf("nestor", "homepage", "homarr")
private val GENERIC_SERVICES = setOf("app", "web", "server", "main", "service", "frontend", "backend", "api", "ui")
private val GENERIC_IMAGES = setOf("server", "app", "web", "docker", "core", "main", "latest", "base", "image")
private const val BUILT_HERE = "arcane.local/"

private fun Map<String, String>.choice(vararg keys: String): String? =
    LABEL_PREFIXES.flatMap { prefix -> keys.map { "$prefix.$it" } }.firstNotNullOfOrNull { this[it]?.trim()?.ifEmpty { null } }

fun slug(text: String): String = Normalizer.normalize(text.lowercase(), Normalizer.Form.NFD)
    .replace(Regex("[\\u0300-\\u036f]"), "")
    .replace(Regex("\\.(svg|png|webp)$"), "")
    .replace(Regex("[^a-z0-9]+"), "-")
    .trim('-')

private fun prettyName(text: String) = text.replace(Regex("[-_.\\s]+"), " ").trim().replaceFirstChar { it.uppercase() }

/** « lscr.io/linuxserver/jellyfin:latest » gives jellyfin, « vaultwarden/server » gives vaultwarden. */
private fun imageNames(image: String): List<String> {
    val parts = image.substringBefore('@').split('/')
    val last = parts.last().substringBefore(':')
    val owner = parts.dropLast(1).lastOrNull()?.takeIf { '.' !in it }
    return if (last in GENERIC_IMAGES && owner != null) listOf(owner, last) else listOf(last)
}

/** The name the container was given, unless Compose made it up from the project and the service. */
private fun appName(container: String, service: String?, project: String?): String {
    if (project != null && service != null && !container.startsWith("$project-$service-") &&
        !container.startsWith("${project}_${service}_")
    ) {
        return container
    }
    return service?.takeIf { it !in GENERIC_SERVICES } ?: project ?: container
}

private fun stateOf(container: Container): AppState = when {
    container.state != "running" -> AppState.STOPPED
    container.status.contains("(unhealthy)", ignoreCase = true) -> AppState.UNHEALTHY
    container.status.contains("health: starting", ignoreCase = true) -> AppState.STARTING
    else -> AppState.UP
}

/** Docker says « Exited (1) 5 minutes ago »: counted in days, weeks or months, it was left that way. */
private fun stoppedToday(container: Container) = container.state != "running" && container.state != "created" &&
    !Regex("\\b(days?|weeks?|months?|years?) ago").containsMatchIn(container.status)

private class Found(
    val app: App,
    val group: String?,
    val project: String?,
    val service: String?,
    val containerName: String,
    val game: Boolean
)

private fun find(container: Container, place: Place): Found? {
    val labels = container.labels
    if (labels.choice("hide")?.lowercase() in setOf("true", "1", "yes") || labels["com.getarcaneapp.arcane"] == "true") return null
    val containerName = (container.names.firstOrNull() ?: container.id.take(12)).removePrefix("/")
    val service = labels["com.docker.compose.service"]
    val project = labels["com.docker.compose.project"]
    val ports = container.ports.ifEmpty { container.stoppedPorts }
    val url = place.webAddress(container, ports, labels.choice("url", "href"))
    if (url != null && place.isNestor(url)) return null
    val game = isGame(container.image, ports, url != null)
    val group = labels.choice("group")
    val names = listOf(labels.choice("icon")) + imageNames(container.image) + listOf(service, containerName, project)
    val app =
        App(
            id = "docker:$containerName",
            name = labels.choice("name") ?: prettyName(appName(containerName, service, project)),
            state = stateOf(container),
            url = url,
            icons = names.filterNotNull().filter { it !in GENERIC_IMAGES },
            section =
                when {
                    group != null -> "label:${slug(group)}"
                    game && url == null -> GAMES_SECTION
                    else -> DEFAULT_SECTION
                },
            address = if (game) place.gameAddress(ports) else null,
            image = container.image,
            justStopped = stoppedToday(container)
        )
    return Found(app, group, project, service, containerName, game)
}

/** The home page: what was found in Docker, arranged the way its owner did. */
fun arrange(containers: List<Container>, archived: Set<String>, groups: List<AppGroup>, board: HomeBoard, place: Place): List<AppSection> {
    val found = containers.mapNotNull { find(it, place) }.filter { it.project !in archived }
    val twice = found.groupingBy { it.app.name }.eachCount().filterValues { it > 1 }.keys
    val saved = board.apps.associateBy { it.id }
    val holders = groups.flatMap { group -> group.apps.map { it.composeProject to "space:${group.id}" } }.toMap()
    val names = LinkedHashMap<String, String?>()
    board.sections.filter { !it.id.startsWith("space:") || groups.any { group -> it.id == "space:${group.id}" } }.forEach {
        names[it.id] =
            it.name.ifEmpty { null }
    }
    if (DEFAULT_SECTION !in names) names[DEFAULT_SECTION] = null
    groups.forEach { names["space:${it.id}"] = it.name }
    found.forEach { if (it.app.section !in names) names[it.app.section] = it.group }
    val opened = found.filter { it.app.url != null || it.game }.mapNotNull { it.project }.toSet()

    val shown = mutableListOf<Pair<App, Int>>()
    for (one in found) {
        val change = saved[one.app.id]
        val url = safeLink(change?.url?.ifEmpty { null }?.let { place.reachable(it, listOfNotNull(one.app.url)) } ?: one.app.url)
        val builtHere = one.app.image.startsWith(BUILT_HERE) && one.project !in opened
        // Services with neither a page nor a game address, such as databases, start hidden.
        if (change?.hidden ?: !(board.showAll || url != null || one.game || builtHere)) continue
        val name = change?.name?.ifEmpty { null } ?: if (one.app.name in twice) "${one.app.name} (${one.containerName})" else one.app.name
        val section = holders[one.project] ?: change?.section?.ifEmpty { null } ?: one.app.section
        val icons = listOfNotNull(change?.icon?.ifEmpty { null }) + one.app.icons
        shown +=
            one.app.copy(name = name, url = url, icons = icons, section = section.takeIf { it in names } ?: DEFAULT_SECTION) to
            (change?.order ?: Int.MAX_VALUE)
    }
    board.apps.filter { it.manual && it.hidden != true }.mapTo(shown) { byHand(it, names.keys) to (it.order ?: Int.MAX_VALUE) }

    val ordered = shown.sortedWith(
        compareBy<Pair<App, Int>> {
            it.second
        }.thenBy(String.CASE_INSENSITIVE_ORDER) { it.first.name }
    ).map { it.first }
    return names.map { (id, name) -> AppSection(id, name, ordered.filter { it.section == id }) }.filter { it.apps.isNotEmpty() }
}

private fun byHand(app: HomeApp, sections: Set<String>): App {
    val url = safeLink(app.url)
    return App(
        id = app.id,
        name = app.name.ifEmpty { app.url.ifEmpty { "?" } },
        state = AppState.LINK,
        url = url,
        icons = listOf(app.icon, app.name).filter { it.isNotEmpty() },
        section = app.section.takeIf { it in sections } ?: DEFAULT_SECTION
    )
}
