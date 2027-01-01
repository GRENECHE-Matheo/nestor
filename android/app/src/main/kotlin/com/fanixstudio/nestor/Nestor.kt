package com.fanixstudio.nestor

import android.content.Context
import android.net.ConnectivityManager
import android.util.Log
import com.fanixstudio.nestor.apps.AppSection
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
import com.fanixstudio.nestor.server.PhoneAccess
import com.fanixstudio.nestor.server.Vault
import com.fanixstudio.nestor.watch.Event
import com.fanixstudio.nestor.watch.Journal
import com.fanixstudio.nestor.watch.Snapshot
import com.fanixstudio.nestor.watch.followComputers
import java.io.File
import java.io.IOException
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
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

/** Why the phone is not linked any more, for the next screen to say. */
enum class Farewell {
    /** Nestor removed it. */
    REMOVED,

    /** It was unlinked here while Nestor did not answer: Nestor still knows it. */
    UNTOLD
}

data class NestorState(
    /** Null until the phone is linked. */
    val link: Link? = null,
    val snapshot: Snapshot? = null,
    val journal: Journal = Journal(),
    /** What was just asked of a PC and is not visible yet, by PC. */
    val waiting: Map<String, Waiting> = emptyMap(),
    /** Why the last exchange failed; null when Nestor answers. */
    val trouble: NestorError? = null,
    val farewell: Farewell? = null
) {
    fun may(permission: String) = snapshot?.permissions?.contains(permission) == true
}

/** The one place that knows the server, shared by the screens, the widget and the background check. */
class Nestor(private val context: Context) {
    private val client = NestorClient(context.getSystemService(ConnectivityManager::class.java))
    private val vault = Vault(context)
    private val asking = Mutex()
    private val saving = Mutex()
    private val farewellFile = File(context.filesDir, FAREWELL)
    private val json = Json {
        ignoreUnknownKeys = true
        coerceInputValues = true
    }

