package com.azur.scnujw.ui.screens

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.local.Announcement
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.MoodleFile
import com.azur.scnujw.data.local.Quiz
import com.azur.scnujw.data.network.arrOrNull
import com.azur.scnujw.data.network.long
import com.azur.scnujw.data.network.objOrNull
import com.azur.scnujw.data.network.text
import com.azur.scnujw.ui.components.DeckBody
import com.azur.scnujw.ui.components.DeckStatus
import com.azur.scnujw.ui.components.DeckMoreHint
import com.azur.scnujw.ui.components.DeckPreviewDivider
import com.azur.scnujw.ui.components.DeckPreviewHeader
import com.azur.scnujw.ui.components.DeckPreviewRow
import com.azur.scnujw.ui.components.DeckPreviewRows
import com.azur.scnujw.ui.components.DeckTrailingText
import com.azur.scnujw.ui.components.DownloadButton
import com.azur.scnujw.ui.components.ExpandableContent
import com.azur.scnujw.ui.components.MinimalSegmented
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.delay
import kotlinx.serialization.json.Json
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

private val DueFormat = SimpleDateFormat("MM-dd HH:mm", Locale.CHINA)
private const val HOUR_MS = 60L * 60L * 1000L
private const val URGENT_HOURS = 48L

private fun pendingOf(assignments: List<Assignment>) = assignments.filter { !it.submitted }
    .sortedBy { if (it.dueDate == 0L) Long.MAX_VALUE else it.dueDate }

private fun completedOf(assignments: List<Assignment>) = assignments.filter { it.submitted }
    .sortedByDescending { it.dueDate }

private fun remainingMillis(assignment: Assignment, now: Long): Long? {
    if (assignment.dueDate <= 0L) return null
    return assignment.dueDate - now
}

private fun isUrgent(assignment: Assignment, remaining: Long?): Boolean =
    !assignment.submitted && remaining != null && remaining in 1..(URGENT_HOURS * HOUR_MS)

/** 作业卡预览：待提交数 + 一行说明 + 最近 3 项未完成。「已完成」切换在全屏页。 */
@Composable
fun AssignmentsCardContent(assignments: List<Assignment>, loading: String? = null) {
    val now = System.currentTimeMillis()
    val pending = remember(assignments) { pendingOf(assignments) }
    val urgentCount = pending.count { isUrgent(it, remainingMillis(it, now)) }

    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "待提交",
            value = pending.size.toString(),
            unit = "项",
            meta = if (urgentCount > 0) "$urgentCount 项 48 小时内截止" else "本学期",
            metaColor = if (urgentCount > 0) ColorTokens.UrgentAccent else ColorTokens.TextMeta
        )
        DeckPreviewDivider()

        // 已有作业但全部完成时不算加载：只有一项作业都还没拿到时才显示加载态
        DeckBody(
            isEmpty = pending.isEmpty(),
            loading = loading.takeIf { assignments.isEmpty() },
            glyph = Glyph.CHECK,
            emptyText = "全部作业已完成"
        ) {
            Column(modifier = Modifier.fillMaxSize()) {
                pending.take(DeckPreviewRows).forEach { item ->
                    val remaining = remainingMillis(item, now)
                    val urgent = isUrgent(item, remaining)
                    DeckPreviewRow(
                        title = DisplayTextFormatter.cleanItemTitle(
                            item.name,
                            fallback = DisplayTextFormatter.cleanCourseName(item.courseName) + "作业"
                        ),
                        subtitle = DisplayTextFormatter.cleanCourseName(item.courseName),
                        accent = if (urgent) ColorTokens.UrgentAccent else null
                    ) {
                        AssignmentTrailing(assignment = item, remaining = remaining, urgent = urgent, numberSize = 17.sp)
                    }
                }
                DeckMoreHint(total = pending.size, unit = "项")
            }
        }
    }
}

@Composable
private fun UrgentMark(visible: Boolean, height: Dp) {
    if (!visible) return
    Box(
        modifier = Modifier
            .width(2.5.dp)
            .height(height)
            .clip(RoundedCornerShape(2.dp))
            .background(ColorTokens.UrgentAccent)
    )
    Spacer(Modifier.width(10.dp))
}

