package com.fanixstudio.nestor.ui

import androidx.annotation.DrawableRes
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonColors
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ButtonShapes
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalTextStyle
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.ripple
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.fanixstudio.nestor.ui.nestor.Nestor
import com.fanixstudio.nestor.ui.nestor.Pose
import com.fanixstudio.nestor.ui.theme.Ink

// The few shapes every screen is made of.

/** Wider than this, a line of text or a button is hard to read: tablets and unfolded phones keep a column. */
val ColumnWidth = 560.dp

/** « Open **My account** »: what is between stars is bold. */
fun starred(text: String): AnnotatedString = buildAnnotatedString {
    text.split("**").forEachIndexed { i, part ->
        if (i % 2 ==
            0
        ) {
            append(part)
        } else {
            withStyle(SpanStyle(fontWeight = FontWeight.SemiBold)) { append(part) }
        }
    }
}

@Composable
fun SectionTitle(text: String, modifier: Modifier = Modifier) {
    Text(
        text,
        modifier.padding(start = 6.dp, top = 24.dp, bottom = 12.dp).semantics { heading() },
        style = MaterialTheme.typography.titleLarge.copy(fontSize = 19.sp)
    )
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun Plate(
    @DrawableRes icon: Int,
    background: Color = MaterialTheme.colorScheme.secondaryContainer,
    tint: Color = MaterialTheme.colorScheme.primary
) {
    Box(Modifier.size(44.dp).clip(CircleShape).background(background), Alignment.Center) {
        Icon(painterResource(icon), null, Modifier.size(24.dp), tint)
    }
}

/** The corners of a line inside a group: round outside, almost square between two lines. */
fun groupShape(index: Int, count: Int): Shape {
    val top = if (index == 0) 26.dp else 6.dp
    val bottom = if (index == count - 1) 26.dp else 6.dp
    return RoundedCornerShape(top, top, bottom, bottom)
}

@Composable
fun GroupLine(
    title: String,
    modifier: Modifier = Modifier,
    text: String? = null,
    shape: Shape = groupShape(0, 1),
    titleColor: Color = Color.Unspecified,
    onClick: (() -> Unit)? = null,
    leading: (@Composable () -> Unit)? = null,
    trailing: (@Composable RowScope.() -> Unit)? = null
) {
    Row(
        modifier
            .fillMaxWidth()
            .clip(shape)
            .background(MaterialTheme.colorScheme.surfaceBright)
            .then(if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier)
            .heightIn(min = 68.dp)
            .padding(horizontal = 16.dp, vertical = 14.dp),
        Arrangement.spacedBy(14.dp),
        Alignment.CenterVertically
    ) {
        leading?.invoke()
        Column(Modifier.weight(1f)) {
            Text(title, color = titleColor, style = MaterialTheme.typography.titleMedium)
            if (text != null) Text(text, color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
        }
        trailing?.invoke(this)
    }
}

/** A word that never breaks: it gets smaller on a narrow phone, or with a large text. */
@Composable
fun OneLine(text: String, modifier: Modifier = Modifier, color: Color = Color.Unspecified, style: TextStyle = LocalTextStyle.current) {
    Text(
        text,
        modifier,
        color,
        autoSize = TextAutoSize.StepBased(minFontSize = 8.sp, maxFontSize = style.fontSize, stepSize = .5.sp),
        maxLines = 1,
        softWrap = false,
        style = style
    )
}

/** The button gets squarer under the finger. */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun BigButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    @DrawableRes icon: Int? = null,
    enabled: Boolean = true,
    colors: ButtonColors = ButtonDefaults.buttonColors()
) {
    Button(
        onClick,
        ButtonShapes(CircleShape, RoundedCornerShape(18.dp)),
        modifier.fillMaxWidth().heightIn(min = 60.dp),
        enabled,
        colors,
        contentPadding = PaddingValues(horizontal = 20.dp, vertical = 8.dp)
    ) {
        if (icon != null) {
            Icon(painterResource(icon), null, Modifier.size(24.dp))
            Spacer(Modifier.width(10.dp))
        }
        Text(text, style = MaterialTheme.typography.titleMedium.copy(fontSize = 17.sp), textAlign = TextAlign.Center)
    }
}

class Action(val text: String, @param:DrawableRes val icon: Int, val onClick: () -> Unit)

/** What can be done, side by side with the icon above the word, or one under the other when the words would be too small. */
@Composable
fun ActionTiles(actions: List<Action>, ink: Ink, enabled: Boolean) {
    val measurer = rememberTextMeasurer()
    val style = MaterialTheme.typography.labelLarge
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        val room = with(LocalDensity.current) { ((maxWidth - 8.dp * (actions.size - 1)) / actions.size - 8.dp).toPx() }
        val widest =
            remember(actions.map { it.text }, style) { actions.maxOf { measurer.measure(it.text, style, maxLines = 1).size.width } }
        // All the words get smaller together, down to what stays easy to read.
        val fit = (room / widest).coerceAtMost(1f)
        if (fit >= SMALLEST_FIT) {
            Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(8.dp)) {
                for (action in actions) {
                    ActionTile(action, ink, enabled, Modifier.weight(1f)) {
                        Column(
                            Modifier.fillMaxWidth().heightIn(min = 84.dp).padding(horizontal = 4.dp, vertical = 12.dp),
                            Arrangement.spacedBy(6.dp, Alignment.CenterVertically),
                            Alignment.CenterHorizontally
                        ) {
                            Icon(painterResource(action.icon), null, Modifier.size(26.dp), ink.text)
                            Text(
                                action.text,
                                color = ink.text,
                                maxLines = 1,
                                softWrap = false,
                                style = style.copy(
                                    fontSize =
                                        style.fontSize * fit
                                )
                            )
                        }
                    }
                }
            }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                for (action in actions) {
                    ActionTile(action, ink, enabled, Modifier.fillMaxWidth()) {
                        Row(
                            Modifier.heightIn(min = 60.dp).padding(horizontal = 20.dp, vertical = 12.dp),
                            Arrangement.spacedBy(14.dp),
                            Alignment.CenterVertically
                        ) {
                            Icon(painterResource(action.icon), null, Modifier.size(26.dp), ink.text)
                            Text(action.text, color = ink.text, style = style)
                        }
                    }
                }
            }
        }
    }
}

