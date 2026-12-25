package com.azur.scnujw.ui.screens

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.FilteredCourse
import com.azur.scnujw.data.local.JwxtMessage
import com.azur.scnujw.ui.components.DeckEmptyState
import com.azur.scnujw.ui.components.ExpandableContent
import com.azur.scnujw.ui.components.MinimalSegmented
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import java.time.LocalDate

private val MessageDateRegex = Regex("""(\d{4})[-/](\d{1,2})[-/](\d{1,2})(?:[ T](\d{1,2}):(\d{2}))?""")

/** 消息时间：本学期取「MM-dd HH:mm」，往期折叠区带年份「yy-MM-dd」；解析不到时原样返回。 */
fun messageTimeLabel(raw: String, includeYear: Boolean = false): String {
    val m = MessageDateRegex.find(raw) ?: return raw
    val (year, month, day, hour, minute) = m.destructured
    val md = "%02d-%02d".format(month.toInt(), day.toInt())
    if (includeYear) return "${year.takeLast(2)}-$md"
    return if (hour.isNotEmpty()) "$md " + "%02d:%s".format(hour.toInt(), minute) else md
}

/** 从消息/选课时间字符串解析日期，用于判定是否属于当前学期。 */
internal fun parseMessageDate(raw: String): LocalDate? {
    val m = MessageDateRegex.find(raw) ?: return null
    val (year, month, day) = m.destructured
    return runCatching { LocalDate.of(year.toInt(), month.toInt(), day.toInt()) }.getOrNull()
}

/** 判定一条时间记录是否属于指定学期；无法解析时间时保留在当前列表避免误折叠。 */
internal fun isMessageInTerm(rawTime: String, term: Term): Boolean {
    val date = parseMessageDate(rawTime) ?: return true
    return SemesterMath.currentTerm(date) == term
}

/** App 内未看过的待阅消息（只看本地标记，不回写服务端）。 */
fun JwxtMessage.isUnseen(): Boolean = !read && seenAt == 0L

/** App 内未看过的筛选结果。 */
fun FilteredCourse.isUnseen(): Boolean = seenAt == 0L

/**
 * 全屏收件箱：待阅 / 已阅 / 筛选分段 → 本学期分组卡片行 + 往期手风琴折叠卡。
 * 折叠样式与课件、学业进度保持一致（18dp GlassRow + ExpandChevron 180° 弹簧旋转 + ExpandableContent）。
 */
