package com.fanixstudio.nestor.ui.nestor

import androidx.compose.ui.util.lerp

enum class Pose { IDLE, WAVE, HAPPY, OOPS, SLEEP, SEARCH }

/** A gesture that loops: where it stands at each moment of its period, from 0 to 1, as in the keyframes of the website. */
private class Loop(private val seconds: Float, private val delay: Float, private vararg val keys: Pair<Float, Float>) {
    fun at(time: Float): Float {
        val moment = (time - delay).mod(seconds) / seconds
        val next = keys.indexOfFirst { it.first >= moment }
        if (next <= 0) return if (next == 0) keys.first().second else keys.last().second
        val (from, start) = keys[next - 1]
        val (to, end) = keys[next]
        val step = (moment - from) / (to - from)
        return lerp(start, end, step * step * (3 - 2 * step))
    }
}

private fun loop(seconds: Float, vararg keys: Pair<Float, Float>, delay: Float = 0f) = Loop(seconds, delay, *keys)

/** Where every part of Nestor is at a given moment, in the units of his drawing (100 wide). */
class Moves(
    val jump: Float = 0f,
    val wide: Float = 1f,
    val tall: Float = 1f,
    val breath: Float = 1f,
    val headTurn: Float = 0f,
    val headY: Float = 0f,
    val faceX: Float = 0f,
    val faceY: Float = 0f,
    val snoutX: Float = 0f,
    val gazeX: Float = 0f,
    val gazeY: Float = 0f,
    val lids: Float = 1f,
    val leftEar: Float = 0f,
    val rightEar: Float = 0f,
    val whiskers: Float = 0f,
    val arm: Float = 8f,
    val hand: Float = 0f,
) {
    /** From one gesture to the next without a jump. */
    fun towards(next: Moves, step: Float) =
        Moves(
            lerp(jump, next.jump, step),
            lerp(wide, next.wide, step),
            lerp(tall, next.tall, step),
            lerp(breath, next.breath, step),
            lerp(headTurn, next.headTurn, step),
            lerp(headY, next.headY, step),
            lerp(faceX, next.faceX, step),
            lerp(faceY, next.faceY, step),
            lerp(snoutX, next.snoutX, step),
            lerp(gazeX, next.gazeX, step),
            lerp(gazeY, next.gazeY, step),
            lerp(lids, next.lids, step),
            lerp(leftEar, next.leftEar, step),
            lerp(rightEar, next.rightEar, step),
            lerp(whiskers, next.whiskers, step),
            lerp(arm, next.arm, step),
            lerp(hand, next.hand, step),
        )

    companion object {
        val STILL = Moves()
    }
}

private val breathe = loop(3.6f, 0f to 1f, .5f to 1.028f, 1f to 1f)
private val ride = loop(3.6f, 0f to 0f, .5f to -.9f, 1f to 0f)
private val blink = loop(5.5f, 0f to 1f, .07f to 1f, .085f to .08f, .1f to 1f, .58f to 1f, .595f to .08f, .61f to 1f, .63f to 1f, .645f to .08f, .66f to 1f, 1f to 1f, delay = 1f)
private val flickRight = loop(4.7f, 0f to 0f, .8f to 0f, .84f to 16f, .88f to -5f, .92f to 7f, .96f to -2f, 1f to 0f)
private val flickLeft = loop(7.3f, 0f to 0f, .8f to 0f, .84f to -16f, .88f to 5f, .92f to -7f, .96f to 2f, 1f to 0f, delay = -3f)
private val sway = loop(4.2f, 0f to -1.6f, .5f to 1.6f, 1f to -1.6f)

private val look = loop(9f, 0f to 0f, .06f to 0f, .18f to 1f, .4f to 1f, .48f to 0f, .54f to 0f, .66f to -1f, .88f to -1f, .96f to 0f, 1f to 0f)
private val lookFace = loop(9f, 0f to 0f, .06f to 0f, .18f to 1f, .4f to 1f, .48f to 0f, .54f to 0f, .66f to -1f, .88f to -1f, .96f to 0f, 1f to 0f, delay = .12f)

private val waveArm = loop(2.6f, 0f to 8f, .08f to 8f, .18f to 0f, .28f to 22f, .38f to 1f, .48f to 19f, .58f to 8f, 1f to 8f)
private val waveHand = loop(2.6f, 0f to 0f, .1f to 0f, .2f to 12f, .3f to -12f, .4f to 10f, .5f to -8f, .6f to 3f, .66f to 0f, 1f to 0f, delay = .08f)
private val tilt = loop(2.6f, 0f to 0f, .16f to 1f, .62f to 1f, 1f to 0f)

