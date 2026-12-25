package com.azur.scnujw.ui.theme

import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/**
 * 三层景深色彩系统（浅色 / 深暮双主题）。
 *
 * 画布（CanvasBg）-> 主卡（CardSurface）-> 堆叠二 / 三层卡（StackSurface1 / StackSurface2）。
 * 全局三个标签页与二级页统一铺环境光（CanvasBg + 光斑），卡片用半透明 GlassRow。
 */
@Immutable
data class ScnuColors(
    val isDark: Boolean,
    val canvasBg: Color,
    val switchOn: Color,
    val switchThumb: Color,
    val switchTrackOff: Color,
    val cardSurface: Color,
    val glassRow: Color,
    val glassControl: Color,
    val glassPanel: Color,
    val glassSelected: Color,
    val glassSurface: Color,
    val ink: Color,
    val onInk: Color,
    val navPillBg: Color,
    val navActiveIcon: Color,
    val navInactiveIcon: Color,
    val stackSurface1: Color,
    val stackSurface2: Color,
    val controlTrack: Color,
    val tabInactive: Color,
    val buttonMuted: Color,
    val chipBorder: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val textTertiary: Color,
    val textMeta: Color,
    val textTag: Color,
    val hairline: Color,
    val hairlineSoft: Color,
    val cardStroke: Color,
    val rimHighlight: Color,
    val urgentAccent: Color,
    val pendingDot: Color,
    val danger: Color,
    val panelDim: Color,
    val tileGlassAlpha: Float,
    val deckGlassAlpha: Float,
    val tileSheenAlpha: Float,
    val tileRimAlpha: Float,
    val ambientGlowScale: Float
)

val LightScnuColors = ScnuColors(
    isDark = false,
    canvasBg = Color(0xFFF6F7FA),
    switchOn = Color(0xFF2C2C2E),
    switchThumb = Color.White,
    switchTrackOff = Color.Black.copy(alpha = 0.10f),
    cardSurface = Color(0xFFFFFFFF),
    glassRow = Color.White.copy(alpha = 0.82f),
    glassControl = Color.Black.copy(alpha = 0.045f),
    glassPanel = Color(0xFFFAFAFA).copy(alpha = 0.56f),
    glassSelected = Color.Black.copy(alpha = 0.065f),
    glassSurface = Color(0xFFFCFCFE),
    ink = Color(0xFF111111),
    onInk = Color.White,
    navPillBg = Color(0xFF111114),
    navActiveIcon = Color.White,
    navInactiveIcon = Color(0xFF27272A),
    stackSurface1 = Color(0xFFF0F1F5),
    stackSurface2 = Color(0xFFE6E8EE),
    controlTrack = Color(0xFFECEEF3),
    tabInactive = Color(0xFFE9EBF0),
    buttonMuted = Color(0xFFECEEF3),
    chipBorder = Color(0xFFDFE2E8),
    textPrimary = Color(0xFF111111),
    textSecondary = Color(0xFF565864),
    textTertiary = Color(0xFF636672),
    textMeta = Color(0xFF686B77),
    textTag = Color(0xFF3F424D),
    hairline = Color.Black.copy(alpha = 0.065f),
    hairlineSoft = Color.Black.copy(alpha = 0.045f),
    cardStroke = Color.Black.copy(alpha = 0.055f),
    rimHighlight = Color.White.copy(alpha = 0.72f),
    urgentAccent = Color(0xFFC2410C),
    pendingDot = Color(0xFFC4C4C8),
    danger = Color(0xFFC62828),
    panelDim = Color(0xFF29293A).copy(alpha = 0.22f),
    tileGlassAlpha = 0.74f,
    deckGlassAlpha = 0.54f,
    tileSheenAlpha = 0.45f,
    tileRimAlpha = 0.85f,
    ambientGlowScale = 0.40f
)

