package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import kotlinx.coroutines.launch

/**
 * 登录页 ↔ 主界面的切换容器（写法同 [RootTabHost]：两页同时组合，一个 Animatable 驱动，只做位移与缩放）。
 *
 * - 登录成功：登录页整体上移 48dp 并缩到 0.96，主界面从底部推入，上缘圆角与投影随进度收起。
 * - 退出登录：主界面缩到 0.92 并下沉出屏，露出登录页从 0.96 回到 1；主界面下沉过半时登录页才开始错峰入场
 *   （[login] 收到 entranceReady），否则入场在主界面背后提前播完、露出时已静止；
 *   动画播完才回调 [onLogoutAnimated]（真正清空数据），否则数据先被清空就没有内容可做动画。
 * - 进度 0 = 登录页，1 = 主界面；静止时只组合其中一页。
 */
@Composable
fun SessionHost(
    loggedIn: Boolean,
    onLogoutAnimated: () -> Unit,
    login: @Composable (entranceReady: Boolean) -> Unit,
    /** playEntrance：由登录进入（冷启动已登录为 false）；entranceReady：主界面推入过半，可以开始错峰入场。 */
    main: @Composable (requestLogout: () -> Unit, playEntrance: Boolean, entranceReady: Boolean) -> Unit
) {
    val scope = rememberCoroutineScope()
    val progress = remember {
        Animatable(if (loggedIn) 1f else 0f, visibilityThreshold = AppMotion.PreciseThreshold)
    }
    var showLogin by remember { mutableStateOf(!loggedIn) }
    var showMain by remember { mutableStateOf(loggedIn) }
    var exiting by remember { mutableStateOf(false) }
    val latestLogout by rememberUpdatedState(onLogoutAnimated)
    // 进度低于一半 = 主界面已下沉过半，登录页可以开始入场；冷启动未登录时进度为 0，直接入场
    val entranceReady by remember { derivedStateOf { progress.value < 0.5f } }
    // 登录进入时主界面推入过半，课表开始错峰入场；与退出时登录页入场同一阈值
    var mainFromLogin by remember { mutableStateOf(false) }
    val mainEntranceReady by remember { derivedStateOf { progress.value > 0.5f } }

    LaunchedEffect(loggedIn) {
        if (loggedIn) {
            exiting = false
            // 进度未到 1 = 由登录页切入（冷启动已登录进度本来就是 1，不播入场）
            if (progress.value < 1f) mainFromLogin = true
            showMain = true
            if (progress.value < 1f) progress.animateTo(1f, AppMotion.precise(AppMotion.spatialTransition()))
            showLogin = false
        } else {
            // 主动退出时动画已播完（进度为 0）；会话被动失效时在这里补播
            showLogin = true
            if (progress.value > 0f) progress.animateTo(0f, AppMotion.precise(AppMotion.spatialTransition()))
            showMain = false
            exiting = false
        }
    }

    val requestLogout: () -> Unit = remember {
        {
            if (!exiting) {
                exiting = true
                showLogin = true
                scope.launch {
                    progress.animateTo(0f, AppMotion.precise(AppMotion.spatialTransition()))
                    latestLogout()
                }
            }
        }
    }

    // 切换途中两页之间露出的底也铺环境光，与登录页、主界面的背景一致
    Box(modifier = Modifier.fillMaxSize().ambientBackground()) {
        if (showLogin) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        val p = progress.value
                        val s = 1f - 0.04f * p
                        scaleX = s
                        scaleY = s
                        translationY = -p * 48.dp.toPx()
                    }
            ) {
                login(entranceReady)
            }
        }
        if (showMain) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .graphicsLayer {
                        val p = progress.value
                        val rest = 1f - p
                        val s = if (exiting) 0.92f + 0.08f * p else 1f
                        scaleX = s
                        scaleY = s
                        translationY = rest * size.height
                        clip = rest > 0f
                        shape = RoundedCornerShape((28f * rest.coerceIn(0f, 1f)).dp)
                        shadowElevation = if (rest > 0f) 18.dp.toPx() * (rest * 4f).coerceAtMost(1f) else 0f
                    }
            ) {
                main(requestLogout, mainFromLogin, mainEntranceReady)
            }
        }
    }
}