/**
 * 作业右侧状态：
 * - 未完成：西文衬线倒计时数字 + 基线对齐的 11sp 单位（天后 / 小时），≤ 48 小时转赤陶色；
 * - 已批改：衬线分数；未批改：5dp 浅灰圆点 + 「待批改」弱化徽章。
 */
@Composable
private fun AssignmentTrailing(
    assignment: Assignment,
    remaining: Long?,
    urgent: Boolean,
    numberSize: TextUnit
) {
    when {
        assignment.submitted && assignment.gradeText.isNotBlank() &&
            DisplayTextFormatter.isNumericScore(assignment.gradeText) -> {
            Text(
                text = DisplayTextFormatter.formatScore(assignment.gradeText),
                style = ScnuType.numeral(fontSize = numberSize, letterSpacing = (numberSize.value * -0.01f).sp)
            )
        }

        assignment.submitted && assignment.gradeText.isNotBlank() -> {
            Text(
                text = assignment.gradeText,
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 1
            )
        }

        assignment.submitted && assignment.graded -> WeakBadge("已批改")
        assignment.submitted -> WeakBadge("待批改")
        remaining == null -> Text("无截止", fontSize = 12.sp, color = ColorTokens.TextMeta)
        remaining <= 0 -> Text("已截止", fontSize = 12.sp, color = ColorTokens.TextMeta)
        else -> {
            val hours = remaining / HOUR_MS
            val color = if (urgent) ColorTokens.UrgentAccent else ColorTokens.TextPrimary
            val (number, unit) = if (hours <= URGENT_HOURS) {
                (if (hours < 1) "<1" else "$hours") to "小时"
            } else {
                "${hours / 24}" to "天后"
            }
            Row {
                CountdownNumber(number, unit, color, numberSize)
            }
        }
    }
}

@Composable
private fun RowScope.CountdownNumber(number: String, unit: String, color: Color, numberSize: TextUnit) {
    Text(
        text = number,
        // 倒计时保持等宽数字，上下行对齐；字距 -1%
        style = ScnuType.numeral(
            fontSize = numberSize,
            fontWeight = FontWeight.SemiBold,
            color = color,
            letterSpacing = (numberSize.value * -0.01f).sp
        ),
        modifier = Modifier.alignByBaseline()
    )
    Spacer(Modifier.width(3.dp))
    Text(
        text = unit,
        fontSize = 11.sp,
        color = if (color == ColorTokens.TextPrimary) ColorTokens.TextSecondary else color,
        modifier = Modifier.alignByBaseline()
    )
}

@Composable
private fun WeakBadge(text: String) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Box(
            modifier = Modifier
                .size(5.dp)
                .clip(CircleShape)
                .background(ColorTokens.PendingDot)
        )
        Spacer(Modifier.width(5.dp))
        Text(text, fontSize = 12.sp, color = ColorTokens.TextTertiary)
    }
}

@Composable
private fun CardHairline() {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(0.5.dp)
            .background(ColorTokens.Hairline)
    )
}

/** 课件卡预览：最多 3 个文件，只显示文件名与课程；下载与文件大小留在全屏列表。 */
@Composable
fun FilesCardContent(files: List<MoodleFile>, loading: String? = null) {
    val courseCount = remember(files) { files.map { DisplayTextFormatter.cleanCourseName(it.courseName) }.distinct().size }
    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "课件",
            value = files.size.toString(),
            unit = "个",
            meta = "$courseCount 门课程"
        )
        DeckPreviewDivider()

        DeckBody(isEmpty = files.isEmpty(), loading = loading, glyph = Glyph.DOWNLOAD, emptyText = "暂无课件") {
            Column(modifier = Modifier.fillMaxSize()) {
                files.take(DeckPreviewRows).forEach { file ->
                    DeckPreviewRow(
                        title = DisplayTextFormatter.stripFileExtension(file.fileName),
                        subtitle = DisplayTextFormatter.cleanCourseName(file.courseName)
                    )
                }
                DeckMoreHint(total = files.size, unit = "个")
            }
        }
    }
}

