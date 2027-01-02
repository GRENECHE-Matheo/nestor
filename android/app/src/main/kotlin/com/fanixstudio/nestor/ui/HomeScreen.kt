package com.fanixstudio.nestor.ui

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.Intent
import android.text.format.DateUtils
import androidx.annotation.StringRes
import androidx.compose.animation.animateColorAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.FilledIconButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.PullToRefreshDefaults
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.material3.toShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.core.net.toUri
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.apps.App
import com.fanixstudio.nestor.apps.AppState
import com.fanixstudio.nestor.apps.GAMES_SECTION
import com.fanixstudio.nestor.apps.IconNames
import com.fanixstudio.nestor.computers.ComputerStatus
import com.fanixstudio.nestor.computers.canWake
import com.fanixstudio.nestor.computers.statusOf
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.ui.nestor.Nestor
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.theme.Ink
import com.fanixstudio.nestor.ui.theme.LocalDark
import com.fanixstudio.nestor.ui.theme.LocalInks
import java.time.LocalTime
import kotlinx.coroutines.launch

private const val COMPUTERS_ON_HOME = 4

/** The name of the very first account of Nestor, which nobody chose. */
private const val UNNAMED = "Nestor Admin"

@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun HomeScreen(model: MainModel, state: NestorState, room: PaddingValues, onSettings: () -> Unit) {
    val refreshing by model.refreshing.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()
    val icons by model.icons.collectAsStateWithLifecycle()
    var shown by remember { mutableStateOf<String?>(null) }
    val context = LocalContext.current
    val resources = LocalResources.current
    val pull = rememberPullToRefreshState()
    val snapshot = state.snapshot

    fun open(address: String) {
        try {
            context.startActivity(Intent(Intent.ACTION_VIEW, address.toUri()))
        } catch (_: ActivityNotFoundException) {
            model.say(resources.getString(R.string.nothing_opens))
        }
    }
    PullToRefreshBox(
        refreshing,
        model::refresh,
        state = pull,
        indicator = {
            PullToRefreshDefaults.LoadingIndicator(
                pull,
                refreshing,
                Modifier.align(Alignment.TopCenter).padding(top = room.calculateTopPadding())
            )
        }
    ) {
        LazyVerticalGrid(
            GridCells.Adaptive(74.dp),
            Modifier.widthIn(max = 720.dp).fillMaxSize(),
            contentPadding = room
        ) {
            whole("greeting") { Greeting(snapshot?.owner.orEmpty(), onSettings) }
            whole("state") { Hero(state, model::refresh) { model.show(Tab.ALERTS) } }
            if (state.may(Permission.SEE_COMPUTERS)) {
                val computers = snapshot?.computers.orEmpty().take(COMPUTERS_ON_HOME)
                if (computers.isNotEmpty()) {
                    whole("computers title") { SectionTitle(stringResource(R.string.tab_computers)) }
                    whole("computers") { ComputerTiles(state, computers, busy, model) }
                }
            }
            val sections = snapshot?.sections
            if (snapshot != null && sections == null) whole("hidden") { Quiet(stringResource(R.string.not_allowed_apps)) }
            if (sections != null && sections.isEmpty()) whole("none") { Quiet(stringResource(R.string.no_apps_yet)) }
            for (section in sections.orEmpty()) {
                whole("section:${section.id}") {
                    SectionTitle(section.name ?: stringResource(if (section.id == GAMES_SECTION) R.string.games else R.string.your_apps))
                }
                items(section.apps, { it.id }) { app ->
                    val link = app.url
                    AppTile(app, icons, onDetails = { shown = app.id }) {
                        if (link != null && (app.state == AppState.UP || app.state == AppState.LINK)) open(link) else shown = app.id
                    }
                }
            }
        }
    }
    snapshot?.sections.orEmpty().flatMap { it.apps }.find { it.id == shown }?.let { app ->
        AppSheet(app, icons, onOpen = ::open) { shown = null }
    }
}

private fun LazyGridScope.whole(key: String, content: @Composable () -> Unit) = item(key, { GridItemSpan(maxLineSpan) }) { content() }

