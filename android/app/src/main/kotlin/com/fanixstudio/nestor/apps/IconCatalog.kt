package com.fanixstudio.nestor.apps

import android.util.Log
import com.fanixstudio.nestor.server.await
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.io.IOException

/** The icons of the dashboard-icons catalogue, the same as on the home page of Nestor. */
class IconNames(private val webp: Set<String>) {
    private val compact = webp.associateBy { it.replace("-", "") }

    /** The image of an app, for a light or a dark background; null shows its first letter. */
    fun image(candidates: List<String>, dark: Boolean): String? {
        val best = candidates.firstOrNull() ?: return null
        if (best.startsWith("http://", ignoreCase = true) || best.startsWith("https://", ignoreCase = true)) return best
        for (spelling in candidates.flatMap(::spellings)) {
            val name = spelling.takeIf { it in webp } ?: compact[spelling.replace("-", "")] ?: continue
            // « -light » icons are drawn for dark backgrounds, « -dark » ones for light backgrounds.
            val themed = name + if (dark) "-light" else "-dark"
            return "$CDN/webp/${if (themed in webp) themed else name}.webp"
        }
        return null
    }

    private fun spellings(name: String): List<String> {
        val slug = slug(name)
        val stripped = slug.replace(Regex("^(docker|linuxserver)-"), "").replace(Regex("-(docker|server|app|web|ui|official|oss)$"), "")
        return listOf(slug, stripped, stripped.substringBefore('-')).distinct().filter { it.length > 1 }
    }
}

class IconCatalog(private val http: OkHttpClient, private val cache: File) {
    @Serializable
    private class Tree(val webp: List<String> = emptyList())

    private val json = Json { ignoreUnknownKeys = true }
    private val current = MutableStateFlow(IconNames(emptySet()))
    val names: StateFlow<IconNames> = current.asStateFlow()

    /** Reads the list of names, kept a week on the phone. Offline, the apps show their first letter. */
    suspend fun load() = withContext(Dispatchers.IO) {
        if (cache.exists()) use(cache.readText())
        if (cache.exists() && System.currentTimeMillis() - cache.lastModified() < ONE_WEEK) return@withContext
        try {
            val tree = http.newCall(Request.Builder().url("$CDN/tree.json").build()).await().use { if (it.isSuccessful) it.body.string() else null }
            if (tree != null && use(tree)) cache.writeText(tree)
        } catch (error: IOException) {
            Log.i("Nestor", "The icon catalogue does not answer", error)
        }
    }

    private fun use(tree: String): Boolean =
        try {
            current.value = IconNames(json.decodeFromString(Tree.serializer(), tree).webp.mapTo(HashSet()) { it.removeSuffix(".webp") })
            true
        } catch (error: SerializationException) {
            Log.w("Nestor", "The icon catalogue is not readable", error)
            false
        }

    private companion object {
        const val ONE_WEEK = 7 * 24 * 60 * 60 * 1_000L
    }
}

private const val CDN = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons"
