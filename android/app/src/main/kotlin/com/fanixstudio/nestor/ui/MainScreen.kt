package com.fanixstudio.nestor.ui

import androidx.activity.compose.BackHandler
import androidx.annotation.DrawableRes
import androidx.annotation.StringRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.fanixstudio.nestor.Choices
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab

private class Place(@StringRes val name: Int, @DrawableRes val icon: Int, @DrawableRes val filled: Int)

private val PLACES =
    mapOf(
        Tab.HOME to Place(R.string.tab_home, R.drawable.ic_home, R.drawable.ic_home_filled),
        Tab.COMPUTERS to Place(R.string.tab_computers, R.drawable.ic_computer, R.drawable.ic_computer_filled),
        Tab.ALERTS to Place(R.string.tab_alerts, R.drawable.ic_bell, R.drawable.ic_bell_filled)
    )

@Composable
fun MainScreen(model: MainModel, state: NestorState, choices: Choices) {
    val tab by model.tab.collectAsStateWithLifecycle()
    var settings by rememberSaveable { mutableStateOf(false) }
    val snackbar = remember { SnackbarHostState() }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(Unit) { lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { model.keepFresh() } }
    LaunchedEffect(Unit) { model.messages.collect { snackbar.showSnackbar(it) } }
    // A notification or a shortcut leads to its page, even from the settings.
    LaunchedEffect(tab) { settings = false }
    BackHandler(settings || tab != Tab.HOME) { if (settings) settings = false else model.show(Tab.HOME) }

    val wide = with(LocalDensity.current) { LocalWindowInfo.current.containerSize.width.toDp() } >= 600.dp
    Scaffold(
        bottomBar = {
            if (!settings && !wide) {
                NavigationBar {
                    for ((to, place) in PLACES) {
                        NavigationBarItem(tab == to, {
                            model.show(to)
                        }, { PlaceIcon(place, tab == to, to, state.journal.unread) }, label = { Text(stringResource(place.name)) })
                    }
                }
            }
        },
        snackbarHost = { SnackbarHost(snackbar) },
        contentWindowInsets = WindowInsets.safeDrawing
    ) { around ->
        Row(Modifier.fillMaxSize().padding(around).consumeWindowInsets(around)) {
            if (!settings && wide) {
                NavigationRail(windowInsets = WindowInsets.safeDrawing.only(WindowInsetsSides.Vertical)) {
                    Spacer(Modifier.weight(1f))
                    for ((to, place) in PLACES) {
                        NavigationRailItem(tab == to, {
                            model.show(to)
                        }, { PlaceIcon(place, tab == to, to, state.journal.unread) }, label = { Text(stringResource(place.name)) })
                    }
                    Spacer(Modifier.weight(1f))
                }
            }
            AnimatedContent(if (settings) null else tab, Modifier.weight(1f), label = "tab") {
                Box(Modifier.fillMaxSize(), Alignment.TopCenter) {
                    when (it) {
                        Tab.HOME -> HomeScreen(model, state) { settings = true }
                        Tab.COMPUTERS -> ComputersScreen(model, state, choices.fingerprint)
                        Tab.ALERTS -> AlertsScreen(model, state)
                        null -> SettingsScreen(model, state, choices) { settings = false }
                    }
                }
            }
        }
    }
}

@Composable
private fun PlaceIcon(place: Place, selected: Boolean, tab: Tab, unread: Int) {
    BadgedBox({ if (tab == Tab.ALERTS && unread > 0) Badge { Text("$unread") } }) {
        Icon(painterResource(if (selected) place.filled else place.icon), null)
    }
}
