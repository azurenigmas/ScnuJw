package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.unit.dp
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.Textbook
import com.azur.scnujw.ui.screens.HubService
import com.azur.scnujw.ui.screens.LocalDetailTopInset
import com.azur.scnujw.ui.screens.ServiceTileMorphStart
import com.azur.scnujw.ui.screens.TermChip
import com.azur.scnujw.ui.screens.TextbookImmersiveList
import com.azur.scnujw.ui.screens.TopBarRefreshButton
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop

/**
 * 教材信息全屏页：从功能页「教务服务」Bento 磁贴原位形变铺满屏幕，返回时原路缩回磁贴。
 */
@Composable
fun RootTextbookOverlay(
    origin: () -> Rect,
    progress: Animatable<Float, AnimationVector1D>,
    term: Term,
    textbooks: List<Textbook>,
    loading: Boolean,
    error: String?,
    onRequestTermPicker: (Rect) -> Unit,
    onRefresh: () -> Unit,
    onCoverChange: (Boolean) -> Unit,
    onDismiss: () -> Unit
) {
    MorphOverlay(
        origin = origin(),
        liveOrigin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier.fillMaxSize(),
        containerColor = ColorTokens.CardSurface.copy(alpha = DeckGlassAlpha),
        containerColorEnd = ColorTokens.CanvasBg,
        containerGlass = LocalAmbientBackdrop.current,
        veilColor = null,
        startCorner = 22.dp,
        endCorner = 0.dp,
        scrimAlpha = 0.14f,
        dismissOnScrimTap = false,
        onCoverChange = onCoverChange,
        progress = progress,
        startContent = {
            ServiceTileMorphStart(
                service = HubService.TEXTBOOKS,
                textbooks = textbooks,
                textbookLoading = loading
            )
        }
    ) { close ->
        val listBackdrop = rememberSafeLayerBackdrop()
        val barHeight = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 56.dp
        Box(modifier = Modifier.fillMaxSize()) {
            CompositionLocalProvider(LocalDetailTopInset provides barHeight) {
                TextbookImmersiveList(
                    textbooks = textbooks,
                    term = term,
                    loading = loading,
                    error = error,
                    onRetry = onRefresh,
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
                    title = "教材信息",
                    onBack = { close.close() },
                    trailing = {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            TermChip(term = term, onClick = onRequestTermPicker)
                            Spacer(Modifier.width(8.dp))
                            TopBarRefreshButton(loading = loading, onClick = onRefresh)
                        }
                    }
                )
                IndeterminateLine(
                    visible = loading && textbooks.isNotEmpty(),
                    modifier = Modifier.align(Alignment.BottomCenter)
                )
            }
        }
    }
}
