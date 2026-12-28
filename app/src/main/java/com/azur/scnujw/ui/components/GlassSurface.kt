package com.azur.scnujw.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.shape.CornerBasedShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.GraphicsLayerScope
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.azur.scnujw.CrashGuard
import com.azur.scnujw.ui.theme.ColorTokens
import com.kyant.backdrop.Backdrop
import com.kyant.backdrop.backdrops.LayerBackdrop
import com.kyant.backdrop.backdrops.emptyBackdrop
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop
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

val LocalGlassBackdrop = staticCompositionLocalOf<Backdrop> { emptyBackdrop() }

val LocalAmbientBackdrop = staticCompositionLocalOf<Backdrop> { emptyBackdrop() }

object GlassRenderPolicy {
    val useBackdrop: Boolean
        get() = !CrashGuard.isSafeRenderMode()
}

@Composable
fun rememberSafeLayerBackdrop(): Backdrop =
    if (GlassRenderPolicy.useBackdrop) rememberLayerBackdrop() else emptyBackdrop()

fun Modifier.safeLayerBackdrop(backdrop: Backdrop): Modifier =
    if (GlassRenderPolicy.useBackdrop && backdrop is LayerBackdrop) {
        layerBackdrop(backdrop)
    } else {
        this
    }

object GlassDefaults {
    val Surface: Color get() = ColorTokens.GlassSurface

    fun surfaceAlpha(): Float = when {
        !GlassRenderPolicy.useBackdrop && ColorTokens.isDark -> 0.94f
        !GlassRenderPolicy.useBackdrop -> 0.92f
        ColorTokens.isDark && isRuntimeShaderSupported() -> 0.62f
        ColorTokens.isDark && isRenderEffectSupported() -> 0.76f
        ColorTokens.isDark -> 0.94f
        isRuntimeShaderSupported() -> 0.40f
        isRenderEffectSupported() -> 0.62f
        else -> 0.92f
    }
}

fun Modifier.liquidGlass(
    backdrop: Backdrop,
    shape: CornerBasedShape,
    blurRadius: Dp = 8.dp,
    refractionHeight: Dp = 24.dp,
    refractionAmount: Dp = 24.dp,
    surface: Color = ColorTokens.GlassSurface,
    surfaceAlpha: Float? = null
): Modifier {
    val fullBleed = shape == RoundedCornerShape(0.dp)
    if (!GlassRenderPolicy.useBackdrop) {
        val alpha = surfaceAlpha?.let { maxOf(it, GlassDefaults.surfaceAlpha()) } ?: GlassDefaults.surfaceAlpha()
        val base = background(surface.copy(alpha = alpha), shape)
        return if (fullBleed) base else base.border(0.5.dp, ColorTokens.CardStroke, shape)
    }
    return drawBackdrop(
        backdrop = backdrop,
        shape = { shape },
        effects = {
            vibrancy()
            blur(blurRadius.toPx())
            if (!fullBleed) {
                lens(refractionHeight.toPx(), refractionAmount.toPx())
            }
        },
        highlight = { if (fullBleed) null else Highlight.Default },
        shadow = { if (fullBleed) null else Shadow.Default },
        onDrawSurface = {
            val alpha = surfaceAlpha?.let { maxOf(it, GlassDefaults.surfaceAlpha()) } ?: GlassDefaults.surfaceAlpha()
            drawRect(surface.copy(alpha = alpha))
        }
    )
}

fun Modifier.liquidGlassChip(
    backdrop: Backdrop,
    shape: CornerBasedShape,
    surface: Color = ColorTokens.GlassSurface,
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

fun Modifier.ambientFill(backdrop: Backdrop): Modifier =
    if (GlassRenderPolicy.useBackdrop && isRenderEffectSupported()) {
        drawPlainBackdrop(backdrop = backdrop, shape = { RectangleShape }, effects = {})
    } else {
        background(ColorTokens.CanvasBg)
    }

/** 弹出面板遮罩色，跟随深浅主题动态取值。 */
val PanelDim: Color get() = ColorTokens.PanelDimColor

fun Modifier.glassPanel(
    backdrop: Backdrop,
    shape: () -> Shape,
    dim: () -> Float,
    surface: Color
): Modifier {
    if (!GlassRenderPolicy.useBackdrop) {
        return graphicsLayer {
            this.shape = shape()
            clip = true
        }.drawBehind {
            drawRect(surface.copy(alpha = maxOf(surface.alpha, GlassDefaults.surfaceAlpha())))
        }
    }
    return drawBackdrop(
        backdrop = backdrop,
        shape = shape,
        effects = {
            val brightness = if (ColorTokens.isDark) 0.02f else 0.04f
            colorControls(brightness = brightness, saturation = if (ColorTokens.isDark) 1.25f else 1.5f)
            blur(16.dp.toPx())
            lens(24.dp.toPx(), 48.dp.toPx(), depthEffect = true)
        },
        highlight = { Highlight.Plain },
        shadow = null,
        onDrawBackdrop = { drawBackdrop ->
            drawBackdrop()
            val dimColor = PanelDim
            drawRect(dimColor.copy(alpha = dimColor.alpha * dim()))
        },
        onDrawSurface = {
            drawRect(surface.copy(alpha = maxOf(surface.alpha, GlassDefaults.surfaceAlpha())))
        }
    )
}

fun Modifier.frostedGlass(
    backdrop: Backdrop,
    shape: () -> Shape,
    surface: () -> Color,
    blurRadius: Dp = 8.dp,
    highlightAlpha: () -> Float = { 1f },
    shadowAlpha: () -> Float = { 1f },
    layerBlock: (GraphicsLayerScope.() -> Unit)? = null
): Modifier {
    if (!GlassRenderPolicy.useBackdrop) {
        return graphicsLayer {
            layerBlock?.invoke(this)
            this.shape = shape()
            clip = true
        }.drawBehind {
            val c = surface()
            drawRect(c.copy(alpha = maxOf(c.alpha, GlassDefaults.surfaceAlpha())))
        }
    }
    return drawBackdrop(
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
}