private val jumpUp = loop(1.9f, 0f to 0f, .1f to 1.5f, .28f to -10f, .38f to -11f, .5f to 0f, .56f to 1f, .66f to 0f, 1f to 0f)
private val jumpWide = loop(1.9f, 0f to 1f, .1f to 1.05f, .28f to .96f, .38f to 1f, .5f to .97f, .56f to 1.06f, .66f to .99f, .74f to 1.005f, .82f to 1f, 1f to 1f)
private val jumpTall = loop(1.9f, 0f to 1f, .1f to .93f, .28f to 1.05f, .38f to 1f, .5f to 1.03f, .56f to .93f, .66f to 1.015f, .74f to .995f, .82f to 1f, 1f to 1f)
private val jumpFace = loop(1.9f, 0f to 0f, .1f to .8f, .28f to -1.2f, .38f to -1.2f, .56f to .8f, .66f to 0f, 1f to 0f)
private val flop = loop(1.9f, 0f to 0f, .5f to 0f, .58f to 15f, .66f to -6f, .74f to 2f, .82f to 0f, 1f to 0f)

private val sink = loop(3.2f, 0f to 0f, .08f to 0f, .22f to 1f, .62f to 1f, .78f to .55f, 1f to .55f)
private val glanceAway = loop(3.2f, 0f to 0f, .1f to 0f, .24f to 1f, .58f to 1f, .72f to .15f, 1f to .15f)
private val sadBlink = loop(3.2f, 0f to 1f, .63f to 1f, .65f to .1f, .67f to 1f, 1f to 1f)

private val deepBreath = loop(4.5f, 0f to 1f, .45f to 1.04f, 1f to 1f)
private val doze = loop(6f, 0f to 0f, .7f to 1f, .78f to 0f, 1f to 0f)

private val seek = loop(3.4f, 0f to 1f, .08f to 1f, .5f to -1f, .58f to -1f, 1f to 1f, delay = .2f)

fun movesOf(pose: Pose, time: Float): Moves =
    when (pose) {
        Pose.IDLE ->
            Moves(
                breath = breathe.at(time),
                headTurn = 1.1f * look.at(time),
                headY = ride.at(time),
                faceX = 2.2f * lookFace.at(time),
                snoutX = 1.3f * lookFace.at(time),
                gazeX = 1.8f * look.at(time + .15f),
                lids = blink.at(time),
                leftEar = flickLeft.at(time),
                rightEar = flickRight.at(time),
                whiskers = sway.at(time),
            )
        Pose.WAVE ->
            Moves(
                breath = breathe.at(time),
                headTurn = 2.5f * tilt.at(time),
                headY = ride.at(time),
                faceX = 1.6f * tilt.at(time - .06f),
                leftEar = flickLeft.at(time),
                rightEar = flickRight.at(time),
                whiskers = sway.at(time),
                arm = waveArm.at(time),
                hand = waveHand.at(time),
            )
        Pose.HAPPY ->
            Moves(
                jump = jumpUp.at(time),
                wide = jumpWide.at(time),
                tall = jumpTall.at(time),
                faceY = jumpFace.at(time),
                leftEar = -flop.at(time),
                rightEar = flop.at(time),
                whiskers = sway.at(time),
            )
        Pose.OOPS ->
            Moves(
                tall = 1f + .015f * sink.at(time),
                headTurn = -1.6f * sink.at(time),
                headY = 2.4f * sink.at(time),
                faceX = -2.4f * glanceAway.at(time),
                faceY = glanceAway.at(time),
                snoutX = -1.2f * glanceAway.at(time),
                gazeX = -1.6f * glanceAway.at(time),
                gazeY = 1.4f * glanceAway.at(time),
                lids = sadBlink.at(time),
                leftEar = -29f,
                rightEar = 29f,
                whiskers = sway.at(time),
            )
        Pose.SLEEP ->
            Moves(breath = deepBreath.at(time), headTurn = -1f - 1.6f * doze.at(time), headY = 1.6f * doze.at(time), faceY = 2.6f * doze.at(time), whiskers = .5f * sway.at(time))
        Pose.SEARCH ->
            Moves(
                breath = breathe.at(time),
                headTurn = 1.2f * seek.at(time - .1f),
                headY = ride.at(time),
                faceX = 2f * seek.at(time - .05f),
                snoutX = 1.1f * seek.at(time - .05f),
                gazeX = 2f * seek.at(time),
                lids = blink.at(time),
                leftEar = flickLeft.at(time),
                rightEar = flickRight.at(time),
                whiskers = sway.at(time),
            )
    }

/** The magnifying glass follows the eye it covers, from left to right. */
fun lensAt(time: Float): Float = 4f * seek.at(time)
