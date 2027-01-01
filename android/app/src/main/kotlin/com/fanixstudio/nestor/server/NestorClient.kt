package com.fanixstudio.nestor.server

import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import com.fanixstudio.nestor.server.NestorError.NotNestor
import com.fanixstudio.nestor.server.NestorError.NotProtected
import com.fanixstudio.nestor.server.NestorError.Refused
import com.fanixstudio.nestor.server.NestorError.Unreachable
import java.io.IOException
import java.net.InetAddress
import java.net.Proxy
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.DeserializationStrategy
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response

/** A phone linked to a server: where it is, and the key Nestor gave to this phone. */
class Link(val address: HttpUrl, val id: String, val key: String)

/** The routes of Nestor that a linked phone may call. The key only ever goes to the address the phone was linked to. */
class NestorClient(private val network: ConnectivityManager) {
    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    private val http =
        OkHttpClient.Builder()
            .connectTimeout(4, TimeUnit.SECONDS)
            .callTimeout(20, TimeUnit.SECONDS)
            // A redirection could take the key elsewhere.
            .followRedirects(false)
            .followSslRedirects(false)
            .build()
    private val homeHttp =
        http.newBuilder()
            .dns { name -> PrivateDns.lookup(name).filter(::leadsHome).ifEmpty { throw Unreachable() } }
            .proxy(Proxy.NO_PROXY)
            .build()

    /** Nestor says when it is reached through its private address, where the apps have other addresses. */
    @Volatile
    var throughPrivateAddress = false
        private set

    suspend fun link(address: HttpUrl, code: String, phoneName: String): Link {
        val body = buildJsonObject {
            put("code", code)
            put("name", phoneName)
        }
        val given =
            try {
                call(address, null, "POST", "phones/link", PhoneLink.serializer(), body)
            } catch (error: Refused) {
                throw when (error.status) {
                    400, 422 -> NestorError.WrongCode()
                    429 -> NestorError.TooManyTries()
                    404, 405 -> NotNestor()
                    else -> error
                }
            }
        return Link(address, given.id, given.key)
    }

    /** Whether a Nestor in good health answers at [address], asked without the key. */
    suspend fun isNestor(address: HttpUrl): Boolean = try {
        call(address, null, "GET", "auth/setup", SetupStatus.serializer())
        true
    } catch (_: NestorError) {
        false
    }

    suspend fun access(link: Link) = get(link, "phones/current", PhoneAccess.serializer())

    suspend fun containers(link: Link) = get(link, "agents/0/containers?limit=-1", ListSerializer(Container.serializer()))

    suspend fun projects(link: Link) = get(link, "agents/0/projects/references", ListSerializer(ProjectReference.serializer()))

    suspend fun groups(link: Link) = get(link, "agents/0/projects/hosting/groups", ListSerializer(AppGroup.serializer()))

    suspend fun usageAlerts(link: Link) = get(link, "phones/current/alerts", ListSerializer(UsageAlert.serializer()))

    suspend fun computers(link: Link) = get(link, "computers", ComputerList.serializer()).computers

    /** The images that have a newer version, as found by the last check of the server. */
    suspend fun imagesToUpdate(link: Link, images: Collection<String>): Set<String> {
        val found = mutableSetOf<String>()
        for (some in images.chunked(40)) {
            val path = link.address.newBuilder(
                "/api/agents/0/images/updates/refs"
            )!!.addQueryParameter("imageRefs", some.joinToString(",")).build()
            val infos = send(link, Request.Builder().url(path).build(), MapSerializer(String.serializer(), UpdateInfo.serializer()))
            found += infos.filterValues { it.hasUpdate }.keys
        }
        return found
    }

    suspend fun wake(link: Link, computerId: String) {
        call(link.address, link.key, "POST", "computers/$computerId/wake", JsonObject.serializer())
    }

