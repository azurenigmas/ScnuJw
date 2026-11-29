package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import kotlin.math.abs

/**
 * 自绘高阻尼果冻胶囊开关：运动时轻微横向拉伸，落位回弹。
 */
@Composable
fun JellySwitch(
    checked: Boolean,
    onCheckedChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier
) {
    val progress = remember { Animatable(if (checked) 1f else 0f) }
    LaunchedEffect(checked) {
        progress.animateTo(
            targetValue = if (checked) 1f else 0f,
            animationSpec = spring(dampingRatio = 0.88f, stiffness = 680f)
        )
    }

    val interaction = remember { MutableInteractionSource() }

    Canvas(
        modifier = modifier
            .size(width = 46.dp, height = 27.dp)
            .clickable(
                interactionSource = interaction,
                indication = null
            ) { onCheckedChange(!checked) }
    ) {
        val trackWidth = size.width
        val trackHeight = size.height
        val radius = trackHeight / 2f
        val knobRadius = radius - 3.dp.toPx()
        val stretch = (abs(progress.velocity) * 0.055f).coerceIn(0f, 5.dp.toPx())

        drawRoundRect(
            color = lerp(Color.White, Color.Black, progress.value),
            topLeft = Offset.Zero,
            size = Size(trackWidth, trackHeight),
            cornerRadius = CornerRadius(radius)
        )
        drawRoundRect(
            color = lerp(Color.Black.copy(alpha = 0.20f), Color.Transparent, progress.value),
            topLeft = Offset.Zero,
            size = Size(trackWidth, trackHeight),
            cornerRadius = CornerRadius(radius),
            style = Stroke(width = 0.6.dp.toPx())
        )

        val centerX = radius + (trackWidth - radius * 2f) * progress.value
        drawRoundRect(
            color = lerp(Color.Black, Color.White, progress.value),
            topLeft = Offset(centerX - knobRadius - stretch / 2f, radius - knobRadius),
            size = Size(knobRadius * 2f + stretch, knobRadius * 2f),
            cornerRadius = CornerRadius(knobRadius)
        )
    }
}
