package com.fanixstudio.nestor

import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.animation.Crossfade
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Surface
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalView
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.fanixstudio.nestor.ui.MainModel
import com.fanixstudio.nestor.ui.MainScreen
import com.fanixstudio.nestor.ui.link.LinkFlow
import com.fanixstudio.nestor.ui.link.LinkModel
import com.fanixstudio.nestor.ui.link.invitation
import com.fanixstudio.nestor.ui.theme.NestorTheme
import com.fanixstudio.nestor.ui.theme.isDark

enum class Tab { HOME, COMPUTERS, ALERTS }

class MainActivity : ComponentActivity() {
    private val main by viewModels<MainModel>()
    private val linking by viewModels<LinkModel>()

    override fun onCreate(savedInstanceState: Bundle?) {
        installSplashScreen()
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (savedInstanceState == null) follow(intent)
        val app = application as NestorApp
        setContent {
            val choices by app.preferences.choices.collectAsStateWithLifecycle()
            val nestor by app.nestor.state.collectAsStateWithLifecycle()
            val link by linking.state.collectAsStateWithLifecycle()
            val dark = isDark(choices.appearance)
            LaunchedEffect(dark, LocalView.current) {
                val bars = SystemBarStyle.auto(Color.TRANSPARENT, Color.TRANSPARENT) { dark }
                enableEdgeToEdge(bars, bars)
            }
            NestorTheme(dark) {
                Surface(Modifier.fillMaxSize()) {
                    Crossfade(nestor.link == null || link.step != null, label = "screen") { toLink ->
                        if (toLink) {
                            LinkFlow(linking, link, nestor, onFarewellSeen = app.nestor::acceptFarewell, onDone = { linking.show(null) })
                        } else {
                            MainScreen(main, nestor, choices)
                        }
                    }
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        follow(intent)
    }

    private fun follow(intent: Intent) {
        // Opened again from the recent apps: what led here the first time is old.
        if (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0) return
        invitation(intent.data)?.let(linking::invited)
        Tab.entries.find { it.name == intent.getStringExtra(TAB) }?.let(main::show)
    }

    companion object {
        private const val TAB = "tab"

        fun open(context: Context, tab: Tab): Intent = Intent(
            Intent.ACTION_MAIN,
            null,
            context,
            MainActivity::class.java
        ).putExtra(TAB, tab.name).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
    }
}
