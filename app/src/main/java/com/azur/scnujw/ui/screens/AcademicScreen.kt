package com.azur.scnujw.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.Role
import com.azur.scnujw.data.network.GradeDetailItem
import com.azur.scnujw.data.network.calculateWeightedGpa
import com.azur.scnujw.data.network.calculateWeightedGpaOrNull
import com.azur.scnujw.data.network.effectiveGpa
import com.azur.scnujw.ui.components.DeckLoadingState
import com.azur.scnujw.ui.components.ExpandableContent
import com.azur.scnujw.ui.components.RetryStatus
import com.azur.scnujw.ui.components.RetryStyle
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.animation.core.animateFloatAsState
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.ui.components.DeckBody
import com.azur.scnujw.ui.components.DeckStatus
import androidx.compose.runtime.compositionLocalOf
import com.azur.scnujw.ui.components.DeckMoreHint
import com.azur.scnujw.ui.components.DeckPreviewDivider
import com.azur.scnujw.ui.components.DeckPreviewHeader
import com.azur.scnujw.ui.components.DeckPreviewRow
import com.azur.scnujw.ui.components.DeckPreviewRows
import com.azur.scnujw.ui.components.DeckTrailingText
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.delay
import java.util.Locale

private const val MINUTE_MS = 60L * 1000L
private const val HOUR_MS = 60L * MINUTE_MS
private const val DAY_MS = 24L * HOUR_MS

/** 当前时间，每分钟刷新一次，供考试倒计时使用。 */
@Composable
private fun rememberNow(): Long {
    val now by produceState(System.currentTimeMillis()) {
        while (true) {
            delay(MINUTE_MS)
            value = System.currentTimeMillis()
        }
    }
    return now
}

/** 距考试：跨自然日按日历天数显示，当日按小时 / 分钟显示。 */
private fun countdownText(target: Long, now: Long, suffix: String): String =
    DisplayTextFormatter.formatExamCountdown(target, now, suffix = suffix)

fun weightedGpaOrNull(grades: List<Grade>): Double? = calculateWeightedGpaOrNull(grades)

fun weightedGpa(grades: List<Grade>): Double = calculateWeightedGpa(grades)

/**
 * 学期选择器：明确可点击的浅白胶囊（32dp / 圆角 16 / 0.5dp #DCDCD6 描边 / 水平 12dp），
 * 显示「2024-25 春 ⌄」。
 */
@Composable
fun TermChip(term: Term, onClick: (Rect) -> Unit, modifier: Modifier = Modifier) {
    val ref = remember { BoundsRef() }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.94f else 1f, AppMotion.microFeedback(), label = "termChip")
    val shape = RoundedCornerShape(16.dp)
    Row(
        modifier = modifier
            .onGloballyPositioned { ref.rect = it.boundsInRoot() }
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .height(32.dp)
            .clip(shape)
            .background(ColorTokens.GlassRow)
            .border(0.5.dp, ColorTokens.ChipBorder, shape)
            .clickable(interactionSource = interaction, indication = null) { onClick(ref.rect) }
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = term.shortLabel,
            style = ScnuType.numeric(fontSize = 12.5.sp, fontWeight = FontWeight.Medium, color = ColorTokens.TextPrimary),
            maxLines = 1
        )
        Spacer(Modifier.width(5.dp))
        LinearGlyph(
            glyph = Glyph.CHEVRON_DOWN,
            tint = ColorTokens.TextSecondary,
            modifier = Modifier.size(12.dp),
            strokeWidthDp = 1.5f
        )
    }
}

/**
 * 成绩卡预览：加权绩点 + 学分说明 + 前 3 门成绩。
 * 提供 [onRequestTermPicker] 时卡头右侧显示学期胶囊，点开从胶囊原位形变出学期选择；胶囊消费点击，不展开卡片。
 */
