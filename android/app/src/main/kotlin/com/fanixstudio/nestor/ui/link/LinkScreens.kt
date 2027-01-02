package com.fanixstudio.nestor.ui.link

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.OutputTransformation
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.insert
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.toShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.fanixstudio.nestor.Farewell
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.server.shown
import com.fanixstudio.nestor.ui.BigButton
import com.fanixstudio.nestor.ui.ColumnWidth
import com.fanixstudio.nestor.ui.GroupLine
import com.fanixstudio.nestor.ui.Plate
import com.fanixstudio.nestor.ui.SectionTitle
import com.fanixstudio.nestor.ui.groupShape
import com.fanixstudio.nestor.ui.nestor.Nestor
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.rememberNotificationRequest
import com.fanixstudio.nestor.ui.sentence
import com.fanixstudio.nestor.ui.starred
import com.fanixstudio.nestor.ui.theme.LocalInks

@Composable
fun LinkFlow(model: LinkModel, link: LinkState, nestor: NestorState, onFarewellSeen: () -> Unit, onDone: () -> Unit) {
    val step = link.step ?: LinkStep.WELCOME
    val leave = {
        model.show(if (nestor.link == null) LinkStep.WELCOME else null)
    }
    BackHandler(step != LinkStep.WELCOME && step != LinkStep.DONE && !link.busy) { leave() }
    AnimatedContent(step, label = "link") {
        when (it) {
            LinkStep.WELCOME -> WelcomeScreen(link, nestor.farewell, model::search, onScan = {
                model.show(LinkStep.SCAN)
            }, onType = { model.show(LinkStep.TYPE) }, onFarewellSeen)

            LinkStep.SCAN -> ScanScreen(link, onBack = leave, onFound = model::link, onType = { model.show(LinkStep.TYPE) })

            LinkStep.TYPE -> TypeScreen(link, onBack = leave, onLink = model::linkTyped)

            LinkStep.CONFIRM -> link.invitation?.let { invitation ->
                ConfirmScreen(link, invitation, nestor.link != null, onAccept = { model.link(invitation) }, onRefuse = leave)
            }

            LinkStep.DONE -> DoneScreen(nestor, onDone)
        }
    }
}

@Composable
private fun Page(content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize().safeDrawingPadding(), Alignment.TopCenter) {
        Column(
            Modifier.widthIn(
                max = ColumnWidth
            ).fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 20.dp, vertical = 16.dp),
            content = content
        )
    }
}