    private val current =
        MutableStateFlow(
            vault.open().let { link ->
                if (link == null) {
                    NestorState(farewell = lastFarewell())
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
        withContext(NonCancellable) {
            saving.withLock {
                withContext(Dispatchers.IO) {
                    erase()
                    vault.keep(link)
                }
                current.value = NestorState(link = link)
            }
        }
        refresh()
    }

    /** Forgets Nestor at once, then asks it to forget this phone. */
    suspend fun unlink() {
        val link = current.value.link ?: return
        // Written first: if the app is closed meanwhile, its next opening says that Nestor still knows the phone.
        forget(link, shown = null, kept = Farewell.UNTOLD)
        val told =
            try {
                client.unlink(link)
                true
            } catch (error: NestorError) {
                error is NestorError.Unlinked
            }
        if (told) {
            farewellFile.delete()
        } else {
            current.update { if (it.link == null) it.copy(farewell = Farewell.UNTOLD) else it }
        }
    }

    /** Reads everything again. Returns what is new, for the notifications. */
    suspend fun refresh(): List<Event> = asking.withLock {
        val link = current.value.link ?: return emptyList()
        var fresh = emptyList<Event>()
        reaching(link) {
            val snapshot = look(link, current.value.snapshot)
            // What is new is only given once: not to be cut between here and the notification.
            withContext(NonCancellable) {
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

    /** Once the person read why the phone is not linked any more. */
    fun acceptFarewell() {
        farewellFile.delete()
        current.update { it.copy(farewell = null) }
    }

    private suspend fun ask(computer: Computer, kind: Waiting.Kind, order: suspend (Link) -> Unit) {
        val link = current.value.link ?: throw NestorError.Unlinked()
        try {
            order(link)
        } catch (error: NestorError) {
            val why = understood(link, error)
            if (why is NestorError.Unreachable) change(link) { it.copy(trouble = why) }
            throw why
        }
        change(link) { it.copy(waiting = it.waiting + (computer.id to Waiting(kind, System.currentTimeMillis())), trouble = null) }
        save()
        // Even if the person leaves the app, the widget shows what happens.
        followComputers(context)
    }

    /** An answer that comes back after the phone was unlinked is dropped. */
    private fun change(link: Link, next: (NestorState) -> NestorState) = current.update { if (it.link == link) next(it) else it }

    private suspend fun look(link: Link, before: Snapshot?): Snapshot = coroutineScope {
        val access = client.access(link)
        val sections = async { part(access.may(Permission.SEE_APPS), before?.sections) { sections(link, access) } }
        val usage = async { part(true, before?.usage) { client.usageAlerts(link) } }
        val computers = async { part(access.may(Permission.SEE_COMPUTERS), before?.computers) { client.computers(link) } }
        val images = sections.await().orEmpty().flatMap { it.apps }.filter { it.image.isNotEmpty() }
        val updates = part(access.may(Permission.SEE_UPDATES), before?.updates) {
            val outdated = client.imagesToUpdate(link, images.mapTo(sortedSetOf()) { it.image })
            images.filter { it.image in outdated }.map { it.name }
        }
        Snapshot(
            at = System.currentTimeMillis(),
            owner = access.owner,
            permissions = access.permissions,
            sections = sections.await(),
            computers = computers.await(),
            usage = usage.await().orEmpty(),
            updates = updates.orEmpty()
        )
    }

    private suspend fun sections(link: Link, access: PhoneAccess): List<AppSection> = coroutineScope {
        val organized = access.may(Permission.SEE_PROJECTS)
        val containers = async { client.containers(link) }
        val projects = async { if (organized) client.projects(link) else emptyList() }
        val groups = async { part(organized, null) { client.groups(link) }.orEmpty() }
        val archived = projects.await().filter { it.isArchived }.mapTo(mutableSetOf()) { it.composeProjectName.ifEmpty { it.name } }
        arrange(
            containers.await(),
            archived,
            groups.await(),
            access.home ?: HomeBoard(),
            Place(link.address, client.throughPrivateAddress)
        )
    }

    /** One part that Nestor cannot give does not hide the others: [before] stays, unless this phone may no longer see it. */
    private suspend fun <T> part(allowed: Boolean, before: T?, ask: suspend () -> T): T? {
        if (!allowed) return null
        return try {
            ask()
        } catch (error: NestorError.Refused) {
            Log.w(TAG, "Nestor refused a part of what was asked: ${error.status}")
            before.takeIf { error.status != FORBIDDEN }
        }
    }

    private suspend fun reaching(link: Link, ask: suspend () -> Unit) {
        try {
            ask()
        } catch (error: NestorError) {
            val why = understood(link, error)
            // Without news, a PC does not start for ever.
            change(link) {
                it.copy(trouble = why, waiting = settle(it.waiting, it.snapshot?.computers.orEmpty(), System.currentTimeMillis()))
            }
            save()
        }
    }

    /** What [error] means. A phone that Nestor no longer knows forgets it. */
    private suspend fun understood(link: Link, error: NestorError): NestorError {
        if (error !is NestorError.Unlinked) return error
        if (!isGone(link)) return NestorError.Unreachable(error)
        forget(link, shown = Farewell.REMOVED, kept = Farewell.REMOVED)
        return error
    }

    /** A server in trouble, or something else at its address, may refuse the key too: only believed when Nestor insists. */
    private suspend fun isGone(link: Link): Boolean {
        repeat(2) {
            delay(3.seconds)
            if (!client.isNestor(link.address)) return false
            try {
                client.access(link)
                return false
            } catch (_: NestorError.Unlinked) {
                // Asked again, then.
            } catch (_: NestorError) {
                return false
            }
        }
        return true
    }

    /** Erases [link], unless the phone was linked again meanwhile. Never halfway: the background check stops with the link. */
    private suspend fun forget(link: Link, shown: Farewell?, kept: Farewell) = withContext(NonCancellable) {
        saving.withLock {
            if (current.value.link != link) return@withLock
            current.value = NestorState(farewell = shown)
            withContext(Dispatchers.IO) {
                vault.empty()
                erase()
                write(farewellFile, kept.name)
            }
        }
    }

    private fun erase() = listOf(SNAPSHOT, JOURNAL, WAITING, FAREWELL).forEach { File(context.filesDir, it).delete() }

    private fun lastFarewell(): Farewell? = try {
        farewellFile.takeIf { it.exists() }?.readText()?.let { name -> Farewell.entries.find { it.name == name } }
    } catch (error: IOException) {
        Log.w(TAG, "$FAREWELL cannot be read", error)
        null
    }

    private suspend fun save() = saving.withLock {
        val state = current.value
        if (state.link == null) return@withLock
        withContext(Dispatchers.IO) {
            state.snapshot?.let { write(File(context.filesDir, SNAPSHOT), json.encodeToString(Snapshot.serializer(), it)) }
            write(File(context.filesDir, JOURNAL), json.encodeToString(Journal.serializer(), state.journal))
            write(File(context.filesDir, WAITING), json.encodeToString(WAITING_TYPE, state.waiting))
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

    private fun write(file: File, text: String) {
        val draft = File(file.path + ".new")
        try {
            draft.writeText(text)
            draft.renameTo(file)
        } catch (error: IOException) {
            Log.w(TAG, "${file.name} cannot be written", error)
        }
    }

    private companion object {
        const val TAG = "Nestor"
        const val SNAPSHOT = "snapshot.json"
        const val JOURNAL = "journal.json"
        const val WAITING = "waiting.json"
        const val FAREWELL = "farewell"
        const val FORBIDDEN = 403
        val WAITING_TYPE = MapSerializer(String.serializer(), Waiting.serializer())
    }
}
