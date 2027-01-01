package com.fanixstudio.nestor.ui.nestor

import android.provider.Settings
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.width
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.util.lerp
import kotlin.math.PI
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin
import kotlinx.coroutines.launch

// Nestor, the otter of the logo: same drawing and same gestures as frontend/src/lib/components/nestor/nestor.svelte.

private val INK = Color(0xFF0C1716)
private val TEAR = Color(0xFFBFF3EC)
private const val LEFT = -14f
private const val TOP = -18f
private const val WIDTH = 128f
private const val HEIGHT = 120f

private fun path(drawn: String): Path = PathParser().parsePathString(drawn).toPath()

private val HEAD = path("M50 20C72 20 92 31 92 49C93 61 87 69 80 73C70 76 30 76 20 73C13 69 7 61 8 49C8 31 28 20 50 20Z")

/** Longer than on the website, so that it still reaches the edge when he jumps. */
private val TORSO = path("M20 73C17 82 11 91 5 104L-3 122L103 122L95 104C89 91 83 82 80 73L76 62L24 62Z")
private val NOSE = path("M39 54C39 49.5 61 49.5 61 54C61 58.5 54.5 61.5 50 61.5C45.5 61.5 39 58.5 39 54Z")
private val COLLAR = path("M27 75C38 83 62 83 73 75")
private val ARM = path("M83 88Q95 78 99 60")
private val LEFT_WHISKERS = path("M12 58L1 55M13 63L1 64.5")
private val RIGHT_WHISKERS = path("M88 58L99 55M87 63L99 64.5")
private val SPARK = path("M0 -5L1.3 -1.3L5 0L1.3 1.3L0 5L-1.3 1.3L-5 0L-1.3 -1.3Z")
private val DROP = path("M90 18C93 23 94 26 90 28C86 26 87 23 90 18Z")
private val DOTS = listOf(33f to 60f, 30f to 64.5f, 35f to 65.5f, 67f to 60f, 70f to 64.5f, 65f to 65.5f)

/** The numbers his face is drawn from, so that one expression turns into another. */
private class Face(
    /** 0: round eyes; 1: a closed line, bent by [ends] and [curve]. */
    val shut: Float,
    val ends: Float,
    val curve: Float,
    val eyeY: Float,
    val eye: Float,
    val brows: Float,
    val lens: Float,
    val mouth: FloatArray
) {
    fun towards(next: Face, step: Float) = Face(
        lerp(shut, next.shut, step),
        lerp(ends, next.ends, step),
        lerp(curve, next.curve, step),
        lerp(eyeY, next.eyeY, step),
        lerp(eye, next.eye, step),
        lerp(brows, next.brows, step),
        lerp(lens, next.lens, step),
        FloatArray(mouth.size) { lerp(mouth[it], next.mouth[it], step) }
    )
}

private val CALM_MOUTH = floatArrayOf(61f, 65.5f, 65.5f, 48f, 69.5f, 43f, 70.5f, 40f, 67.5f, 52f, 69.5f, 57f, 70.5f, 60f, 67.5f)
private val SMILE = floatArrayOf(61f, 64f, 70.5f, 47f, 70.5f, 44f, 69f, 41f, 66f, 53f, 70.5f, 56f, 69f, 59f, 66f)
private val WAVY = floatArrayOf(61f, 65f, 69f, 47.333f, 67f, 44.667f, 67f, 42f, 69f, 52.667f, 71f, 55.333f, 71f, 58f, 69f)
private val CALM = Face(0f, 44f, 44f, 43f, 4.6f, 0f, 0f, CALM_MOUTH)
private val JOY = Face(1f, 45.5f, 38.5f, 43f, 4.6f, 0f, 0f, SMILE)

private fun faceOf(pose: Pose): Face = when (pose) {
    Pose.IDLE -> CALM
    Pose.WAVE, Pose.HAPPY -> JOY
    Pose.SLEEP -> Face(1f, 42.5f, 47.5f, 43f, 4.6f, 0f, 0f, CALM_MOUTH)
    Pose.SEARCH -> Face(0f, 44f, 44f, 43f, 4.6f, 0f, 1f, CALM_MOUTH)
    Pose.OOPS -> Face(0f, 44f, 44f, 44f, 4f, 1f, 0f, WAVY)
}

private class Look(val pose: Pose, val face: Face, val moves: Moves)

/** How long Nestor moves before he rests, to spare the battery. A touch wakes him up. */
private const val AWAKE_SECONDS = 14f