/** Nestor in his window. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun Portrait(pose: Pose, modifier: Modifier = Modifier) {
    Box(modifier.size(236.dp).clip(MaterialShapes.Cookie9Sided.toShape()).background(LocalInks.current.calm.back), Alignment.BottomCenter) {
        Nestor(pose, 208.dp)
    }
}

@Composable
private fun ErrorText(text: String) {
    Text(
        text,
        Modifier.fillMaxWidth().padding(vertical = 10.dp).semantics { liveRegion = LiveRegionMode.Polite },
        color = MaterialTheme.colorScheme.error,
        style = MaterialTheme.typography.bodyLarge
    )
}

@Composable
private fun Title(text: String, modifier: Modifier = Modifier) {
    Text(text, modifier.semantics { heading() }, style = MaterialTheme.typography.headlineLarge, textAlign = TextAlign.Center)
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun WelcomeScreen(
    link: LinkState,
    farewell: Farewell?,
    onSearch: () -> Unit,
    onScan: () -> Unit,
    onType: () -> Unit,
    onFarewellSeen: () -> Unit
) {
    LaunchedEffect(Unit) { onSearch() }
    val text =
        when (farewell) {
            Farewell.REMOVED -> R.string.removed_text
            Farewell.UNTOLD -> R.string.unlink_untold
            null -> R.string.welcome_text
        }
    Page {
        Portrait(if (farewell == null) Pose.WAVE else Pose.OOPS, Modifier.align(Alignment.CenterHorizontally).padding(top = 28.dp))
        Title(
            stringResource(if (farewell == null) R.string.welcome else R.string.removed_title),
            Modifier.align(Alignment.CenterHorizontally).padding(top = 28.dp)
        )
        Text(
            starred(stringResource(text)),
            Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 10.dp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            style = MaterialTheme.typography.bodyLarge,
            textAlign = TextAlign.Center
        )
        Spacer(Modifier.weight(1f).heightIn(min = 20.dp))
        Column(Modifier.fillMaxWidth().animateContentSize()) {
            val found = link.found
            when {
                found.isNotEmpty() -> {
                    SectionTitle(stringResource(R.string.found_on_wifi))
                    found.take(3).forEachIndexed { i, server ->
                        GroupLine(
                            stringResource(R.string.app_name),
                            Modifier.padding(bottom = 3.dp),
                            server.shown(),
                            groupShape(i, found.take(3).size),
                            leading = { Plate(R.drawable.ic_server) },
                            trailing = {
                                Icon(
                                    painterResource(R.drawable.ic_check_circle),
                                    null,
                                    Modifier.size(26.dp),
                                    MaterialTheme.colorScheme.primary
                                )
                            }
                        )
                    }
                }

                link.searching ->
                    Row(Modifier.padding(6.dp), Arrangement.spacedBy(12.dp), Alignment.CenterVertically) {
                        LoadingIndicator(Modifier.size(32.dp))
                        Text(
                            stringResource(R.string.searching_wifi),
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            style = MaterialTheme.typography.bodyMedium
                        )
                    }

                else ->
                    Row(Modifier.padding(6.dp), Arrangement.spacedBy(8.dp), Alignment.CenterVertically) {
                        Text(
                            stringResource(R.string.not_found),
                            Modifier.weight(1f),
                            MaterialTheme.colorScheme.onSurfaceVariant,
                            style = MaterialTheme.typography.bodyMedium
                        )
                        TextButton(onSearch) { Text(stringResource(R.string.try_again)) }
                    }
            }
        }
        BigButton(
            stringResource(R.string.scan_qr),
            {
                onFarewellSeen()
                onScan()
            },
            Modifier.padding(top = 20.dp),
            R.drawable.ic_scan
        )
        TextButton(
            {
                onFarewellSeen()
                onType()
            },
            Modifier.fillMaxWidth().heightIn(min = 52.dp)
        ) { Text(stringResource(R.string.type_code)) }
    }
}

private const val CODE_LENGTH = 8

/** Keeps the letters and digits of a code, however it is typed or pasted. */
private val CodeOnly = InputTransformation {
    val code = cleanCode(asCharSequence().toString()).take(CODE_LENGTH)
    if (!asCharSequence().contentEquals(code)) replace(0, length, code)
}

/** Shows « ABCD-2345 » while the person types « abcd2345 ». */
private val DashInTheMiddle = OutputTransformation { if (length > CODE_LENGTH / 2) insert(CODE_LENGTH / 2, "-") }

