package com.fanixstudio.nestor.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.MaterialExpressiveTheme
import androidx.compose.material3.MotionScheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.Typography
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.text.ExperimentalTextApi
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import com.fanixstudio.nestor.Appearance
import com.fanixstudio.nestor.R

@OptIn(ExperimentalTextApi::class)
private val MonaSans =
    FontFamily(
        listOf(FontWeight.Normal, FontWeight.Medium, FontWeight.SemiBold, FontWeight.Bold).map {
            Font(R.font.mona_sans, it, variationSettings = FontVariation.Settings(FontVariation.weight(it.weight)))
        }
    )

private val NestorTypography = Typography().run {
    fun TextStyle.mona(weight: FontWeight = FontWeight.Normal) = copy(fontFamily = MonaSans, fontWeight = weight)
    copy(
        headlineLarge = headlineLarge.mona(FontWeight.Bold).copy(fontSize = 32.sp, lineHeight = 37.sp, letterSpacing = (-0.02).em),
        headlineMedium = headlineMedium.mona(FontWeight.Bold).copy(fontSize = 26.sp, lineHeight = 32.sp, letterSpacing = (-0.015).em),
        headlineSmall = headlineSmall.mona(FontWeight.SemiBold).copy(fontSize = 22.sp, lineHeight = 28.sp, letterSpacing = (-0.01).em),
        titleLarge = titleLarge.mona(FontWeight.SemiBold),
        titleMedium = titleMedium.mona(FontWeight.SemiBold).copy(letterSpacing = 0.sp),
        titleSmall = titleSmall.mona(FontWeight.SemiBold).copy(letterSpacing = 0.sp),
        bodyLarge = bodyLarge.mona().copy(letterSpacing = 0.sp),
        bodyMedium = bodyMedium.mona().copy(letterSpacing = 0.sp),
        bodySmall = bodySmall.mona().copy(letterSpacing = 0.sp),
        labelLarge = labelLarge.mona(FontWeight.SemiBold).copy(fontSize = 15.sp, letterSpacing = 0.sp),
        labelMedium = labelMedium.mona(FontWeight.Medium).copy(letterSpacing = 0.sp),
        labelSmall = labelSmall.mona(FontWeight.Medium).copy(letterSpacing = 0.sp)
    )
}

private val NestorShapes =
    Shapes(
        small = RoundedCornerShape(14.dp),
        medium = RoundedCornerShape(24.dp),
        large = RoundedCornerShape(30.dp),
        extraLarge = RoundedCornerShape(36.dp)
    )

/** Whether the app is drawn for a dark background, for the images that come in two versions. */
val LocalDark = staticCompositionLocalOf { false }

val LocalInks = staticCompositionLocalOf { LightInks }

@Composable
fun isDark(appearance: Appearance): Boolean = when (appearance) {
    Appearance.AUTO -> isSystemInDarkTheme()
    Appearance.LIGHT -> false
    Appearance.DARK -> true
}

@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun NestorTheme(dark: Boolean, content: @Composable () -> Unit) {
    CompositionLocalProvider(LocalDark provides dark, LocalInks provides if (dark) DarkInks else LightInks) {
        MaterialExpressiveTheme(
            colorScheme = if (dark) DarkColors else LightColors,
            motionScheme = MotionScheme.expressive(),
            shapes = NestorShapes,
            typography = NestorTypography,
            content = content
        )
    }
}
