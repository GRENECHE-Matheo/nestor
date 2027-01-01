package com.fanixstudio.nestor

import android.app.LocaleManager
import android.content.Context
import android.content.res.Configuration
import android.os.Build

/**
 * The texts in the language the person chose for this app in the settings of the phone. Without a screen open, Android
 * goes back to the language of the phone, so the notifications, the widget and the shortcuts ask for it.
 */
fun Context.inChosenLanguage(): Context {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return this
    val chosen = getSystemService(LocaleManager::class.java).applicationLocales
    if (chosen.isEmpty) return this
    return createConfigurationContext(Configuration(resources.configuration).apply { setLocales(chosen) })
}
