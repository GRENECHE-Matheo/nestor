package com.fanixstudio.nestor.ui

import androidx.activity.compose.BackHandler
import androidx.annotation.DrawableRes
import androidx.annotation.StringRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.calculateEndPadding
import androidx.compose.foundation.layout.calculateStartPadding
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationRail
import androidx.compose.material3.NavigationRailItem
import androidx.compose.material3.Snackbar
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.repeatOnLifecycle
import com.fanixstudio.nestor.Choices
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.ui.theme.LocalDark

private class Place(@StringRes val name: Int, @DrawableRes val icon: Int, @DrawableRes val filled: Int)

private val PLACES =
    mapOf(
        Tab.HOME to Place(R.string.tab_home, R.drawable.ic_home, R.drawable.ic_home_filled),
        Tab.COMPUTERS to Place(R.string.tab_computers, R.drawable.ic_computer, R.drawable.ic_computer_filled),
        Tab.ALERTS to Place(R.string.tab_alerts, R.drawable.ic_bell, R.drawable.ic_bell_filled)
    )

/** What the floating bar takes at the bottom of the pages. */
private val BarRoom = 100.dp

@Composable
fun MainScreen(model: MainModel, state: NestorState, choices: Choices) {
    val tab by model.tab.collectAsStateWithLifecycle()
    val settings by model.settings.collectAsStateWithLifecycle()
    val snackbar = remember { SnackbarHostState() }
    val lifecycle = LocalLifecycleOwner.current.lifecycle
    LaunchedEffect(Unit) { lifecycle.repeatOnLifecycle(Lifecycle.State.STARTED) { model.keepFresh() } }
    LaunchedEffect(Unit) { model.messages.collect { snackbar.showSnackbar(it) } }
    BackHandler(settings || tab != Tab.HOME) { if (settings) model.showSettings(false) else model.show(Tab.HOME) }

    val wide = with(LocalDensity.current) { LocalWindowInfo.current.containerSize.width.toDp() } >= 600.dp
    val bar = !settings && !wide
    val edges = WindowInsets.safeDrawing.asPaddingValues()
    val side = LocalLayoutDirection.current
    // The pages go under the status bar and under the floating bar: this is the room to leave at their ends.
    val room =
        PaddingValues(
            start = 16.dp + if (wide) 0.dp else edges.calculateStartPadding(side),
            top = edges.calculateTopPadding() + 12.dp,
            end = 16.dp + edges.calculateEndPadding(side),
            bottom = edges.calculateBottomPadding() + if (bar) BarRoom else 24.dp
        )
    Box(Modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
        Row(Modifier.fillMaxSize()) {
            if (!settings && wide) {
                NavigationRail(
                    containerColor = Color.Transparent,
                    windowInsets = WindowInsets.safeDrawing.only(WindowInsetsSides.Vertical + WindowInsetsSides.Start)
                ) {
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
                        Tab.HOME -> HomeScreen(model, state, room) { model.showSettings(true) }
                        Tab.COMPUTERS -> ComputersScreen(model, state, choices.fingerprint, room)
                        Tab.ALERTS -> AlertsScreen(model, state, room)
                        null -> SettingsScreen(model, state, choices, room) { model.showSettings(false) }
                    }
                }
            }
        }
        Fade(edges.calculateTopPadding() + 8.dp, down = true, Modifier.align(Alignment.TopCenter))
        Fade(edges.calculateBottomPadding() + if (bar) 64.dp else 8.dp, down = false, Modifier.align(Alignment.BottomCenter))
        Column(
            Modifier.align(Alignment.BottomCenter).windowInsetsPadding(WindowInsets.safeDrawing).padding(bottom = 12.dp),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            SnackbarHost(snackbar) { told ->
                Snackbar(
                    Modifier.widthIn(max = ColumnWidth).padding(horizontal = 16.dp, vertical = 12.dp),
                    shape = MaterialTheme.shapes.medium
                ) {
                    Text(told.visuals.message, maxLines = 4, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
                }
            }
            if (bar) FloatingBar(tab, state.journal.unread, model::show)
        }
    }
}

/** What goes under the system bars fades out instead of being cut. */
@Composable
private fun Fade(height: Dp, down: Boolean, modifier: Modifier) {
    val page = MaterialTheme.colorScheme.background
    val colors = listOf(page, page.copy(alpha = .9f), page.copy(alpha = 0f))
    Box(modifier.fillMaxWidth().height(height).background(Brush.verticalGradient(if (down) colors else colors.reversed())))
}

/** The places of the app, in reach of the thumb. Only the one shown has its name written. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun FloatingBar(tab: Tab, unread: Int, onPick: (Tab) -> Unit) {
    val colors = MaterialTheme.colorScheme
    val motion = MaterialTheme.motionScheme
    Surface(
        shape = CircleShape,
        color = if (LocalDark.current) colors.surfaceContainerHighest else colors.surfaceBright,
        shadowElevation = 6.dp
    ) {
        Row(Modifier.padding(6.dp).selectableGroup(), Arrangement.spacedBy(2.dp)) {
            for ((to, place) in PLACES) {
                val selected = tab == to
                val back by animateColorAsState(
                    if (selected) colors.primary else Color.Transparent,
                    motion.fastEffectsSpec(),
                    label = "place"
                )
                val name = stringResource(place.name)
                CompositionLocalProvider(LocalContentColor provides if (selected) colors.onPrimary else colors.onSurfaceVariant) {
                    Row(
                        Modifier
                            .clip(CircleShape)
                            .drawBehind { drawRect(back) }
                            .selectable(selected, role = Role.Tab) { onPick(to) }
                            .semantics(mergeDescendants = true) { if (!selected) contentDescription = name }
                            .heightIn(min = 52.dp)
                            .padding(horizontal = 20.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        PlaceIcon(place, selected, to, unread)
                        AnimatedVisibility(
                            selected,
                            enter = expandHorizontally(motion.fastSpatialSpec()) + fadeIn(motion.fastEffectsSpec()),
                            exit = shrinkHorizontally(motion.fastSpatialSpec()) + fadeOut(motion.fastEffectsSpec())
                        ) {
                            Text(
                                name,
                                Modifier.padding(start = 8.dp),
                                maxLines = 1,
                                softWrap = false,
                                style = MaterialTheme.typography.labelLarge
                            )
                        }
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
