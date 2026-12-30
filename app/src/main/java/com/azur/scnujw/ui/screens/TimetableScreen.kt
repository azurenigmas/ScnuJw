package com.azur.scnujw.ui.screens

import android.icu.text.BreakIterator
import android.icu.util.ULocale
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.LineBreak
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.ambientFill
import com.azur.scnujw.ui.components.frostedGlass
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.CoursePalette
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.LocalTime
import kotlin.math.floor
import kotlin.math.roundToInt

private val SectionHeight = 58.dp
private const val SectionCount = 11
private val DayHeaderHeight = 50.dp
private val RailCollapsed = 26.dp
private val RailExpanded = 66.dp
private val GridGap = 4.dp
private val TileCorner = 12.dp
private val TilePadH = 3.dp
private val TilePadV = 6.dp


/** 布局回调里记录的元素边界；不进入组合，避免每次布局都触发重组。 */
class BoundsRef {
    var rect: Rect = Rect.Zero
}

/** 课程配色键：同一门课全学期同色。 */
fun courseToneKey(course: Course): String = course.code.ifBlank { course.name }

private enum class WeekStatus { PAST, FUTURE }

/**
 * 课表页。
 *
 * - 周次切换：HorizontalPager 跟手平移，箭头 / 回本周走弹簧滚动；周数字滚轮联动（纯位移，无淡入淡出）。
 * - 节次栏：轻点展开为时间表，课程网格同步让位。宽度动画只在布局阶段读取，
 *   栏内内容固定按展开宽度排版（不随宽度逐帧重排文字），网格内课程文字按宽度分桶缓存，展开 / 收起满帧。
 * - 当前节次在节次栏中以墨黑胶囊标出（替代旧的「黑色横点线」）。
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TimetableScreen(
    pagerState: PagerState,
    thisWeek: Int,
    semesterStart: LocalDate,
    today: LocalDate = LocalDate.now(),
    termLabel: String,
    isCurrentTerm: Boolean = true,
    daysUntilStart: Long,
    courses: List<Course>,
    toneIndex: Map<String, Int>,
    hideFreeDays: Boolean,
    hiddenCourseId: String?,
    showRailHint: Boolean,
    onRailHintConsumed: () -> Unit,
    onOpenCourseDetail: (Course, Rect) -> Unit,
    onOpenWeekPicker: (Rect) -> Unit,
    onOpenTermPicker: ((Rect) -> Unit)? = null,
    hasUnseenMessages: Boolean = false,
    onOpenMessages: (Rect) -> Unit = {},
    isRefreshing: Boolean = false,
    isTermLoading: Boolean = false,
    onRefresh: (() -> Unit)? = null,
    entranceOffset: (index: Int) -> Float = { 0f },
    modifier: Modifier = Modifier
) {
    val scope = rememberCoroutineScope()
    val haptic = LocalHapticFeedback.current
    val scrollState = rememberScrollState()
    val measurer = rememberTextMeasurer(cacheSize = 48)
    var railExpanded by remember { mutableStateOf(false) }
    var hintVisible by remember { mutableStateOf(false) }
    val rail = remember { Animatable(0f) }
    val railNudge = remember { Animatable(0f) }

    LaunchedEffect(railExpanded) {
        rail.animateTo(if (railExpanded) 1f else 0f, AppMotion.rail())
    }

    LaunchedEffect(showRailHint) {
        if (showRailHint) {
            delay(900)
            hintVisible = true
            repeat(2) {
                railNudge.animateTo(8f, AppMotion.nudgeOut())
                railNudge.animateTo(0f, AppMotion.nudgeIn())
            }
            delay(4200)
            hintVisible = false
            onRailHintConsumed()
        }
    }

    val toggleRail: () -> Unit = {
        railExpanded = !railExpanded
        if (hintVisible || showRailHint) {
            hintVisible = false
            onRailHintConsumed()
        }
    }

    val hasWeekend = remember(courses) { courses.any { it.dayOfWeek >= 6 } }
    val visibleDays = remember(hideFreeDays, hasWeekend) {
        if (hideFreeDays && !hasWeekend) (1..5).toList() else (1..7).toList()
    }
    val nowMinutes by produceState(initialValue = minutesOfDay()) {
        while (true) {
            delay(30_000)
            value = minutesOfDay()
        }
    }

    val shownWeek = pagerState.currentPage + 1
    val monday = semesterStart.plusWeeks((shownWeek - 1).toLong())
    val subtitle = if (daysUntilStart > 0) "$termLabel · 距开学 $daysUntilStart 天" else termLabel
    // 作息按学生所在校区（课表里出现最多的校区）：石牌/汕尾与大学城/南海下午时间不同
    val sectionTable = remember(courses) { com.azur.scnujw.data.SectionTimes.forCourses(courses) }
    val currentSection = if (isCurrentTerm && shownWeek == thisWeek && daysUntilStart <= 0) sectionAt(sectionTable, nowMinutes) else null

    // 页面背景（环境光）由 RootTabHost 铺满整页，这里不再画底色
    Column(modifier = modifier.fillMaxSize()) {
        Box(Modifier.graphicsLayer { translationY = entranceOffset(0) * 16.dp.toPx() }) {
        TimetableTopBar(
            week = shownWeek,
            onWeekClick = onOpenWeekPicker,
            onTermClick = onOpenTermPicker,
            hasUnseenMessages = hasUnseenMessages,
            onMessagesClick = onOpenMessages,
            thisWeek = thisWeek,
            isCurrentTerm = isCurrentTerm,
            subtitle = subtitle,
            canPrev = pagerState.currentPage > 0,
            canNext = pagerState.currentPage < pagerState.pageCount - 1,
            onPrev = {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                scope.launch {
                    pagerState.animateScrollToPage(
                        (pagerState.currentPage - 1).coerceAtLeast(0),
                        animationSpec = AppMotion.spatialTransition()
                    )
                }
            },
            onNext = {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                scope.launch {
                    pagerState.animateScrollToPage(
                        (pagerState.currentPage + 1).coerceAtMost(pagerState.pageCount - 1),
                        animationSpec = AppMotion.spatialTransition()
                    )
                }
            },
            onToday = {
                haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                scope.launch {
                    pagerState.animateScrollToPage(
                        (thisWeek - 1).coerceIn(0, pagerState.pageCount - 1),
                        animationSpec = AppMotion.spatialTransition()
                    )
                }
            }
        )
        }

        val timetableBody: @Composable () -> Unit = {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(scrollState)
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(DayHeaderHeight + SectionHeight * SectionCount)
                        .padding(start = 6.dp, end = 8.dp)
                ) {
                    TimeRail(
                        fraction = { rail.value },
                        month = monday.monthValue,
                        currentSection = currentSection,
                        sectionTable = sectionTable,
                        scrollState = scrollState,
                        onTap = toggleRail,
                        modifier = Modifier
                            .layout { measurable, constraints ->
                                val widthDp = RailCollapsed + (RailExpanded - RailCollapsed) * rail.value +
                                    railNudge.value.dp
                                val w = widthDp.roundToPx().coerceAtLeast(0)
                                val placeable = measurable.measure(
                                    constraints.copy(minWidth = w, maxWidth = w)
                                )
                                layout(w, placeable.height) { placeable.place(0, 0) }
                            }
                            .fillMaxHeight()
                    )
                    Spacer(Modifier.width(GridGap))
                    HorizontalPager(
                        state = pagerState,
                        pageSpacing = 14.dp,
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxHeight()
                    ) { page ->
                        WeekPage(
                            week = page + 1,
                            days = visibleDays,
                            semesterStart = semesterStart,
                            today = today,
                            courses = courses,
                            toneIndex = toneIndex,
                            hiddenCourseId = hiddenCourseId,
                            scrollState = scrollState,
                            measurer = measurer,
                            onOpen = onOpenCourseDetail
                        )
                    }
                }
                Spacer(Modifier.height(120.dp))
            }
        }

        Box(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .graphicsLayer { translationY = entranceOffset(1) * 16.dp.toPx() }
        ) {
            if (onRefresh != null) {
                PullToRefreshBox(
                    isRefreshing = isRefreshing,
                    onRefresh = onRefresh,
                    modifier = Modifier.fillMaxSize()
                ) {
                    timetableBody()
                }
            } else {
                timetableBody()
            }

            if (courses.isEmpty() && (isTermLoading || !isCurrentTerm)) {
                Text(
                    text = if (isTermLoading) "正在查询 $termLabel 课表…" else "$termLabel 暂无课表数据，下拉刷新或稍后再查",
                    style = ScnuType.numeric(fontSize = 13.sp, color = ColorTokens.TextTertiary),
                    modifier = Modifier
                        .align(Alignment.Center)
                        .padding(horizontal = 24.dp)
                )
            }

            RailHintBubble(
                visible = hintVisible,
                modifier = Modifier
                    .align(Alignment.TopStart)
                    .padding(start = 40.dp, top = DayHeaderHeight + 22.dp)
            )
        }
    }
}

@Composable
private fun TimetableTopBar(
    week: Int,
    thisWeek: Int,
    isCurrentTerm: Boolean,
    subtitle: String,
    canPrev: Boolean,
    canNext: Boolean,
    onPrev: () -> Unit,
    onNext: () -> Unit,
    onToday: () -> Unit,
    onWeekClick: (Rect) -> Unit,
    onTermClick: ((Rect) -> Unit)?,
    hasUnseenMessages: Boolean,
    onMessagesClick: (Rect) -> Unit
) {
    // 记住最近一次「非本周」的状态：回到本周时标签按原文字收起，不会瞬间跳成「未来」
    val status = if (!isCurrentTerm) null else when {
        week < thisWeek -> WeekStatus.PAST
        week > thisWeek -> WeekStatus.FUTURE
        else -> null
    }
    var lastStatus by remember { mutableStateOf(status ?: WeekStatus.PAST) }
    LaunchedEffect(status) {
        if (status != null && status != lastStatus) lastStatus = status
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 20.dp, end = 12.dp, top = 20.dp, bottom = 8.dp),
        verticalAlignment = Alignment.Top
    ) {
        Column(modifier = Modifier.weight(1f)) {
            // 标题行固定为 Title 行高：角标出现 / 消失不改变行高，下方课表不跟着上下跳
            val titleRowHeight = with(LocalDensity.current) { ScnuType.Title.lineHeight.toDp() }
            // 标题可点：按压缩放与胶囊箭头同一弹簧，点开周次选择
            val titleRef = remember { BoundsRef() }
            val titleInteraction = remember { MutableInteractionSource() }
            val titlePressed by titleInteraction.collectIsPressedAsState()
            val titleScale by animateFloatAsState(
                targetValue = if (titlePressed) 0.96f else 1f,
                animationSpec = AppMotion.microFeedback(),
                label = "weekTitlePress"
            )
            Row(
                modifier = Modifier
                    .height(titleRowHeight)
                    .onGloballyPositioned { titleRef.rect = it.boundsInRoot() }
                    .graphicsLayer {
                        scaleX = titleScale
                        scaleY = titleScale
                        transformOrigin = TransformOrigin(0f, 0.5f)
                    }
                    .clickable(interactionSource = titleInteraction, indication = null) {
                        onWeekClick(titleRef.rect)
                    },
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text("第", style = ScnuType.Title)
                Spacer(Modifier.width(5.dp))
                AnimatedContent(
                    targetState = week,
                    transitionSpec = {
                        val up = targetState > initialState
                        slideInVertically(AppMotion.segment()) { if (up) it else -it } togetherWith
                            slideOutVertically(AppMotion.segment()) { if (up) -it else it }
                    },
                    modifier = Modifier.clipToBounds(),
                    label = "weekOdometer"
                ) { value ->
                    Text(text = "$value", style = ScnuType.Title)
                }
                Spacer(Modifier.width(5.dp))
                Text("周", style = ScnuType.Title)
                Spacer(Modifier.width(4.dp))
                LinearGlyph(
                    glyph = Glyph.CHEVRON_DOWN,
                    tint = ColorTokens.TextSecondary,
                    modifier = Modifier.size(12.dp),
                    strokeWidthDp = 1.5f
                )
                AnimatedVisibility(
                    visible = status != null,
                    enter = scaleIn(AppMotion.segment(), initialScale = 0f, transformOrigin = TransformOrigin(0f, 0.5f)),
                    exit = scaleOut(AppMotion.chipExit(), targetScale = 0f, transformOrigin = TransformOrigin(0f, 0.5f)),
                    modifier = Modifier.padding(start = 10.dp)
                ) {
                    Text(
                        text = if (lastStatus == WeekStatus.PAST) "已过" else "未来",
                        style = ScnuType.numeric(
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            color = ColorTokens.TextSecondary,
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
            if (onTermClick != null) {
                val termRef = remember { BoundsRef() }
                val termInteraction = remember { MutableInteractionSource() }
                val termPressed by termInteraction.collectIsPressedAsState()
                val termScale by animateFloatAsState(
                    targetValue = if (termPressed) 0.95f else 1f,
                    animationSpec = AppMotion.microFeedback(),
                    label = "termSubtitlePress"
                )
                Row(
                    modifier = Modifier
                        .onGloballyPositioned { termRef.rect = it.boundsInRoot() }
                        .graphicsLayer {
                            scaleX = termScale
                            scaleY = termScale
                            transformOrigin = TransformOrigin(0f, 0.5f)
                        }
                        .clip(RoundedCornerShape(6.dp))
                        .clickable(
                            interactionSource = termInteraction,
                            indication = null,
                            role = Role.Button,
                            onClickLabel = "切换课表学期"
                        ) { onTermClick(termRef.rect) }
                        .padding(vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Text(
                        text = subtitle,
                        style = ScnuType.numeric(
                            fontSize = 12.sp,
                            color = if (isCurrentTerm) ColorTokens.TextTertiary else ColorTokens.TextPrimary,
                            fontWeight = if (isCurrentTerm) FontWeight.Normal else FontWeight.Medium
                        ),
                        maxLines = 1
                    )
                    Spacer(Modifier.width(3.dp))
                    LinearGlyph(
                        glyph = Glyph.CHEVRON_DOWN,
                        tint = if (isCurrentTerm) ColorTokens.TextTertiary else ColorTokens.TextSecondary,
                        modifier = Modifier.size(10.dp),
                        strokeWidthDp = 1.5f
                    )
                }
            } else {
                Text(
                    text = subtitle,
                    style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextTertiary),
                    maxLines = 1
                )
            }
        }

        Row(
            modifier = Modifier.offset(y = (-10).dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            MessageBell(hasUnseen = hasUnseenMessages, onClick = onMessagesClick)

            // 胶囊：上一周 / 回本周 / 下一周
            Row(
                modifier = Modifier
                    .height(40.dp)
                    .clip(CircleShape)
                    .background(ColorTokens.GlassRow)
                    .border(0.5.dp, ColorTokens.Hairline, CircleShape)
                    .padding(horizontal = 2.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                ChevronButton(isLeft = true, enabled = canPrev, onClick = onPrev)
                AnimatedVisibility(
                    visible = week != thisWeek,
                    enter = expandHorizontally(AppMotion.segment()),
                    exit = shrinkHorizontally(AppMotion.chipExit())
                ) {
                    Text(
                        text = "本周",
                        style = ScnuType.numeric(
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            color = ColorTokens.TextPrimary,
                            lineHeight = 18.sp
                        ),
                        maxLines = 1,
                        softWrap = false,
                        modifier = Modifier
                            .clip(CircleShape)
                            .clickable(
                                interactionSource = remember { MutableInteractionSource() },
                                indication = null,
                                onClick = onToday
                            )
                            .padding(horizontal = 8.dp, vertical = 8.dp)
                    )
                }
                ChevronButton(isLeft = false, enabled = canNext, onClick = onNext)
            }
        }
    }
}

/**
 * 课表顶栏铃铛：40dp 圆形，GlassRow + 0.5dp 发丝线描边（与周次胶囊一致），按压回弹。
 * 未读圆点出现 / 消失只做缩放（microFeedback），不淡入淡出。矩形在按压缩放之前取值，消息页收回落点与静止态一致。
 */
