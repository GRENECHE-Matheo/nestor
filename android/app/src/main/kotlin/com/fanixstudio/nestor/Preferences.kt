package com.fanixstudio.nestor

import android.content.Context
import androidx.core.content.edit
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

enum class Appearance { AUTO, LIGHT, DARK }

data class Choices(val alerts: Boolean = true, val fingerprint: Boolean = false, val appearance: Appearance = Appearance.AUTO)

/** What the person chose in the settings of the app. */
class Preferences(context: Context) {
    private val file = context.getSharedPreferences("choices", Context.MODE_PRIVATE)
    private val current =
        MutableStateFlow(
            Choices(
                alerts = file.getBoolean("alerts", true),
                fingerprint = file.getBoolean("fingerprint", false),
                appearance = Appearance.entries.find { it.name == file.getString("appearance", null) } ?: Appearance.AUTO,
            ),
        )
    val choices: StateFlow<Choices> = current.asStateFlow()

    fun change(next: Choices) {
        current.value = next
        file.edit {
            putBoolean("alerts", next.alerts)
            putBoolean("fingerprint", next.fingerprint)
            putString("appearance", next.appearance.name)
        }
    }
}