/** 公告卡预览：讨论区公告 + 测验。 */
@Composable
fun AnnouncementsCardContent(
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    loading: String? = null
) {
    // 公告按时间倒序在前，测验补位，合计 3 行
    val rows = remember(announcements, quizzes) {
        val ann = announcements.sortedByDescending { it.created }.map {
            Triple(it.subject, DisplayTextFormatter.cleanCourseName(it.courseName), formatTime(it.created))
        }
        val quiz = quizzes.map {
            Triple(
                it.name,
                DisplayTextFormatter.cleanCourseName(it.courseName),
                if (it.closeDate > 0) "截止 ${formatTime(it.closeDate)}" else ""
            )
        }
        (ann + quiz).take(DeckPreviewRows)
    }
    Column(modifier = Modifier.fillMaxSize()) {
        DeckPreviewHeader(
            label = "公告",
            value = announcements.size.toString(),
            unit = "条",
            meta = if (quizzes.isNotEmpty()) "${quizzes.size} 项测验" else "本学期"
        )
        DeckPreviewDivider()

        DeckBody(isEmpty = rows.isEmpty(), loading = loading, glyph = Glyph.BELL, emptyText = "暂无公告") {
            Column(modifier = Modifier.fillMaxSize()) {
                rows.forEach { (title, course, time) ->
                    DeckPreviewRow(title = title, subtitle = course) {
                        DeckTrailingText(time, emphasized = false)
                    }
                }
                DeckMoreHint(total = announcements.size + quizzes.size, unit = "条")
            }
        }
    }
}

/** 全屏作业：顶部汇总栏 + 分段控件，列表收纳在纯白圆角容器内。 */
@Composable
fun AssignmentsImmersiveList(
    assignments: List<Assignment>,
    completedTab: Int,
    onTabChange: (Int) -> Unit,
    downloadStates: Map<String, DownloadCenter.DownloadState>,
    onDownload: (MoodleFile) -> Unit,
    modifier: Modifier = Modifier,
    loading: String? = null
) {
    val now = System.currentTimeMillis()
    val pending = remember(assignments) { pendingOf(assignments) }
    val completed = remember(assignments) { completedOf(assignments) }
    // completed 已按截止倒序，groupBy 保留首次出现顺序，组即按最近一次截止倒序
    val completedGroups = remember(completed) {
        completed.groupBy { DisplayTextFormatter.cleanCourseName(it.courseName) }.toList()
    }
    val visible = if (completedTab == 0) pending else completed
    // 汇总栏不随列表滚动，整体让到玻璃顶栏之下；内部列表不再重复让位
    val topInset = LocalDetailTopInset.current

    Column(modifier = modifier.fillMaxSize().padding(top = topInset)) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 20.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = if (completedTab == 0) "${pending.size} 项待提交" else "${completed.size} 项已完成",
                style = ScnuType.numeric(fontSize = 13.sp, fontWeight = FontWeight.Medium, color = ColorTokens.TextSecondary),
                modifier = Modifier.weight(1f)
            )
            MinimalSegmented(
                labels = listOf("未完成", "已完成"),
                selectedIndex = completedTab,
                onSelect = onTabChange
            )
        }

        if (visible.isEmpty()) {
            DeckStatus(
                loading = loading.takeIf { assignments.isEmpty() },
                glyph = Glyph.CHECK,
                emptyText = if (completedTab == 0) "全部作业已完成" else "暂无已完成作业"
            )
        } else CompositionLocalProvider(LocalDetailTopInset provides 0.dp) {
            LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = detailListPadding()) {
                if (completedTab == 0) {
                    itemsIndexed(visible, key = { _, it -> it.id }, contentType = { _, _ -> "assignment_row" }) { index, assignment ->
                        AssignmentFullRow(assignment, index, visible.size, now, true, downloadStates, onDownload)
                    }
                } else {
                    // 已完成按课程分组（与公告页同一写法）；组按最近一次截止倒序，组内沿用截止倒序
                    completedGroups.forEach { (course, items) ->
                        item(key = "done-$course-${items.firstOrNull()?.courseId ?: 0L}", contentType = "group_header") {
                            GroupHeader(course.ifBlank { "砺儒云" })
                        }
                        itemsIndexed(items, key = { _, it -> it.id }, contentType = { _, _ -> "assignment_row" }) { index, assignment ->
                            AssignmentFullRow(assignment, index, items.size, now, false, downloadStates, onDownload)
                        }
                    }
                }
            }
        }
    }
}

