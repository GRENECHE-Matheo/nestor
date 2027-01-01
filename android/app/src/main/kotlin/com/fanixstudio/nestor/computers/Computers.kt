package com.fanixstudio.nestor.computers

import com.fanixstudio.nestor.server.Computer
import kotlinx.serialization.Serializable

enum class ComputerStatus { ON, OFF, UNKNOWN, WAKING, STOPPING, RESTARTING, NO_ANSWER }

/** What was asked of a PC, until it shows. */
@Serializable
data class Waiting(val kind: Kind, val since: Long, val wentOff: Boolean = false) {
    /** Something is about to change: worth asking often. */
    val moving get() = kind != Kind.NO_ANSWER

    @Serializable
    enum class Kind { WAKING, STOPPING, RESTARTING, NO_ANSWER }
}

private const val WAKE_WINDOW = 120_000L
private const val STOP_WINDOW = 60_000L
private const val RESTART_WINDOW = 240_000L

/** How long a PC that restarts may take before it looks off. */
private const val RESTART_BLINK = 60_000L

/** Ends what has happened, or what took too long. */
fun settle(waiting: Map<String, Waiting>, computers: List<Computer>, now: Long): Map<String, Waiting> =
    waiting.mapNotNull { (id, asked) -> computers.find { it.id == id }?.let { next(asked, it, now) }?.let { id to it } }.toMap()

private fun next(asked: Waiting, computer: Computer, now: Long): Waiting? {
    val age = now - asked.since
    return when (asked.kind) {
        Waiting.Kind.WAKING ->
            when {
                computer.online == true -> null
                age < WAKE_WINDOW -> asked
                // Without an address, nobody can tell whether it started.
                computer.online == null -> null
                else -> asked.copy(kind = Waiting.Kind.NO_ANSWER)
            }
        Waiting.Kind.NO_ANSWER -> asked.takeIf { computer.online != true }
        Waiting.Kind.STOPPING -> asked.takeIf { computer.online == true && age < STOP_WINDOW }
        Waiting.Kind.RESTARTING ->
            when {
                age > RESTART_WINDOW -> null
                computer.online != true -> asked.copy(wentOff = true)
                asked.wentOff || age > RESTART_BLINK -> null
                else -> asked
            }
    }
}

/** What a PC can be asked right now. */
fun ComputerStatus.canWake() = this == ComputerStatus.OFF || this == ComputerStatus.UNKNOWN || this == ComputerStatus.NO_ANSWER

fun statusOf(computer: Computer, asked: Waiting?): ComputerStatus =
    when (asked?.kind) {
        Waiting.Kind.WAKING -> ComputerStatus.WAKING
        Waiting.Kind.STOPPING -> ComputerStatus.STOPPING
        Waiting.Kind.RESTARTING -> ComputerStatus.RESTARTING
        Waiting.Kind.NO_ANSWER -> ComputerStatus.NO_ANSWER
        null ->
            when (computer.online) {
                true -> ComputerStatus.ON
                false -> ComputerStatus.OFF
                null -> ComputerStatus.UNKNOWN
            }
    }
