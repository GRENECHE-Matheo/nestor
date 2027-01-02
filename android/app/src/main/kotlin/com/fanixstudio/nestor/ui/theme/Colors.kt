package com.fanixstudio.nestor.ui.theme

import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.ui.graphics.Color

// Material 3 "fidelity" scheme of Nestor's turquoise, #00BEAC. The page is slightly tinted and the cards, in surfaceBright, stand out.

internal val LightColors = lightColorScheme(
    primary = Color(0xFF006A60),
    onPrimary = Color(0xFFFFFFFF),
    primaryContainer = Color(0xFF00BEAC),
    onPrimaryContainer = Color(0xFF00473F),
    inversePrimary = Color(0xFF45DCC9),
    secondary = Color(0xFF36675F),
    onSecondary = Color(0xFFFFFFFF),
    secondaryContainer = Color(0xFFB9EDE3),
    onSecondaryContainer = Color(0xFF28554E),
    tertiary = Color(0xFF9D4322),
    onTertiary = Color(0xFFFFFFFF),
    tertiaryContainer = Color(0xFFFB8B64),
    onTertiaryContainer = Color(0xFF722404),
    background = Color(0xFFEEF3F1),
    onBackground = Color(0xFF161D1C),
    surface = Color(0xFFEEF3F1),
    onSurface = Color(0xFF161D1C),
    surfaceVariant = Color(0xFFD7E6E2),
    onSurfaceVariant = Color(0xFF3C4A47),
    surfaceTint = Color(0xFF006A60),
    inverseSurface = Color(0xFF2B3230),
    inverseOnSurface = Color(0xFFEBF2EF),
    error = Color(0xFFBA1A1A),
    onError = Color(0xFFFFFFFF),
    errorContainer = Color(0xFFFFDAD6),
    onErrorContainer = Color(0xFF93000A),
    outline = Color(0xFF6C7A77),
    outlineVariant = Color(0xFFBBCAC6),
    scrim = Color(0xFF000000),
    surfaceBright = Color(0xFFFFFFFF),
    surfaceDim = Color(0xFFD4DCD9),
    surfaceContainer = Color(0xFFE6ECEA),
    surfaceContainerHigh = Color(0xFFDFE6E3),
    surfaceContainerHighest = Color(0xFFD8DFDC),
    surfaceContainerLow = Color(0xFFF7FAF9),
    surfaceContainerLowest = Color(0xFFFFFFFF)
)

internal val DarkColors = darkColorScheme(
    primary = Color(0xFF45DCC9),
    onPrimary = Color(0xFF003731),
    primaryContainer = Color(0xFF00BEAC),
    onPrimaryContainer = Color(0xFF00473F),
    inversePrimary = Color(0xFF006A60),
    secondary = Color(0xFF9ED0C7),
    onSecondary = Color(0xFF003731),
    secondaryContainer = Color(0xFF1C4F48),
    onSecondaryContainer = Color(0xFFC3E9E1),
    tertiary = Color(0xFFFFB59C),
    onTertiary = Color(0xFF5C1900),
    tertiaryContainer = Color(0xFFFB8B64),
    onTertiaryContainer = Color(0xFF722404),
    background = Color(0xFF0B100F),
    onBackground = Color(0xFFDDE4E1),
    surface = Color(0xFF0B100F),
    onSurface = Color(0xFFDDE4E1),
    surfaceVariant = Color(0xFF3C4A47),
    onSurfaceVariant = Color(0xFFBBCAC6),
    surfaceTint = Color(0xFF45DCC9),
    inverseSurface = Color(0xFFDDE4E1),
    inverseOnSurface = Color(0xFF2B3230),
    error = Color(0xFFFFB4AB),
    onError = Color(0xFF690005),
    errorContainer = Color(0xFF93000A),
    onErrorContainer = Color(0xFFFFDAD6),
    outline = Color(0xFF859490),
    outlineVariant = Color(0xFF3C4A47),
    scrim = Color(0xFF000000),
    surfaceBright = Color(0xFF1B2221),
    surfaceDim = Color(0xFF0B100F),
    surfaceContainer = Color(0xFF181E1D),
    surfaceContainerHigh = Color(0xFF242B2A),
    surfaceContainerHighest = Color(0xFF2F3635),
    surfaceContainerLow = Color(0xFF141A19),
    surfaceContainerLowest = Color(0xFF090F0E)
)

/** A strong background, and what is written on it. */
class Ink(val back: Color, val text: Color, val soft: Color, val halo: Color)

/** What Material has no role for: the mood of the home page, and a PC that is on. */
class NestorInks(val calm: Ink, val alarm: Ink, val on: Ink)

private val Coral = Ink(back = Color(0xFFFF9A76), text = Color(0xFF431300), soft = Color(0xFF64220A), halo = Color(0xFFFFB398))
private val Turquoise = Ink(back = Color(0xFF00BEAC), text = Color(0xFF00211D), soft = Color(0xFF003730), halo = Color(0xFF52D7C9))

internal val LightInks =
    NestorInks(Ink(Color(0xFF00514A), Color(0xFFFFFFFF), Color(0xFFB4F1E8), Color(0xFF0A665D)), Coral, Turquoise)
internal val DarkInks =
    NestorInks(Ink(Color(0xFF0D3F3A), Color(0xFFF1FFFC), Color(0xFFA9E4DB), Color(0xFF17544D)), Coral, Turquoise)
