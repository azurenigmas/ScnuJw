package com.azur.scnujw.ui.components

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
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
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.FilteredCourse
import com.azur.scnujw.data.local.JwxtMessage
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.screens.LocalDetailTopInset
import com.azur.scnujw.ui.screens.MessagesImmersiveList
import com.azur.scnujw.ui.screens.isUnseen
import com.azur.scnujw.ui.screens.messageTimeLabel
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop

/**
 * 消息全屏页：从课表顶栏铃铛原位形变铺满屏幕，返回时原路缩回铃铛。
 * 顶栏与功能页全屏页同一套液态玻璃（取列表画面折射），列表从玻璃顶栏下方滚过。
 */
@Composable
fun RootMessagesOverlay(
    origin: Rect?,
    progress: Animatable<Float, AnimationVector1D>,
    messages: List<JwxtMessage>,
    onOpenMessage: (JwxtMessage, Rect) -> Unit,
    onMarkAllSeen: () -> Unit,
    onDismiss: () -> Unit,
    thisTerm: Term = SemesterMath.currentTerm(),
    filtered: List<FilteredCourse> = emptyList(),
    onOpenFiltered: (FilteredCourse, Rect) -> Unit = { _, _ -> }
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val hasUnseen = messages.any { it.isUnseen() } || filtered.any { it.isUnseen() }
    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier.fillMaxSize(),
        // 起点与铃铛同材质（GlassRow 胶囊），终点为画布色
        containerColor = ColorTokens.GlassRow,
        containerColorEnd = ColorTokens.CanvasBg,
        containerGlass = LocalAmbientBackdrop.current,
        veilColor = ColorTokens.GlassRow,
        startCorner = 20.dp,
        endCorner = 0.dp,
        scrimAlpha = 0.14f,
        dismissOnScrimTap = false,
        progress = progress
    ) { close ->
        val listBackdrop = rememberSafeLayerBackdrop()
        val barHeight = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 56.dp
        Box(modifier = Modifier.fillMaxSize()) {
            CompositionLocalProvider(LocalDetailTopInset provides barHeight) {
                MessagesImmersiveList(
                    messages = messages,
                    tab = tab,
                    onTabChange = { tab = it },
                    onOpen = onOpenMessage,
                    thisTerm = thisTerm,
                    filtered = filtered,
                    onOpenFiltered = onOpenFiltered,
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
                    title = "消息",
                    onBack = { close.close() },
                    trailing = {
                        // 一键已读：只清本地未看标记（行首圆点），不向服务端标记已阅；没有未看消息时不显示
                        if (hasUnseen) {
                            RoundIconButton(glyph = Glyph.CHECK, label = "本机全部标为已查看", onClick = onMarkAllSeen)
                        }
                    }
                )
            }
        }
    }
}

/**
 * 消息详情：从被点的列表行原位展开为居中玻璃面板（参数同密钥输入面板）；点遮罩、返回键或右上角关闭原路缩回。
 * 只读展示，不向服务端标记已阅。
 */
@Composable
fun RootMessageDetailOverlay(
    message: JwxtMessage,
    origin: Rect?,
    onDismiss: () -> Unit
) {
    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier
            .fillMaxWidth(0.86f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        veilColor = ColorTokens.GlassRow,
        startCorner = 20.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.24f
    ) { close ->
        Column(modifier = Modifier.padding(start = 22.dp, end = 16.dp, top = 18.dp, bottom = 22.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                Column(modifier = Modifier.weight(1f).padding(top = 4.dp)) {
                    Text(text = message.title, style = ScnuType.Headline)
                    val meta = listOf(messageTimeLabel(message.createdAt), message.role)
                        .filter { it.isNotBlank() }
                        .joinToString(" · ")
                    if (meta.isNotBlank()) {
                        Spacer(Modifier.height(4.dp))
                        Text(text = meta, style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextTertiary))
                    }
                }
                Spacer(Modifier.width(8.dp))
                RoundIconButton(glyph = Glyph.CLOSE, label = "关闭", onClick = { close.close() })
            }
            Spacer(Modifier.height(16.dp))
            Text(
                text = message.content.ifBlank { "无正文" },
                style = ScnuType.Body,
                modifier = Modifier
                    .padding(end = 6.dp)
                    .heightIn(max = 420.dp)
                    .verticalScroll(rememberScrollState())
            )
        }
    }
}

/**
 * 筛选结果详情：从收件箱「筛选」行原位展开，面板参数同消息详情；字段逐行列出，空字段不显示。
 */
@Composable
fun RootFilteredDetailOverlay(
    course: FilteredCourse,
    origin: Rect?,
    onDismiss: () -> Unit
) {
    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier
            .fillMaxWidth(0.86f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        veilColor = ColorTokens.GlassRow,
        startCorner = 20.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.24f
    ) { close ->
        Column(modifier = Modifier.padding(start = 22.dp, end = 16.dp, top = 18.dp, bottom = 22.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                Column(modifier = Modifier.weight(1f).padding(top = 4.dp)) {
                    Text(text = course.name, style = ScnuType.Headline)
                    Spacer(Modifier.height(4.dp))
                    Text(text = "选课被筛选", style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextTertiary))
                }
                Spacer(Modifier.width(8.dp))
                RoundIconButton(glyph = Glyph.CLOSE, label = "关闭", onClick = { close.close() })
            }
            Spacer(Modifier.height(16.dp))
            listOf(
                "课程号" to course.code,
                "教学班" to course.className,
                "教师" to course.teacher,
                "上课时间" to course.time,
                "上课地点" to course.place,
                "教学模式" to course.mode,
                "选课时间" to course.selectedAt
            ).filter { it.second.isNotBlank() }.forEach { (label, value) ->
                Row(modifier = Modifier.padding(vertical = 5.dp), verticalAlignment = Alignment.Top) {
                    Text(
                        text = label,
                        style = ScnuType.numeric(fontSize = 13.sp, color = ColorTokens.TextTertiary),
                        modifier = Modifier.width(72.dp)
                    )
                    Text(text = value, style = ScnuType.Body, modifier = Modifier.weight(1f))
                }
            }
        }
    }
}