@Composable
private fun MessageBell(hasUnseen: Boolean, onClick: (Rect) -> Unit) {
    val ref = remember { BoundsRef() }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.88f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "bellPress"
    )
    val dot by animateFloatAsState(
        targetValue = if (hasUnseen) 1f else 0f,
        animationSpec = AppMotion.microFeedback(),
        label = "bellDot"
    )
    Box(
        modifier = Modifier
            .size(48.dp)
            .semantics {
                contentDescription = "收件箱"
                stateDescription = if (hasUnseen) "有本机未查看项目" else "无本机未查看项目"
            }
            .clickable(interactionSource = interaction, indication = null, role = Role.Button) { onClick(ref.rect) },
        contentAlignment = Alignment.Center
    ) {
        Box(
            modifier = Modifier
                .size(40.dp)
                .onGloballyPositioned { ref.rect = it.boundsInRoot() }
                .graphicsLayer {
                    scaleX = scale
                    scaleY = scale
                }
                .clip(CircleShape)
                .background(ColorTokens.GlassRow)
                .border(0.5.dp, ColorTokens.Hairline, CircleShape),
            contentAlignment = Alignment.Center
        ) {
            LinearGlyph(
                glyph = Glyph.BELL,
                tint = ColorTokens.TextPrimary,
                modifier = Modifier.size(18.dp),
                strokeWidthDp = 1.6f
            )
        }
        Box(
            modifier = Modifier
                .align(Alignment.TopEnd)
                .offset(x = (-7).dp, y = 7.dp)
                .size(6.dp)
                .graphicsLayer {
                    scaleX = dot
                    scaleY = dot
                }
                .clip(CircleShape)
                .background(ColorTokens.UrgentAccent)
        )
    }
}