val DarkScnuColors = ScnuColors(
    isDark = true,
    canvasBg = Color(0xFF0E1015),
    switchOn = Color(0xFFE4E8F0),
    switchThumb = Color(0xFF0E1015),
    switchTrackOff = Color.White.copy(alpha = 0.14f),
    cardSurface = Color(0xFF181C26),
    glassRow = Color(0xFF1B202C).copy(alpha = 0.78f),
    glassControl = Color.White.copy(alpha = 0.07f),
    glassPanel = Color(0xFF1A1F2B).copy(alpha = 0.68f),
    glassSelected = Color.White.copy(alpha = 0.11f),
    glassSurface = Color(0xFF1A1F2B),
    ink = Color(0xFFF2F4F8),
    onInk = Color(0xFF0E1015),
    navPillBg = Color(0xFFF2F4F8),
    navActiveIcon = Color(0xFF0E1015),
    navInactiveIcon = Color(0xFFA8B0C0),
    stackSurface1 = Color(0xFF1E2330),
    stackSurface2 = Color(0xFF252B3A),
    controlTrack = Color(0xFF232836),
    tabInactive = Color(0xFF1C202B),
    buttonMuted = Color(0xFF222735),
    chipBorder = Color.White.copy(alpha = 0.12f),
    textPrimary = Color(0xFFF2F4F8),
    textSecondary = Color(0xFFA8B0C0),
    textTertiary = Color(0xFF838B9C),
    textMeta = Color(0xFF8E96A8),
    textTag = Color(0xFFC6CDDB),
    hairline = Color.White.copy(alpha = 0.09f),
    hairlineSoft = Color.White.copy(alpha = 0.06f),
    cardStroke = Color.White.copy(alpha = 0.08f),
    rimHighlight = Color.White.copy(alpha = 0.16f),
    urgentAccent = Color(0xFFF97316),
    pendingDot = Color(0xFF4E5668),
    danger = Color(0xFFF87171),
    panelDim = Color(0xFF05070B).copy(alpha = 0.56f),
    tileGlassAlpha = 0.80f,
    deckGlassAlpha = 0.74f,
    tileSheenAlpha = 0.10f,
    tileRimAlpha = 0.22f,
    ambientGlowScale = 0.44f
)

val LocalScnuColors = staticCompositionLocalOf { LightScnuColors }

/**
 * 兼容全部现有调用方的语义色板。
 * 属性委托给 Compose snapshot state [current]，深浅色切换时自动触发重组且不重建导航状态。
 */
object ColorTokens {
    var current by mutableStateOf(LightScnuColors)
        internal set

    fun apply(dark: Boolean) {
        val next = if (dark) DarkScnuColors else LightScnuColors
        if (current !== next) current = next
    }

    val isDark: Boolean get() = current.isDark
    val CanvasBg: Color get() = current.canvasBg
    val SwitchOn: Color get() = current.switchOn
    val SwitchThumb: Color get() = current.switchThumb
    val SwitchTrackOff: Color get() = current.switchTrackOff
    val CardSurface: Color get() = current.cardSurface
    val GlassRow: Color get() = current.glassRow
    val GlassControl: Color get() = current.glassControl
    val GlassPanel: Color get() = current.glassPanel
    val GlassSelected: Color get() = current.glassSelected
    val GlassSurface: Color get() = current.glassSurface
    val Ink: Color get() = current.ink
    val OnInk: Color get() = current.onInk
    val NavPillBg: Color get() = current.navPillBg
    val NavActiveIcon: Color get() = current.navActiveIcon
    val NavInactiveIcon: Color get() = current.navInactiveIcon
    val StackSurface1: Color get() = current.stackSurface1
    val StackSurface2: Color get() = current.stackSurface2
    val ControlTrack: Color get() = current.controlTrack
    val TabInactive: Color get() = current.tabInactive
    val ButtonMuted: Color get() = current.buttonMuted
    val ChipBorder: Color get() = current.chipBorder
    val TextPrimary: Color get() = current.textPrimary
    val TextSecondary: Color get() = current.textSecondary
    val TextTertiary: Color get() = current.textTertiary
    val TextMeta: Color get() = current.textMeta
    val TextTag: Color get() = current.textTag
    val Hairline: Color get() = current.hairline
    val HairlineSoft: Color get() = current.hairlineSoft
    val CardStroke: Color get() = current.cardStroke
    val RimHighlight: Color get() = current.rimHighlight
    val UrgentAccent: Color get() = current.urgentAccent
    val PendingDot: Color get() = current.pendingDot
    val Danger: Color get() = current.danger
    val PanelDimColor: Color get() = current.panelDim
    val TileGlassAlphaValue: Float get() = current.tileGlassAlpha
    val DeckGlassAlphaValue: Float get() = current.deckGlassAlpha
}
