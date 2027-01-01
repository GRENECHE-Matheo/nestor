package com.fanixstudio.nestor.ui.link

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.SystemClock
import android.provider.Settings
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.view.LifecycleCameraController
import androidx.camera.view.PreviewView
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.core.net.toUri
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.fanixstudio.nestor.R
import com.fanixstudio.nestor.server.NestorError
import com.fanixstudio.nestor.ui.BigButton
import com.fanixstudio.nestor.ui.Notice
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.sentence
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.ReaderException
import com.google.zxing.common.HybridBinarizer
import java.util.concurrent.Executors

@Composable
fun ScanScreen(link: LinkState, onBack: () -> Unit, onFound: (Invitation) -> Unit, onType: () -> Unit) {
    val context = LocalContext.current
    val activity = LocalActivity.current
    fun allowed() = ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED
    var camera by remember { mutableStateOf(allowed()) }
    var asked by remember { mutableStateOf(false) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        camera = it
        asked = true
    }
    LaunchedEffect(Unit) { if (!camera) ask.launch(Manifest.permission.CAMERA) }
    // Back from the settings of the phone.
    LifecycleResumeEffect(Unit) {
        camera = allowed()
        onPauseOrDispose {}
    }
    if (camera) {
        Viewfinder(link, onBack, onFound, onType)
        return
    }
    Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().padding(20.dp)) {
        IconButton(onBack) { Icon(painterResource(R.drawable.ic_back), stringResource(R.string.back)) }
        Notice(Pose.IDLE, stringResource(R.string.camera_title), stringResource(R.string.camera_text), Modifier.weight(1f)) {
            BigButton(
                stringResource(R.string.camera_allow),
                {
                    // Refused twice, Android no longer asks: only its settings can change that.
                    if (asked && activity?.shouldShowRequestPermissionRationale(Manifest.permission.CAMERA) == false) {
                        context.startActivity(
                            Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", context.packageName, null))
                        )
                    } else {
                        ask.launch(Manifest.permission.CAMERA)
                    }
                }
            )
            TextButton(onType) { Text(stringResource(R.string.type_code)) }
        }
    }
}

/** The phone may just be joining the Wi-Fi. */
private const val TRY_AGAIN = 5_000L

@Composable
private fun Viewfinder(link: LinkState, onBack: () -> Unit, onFound: (Invitation) -> Unit, onType: () -> Unit) {
    val context = LocalContext.current
    val owner = LocalLifecycleOwner.current
    val resources = LocalResources.current
    var torch by remember { mutableStateOf(false) }
    var stranger by remember { mutableStateOf(false) }
    var tried by remember { mutableStateOf<String?>(null) }
    var triedAt by remember { mutableLongStateOf(0) }
    val state by rememberUpdatedState(link)
    val found by rememberUpdatedState(onFound)
    val controller = remember { LifecycleCameraController(context) }
    DisposableEffect(owner) {
        val worker = Executors.newSingleThreadExecutor()
        controller.cameraSelector = CameraSelector.DEFAULT_BACK_CAMERA
        controller.setEnabledUseCases(LifecycleCameraController.IMAGE_ANALYSIS)
        controller.setImageAnalysisAnalyzer(
            worker,
            QrReader { text ->
                ContextCompat.getMainExecutor(context).execute {
                    val invitation = invitation(text.toUri())
                    stranger = invitation == null
                    // The same code stays in view for a while: it is only sent once, unless Nestor could not be reached.
                    val again = state.error is NestorError.Unreachable && SystemClock.elapsedRealtime() - triedAt > TRY_AGAIN
                    if (invitation != null && !state.busy && (text != tried || again)) {
                        tried = text
                        triedAt = SystemClock.elapsedRealtime()
                        found(invitation)
                    }
                }
            }
        )
        controller.bindToLifecycle(owner)
        onDispose {
            controller.unbind()
            worker.shutdown()
        }
    }
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        AndroidView({ PreviewView(it).apply { this.controller = controller } }, Modifier.fillMaxSize())
        Row(Modifier.fillMaxWidth().statusBarsPadding().padding(8.dp), Arrangement.SpaceBetween) {
            IconButton(onBack) { Icon(painterResource(R.drawable.ic_back), stringResource(R.string.back), tint = Color.White) }
            if (context.packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_FLASH)) {
                IconButton({
                    torch = !torch
                    controller.enableTorch(torch)
                }) {
                    Icon(
                        painterResource(if (torch) R.drawable.ic_torch_off else R.drawable.ic_torch_on),
                        stringResource(if (torch) R.string.torch_off else R.string.torch_on),
                        tint = Color.White
                    )
                }
            }
        }
        Corners(Modifier.align(Alignment.Center).padding(bottom = 120.dp))
        Column(
            Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .clip(RoundedCornerShape(topStart = 30.dp, topEnd = 30.dp))
                .background(MaterialTheme.colorScheme.surfaceContainerLow)
                .navigationBarsPadding()
                .padding(24.dp)
        ) {
            Text(stringResource(R.string.aim_title), Modifier.semantics { heading() }, style = MaterialTheme.typography.headlineSmall)
            val error = link.error?.sentence(resources) ?: if (stranger) stringResource(R.string.not_nestor_qr) else null
            Text(
                if (link.busy) stringResource(R.string.linking) else error ?: stringResource(R.string.aim_text),
                Modifier.padding(top = 8.dp).semantics { liveRegion = LiveRegionMode.Polite },
                color = if (error != null && !link.busy) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                style = MaterialTheme.typography.bodyLarge
            )
            TextButton(onType, Modifier.padding(top = 4.dp).offset(x = (-12).dp)) { Text(stringResource(R.string.type_code)) }
        }
    }
}

