package com.fanixstudio.nestor.ui

import android.text.format.DateUtils
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.apps.App
import com.fanixstudio.nestor.apps.IconNames
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.theme.LocalInks
import com.fanixstudio.nestor.watch.Event
import com.fanixstudio.nestor.watch.EventKind
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

@Composable
fun AlertsScreen(model: MainModel, state: NestorState, room: PaddingValues) {
    val events = state.journal.events
    val icons by model.icons.collectAsStateWithLifecycle()
    val apps = state.snapshot?.apps.orEmpty().associateBy { it.id }
    LaunchedEffect(events.firstOrNull()) { model.readAlerts() }
    LazyColumn(
        Modifier.widthIn(max = ColumnWidth).fillMaxSize(),
        contentPadding = room
    ) {
        item { PageTitle(R.string.tab_alerts, if (state.trouble != null) 24.dp else 0.dp) }
        if (state.trouble != null) item { TroubleLine(model::refresh) }
        if (events.isEmpty()) item { Notice(Pose.SLEEP, stringResource(R.string.no_alert_title), stringResource(R.string.no_alert_text)) }
        for ((day, told) in events.groupBy { Instant.ofEpochMilli(it.at).atZone(ZoneId.systemDefault()).toLocalDate() }) {
            item { SectionTitle(dayName(day, told.first().at)) }
            itemsIndexed(told) { i, event -> EventLine(event, apps[event.appId], icons, i, told.size) }
        }
    }
}

@Composable
private fun dayName(day: LocalDate, at: Long): String = when (day) {
    LocalDate.now() -> stringResource(R.string.today)

    LocalDate.now().minusDays(1) -> stringResource(R.string.yesterday)

    else -> DateUtils.formatDateTime(
        LocalContext.current,
        at,
        DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_WEEKDAY
    ).replaceFirstChar(Char::uppercase)
}

@Composable
private fun EventLine(event: Event, app: App?, icons: IconNames, index: Int, count: Int) {
    val context = LocalContext.current
    val colors = MaterialTheme.colorScheme
    val (back, tint) =
        when (event.kind) {
            EventKind.STOPPED, EventKind.UNHEALTHY -> colors.error to colors.onError
            EventKind.BACK, EventKind.UPDATES -> colors.secondaryContainer to colors.primary
            else -> LocalInks.current.alarm.run { this.back to text }
        }
    GroupLine(
        event.title(LocalResources.current),
        Modifier.padding(bottom = 3.dp),
        event.detail(context),
        groupShape(index, count),
        leading = {
            if (app == null) {
                Plate(event.kind.icon(), back, tint)
            } else {
                Box {
                    AppIcon(app, icons, 48.dp, MaterialTheme.colorScheme.background)
                    KindBadge(event.kind, back, tint, Modifier.align(Alignment.BottomEnd).offset(6.dp, 6.dp))
                }
            }
        }
    ) {
        Text(
            DateUtils.formatDateTime(context, event.at, DateUtils.FORMAT_SHOW_TIME),
            color = colors.onSurfaceVariant,
            style = MaterialTheme.typography.labelMedium
        )
    }
}

/** What happened to the app, on the corner of its icon. */
@Composable
private fun KindBadge(kind: EventKind, back: Color, tint: Color, modifier: Modifier) {
    val icon =
        when (kind) {
            EventKind.BACK -> R.drawable.ic_check
            EventKind.STOPPED -> R.drawable.ic_power
            else -> R.drawable.ic_bang
        }
    Box(
        modifier.size(
            24.dp
        ).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceBright).padding(2.dp).clip(CircleShape).background(back),
        Alignment.Center
    ) { Icon(painterResource(icon), null, Modifier.size(14.dp), tint) }
}