/** 全屏作业行；分组后组标题已是课程名，副标题不再重复课程。 */
@Composable
private fun AssignmentFullRow(
    assignment: Assignment,
    index: Int,
    count: Int,
    now: Long,
    showCourse: Boolean,
    downloadStates: Map<String, DownloadCenter.DownloadState>,
    onDownload: (MoodleFile) -> Unit
) {
    val remaining = remainingMillis(assignment, now)
    val urgent = isUrgent(assignment, remaining)
    var expanded by rememberSaveable(assignment.id) { mutableStateOf(false) }
    val interaction = remember { MutableInteractionSource() }
    val scale = expandablePressScale(interaction)
    Column(Modifier.fillMaxWidth().groupedRow(index, count)) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer { scaleX = scale; scaleY = scale }
                .clickable(
                    interactionSource = interaction,
                    indication = null,
                    role = Role.Button,
                    onClickLabel = if (expanded) "收起作业详情" else "展开作业详情"
                ) { expanded = !expanded }
                .heightIn(min = 66.dp)
                .padding(start = 18.dp, end = 18.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            UrgentMark(visible = urgent, height = 30.dp)
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = DisplayTextFormatter.cleanItemTitle(
                        assignment.name,
                        fallback = DisplayTextFormatter.cleanCourseName(assignment.courseName) + "作业"
                    ),
                    fontSize = 15.5.sp,
                    fontWeight = FontWeight.Medium,
                    color = ColorTokens.TextPrimary,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis
                )
                val subtitle = listOfNotNull(
                    if (assignment.dueDate > 0) "截止 ${DueFormat.format(Date(assignment.dueDate))}" else null,
                    DisplayTextFormatter.cleanCourseName(assignment.courseName).takeIf { showCourse && it.isNotBlank() }
                ).joinToString(" · ")
                if (subtitle.isNotBlank()) {
                    Spacer(Modifier.height(3.dp))
                    Text(
                        text = subtitle,
                        style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextMeta),
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            Spacer(Modifier.width(12.dp))
            AssignmentTrailing(assignment = assignment, remaining = remaining, urgent = urgent, numberSize = 22.sp)
            Spacer(Modifier.width(8.dp))
            ExpandChevron(expanded)
        }
        ExpandableContent(expanded) {
            val attachments = remember(assignment.attachmentsJson, assignment.courseId, assignment.courseName) {
                val entries = runCatching {
                    Json.parseToJsonElement(assignment.attachmentsJson.orEmpty()).arrOrNull()
                }.getOrNull().orEmpty()
                entries.mapNotNull { entry ->
                    val file = entry.objOrNull() ?: return@mapNotNull null
                    MoodleFile(
                        id = file.text("id"), courseId = assignment.courseId,
                        courseName = assignment.courseName, section = "", fileName = file.text("name"),
                        fileUrl = file.text("url"), size = file.long("size"), mimeType = file.text("mimeType")
                    )
                }
            }
            FileDivider()
            if (assignment.intro.isNotBlank() || attachments.isEmpty()) {
                Text(
                    text = assignment.intro.ifBlank { "暂无作业详情" },
                    style = ScnuType.Body,
                    color = ColorTokens.TextSecondary,
                    modifier = Modifier.padding(horizontal = 18.dp, vertical = 12.dp)
                )
            }
            if (attachments.isNotEmpty()) {
                GroupHeader("附件", Modifier.padding(horizontal = 12.dp))
                attachments.forEachIndexed { attachmentIndex, file ->
                    FileDivider()
                    FileRow(file, attachmentIndex, downloadStates[file.id] ?: DownloadCenter.DownloadState()) {
                        onDownload(file)
                    }
                }
            }
        }
    }
}

@Composable
internal fun GroupHeader(text: String, modifier: Modifier = Modifier) {
    Text(
        text = text,
        fontSize = 13.sp,
        fontWeight = FontWeight.SemiBold,
        color = ColorTokens.TextTag,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis,
        modifier = modifier.padding(start = 6.dp, end = 6.dp, top = 18.dp, bottom = 8.dp)
    )
}

/**
 * 全屏课件：每门课一张圆角卡，默认收起，只显示课程名与文件数。
 * 点头部展开：箭头弹簧旋转 0→180°，卡片高度弹簧生长与收回（[ExpandableContent]，自带裁切），文件行错峰上移入场。
 * 展开状态按课程 rememberSaveable，滚出屏幕再回来不丢失。
 */
