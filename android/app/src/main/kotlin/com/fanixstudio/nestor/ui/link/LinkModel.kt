package com.fanixstudio.nestor.ui.link

import android.app.Application
import android.net.ConnectivityManager
import android.os.Build
import android.provider.Settings
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.fanixstudio.nestor.NestorApp
import com.fanixstudio.nestor.server.Discovery
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.server.serverAddress
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.HttpUrl

enum class LinkStep { WELCOME, SCAN, TYPE, CONFIRM, DONE }

data class LinkState(
    /** Null once the phone is linked and the person moved on. */
    val step: LinkStep? = null,
    val searching: Boolean = false,
    val found: List<HttpUrl> = emptyList(),
    val invitation: Invitation? = null,
    val busy: Boolean = false,
    val error: NestorError? = null,
    val badAddress: Boolean = false,
)

class LinkModel(application: Application) : AndroidViewModel(application) {
    private val nestor = (application as NestorApp).nestor
    private val discovery = Discovery(application.getSystemService(ConnectivityManager::class.java))
    private val current = MutableStateFlow(LinkState())
    val state = current.asStateFlow()

    fun search() {
        if (current.value.searching) return
        current.update { it.copy(searching = true) }
        viewModelScope.launch {
            val found = discovery.find()
            current.update { it.copy(searching = false, found = found) }
        }
    }

    fun show(step: LinkStep?) = current.update { it.copy(step = step, error = null, badAddress = false) }

    /** A link opened from outside the app is only followed once the person said yes. */
    fun invited(invitation: Invitation) = current.update { it.copy(step = LinkStep.CONFIRM, invitation = invitation, error = null) }

    fun linkTyped(address: String, code: String) {
        val server = serverAddress(address)
        if (server == null) {
            current.update { it.copy(badAddress = true, error = null) }
        } else {
            link(Invitation(server, cleanCode(code)))
        }
    }

    fun link(invitation: Invitation) {
        if (current.value.busy) return
        current.update { it.copy(busy = true, error = null, badAddress = false) }
        viewModelScope.launch {
            try {
                nestor.link(invitation.address, invitation.code, phoneName())
                current.update { LinkState(step = LinkStep.DONE) }
            } catch (error: NestorError) {
                current.update { it.copy(busy = false, error = error) }
            }
        }
    }

    /** The name Nestor shows in the list of linked phones. */
    private fun phoneName(): String {
        val given = Settings.Global.getString(getApplication<Application>().contentResolver, Settings.Global.DEVICE_NAME)
        return given?.trim()?.ifEmpty { null }?.take(NAME_LENGTH) ?: "${Build.MANUFACTURER} ${Build.MODEL}".take(NAME_LENGTH)
    }

    private companion object {
        const val NAME_LENGTH = 60
    }
}
