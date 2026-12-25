package com.azur.scnujw.ui.screens

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.MotionDurationScale
import com.azur.scnujw.ui.components.RoundIconButton
import kotlinx.coroutines.delay
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.local.AcademicOverview
import com.azur.scnujw.data.local.CurriculumCourse
import com.azur.scnujw.data.local.CurriculumNode
import com.azur.scnujw.ui.components.DeckBody
import com.azur.scnujw.ui.components.DeckStatus
import com.azur.scnujw.ui.components.DeckMoreHint
import com.azur.scnujw.ui.components.DeckPreviewDivider
import com.azur.scnujw.ui.components.DeckPreviewHeader
import com.azur.scnujw.ui.components.DeckPreviewRow
import com.azur.scnujw.ui.components.DeckPreviewRows
import com.azur.scnujw.ui.components.DeckTrailingText
import com.azur.scnujw.ui.components.ExpandableContent
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.isActive
import java.util.Locale
import kotlin.math.ceil

/** 学分显示：整数不带小数，其余保留一位；负值（未取到）显示「--」。 */
internal fun formatCredit(value: Double): String = when {
    value < 0 -> "--"
    value % 1.0 == 0.0 -> String.format(Locale.CHINA, "%.0f", value)
    else -> String.format(Locale.CHINA, "%.1f", value)
}

/**
 * 展示用的模块：教务树的根是「主修」（总学分），四大模块（通识 / 大类 / 专业 / 实践）在它下一级；
 * 根有子节点时展开为子节点，没有子节点的根（如「其他课程」）原样保留。
 */
private fun topModules(nodes: List<CurriculumNode>): List<CurriculumNode> {
    val children = nodes.groupBy { it.parentId }
    return nodes.filter { it.parentId.isBlank() }
        .sortedBy { it.sortIndex }
        .flatMap { root -> children[root.id].orEmpty().sortedBy { it.sortIndex }.ifEmpty { listOf(root) } }
}

/** 统计时间只取「月-日」。 */
private fun statDate(raw: String): String =
    Regex("""\d{4}[-/](\d{1,2})[-/](\d{1,2})""").find(raw)?.let { m ->
        "%02d-%02d".format(m.groupValues[1].toInt(), m.groupValues[2].toInt())
    }.orEmpty()

/**
 * 学业卡预览：已获 / 要求学分 + GPA 与统计日期 + 缺口最大的 3 个顶层模块。
 * 版式与成绩、考试卡一致（DeckPreview 系列组件）。
 */
@Composable
fun AcademicCardContent(overview: AcademicOverview?, nodes: List<CurriculumNode>, loading: String? = null) {
    val modules = remember(nodes) { topModules(nodes) }
    // 预览只排有学分要求的模块：未满的在前、缺口大的在前
    val preview = remember(modules) {
        modules.filter { it.requiredCredits >= 0 }
            .sortedWith(compareBy<CurriculumNode> { it.satisfied }.thenByDescending { it.missingCredits })
    }
    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "毕业学分",
            value = if (overview == null || overview.requiredCredits <= 0) "--" else formatCredit(overview.earnedCredits),
            unit = overview?.takeIf { it.requiredCredits > 0 }?.let { "/ ${formatCredit(it.requiredCredits)}" },
            meta = overview?.let {
                listOf(
                    it.gpa.takeIf { g -> g.isNotBlank() }?.let { g -> "GPA $g" },
                    statDate(it.statTime).takeIf { d -> d.isNotBlank() }?.let { d -> "统计于 $d" }
                ).filterNotNull().joinToString(" · ").ifBlank { null }
            }
        )
        DeckPreviewDivider(
            progress = overview?.takeIf { it.requiredCredits > 0 }?.let {
                (it.earnedCredits / it.requiredCredits).toFloat().coerceIn(0f, 1f)
            }
        )

        DeckBody(
            isEmpty = overview == null || preview.isEmpty(),
            loading = loading,
            glyph = Glyph.CHART,
            emptyText = if (overview == null) "同步后显示学业进度" else "培养方案暂未取到"
        ) {
            Column(modifier = Modifier.fillMaxSize()) {
                preview.take(DeckPreviewRows).forEach { node ->
                    DeckPreviewRow(
                        title = node.name,
                        subtitle = "已获 ${formatCredit(node.earnedCredits)} / 要求 ${formatCredit(node.requiredCredits)}"
                    ) {
                        if (node.satisfied) {
                            DeckTrailingText("已满", emphasized = false)
                        } else {
                            DeckTrailingText("差 ${formatCredit(node.missingCredits)}")
                        }
                    }
                }
                DeckMoreHint(total = preview.size, unit = "类")
            }
        }
    }
}