@Composable
fun FilesImmersiveList(
    files: List<MoodleFile>,
    downloadStates: Map<String, DownloadCenter.DownloadState>,
    onDownload: (MoodleFile) -> Unit,
    modifier: Modifier = Modifier,
    loading: String? = null
) {
    if (files.isEmpty()) {
        DeckStatus(loading = loading, glyph = Glyph.DOWNLOAD, emptyText = "暂无课件", modifier = modifier)
        return
    }
    val groups = remember(files) {
        files.groupBy { it.courseId }.toList().map { (courseId, list) ->
            Triple(courseId, DisplayTextFormatter.cleanCourseName(list.first().courseName), list)
        }
    }
    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = detailListPadding(),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        items(
            items = groups,
            key = { (courseId, course, _) -> "files-$courseId-${course.hashCode()}" },
            contentType = { "file_course_card" }
        ) { (courseId, course, items) ->
            FileCourseCard(
                courseKey = courseId.toString(),
                course = course.ifBlank { "砺儒云" },
                files = items,
                downloadStates = downloadStates,
                onDownload = onDownload
            )
        }
    }
}

@Composable
private fun FileCourseCard(
    courseKey: String,
    course: String,
    files: List<MoodleFile>,
    downloadStates: Map<String, DownloadCenter.DownloadState>,
    onDownload: (MoodleFile) -> Unit
) {
    var expanded by rememberSaveable(courseKey) { mutableStateOf(false) }
    val interaction = remember { MutableInteractionSource() }
    val scale = expandablePressScale(interaction)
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
                .clickable(
                    interactionSource = interaction,
                    indication = null,
                    role = Role.Button,
                    onClickLabel = if (expanded) "收起课件" else "展开课件"
                ) { expanded = !expanded }
                .heightIn(min = 62.dp)
                .padding(start = 18.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = course,
                    fontSize = 15.sp,
                    lineHeight = 20.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = ColorTokens.TextPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "${files.size} 个文件",
                    style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta, lineHeight = 16.sp),
                    maxLines = 1
                )
            }
            Spacer(Modifier.width(12.dp))
            ExpandChevron(expanded)
        }

        ExpandableContent(expanded) {
            files.forEachIndexed { index, file ->
                FileDivider()
                FileRow(
                    file = file,
                    index = index,
                    state = downloadStates[file.id] ?: DownloadCenter.DownloadState(),
                    onDownload = { onDownload(file) }
                )
            }
        }
    }
}

@Composable
private fun expandablePressScale(interaction: MutableInteractionSource): Float {
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.98f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "expandablePress"
    )
    return scale
}

@Composable
internal fun ExpandChevron(expanded: Boolean) {
    val rotation by animateFloatAsState(
        targetValue = if (expanded) 180f else 0f,
        animationSpec = AppMotion.microFeedback(),
        label = "expandChevron"
    )
    LinearGlyph(
        glyph = Glyph.CHEVRON_DOWN,
        tint = ColorTokens.TextSecondary,
        modifier = Modifier.size(16.dp).graphicsLayer { rotationZ = rotation },
        strokeWidthDp = 1.5f
    )
}

@Composable
private fun FileDivider() {
    Box(Modifier.padding(horizontal = 18.dp).fillMaxWidth().height(0.5.dp).background(ColorTokens.Hairline))
}

