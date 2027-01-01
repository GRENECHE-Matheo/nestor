package com.fanixstudio.nestor

import android.app.Application
import androidx.glance.appwidget.updateAll
import coil3.ImageLoader
import coil3.PlatformContext
import coil3.SingletonImageLoader
import coil3.network.okhttp.OkHttpNetworkFetcherFactory
import coil3.request.crossfade
import com.fanixstudio.nestor.apps.IconCatalog
import com.fanixstudio.nestor.computers.publishShortcuts
import com.fanixstudio.nestor.watch.Notifications
import com.fanixstudio.nestor.watch.planWatch
import com.fanixstudio.nestor.widget.ComputerWidget
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient

class NestorApp :
    Application(),
    SingletonImageLoader.Factory {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    val preferences by lazy { Preferences(this) }
    val nestor by lazy { Nestor(this) }
    val notifications by lazy { Notifications(this) }

    /** For the images: this client never sees the key of the phone. */
    private val imageHttp by lazy { OkHttpClient() }
    val icons by lazy { IconCatalog(imageHttp, File(cacheDir, "icons.json")) }

    override fun onCreate() {
        super.onCreate()
        notifications.createChannels()
        scope.launch {
            nestor.state.map {
                listOf(it.link?.id, it.snapshot?.computers, it.waiting, it.trouble == null)
            }.distinctUntilChanged().collect {
                ComputerWidget().updateAll(this@NestorApp)
                publishShortcuts(inChosenLanguage(), nestor.state.value)
            }
        }
        scope.launch {
            combine(
                nestor.state.map {
                    it.link?.id
                },
                preferences.choices.map { it.alerts },
                ::Pair
            ).distinctUntilChanged().collect { planWatch(this@NestorApp) }
        }
    }

    override fun newImageLoader(context: PlatformContext): ImageLoader =
        ImageLoader.Builder(context).components { add(OkHttpNetworkFetcherFactory(callFactory = { imageHttp })) }.crossfade(true).build()
}
