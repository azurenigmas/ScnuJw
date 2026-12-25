package com.azur.scnujw.ui.screens

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.Textbook
import com.azur.scnujw.ui.components.DeckStatus
import com.azur.scnujw.ui.components.ExpandableContent
import com.azur.scnujw.ui.components.RetryStatus
import com.azur.scnujw.ui.components.RetryStyle
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter

/**
 * 教材信息全屏页（只读）：仅展示本学期课程教材名称、版次/版本、作者、出版社、ISBN 等基础信息，
 * 不提供任何预订或退订操作。
 */
@Composable
fun TextbookImmersiveList(
    textbooks: List<Textbook>,
    term: Term,
    loading: Boolean,
    error: String?,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier
) {
    val courseCount = remember(textbooks) {
        textbooks.map { it.courseCode.ifBlank { it.courseName } }.filter { it.isNotBlank() }.distinct().size
    }
    val emptyText = when {
        error != null && error.contains("未开放") -> "教材信息暂未开放"
        else -> "${term.shortLabel} 暂无教材信息"
    }
    val failure = error?.takeUnless { it.contains("未开放") }

    LazyColumn(modifier = modifier.fillMaxSize(), contentPadding = detailListPadding()) {
        item(key = "overview") {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(20.dp))
                    .background(ColorTokens.GlassRow)
                    .padding(20.dp)
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.Bottom
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text("课程教材", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                        Row(verticalAlignment = Alignment.Bottom) {
                            Text(
                                text = if (textbooks.isEmpty()) "--" else textbooks.size.toString(),
                                style = ScnuType.numeral(
                                    fontSize = 42.sp,
                                    letterSpacing = (-1.26).sp,
                                    lineHeight = 48.sp,
                                    proportional = true,
                                    color = if (textbooks.isEmpty()) ColorTokens.TextTertiary else ColorTokens.TextPrimary
                                ),
                                modifier = Modifier.alignByBaseline()
                            )
                            if (textbooks.isNotEmpty()) {
                                Spacer(Modifier.width(4.dp))
                                Text(
                                    text = "本",
                                    fontSize = 14.sp,
                                    color = ColorTokens.TextSecondary,
                                    modifier = Modifier.alignByBaseline()
                                )
                            }
                        }
                    }
                    if (courseCount > 0) {
                        Column(horizontalAlignment = Alignment.End) {
                            Text("涉及课程", fontSize = 12.sp, color = ColorTokens.TextSecondary)
                            Text(
                                text = "$courseCount",
                                style = ScnuType.numeral(
                                    fontSize = 26.sp,
                                    letterSpacing = (-0.78).sp,
                                    lineHeight = 32.sp,
                                    proportional = true
                                )
                            )
                        }
                    }
                }
                Spacer(Modifier.height(10.dp))
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(0.5.dp)
                        .background(ColorTokens.Hairline)
                )
                Spacer(Modifier.height(10.dp))
                Text(
                    text = "仅展示课程指定教材的版本、作者与出版信息，不提供预订操作",
                    style = ScnuType.Caption.copy(color = ColorTokens.TextMeta)
                )
            }
            Spacer(Modifier.height(12.dp))
        }

        if (failure != null) {
            item(key = "failure") {
                if (textbooks.isEmpty()) {
                    Box(Modifier.fillMaxWidth().height(240.dp), contentAlignment = Alignment.Center) {
                        RetryStatus(failure, onRetry = onRetry, loading = loading, style = RetryStyle.CENTERED)
                    }
                } else {
                    RetryStatus(failure, onRetry = onRetry, loading = loading, style = RetryStyle.CARD)
                    Spacer(Modifier.height(10.dp))
                }
            }
        }

        if (textbooks.isEmpty() && failure == null) {
            item(key = "empty") {
                Box(Modifier.fillMaxWidth().height(240.dp)) {
                    DeckStatus(
                        loading = if (loading) "正在查询教材信息" else null,
                        glyph = Glyph.BOOK,
                        emptyText = emptyText
                    )
                }
            }
        } else if (textbooks.isNotEmpty()) {
            itemsIndexed(textbooks, key = { _, it -> it.id }, contentType = { _, _ -> "textbook_row" }) { index, book ->
                TextbookRow(book = book, index = index, count = textbooks.size)
            }
        }
    }
}

