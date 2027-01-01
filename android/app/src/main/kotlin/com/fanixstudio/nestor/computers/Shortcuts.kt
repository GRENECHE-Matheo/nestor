package com.fanixstudio.nestor.computers

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.widget.Toast
import androidx.annotation.DrawableRes
import androidx.core.content.pm.ShortcutInfoCompat
import androidx.core.content.pm.ShortcutManagerCompat
import androidx.core.graphics.drawable.IconCompat
import com.fanixstudio.nestor.MainActivity
import com.fanixstudio.nestor.NestorApp
import com.fanixstudio.nestor.NestorState
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.Tab
import com.fanixstudio.nestor.inChosenLanguage
import com.fanixstudio.nestor.server.Computer
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.server.Permission
import com.fanixstudio.nestor.ui.sentence
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private const val MAX_WAKE_SHORTCUTS = 3

/** « Turn on … » and « My PCs », shown by a long press on the icon of the app; each can be dragged to the home screen. */
fun publishShortcuts(context: Context, state: NestorState) {
    val computers = if (state.may(Permission.CONTROL_COMPUTERS)) state.snapshot?.computers.orEmpty() else emptyList()
    val wake = computers.take(MAX_WAKE_SHORTCUTS).mapIndexed { i, computer -> wakeShortcut(context, computer, i) }
    val list =
        shortcut(
            context,
            "computers",
            context.getString(R.string.tab_computers),
            R.drawable.ic_shortcut_computer,
            wake.size,
            MainActivity.open(context, Tab.COMPUTERS)
        )
    val wanted = if (state.snapshot?.computers == null) emptyList() else wake + list
    val current = ShortcutManagerCompat.getDynamicShortcuts(context)
    if (current.associate { it.id to it.shortLabel } !=
        wanted.associate { it.id to it.shortLabel }
    ) {
        ShortcutManagerCompat.setDynamicShortcuts(context, wanted)
    }
    // One that was dragged to the home screen stays there, greyed out, once its PC is gone.
    val gone =
        ShortcutManagerCompat.getShortcuts(context, ShortcutManagerCompat.FLAG_MATCH_PINNED).map { it.id } - wanted.map { it.id }.toSet() -
            computers.map { wakeId(it.id) }.toSet()
    if (gone.isNotEmpty()) ShortcutManagerCompat.disableShortcuts(context, gone, context.getString(R.string.widget_gone))
}

private fun wakeId(computer: String?) = "wake:$computer"

private fun wakeShortcut(context: Context, computer: Computer, rank: Int): ShortcutInfoCompat {
    val wake = Intent(Intent.ACTION_RUN, null, context, WakeActivity::class.java).putExtra(WakeActivity.COMPUTER, computer.id)
    return shortcut(
        context,
        wakeId(computer.id),
        context.getString(R.string.shortcut_wake, computer.name),
        R.drawable.ic_shortcut_power,
        rank,
        wake
    )
}

private fun shortcut(context: Context, id: String, label: String, @DrawableRes icon: Int, rank: Int, intent: Intent) =
    ShortcutInfoCompat.Builder(
        context,
        id
    ).setShortLabel(label).setIcon(IconCompat.createWithResource(context, icon)).setRank(rank).setIntent(intent).build()

/** Turns a PC on without opening the app, and says so. */
class WakeActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val app = application as NestorApp
        val id = intent.getStringExtra(COMPUTER)
        ShortcutManagerCompat.reportShortcutUsed(this, wakeId(id))
        app.scope.launch {
            val texts = app.inChosenLanguage()
            val computer = app.nestor.state.value.snapshot?.computers?.find { it.id == id }
            val said =
                try {
                    when {
                        app.nestor.state.value.link == null -> texts.getString(R.string.widget_link_first)

                        computer == null -> texts.getString(R.string.widget_gone)

                        else -> {
                            app.nestor.wake(computer)
                            texts.getString(R.string.pc_wake_sent, computer.name)
                        }
                    }
                } catch (error: NestorError) {
                    error.sentence(texts.resources)
                }
            withContext(Dispatchers.Main) { Toast.makeText(app, said, Toast.LENGTH_LONG).show() }
        }
        finish()
    }

    companion object {
        const val COMPUTER = "computer"
    }
}