@Composable
private fun ChevronButton(isLeft: Boolean, enabled: Boolean, onClick: () -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.84f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "chevronPress"
    )
    val tint = if (enabled) ColorTokens.TextPrimary else ColorTokens.TextPrimary.copy(alpha = 0.2f)

    Box(
        modifier = Modifier
            .size(36.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(CircleShape)
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = enabled,
                onClick = onClick
            ),
        contentAlignment = Alignment.Center
    ) {
        Canvas(modifier = Modifier.size(14.dp)) {
            val stroke = Stroke(1.8.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)
            val path = Path().apply {
                if (isLeft) {
                    moveTo(size.width * 0.64f, size.height * 0.14f)
                    lineTo(size.width * 0.30f, size.height * 0.50f)
                    lineTo(size.width * 0.64f, size.height * 0.86f)
                } else {
                    moveTo(size.width * 0.36f, size.height * 0.14f)
                    lineTo(size.width * 0.70f, size.height * 0.50f)
                    lineTo(size.width * 0.36f, size.height * 0.86f)
                }
            }
            drawPath(path, tint, style = stroke)
        }
    }
}

/**
 * 节次栏。宽度由外部 layout 修饰符驱动；栏内内容始终按展开宽度排版并居中（窄时被裁切），
 * 所以展开 / 收起过程中文字不会逐帧重新测量；时间文字的显隐、节次号的放大都只在绘制层完成。
 */
