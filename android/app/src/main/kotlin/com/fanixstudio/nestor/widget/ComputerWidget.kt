package com.fanixstudio.nestor.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Build
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.datastore.preferences.core.longPreferencesKey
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
import androidx.glance.appwidget.GlanceAppWidgetManager
import androidx.glance.appwidget.GlanceAppWidgetReceiver
import androidx.glance.appwidget.SizeMode
import androidx.glance.appwidget.action.ActionCallback
import androidx.glance.appwidget.action.actionRunCallback
import androidx.glance.appwidget.action.actionStartActivity
import androidx.glance.appwidget.cornerRadius
import androidx.glance.appwidget.provideContent
import androidx.glance.appwidget.state.updateAppWidgetState
import androidx.glance.background
import androidx.glance.color.ColorProvider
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
import com.fanixstudio.nestor.inChosenLanguage
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.ui.label
import com.fanixstudio.nestor.ui.theme.DarkColors
import com.fanixstudio.nestor.ui.theme.LightColors
import com.fanixstudio.nestor.ui.theme.LightInks
import com.fanixstudio.nestor.watch.planWatch
import kotlinx.coroutines.launch

private val SMALL = DpSize(120.dp, 48.dp)
private val LARGE = DpSize(200.dp, 112.dp)
private val TALL = DpSize(200.dp, 172.dp)
private val WIDGET_COLORS = ColorProviders(light = LightColors, dark = DarkColors)

/** The PC a widget is for; without one, the first of the list. */
val CHOSEN = stringPreferencesKey("computer")

/** When Nestor did not answer the button of a widget. */
private val FAILED = longPreferencesKey("failedAt")

/** One PC on the home screen of the phone, with a button that turns it on. Nothing here turns a PC off. */
class ComputerWidget : GlanceAppWidget() {
    override val sizeMode = SizeMode.Responsive(setOf(SMALL, LARGE, TALL))

