package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.network.EvalCourse
import com.azur.scnujw.data.network.EvalIndicator
import com.azur.scnujw.ui.EvalCommentLimit
import com.azur.scnujw.ui.EvalFormState
import com.azur.scnujw.ui.EvaluationUiState
import com.azur.scnujw.ui.fullAgreeScores
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.screens.EvaluationImmersiveList
import com.azur.scnujw.ui.screens.HubService
import com.azur.scnujw.ui.screens.LocalDetailTopInset
import com.azur.scnujw.ui.screens.ServiceTileMorphStart
import com.azur.scnujw.ui.screens.TopBarChip
import com.azur.scnujw.ui.screens.TopBarRefreshButton
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop

/** 一行最多放的评分选项数：5 个等级正好一行。 */
private const val OptionsPerRow = 5

/**
 * 教学评价列表全屏页：从功能页「教务服务」Bento 磁贴原位形变展开，收回落回磁贴。
 */
@Composable
fun RootEvaluationOverlay(
    origin: () -> Rect,
    progress: Animatable<Float, AnimationVector1D>,
    state: EvaluationUiState,
    onOpenCourse: (EvalCourse, Rect) -> Unit,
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
            ServiceTileMorphStart(service = HubService.EVALUATION, evaluation = state)
        }
    ) { close ->
        val listBackdrop = rememberSafeLayerBackdrop()
        val barHeight = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 56.dp
        Box(modifier = Modifier.fillMaxSize()) {
            CompositionLocalProvider(LocalDetailTopInset provides barHeight) {
                EvaluationImmersiveList(
                    state = state,
                    onOpen = onOpenCourse,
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
                    title = "教学评价",
                    onBack = { close.close() },
                    trailing = { TopBarRefreshButton(loading = state.loading, onClick = onRefresh) }
                )
                IndeterminateLine(
                    visible = state.loading && state.courses.isNotEmpty(),
                    modifier = Modifier.align(Alignment.BottomCenter)
                )
            }
        }
    }
}

/**
 * 评价表全屏页：从评教列表的课程行原位展开，收回落回该行。
 * 结构同功能页全屏：内容铺环境光并录进顶栏背景源，玻璃顶栏与底部按钮栏悬浮其上。
 * 已提交的课程只读：选项不可点，不显示保存 / 提交。
 */
@Composable
fun RootEvaluationFormOverlay(
    state: EvalFormState,
    origin: Rect?,
    onScore: (Int, String) -> Unit,
    onToggleAll: () -> Unit,
    onComment: (String) -> Unit,
    onSave: () -> Unit,
    onSubmit: () -> Unit,
    onReload: () -> Unit,
    onBackDirty: () -> Unit = {},
    onDismiss: () -> Unit
) {
    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier.fillMaxSize(),
        containerColor = ColorTokens.GlassRow,
        containerColorEnd = ColorTokens.CanvasBg,
        containerGlass = LocalAmbientBackdrop.current,
        veilColor = null,
        startCorner = 20.dp,
        endCorner = 0.dp,
        scrimAlpha = 0.14f,
        dismissOnScrimTap = false,
        onBackIntercept = {
            if (state.dirty) {
                onBackDirty()
                true
            } else {
                false
            }
        }
    ) { close ->
        val listBackdrop = rememberSafeLayerBackdrop()
        val topInset = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 56.dp
        val navInset = WindowInsets.navigationBars.asPaddingValues().calculateBottomPadding()
        val form = state.form
        val editable = !state.readOnly && form != null && form.indicators.isNotEmpty()
        val allAgreed = form != null && state.scores.isNotEmpty() && state.scores == form.fullAgreeScores()

        Box(modifier = Modifier.fillMaxSize().imePadding()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .safeLayerBackdrop(listBackdrop)
                    .ambientFill(LocalAmbientBackdrop.current)
            ) {
                if (form == null) {
                    Box(Modifier.fillMaxSize().padding(top = topInset), contentAlignment = Alignment.Center) {
                        if (!state.loading && state.error != null) {
                            RetryStatus(state.error, onRetry = onReload, style = RetryStyle.CENTERED)
                        } else {
                        DeckStatus(
                            loading = if (state.loading) "正在加载评价表" else null,
                            glyph = Glyph.EVALUATE,
                            emptyText = state.error ?: "评价表为空"
                        )
                        }
                    }
                } else {
                    EvalFormList(
                        state = state,
                        editable = editable,
                        padding = PaddingValues(
                            start = 16.dp,
                            end = 16.dp,
                            top = topInset + 4.dp,
                            bottom = navInset + (if (editable) 74.dp else 0.dp) + 32.dp
                        ),
                        onScore = onScore,
                        onComment = onComment
                    )
                }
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
                    title = "评教",
                    onBack = {
                        if (state.dirty) onBackDirty() else close.close()
                    },
                    trailing = {
                        when {
                            editable -> TopBarChip(
                                glyph = Glyph.CHECK,
                                label = if (allAgreed) "取消全部勾选" else "一键勾选「完全同意」",
                                onClick = onToggleAll
                            )
                            form == null && !state.loading -> TopBarChip(
                                glyph = Glyph.REFRESH,
                                label = "重新加载",
                                onClick = onReload
                            )
                        }
                    }
                )
                IndeterminateLine(
                    visible = state.loading || state.saving,
                    modifier = Modifier.align(Alignment.BottomCenter)
                )
            }

            if (editable) {
                Row(
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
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
                        .navigationBarsPadding()
                        .padding(horizontal = 16.dp, vertical = 12.dp)
                ) {
                    SheetButton(
                        label = "保存",
                        filled = false,
                        modifier = Modifier.weight(1f),
                        enabled = !state.saving,
                        onClick = onSave
                    )
                    Spacer(Modifier.width(12.dp))
                    SheetButton(
                        label = "提交",
                        filled = true,
                        modifier = Modifier.weight(1f),
                        enabled = !state.saving,
                        onClick = onSubmit
                    )
                }
            }
        }
    }
}