@Composable
private fun Corners(modifier: Modifier) {
    val color = MaterialTheme.colorScheme.primaryContainer
    Canvas(modifier.size(248.dp)) {
        val round = 28.dp.toPx()
        val straight = 30.dp.toPx()
        val stroke = Stroke(5.dp.toPx(), cap = StrokeCap.Round)
        for ((right, bottom) in listOf(false to false, true to false, false to true, true to true)) {
            val x = if (right) size.width else 0f
            val y = if (bottom) size.height else 0f
            val inX = if (right) -1 else 1
            val inY = if (bottom) -1 else 1
            val start = if (bottom) (if (right) 0f else 90f) else (if (right) 270f else 180f)
            drawArc(
                color,
                start,
                90f,
                false,
                Offset(if (right) x - 2 * round else x, if (bottom) y - 2 * round else y),
                Size(
                    2 * round,
                    2 * round
                ),
                style = stroke
            )
            drawLine(color, Offset(x + inX * round, y), Offset(x + inX * (round + straight), y), stroke.width, StrokeCap.Round)
            drawLine(color, Offset(x, y + inY * round), Offset(x, y + inY * (round + straight)), stroke.width, StrokeCap.Round)
        }
    }
}

/** Reads QR codes on the phone itself: no image leaves it. */
private class QrReader(private val onText: (String) -> Unit) : ImageAnalysis.Analyzer {
    private val reader = MultiFormatReader().apply {
        setHints(
            mapOf(
                DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                DecodeHintType.TRY_HARDER to true
            )
        )
    }
    private var pixels = ByteArray(0)

    override fun analyze(image: ImageProxy) = image.use {
        val plane = it.planes[0]
        val buffer = plane.buffer
        if (pixels.size != buffer.remaining()) pixels = ByteArray(buffer.remaining())
        buffer.get(pixels)
        // The last line may stop before the end of its row.
        val height = minOf(it.height, pixels.size / plane.rowStride)
        val light = PlanarYUVLuminanceSource(pixels, plane.rowStride, height, 0, 0, minOf(it.width, plane.rowStride), height, false)
        try {
            onText(reader.decodeWithState(BinaryBitmap(HybridBinarizer(light))).text)
        } catch (_: ReaderException) {
            // Nothing to read in this image.
        } finally {
            reader.reset()
        }
    }
}
