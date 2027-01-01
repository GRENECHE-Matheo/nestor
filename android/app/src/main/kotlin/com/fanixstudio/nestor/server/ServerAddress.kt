package com.fanixstudio.nestor.server

import okhttp3.Dns
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import java.net.Inet4Address
import java.net.Inet6Address
import java.net.InetAddress

/** Ports tried when looking for Nestor: its default one, then the next. */
val NESTOR_PORTS = listOf(3552, 3553)

/** Turns « 192.168.1.50 », « nas.local:3552 » or a full address into the address of a server, or null. */
fun serverAddress(typed: String): HttpUrl? {
    val text = typed.trim()
    val hasScheme = text.contains("://")
    val url = (if (hasScheme) text else "http://$text").toHttpUrlOrNull() ?: return null
    if (url.username.isNotEmpty() || url.password.isNotEmpty()) return null
    val port = if (!hasScheme && !Regex(":\\d+(/|$)").containsMatchIn(text)) NESTOR_PORTS.first() else url.port
    return HttpUrl.Builder().scheme(url.scheme).host(url.host).port(port).build()
}

/** The address as shown to a person: « 192.168.1.50:3552 ». */
fun HttpUrl.shown(): String {
    val name = if (host.contains(':')) "[$host]" else host
    return if (port == HttpUrl.defaultPort(scheme)) name else "$name:$port"
}

/** Whether an address only exists on a home network or a private one such as Tailscale. */
fun InetAddress.isPrivate(): Boolean {
    if (isSiteLocalAddress || isLoopbackAddress || isLinkLocalAddress) return true
    return when (this) {
        is Inet4Address -> address[0].toInt() and 0xff == 100 && address[1].toInt() and 0xc0 == 0x40
        is Inet6Address -> address[0].toInt() and 0xfe == 0xfc
        else -> false
    }
}

/**
 * Without HTTPS, the key of the phone travels in clear: names only lead to private addresses then, so it never crosses the
 * Internet, even if someone answers a public address for the name of the server.
 */
object PrivateDns : Dns {
    override fun lookup(hostname: String): List<InetAddress> =
        Dns.SYSTEM.lookup(hostname).filter { it.isPrivate() }.ifEmpty { throw NestorError.NotProtected() }
}
