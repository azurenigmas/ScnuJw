package com.azur.scnujw.ui.components

import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.drawscope.translate
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.CoursePalette

/**
 * 环境光背景：画布色 + 三团低饱和光斑（色值取 [CoursePalette]），给液态玻璃提供可折射的层次。
 * 随深浅主题自动调节光斑透明度；只在绘制阶段画，不参与布局。
 */
fun Modifier.ambientBackground(shift: ((width: Float) -> Float)? = null): Modifier = drawBehind {
    val colors = ColorTokens.current
    drawRect(colors.canvasBg)
    val dx = shift?.invoke(size.width) ?: 0f
    clipRect {
        translate(left = -dx) { drawGlows(colors.ambientGlowScale) }
    }
}

private fun DrawScope.drawGlows(glowScale: Float) {
    val w = size.width
    val h = size.height
    glow(CoursePalette.tone(0).tint, Offset(w * 0.92f, h * 0.10f), w * 0.70f, 0.52f * glowScale)
    glow(CoursePalette.tone(3).tint, Offset(w * 0.02f, h * 0.46f), w * 0.62f, 0.42f * glowScale)
    glow(CoursePalette.tone(1).tint, Offset(w * 0.86f, h * 0.88f), w * 0.66f, 0.46f * glowScale)
}

private fun DrawScope.glow(color: Color, center: Offset, radius: Float, alpha: Float) {
    drawCircle(
        brush = Brush.radialGradient(
            colors = listOf(color.copy(alpha = alpha), color.copy(alpha = 0f)),
            center = center,
            radius = radius
        ),
        radius = radius,
        center = center
    )
}