@Composable
fun Nestor(pose: Pose, width: Dp, modifier: Modifier = Modifier, color: Color = MaterialTheme.colorScheme.primaryContainer) {
    val context = LocalContext.current
    val still = remember { Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f }
    var time by remember { mutableFloatStateOf(0f) }
    var touches by remember { mutableIntStateOf(0) }
    var cheering by remember { mutableStateOf(false) }
    val shown = if (cheering && pose != Pose.OOPS) Pose.HAPPY else pose
    var before by remember { mutableStateOf(Look(shown, faceOf(shown), Moves.STILL)) }
    val change = remember { Animatable(1f) }
    val energy = remember { Animatable(if (still) 0f else 1f) }
    val latest by rememberUpdatedState(shown)

    fun look(pose: Pose): Look {
        val step = change.value
        val moves = Moves.STILL.towards(movesOf(pose, time), energy.value)
        return Look(pose, before.face.towards(faceOf(pose), step), before.moves.towards(moves, step))
    }

    LaunchedEffect(shown) {
        if (before.pose == shown) return@LaunchedEffect
        before = look(before.pose)
        change.snapTo(0f)
        before = Look(shown, before.face, before.moves)
        change.animateTo(1f, tween(if (still) 0 else 380, easing = FastOutSlowInEasing))
    }
    LaunchedEffect(shown, touches) {
        if (still) return@LaunchedEffect
        launch { energy.animateTo(1f, tween(400)) }
        var last = withFrameNanos { it }
        var awake = 0f
        while (awake < AWAKE_SECONDS) {
            withFrameNanos {
                val step = (it - last) / 1_000_000_000f
                last = it
                awake += step
                time += min(step, .1f)
            }
            if (cheering && awake > CHEER_SECONDS) cheering = false
        }
        // Settles down while still moving, then stops asking for frames.
        launch { energy.animateTo(0f, tween(900)) }
        while (energy.value > 0f) withFrameNanos { time += .016f }
    }

    val touch = remember { MutableInteractionSource() }
    Canvas(
        modifier
            .width(width)
            .aspectRatio(WIDTH / HEIGHT)
            .clickable(touch, indication = null) {
                touches++
                cheering = !still
            }.clearAndSetSemantics {}
    ) {
        val look = look(latest)
        val arrival = if (before.pose == latest) change.value else 1f
        scale(size.width / WIDTH, pivot = Offset.Zero) {
            translate(-LEFT, -TOP) { clipRect(-40f, -40f, 140f, TOP + HEIGHT) { otter(look, color, time, arrival, energy.value) } }
        }
    }
}

private const val CHEER_SECONDS = 1.9f

private fun line(width: Float) = Stroke(width, cap = StrokeCap.Round, join = StrokeJoin.Round)

private fun DrawScope.otter(look: Look, color: Color, time: Float, arrival: Float, energy: Float) {
    val moves = look.moves
    withTransform({
        translate(0f, moves.jump)
        scale(moves.wide, moves.tall, Offset(50f, 100f))
    }) {
        if (look.pose == Pose.WAVE) {
            rotate(moves.arm + 150f * (1 - arrival), Offset(83f, 88f)) {
                drawPath(ARM, color, style = line(9f))
                rotate(moves.hand, Offset(99f, 60f)) { drawCircle(color, 7.5f, Offset(100f, 55f)) }
            }
        }
        scale(1f, moves.breath, Offset(50f, 100f)) {
            drawPath(TORSO, color)
            drawPath(COLLAR, INK, style = line(2.6f))
        }
        withTransform({
            translate(0f, moves.headY)
            rotate(moves.headTurn, Offset(50f, 72f))
        }) { head(look, color) }
    }
    when (look.pose) {
        Pose.HAPPY -> sparks(color, time, arrival, energy)
        Pose.OOPS -> tear(time, arrival, energy)
        Pose.SEARCH -> lens(color, time, arrival, energy)
        Pose.SLEEP -> dreams(color, time, energy)
        else -> Unit
    }
}

private fun DrawScope.head(look: Look, color: Color) {
    val moves = look.moves
    rotate(moves.whiskers, Offset(14f, 60f)) { drawPath(LEFT_WHISKERS, color, style = line(2.2f)) }
    rotate(-moves.whiskers, Offset(86f, 60f)) { drawPath(RIGHT_WHISKERS, color, style = line(2.2f)) }
    rotate(moves.leftEar, Offset(14f, 46f)) { drawCircle(color, 6.2f, Offset(11f, 40f)) }
    rotate(moves.rightEar, Offset(86f, 46f)) { drawCircle(color, 6.2f, Offset(89f, 40f)) }
    drawPath(HEAD, color)
    rotate(moves.leftEar, Offset(14f, 46f)) { drawCircle(INK, 2.6f, Offset(11.3f, 40.3f)) }
    rotate(moves.rightEar, Offset(86f, 46f)) { drawCircle(INK, 2.6f, Offset(88.7f, 40.3f)) }
    translate(moves.faceX, moves.faceY) {
        translate(moves.gazeX, moves.gazeY) {
            scale(1f, moves.lids, Offset(50f, 43f)) { eyes(look.face) }
            brows(look.face)
        }
        translate(moves.snoutX) { snout(look.face) }
    }
}

