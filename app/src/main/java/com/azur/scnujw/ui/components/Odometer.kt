package com.azur.scnujw.ui.components

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.FirstBaseline
import androidx.compose.ui.layout.LastBaseline
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.sp
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import kotlin.math.max

/**
 * 机械滚轮数字：逐字纵向推拉，不使用任何透明度过渡。
 */
@Composable
fun OdometerValue(
    value: String,
    modifier: Modifier = Modifier,
    color: Color = ColorTokens.TextPrimary,
    fontSize: TextUnit = 18.sp,
    fontWeight: FontWeight = FontWeight.Bold
) {
    Row(modifier = modifier, verticalAlignment = Alignment.CenterVertically) {
        OdometerCharacters(value, color, TextStyle(fontSize = fontSize, fontWeight = fontWeight))
    }
}

@Composable
fun RowScope.OdometerCharacters(
    value: String,
    color: Color,
    style: TextStyle
) {
    value.forEachIndexed { index, character ->
        AnimatedContent(
            targetState = character,
            transitionSpec = {
                val direction = if (targetState > initialState) 1 else -1
                (slideInVertically(AppMotion.spatialTransition()) { height -> direction * height } +
                    scaleIn(AppMotion.spatialTransition(), initialScale = 0.9f)) togetherWith
                    (slideOutVertically(AppMotion.spatialTransition()) { height -> -direction * height } +
                        scaleOut(AppMotion.spatialTransition(), targetScale = 0.9f))
            },
            label = "odometer-$index"
        ) { target ->
            Text(text = target.toString(), style = style, color = color)
        }
    }
}

/**
 * 单段滚动文字（用于周次等短文本）。
 *
 * 基线与高度取自一份不绘制的静态文字，滚动层只负责绘制：
 * 滚动途中子项的位移不会被父级 alignByBaseline 读到，静止后也不会残留旧基线。
 */
@Composable
fun OdometerText(
    value: String,
    color: Color,
    style: TextStyle,
    modifier: Modifier = Modifier
) {
    Layout(
        content = {
            Text(text = value, style = style, color = Color.Transparent, maxLines = 1)
            Row(verticalAlignment = Alignment.CenterVertically) {
                OdometerCharacters(value, color, style)
            }
        },
        modifier = modifier
    ) { measurables, constraints ->
        val anchor = measurables[0].measure(constraints)
        val rolling = measurables[1].measure(constraints)
        val baseline = anchor[FirstBaseline]
        layout(
            width = max(anchor.width, rolling.width),
            height = anchor.height,
            alignmentLines = mapOf(FirstBaseline to baseline, LastBaseline to baseline)
        ) {
            anchor.place(0, 0)
            rolling.place(0, 0)
        }
    }
}