@Composable
private fun TextbookRow(
    book: Textbook,
    index: Int,
    count: Int
) {
    var expanded by rememberSaveable(book.id) { mutableStateOf(false) }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.985f else 1f, AppMotion.microFeedback(), label = "bookRowPress")
    val chevronRotation by animateFloatAsState(if (expanded) 180f else 0f, AppMotion.microFeedback(), label = "bookChevron")

    val cleanCourse = remember(book.courseName) { DisplayTextFormatter.cleanCourseName(book.courseName) }
    val primaryMeta = remember(book.author, book.publisher, book.edition) {
        listOf(book.author, book.publisher, book.edition)
            .filter { it.isNotBlank() }
            .joinToString(" · ")
    }
    val detailRows = remember(book) {
        buildList {
            if (book.author.isNotBlank()) add("作者 / 主编" to book.author)
            if (book.edition.isNotBlank()) add("版本 / 版次" to book.edition)
            if (book.publisher.isNotBlank()) add("出版社" to book.publisher)
            if (book.publishDate.isNotBlank()) add("出版时间" to book.publishDate)
            if (book.isbn.isNotBlank()) add("ISBN / 书号" to book.isbn)
            if (book.price.isNotBlank()) add("参考定价" to formatPrice(book.price))
            if (book.category.isNotBlank()) add("教材类别" to book.category)
            if (book.teacher.isNotBlank()) add("任课教师" to book.teacher)
            val classLabel = listOf(book.courseCode, book.className).filter { it.isNotBlank() }.joinToString(" · ")
            if (classLabel.isNotBlank()) add("课程教学班" to classLabel)
        }
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .groupedRow(index, count)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    scaleX = scale
                    scaleY = scale
                }
                .clickable(
                    interactionSource = interaction,
                    indication = null,
                    enabled = detailRows.isNotEmpty()
                ) { expanded = !expanded }
                .padding(horizontal = 18.dp, vertical = 15.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                if (cleanCourse.isNotBlank() || book.edition.isNotBlank()) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                    ) {
                        if (cleanCourse.isNotBlank()) {
                            Text(
                                text = cleanCourse,
                                style = ScnuType.Caption.copy(
                                    fontWeight = FontWeight.Medium,
                                    color = ColorTokens.TextSecondary
                                ),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f, fill = false)
                            )
                        }
                        if (book.edition.isNotBlank()) {
                            Text(
                                text = book.edition,
                                style = ScnuType.numeric(
                                    fontSize = 10.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = ColorTokens.TextTag,
                                    lineHeight = 14.sp
                                ),
                                maxLines = 1,
                                modifier = Modifier
                                    .clip(RoundedCornerShape(6.dp))
                                    .background(ColorTokens.GlassControl)
                                    .padding(horizontal = 6.dp, vertical = 2.dp)
                            )
                        }
                    }
                    Spacer(Modifier.height(5.dp))
                }
                Text(
                    text = book.bookName,
                    fontSize = 15.5.sp,
                    lineHeight = 21.sp,
                    fontWeight = FontWeight.Medium,
                    color = ColorTokens.TextPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                if (primaryMeta.isNotBlank()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = primaryMeta,
                        style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta, lineHeight = 17.sp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            if (detailRows.isNotEmpty()) {
                Spacer(Modifier.width(12.dp))
                LinearGlyph(
                    glyph = Glyph.CHEVRON_DOWN,
                    tint = ColorTokens.TextTertiary,
                    modifier = Modifier
                        .size(14.dp)
                        .graphicsLayer { rotationZ = chevronRotation },
                    strokeWidthDp = 1.5f
                )
            }
        }

        if (detailRows.isNotEmpty()) {
            ExpandableContent(expanded) {
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(start = 18.dp, end = 18.dp, bottom = 15.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(0.5.dp)
                            .background(ColorTokens.HairlineSoft)
                    )
                    Spacer(Modifier.height(10.dp))
                    detailRows.forEachIndexed { i, (label, value) ->
                        if (i > 0) Spacer(Modifier.height(6.dp))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            verticalAlignment = Alignment.Top
                        ) {
                            Text(
                                text = label,
                                style = ScnuType.Caption.copy(color = ColorTokens.TextMeta),
                                modifier = Modifier.width(76.dp)
                            )
                            Text(
                                text = value,
                                style = ScnuType.numeric(
                                    fontSize = 12.5.sp,
                                    color = ColorTokens.TextPrimary,
                                    lineHeight = 18.sp
                                ),
                                modifier = Modifier.weight(1f)
                            )
                        }
                    }
                }
            }
        }
    }
}

private fun formatPrice(raw: String): String {
    val trimmed = raw.trim()
    if (trimmed.isBlank()) return ""
    return if (trimmed.startsWith("¥") || trimmed.startsWith("￥") || trimmed.endsWith("元")) {
        trimmed
    } else {
        "¥$trimmed"
    }
}
