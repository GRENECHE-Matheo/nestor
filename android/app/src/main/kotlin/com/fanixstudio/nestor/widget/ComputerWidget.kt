package com.fanixstudio.nestor.widget

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.glance.ColorFilter
import androidx.glance.GlanceId
import androidx.glance.GlanceModifier
import androidx.glance.GlanceTheme
import androidx.glance.Image
import androidx.glance.ImageProvider
import androidx.glance.LocalContext
import androidx.glance.LocalSize
import androidx.glance.action.Action
import androidx.glance.action.ActionParameters
import androidx.glance.action.actionParametersOf
import androidx.glance.action.clickable
import androidx.glance.appwidget.GlanceAppWidget
import androidx.glance.appwidget.GlanceAppWidgetReceiver
import androidx.glance.appwidget.SizeMode
import androidx.glance.appwidget.action.ActionCallback
import androidx.glance.appwidget.action.actionRunCallback
import androidx.glance.appwidget.action.actionStartActivity
import androidx.glance.appwidget.cornerRadius
import androidx.glance.appwidget.provideContent
import androidx.glance.appwidget.state.updateAppWidgetState
import androidx.glance.background
import androidx.glance.currentState
import androidx.glance.layout.Alignment
import androidx.glance.layout.Box
import androidx.glance.layout.Column
import androidx.glance.layout.Row
import androidx.glance.layout.Spacer
import androidx.glance.layout.fillMaxSize
import androidx.glance.layout.fillMaxWidth
import androidx.glance.layout.height
import androidx.glance.layout.padding
import androidx.glance.layout.size
import androidx.glance.layout.width
import androidx.glance.material3.ColorProviders
import androidx.glance.text.FontWeight
import androidx.glance.text.Text
import androidx.glance.text.TextStyle
import androidx.glance.unit.ColorProvider
import com.fanixstudio.nestor.MainActivity
import com.fanixstudio.nestor.NestorApp
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.computers.ComputerStatus
import com.fanixstudio.nestor.computers.canWake
import com.fanixstudio.nestor.computers.statusOf
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.ui.label
import com.fanixstudio.nestor.ui.theme.DarkColors
import com.fanixstudio.nestor.ui.theme.LightColors
import com.fanixstudio.nestor.watch.followComputers
import com.fanixstudio.nestor.watch.planWatch
import kotlinx.coroutines.launch

private val SMALL = DpSize(120.dp, 48.dp)
private val LARGE = DpSize(200.dp, 112.dp)
private val WIDGET_COLORS = ColorProviders(light = LightColors, dark = DarkColors)

/** The PC a widget is for; without one, the first of the list. */
val CHOSEN = stringPreferencesKey("computer")
private val FAILED = booleanPreferencesKey("failed")

/** One PC on the home screen of the phone, with a button that turns it on. Nothing here turns a PC off. */
class ComputerWidget : GlanceAppWidget() {
    override val sizeMode = SizeMode.Responsive(setOf(SMALL, LARGE))

    override suspend fun provideGlance(context: Context, id: GlanceId) {
        val nestor = (context.applicationContext as NestorApp).nestor
        provideContent {
            val state by nestor.state.collectAsState()
            GlanceTheme(WIDGET_COLORS) { Content(state, currentState(CHOSEN), currentState(FAILED) == true) }
        }
    }
}

class ComputerWidgetReceiver : GlanceAppWidgetReceiver() {
    override val glanceAppWidget = ComputerWidget()

    override fun onEnabled(context: Context) {
        super.onEnabled(context)
        plan(context)
    }

    override fun onDisabled(context: Context) {
        super.onDisabled(context)
        plan(context)
    }

    private fun plan(context: Context) {
        val app = context.applicationContext as NestorApp
        app.scope.launch { planWatch(app) }
    }
}

private val COMPUTER = ActionParameters.Key<String>("computer")

class WakeFromWidget : ActionCallback {
    override suspend fun onAction(context: Context, glanceId: GlanceId, parameters: ActionParameters) {
        val nestor = (context.applicationContext as NestorApp).nestor
        val computer = nestor.state.value.snapshot?.computers?.find { it.id == parameters[COMPUTER] } ?: return
        val reached =
            try {
                nestor.wake(computer)
                followComputers(context)
                true
            } catch (_: NestorError) {
                false
            }
        updateAppWidgetState(context, glanceId) { it[FAILED] = !reached }
        ComputerWidget().update(context, glanceId)
    }
}