/**
 * 全屏学业：概览卡（总进度 + 进度线 + 五格统计）→ 顶层模块手风琴卡（展开后逐级显示子要求与课程）。
 * 手风琴与课件详情同一实现：箭头旋转 + [ExpandableContent]，展开状态 rememberSaveable。
 */
@Composable
fun AcademicImmersiveList(
    overview: AcademicOverview?,
    nodes: List<CurriculumNode>,
    courses: List<CurriculumCourse>,
    modifier: Modifier = Modifier,
    loading: String? = null
) {
    if (overview == null) {
        DeckStatus(loading = loading, glyph = Glyph.CHART, emptyText = "点右上角刷新获取学业情况", modifier = modifier)
        return
    }
    val modules = remember(nodes) { topModules(nodes) }
    val children = remember(nodes) { nodes.groupBy { it.parentId } }
    val coursesByNode = remember(courses) { courses.groupBy { it.nodeId } }

    BoxWithConstraints(modifier.fillMaxSize()) {
        val viewportHeight = maxHeight
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = detailListPadding(),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            item(key = "overview") { AcademicOverviewCard(overview) }
            if (modules.isEmpty()) {
                item(key = "empty") {
                    Box(Modifier.fillMaxWidth().height(200.dp)) {
                        DeckStatus(loading = loading, glyph = Glyph.CHART, emptyText = "培养方案暂未取到")
                    }
                }
            } else {
                items(modules, key = { "module-${it.id}" }, contentType = { "academic_module" }) { module ->
                    ModuleCard(module, children, coursesByNode, viewportHeight)
                }
            }
        }
    }
}

@Composable
private fun AcademicOverviewCard(overview: AcademicOverview) {
    val fraction = if (overview.requiredCredits > 0) {
        (overview.earnedCredits / overview.requiredCredits).coerceIn(0.0, 1.0).toFloat()
    } else 0f
    val bar = remember { Animatable(0f) }
    LaunchedEffect(fraction) { bar.animateTo(fraction, AppMotion.rail()) }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(20.dp))
            .background(ColorTokens.GlassRow)
            .padding(20.dp)
    ) {
        Row(verticalAlignment = Alignment.Bottom) {
            Column(modifier = Modifier.weight(1f)) {
                Text("毕业学分", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                Row {
                    Text(
                        text = if (overview.requiredCredits > 0) formatCredit(overview.earnedCredits) else "--",
                        // 与成绩概览大数字同一字阶：比例数字 + 字距 -3%
                        style = ScnuType.numeral(
                            fontSize = 42.sp,
                            letterSpacing = (-1.26).sp,
                            lineHeight = 48.sp,
                            proportional = true
                        ),
                        modifier = Modifier.alignByBaseline()
                    )
                    if (overview.requiredCredits > 0) {
                        Spacer(Modifier.width(4.dp))
                        Text(
                            text = "/ ${formatCredit(overview.requiredCredits)}",
                            style = ScnuType.numeric(fontSize = 15.sp, color = ColorTokens.TextSecondary),
                            modifier = Modifier.alignByBaseline()
                        )
                    }
                }
            }
            Column(horizontalAlignment = Alignment.End) {
                Text("平均学分绩点", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                Text(
                    text = overview.gpa.ifBlank { "--" },
                    style = ScnuType.numeral(
                        fontSize = 26.sp,
                        letterSpacing = (-0.78).sp,
                        lineHeight = 32.sp,
                        proportional = true
                    )
                )
            }
        }
        Spacer(Modifier.height(14.dp))
        // 进度线：轨道 GlassControl，已获部分墨黑；进度只在绘制阶段读取
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(2.dp)
                .clip(CircleShape)
                .background(ColorTokens.GlassControl)
                .drawBehind {
                    drawRoundRect(
                        color = ColorTokens.TextPrimary,
                        size = Size(size.width * bar.value, size.height),
                        cornerRadius = CornerRadius(size.height / 2f)
                    )
                }
        )
        Spacer(Modifier.height(16.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            val cells = listOf(
                "通过" to overview.passedCount,
                "未通过" to overview.failedCount,
                "未修" to overview.notTakenCount,
                "在读" to overview.inProgressCount,
                "计划外" to overview.extraPassedCount + overview.extraFailedCount
            )
            cells.forEachIndexed { index, (label, value) ->
                if (index > 0) {
                    Box(
                        modifier = Modifier
                            .width(0.5.dp)
                            .height(26.dp)
                            .background(ColorTokens.Hairline)
                    )
                }
                Column(
                    modifier = Modifier.weight(1f),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Text(
                        text = value.toString(),
                        style = ScnuType.numeral(fontSize = 18.sp, lineHeight = 22.sp)
                    )
                    Text(
                        text = label,
                        style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextTertiary)
                    )
                }
            }
        }
        if (overview.statTime.isNotBlank()) {
            Spacer(Modifier.height(12.dp))
            Text(
                text = "统计时间 ${overview.statTime}",
                style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary)
            )
        }
    }
}

