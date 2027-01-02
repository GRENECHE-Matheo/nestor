package com.fanixstudio.nestor.ui

import androidx.activity.compose.LocalActivity
import androidx.annotation.StringRes
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.staggeredgrid.LazyVerticalStaggeredGrid
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridCells
import androidx.compose.foundation.lazy.staggeredgrid.StaggeredGridItemSpan
import androidx.compose.foundation.lazy.staggeredgrid.items
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.LinearWavyProgressIndicator
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.PullToRefreshDefaults
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
import androidx.compose.material3.toPath
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Matrix
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.graphics.shapes.Morph
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.computers.ComputerStatus
import com.fanixstudio.nestor.computers.Waiting
import com.fanixstudio.nestor.computers.canWake
import com.fanixstudio.nestor.computers.statusOf
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.ComputerOrder
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.theme.Ink
import com.fanixstudio.nestor.ui.theme.LocalInks
import com.fanixstudio.nestor.widget.canPlaceWidget
import com.fanixstudio.nestor.widget.placeWidget
import kotlin.math.exp
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** A PC that is on lights up, as in the quick settings of the phone. */
@Composable
fun computerInk(status: ComputerStatus): Ink {
    val colors = MaterialTheme.colorScheme
    return if (status == ComputerStatus.ON) {
        LocalInks.current.on
    } else {
        Ink(colors.surfaceBright, colors.onSurface, colors.onSurfaceVariant, colors.surfaceContainerHigh)
    }
}

/** Something was asked and is under way. */
fun ComputerStatus.moving() = this == ComputerStatus.WAKING || this == ComputerStatus.STOPPING || this == ComputerStatus.RESTARTING

/** The picture of a PC: its round badge blooms when it turns on. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun ComputerBadge(status: ComputerStatus, size: Dp) {
    val ink = computerInk(status)
    val on = status == ComputerStatus.ON
    val bloom by animateFloatAsState(if (on) 1f else 0f, MaterialTheme.motionScheme.slowSpatialSpec(), label = "bloom")
    val morph = remember { Morph(MaterialShapes.Circle, MaterialShapes.Cookie9Sided) }
    Box(Modifier.size(size).clip(MorphShape(morph, bloom)).background(ink.halo), Alignment.Center) {
        Icon(painterResource(if (on) R.drawable.ic_computer_filled else R.drawable.ic_computer), null, Modifier.size(size * .5f), ink.text)
    }
}

private class MorphShape(private val morph: Morph, private val progress: Float) : Shape {
    @OptIn(ExperimentalMaterial3ExpressiveApi::class)
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline {
        val path = morph.toPath(progress)
        path.transform(Matrix().apply { scale(size.width, size.height) })
        return Outline.Generic(path)
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun ComputersScreen(model: MainModel, state: NestorState, askFingerprint: Boolean, room: PaddingValues) {
    val refreshing by model.refreshing.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()
    val activity = LocalActivity.current
    val scope = rememberCoroutineScope()
    val pull = rememberPullToRefreshState()
    var asked by remember { mutableStateOf<Pair<Computer, ComputerOrder>?>(null) }
    val computers = state.snapshot?.computers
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
        LazyVerticalStaggeredGrid(
            StaggeredGridCells.Adaptive(300.dp),
            Modifier.widthIn(max = 960.dp).fillMaxSize(),
            contentPadding = room,
            verticalItemSpacing = 12.dp,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            item("title", span = StaggeredGridItemSpan.FullLine) { PageTitle(R.string.tab_computers) }
            if (state.trouble != null) item("trouble", span = StaggeredGridItemSpan.FullLine) { TroubleLine(model::refresh) }
            if (state.snapshot != null && computers == null) {
                item("hidden", span = StaggeredGridItemSpan.FullLine) {
                    Notice(Pose.IDLE, stringResource(R.string.tab_computers), stringResource(R.string.not_allowed_pc))
                }
            }
            if (computers?.isEmpty() == true) {
                item("none", span = StaggeredGridItemSpan.FullLine) {
                    Notice(Pose.SLEEP, stringResource(R.string.no_pc_title), stringResource(R.string.no_pc_text))
                }
            }
            val may = state.may(Permission.CONTROL_COMPUTERS)
            items(computers.orEmpty(), { it.id }) { computer ->
                ComputerCard(computer, state.waiting[computer.id], may, computer.id in busy, onWake = { model.wake(computer) }) { order ->
                    asked = computer to order
                }
            }
            if (!may && !computers.isNullOrEmpty()) {
                item("see only", span = StaggeredGridItemSpan.FullLine) {
                    Text(
                        stringResource(R.string.see_only_pc),
                        Modifier.padding(6.dp),
                        MaterialTheme.colorScheme.onSurfaceVariant,
                        style = MaterialTheme.typography.bodyMedium
                    )
                }
            }
        }
    }
    asked?.let { (computer, order) ->
        OrderSheet(computer, order, onDismiss = { asked = null }) {
            asked = null
            scope.launch { if (!askFingerprint || (activity != null && confirmItsYou(activity))) model.order(computer, order) }
        }
    }
}

@Composable
fun PageTitle(@StringRes title: Int, space: Dp = 12.dp) {
    Text(
        stringResource(title),
        Modifier.padding(start = 6.dp, top = 12.dp, bottom = space).semantics {
            heading()
        },
        style = MaterialTheme.typography.headlineLarge
    )
}

/** What is shown may no longer be true: the phone cannot reach Nestor. */
@Composable
fun TroubleLine(onRetry: () -> Unit) {
    GroupLine(
        stringResource(R.string.offline_title),
        shape = MaterialTheme.shapes.large,
        leading = { Icon(painterResource(R.drawable.ic_offline), null, tint = MaterialTheme.colorScheme.error) }
    ) { TextButton(onRetry) { Text(stringResource(R.string.try_again)) } }
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun ComputerCard(
    computer: Computer,
    asked: Waiting?,
    may: Boolean,
    busy: Boolean,
    onWake: () -> Unit,
    onOrder: (ComputerOrder) -> Unit
) {
    val status = statusOf(computer, asked)
    val on = status == ComputerStatus.ON
    val ink = computerInk(status)
    val back by animateColorAsState(ink.back, label = "on")
    Column(
        Modifier.fillMaxWidth().clip(MaterialTheme.shapes.extraLarge).drawBehind { drawRect(back) }.animateContentSize().padding(20.dp),
        Arrangement.spacedBy(18.dp)
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
            if (status.moving()) LoadingIndicator(Modifier.size(64.dp)) else ComputerBadge(status, 64.dp)
            Column(Modifier.weight(1f)) {
                Text(
                    computer.name,
                    Modifier.semantics { heading() },
                    ink.text,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    style = MaterialTheme.typography.headlineSmall
                )
                Text(stringResource(status.label()), color = ink.soft, style = MaterialTheme.typography.bodyLarge)
            }
            if (may) MoreMenu(computer, ink)
        }
        Hint(computer, status, may, ink)
        if (asked != null && asked.moving) Progress(asked)
        if (may && status.canWake()) BigButton(stringResource(R.string.turn_on), onWake, icon = R.drawable.ic_power, enabled = !busy)
        if (may && on && computer.agent?.connected == true) {
            val actions =
                listOfNotNull(
                    Action(stringResource(R.string.turn_off), R.drawable.ic_power) { onOrder(ComputerOrder.SHUTDOWN) },
                    Action(stringResource(R.string.restart), R.drawable.ic_restart) {
                        onOrder(ComputerOrder.RESTART)
                    }.takeIf { computer.agent.restart },
                    Action(stringResource(R.string.sleep_short), R.drawable.ic_sleep) { onOrder(ComputerOrder.SLEEP) }
                )
            ActionTiles(actions, ink, !busy)
        }
    }
}