@Composable
fun MessagesImmersiveList(
    messages: List<JwxtMessage>,
    tab: Int,
    onTabChange: (Int) -> Unit,
    onOpen: (JwxtMessage, Rect) -> Unit,
    modifier: Modifier = Modifier,
    thisTerm: Term = SemesterMath.currentTerm(),
    filtered: List<FilteredCourse> = emptyList(),
    onOpenFiltered: (FilteredCourse, Rect) -> Unit = { _, _ -> }
) {
    val topInset = LocalDetailTopInset.current
    val unread = remember(messages) { messages.filter { !it.read } }
    val read = remember(messages) { messages.filter { it.read } }
    val visible = if (tab == 0) unread else read

    val (currentMessages, pastMessages) = remember(visible, thisTerm) {
        visible.partition { isMessageInTerm(it.createdAt, thisTerm) }
    }
    val (currentFiltered, pastFiltered) = remember(filtered, thisTerm) {
        filtered.partition { isMessageInTerm(it.selectedAt, thisTerm) }
    }

    Column(modifier = modifier.fillMaxSize().padding(top = topInset)) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 20.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            contentAlignment = Alignment.CenterEnd
        ) {
            MinimalSegmented(
                labels = listOf("待阅", "已阅", "筛选"),
                selectedIndex = tab,
                onSelect = onTabChange
            )
        }

        if (tab == 2) {
            if (filtered.isEmpty()) {
                DeckEmptyState(glyph = Glyph.FILTER, text = "暂无筛选结果")
            } else CompositionLocalProvider(LocalDetailTopInset provides 0.dp) {
                LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = detailListPadding()) {
                    itemsIndexed(
                        currentFiltered,
                        key = { _, it -> "f-${it.id}" },
                        contentType = { _, _ -> "filtered_row" }
                    ) { index, course ->
                        InboxRow(
                            title = course.name,
                            time = messageTimeLabel(course.selectedAt),
                            lines = filteredCourseLines(course),
                            unseen = course.isUnseen(),
                            index = index,
                            count = currentFiltered.size,
                            onOpen = { rect -> onOpenFiltered(course, rect) }
                        )
                    }
                    if (pastFiltered.isNotEmpty()) {
                        item(key = "past-filtered", contentType = "archive_fold") {
                            if (currentFiltered.isNotEmpty()) Spacer(Modifier.height(12.dp))
                            PastInboxFoldCard(
                                saveKey = "past-filtered",
                                title = "往期筛选",
                                count = pastFiltered.size
                            ) {
                                pastFiltered.forEach { course ->
                                    FoldDivider()
                                    InboxRowInner(
                                        title = course.name,
                                        time = messageTimeLabel(course.selectedAt, includeYear = true),
                                        lines = filteredCourseLines(course),
                                        unseen = course.isUnseen(),
                                        onOpen = { rect -> onOpenFiltered(course, rect) }
                                    )
                                }
                            }
                        }
                    }
                }
            }
        } else if (visible.isEmpty()) {
            DeckEmptyState(
                glyph = Glyph.BELL,
                text = if (tab == 0) "暂无待阅消息" else "暂无已阅消息"
            )
        } else CompositionLocalProvider(LocalDetailTopInset provides 0.dp) {
            LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = detailListPadding()) {
                itemsIndexed(
                    currentMessages,
                    key = { _, it -> it.id },
                    contentType = { _, _ -> "message_row" }
                ) { index, message ->
                    InboxRow(
                        title = message.title,
                        time = messageTimeLabel(message.createdAt),
                        lines = message.content,
                        unseen = message.isUnseen(),
                        index = index,
                        count = currentMessages.size,
                        onOpen = { rect -> onOpen(message, rect) }
                    )
                }
                if (pastMessages.isNotEmpty()) {
                    item(key = "past-messages-$tab", contentType = "archive_fold") {
                        if (currentMessages.isNotEmpty()) Spacer(Modifier.height(12.dp))
                        PastInboxFoldCard(
                            saveKey = "past-messages-$tab",
                            title = "往期消息",
                            count = pastMessages.size
                        ) {
                            pastMessages.forEach { message ->
                                FoldDivider()
                                InboxRowInner(
                                    title = message.title,
                                    time = messageTimeLabel(message.createdAt, includeYear = true),
                                    lines = message.content,
                                    unseen = message.isUnseen(),
                                    onOpen = { rect -> onOpen(message, rect) }
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

private fun filteredCourseLines(course: FilteredCourse): String = listOf(
    listOf(course.teacher, course.className).filter { it.isNotBlank() }.joinToString(" · "),
    listOf(course.time, course.place).filter { it.isNotBlank() }.joinToString(" · ")
).filter { it.isNotBlank() }.joinToString("\n")

/**
 * 往期折叠卡：与课件（CourseFilesCard）、学业进度（ModuleCard）保持完全一致的手风琴材质与展开弹簧。
 */
@Composable
private fun PastInboxFoldCard(
    saveKey: String,
    title: String,
    count: Int,
    content: @Composable () -> Unit
) {
    var expanded by rememberSaveable(saveKey) { mutableStateOf(false) }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.985f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "pastFoldPress"
    )
    val viewportHeight = with(LocalDensity.current) {
        LocalWindowInfo.current.containerSize.height.toDp()
    }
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
                    onClickLabel = if (expanded) "收起$title" else "展开$title"
                ) { expanded = !expanded }
                .heightIn(min = 62.dp)
                .padding(start = 18.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = title,
                    fontSize = 15.sp,
                    lineHeight = 20.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = ColorTokens.TextPrimary,
                    maxLines = 1
                )
                Spacer(Modifier.height(2.dp))
                Text(
                    text = "$count 条 · 非本学期",
                    style = ScnuType.numeric(
                        fontSize = 12.sp,
                        color = ColorTokens.TextMeta,
                        lineHeight = 16.sp
                    ),
                    maxLines = 1
                )
            }
            Spacer(Modifier.width(12.dp))
            ExpandChevron(expanded)
        }

        ExpandableContent(expanded, animatedHeightLimit = viewportHeight) {
            content()
        }
    }
}

@Composable
private fun FoldDivider() {
    Box(
        modifier = Modifier
            .padding(horizontal = 18.dp)
            .fillMaxWidth()
            .height(0.5.dp)
            .background(ColorTokens.Hairline)
    )
}

/** 收件箱独立分组行：消息与筛选结果共用。 */
@Composable
private fun InboxRow(
    title: String,
    time: String,
    lines: String,
    unseen: Boolean,
    index: Int,
    count: Int,
    onOpen: (Rect) -> Unit
) {
    InboxRowInner(
        title = title,
        time = time,
        lines = lines,
        unseen = unseen,
        onOpen = onOpen,
        rowModifier = Modifier.groupedRow(index, count)
    )
}

/** 收件箱行内容：支持独立分组行与折叠卡内嵌行共用。 */
@Composable
private fun InboxRowInner(
    title: String,
    time: String,
    lines: String,
    unseen: Boolean,
    onOpen: (Rect) -> Unit,
    rowModifier: Modifier = Modifier
) {
    val ref = remember { BoundsRef() }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.985f else 1f, AppMotion.microFeedback(), label = "messageRowPress")
    val dot by animateFloatAsState(if (unseen) 1f else 0f, AppMotion.microFeedback(), label = "messageDot")

    Row(
        modifier = Modifier
            .fillMaxWidth()
            // 静止位姿取矩形（在按压缩放之前），详情收回落点与行一致
            .onGloballyPositioned { ref.rect = it.boundsInRoot() }
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .then(rowModifier)
            .semantics { stateDescription = if (unseen) "本机未查看" else "本机已查看" }
            .clickable(
                interactionSource = interaction, indication = null, role = Role.Button,
                onClickLabel = "打开详情"
            ) { onOpen(ref.rect) }
            .heightIn(min = 72.dp)
            .padding(start = 14.dp, end = 18.dp, top = 12.dp, bottom = 12.dp),
        verticalAlignment = Alignment.Top
    ) {
        Box(
            modifier = Modifier
                .padding(top = 7.dp)
                .size(6.dp)
                .graphicsLayer {
                    scaleX = dot
                    scaleY = dot
                }
                .clip(CircleShape)
                .background(ColorTokens.UrgentAccent)
        )
        Spacer(Modifier.width(10.dp))
        Column(modifier = Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = title,
                    fontSize = 15.5.sp,
                    fontWeight = FontWeight.Medium,
                    color = ColorTokens.TextPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                if (time.isNotBlank()) {
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = time,
                        style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary),
                        maxLines = 1
                    )
                }
            }
            if (lines.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(
                    text = lines,
                    fontSize = 13.sp,
                    lineHeight = 18.sp,
                    color = ColorTokens.TextSecondary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
    }
}