    suspend fun order(link: Link, computerId: String, order: ComputerOrder) {
        try {
            call(
                link.address,
                link.key,
                "POST",
                "computers/$computerId/order",
                JsonObject.serializer(),
                buildJsonObject {
                    put("order", order.code)
                }
            )
        } catch (error: Refused) {
            throw if (error.status == 409) NestorError.NoAppOnComputer() else error
        }
    }

    suspend fun unlink(link: Link) {
        call(link.address, link.key, "DELETE", "phones/current", JsonObject.serializer())
    }

    private suspend fun <T> get(link: Link, path: String, answer: KSerializer<T>): T = call(link.address, link.key, "GET", path, answer)

    private suspend fun <T> call(
        address: HttpUrl,
        key: String?,
        method: String,
        path: String,
        answer: KSerializer<T>,
        body: JsonObject? = null
    ): T {
        val url = address.newBuilder("/api/$path") ?: throw NotNestor()
        val content = (body?.toString() ?: "").toRequestBody(JSON_TYPE).takeIf { method != "GET" && (body != null || method == "POST") }
        val request = Request.Builder().url(url.build()).method(method, content)
        return send(address, key, request.build(), answer)
    }

    private suspend fun <T> send(link: Link, request: Request, answer: KSerializer<T>) = send(link.address, link.key, request, answer)

    private suspend fun <T> send(address: HttpUrl, key: String?, request: Request, answer: KSerializer<T>): T =
        withContext(Dispatchers.IO) {
            val signed = if (key == null) request else request.newBuilder().header("X-Api-Key", key).build()
            val (status, text) =
                try {
                    route(address).newCall(signed).await().use {
                        throughPrivateAddress = it.header("X-Nestor-Private-Address") != null
                        it.code to it.body.string()
                    }
                } catch (error: NestorError) {
                    throw error
                } catch (error: IOException) {
                    throw Unreachable(error)
                }
            if (status == 401) throw if (key == null) NotNestor() else NestorError.Unlinked()
            if (status !in 200..299) throw Refused(status, reason(text) ?: "HTTP $status")
            read(Answer.serializer(answer), text).data
        }

    /** Without HTTPS, the phone only speaks to a private address, and never through the mobile network. */
    private fun route(address: HttpUrl): OkHttpClient {
        if (address.isHttps) return http
        val place = address.host.takeIf { it.contains(':') || Regex("[\\d.]+").matches(it) }?.let(InetAddress::getByName)
        if (place?.isPrivate() == false) throw NotProtected()
        if (!leadsHome(place)) throw Unreachable()
        return homeHttp
    }

    /** Whether the phone goes to [place] by the Wi-Fi, a cable or a VPN. A VPN may only carry some addresses and leave the others out. */
    private fun leadsHome(place: InetAddress?): Boolean {
        val active = network.activeNetwork
        val through = network.getNetworkCapabilities(active) ?: return false
        if (through.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
            through.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
        ) {
            return true
        }
        if (!through.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return false
        return place == null || network.getLinkProperties(active)?.routes.orEmpty().any { it.matches(place) }
    }

    private fun <T> read(type: DeserializationStrategy<T>, text: String): T = try {
        json.decodeFromString(type, text)
    } catch (error: SerializationException) {
        throw NotNestor(error)
    }

    private fun reason(text: String): String? = runCatching { json.decodeFromString(JsonObject.serializer(), text) }
        .getOrNull()
        ?.let { it["detail"] ?: it["message"] ?: it["error"] }
        ?.let { runCatching { it.jsonPrimitive.contentOrNull }.getOrNull() }

    private companion object {
        val JSON_TYPE = "application/json".toMediaType()
    }
}

suspend fun Call.await(): Response = suspendCancellableCoroutine { continuation ->
    continuation.invokeOnCancellation { cancel() }
    enqueue(
        object : Callback {
            override fun onResponse(call: Call, response: Response) = continuation.resume(response) { _, unread, _ -> unread.close() }

            override fun onFailure(call: Call, e: IOException) = continuation.resumeWithException(e)
        }
    )
}
