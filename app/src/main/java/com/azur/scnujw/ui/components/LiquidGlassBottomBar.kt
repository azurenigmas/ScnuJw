package com.azur.scnujw.ui.components

import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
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
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import com.azur.scnujw.R
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import kotlin.math.abs
import kotlin.math.roundToInt

enum class RootTab { TIMETABLE, HUB, SETTINGS }

/**
 * 底部悬浮液态玻璃导航栏：采用 kubai087/kubai-icons 官方线性 / 双色图标，
 * 未选中态展示细线轮廓，选中态平滑切换为双色微浮雕，克制清晰、零冗余跳动。
 */
@Composable
fun FloatingGlassNavBar(
    selectedTab: RootTab,
    onSelectTab: (RootTab) -> Unit,
    modifier: Modifier = Modifier
) {
    val tabs = RootTab.entries
    val selectedIndex = tabs.indexOf(selectedTab)
    val haptic = LocalHapticFeedback.current

    val pillPos = remember { Animatable(selectedIndex.toFloat()) }
    LaunchedEffect(selectedIndex) {
        pillPos.animateTo(
            targetValue = selectedIndex.toFloat(),
            animationSpec = AppMotion.liquidPill()
        )
    }

    val outerHeight = 58.dp
    val innerPadding = 5.dp
    val pillWidth = 68.dp
    val gap = 6.dp
    val totalWidth = pillWidth * tabs.size + gap * (tabs.size - 1) + innerPadding * 2

    val stepPx = with(LocalDensity.current) { (pillWidth + gap).toPx() }

    Box(
        modifier = modifier
            .width(totalWidth)
            .height(outerHeight)
            .selectableGroup()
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
                        val stretchX = (abs(pillPos.velocity) * 0.024f).coerceIn(0f, 0.12f)
                        scaleX = 1f + stretchX
                        scaleY = 1f - stretchX * 0.16f
                    }
                    .width(pillWidth)
                    .fillMaxHeight()
                    .clip(CircleShape)
                    .background(ColorTokens.NavPillBg)
            )

            Row(
                modifier = Modifier.fillMaxSize(),
                horizontalArrangement = Arrangement.spacedBy(gap),
                verticalAlignment = Alignment.CenterVertically
            ) {
                tabs.forEachIndexed { index, tab ->
                    val active = index == selectedIndex
                    val tint by animateColorAsState(
                        targetValue = if (active) ColorTokens.NavActiveIcon else ColorTokens.NavInactiveIcon,
                        animationSpec = AppMotion.microFeedback(),
                        label = "navIconTint"
                    )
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
                            ) {
                                if (!active) {
                                    haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                    onSelectTab(tab)
                                }
                            },
                        contentAlignment = Alignment.Center
                    ) {
                        KubaiNavIcon(tab = tab, active = active, tint = tint)
                    }
                }
            }
        }
    }
}

@Composable
private fun KubaiNavIcon(tab: RootTab, active: Boolean, tint: Color) {
    val progress by animateFloatAsState(
        targetValue = if (active) 1f else 0f,
        animationSpec = AppMotion.microFeedback(),
        label = "kubaiNavProgress"
    )
    val lineRes = when (tab) {
        RootTab.TIMETABLE -> R.drawable.ic_kubai_calendar_line
        RootTab.HUB -> R.drawable.ic_kubai_grid_line
        RootTab.SETTINGS -> R.drawable.ic_kubai_user_line
    }
    val duotoneRes = when (tab) {
        RootTab.TIMETABLE -> R.drawable.ic_kubai_calendar_duotone
        RootTab.HUB -> R.drawable.ic_kubai_grid_duotone
        RootTab.SETTINGS -> R.drawable.ic_kubai_user_duotone
    }

    Box(
        modifier = Modifier
            .size(22.dp)
            .graphicsLayer {
                val s = 1f + 0.05f * progress
                scaleX = s
                scaleY = s
            },
        contentAlignment = Alignment.Center
    ) {
        if (progress < 0.99f) {
            Icon(
                painter = painterResource(lineRes),
                contentDescription = null,
                tint = tint,
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer { alpha = (1f - progress).coerceIn(0f, 1f) }
            )
        }
        if (progress > 0.01f) {
            Icon(
                painter = painterResource(duotoneRes),
                contentDescription = null,
                tint = tint,
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer { alpha = progress.coerceIn(0f, 1f) }
            )
        }
    }
}