    override suspend fun provideGlance(context: Context, id: GlanceId) {
        val nestor = (context.applicationContext as NestorApp).nestor
        provideContent {
            val state by nestor.state.collectAsState()
            CompositionLocalProvider(LocalContext provides context.inChosenLanguage()) {
                GlanceTheme(WIDGET_COLORS) { Content(state, currentState(CHOSEN), currentState(FAILED) ?: 0) }
            }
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
        val failed =
            try {
                nestor.wake(computer)
                0
            } catch (_: NestorError) {
                System.currentTimeMillis()
            }
        updateAppWidgetState(context, glanceId) { it[FAILED] = failed }
        ComputerWidget().update(context, glanceId)
    }
}

/** Like in the app: a PC that is on lights up. */
private class Look(val back: ColorProvider, val text: ColorProvider, val soft: ColorProvider, val halo: ColorProvider)

private val ON = LightInks.on.run { Look(ColorProvider(back), ColorProvider(text), ColorProvider(soft), ColorProvider(halo)) }

@Composable
private fun lookOf(status: ComputerStatus): Look = if (status == ComputerStatus.ON) {
    ON
} else {
    val colors = GlanceTheme.colors
    val card = ColorProvider(LightColors.surfaceBright, DarkColors.surfaceBright)
    Look(card, colors.onSurface, colors.onSurfaceVariant, ColorProvider(LightColors.surfaceContainerHigh, DarkColors.surfaceContainerHigh))
}

@Composable
private fun Content(state: NestorState, chosen: String?, failedAt: Long) {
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
    // Until Nestor answers again. Without it, nobody knows whether the PC started.
    val failed = failedAt > (state.snapshot?.at ?: 0) || (state.trouble != null && status == ComputerStatus.NO_ANSWER)
    val said = if (failed && status.canWake()) context.getString(R.string.widget_no_answer) else context.getString(status.label())
    val wake = actionRunCallback<WakeFromWidget>(actionParametersOf(COMPUTER to computer.id)).takeIf { may && status.canWake() }
    if (LocalSize.current.height < LARGE.height) Small(computer, status, said, wake ?: open) else Large(computer, status, said, open, wake)
}

@Composable
private fun Small(computer: Computer, status: ComputerStatus, said: String, action: Action) {
    val look = lookOf(status)
    Row(
        GlanceModifier.fillMaxSize().cornerRadius(28.dp).background(look.back).clickable(action).padding(start = 18.dp, end = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(GlanceModifier.defaultWeight()) { Names(computer, said, 15, look) }
        Spacer(GlanceModifier.width(8.dp))
        Plate(
            if (status == ComputerStatus.ON) R.drawable.ic_check else R.drawable.ic_power,
            40,
            if (status.canWake()) GlanceTheme.colors.primary else look.halo,
            if (status.canWake()) GlanceTheme.colors.onPrimary else look.text
        )
    }
}

@Composable
private fun Large(computer: Computer, status: ComputerStatus, said: String, open: Action, wake: Action?) {
    val context = LocalContext.current
    val tall = LocalSize.current.height >= TALL.height
    val edge = if (tall) 20.dp else 14.dp
    val look = lookOf(status)
    Column(GlanceModifier.fillMaxSize().cornerRadius(28.dp).background(look.back).clickable(open).padding(edge)) {
        Row(GlanceModifier.fillMaxWidth().defaultWeight(), verticalAlignment = Alignment.CenterVertically) {
            Plate(
                if (status == ComputerStatus.ON) R.drawable.ic_computer_filled else R.drawable.ic_computer,
                if (tall) 60 else 44,
                look.halo,
                look.text
            )
            Spacer(GlanceModifier.width(if (tall) 16.dp else 12.dp))
            Column(GlanceModifier.defaultWeight()) { Names(computer, said, if (tall) 22 else 17, look) }
        }
        Spacer(GlanceModifier.height(10.dp))
        val back = if (wake != null) GlanceTheme.colors.primary else look.halo
        val ink = if (wake != null) GlanceTheme.colors.onPrimary else look.text
        val icon = if (wake != null) R.drawable.ic_power else R.drawable.ic_computer
        val label = if (wake != null) R.string.turn_on else R.string.tab_computers
        Row(
            GlanceModifier.fillMaxWidth().height(if (tall) 60.dp else 52.dp).cornerRadius(30.dp).background(back).clickable(wake ?: open),
            Alignment.CenterHorizontally,
            Alignment.CenterVertically
        ) {
            Image(
                ImageProvider(icon),
                null,
                GlanceModifier.size(22.dp),
                colorFilter = ColorFilter.tint(ink)
            )
            Spacer(GlanceModifier.width(8.dp))
            Text(
                context.getString(label),
                style = TextStyle(ink, 16.sp, FontWeight.Bold),
                maxLines = 1
            )
        }
    }
}

@Composable
private fun Names(computer: Computer, said: String, size: Int, look: Look) {
    Text(computer.name, style = TextStyle(look.text, size.sp, FontWeight.Bold), maxLines = 1)
    Text(said, style = TextStyle(look.soft, if (size > 20) 16.sp else 13.sp), maxLines = 1)
}

@Composable
private fun Plate(icon: Int, size: Int, background: ColorProvider, tint: ColorProvider) {
    Box(GlanceModifier.size(size.dp).cornerRadius((size / 2).dp).background(background), Alignment.Center) {
        Image(ImageProvider(icon), null, GlanceModifier.size((size * 0.52).dp), colorFilter = ColorFilter.tint(tint))
    }
}

/** Whether the home screen of this phone takes a widget from an app. */
fun canPlaceWidget(context: Context) = AppWidgetManager.getInstance(context).isRequestPinAppWidgetSupported

/** Asks the phone to put [computer] on its home screen: the phone shows the widget and waits for a yes. */
fun placeWidget(context: Context, computer: Computer) {
    val placed = Intent(context, WidgetPlacedReceiver::class.java).putExtra(WidgetPlacedReceiver.COMPUTER, computer.id)
    // The phone adds the number of the new widget to this intent, so it cannot be immutable.
    val mutable = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0
    val answer = PendingIntent.getBroadcast(context, 0, placed, PendingIntent.FLAG_UPDATE_CURRENT or mutable)
    AppWidgetManager.getInstance(context)
        .requestPinAppWidget(ComponentName(context, ComputerWidgetReceiver::class.java), null, answer)
}

/** The widget asked for by [placeWidget] is on the home screen: it is for the PC it was asked from. */
class WidgetPlacedReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val computer = intent.getStringExtra(COMPUTER) ?: return
        val widget = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        if (widget == AppWidgetManager.INVALID_APPWIDGET_ID) return
        val app = context.applicationContext as NestorApp
        val pending = goAsync()
        app.scope.launch {
            try {
                choose(app, GlanceAppWidgetManager(app).getGlanceIdBy(widget), computer)
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val COMPUTER = "computer"
    }
}

/** What the widget of [id] is set to. */
suspend fun choose(context: Context, id: GlanceId, computer: String) {
    updateAppWidgetState(context, id) { it[CHOSEN] = computer }
    ComputerWidget().update(context, id)
}
