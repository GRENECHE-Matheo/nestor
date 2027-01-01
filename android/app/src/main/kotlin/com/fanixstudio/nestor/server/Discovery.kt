package com.fanixstudio.nestor.server

import android.net.ConnectivityManager
import java.io.IOException
import java.net.Inet4Address
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext
import okhttp3.Dispatcher
import okhttp3.HttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request

/**
 * Looks for Nestor on the Wi-Fi the phone is on, like the desktop app: every address of the network is asked a public
 * question only Nestor answers. Nothing about the phone is sent.
 */
class Discovery(private val network: ConnectivityManager) {
    private val http =
        OkHttpClient.Builder()
            .connectTimeout(900, TimeUnit.MILLISECONDS)
            .callTimeout(2_500, TimeUnit.MILLISECONDS)
            .followRedirects(false)
            .dispatcher(
                Dispatcher().apply {
                    maxRequests = AT_ONCE
                    maxRequestsPerHost = 4
                }
            )
            .build()

    suspend fun find(): List<HttpUrl> = withContext(Dispatchers.IO) {
        val places = Semaphore(AT_ONCE)
        candidates().map { url -> async { places.withPermit { url.takeIf { isNestor(it) } } } }.awaitAll().filterNotNull()
    }

    private fun candidates(): List<HttpUrl> {
        val addresses = network.getLinkProperties(network.activeNetwork)?.linkAddresses.orEmpty().map { it.address }
        val networks = addresses.filterIsInstance<Inet4Address>().filter {
            it.isSiteLocalAddress
        }.map { it.hostAddress!!.substringBeforeLast('.') }
        return networks.distinct().flatMap { prefix ->
            (1..254).flatMap { last ->
                NESTOR_PORTS.map { port -> HttpUrl.Builder().scheme("http").host("$prefix.$last").port(port).build() }
            }
        }
    }

    private suspend fun isNestor(url: HttpUrl): Boolean = try {
        http.newCall(Request.Builder().url(url.newBuilder("/api/auth/setup")!!.build()).build()).await().use {
            it.isSuccessful && Regex("\"required\"\\s*:\\s*(true|false)").containsMatchIn(it.peekBody(4_096).string())
        }
    } catch (_: IOException) {
        false
    }

    private companion object {
        const val AT_ONCE = 64
    }
}