/** 课件行：展开时按序号错峰上移入场（与学期选择同一写法），只有位移，没有淡入。 */
@Composable
private fun FileRow(
    file: MoodleFile,
    index: Int,
    state: DownloadCenter.DownloadState,
    onDownload: () -> Unit
) {
    val appear = remember { Animatable(0f) }
    LaunchedEffect(Unit) {
        delay(40L + 24L * index.coerceAtMost(8))
        appear.animateTo(1f, AppMotion.staggerItem())
    }
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .graphicsLayer { translationY = (1f - appear.value) * 12.dp.toPx() }
            .heightIn(min = 58.dp)
        .padding(start = 18.dp, end = 12.dp, top = 5.dp, bottom = 5.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = file.fileName,
                fontSize = 14.5.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
            val metadata = listOf(
                if (state.failed) "下载失败，点按重试" else "",
                file.section,
                formatSize(file.size)
            ).filter { it.isNotBlank() }
            if (metadata.isNotEmpty()) {
                Spacer(Modifier.height(3.dp))
                Text(
                    text = metadata.joinToString(" · "),
                    style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        Spacer(Modifier.width(12.dp))
        DownloadButton(state = state, onClick = onDownload, fileName = file.fileName)
    }
}

/** 全屏公告：按课程分组 + 测验与其他，每组一张纯白圆角卡。 */
@Composable
fun AnnouncementsImmersiveList(
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    modifier: Modifier = Modifier,
    loading: String? = null
) {
    if (announcements.isEmpty() && quizzes.isEmpty()) {
        DeckStatus(loading = loading, glyph = Glyph.BELL, emptyText = "暂无公告", modifier = modifier)
        return
    }
    val groups = remember(announcements) {
        announcements.sortedByDescending { it.created }
            .groupBy { DisplayTextFormatter.cleanCourseName(it.courseName) }
    }
    LazyColumn(modifier = modifier.fillMaxSize(), contentPadding = detailListPadding()) {
        groups.forEach { (course, items) ->
            item(key = "ann-$course-${items.firstOrNull()?.courseId ?: 0L}", contentType = "group_header") {
                GroupHeader(course.ifBlank { "砺儒云" })
            }
            itemsIndexed(items, key = { _, it -> it.id }, contentType = { _, _ -> "announcement_row" }) { index, announcement ->
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .groupedRow(index, items.size)
                        .padding(horizontal = 18.dp, vertical = 14.dp)
                ) {
                    Text(
                        text = announcement.subject,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        color = ColorTokens.TextPrimary
                    )
                    Spacer(Modifier.height(3.dp))
                    Text(
                        text = listOfNotNull(
                            announcement.author.takeIf { it.isNotBlank() },
                            if (announcement.created > 0) formatTime(announcement.created) else null
                        ).joinToString(" · "),
                        style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta)
                    )
                    if (announcement.message.isNotBlank()) {
                        Spacer(Modifier.height(6.dp))
                        Text(
                            text = announcement.message,
                            fontSize = 13.sp,
                            lineHeight = 20.sp,
                            color = ColorTokens.TextSecondary
                        )
                    }
                }
            }
        }
        if (quizzes.isNotEmpty()) {
            item(key = "other-header", contentType = "group_header") { GroupHeader("测验与其他") }
            itemsIndexed(quizzes, key = { _, it -> it.id }, contentType = { _, _ -> "quiz_row" }) { index, quiz ->
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .groupedRow(index, quizzes.size)
                        .padding(horizontal = 18.dp, vertical = 14.dp)
                ) {
                    Text(
                        text = quiz.name,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.Medium,
                        color = ColorTokens.TextPrimary
                    )
                    Spacer(Modifier.height(3.dp))
                    Text(
                        text = listOfNotNull(
                            DisplayTextFormatter.cleanCourseName(quiz.courseName).takeIf { it.isNotBlank() },
                            if (quiz.closeDate > 0) "截止 ${formatTime(quiz.closeDate)}" else null
                        ).joinToString(" · "),
                        style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta)
                    )
                }
            }
        }
    }
}

private fun formatTime(epochMillis: Long): String =
    if (epochMillis <= 0L) "" else DueFormat.format(Date(epochMillis))

/** 课程抽屉复用：与作业卡同一套倒计时 / 分数样式。 */
@Composable
fun AssignmentDueTrailing(assignment: Assignment, numberSize: TextUnit = 17.sp) {
    val remaining = remainingMillis(assignment, System.currentTimeMillis())
    AssignmentTrailing(assignment = assignment, remaining = remaining, urgent = isUrgent(assignment, remaining), numberSize = numberSize)
}

/** 课程抽屉复用：砺儒云时间统一为「MM-dd HH:mm」。 */
fun moodleTimeLabel(epochMillis: Long): String = formatTime(epochMillis)

private fun formatSize(bytes: Long): String = when {
    bytes <= 0L -> ""
    bytes < 1024 -> "$bytes B"
    bytes < 1024 * 1024 -> String.format(Locale.CHINA, "%.0f KB", bytes / 1024.0)
    else -> String.format(Locale.CHINA, "%.1f MB", bytes / (1024.0 * 1024.0))
}
