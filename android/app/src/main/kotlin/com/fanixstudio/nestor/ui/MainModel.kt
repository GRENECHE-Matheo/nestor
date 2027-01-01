package com.fanixstudio.nestor.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.fanixstudio.nestor.Choices
import com.fanixstudio.nestor.NestorApp
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.inChosenLanguage
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.ComputerOrder
import com.fanixstudio.nestor.server.NestorError
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.launch

class MainModel(application: Application) : AndroidViewModel(application) {
    private val app = application as NestorApp
    private val nestor = app.nestor
    val icons = app.icons.names

    private val currentTab = MutableStateFlow(Tab.HOME)
    val tab = currentTab.asStateFlow()

    private val inSettings = MutableStateFlow(false)
    val settings = inSettings.asStateFlow()

    private val pulled = MutableStateFlow(false)
    val refreshing = pulled.asStateFlow()

    private val said = Channel<String>(Channel.BUFFERED)
    val messages = said.receiveAsFlow()

    /** PCs whose button was just pressed, until Nestor answers. */
    private val pressed = MutableStateFlow(emptySet<String>())
    val busy = pressed.asStateFlow()

    init {
        viewModelScope.launch { app.icons.load() }
    }

    /** A notification or a shortcut leads to its page, even from the settings. */
    fun show(tab: Tab) {
        inSettings.value = false
        currentTab.value = tab
    }

    fun showSettings(shown: Boolean) {
        inSettings.value = shown
    }

    /** Keeps what is on the screen true, for as long as it is on the screen. */
    suspend fun keepFresh() {
        while (true) {
            nestor.refresh()
            repeat(CHECKS_BETWEEN_REFRESHES) {
                delay(3.seconds)
                if (nestor.state.value.waiting.values.any { it.moving }) nestor.refreshComputers()
            }
        }
    }

    fun refresh() {
        viewModelScope.launch {
            pulled.value = true
            nestor.refresh()
            pulled.value = false
        }
    }

    fun wake(computer: Computer) = ask(computer) { nestor.wake(computer) }

    fun order(computer: Computer, order: ComputerOrder) = ask(computer) { nestor.order(computer, order) }

    private fun ask(computer: Computer, order: suspend () -> Unit) {
        if (computer.id in pressed.value) return
        pressed.value += computer.id
        viewModelScope.launch {
            try {
                order()
            } catch (error: NestorError) {
                say(error.sentence(app.inChosenLanguage().resources))
            } finally {
                pressed.value -= computer.id
            }
        }
    }

    fun readAlerts() {
        viewModelScope.launch { nestor.readEvents() }
        app.notifications.clear()
    }

    fun change(choices: Choices) = app.preferences.change(choices)

    fun notificationsAllowed() = app.notifications.allowed()

    /** Goes on even if the app is closed meanwhile. */
    fun unlink() {
        inSettings.value = false
        app.scope.launch { nestor.unlink() }
    }

    fun say(message: String) {
        said.trySend(message)
    }

    private companion object {
        const val CHECKS_BETWEEN_REFRESHES = 7
    }
}
