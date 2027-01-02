package com.fanixstudio.nestor.ui

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Intent
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonGroupDefaults
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.ToggleButton
import androidx.compose.material3.ToggleButtonDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.core.net.toUri
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.fanixstudio.nestor.Appearance
import com.fanixstudio.nestor.BuildConfig
import com.fanixstudio.nestor.Choices
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.server.shown
import kotlinx.coroutines.launch

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun SettingsScreen(model: MainModel, state: NestorState, choices: Choices, room: PaddingValues, onBack: () -> Unit) {
    var leaving by remember { mutableStateOf(false) }
    val context = LocalContext.current
    val resources = LocalResources.current
    Column(
        Modifier.widthIn(max = ColumnWidth).fillMaxSize().verticalScroll(rememberScrollState()).padding(room)
    ) {
        FilledTonalIconButton(
            onBack,
            IconButtonDefaults.shapes(),
            Modifier.size(48.dp),
            colors = IconButtonDefaults.filledTonalIconButtonColors(
                MaterialTheme.colorScheme.surfaceBright,
                MaterialTheme.colorScheme.onSurface
            )
        ) { Icon(painterResource(R.drawable.ic_back), stringResource(R.string.back)) }
        PageTitle(R.string.settings, 20.dp)
        state.link?.address?.let { address ->
            GroupLine(
                stringResource(R.string.linked_to),
                text = stringResource(if (address.isHttps) R.string.from_anywhere else R.string.at_home, address.shown()),
                onClick = {
                    try {
                        context.startActivity(Intent(Intent.ACTION_VIEW, address.toString().toUri()))
                    } catch (_: ActivityNotFoundException) {
                        model.say(resources.getString(R.string.nothing_opens))
                    }
                },
                leading = { Plate(R.drawable.ic_server) }
            ) {
                Icon(
                    painterResource(R.drawable.ic_open),
                    stringResource(R.string.open_nestor),
                    Modifier.size(20.dp),
                    MaterialTheme.colorScheme.onSurfaceVariant
                )
            }
        }
        SectionTitle(stringResource(R.string.tab_alerts))
        Alerts(model, choices, state.link?.address?.isHttps != true)
        if (canAskFingerprint()) {
            SectionTitle(stringResource(R.string.security))
            Fingerprint(model, choices)
        }
        SectionTitle(stringResource(R.string.appearance))
        Row(Modifier.fillMaxWidth().selectableGroup(), Arrangement.spacedBy(ButtonGroupDefaults.ConnectedSpaceBetween)) {
            val last = Appearance.entries.size - 1
            Appearance.entries.forEachIndexed { i, appearance ->
                ToggleButton(
                    choices.appearance == appearance,
                    { model.change(choices.copy(appearance = appearance)) },
                    Modifier.weight(1f).heightIn(min = 56.dp).semantics { role = Role.RadioButton },
                    shapes =
                        when (i) {
                            0 -> ButtonGroupDefaults.connectedLeadingButtonShapes()
                            last -> ButtonGroupDefaults.connectedTrailingButtonShapes()
                            else -> ButtonGroupDefaults.connectedMiddleButtonShapes()
                        },
                    colors = ToggleButtonDefaults.colors(containerColor = MaterialTheme.colorScheme.surfaceBright),
                    contentPadding = PaddingValues(horizontal = 8.dp)
                ) {
                    val name =
                        when (appearance) {
                            Appearance.AUTO -> R.string.appearance_auto
                            Appearance.LIGHT -> R.string.appearance_light
                            Appearance.DARK -> R.string.appearance_dark
                        }
                    OneLine(stringResource(name), style = MaterialTheme.typography.labelLarge)
                }
            }
        }
        val colors = MaterialTheme.colorScheme
        GroupLine(
            stringResource(R.string.unlink),
            Modifier.padding(top = 36.dp),
            titleColor = colors.error,
            onClick = { leaving = true },
            leading = { Plate(R.drawable.ic_unlink, colors.errorContainer, colors.onErrorContainer) }
        )
        Text(
            stringResource(R.string.version, BuildConfig.VERSION_NAME),
            Modifier.fillMaxWidth().padding(24.dp),
            colors.onSurfaceVariant,
            style = MaterialTheme.typography.bodySmall,
            textAlign = TextAlign.Center
        )
    }
    if (leaving) {
        ConfirmSheet(
            stringResource(R.string.unlink_title),
            stringResource(R.string.unlink_text),
            stringResource(R.string.unlink_action),
            grave = true,
            onDismiss = { leaving = false }
        ) {
            leaving = false
            model.unlink()
        }
    }
}

@Composable
private fun SwitchLine(title: String, text: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    GroupLine(title, Modifier.clip(MaterialTheme.shapes.medium).toggleable(checked, role = Role.Switch, onValueChange = onChange), text) {
        Switch(
            checked,
            null,
            thumbContent = { if (checked) Icon(painterResource(R.drawable.ic_check), null, Modifier.size(16.dp)) },
            colors = SwitchDefaults.colors(checkedIconColor = MaterialTheme.colorScheme.primary)
        )
    }
}

@Composable
private fun Alerts(model: MainModel, choices: Choices, homeOnly: Boolean) {
    val context = LocalContext.current
    var allowed by remember { mutableStateOf(model.notificationsAllowed()) }
    LifecycleResumeEffect(Unit) {
        allowed = model.notificationsAllowed()
        onPauseOrDispose {}
    }
    Column(verticalArrangement = Arrangement.spacedBy(3.dp)) {
        SwitchLine(
            stringResource(R.string.warn_me),
            stringResource(if (homeOnly) R.string.warn_me_home else R.string.warn_me_text),
            choices.alerts
        ) { model.change(choices.copy(alerts = it)) }
        if (choices.alerts && !allowed) {
            GroupLine(
                stringResource(R.string.warn_me_blocked),
                onClick = {
                    context.startActivity(
                        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                    )
                },
                leading = { Icon(painterResource(R.drawable.ic_error), null, tint = MaterialTheme.colorScheme.error) }
            )
        }
    }
}

@Composable
private fun Fingerprint(model: MainModel, choices: Choices) {
    val activity = LocalActivity.current
    val resources = LocalResources.current
    val scope = rememberCoroutineScope()
    SwitchLine(stringResource(R.string.ask_fingerprint), stringResource(R.string.ask_fingerprint_text), choices.fingerprint) { wanted ->
        if (activity == null) return@SwitchLine
        if (!hasScreenLock(activity)) {
            model.say(resources.getString(R.string.no_lock))
            return@SwitchLine
        }
        // Asked to switch it off too: otherwise anyone holding the phone could.
        scope.launch { if (confirmItsYou(activity)) model.change(choices.copy(fingerprint = wanted)) }
    }
}

/** Android 13 and later ask before the first notification. */
@Composable
fun rememberNotificationRequest(onAnswer: () -> Unit): () -> Unit {
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { onAnswer() }
    return { if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) ask.launch(Manifest.permission.POST_NOTIFICATIONS) else onAnswer() }
}