@Composable
private fun Hint(computer: Computer, status: ComputerStatus, may: Boolean, ink: Ink) {
    val hint =
        when {
            status == ComputerStatus.WAKING -> R.string.waking_hint
            status == ComputerStatus.NO_ANSWER -> R.string.no_answer_hint
            status != ComputerStatus.ON || !may -> return
            computer.agent == null -> R.string.no_app_hint
            !computer.agent.connected -> R.string.app_asleep_hint
            else -> return
        }
    Text(stringResource(hint), color = ink.soft, style = MaterialTheme.typography.bodyMedium)
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun MoreMenu(computer: Computer, ink: Ink) {
    val context = LocalContext.current
    val canPlace = remember { canPlaceWidget(context) }
    var open by remember { mutableStateOf(false) }
    if (!canPlace) return
    Box {
        FilledTonalIconButton(
            { open = true },
            IconButtonDefaults.shapes(),
            colors = IconButtonDefaults.filledTonalIconButtonColors(ink.halo, ink.text)
        ) { Icon(painterResource(R.drawable.ic_more), stringResource(R.string.more_actions, computer.name)) }
        DropdownMenu(open, { open = false }, shape = MaterialTheme.shapes.medium) {
            DropdownMenuItem({ Text(stringResource(R.string.add_to_home)) }, {
                open = false
                placeWidget(context, computer)
            }, leadingIcon = { Icon(painterResource(R.drawable.ic_add_to_home), null) })
        }
    }
}

/** Nobody knows how long a PC takes: the wave goes fast at first, then slows down without ever reaching the end. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun Progress(asked: Waiting) {
    val done by produceState(0f, asked.since) {
        while (true) {
            value = 1 - exp(-(System.currentTimeMillis() - asked.since) / 35_000f)
            delay(100.milliseconds)
        }
    }
    LinearWavyProgressIndicator({ done }, Modifier.fillMaxWidth())
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun OrderSheet(computer: Computer, order: ComputerOrder, onDismiss: () -> Unit, onConfirm: () -> Unit) {
    val (title, text, action) =
        when (order) {
            ComputerOrder.SHUTDOWN -> Triple(R.string.off_title, R.string.off_text, R.string.turn_off)
            ComputerOrder.RESTART -> Triple(R.string.restart_title, R.string.restart_text, R.string.restart)
            ComputerOrder.SLEEP -> Triple(R.string.sleep_title, R.string.sleep_text, R.string.sleep)
        }
    ConfirmSheet(
        stringResource(title, computer.name),
        stringResource(text),
        stringResource(action),
        order != ComputerOrder.SLEEP,
        onDismiss,
        onConfirm
    )
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun ConfirmSheet(title: String, text: String, action: String, grave: Boolean, onDismiss: () -> Unit, onConfirm: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    ModalBottomSheet(onDismiss, containerColor = colors.background) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp).padding(bottom = 16.dp).navigationBarsPadding()) {
            Text(title, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineMedium)
            Text(text, Modifier.padding(top = 10.dp, bottom = 28.dp), colors.onSurfaceVariant, style = MaterialTheme.typography.bodyLarge)
            val red = ButtonDefaults.buttonColors(containerColor = colors.error, contentColor = colors.onError)
            BigButton(action, onConfirm, colors = if (grave) red else ButtonDefaults.buttonColors())
            TextButton(onDismiss, ButtonDefaults.shapes(), Modifier.fillMaxWidth().padding(top = 6.dp).heightIn(min = 56.dp)) {
                Text(stringResource(R.string.cancel))
            }
        }
    }
}
