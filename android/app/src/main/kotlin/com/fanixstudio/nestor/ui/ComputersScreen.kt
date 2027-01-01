package com.fanixstudio.nestor.ui

import androidx.activity.compose.LocalActivity
import androidx.annotation.DrawableRes
import androidx.annotation.StringRes
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearWavyProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.pulltorefresh.PullToRefreshDefaults
import androidx.compose.material3.pulltorefresh.rememberPullToRefreshState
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
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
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
import com.fanixstudio.nestor.widget.canPlaceWidget
import com.fanixstudio.nestor.widget.placeWidget
import kotlin.math.exp
import kotlin.time.Duration.Companion.milliseconds
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun ComputerPlate(status: ComputerStatus) {
    val colors = MaterialTheme.colorScheme
    val on = status == ComputerStatus.ON
    Plate(
        R.drawable.ic_computer_filled,
        if (on) colors.primary else colors.secondaryContainer,
        if (on) colors.onPrimary else colors.primary
    )
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun ComputersScreen(model: MainModel, state: NestorState, askFingerprint: Boolean) {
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
        indicator = { PullToRefreshDefaults.LoadingIndicator(pull, refreshing, Modifier.align(Alignment.TopCenter)) }
    ) {
        LazyColumn(
            Modifier.widthIn(max = ColumnWidth).fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, top = 12.dp, end = 16.dp, bottom = 24.dp)
        ) {
            item("title") { PageTitle(R.string.tab_computers) }
            if (state.trouble != null) item("trouble") { TroubleLine(model::refresh) }
            if (state.snapshot != null && computers == null) {
                item("hidden") { Notice(Pose.IDLE, stringResource(R.string.tab_computers), stringResource(R.string.not_allowed_pc)) }
            }
            if (computers?.isEmpty() == true) {
                item("none") { Notice(Pose.SLEEP, stringResource(R.string.no_pc_title), stringResource(R.string.no_pc_text)) }
            }
            val may = state.may(Permission.CONTROL_COMPUTERS)
            items(computers.orEmpty(), { it.id }) { computer ->
                ComputerCard(computer, state.waiting[computer.id], may, computer.id in busy, onWake = { model.wake(computer) }) { order ->
                    asked = computer to order
                }
            }
            if (!may && !computers.isNullOrEmpty()) {
                item("see only") {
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
fun PageTitle(@StringRes title: Int, space: Dp = 22.dp) {
    Text(
        stringResource(title),
        Modifier.padding(start = 6.dp, top = 6.dp, bottom = space).semantics {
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
        Modifier.padding(bottom = 12.dp),
        shape = MaterialTheme.shapes.large,
        leading = { Icon(painterResource(R.drawable.ic_offline), null, tint = MaterialTheme.colorScheme.error) }
    ) { TextButton(onRetry) { Text(stringResource(R.string.try_again)) } }
}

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
    val colors = MaterialTheme.colorScheme
    val back by animateColorAsState(if (on) colors.secondaryContainer else colors.surfaceContainer, label = "on")
    Column(
        Modifier.fillMaxWidth().padding(
            bottom = 12.dp
        ).clip(MaterialTheme.shapes.large).background(back).animateContentSize().padding(16.dp),
        Arrangement.spacedBy(16.dp)
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.CenterVertically) {
            ComputerPlate(status)
            Column(Modifier.weight(1f)) {
                Text(computer.name, Modifier.semantics { heading() }, style = MaterialTheme.typography.titleLarge)
                Text(
                    stringResource(status.label()),
                    color = if (on) colors.onSecondaryContainer else colors.onSurfaceVariant,
                    style = MaterialTheme.typography.bodyLarge
                )
            }
            val sleep = { onOrder(ComputerOrder.SLEEP) }.takeIf { on && computer.agent?.connected == true }
            if (may) MoreMenu(computer, sleep)
        }
        Hint(computer, status, may)
        if (asked != null && asked.moving) Progress(asked)
        if (may && status.canWake()) BigButton(stringResource(R.string.turn_on), onWake, icon = R.drawable.ic_power, enabled = !busy)
        if (may && on && computer.agent?.connected == true) {
            val light = ButtonDefaults.buttonColors(containerColor = colors.surfaceContainerLowest, contentColor = colors.primary)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                BigButton(stringResource(R.string.turn_off), {
                    onOrder(ComputerOrder.SHUTDOWN)
                }, Modifier.weight(1f), R.drawable.ic_power, !busy, light)
                if (computer.agent.restart) {
                    BigButton(stringResource(R.string.restart), {
                        onOrder(ComputerOrder.RESTART)
                    }, Modifier.weight(1f), R.drawable.ic_restart, !busy, light)
                }
            }
        }
    }
}

@Composable
private fun Hint(computer: Computer, status: ComputerStatus, may: Boolean) {
    val hint =
        when {
            status == ComputerStatus.WAKING -> R.string.waking_hint
            status == ComputerStatus.NO_ANSWER -> R.string.no_answer_hint
            status != ComputerStatus.ON || !may -> return
            computer.agent == null -> R.string.no_app_hint
            !computer.agent.connected -> R.string.app_asleep_hint
            else -> return
        }
    Text(stringResource(hint), color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
}

@Composable
private fun MoreMenu(computer: Computer, onSleep: (() -> Unit)?) {
    val context = LocalContext.current
    val canPlace = remember { canPlaceWidget(context) }
    var open by remember { mutableStateOf(false) }
    if (onSleep == null && !canPlace) return
    Box {
        IconButton({ open = true }) { Icon(painterResource(R.drawable.ic_more), stringResource(R.string.more_actions, computer.name)) }
        DropdownMenu(open, { open = false }, shape = MaterialTheme.shapes.medium) {
            if (canPlace) {
                MenuItem(R.string.add_to_home, R.drawable.ic_add_to_home) {
                    open = false
                    placeWidget(context, computer)
                }
            }
            if (onSleep != null) {
                MenuItem(R.string.sleep, R.drawable.ic_sleep) {
                    open = false
                    onSleep()
                }
            }
        }
    }
}

@Composable
private fun MenuItem(@StringRes text: Int, @DrawableRes icon: Int, onClick: () -> Unit) {
    DropdownMenuItem({ Text(stringResource(text)) }, onClick, leadingIcon = { Icon(painterResource(icon), null) })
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

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ConfirmSheet(title: String, text: String, action: String, grave: Boolean, onDismiss: () -> Unit, onConfirm: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    ModalBottomSheet(onDismiss, containerColor = colors.surfaceContainerLow) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 24.dp).padding(bottom = 16.dp).navigationBarsPadding()) {
            Text(title, Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineSmall)
            Text(text, Modifier.padding(top = 10.dp, bottom = 24.dp), colors.onSurfaceVariant, style = MaterialTheme.typography.bodyLarge)
            val red = ButtonDefaults.buttonColors(containerColor = colors.error, contentColor = colors.onError)
            BigButton(action, onConfirm, colors = if (grave) red else ButtonDefaults.buttonColors())
            TextButton(onDismiss, Modifier.fillMaxWidth().padding(top = 4.dp).heightIn(min = 52.dp)) {
                Text(stringResource(R.string.cancel))
            }
        }
    }
}
