package com.azur.scnujw.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.shape.CornerBasedShape
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.GraphicsLayerScope
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.azur.scnujw.ui.theme.ColorTokens
import com.kyant.backdrop.Backdrop
import com.kyant.backdrop.backdrops.emptyBackdrop
import com.kyant.backdrop.drawBackdrop
import com.kyant.backdrop.drawPlainBackdrop
import com.kyant.backdrop.effects.blur
import com.kyant.backdrop.effects.colorControls
import com.kyant.backdrop.effects.lens
import com.kyant.backdrop.effects.vibrancy
import com.kyant.backdrop.highlight.Highlight
import com.kyant.backdrop.isRenderEffectSupported
import com.kyant.backdrop.isRuntimeShaderSupported
import com.kyant.backdrop.shadow.Shadow

/**
 * 根级玻璃背景源：ScnuRoot 把环境光与标签页内容录进同一个 LayerBackdrop，悬浮层（底栏、胶囊）从这里取背后的画面。
 * 未提供时为空背景源，玻璃退化为表面色 + 边缘高光 + 投影。
 */
val LocalGlassBackdrop = staticCompositionLocalOf<Backdrop> { emptyBackdrop() }

/**
 * 根级环境光背景源：只录环境光，不含页面内容。
 * 页面内的玻璃（功能页卡片堆、书签）与功能页全屏形变浮层都从这里取，二者采样同一画面，
 * 形变收回首帧与卡片一致；页面元素不能取自己所在的图层，因此不能用 [LocalGlassBackdrop]。
 */
val LocalAmbientBackdrop = staticCompositionLocalOf<Backdrop> { emptyBackdrop() }

/**
 * 统一玻璃材质（Kyant0/AndroidLiquidGlass · backdrop 2.0.1，参数取自官方 catalog）。
 *
 * 分级降级由库自身判定：
 * - Android 13+：vibrancy + 模糊 + 透镜折射；
 * - Android 12：vibrancy + 模糊（透镜需要 RuntimeShader，自动跳过）；
 * - Android 11 及以下：不取背景，只画表面色，因此把表面不透明度抬高保证可读性。
 */
object GlassDefaults {
    val Surface = Color(0xFFFAFAFA)

    fun surfaceAlpha(): Float = when {
        isRuntimeShaderSupported() -> 0.40f
        isRenderEffectSupported() -> 0.62f
        else -> 0.92f
    }
}

/** 大面板（底栏）：catalog LiquidBottomTabs 参数，模糊 8dp、透镜 24 / 24dp。 */
fun Modifier.liquidGlass(
    backdrop: Backdrop,
    shape: CornerBasedShape,
    blurRadius: Dp = 8.dp,
    refractionHeight: Dp = 24.dp,
    refractionAmount: Dp = 24.dp,
    surface: Color = GlassDefaults.Surface,
    surfaceAlpha: Float? = null
): Modifier = drawBackdrop(
    backdrop = backdrop,
    shape = { shape },
    effects = {
        vibrancy()
        blur(blurRadius.toPx())
        lens(refractionHeight.toPx(), refractionAmount.toPx())
    },
    onDrawSurface = {
        val alpha = surfaceAlpha?.let { maxOf(it, GlassDefaults.surfaceAlpha()) } ?: GlassDefaults.surfaceAlpha()
        drawRect(surface.copy(alpha = alpha))
    }
)

/** 小胶囊（状态条、提示条）：catalog LiquidButton 参数，模糊 2dp、透镜 12 / 24dp。 */
fun Modifier.liquidGlassChip(
    backdrop: Backdrop,
    shape: CornerBasedShape,
    surface: Color = GlassDefaults.Surface,
    surfaceAlpha: Float? = null
): Modifier = liquidGlass(
    backdrop = backdrop,
    shape = shape,
    blurRadius = 2.dp,
    refractionHeight = 12.dp,
    refractionAmount = 24.dp,
    surface = surface,
    surfaceAlpha = surfaceAlpha
)