@Composable
private fun EvalFormList(
    state: EvalFormState,
    editable: Boolean,
    padding: PaddingValues,
    onScore: (Int, String) -> Unit,
    onComment: (String) -> Unit
) {
    val form = state.form ?: return
    val course = state.course
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = padding,
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        item(key = "head") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(20.dp))
                    .background(ColorTokens.GlassRow)
                    .padding(20.dp)
            ) {
                Text(text = DisplayTextFormatter.cleanCourseName(course.courseName), style = ScnuType.Headline)
                val meta = listOf(course.teacher, course.className).filter { it.isNotBlank() }.joinToString(" · ")
                if (meta.isNotBlank()) {
                    Spacer(Modifier.height(4.dp))
                    Text(text = meta, style = ScnuType.Caption)
                }
                if (form.courseInfo.isNotBlank()) {
                    Spacer(Modifier.height(8.dp))
                    Text(text = form.courseInfo, style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextTertiary))
                }
                if (state.readOnly) {
                    Spacer(Modifier.height(8.dp))
                    Text(text = "已提交，不可修改", style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextSecondary))
                }
            }
        }

        if (form.indicators.isEmpty()) {
            item(key = "empty") {
                Box(Modifier.fillMaxWidth().height(200.dp)) {
                    DeckStatus(loading = null, glyph = Glyph.EVALUATE, emptyText = "未解析到评价指标")
                }
            }
        }

        itemsIndexed(form.indicators, key = { i, it -> "$i|${it.pjzbxmId}" }) { i, indicator ->
            EvalIndicatorCard(
                index = i,
                indicator = indicator,
                selected = state.scores[i],
                editable = editable,
                onSelect = { onScore(i, it) }
            )
        }

        item(key = "comment") {
            EvalCommentCard(comment = state.comment, editable = editable, onComment = onComment)
        }
    }
}

/** 一项指标：标题（必填标记）+ 该行全部选项，每行最多 5 个、等宽。 */
@Composable
private fun EvalIndicatorCard(
    index: Int,
    indicator: EvalIndicator,
    selected: String?,
    editable: Boolean,
    onSelect: (String) -> Unit
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(ColorTokens.GlassRow)
            .padding(16.dp)
    ) {
        Row(verticalAlignment = Alignment.Top) {
            Text(text = "${index + 1}. ${indicator.title}", style = ScnuType.Body, modifier = Modifier.weight(1f))
            if (indicator.required) {
                Spacer(Modifier.width(8.dp))
                Text(text = "必填", style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextTertiary))
            }
        }
        Spacer(Modifier.height(12.dp))
        if (indicator.options.isEmpty()) {
            Text(text = "未提供选项", style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextTertiary))
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                indicator.options.chunked(OptionsPerRow).forEach { row ->
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        row.forEach { option ->
                            EvalOptionPill(
                                label = option.label,
                                selected = option.id == selected,
                                enabled = editable,
                                modifier = Modifier.weight(1f),
                                onClick = { onSelect(option.id) }
                            )
                        }
                        repeat(OptionsPerRow - row.size) { Spacer(Modifier.weight(1f)) }
                    }
                }
            }
        }
    }
}

