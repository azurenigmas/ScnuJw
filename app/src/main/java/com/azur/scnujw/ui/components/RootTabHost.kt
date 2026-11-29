package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.layout
import androidx.compose.ui.unit.dp
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens

/**
 * 底栏三页的切页容器（替代 AnimatedContent）。
 *
 * 旧实现每次切页都要重新组合目标页，且退出页要等两个弹簧都收敛才移除，主线程一忙就会
 * 「卡在一半约 1 秒后突然闪烁消失」。这里三页常驻组合、各自保留状态，切页只改变摆放与图层位移：
 * - 前进：新页从右侧推入盖住旧页，旧页向左视差 1/4；
 * - 后退：当前页向右滑出，下层页从左侧 1/4 处归位；
 * - 不参与本次切换的页不摆放（不绘制、不接收触摸），进度只在摆放 / 绘制阶段读取，不触发重组；
 * - 全程只有位移，没有任何透明度变化；顶层页左缘带一道 12dp 柔和投影提供层次。
 */
@Composable
fun RootTabHost(
    selected: RootTab,
    modifier: Modifier = Modifier,
    // 每页背景铺满整页（含状态栏区域），内容再让出状态栏：背景与状态栏之间没有接缝。
    // 第二个参数给出该页当前的水平位移（参数为页宽，单位 px），只在绘制阶段调用：
    // 需要与屏幕固定的背景对齐的页（功能页环境光）据此反向平移，切页途中背景不随页面移动
    pageBackground: Modifier.(RootTab, (width: Float) -> Float) -> Modifier = { _, _ -> background(ColorTokens.CanvasBg) },
    page: @Composable (RootTab) -> Unit
) {
    var from by remember { mutableStateOf(selected) }
    var to by remember { mutableStateOf(selected) }
    val progress = remember { Animatable(1f, visibilityThreshold = AppMotion.PreciseThreshold) }

    LaunchedEffect(selected) {
        if (selected == to) {
            if (progress.value < 1f) progress.animateTo(1f, AppMotion.precise(AppMotion.tabPush()))
            from = to
            return@LaunchedEffect
        }
        // 中途改变目标：以当前占主导的一页作为新的起点
        from = if (progress.value >= 0.5f) to else from
        to = selected
        if (from == to) {
            progress.snapTo(1f)
            return@LaunchedEffect
        }
        progress.snapTo(0f)
        progress.animateTo(1f, AppMotion.precise(AppMotion.tabPush()))
        from = to
    }

    /** 某页在当前进度下的水平位移（px）。摆放与背景对齐共用这一份。 */
    fun offsetOf(tab: RootTab, w: Float): Float {
        val t = progress.value
        val forward = to.ordinal > from.ordinal
        return when {
            from == to || t >= 1f -> 0f
            forward && tab == to -> (1f - t) * w
            forward -> -t * w * 0.25f
            tab == from -> t * w
            else -> -(1f - t) * w * 0.25f
        }
    }

    Box(modifier = modifier.fillMaxSize().clipToBounds()) {
        RootTab.entries.forEach { tab ->
            key(tab) {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .layout { measurable, constraints ->
                            val placeable = measurable.measure(constraints)
                            layout(placeable.width, placeable.height) {
                                val animating = from != to && progress.value < 1f
                                val visible = tab == to || (animating && tab == from)
                                if (visible) {
                                    val forward = to.ordinal > from.ordinal
                                    val isTop = if (forward) tab == to else tab == from
                                    val w = placeable.width.toFloat()
                                    placeable.placeWithLayer(0, 0, zIndex = if (isTop) 1f else 0f) {
                                        translationX = offsetOf(tab, w)
                                    }
                                }
                            }
                        }
                        .drawBehind {
                            // 顶层页左缘柔影：仅在切换中可见（静止时位于视口外）
                            val forward = to.ordinal > from.ordinal
                            val isTop = from != to && (if (forward) tab == to else tab == from)
                            if (isTop) {
                                val edge = 12.dp.toPx()
                                drawRect(
                                    brush = Brush.horizontalGradient(
                                        colors = listOf(Color.Transparent, Color.Black.copy(alpha = 0.06f)),
                                        startX = -edge,
                                        endX = 0f
                                    ),
                                    topLeft = Offset(-edge, 0f),
                                    size = Size(edge, size.height)
                                )
                            }
                        }
                        .pageBackground(tab) { w -> offsetOf(tab, w) }
                        .statusBarsPadding()
                ) {
                    page(tab)
                }
            }
        }
    }
}
