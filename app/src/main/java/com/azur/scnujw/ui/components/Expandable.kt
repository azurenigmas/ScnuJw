package com.azur.scnujw.ui.components

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.EnterExitState
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.ExitTransition
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.expandVertically
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.layout.layout
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.constrainHeight
import com.azur.scnujw.ui.theme.AppMotion
import kotlin.math.roundToInt

/**
 * 全应用统一的展开 / 收起：展开与收起同一弹簧（[AppMotion.spatialTransition]，阻尼 0.9、刚度 380），
 * 高度自顶部生长与收回，内容随高度推出、收回时被裁切，不淡入淡出。
 * 收起时内容留在原位直到高度收完，不会出现「内容先消失、空卡片再缩」。
 * 学业模块、课件、电子证明手风琴与功能页展开共用。
 */
@Composable
fun ExpandableContent(
    expanded: Boolean,
    modifier: Modifier = Modifier,
    animatedHeightLimit: Dp? = null,
    content: @Composable () -> Unit
) {
    if (animatedHeightLimit != null) {
        AnimatedVisibility(
            visible = expanded,
            modifier = modifier,
            enter = EnterTransition.None,
            exit = ExitTransition.None
        ) {
            val reveal by transition.animateFloat(
                transitionSpec = { AppMotion.precise(AppMotion.spatialTransition()) },
                label = "expandHeight"
            ) { state -> if (state == EnterExitState.Visible) 1f else 0f }
            val visibility = transition
            Column(
                Modifier.clipToBounds().layout { measurable, constraints ->
                    val child = measurable.measure(constraints.copy(minHeight = 0))
                    val fullyExpanded =
                        visibility.currentState == EnterExitState.Visible && visibility.targetState == EnterExitState.Visible
                    // 视口外的课程在落定后占位，长模块的可见部分仍按同一弹簧推进。
                    val height = if (fullyExpanded) child.height else {
                        (minOf(child.height, animatedHeightLimit.roundToPx()) * reveal.coerceIn(0f, 1f)).roundToInt()
                    }
                    layout(child.width, constraints.constrainHeight(height)) { child.placeRelative(0, 0) }
                }
            ) { content() }
        }
        return
    }
    AnimatedVisibility(
        visible = expanded,
        modifier = modifier,
        enter = expandVertically(AppMotion.spatialTransition(), expandFrom = Alignment.Top),
        exit = shrinkVertically(AppMotion.spatialTransition(), shrinkTowards = Alignment.Top)
    ) {
        Column { content() }
    }
}
