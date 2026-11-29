package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.azur.scnujw.ui.theme.AppMotion
import kotlin.math.abs
import kotlin.math.roundToInt

enum class RootTab { TIMETABLE, HUB, SETTINGS }

/**
 * 底部悬浮液态玻璃导航栏：三枚纯线性图标，尺寸与位置恒定。
 * 外框 56dp（圆角 28dp），内边距 5dp，激活胶囊 46dp（圆角 23dp）。
 * 仅在横向切换 Tab 时产生轻量弹性拉伸，页面上下滚动不参与任何形变。
 */
@Composable
fun FloatingGlassNavBar(
    selectedTab: RootTab,
    onSelectTab: (RootTab) -> Unit,
    modifier: Modifier = Modifier
) {
    val tabs = RootTab.entries
    val selectedIndex = tabs.indexOf(selectedTab)

    val pillPos = remember { Animatable(selectedIndex.toFloat()) }
    LaunchedEffect(selectedIndex) {
        pillPos.animateTo(
            targetValue = selectedIndex.toFloat(),
            animationSpec = spring(dampingRatio = 0.72f, stiffness = 360f)
        )
    }

    val outerHeight = 58.dp
    val innerPadding = 5.dp
    val pillWidth = 68.dp
    val gap = 6.dp
    val totalWidth = pillWidth * tabs.size + gap * (tabs.size - 1) + innerPadding * 2

    val stepPx = with(LocalDensity.current) { (pillWidth + gap).toPx() }
    val stretchX = (abs(pillPos.velocity) * 0.028f).coerceIn(0f, 0.14f)

    Box(
        modifier = modifier
            .width(totalWidth)
            .height(outerHeight)
            .selectableGroup()
            // 真液态玻璃：取根级背景源（标签页内容）做模糊 + 透镜折射，高光与投影用库默认值
            .liquidGlass(backdrop = LocalGlassBackdrop.current, shape = CircleShape)
            .clip(CircleShape)
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
        ) {
            Box(
                modifier = Modifier
                    .offset { IntOffset((pillPos.value * stepPx).roundToInt(), 0) }
                    .graphicsLayer {
                        scaleX = 1f + stretchX
                        scaleY = 1f - stretchX * 0.18f
                    }
                    .width(pillWidth)
                    .fillMaxHeight()
                    .clip(CircleShape)
                    .background(Color(0xFF0A0A0A))
            )

            Row(
                modifier = Modifier.fillMaxSize(),
                horizontalArrangement = Arrangement.spacedBy(gap),
                verticalAlignment = Alignment.CenterVertically
            ) {
                tabs.forEachIndexed { index, tab ->
                    val active = index == selectedIndex
                    Box(
                        modifier = Modifier
                            .width(pillWidth)
                            .fillMaxHeight()
                            .clip(CircleShape)
                            .semantics {
                                contentDescription = when (tab) {
                                    RootTab.TIMETABLE -> "课表"
                                    RootTab.HUB -> "功能"
                                    RootTab.SETTINGS -> "我的"
                                }
                            }
                            .selectable(
                                selected = active,
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null,
                                role = Role.Tab
                            ) { onSelectTab(tab) },
                        contentAlignment = Alignment.Center
                    ) {
                        NavLinearIcon(
                            tab = tab,
                            active = active,
                            tint = if (active) Color.White else Color(0xFF18181B)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun NavLinearIcon(tab: RootTab, active: Boolean, tint: Color) {
    val pulse by animateFloatAsState(
        targetValue = if (active) 1f else 0f,
        animationSpec = AppMotion.microFeedback(),
        label = "navIconPulse"
    )
    // 课表图标专用：激活时日历页「翻开」——顶部装订环向上弹起回落，四个日程点依次弹出，今日点实心
    val ring by animateFloatAsState(
        targetValue = if (active) 1f else 0f,
        animationSpec = spring(dampingRatio = 0.42f, stiffness = 520f),
        label = "navCalendarRing"
    )
    val dots by animateFloatAsState(
        targetValue = if (active) 1f else 0f,
        animationSpec = spring(dampingRatio = 0.7f, stiffness = 260f),
        label = "navCalendarDots"
    )
    // 功能页图标专用：激活时后层卡片像书签卡组一样向左后方扇开，前卡轻轻下压回弹，卡内两行内容依次写出
    val fan by animateFloatAsState(
        targetValue = if (active) 1f else 0f,
        animationSpec = spring(dampingRatio = 0.46f, stiffness = 360f),
        label = "navHubFan"
    )

    Canvas(modifier = Modifier.size(20.dp)) {
        val strokeWidth = (1.6f + 0.3f * pulse).dp.toPx()
        val stroke = Stroke(width = strokeWidth, cap = StrokeCap.Round, join = StrokeJoin.Round)
        val w = size.width
        val h = size.height

        when (tab) {
            RootTab.TIMETABLE -> {
                // 页面主体
                drawRoundRect(
                    color = tint,
                    topLeft = Offset(w * 0.12f, h * 0.20f),
                    size = Size(w * 0.76f, h * 0.68f),
                    cornerRadius = CornerRadius(4.5.dp.toPx()),
                    style = stroke
                )
                // 装订环：弹起量 = 欠阻尼弹簧的瞬时过冲，静止时回到原位
                val bounce = (ring * (1f - ring)) * 4f * 1.6.dp.toPx()
                val ringTop = h * 0.08f - bounce
                val ringBottom = h * 0.28f - bounce * 0.4f
                drawLine(tint, Offset(w * 0.34f, ringTop), Offset(w * 0.34f, ringBottom), strokeWidth)
                drawLine(tint, Offset(w * 0.66f, ringTop), Offset(w * 0.66f, ringBottom), strokeWidth)
                // 页眉分隔线
                drawLine(tint, Offset(w * 0.12f, h * 0.40f), Offset(w * 0.88f, h * 0.40f), strokeWidth * 0.9f)
                // 2×2 日程点：依次弹出（未激活时为细短横，避免空洞）
                val cols = listOf(w * 0.36f, w * 0.64f)
                val rows = listOf(h * 0.55f, h * 0.73f)
                var index = 0
                rows.forEach { y ->
                    cols.forEach { x ->
                        val local = ((dots * 1.6f) - index * 0.2f).coerceIn(0f, 1f)
                        val radius = (0.9f + 0.7f * local).dp.toPx()
                        if (index == 0 && local > 0.5f) {
                            drawCircle(tint, radius = radius * 1.15f, center = Offset(x, y))
                        } else {
                            drawCircle(
                                tint,
                                radius = radius,
                                center = Offset(x, y),
                                alpha = 0.55f + 0.45f * local
                            )
                        }
                        index++
                    }
                }
            }

            RootTab.HUB -> {
                val frontLeft = w * 0.14f
                val frontTop = h * 0.36f
                val frontW = w * 0.72f
                val frontH = h * 0.52f
                val frontRadius = 4.dp.toPx()
                // 前卡下压量：欠阻尼弹簧在途中的瞬时过冲，静止时归零
                val dip = (fan * (1f - fan)).coerceAtLeast(0f) * 4f * 1.4.dp.toPx()
                val frontPath = Path().apply {
                    addRoundRect(
                        RoundRect(
                            left = frontLeft - strokeWidth,
                            top = frontTop + dip - strokeWidth,
                            right = frontLeft + frontW + strokeWidth,
                            bottom = frontTop + frontH + dip + strokeWidth,
                            cornerRadius = CornerRadius(frontRadius + strokeWidth)
                        )
                    )
                }
                // 后卡：绕左下角向左后方扇开，并被前卡遮挡（只画前卡之外的部分）
                clipPath(frontPath, clipOp = ClipOp.Difference) {
                    rotate(degrees = -14f * fan, pivot = Offset(w * 0.20f, h * 0.80f)) {
                        translate(top = -fan * 1.2.dp.toPx()) {
                            drawRoundRect(
                                color = tint,
                                topLeft = Offset(w * 0.24f, h * 0.12f),
                                size = Size(w * 0.56f, h * 0.50f),
                                cornerRadius = CornerRadius(3.dp.toPx()),
                                style = stroke
                            )
                        }
                    }
                }
                drawRoundRect(
                    color = tint,
                    topLeft = Offset(frontLeft, frontTop + dip),
                    size = Size(frontW, frontH),
                    cornerRadius = CornerRadius(frontRadius),
                    style = stroke
                )
                // 卡内两行内容：激活时依次从左向右写出
                val lineStart = frontLeft + w * 0.14f
                val lineMax = frontW - w * 0.28f
                val first = (fan * 1.4f).coerceIn(0f, 1f)
                val second = (fan * 1.4f - 0.4f).coerceIn(0f, 1f)
                if (first > 0.01f) {
                    val y = frontTop + dip + frontH * 0.40f
                    drawLine(tint, Offset(lineStart, y), Offset(lineStart + lineMax * first, y), strokeWidth * 0.9f, StrokeCap.Round)
                }
                if (second > 0.01f) {
                    val y = frontTop + dip + frontH * 0.66f
                    drawLine(tint, Offset(lineStart, y), Offset(lineStart + lineMax * 0.6f * second, y), strokeWidth * 0.9f, StrokeCap.Round)
                }
            }

            RootTab.SETTINGS -> {
                val lift = -pulse * 1.2.dp.toPx()
                drawCircle(
                    color = tint,
                    radius = w * 0.17f,
                    center = Offset(w * 0.50f, h * 0.33f + lift),
                    style = stroke
                )
                val shoulder = Path().apply {
                    moveTo(w * 0.18f, h * 0.84f)
                    cubicTo(w * 0.20f, h * 0.60f, w * 0.80f, h * 0.60f, w * 0.82f, h * 0.84f)
                }
                drawPath(shoulder, color = tint, style = stroke)
            }
        }
    }
}