@Composable
private fun TimeRail(
    fraction: () -> Float,
    month: Int,
    currentSection: Int?,
    sectionTable: com.azur.scnujw.data.SectionTable,
    scrollState: ScrollState,
    onTap: () -> Unit,
    modifier: Modifier = Modifier
) {
    Column(modifier = modifier) {
        // 吸顶角标：月份
        Box(
            modifier = Modifier
                .zIndex(1f)
                .graphicsLayer { translationY = scrollState.value.toFloat() }
                // 吸顶：原样铺出该位置的环境光，盖住滚过的课程块，与页面背景无接缝
                .ambientFill(LocalAmbientBackdrop.current)
                .fillMaxWidth()
                .height(DayHeaderHeight)
                .clipToBounds(),
            contentAlignment = Alignment.Center
        ) {
            Column(
                modifier = Modifier.requiredWidth(RailExpanded),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                Text(
                    text = "$month",
                    style = ScnuType.numeric(fontSize = 13.sp, fontWeight = FontWeight.Medium),
                    maxLines = 1
                )
                Text("月", fontSize = 10.sp, color = ColorTokens.TextTertiary, maxLines = 1)
            }
        }

        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(SectionHeight * SectionCount)
                .clip(RoundedCornerShape(13.dp))
                .drawBehind {
                    drawRect(lerp(ColorTokens.GlassControl, ColorTokens.GlassControl.copy(alpha = 0.09f), fraction()))
                }
                .pointerInput(Unit) {
                    detectTapGestures(onTap = { onTap() })
                },
            contentAlignment = Alignment.TopCenter
        ) {
            Column(modifier = Modifier.requiredWidth(RailExpanded)) {
                sectionTable.forEach { (section, times) ->
                    val active = section == currentSection
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(SectionHeight),
                        verticalArrangement = Arrangement.Center,
                        horizontalAlignment = Alignment.CenterHorizontally
                    ) {
                        Box(
                            modifier = Modifier
                                .graphicsLayer {
                                    val s = 1f + 0.16f * fraction()
                                    scaleX = s
                                    scaleY = s
                                }
                                .size(width = 20.dp, height = 18.dp)
                                .clip(RoundedCornerShape(9.dp))
                                .background(if (active) ColorTokens.TextPrimary else Color.Transparent),
                            contentAlignment = Alignment.Center
                        ) {
                            Text(
                                text = "$section",
                                style = ScnuType.numeric(
                                    fontSize = 11.sp,
                                    fontWeight = FontWeight.Medium,
                                    color = if (active) ColorTokens.OnInk else ColorTokens.TextSecondary
                                ),
                                maxLines = 1,
                                softWrap = false
                            )
                        }
                        Box(
                            modifier = Modifier.graphicsLayer {
                                alpha = ((fraction() - 0.35f) / 0.65f).coerceIn(0f, 1f)
                                translationY = (1f - fraction()) * -4.dp.toPx()
                            }
                        ) {
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Spacer(Modifier.height(3.dp))
                                Text(
                                    text = times.first,
                                    style = ScnuType.numeric(fontSize = 10.sp, color = ColorTokens.TextSecondary),
                                    maxLines = 1,
                                    softWrap = false
                                )
                                Text(
                                    text = times.second,
                                    style = ScnuType.numeric(fontSize = 10.sp, color = ColorTokens.TextTertiary),
                                    maxLines = 1,
                                    softWrap = false
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RailHintBubble(visible: Boolean, modifier: Modifier = Modifier) {
    val appear by animateFloatAsState(
        targetValue = if (visible) 1f else 0f,
        animationSpec = AppMotion.pickerHighlight(),
        label = "railHint"
    )
    if (appear <= 0.01f && !visible) return
    Box(
        modifier = modifier
            .graphicsLayer {
                val s = appear.coerceIn(0f, 1.2f)
                scaleX = s
                scaleY = s
                transformOrigin = TransformOrigin(0f, 0.5f)
            }
            .shadow(14.dp, RoundedCornerShape(14.dp), ambientColor = Color.Black.copy(alpha = 0.2f))
            .clip(RoundedCornerShape(14.dp))
            .background(ColorTokens.TextPrimary)
            .padding(horizontal = 14.dp, vertical = 10.dp)
    ) {
        Text(
            text = "轻点左侧节次栏，展开时间表",
            fontSize = 12.sp,
            lineHeight = 16.sp,
            color = ColorTokens.OnInk
        )
    }
}

@Composable
private fun WeekPage(
    week: Int,
    days: List<Int>,
    semesterStart: LocalDate,
    today: LocalDate,
    courses: List<Course>,
    toneIndex: Map<String, Int>,
    hiddenCourseId: String?,
    scrollState: ScrollState,
    measurer: TextMeasurer,
    onOpen: (Course, Rect) -> Unit
) {
    val weekCourses = remember(courses, week) {
        courses.filter { WeekParser.includes(it.weekMask, week) }
    }
    val monday = remember(semesterStart, week) { semesterStart.plusWeeks((week - 1).toLong()) }

    Column(modifier = Modifier.fillMaxSize()) {
        // 吸顶日期头
        Row(
            modifier = Modifier
                .zIndex(1f)
                .graphicsLayer { translationY = scrollState.value.toFloat() }
                .ambientFill(LocalAmbientBackdrop.current)
                .fillMaxWidth()
                .height(DayHeaderHeight),
            horizontalArrangement = Arrangement.spacedBy(GridGap),
            verticalAlignment = Alignment.CenterVertically
        ) {
            days.forEach { day ->
                val date = monday.plusDays((day - 1).toLong())
                DayHeaderCell(
                    day = day,
                    date = date,
                    isToday = date == today,
                    modifier = Modifier.weight(1f)
                )
            }
        }

        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(SectionHeight * SectionCount)
        ) {
            GridBackdrop(modifier = Modifier.fillMaxSize())

            Row(
                modifier = Modifier.fillMaxSize(),
                horizontalArrangement = Arrangement.spacedBy(GridGap)
            ) {
                days.forEach { day ->
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxHeight()
                    ) {
                        weekCourses
                            .filter { it.dayOfWeek == day }
                            .forEach { course ->
                                key(course.id) {
                                    val start = course.startSection.coerceIn(1, SectionCount)
                                    val end = course.endSection.coerceIn(start, SectionCount)
                                    val span = end - start + 1
                                    LiquidGlassCourseTile(
                                        course = course,
                                        tone = CoursePalette.tone(toneIndex[courseToneKey(course)] ?: 0),
                                        hidden = course.id == hiddenCourseId,
                                        measurer = measurer,
                                        onTap = { rect -> onOpen(course, rect) },
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .offset(y = SectionHeight * (start - 1) + 2.dp)
                                            .height(SectionHeight * span - 4.dp)
                                    )
                                }
                            }
                    }
                }
            }

            if (weekCourses.isEmpty()) {
                Column(
                    modifier = Modifier
                        .align(Alignment.TopCenter)
                        .padding(top = 150.dp),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Text("本周没有课程", style = ScnuType.Body.copy(color = ColorTokens.TextSecondary))
                    Spacer(Modifier.height(4.dp))
                    Text("左右滑动切换周次", style = ScnuType.Caption)
                }
            }
        }
    }
}

@Composable
private fun DayHeaderCell(day: Int, date: LocalDate, isToday: Boolean, modifier: Modifier = Modifier) {
    Column(
        modifier = modifier,
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        Text(
            text = weekdayChar(day),
            fontSize = 11.sp,
            lineHeight = 14.sp,
            color = if (isToday) ColorTokens.TextPrimary else ColorTokens.TextTertiary
        )
        Spacer(Modifier.height(4.dp))
        Box(
            modifier = Modifier
                .size(26.dp)
                .clip(CircleShape)
                .background(if (isToday) ColorTokens.TextPrimary else Color.Transparent),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = if (date.dayOfMonth == 1) "${date.monthValue}月" else "${date.dayOfMonth}",
                style = ScnuType.numeric(
                    fontSize = if (date.dayOfMonth == 1) 10.sp else 13.sp,
                    fontWeight = FontWeight.Medium,
                    color = if (isToday) ColorTokens.OnInk else ColorTokens.TextPrimary
                ),
                maxLines = 1
            )
        }
    }
}

/** 网格背景：节次发丝线；午间 / 晚间分界为虚线。课程块为不透明玻璃基底，线条不会透进课程块。 */
@Composable
private fun GridBackdrop(modifier: Modifier = Modifier) {
    Canvas(modifier = modifier) {
        val step = SectionHeight.toPx()
        val dash = PathEffect.dashPathEffect(floatArrayOf(5.dp.toPx(), 4.dp.toPx()))
        for (i in 1 until SectionCount) {
            val y = step * i
            val major = i == 4 || i == 8
            drawLine(
                color = if (major) ColorTokens.Hairline else ColorTokens.HairlineSoft,
                start = Offset(0f, y),
                end = Offset(size.width, y),
                strokeWidth = if (major) 1.dp.toPx() else 0.5.dp.toPx(),
                pathEffect = if (major) dash else null
            )
        }
    }
}

/**
 * 液态玻璃课程块。
 *
 * - 不透明玻璃基底 + 纵向染色 + 仅顶部 26dp 的镜面高光 + 渐变描边：去掉旧版右下径向辉光（「白条沉底」的来源），
 *   网格虚线也不再透进玻璃中段。
 * - 文字由 [TileTextFitter] 自适应：在可用宽高内从 11.5sp 逐级缩小，优先完整显示课程名与课室，
 *   放不下时才在最小字号下省略，适用于任意长度的课程名，而不是针对某学期的特例。
 */
@Composable
private fun LiquidGlassCourseTile(
    course: Course,
    tone: CoursePalette.CourseTone,
    hidden: Boolean,
    measurer: TextMeasurer,
    onTap: (Rect) -> Unit,
    modifier: Modifier = Modifier
) {
    val ref = remember { BoundsRef() }
    val scope = rememberCoroutineScope()
    val press = remember { Animatable(1f) }
    val name = remember(course.name) { DisplayTextFormatter.cleanCourseName(course.name) }
    val room = remember(course.room) { course.room.trim() }
    val contentColor = tone.content
    val isDark = ColorTokens.isDark
    val fitter = remember(name, room, contentColor, isDark) {
        TileTextFitter(keepWordsTogether(name), room, contentColor, roomAlpha = if (isDark) 0.86f else 0.76f)
    }
    val shape = RoundedCornerShape(TileCorner)
    val ambient = LocalAmbientBackdrop.current

    Box(
        modifier = modifier
            .onGloballyPositioned { ref.rect = it.boundsInRoot() }
            .graphicsLayer {
                scaleX = press.value
                scaleY = press.value
                // 详情浮层盖住课程块后才隐藏，收回进入交接区前即恢复（瞬时，不做淡入）
                alpha = if (hidden) 0f else 1f
            }
            // 真玻璃基底：取环境光背景源，课程色半透明表面透出光斑。
            // 深色模式去掉外侧黑投影（纯靠玻璃表面层级与亮边区分），浅色模式保持轻投影
            .frostedGlass(
                backdrop = ambient,
                shape = { shape },
                surface = { tone.base.copy(alpha = TileGlassAlpha) },
                highlightAlpha = { 0f },
                shadowAlpha = { if (ColorTokens.isDark) 0f else 0.28f }
            )
            .clip(shape)
            .courseTileGlass(tone)
            .drawWithCache {
                val padH = TilePadH.toPx()
                val padV = TilePadV.toPx()
                val text = fitter.resolve(
                    measurer = measurer,
                    density = this,
                    widthPx = (size.width - padH * 2f).coerceAtLeast(1f),
                    heightPx = (size.height - padV * 2f).coerceAtLeast(1f)
                )
                onDrawWithContent {
                    drawContent()
                    drawText(text.name, topLeft = Offset(padH, padV))
                    text.room?.let { roomLayout ->
                        drawText(roomLayout, topLeft = Offset(padH, size.height - padV - roomLayout.size.height))
                    }
                }
            }
            .semantics(mergeDescendants = true) {
                contentDescription = listOf(name, room).filter { it.isNotBlank() }.joinToString("，")
                role = Role.Button
                onClick(label = "打开课程详情") {
                    onTap(ref.rect)
                    true
                }
            }
            .pointerInput(course.id) {
                detectTapGestures(
                    onPress = {
                        scope.launch { press.animateTo(0.95f, AppMotion.pressFirm()) }
                        tryAwaitRelease()
                        scope.launch { press.animateTo(1f, AppMotion.jelly()) }
                    },
                    onTap = { onTap(ref.rect) }
                )
            }
    )
}

/**
 * 词内插入 U+2060（Word Joiner，零宽不可见），断行只能发生在词与词之间：
 * 「数字信号处理」只会断成「数字 / 信号处理」或「数字信号 / 处理」，不会断成「数字信 / 号处理」。
 * 分词用系统 ICU 词典（含中文词典）；纯 ASCII 的词本来就不会被拆开，不插入。
 * 单个词比列宽还长时，系统仍会在词内强制断行，不会溢出。
 */
internal fun keepWordsTogether(text: String): String {
    val words = BreakIterator.getWordInstance(ULocale.SIMPLIFIED_CHINESE)
    words.setText(text)
    val out = StringBuilder(text.length * 2)
    var start = words.first()
    var end = words.next()
    while (end != BreakIterator.DONE) {
        val word = text.substring(start, end)
        val ascii = word.all { it.code < 128 }
        word.forEachIndexed { i, c ->
            if (i > 0 && !ascii && !Character.isLowSurrogate(c)) out.append('⁠')
            out.append(c)
        }
        start = end
        end = words.next()
    }
    return out.toString()
}

private class FittedTileText(val name: TextLayoutResult, val room: TextLayoutResult?)

/**
 * 课程块文字自适应排版。按 3dp 宽度分桶缓存结果：节次栏展开 / 收起时每块最多重算几次，而不是每帧重算。
 */
private class TileTextFitter(
    private val name: String,
    private val room: String,
    private val color: Color,
    private val roomAlpha: Float = 0.76f
) {
    private val cache = HashMap<Long, FittedTileText>()

    fun resolve(measurer: TextMeasurer, density: Density, widthPx: Float, heightPx: Float): FittedTileText {
        val bucket = with(density) { 3.dp.toPx() }
        val w = (floor(widthPx / bucket) * bucket).roundToInt().coerceAtLeast(1)
        val h = heightPx.roundToInt().coerceAtLeast(1)
        val key = (w.toLong() shl 32) or h.toLong()
        return cache.getOrPut(key) { fit(measurer, density, w, h) }
    }

    // 均衡断行：各行长度尽量均衡。断行位置由 [keepWordsTogether] 限定在词与词之间；
    // 系统的 WordBreak.Phrase 只对日文生效，中文课名（「数字信 / 号处理」）无效，因此不用
    private fun nameStyle(size: Float) = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontSize = size.sp,
        lineHeight = (size * 1.22f).sp,
        fontWeight = FontWeight.Bold,
        color = color,
        lineBreak = LineBreak(
            strategy = LineBreak.Strategy.Balanced,
            strictness = LineBreak.Strictness.Strict,
            wordBreak = LineBreak.WordBreak.Default
        )
    )

    private fun roomStyle(size: Float) = TextStyle(
        fontFamily = FontFamily.SansSerif,
        fontSize = (size * 0.88f).sp,
        lineHeight = (size * 1.08f).sp,
        fontWeight = FontWeight.Normal,
        color = color.copy(alpha = roomAlpha)
    )

    private fun fit(measurer: TextMeasurer, density: Density, w: Int, h: Int): FittedTileText {
        val gap = with(density) { 4.dp.toPx() }
        val constraints = Constraints(maxWidth = w)
        for (size in FitSizes) {
            val n = measurer.measure(text = name, style = nameStyle(size), constraints = constraints, density = density)
            val r = if (room.isNotEmpty()) {
                measurer.measure(text = room, style = roomStyle(size), constraints = constraints, density = density)
            } else null
            val total = n.size.height + (r?.let { gap + it.size.height } ?: 0f).toFloat()
            if (total <= h) return FittedTileText(n, r)
        }
        // 最小字号仍放不下：课室最多 2 行，课程名用剩余高度并省略
        val min = FitSizes.last()
        val r = if (room.isNotEmpty()) {
            measurer.measure(
                text = room,
                style = roomStyle(min),
                overflow = TextOverflow.Ellipsis,
                maxLines = 2,
                constraints = constraints,
                density = density
            )
        } else null
        val nameLine = with(density) { (min * 1.22f).sp.toPx() }
        val available = h - (r?.let { gap + it.size.height } ?: 0f).toFloat()
        val lines = floor(available / nameLine).toInt().coerceAtLeast(1)
        val n = measurer.measure(
            text = name,
            style = nameStyle(min),
            overflow = TextOverflow.Ellipsis,
            maxLines = lines,
            constraints = constraints,
            density = density
        )
        return FittedTileText(n, r)
    }

    private companion object {
        val FitSizes = floatArrayOf(12f, 11.5f, 11f, 10.5f, 10f)
    }
}

/** 课程块玻璃表面（课程色 base）不透明度；跟随深浅主题动态调整。 */
internal val TileGlassAlpha: Float get() = ColorTokens.TileGlassAlphaValue

/** 叠在玻璃基底上的纵向染色 + 顶部镜面高光 + 渐变描边（12dp 圆角）。登录页色块墙同用。 */
internal fun Modifier.courseTileGlass(tone: CoursePalette.CourseTone): Modifier = drawWithCache {
    val colors = ColorTokens.current
    val radius = TileCorner.toPx()
    val strokeWidth = 1.dp.toPx()
    val body = Brush.verticalGradient(
        0f to tone.tint.copy(alpha = if (colors.isDark) 0.04f else 0.05f),
        1f to tone.tint.copy(alpha = if (colors.isDark) 0.14f else 0.16f)
    )
    val sheenHeight = (size.height * 0.4f).coerceAtMost(26.dp.toPx())
    val sheen = Brush.verticalGradient(
        0f to Color.White.copy(alpha = colors.tileSheenAlpha),
        1f to Color.White.copy(alpha = 0f),
        startY = 0f,
        endY = sheenHeight
    )
    val rim = Brush.verticalGradient(
        0f to Color.White.copy(alpha = colors.tileRimAlpha),
        0.3f to tone.tint.copy(alpha = if (colors.isDark) 0.24f else 0.20f),
        1f to tone.tint.copy(alpha = if (colors.isDark) 0.46f else 0.46f)
    )
    onDrawBehind {
        drawRect(body)
        drawRect(sheen, size = Size(size.width, sheenHeight))
        drawRoundRect(
            brush = rim,
            topLeft = Offset(strokeWidth / 2f, strokeWidth / 2f),
            size = Size(size.width - strokeWidth, size.height - strokeWidth),
            cornerRadius = CornerRadius((radius - strokeWidth / 2f).coerceAtLeast(0f)),
            style = Stroke(width = strokeWidth)
        )
    }
}

private fun minutesOfDay(): Int {
    val now = LocalTime.now()
    return now.hour * 60 + now.minute
}

private fun toMinutes(text: String): Int {
    val parts = text.split(":")
    return (parts.getOrNull(0)?.toIntOrNull() ?: 0) * 60 + (parts.getOrNull(1)?.toIntOrNull() ?: 0)
}

/** 当前正在进行的节次（1..11）；课间与课外返回 null。 */
private fun sectionAt(table: com.azur.scnujw.data.SectionTable, minutes: Int): Int? =
    table.firstOrNull { (_, t) -> minutes in toMinutes(t.first)..toMinutes(t.second) }?.first

private fun weekdayChar(day: Int): String = when (day) {
    1 -> "一"
    2 -> "二"
    3 -> "三"
    4 -> "四"
    5 -> "五"
    6 -> "六"
    else -> "日"
}
