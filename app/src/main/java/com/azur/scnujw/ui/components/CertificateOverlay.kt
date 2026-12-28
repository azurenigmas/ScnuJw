package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.azur.scnujw.data.CertificateRepository
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.network.CertificateApi.CertRecord
import com.azur.scnujw.ui.screens.CertificateImmersiveList
import com.azur.scnujw.ui.screens.HubService
import com.azur.scnujw.ui.screens.LocalDetailTopInset
import com.azur.scnujw.ui.screens.ServiceTileMorphStart
import com.azur.scnujw.ui.screens.TopBarRefreshButton
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop

/**
 * 电子证明全屏页：从功能页「教务服务」磁贴或成绩 / 学业顶栏胶囊原位形变铺满屏幕，返回时原路缩回来源。
 * 顶栏与消息、功能页全屏页同一套液态玻璃；请求进行中顶栏下沿显示 2dp 不定进度线。
 */
@Composable
fun RootCertificateOverlay(
    origin: Rect?,
    state: CertificateRepository.State,
    previews: Map<String, CertificateRepository.Preview>,
    downloads: Map<String, DownloadCenter.DownloadState>,
    onRefresh: () -> Unit,
    onLoadPreview: (String) -> Unit,
    onDownloadRecord: (CertRecord) -> Unit,
    onDismiss: () -> Unit,
    liveOrigin: (() -> Rect)? = null,
    fromBento: Boolean = false,
    onCoverChange: ((Boolean) -> Unit)? = null,
    progress: Animatable<Float, AnimationVector1D> = remember {
        Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold)
    },
    startCorner: Dp = 16.dp
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    MorphOverlay(
        origin = liveOrigin?.invoke() ?: origin,
        liveOrigin = liveOrigin,
        onDismissed = onDismiss,
        containerModifier = Modifier.fillMaxSize(),
        // 从 Bento 磁贴打开时复用磁贴起始内容做无缝容器形变，零尾帧闪烁；从顶栏胶囊打开时沿用胶囊面纱
        containerColor = if (fromBento) ColorTokens.CardSurface.copy(alpha = DeckGlassAlpha) else ColorTokens.GlassRow,
        containerColorEnd = ColorTokens.CanvasBg,
        containerGlass = LocalAmbientBackdrop.current,
        veilColor = if (fromBento) null else ColorTokens.GlassRow,
        startCorner = startCorner,
        endCorner = 0.dp,
        scrimAlpha = 0.14f,
        dismissOnScrimTap = false,
        onCoverChange = onCoverChange,
        progress = progress,
        startContent = if (fromBento) {
            { ServiceTileMorphStart(service = HubService.CERTIFICATE, certificate = state) }
        } else null
    ) { close ->
        val listBackdrop = rememberSafeLayerBackdrop()
        val barHeight = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 56.dp
        Box(modifier = Modifier.fillMaxSize()) {
            CompositionLocalProvider(LocalDetailTopInset provides barHeight) {
                CertificateImmersiveList(
                    state = state,
                    previews = previews,
                    downloads = downloads,
                    tab = tab,
                    onTabChange = { tab = it },
                    onLoadPreview = onLoadPreview,
                    onDownloadRecord = onDownloadRecord,
                    onRefresh = onRefresh,
                    modifier = Modifier
                        .fillMaxSize()
                        .safeLayerBackdrop(listBackdrop)
                        .ambientFill(LocalAmbientBackdrop.current)
                )
            }
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .liquidGlass(
                        backdrop = listBackdrop,
                        shape = RoundedCornerShape(0.dp),
                        blurRadius = 16.dp,
                        refractionHeight = 12.dp,
                        refractionAmount = 16.dp,
                        surface = ColorTokens.CanvasBg,
                        surfaceAlpha = 0.72f
                    )
                    .statusBarsPadding()
            ) {
                DetailTopBar(
                    title = "电子证明",
                    onBack = { close.close() },
                    trailing = { TopBarRefreshButton(loading = state.loading, onClick = onRefresh) }
                )
                IndeterminateLine(
                    visible = state.loading && when (tab) {
                        0 -> state.transcripts.isNotEmpty()
                        1 -> state.proves.isNotEmpty() || state.types.isNotEmpty()
                        else -> state.records.isNotEmpty()
                    },
                    modifier = Modifier.align(Alignment.BottomCenter)
                )
            }
        }
    }
}
