package com.fanixstudio.nestor.widget

import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.glance.appwidget.GlanceAppWidgetManager
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import com.fanixstudio.nestor.MainActivity
import com.fanixstudio.nestor.NestorApp
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.computers.statusOf
import com.fanixstudio.nestor.ui.BigButton
import com.fanixstudio.nestor.ui.GroupLine
import com.fanixstudio.nestor.ui.Notice
import com.fanixstudio.nestor.ui.Plate
import com.fanixstudio.nestor.ui.groupShape
import com.fanixstudio.nestor.ui.label
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.theme.NestorTheme
import com.fanixstudio.nestor.ui.theme.isDark
import kotlinx.coroutines.launch

/** Asks which PC a widget is for, when it is placed or when it is changed. */
class ChooseComputerActivity : ComponentActivity() {
    private val widget by lazy { intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setResult(RESULT_CANCELED, answer())
        if (widget == AppWidgetManager.INVALID_APPWIDGET_ID) {
            finish()
            return
        }
        val app = application as NestorApp
        enableEdgeToEdge()
        setContent {
            val choices by app.preferences.choices.collectAsStateWithLifecycle()
            val state by app.nestor.state.collectAsStateWithLifecycle()
            val computers = state.snapshot?.computers.orEmpty()
            NestorTheme(isDark(choices.appearance)) {
                Surface(Modifier.fillMaxSize()) {
                    Column(Modifier.fillMaxSize().safeDrawingPadding().padding(20.dp)) {
                        if (computers.isEmpty()) {
                            val linked = state.link != null
                            Notice(
                                Pose.IDLE,
                                stringResource(if (linked) R.string.no_pc_title else R.string.widget_link_first),
                                stringResource(if (linked) R.string.no_pc_text else R.string.welcome_text).replace("**", "")
                            ) {
                                BigButton(stringResource(R.string.open_nestor), {
                                    startActivity(MainActivity.open(this@ChooseComputerActivity, Tab.COMPUTERS))
                                    finish()
                                })
                            }
                            return@Column
                        }
                        Text(
                            stringResource(R.string.widget_choose),
                            Modifier.padding(vertical = 16.dp).semantics {
                                heading()
                            },
                            style = MaterialTheme.typography.headlineLarge
                        )
                        LazyColumn {
                            itemsIndexed(computers) { i, computer ->
                                GroupLine(
                                    computer.name,
                                    Modifier.padding(bottom = 3.dp),
                                    stringResource(statusOf(computer, state.waiting[computer.id]).label()),
                                    groupShape(i, computers.size),
                                    onClick = { choose(computer.id) },
                                    leading = { Plate(R.drawable.ic_computer_filled) }
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    private fun choose(computer: String) {
        lifecycleScope.launch {
            choose(this@ChooseComputerActivity, GlanceAppWidgetManager(this@ChooseComputerActivity).getGlanceIdBy(widget), computer)
            setResult(RESULT_OK, answer())
            finish()
        }
    }

    private fun answer() = Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
}