@Composable
private fun ModuleCard(
    module: CurriculumNode,
    children: Map<String, List<CurriculumNode>>,
    coursesByNode: Map<String, List<CurriculumCourse>>,
    viewportHeight: Dp
) {
    var expanded by rememberSaveable(module.id) { mutableStateOf(false) }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.98f else 1f, AppMotion.microFeedback(), label = "moduleCardPress")
    val rotation by animateFloatAsState(if (expanded) 180f else 0f, AppMotion.microFeedback(), label = "moduleChevron")
    val shape = RoundedCornerShape(18.dp)

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(shape)
            .background(ColorTokens.GlassRow)
            .border(0.5.dp, ColorTokens.CardStroke, shape)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(interactionSource = interaction, indication = null) { expanded = !expanded }
                .heightIn(min = 62.dp)
                .padding(start = 18.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = module.name,
                    fontSize = 15.5.sp,
                    fontWeight = FontWeight.Medium,
                    color = ColorTokens.TextPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Spacer(Modifier.height(3.dp))
                Text(
                    text = nodeSubtitle(module),
                    style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextMeta),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Spacer(Modifier.width(12.dp))
            NodeTrailing(module, emphasizedSize = 15.sp)
            Spacer(Modifier.width(10.dp))
            LinearGlyph(
                glyph = Glyph.CHEVRON_DOWN,
                tint = ColorTokens.TextTertiary,
                modifier = Modifier
                    .size(14.dp)
                    .graphicsLayer { rotationZ = rotation },
                strokeWidthDp = 1.5f
            )
        }
        ExpandableContent(expanded, animatedHeightLimit = viewportHeight) {
            Box(
                modifier = Modifier
                    .padding(horizontal = 18.dp)
                    .fillMaxWidth()
                    .height(0.5.dp)
                    .background(ColorTokens.Hairline)
            )
            Column(modifier = Modifier.padding(bottom = 8.dp)) {
                NodeBody(module, level = 0, children = children, coursesByNode = coursesByNode)
            }
        }
    }
}

/** 节点展开内容：先列本节点下的课程，再逐个子节点（缩进 12dp / 级）。 */
@Composable
private fun NodeBody(
    node: CurriculumNode,
    level: Int,
    children: Map<String, List<CurriculumNode>>,
    coursesByNode: Map<String, List<CurriculumCourse>>
) {
    val indent = (18 + 12 * level).dp
    coursesByNode[node.id].orEmpty().forEach { course -> CourseLine(course, indent) }
    children[node.id].orEmpty().sortedBy { it.sortIndex }.forEach { child ->
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 48.dp)
                .padding(start = indent, end = 16.dp, top = 10.dp, bottom = 6.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = child.name,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = ColorTokens.TextTag,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    text = nodeSubtitle(child),
                    style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Spacer(Modifier.width(10.dp))
            NodeTrailing(child, emphasizedSize = 13.sp)
        }
        NodeBody(child, level + 1, children, coursesByNode)
    }
}

@Composable
private fun CourseLine(course: CurriculumCourse, indent: androidx.compose.ui.unit.Dp) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 50.dp)
            .padding(start = indent, end = 16.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = DisplayTextFormatter.cleanCourseName(course.name),
                fontSize = 13.5.sp,
                lineHeight = 18.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            Text(
                text = listOf(
                    course.credit.takeIf { it.isNotBlank() }?.let { "$it 学分" },
                    course.status.takeIf { it.isNotBlank() },
                    course.termText.ifBlank { course.suggestedTerm.takeIf { s -> s.isNotBlank() }?.let { s -> "建议 $s" } }
                ).filterNotNull().filter { it.isNotBlank() }.joinToString(" · "),
                style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextMeta, lineHeight = 15.sp),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
        Spacer(Modifier.width(10.dp))
        if (course.bestScore.isNotBlank()) {
            DeckTrailingText(course.bestScore)
        } else {
            DeckTrailingText(course.status.ifBlank { "未修" }, emphasized = false)
        }
    }
}