private fun DrawScope.eyes(face: Face) {
    // A round eye flattens into a line, then the line bends.
    val flat = min(1f, face.shut * 2)
    val bend = max(0f, face.shut * 2 - 1)
    if (bend > 0) {
        val half = lerp(3.2f, 5f, bend)
        val end = lerp(44f, face.ends, bend)
        for (x in listOf(35f, 65f)) {
            val lid = Path().apply {
                moveTo(x - half, end)
                quadraticTo(x, lerp(44f, face.curve, bend), x + half, end)
            }
            drawPath(lid, INK, style = line(2.8f))
        }
        return
    }
    val open = lerp(1f, 1.4f / face.eye, flat)
    for (x in listOf(35f, 65f)) {
        val big = if (x > 50) 1 + .42f * face.lens * (1 - flat) else 1f
        val wide = lerp(face.eye, 4.6f, flat) * big
        val tall = lerp(face.eye, 1.4f, flat) * big
        val y = lerp(face.eyeY, 44f, flat)
        drawOval(INK, Offset(x - wide, y - tall), Size(wide * 2, tall * 2))
        val glint = Size(2.6f * big, 2.6f * open * big)
        drawOval(
            Color.White,
            Offset(x + 1.6f * big - glint.width / 2, y - 1.7f * open * big - glint.height / 2),
            glint,
            alpha = max(
                0f,
                1.44f * open - .54f
            )
        )
    }
}

private fun DrawScope.brows(face: Face) {
    if (face.brows <= 0f) return
    val long = lerp(.25f, 1f, face.brows)
    val y = 39.25f - 4 * face.brows
    val out = 5 * long
    val rise = 1.75f * long
    val stroke = 2.4f * face.brows
    drawLine(INK, Offset(34 - out, y + rise), Offset(34 + out, y - rise), stroke, StrokeCap.Round)
    drawLine(INK, Offset(66 + out, y + rise), Offset(66 - out, y - rise), stroke, StrokeCap.Round)
}

private fun DrawScope.snout(face: Face) {
    for ((x, y) in DOTS) drawCircle(INK, 1.6f, Offset(x, y))
    drawPath(NOSE, INK)
    drawOval(Color.White, Offset(43.1f, 52f), Size(4.8f, 2.4f), alpha = .35f)
    val m = face.mouth
    val mouth = Path().apply {
        moveTo(50f, m[0])
        lineTo(50f, m[1])
        moveTo(50f, m[2])
        cubicTo(m[3], m[4], m[5], m[6], m[7], m[8])
        moveTo(50f, m[2])
        cubicTo(m[9], m[10], m[11], m[12], m[13], m[14])
    }
    drawPath(mouth, INK, style = line(2.6f))
}

private fun DrawScope.sparks(color: Color, time: Float, arrival: Float, energy: Float) {
    val places = listOf(Triple(2f, 22f, 1f), Triple(96f, 12f, 1.2f), Triple(107f, 38f, .8f))
    places.forEachIndexed { i, (x, y, size) ->
        val moment = ((time - .25f - .15f * i).mod(1.9f)) / 1.9f
        // At rest the sparks stay, still.
        val twinkle = lerp(1f, sin(moment * PI.toFloat()) * 1.15f, energy) * arrival
        withTransform({
            translate(x, y)
            rotate(90f * moment * energy, Offset.Zero)
            scale(size * twinkle, size * twinkle, Offset.Zero)
        }) { drawPath(SPARK, color) }
    }
}

private fun DrawScope.tear(time: Float, arrival: Float, energy: Float) {
    val moment = time.mod(3.2f) / 3.2f
    val fall = max(0f, (moment - .32f) / .68f)
    val seen = lerp(1f, if (moment < .24f) 0f else min((moment - .24f) / .08f, 1f) * (1 - fall), energy) * arrival
    translate(2 * fall * energy, 15 * fall * fall * energy) {
        drawPath(DROP, TEAR, alpha = seen)
        drawPath(DROP, INK, alpha = seen, style = line(1.4f))
    }
}

private fun DrawScope.lens(color: Color, time: Float, arrival: Float, energy: Float) {
    val away = 1 - arrival
    translate(46 * away + lensAt(time) * energy, 86 * away) {
        drawLine(INK, Offset(72.5f, 50.5f), Offset(87f, 65f), 9f, StrokeCap.Round)
        drawLine(color, Offset(72.5f, 50.5f), Offset(87f, 65f), 5.5f, StrokeCap.Round)
        drawCircle(Color.White, 10.5f, Offset(65f, 43f), alpha = .18f)
        drawCircle(INK, 10.5f, Offset(65f, 43f), style = Stroke(5.5f))
        drawCircle(color, 10.5f, Offset(65f, 43f), style = Stroke(2.4f))
    }
}

private fun DrawScope.dreams(color: Color, time: Float, energy: Float) {
    for (i in 0..2) {
        val moment = (time - 1.2f * i).mod(3.6f) / 3.6f
        val alpha = lerp(.8f, sin(moment * PI.toFloat()), energy)
        val side = (6f + 2 * i) * lerp(1f, .5f + .7f * moment, energy)
        translate(82f + 9 * i, lerp(12f - 10 * i, 14f - 9 * i - 20 * moment, energy)) {
            val z = Path().apply {
                lineTo(side, 0f)
                lineTo(0f, side)
                lineTo(side, side)
            }
            drawPath(z, color, alpha = alpha, style = line(side / 4.5f))
        }
    }
}