@Composable
private fun TypeScreen(link: LinkState, onBack: () -> Unit, onLink: (String, String) -> Unit) {
    val address = rememberTextFieldState(link.found.firstOrNull()?.shown().orEmpty())
    val code = rememberTextFieldState()
    val ready = address.text.isNotBlank() && code.text.length == CODE_LENGTH && !link.busy
    fun send() = onLink(address.text.toString(), code.text.toString())
    Page {
        IconButton(onBack, Modifier.offset(x = (-12).dp), enabled = !link.busy) {
            Icon(painterResource(R.drawable.ic_back), stringResource(R.string.back))
        }
        Text(
            stringResource(R.string.code_title),
            Modifier.padding(top = 12.dp).semantics {
                heading()
            },
            style = MaterialTheme.typography.headlineLarge
        )
        Text(
            starred(stringResource(R.string.code_text)),
            Modifier.padding(top = 8.dp, bottom = 20.dp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            style = MaterialTheme.typography.bodyLarge
        )
        OutlinedTextField(
            address,
            Modifier.fillMaxWidth(),
            enabled = !link.busy,
            label = { Text(stringResource(R.string.address_label)) },
            placeholder = { Text(stringResource(R.string.address_example)) },
            supportingText = if (link.badAddress) ({ Text(stringResource(R.string.error_address)) }) else null,
            isError = link.badAddress,
            keyboardOptions = KeyboardOptions(KeyboardCapitalization.None, autoCorrectEnabled = false, KeyboardType.Uri, ImeAction.Next),
            lineLimits = TextFieldLineLimits.SingleLine,
            shape = MaterialTheme.shapes.small
        )
        OutlinedTextField(
            code,
            Modifier.fillMaxWidth().padding(top = 12.dp),
            enabled = !link.busy,
            textStyle = MaterialTheme.typography.headlineSmall,
            label = { Text(stringResource(R.string.code_label)) },
            inputTransformation = CodeOnly,
            outputTransformation = DashInTheMiddle,
            keyboardOptions = KeyboardOptions(
                KeyboardCapitalization.Characters,
                autoCorrectEnabled = false,
                KeyboardType.Password,
                ImeAction.Done
            ),
            onKeyboardAction = { if (ready) send() },
            lineLimits = TextFieldLineLimits.SingleLine,
            shape = MaterialTheme.shapes.small
        )
        link.error?.let { ErrorText(it.sentence(LocalResources.current)) }
        Spacer(Modifier.weight(1f).heightIn(min = 20.dp))
        BigButton(
            stringResource(if (link.busy) R.string.linking else R.string.link_action),
            ::send,
            Modifier.padding(bottom = 12.dp),
            enabled = ready
        )
    }
}

@Composable
private fun ConfirmScreen(link: LinkState, invitation: Invitation, replaces: Boolean, onAccept: () -> Unit, onRefuse: () -> Unit) {
    Page {
        Portrait(Pose.IDLE, Modifier.align(Alignment.CenterHorizontally).padding(top = 28.dp))
        Title(stringResource(R.string.confirm_title), Modifier.align(Alignment.CenterHorizontally).padding(top = 28.dp, bottom = 10.dp))
        Text(
            stringResource(R.string.confirm_text),
            Modifier.fillMaxWidth().padding(bottom = 20.dp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            style = MaterialTheme.typography.bodyLarge,
            textAlign = TextAlign.Center
        )
        GroupLine(stringResource(R.string.app_name), text = invitation.address.shown(), leading = { Plate(R.drawable.ic_server) })
        if (replaces) ErrorText(stringResource(R.string.confirm_replace))
        link.error?.let { ErrorText(it.sentence(LocalResources.current)) }
        Spacer(Modifier.weight(1f).heightIn(min = 20.dp))
        BigButton(stringResource(if (link.busy) R.string.linking else R.string.link_action), onAccept, enabled = !link.busy)
        TextButton(onRefuse, Modifier.fillMaxWidth().heightIn(min = 52.dp), enabled = !link.busy) { Text(stringResource(R.string.cancel)) }
    }
}

@Composable
private fun DoneScreen(nestor: NestorState, onDone: () -> Unit) {
    BackHandler(onBack = onDone)
    val able =
        listOfNotNull(
            R.string.can_apps.takeIf { nestor.may(Permission.SEE_APPS) },
            when {
                nestor.may(Permission.CONTROL_COMPUTERS) -> R.string.can_computers
                nestor.may(Permission.SEE_COMPUTERS) -> R.string.can_see_computers
                else -> null
            },
            R.string.can_alerts.takeIf { nestor.may(Permission.SEE_APPS) }
        )
    Page {
        Portrait(Pose.HAPPY, Modifier.align(Alignment.CenterHorizontally).padding(top = 20.dp))
        Title(stringResource(R.string.linked_title), Modifier.align(Alignment.CenterHorizontally).padding(top = 24.dp))
        nestor.link?.let {
            Text(
                it.address.shown(),
                Modifier.fillMaxWidth().padding(top = 4.dp),
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                style = MaterialTheme.typography.bodyLarge,
                textAlign = TextAlign.Center
            )
        }
        if (able.isNotEmpty()) SectionTitle(stringResource(R.string.this_phone_can))
        able.forEachIndexed { i, what ->
            GroupLine(
                stringResource(what),
                Modifier.padding(bottom = 3.dp),
                shape = groupShape(i, able.size),
                leading = { Icon(painterResource(R.drawable.ic_check), null, tint = MaterialTheme.colorScheme.primary) }
            )
        }
        Text(
            stringResource(R.string.linked_note),
            Modifier.padding(horizontal = 6.dp, vertical = 14.dp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            style = MaterialTheme.typography.bodyMedium
        )
        Spacer(Modifier.weight(1f).heightIn(min = 12.dp))
        val askThenLeave = rememberNotificationRequest(onDone)
        BigButton(
            stringResource(R.string.start),
            if (nestor.may(Permission.SEE_APPS)) askThenLeave else onDone,
            Modifier.padding(bottom = 12.dp)
        )
    }
}