@Composable
private fun Content(state: NestorState, chosen: String?, failed: Boolean) {
    val context = LocalContext.current
    val computers = state.snapshot?.computers.orEmpty()
    val computer = if (chosen == null) computers.firstOrNull() else computers.find { it.id == chosen }
    val open = actionStartActivity(MainActivity.open(context, Tab.COMPUTERS))
    if (computer == null) {
        val why =
            when {
                state.link == null -> R.string.widget_link_first
                chosen == null -> R.string.no_pc_title
                else -> R.string.widget_gone
            }
        Box(
            GlanceModifier.fillMaxSize().cornerRadius(28.dp).background(GlanceTheme.colors.surface).clickable(open).padding(16.dp),
            Alignment.Center
        ) {
            Text(context.getString(why), style = TextStyle(GlanceTheme.colors.onSurface, 14.sp, FontWeight.Medium))
        }
        return
    }
    val status = statusOf(computer, state.waiting[computer.id])
    val may = state.may(Permission.CONTROL_COMPUTERS)
    val said = if (failed && status.canWake()) context.getString(R.string.widget_no_answer) else context.getString(status.label())
    val wake = actionRunCallback<WakeFromWidget>(actionParametersOf(COMPUTER to computer.id)).takeIf { may && status.canWake() }
    if (LocalSize.current.height < LARGE.height) Small(computer, status, said, wake ?: open) else Large(computer, status, said, open, wake)
}

@Composable
private fun Small(computer: Computer, status: ComputerStatus, said: String, action: Action) {
    val on = status == ComputerStatus.ON
    val back = if (on) GlanceTheme.colors.secondaryContainer else GlanceTheme.colors.surface
    Row(
        GlanceModifier.fillMaxSize().cornerRadius(28.dp).background(back).clickable(action).padding(start = 18.dp, end = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(GlanceModifier.defaultWeight()) { Names(computer, said, 15) }
        Spacer(GlanceModifier.width(8.dp))
        Plate(
            if (on) R.drawable.ic_check else R.drawable.ic_power,
            36,
            if (status.canWake()) GlanceTheme.colors.primary else GlanceTheme.colors.secondaryContainer,
            if (status.canWake()) GlanceTheme.colors.onPrimary else GlanceTheme.colors.primary
        )
    }
}

@Composable
private fun Large(computer: Computer, status: ComputerStatus, said: String, open: Action, wake: Action?) {
    val context = LocalContext.current
    Column(GlanceModifier.fillMaxSize().cornerRadius(28.dp).background(GlanceTheme.colors.surface).clickable(open).padding(14.dp)) {
        Row(GlanceModifier.fillMaxWidth().defaultWeight(), verticalAlignment = Alignment.CenterVertically) {
            val on = status == ComputerStatus.ON
            Plate(
                R.drawable.ic_computer_filled,
                44,
                if (on) GlanceTheme.colors.primary else GlanceTheme.colors.secondaryContainer,
                if (on) GlanceTheme.colors.onPrimary else GlanceTheme.colors.primary
            )
            Spacer(GlanceModifier.width(12.dp))
            Column(GlanceModifier.defaultWeight()) { Names(computer, said, 17) }
        }
        Spacer(GlanceModifier.height(10.dp))
        val back = if (wake != null) GlanceTheme.colors.primary else GlanceTheme.colors.secondaryContainer
        val ink = if (wake != null) GlanceTheme.colors.onPrimary else GlanceTheme.colors.onSecondaryContainer
        Row(
            GlanceModifier.fillMaxWidth().height(52.dp).cornerRadius(26.dp).background(back).clickable(wake ?: open),
            Alignment.CenterHorizontally,
            Alignment.CenterVertically
        ) {
            Image(
                ImageProvider(
                    if (wake !=
                        null
                    ) {
                        R.drawable.ic_power
                    } else {
                        R.drawable.ic_computer
                    }
                ),
                null,
                GlanceModifier.size(20.dp),
                colorFilter = ColorFilter.tint(ink)
            )
            Spacer(GlanceModifier.width(8.dp))
            Text(
                context.getString(
                    if (wake !=
                        null
                    ) {
                        R.string.turn_on
                    } else {
                        R.string.tab_computers
                    }
                ),
                style = TextStyle(ink, 16.sp, FontWeight.Medium),
                maxLines = 1
            )
        }
    }
}

@Composable
private fun Names(computer: Computer, said: String, size: Int) {
    Text(computer.name, style = TextStyle(GlanceTheme.colors.onSurface, size.sp, FontWeight.Medium), maxLines = 1)
    Text(said, style = TextStyle(GlanceTheme.colors.onSurfaceVariant, 13.sp), maxLines = 1)
}

@Composable
private fun Plate(icon: Int, size: Int, background: ColorProvider, tint: ColorProvider) {
    Box(GlanceModifier.size(size.dp).cornerRadius(if (size < 40) 18.dp else 14.dp).background(background), Alignment.Center) {
        Image(ImageProvider(icon), null, GlanceModifier.size((size * 0.55).dp), colorFilter = ColorFilter.tint(tint))
    }
}

/** What the widget of [id] is set to. */
suspend fun choose(context: Context, id: GlanceId, computer: String) {
    updateAppWidgetState(context, id) { it[CHOSEN] = computer }
    ComputerWidget().update(context, id)
}
