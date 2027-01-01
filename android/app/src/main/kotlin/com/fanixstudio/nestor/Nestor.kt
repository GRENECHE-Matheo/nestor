package com.fanixstudio.nestor

import android.content.Context
import android.net.ConnectivityManager
import android.util.Log
import com.fanixstudio.nestor.apps.Place
import com.fanixstudio.nestor.apps.arrange
import com.fanixstudio.nestor.computers.Waiting
import com.fanixstudio.nestor.computers.settle
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.ComputerOrder
import com.fanixstudio.nestor.server.HomeBoard
import com.fanixstudio.nestor.server.Link
import com.fanixstudio.nestor.server.NestorClient
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.server.Vault
import com.fanixstudio.nestor.watch.Event
import com.fanixstudio.nestor.watch.Journal
import com.fanixstudio.nestor.watch.Snapshot
import com.fanixstudio.nestor.watch.followComputers
import java.io.File
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.builtins.MapSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl

data class NestorState(
    /** Null until the phone is linked. */
    val link: Link? = null,
    val snapshot: Snapshot? = null,
    val journal: Journal = Journal(),
    /** What was just asked of a PC and is not visible yet, by PC. */
    val waiting: Map<String, Waiting> = emptyMap(),
    /** Why the last exchange failed; null when Nestor answers. */
    val trouble: NestorError? = null,
    /** Nestor removed this phone: the next screen says so. */
    val removed: Boolean = false
) {
    fun may(permission: String) = snapshot?.permissions?.contains(permission) == true
}

/** The one place that knows the server, shared by the screens, the widget and the background check. */
class Nestor(private val context: Context) {
    private val client = NestorClient(context.getSystemService(ConnectivityManager::class.java))
    private val vault = Vault(context)
    private val asking = Mutex()
    private val saving = Mutex()
    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    private val current =
        MutableStateFlow(
            vault.open().let { link ->
                if (link == null) {
                    NestorState()
                } else {
                    NestorState(
                        link = link,
                        snapshot = read(SNAPSHOT, Snapshot.serializer()),
                        journal = read(JOURNAL, Journal.serializer()) ?: Journal(),
                        waiting = read(WAITING, WAITING_TYPE).orEmpty()
                    )
                }
            }
        )
    val state: StateFlow<NestorState> = current.asStateFlow()

    suspend fun link(address: HttpUrl, code: String, phoneName: String) {
        val link = client.link(address, code, phoneName)
        withContext(Dispatchers.IO) { vault.keep(link) }
        current.value = NestorState(link = link)
        refresh()
    }

    /** Asks Nestor to forget this phone, then forgets Nestor, even if it does not answer. */
    suspend fun unlink(): Boolean {
        val told =
            try {
                current.value.link?.let { client.unlink(it) }
                true
            } catch (error: NestorError) {
                error is NestorError.Unlinked
            }
        forget(removed = false)
        return told
    }

    /** Reads everything again. Returns what is new, for the notifications. */
    suspend fun refresh(): List<Event> = asking.withLock {
        val link = current.value.link ?: return emptyList()
        var fresh = emptyList<Event>()
        reaching(link) {
            val snapshot = look(link)
            change(link) { before ->
                val journal = before.journal.news(snapshot)
                fresh = journal.events.takeWhile { it !== before.journal.events.firstOrNull() }
                before.copy(
                    snapshot = snapshot,
                    journal = journal,
                    waiting = settle(before.waiting, snapshot.computers.orEmpty(), snapshot.at),
                    trouble = null
                )
            }
            save()
        }
        return fresh
    }

    /** Only the PCs: quick enough to follow one that starts. */
    suspend fun refreshComputers() = asking.withLock {
        val link = current.value.link ?: return@withLock
        reaching(link) {
            val computers = client.computers(link)
            val now = System.currentTimeMillis()
            change(link) {
                it.copy(snapshot = it.snapshot?.copy(computers = computers), waiting = settle(it.waiting, computers, now), trouble = null)
            }
            save()
        }
    }

    suspend fun wake(computer: Computer) = ask(computer, Waiting.Kind.WAKING) { client.wake(it, computer.id) }

    suspend fun order(computer: Computer, order: ComputerOrder) {
        val kind = if (order == ComputerOrder.RESTART) Waiting.Kind.RESTARTING else Waiting.Kind.STOPPING
        ask(computer, kind) { client.order(it, computer.id, order) }
    }

    suspend fun readEvents() {
        if (current.value.journal.unread == 0) return
        current.update { it.copy(journal = it.journal.copy(readUntil = System.currentTimeMillis())) }
        save()
    }

    /** Once the phone was told that it was removed. */
    fun acceptRemoval() = current.update { it.copy(removed = false) }

