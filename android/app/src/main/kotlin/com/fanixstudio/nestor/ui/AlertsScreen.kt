package com.fanixstudio.nestor.ui

import android.text.format.DateUtils
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.watch.Event
import com.fanixstudio.nestor.watch.EventKind
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

@Composable
fun AlertsScreen(model: MainModel, state: NestorState) {
    val events = state.journal.events
    LaunchedEffect(events.firstOrNull()) { model.readAlerts() }
    LazyColumn(
        Modifier.widthIn(max = ColumnWidth).fillMaxSize(),
        contentPadding = PaddingValues(start = 16.dp, top = 12.dp, end = 16.dp, bottom = 24.dp)
    ) {
        item { PageTitle(R.string.tab_alerts, if (events.isEmpty() || state.trouble != null) 22.dp else 0.dp) }
        if (state.trouble != null) item { TroubleLine(model::refresh) }
        if (events.isEmpty()) item { Notice(Pose.SLEEP, stringResource(R.string.no_alert_title), stringResource(R.string.no_alert_text)) }
        for ((day, told) in events.groupBy { Instant.ofEpochMilli(it.at).atZone(ZoneId.systemDefault()).toLocalDate() }) {
            item { SectionTitle(dayName(day, told.first().at)) }
            itemsIndexed(told) { i, event -> EventLine(event, i, told.size) }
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
private fun EventLine(event: Event, index: Int, count: Int) {
    val context = LocalContext.current
    val colors = MaterialTheme.colorScheme
    val (back, tint) =
        when (event.kind) {
            EventKind.STOPPED, EventKind.UNHEALTHY -> colors.errorContainer to colors.error
            EventKind.BACK, EventKind.UPDATES -> colors.secondaryContainer to colors.primary
            else -> colors.tertiaryContainer to colors.onTertiaryContainer
        }
    GroupLine(
        event.title(LocalResources.current),
        Modifier.padding(bottom = 3.dp),
        event.detail(context),
        groupShape(index, count),
        leading = { Plate(event.kind.icon(), back, tint) }
    ) {
        Text(
            DateUtils.formatDateTime(context, event.at, DateUtils.FORMAT_SHOW_TIME),
            color = colors.onSurfaceVariant,
            style = MaterialTheme.typography.labelMedium
        )
    }
}
