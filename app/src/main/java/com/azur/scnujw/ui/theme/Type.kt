package com.azur.scnujw.ui.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.sp

/**
 * 核心数字字体：系统无衬线（Roboto）。
 * 与中文及界面标签同族，在卡片大字号下数字更紧凑、对齐自然。
 */
val EditorialNumeralFont: FontFamily = FontFamily.SansSerif

/**
 * 字阶规范。
 *
 * - 全部界面文字统一使用 [FontFamily.SansSerif]，层级由字重、字号梯度与明暗对比建立；
 * - 列表内需纵向对齐的数字（分数、倒计时、日期）使用 tnum 等宽；
 * - 卡片与概览的大号数字锚点使用 pnum 比例数字并收紧字距，见 [numeral]。
 * - 属性均为实时 getter，跟随浅色 / 深暮双主题自动切换前景色。
 */
object ScnuType {

    private val Sans = FontFamily.SansSerif

    /**
     * 全局统一的页面 / 区块标题：20 / 28 SemiBold，字距 -0.3。
     */
    val Title: TextStyle
        get() = TextStyle(
            fontFamily = Sans,
            fontSize = 20.sp,
            lineHeight = 28.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = (-0.3).sp,
            color = ColorTokens.TextPrimary,
            fontFeatureSettings = "tnum"
        )

    /** 兼容旧调用方：页面大标题与区块标题已统一为 [Title]。 */
    val PageTitle: TextStyle get() = Title
    val SectionTitle: TextStyle get() = Title

    /** 卡片 / 浮层标题：17 / 24 SemiBold。 */
    val Headline: TextStyle
        get() = TextStyle(
            fontFamily = Sans,
            fontSize = 17.sp,
            lineHeight = 24.sp,
            fontWeight = FontWeight.SemiBold,
            color = ColorTokens.TextPrimary
        )

    /** 列表主文本：15 / 21 Normal。 */
    val Body: TextStyle
        get() = TextStyle(
            fontFamily = Sans,
            fontSize = 15.sp,
            lineHeight = 21.sp,
            fontWeight = FontWeight.Normal,
            color = ColorTokens.TextPrimary
        )

    /** 次级文本：13 / 18 Normal。 */
    val Subhead: TextStyle
        get() = TextStyle(
            fontFamily = Sans,
            fontSize = 13.sp,
            lineHeight = 18.sp,
            fontWeight = FontWeight.Normal,
            color = ColorTokens.TextSecondary
        )

    /** 说明 / 标签：12 / 16 Normal。 */
    val Caption: TextStyle
        get() = TextStyle(
            fontFamily = Sans,
            fontSize = 12.sp,
            lineHeight = 16.sp,
            fontWeight = FontWeight.Normal,
            color = ColorTokens.TextTertiary
        )

    /** 分组标题：12 / 16，加字距。 */
    val Overline: TextStyle
        get() = TextStyle(
            fontFamily = Sans,
            fontSize = 12.sp,
            lineHeight = 16.sp,
            fontWeight = FontWeight.Medium,
            letterSpacing = 0.6.sp,
            color = ColorTokens.TextTertiary
        )

    /** 无衬线等宽数字（tnum），用于时间、学分等辅助数字。 */
    fun numeric(
        fontSize: TextUnit = 14.sp,
        fontWeight: FontWeight = FontWeight.Normal,
        color: Color = ColorTokens.TextPrimary,
        lineHeight: TextUnit = TextUnit.Unspecified,
        letterSpacing: TextUnit = TextUnit.Unspecified
    ): TextStyle = TextStyle(
        fontFamily = Sans,
        fontSize = fontSize,
        lineHeight = lineHeight,
        fontWeight = fontWeight,
        color = color,
        letterSpacing = letterSpacing,
        fontFeatureSettings = "tnum"
    )

    /**
     * 核心数字锚点：系统无衬线 Medium。
     * [proportional] 为 true 时用比例数字（pnum），用于不需要上下对齐的大号数字；默认等宽数字（tnum）。
     */
    fun numeral(
        fontSize: TextUnit,
        fontWeight: FontWeight = FontWeight.Medium,
        color: Color = ColorTokens.TextPrimary,
        letterSpacing: TextUnit = TextUnit.Unspecified,
        lineHeight: TextUnit = TextUnit.Unspecified,
        proportional: Boolean = false
    ): TextStyle = TextStyle(
        fontFamily = EditorialNumeralFont,
        fontSize = fontSize,
        lineHeight = lineHeight,
        fontWeight = fontWeight,
        color = color,
        letterSpacing = letterSpacing,
        fontFeatureSettings = if (proportional) "pnum" else "tnum"
    )
}
