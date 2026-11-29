package com.azur.scnujw.ui.theme

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.sp

/**
 * 核心数字字体：系统无衬线（Android 默认 Roboto）。
 * Inter 的数字字面宽，「82」这类两位数在卡片大字号下横向撑开；Roboto 数字更窄，且与界面其余文字同族。
 * res/font 下的 Inter 文件暂不删除。名称保留，避免改动调用方。
 */
val EditorialNumeralFont: FontFamily = FontFamily.SansSerif

/**
 * 字阶规范。
 *
 * - 所有中文与界面标签统一 [FontFamily.SansSerif]，层级只靠字重 / 字号梯度 / 明暗；
 * - Inter 只用于少数核心数字锚点（绩点、总学分、单科分数、考试日期、作业倒计时），见 [numeral]；
 * - 列表里需要上下对齐的数字（分数、倒计时、日期）用 tnum 等宽；
 *   卡片与概览的大号数字用 pnum 比例数字并收紧字距，避免「1」两侧留空显得松散，见 [numeral] 的 proportional。
 */
object ScnuType {

    private val Sans = FontFamily.SansSerif

    /**
     * 全局统一的页面 / 区块标题：「第 N 周」「查询」「砺儒云」「我的」以及成绩 / 考试 / 作业 / 课件 / 公告二级页标题。
     * 20 / 28 SemiBold，字距 -0.3。
     */
    val Title = TextStyle(
        fontFamily = Sans,
        fontSize = 20.sp,
        lineHeight = 28.sp,
        fontWeight = FontWeight.SemiBold,
        letterSpacing = (-0.3).sp,
        color = ColorTokens.TextPrimary,
        fontFeatureSettings = "tnum"
    )

    /** 兼容旧调用方：页面大标题与区块标题已统一为 [Title]。 */
    val PageTitle: TextStyle = Title
    val SectionTitle: TextStyle = Title

    /** 卡片 / 浮层标题：17 / 24 SemiBold。 */
    val Headline = TextStyle(
        fontFamily = Sans,
        fontSize = 17.sp,
        lineHeight = 24.sp,
        fontWeight = FontWeight.SemiBold,
        color = ColorTokens.TextPrimary
    )

    /** 列表主文本：15 / 21 Normal。 */
    val Body = TextStyle(
        fontFamily = Sans,
        fontSize = 15.sp,
        lineHeight = 21.sp,
        fontWeight = FontWeight.Normal,
        color = ColorTokens.TextPrimary
    )

    /** 次级文本：13 / 18 Normal。 */
    val Subhead = TextStyle(
        fontFamily = Sans,
        fontSize = 13.sp,
        lineHeight = 18.sp,
        fontWeight = FontWeight.Normal,
        color = ColorTokens.TextSecondary
    )

    /** 说明 / 标签：12 / 16 Normal。 */
    val Caption = TextStyle(
        fontFamily = Sans,
        fontSize = 12.sp,
        lineHeight = 16.sp,
        fontWeight = FontWeight.Normal,
        color = ColorTokens.TextTertiary
    )

    /** 分组标题：12 / 16，加字距。 */
    val Overline = TextStyle(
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