@Composable
private fun Quiet(text: String) {
    Text(
        text,
        Modifier.padding(horizontal = 6.dp, vertical = 24.dp),
        MaterialTheme.colorScheme.onSurfaceVariant,
        style = MaterialTheme.typography.bodyLarge
    )
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun Greeting(owner: String, onSettings: () -> Unit) {
    val hello =
        when (LocalTime.now().hour) {
            in 5..11 -> R.string.good_morning
            in 12..17 -> R.string.good_afternoon
            else -> R.string.good_evening
        }
    val name = owner.takeIf { it != UNNAMED }?.trim()?.substringBefore(' ').orEmpty()
    Row(Modifier.fillMaxWidth().padding(start = 6.dp, bottom = 16.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(
            if (name.isEmpty()) stringResource(hello) else stringResource(R.string.hello_name, stringResource(hello), name),
            Modifier.weight(1f).semantics { heading() },
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            style = MaterialTheme.typography.headlineMedium
        )
        FilledTonalIconButton(
            onSettings,
            IconButtonDefaults.shapes(),
            Modifier.size(48.dp),
            colors = IconButtonDefaults.filledTonalIconButtonColors(
                MaterialTheme.colorScheme.surfaceBright,
                MaterialTheme.colorScheme.onSurface
            )
        ) { Icon(painterResource(R.drawable.ic_settings), stringResource(R.string.settings)) }
    }
}

/** The state of the house in one sentence, and the mood of Nestor. */
private class Mood(val pose: Pose, val title: String, val text: String, val alarming: Boolean = false)

@Composable
private fun moodOf(state: NestorState): Mood? {
    val snapshot = state.snapshot
    if (state.trouble != null) {
        val where = stringResource(if (state.link?.address?.isHttps == true) R.string.offline_away else R.string.offline_home)
        val since = snapshot?.takeIf { System.currentTimeMillis() - it.at >= DateUtils.MINUTE_IN_MILLIS }?.let {
            DateUtils.getRelativeTimeSpanString(
                it.at,
                System.currentTimeMillis(),
                DateUtils.MINUTE_IN_MILLIS
            ).toString().replaceFirstChar(Char::lowercase)
        }
        val seen = since?.let { " " + stringResource(R.string.last_seen_state, it) }.orEmpty()
        return Mood(Pose.SEARCH, stringResource(R.string.offline_title), where + seen)
    }
    if (snapshot == null) return null
    val apps = snapshot.apps
    val broken = apps.filter { it.broken }
    val stopped = apps.count { it.state == AppState.STOPPED }
    val running = apps.size - stopped
    val text =
        when {
            apps.isEmpty() -> ""
            stopped > 0 -> stringResource(R.string.apps_running_some, running, stopped)
            else -> pluralStringResource(R.plurals.apps_running, running, running)
        }
    if (broken.isEmpty()) return Mood(Pose.HAPPY, stringResource(R.string.all_good), text)
    val title =
        when {
            broken.size > 1 -> pluralStringResource(R.plurals.apps_with_problem, broken.size, broken.size)
            broken.single().state == AppState.STOPPED -> stringResource(R.string.app_stopped, broken.single().name)
            else -> stringResource(R.string.app_unhealthy, broken.single().name)
        }
    val others = running - broken.count { it.state == AppState.UNHEALTHY }
    return Mood(Pose.OOPS, title, if (others > 0) pluralStringResource(R.plurals.others_running, others, others) else "", alarming = true)
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun Hero(state: NestorState, onRetry: () -> Unit, onAlerts: () -> Unit) {
    val mood = moodOf(state)
    val colors = MaterialTheme.colorScheme
    val inks = LocalInks.current
    val ink =
        when {
            mood == null || state.trouble != null -> Ink(
                colors.surfaceBright,
                colors.onSurface,
                colors.onSurfaceVariant,
                colors.surfaceContainerHigh
            )

            mood.alarming -> inks.alarm

            else -> inks.calm
        }
    val back by animateColorAsState(ink.back, label = "mood")
    Box(Modifier.fillMaxWidth().clip(MaterialTheme.shapes.extraLarge).drawBehind { drawRect(back) }) {
        Box(
            Modifier.align(
                Alignment.BottomEnd
            ).offset(22.dp, 40.dp).size(180.dp).clip(MaterialShapes.Cookie9Sided.toShape()).background(ink.halo)
        )
        Column(Modifier.fillMaxWidth().padding(start = 24.dp, top = 22.dp)) {
            if (mood != null) {
                Text(
                    mood.title,
                    Modifier.padding(end = 24.dp).semantics { heading() },
                    ink.text,
                    style = MaterialTheme.typography.headlineLarge
                )
            }
            Row(Modifier.fillMaxWidth()) {
                Column(Modifier.weight(1f).padding(top = 6.dp, bottom = 22.dp), Arrangement.spacedBy(14.dp)) {
                    if (mood == null) LoadingIndicator(Modifier.size(56.dp))
                    if (!mood?.text.isNullOrEmpty()) Text(mood.text, color = ink.soft, style = MaterialTheme.typography.bodyLarge)
                    if (mood?.alarming == true) HeroButton(R.string.see_alerts, ink, onAlerts)
                    if (state.trouble != null) HeroButton(R.string.try_again, ink, onRetry)
                }
                Nestor(mood?.pose ?: Pose.SEARCH, 124.dp, Modifier.align(Alignment.Bottom).padding(end = 12.dp))
            }
        }
    }
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun HeroButton(@StringRes text: Int, ink: Ink, onClick: () -> Unit) {
    Button(
        onClick,
        ButtonDefaults.shapes(),
        Modifier.heightIn(min = 48.dp),
        colors = ButtonDefaults.buttonColors(ink.text, ink.back),
        contentPadding = PaddingValues(horizontal = 18.dp)
    ) { OneLine(stringResource(text), style = MaterialTheme.typography.labelLarge) }
}

/** Two by two like the quick settings of the phone; one left alone takes the whole line. */
@Composable
private fun ComputerTiles(state: NestorState, computers: List<Computer>, busy: Set<String>, model: MainModel) {
    BoxWithConstraints {
        val across = if (maxWidth >= 640.dp) 4 else 2
        // With a very large text, two tiles side by side have no room for the names.
        val rows = computers.chunked(if (maxWidth / LocalDensity.current.fontScale < 220.dp) 1 else across)
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            for (row in rows) {
                Row(Modifier.height(IntrinsicSize.Min), Arrangement.spacedBy(10.dp)) {
                    for (computer in row) {
                        ComputerTile(
                            computer,
                            statusOf(computer, state.waiting[computer.id]),
                            state.may(Permission.CONTROL_COMPUTERS),
                            computer.id in busy,
                            alone = row.size == 1,
                            Modifier.weight(1f).fillMaxHeight(),
                            onOpen = { model.show(Tab.COMPUTERS) },
                            onWake = { model.wake(computer) }
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun ComputerTile(
    computer: Computer,
    status: ComputerStatus,
    may: Boolean,
    busy: Boolean,
    alone: Boolean,
    modifier: Modifier,
    onOpen: () -> Unit,
    onWake: () -> Unit
) {
    val ink = computerInk(status)
    val back by animateColorAsState(ink.back, label = "on")
    val end: @Composable () -> Unit = {
        when {
            status.moving() -> LoadingIndicator(Modifier.size(48.dp))

            may && status.canWake() ->
                FilledIconButton(onWake, IconButtonDefaults.shapes(), Modifier.size(if (alone) 52.dp else 48.dp), enabled = !busy) {
                    Icon(painterResource(R.drawable.ic_power), stringResource(R.string.shortcut_wake, computer.name))
                }
        }
    }
    val names: @Composable (Modifier) -> Unit = {
        Column(it) {
            Text(
                computer.name,
                color = ink.text,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                style = MaterialTheme.typography.titleMedium
            )
            Text(
                stringResource(status.label()),
                color = ink.soft,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                style = MaterialTheme.typography.bodyMedium
            )
        }
    }
    val tile = modifier.clip(MaterialTheme.shapes.large).drawBehind {
        drawRect(back)
    }.clickable(role = Role.Button, onClick = onOpen).padding(14.dp)
    if (alone) {
        Row(tile, Arrangement.spacedBy(14.dp), Alignment.CenterVertically) {
            ComputerBadge(status, 44.dp)
            names(Modifier.weight(1f))
            end()
        }
    } else {
        Column(tile, Arrangement.SpaceBetween) {
            Row(Modifier.fillMaxWidth().heightIn(min = 48.dp), Arrangement.SpaceBetween, Alignment.CenterVertically) {
                ComputerBadge(status, 44.dp)
                end()
            }
            names(Modifier.padding(start = 2.dp, top = 14.dp))
        }
    }
}

@Composable
fun AppIcon(app: App, icons: IconNames, size: Dp = 64.dp, plate: Color = MaterialTheme.colorScheme.surfaceBright) {
    val image = icons.image(app.icons, LocalDark.current)
    var loaded by remember(image) { mutableStateOf(false) }
    Box(Modifier.size(size).clip(RoundedCornerShape(size * .36f)).background(plate), Alignment.Center) {
        if (!loaded) {
            Text(app.name.take(1).uppercase(), color = MaterialTheme.colorScheme.primary, style = MaterialTheme.typography.headlineMedium)
        }
        if (image != null) AsyncImage(image, null, Modifier.size(size * .62f), onSuccess = { loaded = true })
    }
}

@Composable
private fun AppTile(app: App, icons: IconNames, onDetails: () -> Unit, onClick: () -> Unit) {
    val feel = LocalHapticFeedback.current
    val said = stringResource(app.state.label())
    Column(
        Modifier
            .clip(MaterialTheme.shapes.medium)
            .combinedClickable(
                role = Role.Button,
                onLongClick = {
                    feel.performHapticFeedback(HapticFeedbackType.LongPress)
                    onDetails()
                },
                onClick = onClick
            ).semantics { stateDescription = said }
            .padding(vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Box {
            Box(Modifier.alpha(if (app.state == AppState.STOPPED) .5f else 1f)) { AppIcon(app, icons) }
            if (app.broken) ProblemBadge(Modifier.align(Alignment.TopEnd))
        }
        if (' ' in app.name) {
            Text(
                app.name,
                Modifier.padding(top = 8.dp),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                style = MaterialTheme.typography.labelMedium,
                textAlign = TextAlign.Center
            )
        } else {
            OneLine(app.name, Modifier.padding(top = 8.dp), style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Composable
private fun ProblemBadge(modifier: Modifier) {
    val colors = MaterialTheme.colorScheme
    Box(modifier.offset(7.dp, (-7).dp).size(24.dp).clip(CircleShape).background(colors.background).padding(2.dp), Alignment.Center) {
        Icon(painterResource(R.drawable.ic_error), null, Modifier.size(20.dp), colors.error)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AppSheet(app: App, icons: IconNames, onOpen: (String) -> Unit, onDismiss: () -> Unit) {
    val scope = rememberCoroutineScope()
    val clipboard = LocalClipboard.current
    var copied by remember { mutableStateOf(false) }
    ModalBottomSheet(onDismiss, containerColor = MaterialTheme.colorScheme.background) {
        Column(
            Modifier.fillMaxWidth().padding(start = 24.dp, end = 24.dp, bottom = 24.dp).navigationBarsPadding(),
            Arrangement.spacedBy(16.dp)
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
                AppIcon(app, icons)
                Column {
                    Text(app.name, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineSmall)
                    val bad = app.state == AppState.UNHEALTHY || app.state == AppState.STOPPED
                    Text(
                        stringResource(app.state.label()),
                        color = if (bad) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                        style = MaterialTheme.typography.bodyLarge
                    )
                }
            }
            val address = app.address
            val hint =
                when {
                    app.state == AppState.STOPPED -> R.string.app_stopped_hint
                    app.state == AppState.UNHEALTHY -> R.string.app_unhealthy_hint
                    app.url == null && address == null -> R.string.no_page
                    else -> null
                }
            if (hint !=
                null
            ) {
                Text(
                    stringResource(hint),
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    style = MaterialTheme.typography.bodyLarge
                )
            }
            if (address != null) {
                GroupLine(stringResource(R.string.game_address), text = address, leading = { Plate(R.drawable.ic_game) })
                BigButton(
                    stringResource(if (copied) R.string.copied else R.string.copy),
                    {
                        scope.launch {
                            clipboard.setClipEntry(ClipEntry(ClipData.newPlainText(app.name, address)))
                            copied = true
                        }
                    },
                    icon = if (copied) R.drawable.ic_check else R.drawable.ic_copy
                )
            }
            app.url?.let { link ->
                if (app.state !=
                    AppState.STOPPED
                ) {
                    BigButton(stringResource(R.string.open), { onOpen(link) }, icon = R.drawable.ic_open)
                }
            }
        }
    }
}
