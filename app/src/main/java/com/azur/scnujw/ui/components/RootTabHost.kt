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
import kotlinx.coroutines.delay

/**
 * 底栏三页的切页容器：
 * - 冷启动首帧仅组合当前选中页（通常为课表），避免同时测量三页拖慢首帧；
 * - 首帧空闲 180ms 后静默预热其余标签页，之后常驻保留状态与滚动位置；
 * - 切页全程只做位移，进度仅在摆放与绘制阶段读取。
 */
@Composable
fun RootTabHost(
    selected: RootTab,
    modifier: Modifier = Modifier,
    pageBackground: Modifier.(RootTab, (width: Float) -> Float) -> Modifier = { _, _ -> background(ColorTokens.CanvasBg) },
    page: @Composable (RootTab) -> Unit
) {
    var from by remember { mutableStateOf(selected) }
    var to by remember { mutableStateOf(selected) }
    val progress = remember { Animatable(1f, visibilityThreshold = AppMotion.PreciseThreshold) }
    var mountedTabs by remember { mutableStateOf(setOf(selected)) }

    LaunchedEffect(Unit) {
        delay(180)
        mountedTabs = RootTab.entries.toSet()
    }

    LaunchedEffect(selected) {
        if (selected !in mountedTabs) {
            mountedTabs = mountedTabs + selected
        }
        if (selected == to) {
            if (progress.value < 1f) progress.animateTo(1f, AppMotion.precise(AppMotion.tabPush()))
            from = to
            return@LaunchedEffect
        }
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

    val shadowColor = Color.Black.copy(alpha = if (ColorTokens.isDark) 0.28f else 0.06f)

    Box(modifier = modifier.fillMaxSize().clipToBounds()) {
        RootTab.entries.forEach { tab ->
            if (tab in mountedTabs) {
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
                                val forward = to.ordinal > from.ordinal
                                val isTop = from != to && (if (forward) tab == to else tab == from)
                                if (isTop) {
                                    val edge = 12.dp.toPx()
                                    drawRect(
                                        brush = Brush.horizontalGradient(
                                            colors = listOf(Color.Transparent, shadowColor),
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
}