/**
 * 不加任何效果，原样铺出背景源在本元素位置上的画面（吸顶日期头、全屏列表页底）。
 * 位置按窗口坐标取，含滚动与图层位移，因此与屏幕固定的环境光逐像素对齐，又能盖住身后滚过的内容。
 * Android 11 及以下不取背景，退化为画布色。
 */
fun Modifier.ambientFill(backdrop: Backdrop): Modifier =
    if (isRenderEffectSupported()) {
        drawPlainBackdrop(backdrop = backdrop, shape = { RectangleShape }, effects = {})
    } else {
        background(ColorTokens.CanvasBg)
    }

/** 弹出面板的遮罩色：catalog DialogContent 浅色模式 dimColor。 */
val PanelDim = Color(0xFF29293A).copy(alpha = 0.23f)

/**
 * 弹出面板（课程详情、学期选择、开学校准、密钥输入）：参数取自官方 catalog DialogContent（浅色模式）。
 * - 提亮 0.2 + 饱和度 1.5，模糊 16dp，透镜 24 / 48dp 带景深，边缘高光 [Highlight.Plain]；
 * - 背景源先叠一层与遮罩同色同强度的 [PanelDim] 再做效果：catalog 把遮罩画进背景源，
 *   面板透出的是被压暗后的画面，不会比四周亮一截。[dim] 为遮罩当前强度（0 – 1），与遮罩同步淡入淡出。
 * 透镜要求真实圆角形状，[shape] 不能传矩形。投影交给遮罩表现层级，不画。
 */
fun Modifier.glassPanel(
    backdrop: Backdrop,
    shape: () -> Shape,
    dim: () -> Float,
    surface: Color
): Modifier = drawBackdrop(
    backdrop = backdrop,
    shape = shape,
    effects = {
        // 提亮从 catalog 的 0.2 降到 0.04：身后多为白卡，0.2 提亮 + 60% 表面会整片发白，读不出玻璃
        colorControls(brightness = 0.04f, saturation = 1.5f)
        blur(16.dp.toPx())
        lens(24.dp.toPx(), 48.dp.toPx(), depthEffect = true)
    },
    highlight = { Highlight.Plain },
    shadow = null,
    onDrawBackdrop = { drawBackdrop ->
        drawBackdrop()
        drawRect(PanelDim.copy(alpha = PanelDim.alpha * dim()))
    },
    onDrawSurface = {
        drawRect(surface.copy(alpha = maxOf(surface.alpha, GlassDefaults.surfaceAlpha())))
    }
)

/**
 * 页面内毛玻璃（卡片堆、书签、形变浮层）：vibrancy + 模糊，不做透镜。
 *
 * 不做透镜的原因：书签与主卡相接、形变浮层与卡片重合，两块玻璃都把背景整幅重绘后再叠表面色，
 * 只要采样同一背景源、参数相同，接缝处像素一致；透镜只在各自边缘折射，会在接缝处露出一条线。
 *
 * 形状、表面色、高光与投影强度都是读取函数，只在绘制阶段取值，动画不触发重组。
 */
fun Modifier.frostedGlass(
    backdrop: Backdrop,
    shape: () -> Shape,
    surface: () -> Color,
    blurRadius: Dp = 8.dp,
    highlightAlpha: () -> Float = { 1f },
    shadowAlpha: () -> Float = { 1f },
    layerBlock: (GraphicsLayerScope.() -> Unit)? = null
): Modifier = drawBackdrop(
    backdrop = backdrop,
    shape = shape,
    effects = {
        vibrancy()
        blur(blurRadius.toPx())
    },
    highlight = { Highlight.Default.copy(alpha = Highlight.Default.alpha * highlightAlpha()) },
    shadow = { Shadow.Default.copy(alpha = Shadow.Default.alpha * shadowAlpha()) },
    layerBlock = layerBlock,
    onDrawSurface = {
        val c = surface()
        drawRect(c.copy(alpha = maxOf(c.alpha, GlassDefaults.surfaceAlpha())))
    }
)
