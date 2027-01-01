package com.fanixstudio.nestor.apps

import com.fanixstudio.nestor.server.Container
import com.fanixstudio.nestor.server.Port
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

// Where an app answers, as the home page of Nestor finds it (frontend/src/lib/utils/home-board.svelte.ts).

/** Ports that never serve a web page: SSH, databases, game servers… */
private val NOT_WEB_PORTS =
    setOf(
        21, 22, 23, 25, 53, 67, 68, 110, 123, 137, 138, 139, 143, 161, 389, 445, 465, 514, 587, 636, 993, 995, 1194, 1433, 1521,
        1883, 853, 2049, 3306, 3389, 5432, 5672, 5900, 6379, 7777, 8883, 9042, 9092, 11211, 19132, 19133, 24454, 25565, 25575,
        27015, 27017, 51820
    )
private val HTTPS_PORTS = setOf(443, 8443, 9443)

/** Game and voice servers have no web page but an address that players type in their game. */
private val GAME_PORTS = setOf(2456, 7777, 8211, 9987, 15636, 19132, 25565, 26900, 27015, 34197, 64738)
private val GAME_IMAGES =
    Regex(
        "minecraft|valheim|terraria|factorio|satisfactory|palworld|7daystodie|enshrouded|vintagestory|teamspeak|mumble|steamcmd|ark-?server|rust-?server",
        RegexOption.IGNORE_CASE
    )
private val PREFERRED_PORTS = listOf(80, 443, 8080, 8000, 3000, 5000, 8096, 8443, 9000, 9443, 8081, 8888)
private val PREFERRED_BY_IMAGE =
    mapOf(
        "nginx-proxy-manager" to 81,
        "minio" to 9001,
        "zoraxy" to 8000,
        "all-in-one" to 8080,
        "sftpgo" to 8080,
        "syncthing" to 8384,
        "mailpit" to 8025,
        "tdarr" to 8265
    )
private val HOME_ASSISTANT = Regex("(?:^|/)home-assistant(?:[:@]|$)", RegexOption.IGNORE_CASE)
private val PLEX = Regex("(?:^|/)(?:plex|pms-docker)(?:[:@]|$)", RegexOption.IGNORE_CASE)
private val LOOPBACK = Regex("^(127\\.|::1$)")

private val Port.local get() = LOOPBACK.containsMatchIn(ip)

private fun portRank(port: Int) = PREFERRED_PORTS.indexOf(port).let { if (it == -1) PREFERRED_PORTS.size else it }

/** Names and addresses that only mean something at home; a public name works from anywhere. */
private val HOME_HOST =
    Regex(
        "^(?:[^.:]+|.+\\.(?:local|lan|home|internal|home\\.arpa)|(?:10|127|192\\.168|172\\.(?:1[6-9]|2\\d|3[01]))\\.[\\d.]+)$",
        RegexOption.IGNORE_CASE
    )

/** A web app that forwards a game port, a proxy for instance, is not a game server. */
fun isGame(image: String, ports: List<Port>, hasPage: Boolean) =
    GAME_IMAGES.containsMatchIn(image) || (!hasPage && ports.any { it.privatePort in GAME_PORTS })

/** An address safe to open, or null: some would run code. */
fun safeLink(saved: String?): String? {
    val text = saved?.trim().orEmpty()
    if (text.isEmpty() || Regex("[\\t\\r\\n]").containsMatchIn(text)) return null
    if (Regex("^[\\w.-]+:\\d+(?:[/?#]|$)").containsMatchIn(text)) return "http://$text"
    val scheme =
        Regex("^([a-z][a-z0-9+.-]*):", RegexOption.IGNORE_CASE).find(text)?.groupValues?.get(1)?.lowercase() ?: return "http://$text"
    return text.takeIf { scheme == "http" || scheme == "https" }
}

/**
 * The server as this phone reaches it. Through the private address of « Accéder de partout », every app answers over HTTPS
 * on the port it publishes, and Nestor itself holds the ports 80 and 443.
 */
class Place(private val server: HttpUrl, private val privateAddress: Boolean) {
    /** The address of the web page of an app, or null when it has none. */
    fun webAddress(container: Container, ports: List<Port>, label: String?): String? {
        val endpoint = portAddress(container.image, ports) ?: hostAddress(container)
        if (label != null) return reachable(label, ports.mapNotNull { portAddress(container.image, listOf(it)) })
        return traefikAddress(container.labels) ?: endpoint
    }

