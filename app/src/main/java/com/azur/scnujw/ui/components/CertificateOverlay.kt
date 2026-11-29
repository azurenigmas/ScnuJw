package com.azur.scnujw.ui.components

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
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.unit.dp
import com.azur.scnujw.data.CertificateRepository
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.network.CertificateApi.CertRecord
import com.azur.scnujw.ui.screens.CertificateImmersiveList
import com.azur.scnujw.ui.screens.LocalDetailTopInset
import com.azur.scnujw.ui.screens.TopBarRefreshButton
import com.azur.scnujw.ui.theme.ColorTokens
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop

/**
 * 电子证明全屏页：从成绩 / 学业顶栏的「电子证明」胶囊原位形变铺满屏幕，返回时原路缩回胶囊。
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
    onDismiss: () -> Unit
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier.fillMaxSize(),
        // 起点与胶囊同材质（GlassRow、16dp 圆角），终点为画布色
        containerColor = ColorTokens.GlassRow,
        containerColorEnd = ColorTokens.CanvasBg,
        containerGlass = LocalAmbientBackdrop.current,
        veilColor = ColorTokens.GlassRow,
        startCorner = 16.dp,
        endCorner = 0.dp,
        scrimAlpha = 0.14f,
        dismissOnScrimTap = false
    ) { close ->
        val listBackdrop = rememberLayerBackdrop()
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
                        .layerBackdrop(listBackdrop)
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