    private suspend fun ask(computer: Computer, kind: Waiting.Kind, order: suspend (Link) -> Unit) {
        val link = current.value.link ?: throw NestorError.Unlinked()
        try {
            order(link)
        } catch (error: NestorError.Unlinked) {
            forget(removed = true)
            throw error
        }
        change(link) { it.copy(waiting = it.waiting + (computer.id to Waiting(kind, System.currentTimeMillis())), trouble = null) }
        save()
        // Even if the person leaves the app, the widget shows what happens.
        followComputers(context)
    }

    /** An answer that comes back after the phone was unlinked is dropped. */
    private fun change(link: Link, next: (NestorState) -> NestorState) = current.update { if (it.link == link) next(it) else it }

    private suspend fun look(link: Link): Snapshot = coroutineScope {
        val access = client.access(link)
        val containers = async { ifAllowed(access.may(Permission.SEE_APPS)) { client.containers(link) } }
        val projects = async { ifAllowed(access.may(Permission.SEE_PROJECTS)) { client.projects(link) } }
        val groups = async { ifAllowed(access.may(Permission.SEE_PROJECTS)) { client.groups(link) } }
        val usage = async { ifAllowed(true) { client.usageAlerts(link) } }
        val computers = async { ifAllowed(access.may(Permission.SEE_COMPUTERS)) { client.computers(link) } }
        val archived = projects.await().orEmpty().filter {
            it.isArchived
        }.mapTo(mutableSetOf()) { it.composeProjectName.ifEmpty { it.name } }
        val sections =
            containers.await()?.let {
                arrange(
                    it,
                    archived,
                    groups.await().orEmpty(),
                    access.home ?: HomeBoard(),
                    Place(link.address, client.throughPrivateAddress)
                )
            }
        val images = sections.orEmpty().flatMap { it.apps }.filter { it.image.isNotEmpty() }
        val outdated = ifAllowed(access.may(Permission.SEE_UPDATES)) {
            client.imagesToUpdate(link, images.mapTo(sortedSetOf()) { it.image })
        }.orEmpty()
        Snapshot(
            at = System.currentTimeMillis(),
            owner = access.owner,
            permissions = access.permissions,
            sections = sections,
            computers = computers.await(),
            usage = usage.await().orEmpty(),
            updates = images.filter { it.image in outdated }.map { it.name }
        )
    }

    /** One part that Nestor cannot give must not hide the others. */
    private suspend fun <T> ifAllowed(allowed: Boolean, ask: suspend () -> T): T? {
        if (!allowed) return null
        return try {
            ask()
        } catch (error: NestorError.Refused) {
            Log.w(TAG, "Nestor refused a part of what was asked: ${error.status}")
            null
        }
    }

    private suspend fun reaching(link: Link, ask: suspend () -> Unit) {
        try {
            ask()
        } catch (error: NestorError.Unlinked) {
            if (current.value.link == link) forget(removed = true)
        } catch (error: NestorError) {
            change(link) { it.copy(trouble = error) }
        }
    }

    private suspend fun forget(removed: Boolean) {
        current.value = NestorState(removed = removed)
        saving.withLock {
            withContext(Dispatchers.IO) {
                vault.empty()
                listOf(SNAPSHOT, JOURNAL, WAITING).forEach { File(context.filesDir, it).delete() }
            }
        }
    }

    private suspend fun save() = saving.withLock {
        val state = current.value
        if (state.link == null) return@withLock
        withContext(Dispatchers.IO) {
            state.snapshot?.let { write(SNAPSHOT, Snapshot.serializer(), it) }
            write(JOURNAL, Journal.serializer(), state.journal)
            write(WAITING, WAITING_TYPE, state.waiting)
        }
    }

    private fun <T> read(name: String, type: KSerializer<T>): T? = try {
        File(context.filesDir, name).takeIf { it.exists() }?.let { json.decodeFromString(type, it.readText()) }
    } catch (error: SerializationException) {
        Log.w(TAG, "$name is not readable any more", error)
        null
    } catch (error: IOException) {
        Log.w(TAG, "$name cannot be read", error)
        null
    }

    private fun <T> write(name: String, type: KSerializer<T>, value: T) {
        val draft = File(context.filesDir, "$name.new")
        try {
            draft.writeText(json.encodeToString(type, value))
            draft.renameTo(File(context.filesDir, name))
        } catch (error: IOException) {
            Log.w(TAG, "$name cannot be written", error)
        }
    }

    private companion object {
        const val TAG = "Nestor"
        const val SNAPSHOT = "snapshot.json"
        const val JOURNAL = "journal.json"
        const val WAITING = "waiting.json"
        val WAITING_TYPE = MapSerializer(String.serializer(), Waiting.serializer())
    }
}