    /** The address players type in their game, such as « 192.168.1.50:25565 ». */
    fun gameAddress(ports: List<Port>): String? {
        val port = ports.find { it.publicPort > 0 && it.privatePort in GAME_PORTS && !it.local && !(privateAddress && it.type == "udp") }
        return port?.let { "${publicHost(it)}:${it.publicPort}" }
    }

    /** Whether a link leads to Nestor itself. */
    fun isNestor(link: String): Boolean {
        val url = link.toHttpUrlOrNull() ?: return false
        return url.scheme == server.scheme && url.host == server.host && url.port == server.port
    }

    /** An address saved for an app at home, turned into the one that answers here. */
    fun reachable(saved: String, pages: List<String>): String {
        val link = safeLink(saved)?.toHttpUrlOrNull()
        if (!privateAddress || link == null || !HOME_HOST.matches(link.host)) return saved
        val known = pages.mapNotNull { it.toHttpUrlOrNull() }.find { it.port == portHere(link.port) } ?: return saved
        return link.newBuilder().scheme(known.scheme).host(known.host).port(known.port).build().toString()
    }

    private fun portAddress(image: String, ports: List<Port>): String? {
        val service = image.substringBefore('@').substringAfterLast('/').substringBefore(':')
        if (service == "satisfactory-server") return null
        val usable = ports.filter { it.publicPort > 0 && it.type == "tcp" && it.privatePort !in NOT_WEB_PORTS && !it.local }
        val best =
            usable.find { it.privatePort == PREFERRED_BY_IMAGE[service] }
                ?: usable.minWithOrNull(compareBy({ portRank(it.privatePort) }, { it.publicPort }))
                ?: return null
        val secure =
            when {
                privateAddress -> true
                service == "all-in-one" && best.privatePort == 8080 -> true
                service == "code-server" && best.privatePort == 8443 -> false
                else -> best.privatePort in HTTPS_PORTS
            }
        val path =
            when {
                service == "pihole" -> "/admin/"
                service == "plex" || service == "pms-docker" -> "/web/"
                service == "sftpgo" && best.privatePort == 8080 -> "/web/admin"
                else -> ""
            }
        return origin(secure, publicHost(best), best.publicPort) + path
    }

    /** Apps that use the network of the server directly do not say which port they have. */
    private fun hostAddress(container: Container): String? {
        if (container.hostConfig.networkMode != "host") return null
        if (HOME_ASSISTANT.containsMatchIn(container.image)) return origin(privateAddress, bracketed(server.host), 8123)
        if (PLEX.containsMatchIn(container.image)) return origin(privateAddress, bracketed(server.host), 32400) + "/web/"
        return null
    }

    private fun portHere(port: Int) = if (privateAddress && (port == 80 || port == 443)) port + 20_000 else port

    private fun origin(secure: Boolean, host: String, port: Int): String {
        val scheme = if (secure) "https" else "http"
        val here = portHere(port)
        return "$scheme://$host" + if (here == HttpUrl.defaultPort(scheme)) "" else ":$here"
    }

    private fun publicHost(port: Port): String {
        val everywhere = privateAddress || port.ip.isEmpty() || port.ip == "0.0.0.0" || port.ip == "::"
        return bracketed(if (everywhere) server.host else port.ip)
    }

    private fun bracketed(host: String) = if (host.contains(':')) "[$host]" else host
}

/** Address from a Traefik router rule such as Host(`films.example.com`). */
private fun traefikAddress(labels: Map<String, String>): String? {
    for ((key, rule) in labels) {
        val router = Regex("^traefik\\.http\\.routers\\.([^.]+)\\.rule$").find(key)?.groupValues?.get(1) ?: continue
        val host = Regex("Host\\(`([^`]+)`\\)").find(rule)?.groupValues?.get(1) ?: continue
        val base = "traefik.http.routers.$router"
        val secure =
            labels["$base.tls"] == "true" ||
                !labels["$base.tls.certresolver"].isNullOrEmpty() ||
                Regex("websecure|https", RegexOption.IGNORE_CASE).containsMatchIn(labels["$base.entrypoints"].orEmpty())
        return (if (secure) "https" else "http") + "://$host"
    }
    return null
}