/** 评分选项胶囊：未选为 0.5dp 描边，选中为 GlassSelected 底 + 1dp 墨色描边；按压回弹。 */
@Composable
private fun EvalOptionPill(
    label: String,
    selected: Boolean,
    enabled: Boolean,
    modifier: Modifier = Modifier,
    onClick: () -> Unit
) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.94f else 1f, AppMotion.microFeedback(), label = "evalOption")
    val shape = RoundedCornerShape(10.dp)
    Box(
        modifier = modifier
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .heightIn(min = 36.dp)
            .clip(shape)
            .background(if (selected) ColorTokens.GlassSelected else Color.Transparent)
            .border(
                width = if (selected) 1.dp else 0.5.dp,
                color = if (selected) ColorTokens.TextPrimary else ColorTokens.ChipBorder,
                shape = shape
            )
            .clickable(interactionSource = interaction, indication = null, enabled = enabled, onClick = onClick)
            .padding(horizontal = 4.dp, vertical = 8.dp),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = label.ifBlank { "—" },
            style = ScnuType.numeric(
                fontSize = 12.sp,
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                color = if (selected) ColorTokens.TextPrimary else ColorTokens.TextSecondary
            ),
            textAlign = TextAlign.Center,
            maxLines = 2
        )
    }
}

/** 评语：输入框样式同密钥输入面板，右下角字数。 */
@Composable
private fun EvalCommentCard(comment: String, editable: Boolean, onComment: (String) -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(ColorTokens.GlassRow)
            .padding(16.dp)
    ) {
        Text(text = "评语", style = ScnuType.Body.copy(fontWeight = FontWeight.Medium))
        Spacer(Modifier.height(10.dp))
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 96.dp)
                .clip(RoundedCornerShape(14.dp))
                .background(ColorTokens.GlassControl)
                .padding(14.dp)
        ) {
            if (comment.isEmpty()) {
                Text(
                    text = if (editable) "选填，最多 $EvalCommentLimit 字" else "无",
                    style = TextStyle(fontSize = 15.sp, lineHeight = 22.sp, color = ColorTokens.TextTertiary)
                )
            }
            BasicTextField(
                value = comment,
                onValueChange = onComment,
                enabled = editable,
                textStyle = TextStyle(fontSize = 15.sp, lineHeight = 22.sp, color = ColorTokens.TextPrimary),
                cursorBrush = SolidColor(ColorTokens.TextPrimary),
                modifier = Modifier.fillMaxWidth()
            )
        }
        Spacer(Modifier.height(6.dp))
        Text(
            text = "${comment.length} / $EvalCommentLimit",
            style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextTertiary),
            modifier = Modifier.align(Alignment.End)
        )
    }
}

/**
 * 提交确认：弹出面板（catalog Dialog 材质）。点「提交」先收回面板，收回动画结束后再真正提交。
 */
@Composable
fun RootEvalSubmitConfirmOverlay(onConfirm: () -> Unit, onDismiss: () -> Unit) {
    var confirmed by remember { mutableStateOf(false) }
    val haptic = LocalHapticFeedback.current
    MorphOverlay(
        origin = null,
        onDismissed = { if (confirmed) onConfirm() else onDismiss() },
        containerModifier = Modifier
            .fillMaxWidth(0.86f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        startCorner = 24.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.24f
    ) { close ->
        Column(modifier = Modifier.padding(22.dp)) {
            Text("提交评价", style = ScnuType.Headline)
            Spacer(Modifier.height(4.dp))
            Text("提交后不可修改，确认提交？", style = ScnuType.Caption)
            Spacer(Modifier.height(18.dp))
            Row {
                SheetButton(label = "取消", filled = false, modifier = Modifier.weight(1f)) { close.close() }
                Spacer(Modifier.width(10.dp))
                SheetButton(label = "提交", filled = true, modifier = Modifier.weight(1f)) {
                    haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                    confirmed = true
                    close.close()
                }
            }
        }
    }
}

/** 未保存评教内容返回确认面板。 */
@Composable
fun RootEvalDiscardConfirmOverlay(
    onSaveDraft: () -> Unit,
    onDiscard: () -> Unit,
    onDismiss: () -> Unit
) {
    var pendingAction by remember { mutableStateOf<Int>(0) }
    MorphOverlay(
        origin = null,
        onDismissed = {
            when (pendingAction) {
                1 -> onSaveDraft()
                2 -> onDiscard()
                else -> onDismiss()
            }
        },
        containerModifier = Modifier
            .fillMaxWidth(0.86f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        startCorner = 24.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.24f
    ) { close ->
        Column(modifier = Modifier.padding(22.dp)) {
            Text("放弃未保存的评教内容？", style = ScnuType.Headline)
            Spacer(Modifier.height(4.dp))
            Text("你可以先保存草稿，或继续编辑。", style = ScnuType.Caption)
            Spacer(Modifier.height(18.dp))
            SheetButton(label = "保存草稿并退出", filled = true, modifier = Modifier.fillMaxWidth()) {
                pendingAction = 1
                close.close()
            }
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                SheetButton(label = "放弃修改", filled = false, modifier = Modifier.weight(1f)) {
                    pendingAction = 2
                    close.close()
                }
                SheetButton(label = "继续编辑", filled = false, modifier = Modifier.weight(1f)) {
                    pendingAction = 0
                    close.close()
                }
            }
        }
    }
}
