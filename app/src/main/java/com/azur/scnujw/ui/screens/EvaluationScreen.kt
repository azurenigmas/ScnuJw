package com.azur.scnujw.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import com.azur.scnujw.ui.components.RetryStatus
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.network.EvalCourse
import com.azur.scnujw.ui.EvaluationUiState
import com.azur.scnujw.ui.components.DeckBody
import com.azur.scnujw.ui.components.DeckMoreHint
import com.azur.scnujw.ui.components.DeckPreviewDivider
import com.azur.scnujw.ui.components.DeckPreviewHeader
import com.azur.scnujw.ui.components.DeckPreviewRow
import com.azur.scnujw.ui.components.DeckPreviewRows
import com.azur.scnujw.ui.components.DeckStatus
import com.azur.scnujw.ui.components.DeckTrailingText
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter

internal fun evalEmptyText(error: String?): String = when {
    error == null -> "暂无评价课程"
    error.contains("未开放") -> "评价未开放"
    else -> error
}

internal fun evalStatusText(course: EvalCourse): String = course.statusText.ifBlank {
    when (course.tjzt) {
        "1" -> "已提交"
        "0" -> "已保存"
        else -> "未评"
    }
}

/** 评教卡预览：未评门数 + 已提交说明 + 前 3 门（未提交在前）；版式同考试卡。 */
@Composable
fun EvaluationCardContent(state: EvaluationUiState) {
    val preview = remember(state.courses) { state.courses.sortedBy { it.submitted } }
    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "未评",
            value = state.pending.toString(),
            unit = "门",
            meta = state.stats?.let { "已提交 ${it.submitted} 门" }
        )
        DeckPreviewDivider()

        DeckBody(
            isEmpty = preview.isEmpty(),
            loading = if (state.loading) "正在加载评价" else null,
            glyph = Glyph.EVALUATE,
            emptyText = evalEmptyText(state.error)
        ) {
            Column(modifier = Modifier.fillMaxSize()) {
                preview.take(DeckPreviewRows).forEach { course ->
                    DeckPreviewRow(
                        title = DisplayTextFormatter.cleanCourseName(course.courseName),
                        subtitle = course.teacher.ifBlank { null }
                    ) {
                        DeckTrailingText(text = evalStatusText(course), emphasized = !course.submitted)
                    }
                }
                DeckMoreHint(total = preview.size, unit = "门")
            }
        }
    }
}

/** 全屏评教：概览卡（未评 / 已保存 / 已提交）+ 课程分组卡；点课程从该行原位展开评价表。 */
@Composable
fun EvaluationImmersiveList(
    state: EvaluationUiState,
    onOpen: (EvalCourse, Rect) -> Unit,
    modifier: Modifier = Modifier,
    onRetry: () -> Unit = {}
) {
    val courses = remember(state.courses) { state.courses.sortedBy { it.submitted } }
    val hasData = state.stats != null || courses.isNotEmpty()

    LazyColumn(modifier = modifier.fillMaxSize(), contentPadding = detailListPadding()) {
        item(key = "overview") {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(20.dp))
                    .background(ColorTokens.GlassRow)
                    .padding(20.dp),
                verticalAlignment = Alignment.Bottom
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("未评", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                    Text(
                        text = if (hasData) state.pending.toString() else "--",
                        style = ScnuType.numeral(
                            fontSize = 42.sp,
                            letterSpacing = (-1.26).sp,
                            lineHeight = 48.sp,
                            proportional = true
                        )
                    )
                }
                EvalOverviewStat(label = "已保存", value = state.stats?.saved)
                Spacer(Modifier.width(20.dp))
                EvalOverviewStat(label = "已提交", value = state.stats?.submitted)
            }
            state.preloadProgress?.let {
                Text(
                    text = it,
                    style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary),
                    modifier = Modifier.padding(start = 4.dp, top = 8.dp)
                )
            }
            Spacer(Modifier.height(12.dp))
        }

        val failure = state.error?.takeUnless { it.contains("未开放") }
        if (failure != null) {
            item(key = "failure") {
                RetryStatus(failure, onRetry = onRetry, loading = state.loading)
            }
        }
        if (courses.isEmpty() && failure == null) {
            item(key = "empty") {
                Box(Modifier.fillMaxWidth().height(240.dp)) {
                    DeckStatus(
                        loading = if (state.loading) "正在加载评价" else null,
                        glyph = Glyph.EVALUATE,
                        emptyText = evalEmptyText(state.error)
                    )
                }
            }
        } else if (courses.isNotEmpty()) {
            itemsIndexed(courses, key = { _, it -> it.key }) { index, course ->
                EvalCourseRow(course = course, index = index, count = courses.size, onOpen = onOpen)
            }
        }

        item(key = "note") {
            Text(
                text = "评教功能未经评价开放期实测，如遇异常请用右上角「网页版」",
                style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary),
                textAlign = TextAlign.Center,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(top = 16.dp)
            )
        }
    }
}

@Composable
private fun EvalOverviewStat(label: String, value: Int?) {
    Column(horizontalAlignment = Alignment.End) {
        Text(label, fontSize = 12.sp, color = ColorTokens.TextSecondary)
        Text(
            text = value?.toString() ?: "--",
            style = ScnuType.numeral(
                fontSize = 26.sp,
                letterSpacing = (-0.78).sp,
                lineHeight = 32.sp,
                proportional = true
            )
        )
    }
}

@Composable
private fun EvalCourseRow(
    course: EvalCourse,
    index: Int,
    count: Int,
    onOpen: (EvalCourse, Rect) -> Unit
) {
    val ref = remember { BoundsRef() }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .onGloballyPositioned { ref.rect = it.boundsInRoot() }
            .groupedRow(index, count)
            .background(if (pressed) ColorTokens.GlassSelected else Color.Transparent)
            .clickable(interactionSource = interaction, indication = null) { onOpen(course, ref.rect) }
            .height(66.dp)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = DisplayTextFormatter.cleanCourseName(course.courseName),
                fontSize = 15.5.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Spacer(Modifier.height(3.dp))
            Text(
                text = listOf(course.teacher, course.className).filter { it.isNotBlank() }.joinToString(" · "),
                style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextSecondary),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
        Spacer(Modifier.width(12.dp))
        Text(
            text = evalStatusText(course),
            style = ScnuType.numeric(
                fontSize = 12.5.sp,
                fontWeight = if (course.submitted) FontWeight.Normal else FontWeight.SemiBold,
                color = if (course.submitted) ColorTokens.TextTertiary else ColorTokens.TextPrimary
            ),
            maxLines = 1
        )
        Spacer(Modifier.width(6.dp))
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(14.dp),
            strokeWidthDp = 1.5f
        )
    }
}