@Composable
fun GradesCardContent(
    grades: List<Grade>,
    term: Term,
    onRequestTermPicker: ((Rect) -> Unit)? = null,
    loading: String? = null
) {
    val gpa = remember(grades) { weightedGpaOrNull(grades) }
    val credits = remember(grades) { grades.sumOf { it.credit } }

    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "加权绩点",
            value = if (gpa == null) "--" else String.format(Locale.CHINA, "%.2f", gpa),
            meta = when {
                onRequestTermPicker != null -> if (grades.isEmpty()) null else String.format(Locale.CHINA, "%.1f 学分", credits)
                grades.isEmpty() -> term.shortLabel
                else -> String.format(Locale.CHINA, "%s · %.1f 学分", term.shortLabel, credits)
            },
            trailing = if (onRequestTermPicker != null) {
                { TermChip(term = term, onClick = onRequestTermPicker) }
            } else null
        )
        DeckPreviewDivider()

        DeckBody(isEmpty = grades.isEmpty(), loading = loading, glyph = Glyph.CHART, emptyText = "该学期暂无成绩") {
            Column(modifier = Modifier.fillMaxSize()) {
                grades.take(DeckPreviewRows).forEach { grade ->
                    DeckPreviewRow(
                        title = DisplayTextFormatter.cleanCourseName(grade.name),
                        subtitle = buildString {
                            append(String.format(Locale.CHINA, "%.1f 学分", grade.credit))
                            val effectiveGpa = grade.effectiveGpa()
                            if (effectiveGpa >= 0) append(String.format(Locale.CHINA, " · 绩点 %.1f", effectiveGpa))
                        }
                    ) {
                        DeckTrailingText(grade.score)
                    }
                }
                DeckMoreHint(total = grades.size, unit = "门")
            }
        }
    }
}

/** 考试卡预览：待考门数 + 一行学期说明 + 最近 3 场。 */
@Composable
fun ExamsCardContent(
    exams: List<Exam>,
    term: Term,
    onRequestTermPicker: ((Rect) -> Unit)? = null,
    loading: String? = null
) {
    val now = rememberNow()
    val pending = remember(exams, now / MINUTE_MS) {
        exams.filter { it.timestamp <= 0L || it.timestamp > now }
            .sortedBy { if (it.timestamp <= 0L) Long.MAX_VALUE else it.timestamp }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "待考",
            value = pending.size.toString(),
            unit = "门",
            meta = if (onRequestTermPicker != null) null else term.shortLabel,
            trailing = if (onRequestTermPicker != null) {
                { TermChip(term = term, onClick = onRequestTermPicker) }
            } else null
        )
        DeckPreviewDivider()

        DeckBody(isEmpty = exams.isEmpty(), loading = loading, glyph = Glyph.CALENDAR, emptyText = "该学期暂无考试安排") {
            Column(modifier = Modifier.fillMaxSize()) {
                val preview = if (pending.isNotEmpty()) pending else exams
                preview.take(DeckPreviewRows).forEach { exam ->
                    val ahead = exam.timestamp > now
                    val past = exam.timestamp in 1..now
                    DeckPreviewRow(
                        title = DisplayTextFormatter.cleanCourseName(exam.name),
                        subtitle = DisplayTextFormatter.formatExamCardSubtitle(exam.timeText, exam.location)
                    ) {
                        DeckTrailingText(
                            text = when {
                                ahead -> countdownText(exam.timestamp, now, suffix = "")
                                past -> "已结束"
                                DisplayTextFormatter.isExamUnreleased(exam.timeText) -> "未放开"
                                else -> "待定"
                            },
                            emphasized = ahead
                        )
                    }
                }
                DeckMoreHint(total = preview.size, unit = "场")
            }
        }
    }
}

@Composable
private fun Hairline(modifier: Modifier = Modifier, start: Dp = 0.dp, end: Dp = 0.dp) {
    Box(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = start, end = end)
            .height(0.5.dp)
            .background(ColorTokens.Hairline)
    )
}