private const val SMALLEST_FIT = .8f

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun ActionTile(action: Action, ink: Ink, enabled: Boolean, modifier: Modifier, content: @Composable () -> Unit) {
    val touch = remember { MutableInteractionSource() }
    val pressed by touch.collectIsPressedAsState()
    val corner by animateDpAsState(if (pressed) 12.dp else 24.dp, MaterialTheme.motionScheme.fastSpatialSpec(), label = "corner")
    Box(
        modifier
            .clip(RoundedCornerShape(corner.coerceAtLeast(0.dp)))
            .background(ink.halo)
            .clickable(touch, ripple(), enabled, role = Role.Button, onClick = action.onClick)
            .alpha(if (enabled) 1f else .5f)
    ) { content() }
}

/** A page with nothing to list: Nestor says why. */
@Composable
fun Notice(pose: Pose, title: String, text: String, modifier: Modifier = Modifier, action: @Composable ColumnScope.() -> Unit = {}) {
    Column(modifier.fillMaxWidth().padding(horizontal = 28.dp, vertical = 40.dp), Arrangement.Center, Alignment.CenterHorizontally) {
        Nestor(pose, 148.dp)
        Text(
            title,
            Modifier.padding(top = 20.dp).semantics {
                heading()
            },
            style = MaterialTheme.typography.headlineSmall,
            textAlign = TextAlign.Center
        )
        Text(
            text,
            Modifier.widthIn(max = 420.dp).padding(top = 8.dp, bottom = 20.dp),
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            style = MaterialTheme.typography.bodyLarge,
            textAlign = TextAlign.Center
        )
        action()
    }
}