private fun nodeSubtitle(node: CurriculumNode): String = buildList {
    when {
        node.requiredCredits >= 0 ->
            add("已获 ${formatCredit(node.earnedCredits)} / 要求 ${formatCredit(node.requiredCredits)}")
        node.earnedCredits >= 0 -> add("已获 ${formatCredit(node.earnedCredits)} 学分")
        else -> add("无学分要求")
    }
    if (node.courseTotal > 0) add("共 ${node.courseTotal} 门 · 通过 ${node.coursePassed} 门")
    if (node.logic.isNotBlank()) add(node.logic)
}.joinToString(" · ")

@Composable
private fun NodeTrailing(node: CurriculumNode, emphasizedSize: androidx.compose.ui.unit.TextUnit) {
    // 无学分要求的节点（其他课程、创新创业情况）：只显示课程门数，不显示缺口
    if (node.requiredCredits < 0) {
        if (node.courseTotal > 0) {
            Text("${node.courseTotal} 门", style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextTertiary))
        }
        return
    }
    if (node.satisfied) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            LinearGlyph(
                glyph = Glyph.CHECK,
                tint = ColorTokens.TextSecondary,
                modifier = Modifier.size(12.dp),
                strokeWidthDp = 1.6f
            )
            Spacer(Modifier.width(3.dp))
            Text("已满", style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextSecondary))
        }
    } else {
        Text(
            text = "差 ${formatCredit(node.missingCredits)}",
            style = ScnuType.numeric(fontSize = emphasizedSize, fontWeight = FontWeight.SemiBold, color = ColorTokens.TextPrimary)
        )
    }
}

/**
 * 全屏页顶栏的轻量入口胶囊：样式照搬 [TermChip]（32dp / 圆角 16 / GlassRow / 0.5dp ChipBorder），前置 12dp 线性图标。
 */
@Composable
fun TopBarChip(glyph: Glyph, label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.94f else 1f, AppMotion.microFeedback(), label = "topBarChip")
    val shape = RoundedCornerShape(16.dp)
    Row(
        modifier = modifier
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .height(32.dp)
            .clip(shape)
            .background(ColorTokens.GlassRow)
            .border(0.5.dp, ColorTokens.ChipBorder, shape)
            .clickable(interactionSource = interaction, indication = null, onClick = onClick)
            .padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        LinearGlyph(glyph = glyph, tint = ColorTokens.TextSecondary, modifier = Modifier.size(12.dp), strokeWidthDp = 1.5f)
        Spacer(Modifier.width(5.dp))
        Text(
            text = label,
            style = ScnuType.numeric(fontSize = 12.5.sp, fontWeight = FontWeight.Medium, color = ColorTokens.TextPrimary),
            maxLines = 1
        )
    }
}

/**
 * 顶栏刷新按钮：36dp 圆形，与「我的」页同步按钮同一做法——加载中匀速旋转，结束时弹簧转到最近整圈落位。
 */
@Composable
fun TopBarRefreshButton(loading: Boolean, onClick: () -> Unit, label: String = "刷新") {
    val rotation = remember { Animatable(0f) }
    LaunchedEffect(loading) {
        if (loading) {
            while (isActive) {
                if (coroutineContext[MotionDurationScale]?.scaleFactor == 0f) {
                    rotation.snapTo(0f)
                    delay(300)
                } else {
                    rotation.animateTo(360f, tween(durationMillis = 900, easing = LinearEasing))
                    rotation.snapTo(0f)
                }
            }
        } else if (rotation.value % 360f != 0f) {
            val target = ceil(rotation.value / 360f) * 360f
            rotation.animateTo(target, AppMotion.spinSettle())
            rotation.snapTo(0f)
        }
    }
    RoundIconButton(
        glyph = Glyph.REFRESH,
        label = label,
        onClick = onClick,
        enabled = !loading,
        iconModifier = Modifier.graphicsLayer { rotationZ = rotation.value }
    )
}