@Composable
private fun PreviewRow(
    title: String,
    subtitle: String?,
    trailing: String,
    height: Dp = 34.dp
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(height),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            if (!subtitle.isNullOrBlank()) {
                Text(
                    text = subtitle,
                    style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextMeta, lineHeight = 14.sp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        Spacer(Modifier.width(10.dp))
        Text(
            text = trailing,
            style = ScnuType.numeric(fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = ColorTokens.TextPrimary)
        )
    }
}

/** 全屏页玻璃顶栏悬浮在列表之上时，列表顶部要让出的高度（状态栏 + 顶栏）。 */
val LocalDetailTopInset = compositionLocalOf { 0.dp }

/** 二级页列表统一内边距：左右 16dp，顶部让出玻璃顶栏并留出 16dp 呼吸间距，底部让出系统导航栏。 */
@Composable
internal fun detailListPadding(): PaddingValues {
    val nav = WindowInsets.navigationBars.asPaddingValues()
    val topInset = LocalDetailTopInset.current
    return PaddingValues(
        start = 16.dp,
        end = 16.dp,
        top = if (topInset > 0.dp) topInset + 16.dp else 4.dp,
        bottom = nav.calculateBottomPadding() + 32.dp
    )
}

/**
 * 分组容器中的一行：首行上圆角 20、末行下圆角 20，中间直角，整体拼成一张纯白圆角卡；
 * 行间分隔线左右内缩 18dp。
 */
internal fun Modifier.groupedRow(index: Int, count: Int, radius: Dp = 20.dp): Modifier {
    val first = index == 0
    val last = index == count - 1
    val shape = RoundedCornerShape(
        topStart = if (first) radius else 0.dp,
        topEnd = if (first) radius else 0.dp,
        bottomStart = if (last) radius else 0.dp,
        bottomEnd = if (last) radius else 0.dp
    )
    return this
        .clip(shape)
        .background(ColorTokens.GlassRow)
        .drawBehind {
            if (!last) {
                val inset = 18.dp.toPx()
                val stroke = 0.5.dp.toPx()
                drawLine(
                    color = ColorTokens.Hairline,
                    start = Offset(inset, size.height - stroke / 2f),
                    end = Offset(size.width - inset, size.height - stroke / 2f),
                    strokeWidth = stroke
                )
            }
        }
}

/** 全屏成绩：概览卡 + 课程成绩分组卡；所选学期有第二类课时，列表最底部再加一组。 */
@Composable
fun GradesImmersiveList(
    grades: List<Grade>,
    modifier: Modifier = Modifier,
    secondClass: List<com.azur.scnujw.data.local.SecondClassGrade> = emptyList(),
    loading: String? = null,
    details: Map<String, List<GradeDetailItem>> = emptyMap(),
    detailLoading: Set<String> = emptySet(),
    detailErrors: Map<String, String> = emptyMap(),
    onLoadDetail: (Grade) -> Unit = {},
    onSync: () -> Unit = {},
    onOpenCertificate: ((Rect) -> Unit)? = null
) {
    val gpa = remember(grades) { weightedGpaOrNull(grades) }
    val credits = remember(grades) { grades.sumOf { it.credit } }

    LazyColumn(modifier = modifier.fillMaxSize(), contentPadding = detailListPadding()) {
        item(key = "overview") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(20.dp))
                    .background(ColorTokens.GlassRow)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(20.dp),
                    verticalAlignment = Alignment.Bottom
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text("加权绩点", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                        Text(
                            text = if (gpa == null) "--" else String.format(Locale.CHINA, "%.2f", gpa),
                            // 概览大数字：比例数字 + 字距 -3%
                            style = ScnuType.numeral(
                                fontSize = 42.sp,
                                letterSpacing = (-1.26).sp,
                                lineHeight = 48.sp,
                                proportional = true
                            )
                        )
                    }
                    Column(horizontalAlignment = Alignment.End) {
                        Text("总学分", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                        Text(
                            text = String.format(Locale.CHINA, "%.1f", credits),
                            style = ScnuType.numeral(
                                fontSize = 26.sp,
                                letterSpacing = (-0.78).sp,
                                lineHeight = 32.sp,
                                proportional = true
                            )
                        )
                        Text(
                            text = "${grades.size} 门课程",
                            style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary)
                        )
                    }
                }
                if (onOpenCertificate != null) {
                    val certRef = remember { BoundsRef() }
                    Hairline(start = 20.dp, end = 20.dp)
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .onGloballyPositioned { certRef.rect = it.boundsInRoot() }
                            .clickable(role = Role.Button) { onOpenCertificate(certRef.rect) }
                            .padding(horizontal = 20.dp, vertical = 13.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        LinearGlyph(
                            glyph = Glyph.CERTIFICATE,
                            tint = ColorTokens.TextSecondary,
                            modifier = Modifier.size(16.dp)
                        )
                        Spacer(Modifier.width(8.dp))
                        Text(
                            text = "校务行电子成绩单与证明",
                            fontSize = 13.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = ColorTokens.TextSecondary,
                            modifier = Modifier.weight(1f)
                        )
                        LinearGlyph(
                            glyph = Glyph.CHEVRON_RIGHT,
                            tint = ColorTokens.TextTertiary,
                            modifier = Modifier.size(14.dp)
                        )
                    }
                }
            }
            Spacer(Modifier.height(12.dp))
        }

        if (grades.isEmpty()) {
            item(key = "empty") {
                Box(Modifier.fillMaxWidth().height(240.dp)) {
                    DeckStatus(loading = loading, glyph = Glyph.CHART, emptyText = "该学期暂无成绩")
                }
            }
        } else {
            itemsIndexed(grades, key = { _, it -> it.id }, contentType = { _, _ -> "grade_row" }) { index, grade ->
                var expanded by rememberSaveable(grade.id) { mutableStateOf(false) }
                val canLoad = grade.jxbId.isNotBlank()
                LaunchedEffect(expanded, canLoad, grade.id) {
                    if (expanded && canLoad && grade.id !in detailErrors) onLoadDetail(grade)
                }
                Column(Modifier.fillMaxWidth().groupedRow(index, grades.size)) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable(
                                role = Role.Button,
                                onClickLabel = if (expanded) "收起成绩详情" else "展开成绩详情"
                            ) { expanded = !expanded }
                            .heightIn(min = 66.dp)
                            .padding(horizontal = 18.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(
                                text = DisplayTextFormatter.cleanCourseName(grade.name),
                                fontSize = 15.5.sp,
                                fontWeight = FontWeight.Medium,
                                color = ColorTokens.TextPrimary,
                                maxLines = 2,
                                overflow = TextOverflow.Ellipsis
                            )
                            Spacer(Modifier.height(3.dp))
                            Text(
                                text = listOf(
                                    String.format(Locale.CHINA, "%.1f 学分", grade.credit),
                                    grade.courseType,
                                    grade.examMode
                                ).filter { it.isNotBlank() }.joinToString(" · "),
                                style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextMeta),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis
                            )
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(horizontalAlignment = Alignment.End) {
                            Text(
                                text = grade.score,
                                // 列表分数：保持等宽数字，上下行个位、十位对齐；字距 -1%
                                style = ScnuType.numeral(fontSize = 24.sp, letterSpacing = (-0.24).sp, lineHeight = 28.sp)
                            )
                            val effectiveGpa = grade.effectiveGpa()
                            if (effectiveGpa >= 0) {
                                Text(
                                    text = String.format(Locale.CHINA, "GPA %.2f", effectiveGpa),
                                    style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta)
                                )
                            }
                        }
                        Spacer(Modifier.width(8.dp))
                        ExpandChevron(expanded)
                    }
                    ExpandableContent(expanded) {
                        Hairline(start = 18.dp, end = 18.dp)
                        val error = detailErrors[grade.id]
                        val parts = details[grade.id]
                        when {
                            !canLoad -> RetryStatus("同步后显示成绩详情", onRetry = onSync, style = RetryStyle.INLINE)
                            error != null -> RetryStatus(error, onRetry = { onLoadDetail(grade) }, style = RetryStyle.INLINE)
                            grade.id in detailLoading || parts == null ->
                                DeckLoadingState("正在查询成绩详情", Modifier.height(88.dp))
                            parts.isEmpty() -> Text(
                                "暂无成绩明细",
                                style = ScnuType.Subhead,
                                modifier = Modifier.padding(18.dp)
                            )
                            else -> Column(Modifier.padding(horizontal = 18.dp, vertical = 10.dp)) {
                                parts.forEach { part ->
                                    Row(Modifier.fillMaxWidth().padding(vertical = 4.dp)) {
                                        Text(part.name, style = ScnuType.Body, modifier = Modifier.weight(1f))
                                        Text(
                                            listOf(part.weight, part.score).filter { it.isNotBlank() }.joinToString(" · "),
                                            style = ScnuType.numeric(fontSize = 13.sp, color = ColorTokens.TextSecondary)
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        // 第二类课：跟随所选学期（ViewModel 已过滤），与主成绩同一行样式；成绩多为「通过 / 不通过」文本，右侧不显示 GPA
        if (secondClass.isNotEmpty()) {
            item(key = "second-class-header") {
                GroupHeader("第二类课 · 共 ${secondClass.size} 门 · 通过 ${secondClass.count { it.score == "通过" }} 门")
            }
            itemsIndexed(secondClass, key = { _, it -> "sc-${it.id}" }, contentType = { _, _ -> "second_class_row" }) { index, item ->
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .groupedRow(index, secondClass.size)
                        .heightIn(min = 66.dp)
                        .padding(horizontal = 18.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = DisplayTextFormatter.cleanCourseName(item.name),
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.Medium,
                            color = ColorTokens.TextPrimary,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                        Spacer(Modifier.height(3.dp))
                        Text(
                            text = listOf(
                                if (item.xnm.isNotBlank() && item.xqm.isNotBlank()) Term(item.xnm, item.xqm).shortLabel
                                else item.termText,
                                item.belonging,
                                item.teacher
                            ).filter { it.isNotBlank() }.joinToString(" · "),
                            style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextMeta),
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    Spacer(Modifier.width(12.dp))
                    Text(
                        text = item.score,
                        style = ScnuType.numeric(fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = ColorTokens.TextPrimary),
                        maxLines = 1
                    )
                }
            }
        }
    }
}

/**
 * 全屏考试：每场一张纯白卡片，左栏 82dp 衬线大日期 + 时段，0.5dp 竖向发丝线，右栏课程名 + 考场标签。
 * 校区仅在与本学期大多数考试不同时才附加，消除重复噪音。
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ExamsImmersiveList(exams: List<Exam>, modifier: Modifier = Modifier, loading: String? = null) {
    val now = rememberNow()
    if (exams.isEmpty()) {
        DeckStatus(loading = loading, glyph = Glyph.CALENDAR, emptyText = "该学期暂无考试安排", modifier = modifier)
        return
    }
    val defaultCampus = remember(exams) {
        exams.map { DisplayTextFormatter.splitExamPlace(it.location).campus }
            .filter { it.isNotBlank() }
            .groupingBy { it }
            .eachCount()
            .maxByOrNull { it.value }
            ?.key
            .orEmpty()
    }
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = detailListPadding(),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        itemsIndexed(exams, key = { _, it -> it.id }, contentType = { _, _ -> "exam_row" }) { _, exam ->
            val schedule = DisplayTextFormatter.parseExamSchedule(exam.timeText)
            val place = DisplayTextFormatter.splitExamPlace(exam.location)
            val past = exam.timestamp in 1..now
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(16.dp))
                    .background(ColorTokens.GlassRow)
                    .padding(16.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(modifier = Modifier.widthIn(min = 82.dp, max = 104.dp)) {
                    Text(
                        text = schedule?.monthDay ?: "—",
                        style = ScnuType.numeral(
                            fontSize = 22.sp,
                            letterSpacing = (-0.22).sp,
                            lineHeight = 26.sp,
                            color = if (past) ColorTokens.TextTertiary else ColorTokens.TextPrimary
                        ),
                        maxLines = 1,
                        softWrap = false
                    )
                    Text(
                        text = schedule?.timeRange?.ifBlank { null } ?: exam.timeText.ifBlank { "时间待定" },
                        style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextSecondary),
                        maxLines = 1,
                        softWrap = false,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                Spacer(Modifier.width(10.dp))
                Box(
                    modifier = Modifier
                        .width(0.5.dp)
                        .height(34.dp)
                        .background(ColorTokens.Hairline)
                )
                Spacer(Modifier.width(14.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            text = DisplayTextFormatter.cleanCourseName(exam.name),
                            fontSize = 15.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            color = if (past) ColorTokens.TextSecondary else ColorTokens.TextPrimary,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f)
                        )
                        val countdown = when {
                            exam.timestamp <= 0L -> ""
                            past -> "已结束"
                            else -> countdownText(exam.timestamp, now, suffix = "后")
                        }
                        if (countdown.isNotEmpty()) {
                            Spacer(Modifier.width(8.dp))
                            Text(
                                text = countdown,
                                style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary),
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                    }
                    val tags = buildList {
                        if (place.room.isNotBlank()) add(place.room)
                        if (exam.seat.isNotBlank() && !DisplayTextFormatter.isExamUnreleased(exam.seat)) {
                            add("座位 ${exam.seat}")
                        }
                        if (place.campus.isNotBlank() && place.campus != defaultCampus) add(place.campus)
                    }
                    if (tags.isNotEmpty()) {
                        Spacer(Modifier.height(6.dp))
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp)
                        ) {
                            tags.forEach { ExamTag(it) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun ExamTag(text: String) {
    Text(
        text = text,
        style = ScnuType.numeric(fontSize = 12.sp, fontWeight = FontWeight.Medium, color = ColorTokens.TextTag),
        maxLines = 1,
        modifier = Modifier
            .clip(RoundedCornerShape(6.dp))
            .background(ColorTokens.GlassControl)
            .padding(horizontal = 8.dp, vertical = 3.dp)
    )
}
