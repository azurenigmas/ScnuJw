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
 * 只在绘制阶段画，不参与布局；光斑静止，不随内容滚动。
 *
 * [shift] 给出所在页面当前的水平位移（参数为页宽，单位 px）。传入时光斑反向平移、裁切在页面内，
 * 画面相对屏幕固定，与根级环境光背景源逐像素对齐：切页途中页面内玻璃透出的背景与页面背景不错位。
 */
fun Modifier.ambientBackground(shift: ((width: Float) -> Float)? = null): Modifier = drawBehind {
    drawRect(ColorTokens.CanvasBg)
    val dx = shift?.invoke(size.width) ?: 0f
    clipRect {
        translate(left = -dx) { drawGlows() }
    }
}

private fun DrawScope.drawGlows() {
    val w = size.width
    val h = size.height
    // 光斑强度约为旧值两倍：背景过平时玻璃没有可透出的层次，与白卡无异
    glow(CoursePalette.tone(0).tint, Offset(w * 0.92f, h * 0.10f), w * 0.70f, 0.52f)
    glow(CoursePalette.tone(3).tint, Offset(w * 0.02f, h * 0.46f), w * 0.62f, 0.42f)
    glow(CoursePalette.tone(1).tint, Offset(w * 0.86f, h * 0.88f), w * 0.66f, 0.46f)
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
