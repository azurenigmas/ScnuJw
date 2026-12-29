package com.azur.scnujw.ui.components

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color as AndroidColor
import androidx.compose.foundation.Image
import androidx.compose.ui.graphics.asImageBitmap
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.animation.core.animate
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.Announcement
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.MoodleFile
import com.azur.scnujw.ui.screens.AssignmentDueTrailing
import com.azur.scnujw.ui.screens.moodleTimeLabel
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.screens.HubCard
import com.azur.scnujw.ui.screens.HubCardMorphStart
import com.azur.scnujw.ui.screens.HubCardTitles
import com.azur.scnujw.ui.screens.HubImmersiveContent
import com.azur.scnujw.ui.screens.hasContent
import com.azur.scnujw.data.network.GradeDetailItem
import com.azur.scnujw.data.local.Grade
import androidx.compose.ui.MotionDurationScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import com.azur.scnujw.ui.screens.LocalDetailTopInset
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.asPaddingValues
import androidx.compose.foundation.layout.statusBars
import androidx.compose.runtime.CompositionLocalProvider
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop
import com.azur.scnujw.data.SectionTimes
import com.azur.scnujw.data.update.AppUpdater
import com.azur.scnujw.ui.screens.TermChip
import com.azur.scnujw.ui.screens.AcademicData
import com.azur.scnujw.ui.screens.TopBarChip
import com.azur.scnujw.ui.screens.TopBarRefreshButton
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.CoursePalette
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.util.Locale

/**
 * 课程详情抽屉：从被点击的课程块原位形变为贴底抽屉（参数与开学校准抽屉一致）；点击遮罩、下拽抬头或返回键原路缩回课程块。
 * 内容：课程色抬头 → 周次 / 教师 / 地点（学分、性质、班级折进「更多信息」）→ 该课程在砺儒云下的待交作业（只展示）。
 * 收回最后一段与课程块原位交叉（见 [MorphOverlay]），不再出现闪白。
 */
@Composable
fun RootCourseDetailOverlay(
    course: Course,
    origin: Rect?,
    toneIndex: Int,
    assignments: List<Assignment>,
    onCoverChange: (Boolean) -> Unit,
    onDismiss: () -> Unit
) {
    val tone = CoursePalette.tone(toneIndex)
    val scope = rememberCoroutineScope()
    var dragY by remember { mutableFloatStateOf(0f) }
    val thresholdPx = with(LocalDensity.current) { 96.dp.toPx() }

    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        contentAlignment = Alignment.BottomCenter,
        containerModifier = Modifier
            .fillMaxWidth()
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        veilColor = tone.veil,
        startCorner = 12.dp,
        endCorner = 28.dp,
        elevation = 24.dp,
        onCoverChange = onCoverChange,
        extraTranslationY = { dragY }
    ) { close ->
        val maxHeight = (LocalConfiguration.current.screenHeightDp * 0.85f).dp
        var moreOpen by remember { mutableStateOf(false) }
        val related = remember(course.name, assignments) { relatedAssignments(course.name, assignments) }
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(max = maxHeight)
                .navigationBarsPadding()
        ) {
            // 顶部：课程色玻璃抬头，兼作拖拽区：下拽超过阈值关闭。正文区留给纵向滚动，两种手势互不抢占
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .pointerInput(Unit) {
                        awaitEachGesture {
                            val down = awaitFirstDown(requireUnconsumed = false)
                            var delta = 0f
                            var dragging = false
                            while (true) {
                                val event = awaitPointerEvent()
                                val change = event.changes.firstOrNull { it.id == down.id } ?: break
                                if (!change.pressed) break
                                delta += change.positionChange().y
                                if (!dragging && delta > 12f) dragging = true
                                if (dragging) {
                                    change.consume()
                                    dragY = (delta - 12f).coerceAtLeast(0f) * 0.85f
                                }
                            }
                            if (!dragging) return@awaitEachGesture
                            if (dragY > thresholdPx) {
                                close.close()
                            } else {
                                val start = dragY
                                scope.launch {
                                    animate(start, 0f, animationSpec = AppMotion.jelly()) { value, _ -> dragY = value }
                                }
                            }
                        }
                    }
                    .background(
                        Brush.verticalGradient(
                            listOf(tone.tint.copy(alpha = 0.26f), tone.tint.copy(alpha = 0.12f))
                        )
                    )
                    .padding(start = 22.dp, end = 22.dp, top = 14.dp, bottom = 20.dp)
            ) {
                // 占满宽度：拖拽把手按抽屉宽度居中，而不是按课程名宽度居中
                Column(modifier = Modifier.fillMaxWidth()) {
                    Box(
                        modifier = Modifier
                            .align(Alignment.CenterHorizontally)
                            .width(32.dp)
                            .height(4.dp)
                            .clip(CircleShape)
                            .background(tone.content.copy(alpha = 0.18f))
                    )
                    Spacer(Modifier.height(16.dp))
                    Text(
                        text = "${dayLabel(course.dayOfWeek)} · ${sectionRange(course)}",
                        style = ScnuType.numeric(fontSize = 12.sp, color = tone.content.copy(alpha = 0.72f))
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = DisplayTextFormatter.cleanCourseName(course.name),
                        style = ScnuType.Headline.copy(fontSize = 21.sp, lineHeight = 28.sp, color = tone.content)
                    )
                    val times = timeRange(course)
                    if (times.isNotBlank()) {
                        Spacer(Modifier.height(10.dp))
                        Text(
                            text = times,
                            style = ScnuType.numeric(
                                fontSize = 22.sp,
                                fontWeight = FontWeight.Medium,
                                color = tone.content,
                                letterSpacing = (-0.3).sp
                            )
                        )
                    }
                }
            }

            Column(
                modifier = Modifier
                    .weight(1f, fill = false)
                    .verticalScroll(rememberScrollState())
                    .padding(start = 22.dp, end = 22.dp, top = 8.dp, bottom = 20.dp)
            ) {
                DetailRow("周次", course.weeksText)
                DetailRow("教师", course.teacher)
                DetailRow("地点", listOf(course.room, course.campus).filter { it.isNotBlank() }.joinToString(" · "))
                MoreInfoToggle(open = moreOpen, onToggle = { moreOpen = !moreOpen })
                // 展开 / 收起只做高度弹簧，不淡入淡出；弹簧与全应用展开一致
                AnimatedVisibility(
                    visible = moreOpen,
                    enter = expandVertically(AppMotion.spatialTransition(), expandFrom = Alignment.Top),
                    exit = shrinkVertically(AppMotion.spatialTransition(), shrinkTowards = Alignment.Top)
                ) {
                    Column {
                        HorizontalDivider(thickness = 0.5.dp, color = ColorTokens.HairlineSoft)
                        DetailRow("学分", course.credit)
                        DetailRow("性质", listOf(course.category, course.examMode).filter { it.isNotBlank() }.joinToString(" · "))
                        DetailRow("班级", course.className, last = true)
                    }
                }
                CourseAssignments(related)
            }
        }
    }
}

/** 课程抽屉里最多展示的待交作业条数。 */
private const val DrawerRows = 3

/** 一门课在砺儒云下的待交作业：未提交、按截止时间升序。 */
private fun relatedAssignments(courseName: String, assignments: List<Assignment>): List<Assignment> = assignments
    .filter { !it.submitted && DisplayTextFormatter.sameCourse(courseName, it.courseName) }
    .sortedBy { if (it.dueDate == 0L) Long.MAX_VALUE else it.dueDate }
    .take(DrawerRows)

@Composable
private fun MoreInfoToggle(open: Boolean, onToggle: () -> Unit) {
    val turn by animateFloatAsState(if (open) 180f else 0f, AppMotion.microFeedback(), label = "moreInfoChevron")
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                role = Role.Button,
                onClickLabel = if (open) "收起更多信息" else "展开更多信息",
                onClick = onToggle
            )
            .heightIn(min = 48.dp)
            .padding(vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text("更多信息", style = ScnuType.Subhead, modifier = Modifier.weight(1f))
        LinearGlyph(
            glyph = Glyph.CHEVRON_DOWN,
            tint = ColorTokens.TextSecondary,
            modifier = Modifier
                .size(14.dp)
                .graphicsLayer { rotationZ = turn },
            strokeWidthDp = 1.5f
        )
    }
}

@Composable
private fun DrawerSectionTitle(text: String) {
    Text(text = text, style = ScnuType.Overline, modifier = Modifier.padding(top = 20.dp, bottom = 4.dp))
}

/** 抽屉下半部：该课程的待交作业，只展示不跳转；行样式与功能页预览卡一致。 */
@Composable
private fun CourseAssignments(assignments: List<Assignment>) {
    DrawerSectionTitle("待交作业")
    if (assignments.isEmpty()) {
        Text("暂无待交作业", style = ScnuType.Caption, modifier = Modifier.padding(top = 4.dp))
        return
    }
    assignments.forEach { assignment ->
        DeckPreviewRow(
            title = DisplayTextFormatter.cleanItemTitle(assignment.name, fallback = "作业"),
            subtitle = if (assignment.dueDate > 0L) "截止 ${moodleTimeLabel(assignment.dueDate)}" else null
        ) {
            AssignmentDueTrailing(assignment)
        }
    }
}

@Composable
private fun DetailRow(label: String, value: String, last: Boolean = false) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(vertical = 12.dp),
        verticalAlignment = Alignment.Top
    ) {
        Text(label, style = ScnuType.Subhead, modifier = Modifier.width(56.dp))
        Text(
            text = value.ifBlank { "—" },
            style = ScnuType.Body.copy(fontFeatureSettings = "tnum"),
            modifier = Modifier.weight(1f)
        )
    }
    if (!last) HorizontalDivider(thickness = 0.5.dp, color = ColorTokens.HairlineSoft)
}

private fun dayLabel(day: Int): String = when (day) {
    1 -> "周一"
    2 -> "周二"
    3 -> "周三"
    4 -> "周四"
    5 -> "周五"
    6 -> "周六"
    else -> "周日"
}

private fun sectionRange(course: Course): String =
    if (course.startSection == course.endSection) "第 ${course.startSection} 节"
    else "第 ${course.startSection}–${course.endSection} 节"

/** 按该课自身校区取作息；校区识别不出时用默认（石牌/汕尾）作息。 */
private fun timeRange(course: Course): String {
    val table = SectionTimes.forCourse(course)
    val start = SectionTimes.startOf(table, course.startSection)
    val end = SectionTimes.endOf(table, course.endSection)
    return if (start != null && end != null) "$start – $end" else ""
}

/**
 * 卡片全屏：从功能页 Bento 磁贴原位形变铺满屏幕，返回时原路缩回来源磁贴。
 * 起点与毛玻璃磁贴同材质（环境光毛玻璃 + 22/24dp 圆角），终点为画布色，收回最后一段与磁贴原位交叉。
 */
@Composable
fun RootHubOverlay(
    card: HubCard,
    origin: () -> Rect,
    progress: Animatable<Float, AnimationVector1D>,
    term: Term,
    onRequestTermPicker: (Rect) -> Unit,
    grades: List<com.azur.scnujw.data.local.Grade>,
    exams: List<com.azur.scnujw.data.local.Exam>,
    assignments: List<com.azur.scnujw.data.local.Assignment>,
    files: List<com.azur.scnujw.data.local.MoodleFile>,
    announcements: List<com.azur.scnujw.data.local.Announcement>,
    quizzes: List<com.azur.scnujw.data.local.Quiz>,
    downloadStates: Map<String, com.azur.scnujw.data.DownloadCenter.DownloadState>,
    onDownload: (com.azur.scnujw.data.local.MoodleFile) -> Unit,
    onCoverChange: (Boolean) -> Unit,
    onDismiss: () -> Unit,
    academic: AcademicData = AcademicData(),
    academicLoading: Boolean = false,
    onRefreshAcademic: () -> Unit = {},
    onRefreshHub: () -> Unit = {},
    hubBusy: Boolean = false,
    secondClass: List<com.azur.scnujw.data.local.SecondClassGrade> = emptyList(),
    onOpenCertificate: (Rect) -> Unit = {},
    loading: Map<HubCard, String> = emptyMap(),
    errors: Map<HubCard, String> = emptyMap(),
    onRetry: (HubCard) -> Unit = {},
    gradeDetails: Map<String, List<GradeDetailItem>> = emptyMap(),
    gradeDetailLoading: Set<String> = emptySet(),
    gradeDetailErrors: Map<String, String> = emptyMap(),
    onLoadGradeDetail: (Grade) -> Unit = {}
) {
    MorphOverlay(
        origin = origin(),
        liveOrigin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier.fillMaxSize(),
        // 起点与 Bento 磁贴同材质（环境光毛玻璃 + 同圆角）；传 startContent 走无缝容器形变，零面纱零尾帧闪烁
        containerColor = ColorTokens.CardSurface.copy(alpha = DeckGlassAlpha),
        containerColorEnd = ColorTokens.CanvasBg,
        containerGlass = LocalAmbientBackdrop.current,
        veilColor = null,
        startCorner = if (card == HubCard.ASSIGNMENTS) 24.dp else 22.dp,
        endCorner = 0.dp,
        scrimAlpha = 0.14f,
        dismissOnScrimTap = false,
        onCoverChange = onCoverChange,
        progress = progress,
        startContent = {
            HubCardMorphStart(
                card = card,
                grades = grades,
                exams = exams,
                assignments = assignments,
                files = files,
                announcements = announcements,
                quizzes = quizzes,
                academic = academic,
                loading = loading,
                errors = errors
            )
        }
    ) { close ->
        // 列表铺满浮层、从玻璃顶栏下方滚过；顶栏取列表画面做液态玻璃，并自己让出状态栏
        val listBackdrop = rememberSafeLayerBackdrop()
        val barHeight = WindowInsets.statusBars.asPaddingValues().calculateTopPadding() + 56.dp
        Box(modifier = Modifier.fillMaxSize()) {
            CompositionLocalProvider(LocalDetailTopInset provides barHeight) {
                HubImmersiveContent(
                    card = card,
                    grades = grades,
                    exams = exams,
                    assignments = assignments,
                    files = files,
                    announcements = announcements,
                    quizzes = quizzes,
                    downloadStates = downloadStates,
                    onDownload = onDownload,
                    academic = academic,
                    secondClass = secondClass,
                    loading = loading,
                    errors = errors,
                    onRetry = onRetry,
                    gradeDetails = gradeDetails,
                    gradeDetailLoading = gradeDetailLoading,
                    gradeDetailErrors = gradeDetailErrors,
                    onLoadGradeDetail = onLoadGradeDetail,
                    onOpenCertificate = onOpenCertificate,
                    // 页底铺环境光（同时录进顶栏的背景源），列表卡片半透明透出光斑，与功能页卡片同材质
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
                    title = HubCardTitles.titleOf(card),
                    onBack = { close.close() },
                    trailing = {
                        when (card) {
                            HubCard.GRADES -> Row(verticalAlignment = Alignment.CenterVertically) {
                                TermChip(term = term, onClick = onRequestTermPicker)
                                Spacer(Modifier.width(4.dp))
                                TopBarRefreshButton(loading = hubBusy || loading.containsKey(card), onClick = onRefreshHub)
                            }
                            HubCard.EXAMS -> Row(verticalAlignment = Alignment.CenterVertically) {
                                TermChip(term = term, onClick = onRequestTermPicker)
                                Spacer(Modifier.width(4.dp))
                                TopBarRefreshButton(loading = hubBusy || loading.containsKey(card), onClick = onRefreshHub)
                            }
                            HubCard.ACADEMIC -> Row(verticalAlignment = Alignment.CenterVertically) {
                                CertificateChip(onOpen = onOpenCertificate)
                                Spacer(Modifier.width(6.dp))
                                TopBarRefreshButton(loading = academicLoading, onClick = onRefreshAcademic)
                            }
                            HubCard.ASSIGNMENTS, HubCard.FILES, HubCard.ANNOUNCEMENTS -> Row(verticalAlignment = Alignment.CenterVertically) {
                                Text(text = "本学期", style = ScnuType.Caption)
                                Spacer(Modifier.width(4.dp))
                                TopBarRefreshButton(loading = hubBusy || loading.containsKey(card), onClick = onRefreshHub)
                            }
                        }
                    }
                )
                // 加载中（读库 / 同步 / 学期查询 / 学业慢接口）：顶栏下沿 2dp 不定进度线，已有内容照常显示
                IndeterminateLine(
                    visible = card.hasContent(grades, exams, assignments, files, announcements, quizzes, academic) &&
                        loading.containsKey(card),
                    modifier = Modifier.align(Alignment.BottomCenter)
                )
            }
        }
    }
}

/** 「电子证明」胶囊：记下自身位置，电子证明全屏页从这里原位形变展开。 */
@Composable
private fun CertificateChip(onOpen: (Rect) -> Unit) {
    val ref = remember { com.azur.scnujw.ui.screens.BoundsRef() }
    TopBarChip(
        glyph = Glyph.LINK,
        label = "电子证明",
        onClick = { onOpen(ref.rect) },
        modifier = Modifier.onGloballyPositioned { ref.rect = it.boundsInRoot() }
    )
}

/**
 * 2dp 不定进度线：一段 28% 宽的墨黑短条在轨道上往返；出现 / 收起用高度弹簧（不淡入淡出）。
 * 位置只在绘制阶段读取。
 */
@Composable
fun IndeterminateLine(visible: Boolean, modifier: Modifier = Modifier) {
    val showing = delayedIndicator(visible)
    val height by animateDpAsState(
        targetValue = if (showing) 2.dp else 0.dp,
        animationSpec = AppMotion.microFeedback(),
        label = "indeterminateHeight"
    )
    val sweep = remember { Animatable(0f) }
    LaunchedEffect(showing) {
        if (showing) {
            while (true) {
                if (coroutineContext[MotionDurationScale]?.scaleFactor == 0f) {
                    sweep.snapTo(0.5f)
                    delay(300)
                } else {
                    sweep.animateTo(1f, AppMotion.rail())
                    sweep.animateTo(0f, AppMotion.rail())
                }
            }
        }
    }
    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(height)
            .background(ColorTokens.GlassControl)
            .drawBehind {
                val w = size.width * 0.28f
                val x = (size.width - w) * sweep.value
                drawRect(
                    color = ColorTokens.TextPrimary,
                    topLeft = Offset(x, 0f),
                    size = Size(w, size.height)
                )
            }
    )
}

/** 二级页统一顶栏：56dp，透明融入画布，静止态不画底线。 */
@Composable
fun DetailTopBar(
    title: String,
    onBack: () -> Unit,
    trailing: @Composable () -> Unit = {}
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(56.dp)
            .padding(start = 12.dp, end = 16.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RoundIconButton(glyph = Glyph.CHEVRON_LEFT, label = "返回", onClick = onBack)
        Spacer(Modifier.width(4.dp))
        Text(
            text = title,
            style = ScnuType.Title,
            modifier = Modifier.weight(1f),
            maxLines = 1,
            softWrap = false,
            overflow = TextOverflow.Ellipsis
        )
        trailing()
    }
}

/** 36dp 圆形微灰按钮，内嵌 1.6dp 细线性图标，按压回弹。 */
@Composable
fun RoundIconButton(
    glyph: Glyph,
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    iconModifier: Modifier = Modifier
) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.88f else 1f, AppMotion.microFeedback(), label = "roundBtn")
    Box(
        modifier = modifier
            .size(48.dp)
            .semantics { contentDescription = label }
            .clickable(
                interactionSource = interaction, indication = null, enabled = enabled,
                role = Role.Button, onClick = onClick
            ),
        contentAlignment = Alignment.Center
    ) {
        Box(
            Modifier.size(36.dp).graphicsLayer {
                scaleX = scale
                scaleY = scale
            }.background(ColorTokens.GlassControl, CircleShape),
            contentAlignment = Alignment.Center
        ) {
            LinearGlyph(glyph = glyph, tint = ColorTokens.TextPrimary, modifier = iconModifier.size(18.dp), strokeWidthDp = 1.6f)
        }
    }
}

/**
 * 学期选择：从学期胶囊原位展开；选中高亮胶囊弹簧移动到新学期后再收回。
 * 收回最后一段与胶囊原位交叉，不再有「选择框闪白」。
 */
@Composable
fun RootTermPickerOverlay(
    terms: List<Term>,
    current: Term,
    thisTerm: Term,
    origin: Rect?,
    onSelect: (Term) -> Unit,
    onDismiss: () -> Unit
) {
    val scope = rememberCoroutineScope()
    var chosen by remember { mutableStateOf(current) }
    val rowHeight = 46.dp

    MorphOverlay(
        origin = origin,
        onDismissed = onDismiss,
        containerModifier = Modifier
            .fillMaxWidth(0.82f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        veilColor = ColorTokens.GlassRow,
        startCorner = 16.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.22f
    ) { close ->
        Column(modifier = Modifier.padding(vertical = 10.dp)) {
            Text(
                text = "选择学期",
                style = ScnuType.Overline,
                modifier = Modifier.padding(start = 22.dp, top = 8.dp, bottom = 8.dp)
            )
            Box {
                val index = terms.indexOf(chosen).coerceAtLeast(0)
                val highlightY by animateDpAsState(
                    targetValue = rowHeight * index,
                    animationSpec = AppMotion.pickerHighlight(),
                    label = "termHighlight"
                )
                Box(
                    modifier = Modifier
                        .padding(horizontal = 10.dp)
                        .offset(y = highlightY)
                        .fillMaxWidth()
                        .height(rowHeight)
                        // 同心圆角：面板 24dp - 行内边距 10dp
                        .clip(RoundedCornerShape(14.dp))
                        .background(ColorTokens.GlassSelected)
                )
                Column {
                    terms.forEachIndexed { i, term ->
                        val appear = remember { Animatable(0f) }
                        LaunchedEffect(Unit) {
                            delay(40L + 24L * i)
                            appear.animateTo(1f, AppMotion.staggerItem())
                        }
                        val selected = term == chosen
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(rowHeight)
                                .graphicsLayer {
                                    translationY = (1f - appear.value) * 12.dp.toPx()
                                }
                                .clickable(
                                    interactionSource = remember { MutableInteractionSource() },
                                    indication = null
                                ) {
                                    if (term != chosen) {
                                        chosen = term
                                        onSelect(term)
                                        scope.launch {
                                            delay(260)
                                            close.close()
                                        }
                                    } else {
                                        close.close()
                                    }
                                }
                                .padding(horizontal = 26.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = term.label,
                                style = ScnuType.numeric(
                                    fontSize = 14.sp,
                                    fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                                    color = if (selected) ColorTokens.TextPrimary else ColorTokens.TextSecondary
                                ),
                                modifier = Modifier.weight(1f)
                            )
                            val badge = when (term) {
                                thisTerm -> "本学期"
                                SemesterMath.nextTerm(thisTerm) -> "下学期"
                                else -> null
                            }
                            if (badge != null) {
                                Text(
                                    text = badge,
                                    fontSize = 11.sp,
                                    color = ColorTokens.TextTertiary
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

/**
 * 周次选择：从课表左上角「第 N 周」原位展开；5 列网格，选中块弹簧移动到新周次后收回（与学期选择同一套参数）。
 * 底部「回到本周」，当前已在本周时禁用。已过的周次数字用次级色。
 */
@Composable
fun RootWeekPickerOverlay(
    weekCount: Int,
    current: Int,
    thisWeek: Int,
    origin: Rect?,
    onSelect: (Int) -> Unit,
    onDismiss: () -> Unit
) {
    val scope = rememberCoroutineScope()
    var chosen by remember { mutableStateOf(current) }
    val columns = 5
    val cellHeight = 44.dp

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
        startCorner = 16.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.22f
    ) { close ->
        val pick: (Int) -> Unit = { week ->
            if (week != chosen) {
                chosen = week
                onSelect(week)
                scope.launch {
                    delay(260)
                    close.close()
                }
            } else {
                close.close()
            }
        }
        Column(modifier = Modifier.padding(start = 10.dp, end = 10.dp, top = 10.dp, bottom = 14.dp)) {
            Text(
                text = "选择周次",
                style = ScnuType.Overline,
                modifier = Modifier.padding(start = 12.dp, top = 8.dp, bottom = 8.dp)
            )
            BoxWithConstraints(modifier = Modifier.fillMaxWidth()) {
                val cellWidth = maxWidth / columns
                val index = (chosen - 1).coerceAtLeast(0)
                val highlightX by animateDpAsState(
                    targetValue = cellWidth * (index % columns),
                    animationSpec = AppMotion.pickerHighlight(),
                    label = "weekHighlightX"
                )
                val highlightY by animateDpAsState(
                    targetValue = cellHeight * (index / columns),
                    animationSpec = AppMotion.pickerHighlight(),
                    label = "weekHighlightY"
                )
                // 同心圆角：面板 24dp - 面板内边距 10dp - 格内边距 2dp
                Box(
                    modifier = Modifier
                        .offset(x = highlightX, y = highlightY)
                        .size(width = cellWidth, height = cellHeight)
                        .padding(2.dp)
                        .clip(RoundedCornerShape(12.dp))
                        .background(ColorTokens.GlassSelected)
                )
                Column {
                    (1..weekCount).chunked(columns).forEach { row ->
                        Row {
                            row.forEach { week ->
                                WeekCell(
                                    week = week,
                                    selected = week == chosen,
                                    isThisWeek = week == thisWeek,
                                    past = week < thisWeek,
                                    width = cellWidth,
                                    height = cellHeight,
                                    onClick = { pick(week) }
                                )
                            }
                        }
                    }
                }
            }
            Spacer(Modifier.height(12.dp))
            SheetButton(
                label = "回到本周",
                filled = false,
                enabled = chosen != thisWeek,
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 4.dp)
            ) {
                pick(thisWeek)
            }
        }
    }
}

@Composable
private fun WeekCell(
    week: Int,
    selected: Boolean,
    isThisWeek: Boolean,
    past: Boolean,
    width: Dp,
    height: Dp,
    onClick: () -> Unit
) {
    Column(
        modifier = Modifier
            .size(width = width, height = height)
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onClick
            ),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Text(
            text = "$week",
            style = ScnuType.numeric(
                fontSize = 15.sp,
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                color = if (past && !selected) ColorTokens.TextSecondary else ColorTokens.TextPrimary,
                lineHeight = 18.sp
            )
        )
        if (isThisWeek) {
            Text("本周", fontSize = 9.sp, lineHeight = 11.sp, color = ColorTokens.TextTertiary)
        }
    }
}

/**
 * 开学日期（周一专属）：开学首周恒为周一，左右按周步进（±7 天）并实时预览当前周次。
 */
@Composable
fun RootSemesterCalibratorOverlay(
    startDate: LocalDate,
    custom: Boolean,
    onPick: (LocalDate) -> Unit,
    onReset: () -> Unit,
    onDismiss: () -> Unit
) {
    val defaultMonday = remember { LocalDate.ofEpochDay(SemesterMath.defaultSemesterStartEpochDay()) }
    var selected by remember(startDate) { mutableStateOf(SemesterMath.mondayOf(startDate)) }

    MorphOverlay(
        origin = null,
        onDismissed = onDismiss,
        fallback = MorphFallback.FROM_BOTTOM,
        contentAlignment = Alignment.BottomCenter,
        containerModifier = Modifier
            .fillMaxWidth()
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        startCorner = 28.dp,
        endCorner = 28.dp,
        scrimAlpha = 0.24f
    ) { close ->
        val daysLeft = SemesterMath.daysUntilStart(selected.toEpochDay())
        val previewWeek = SemesterMath.weekOf(selected.toEpochDay())
        val previewHint = if (daysLeft > 0L) "距开学还有 $daysLeft 天" else "按此计算，本周为第 $previewWeek 周"
        val isCustom = selected != defaultMonday

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(start = 22.dp, end = 22.dp, top = 12.dp, bottom = 28.dp)
        ) {
            Box(
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .width(36.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(ColorTokens.StackSurface2)
            )
            Spacer(Modifier.height(20.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("开学日期", style = ScnuType.Title, modifier = Modifier.weight(1f))
                Text(
                    text = if (isCustom) "已手动调整" else "默认周一",
                    fontSize = 12.sp,
                    fontWeight = FontWeight.Medium,
                    color = if (isCustom) ColorTokens.TextPrimary else ColorTokens.TextSecondary,
                    modifier = Modifier
                        .clip(RoundedCornerShape(6.dp))
                        .background(ColorTokens.GlassControl)
                        .padding(horizontal = 8.dp, vertical = 3.dp)
                )
            }
            Spacer(Modifier.height(4.dp))
            Text(
                text = "第 1 周固定从周一算起，左右按周调整",
                style = ScnuType.Subhead
            )

            Spacer(Modifier.height(18.dp))

            // 按周步进主卡片：始终落在周一，实时反馈周次
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(18.dp))
                    .background(ColorTokens.GlassRow)
                    .border(0.5.dp, ColorTokens.CardStroke, RoundedCornerShape(18.dp))
                    .padding(horizontal = 12.dp, vertical = 16.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                StepButton(glyph = Glyph.CHEVRON_LEFT, enabled = true) {
                    selected = selected.minusWeeks(1)
                }
                Column(
                    modifier = Modifier.weight(1f),
                    horizontalAlignment = Alignment.CenterHorizontally
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            text = "${selected.year}年${selected.monthValue}月${selected.dayOfMonth}日",
                            style = ScnuType.numeric(
                                fontSize = 19.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = ColorTokens.TextPrimary,
                                lineHeight = 24.sp
                            )
                        )
                        Spacer(Modifier.width(6.dp))
                        Text(
                            text = "周一",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Medium,
                            color = ColorTokens.TextSecondary,
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .background(ColorTokens.GlassControl)
                                .padding(horizontal = 6.dp, vertical = 2.dp)
                        )
                    }
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = previewHint,
                        style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta)
                    )
                }
                StepButton(glyph = Glyph.CHEVRON_RIGHT, enabled = true) {
                    selected = selected.plusWeeks(1)
                }
            }

            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                SheetButton("恢复默认", filled = false, enabled = custom || isCustom, modifier = Modifier.weight(1f)) {
                    onReset()
                    close.close()
                }
                SheetButton("完成", filled = true, modifier = Modifier.weight(1f)) {
                    onPick(selected)
                    close.close()
                }
            }
        }
    }
}

/**
 * 导出课表：底部玻璃抽屉，与开学日期面板同一套材质与 [SheetButton]。
 * 日历文件为本地按开学日期逐周展开的 .ics；PDF 为教务服务端生成的官方课表。
 */
@Composable
fun RootExportOverlay(
    canExportCalendar: Boolean,
    onExportCalendar: () -> Unit,
    onExportPdf: () -> Unit,
    onDismiss: () -> Unit
) {
    MorphOverlay(
        origin = null,
        onDismissed = onDismiss,
        fallback = MorphFallback.FROM_BOTTOM,
        contentAlignment = Alignment.BottomCenter,
        containerModifier = Modifier
            .fillMaxWidth()
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel,
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        startCorner = 28.dp,
        endCorner = 28.dp,
        scrimAlpha = 0.24f
    ) { close ->
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(start = 22.dp, end = 22.dp, top = 12.dp, bottom = 28.dp)
        ) {
            Box(
                modifier = Modifier
                    .align(Alignment.CenterHorizontally)
                    .width(36.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(ColorTokens.StackSurface2)
            )
            Spacer(Modifier.height(20.dp))
            Text("导出课表", style = ScnuType.Title)
            Spacer(Modifier.height(4.dp))
            Text(
                text = if (canExportCalendar) "日历文件可导入系统日历；PDF 为教务系统生成的课表" else "暂无课表，仅可导出 PDF",
                style = ScnuType.Subhead
            )
            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                SheetButton("日历文件", filled = false, enabled = canExportCalendar, modifier = Modifier.weight(1f)) {
                    onExportCalendar()
                    close.close()
                }
                SheetButton("PDF", filled = true, modifier = Modifier.weight(1f)) {
                    onExportPdf()
                    close.close()
                }
            }
        }
    }
}

@Composable
private fun StepButton(glyph: Glyph, enabled: Boolean, onClick: () -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.86f else 1f, AppMotion.microFeedback(), label = "stepBtn")
    Box(
        modifier = Modifier
            .size(44.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(CircleShape)
            .background(ColorTokens.GlassRow)
            .border(0.5.dp, ColorTokens.ChipBorder, CircleShape)
            .clickable(
                interactionSource = interaction, indication = null, enabled = enabled,
                role = Role.Button, onClick = onClick
            ),
        contentAlignment = Alignment.Center
    ) {
        LinearGlyph(
            glyph = glyph,
            tint = if (enabled) ColorTokens.TextPrimary else ColorTokens.TextTertiary.copy(alpha = 0.5f),
            modifier = Modifier.size(18.dp),
            strokeWidthDp = 1.6f
        )
    }
}

@Composable
internal fun SheetButton(
    label: String,
    filled: Boolean,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    onClick: () -> Unit
) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.96f else 1f, AppMotion.microFeedback(), label = "sheetBtn")
    Box(
        modifier = modifier
            .height(50.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(RoundedCornerShape(16.dp))
            .background(if (filled) ColorTokens.TextPrimary else ColorTokens.GlassControl)
            .clickable(interactionSource = interaction, indication = null, enabled = enabled, onClick = onClick),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = label,
            fontSize = 15.sp,
            fontWeight = FontWeight.Medium,
            color = when {
                filled -> ColorTokens.OnInk
                enabled -> ColorTokens.TextPrimary
                else -> ColorTokens.TextTertiary
            }
        )
    }
}

/**
 * 砺儒小课堂绑定：支持一键自动重新绑定与手动粘贴 32 位十六进制密钥。
 */
@Composable
fun RootTokenInputOverlay(
    bound: Boolean,
    tokenValue: String = "",
    onAutoBind: (() -> Unit)? = null,
    onScanPairDesktop: (() -> Unit)? = null,
    onSave: (String) -> Unit,
    onDismiss: () -> Unit
) {
    var value by remember { mutableStateOf("") }
    var showQr by remember { mutableStateOf(false) }
    var copied by remember { mutableStateOf(false) }
    val context = androidx.compose.ui.platform.LocalContext.current
    val qrBitmap = remember(tokenValue, showQr) {
        if (!showQr || tokenValue.length != 32) null
        else runCatching {
            val size = 420
            val matrix = QRCodeWriter().encode(tokenValue, BarcodeFormat.QR_CODE, size, size)
            val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
            for (x in 0 until size) {
                for (y in 0 until size) {
                    bmp.setPixel(x, y, if (matrix.get(x, y)) AndroidColor.BLACK else AndroidColor.WHITE)
                }
            }
            bmp
        }.getOrNull()
    }
    LaunchedEffect(showQr) {
        if (showQr) {
            delay(60_000L)
            showQr = false
        }
    }
    LaunchedEffect(copied) {
        if (copied) {
            delay(1800L)
            copied = false
        }
    }

    MorphOverlay(
        origin = null,
        onDismissed = onDismiss,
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
        Column(
            modifier = Modifier
                .verticalScroll(rememberScrollState())
                .padding(22.dp)
        ) {
            Text("砺儒云绑定", style = ScnuType.Headline)
            Spacer(Modifier.height(4.dp))
            Text(
                text = if (bound) "以手机端为准：可扫码对齐电脑端，或复制密钥供电脑端绑定，避免互相顶号" else "请先在手机端一键自动绑定，再同步给电脑端",
                style = ScnuType.Caption
            )
            if (onAutoBind != null) {
                Spacer(Modifier.height(14.dp))
                SheetButton(
                    label = if (bound) "一键重新绑定" else "一键自动绑定",
                    filled = !bound,
                    modifier = Modifier.fillMaxWidth()
                ) {
                    onAutoBind()
                    close.close()
                }
            }
            if (bound && tokenValue.length == 32) {
                val canPairDesktop = bound && tokenValue.length == 32
                Spacer(Modifier.height(14.dp))
                Text("同步给电脑端", style = ScnuType.Overline)
                Spacer(Modifier.height(8.dp))
                if (onScanPairDesktop != null) {
                    SheetButton(
                        label = "扫码对齐电脑端",
                        filled = true,
                        enabled = canPairDesktop,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        onScanPairDesktop()
                    }
                    Spacer(Modifier.height(8.dp))
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    SheetButton(
                        label = if (copied) "已复制" else "复制密钥",
                        filled = false,
                        modifier = Modifier.weight(1f)
                    ) {
                        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
                        cm?.setPrimaryClip(ClipData.newPlainText("ScnuJw Moodle Token", tokenValue))
                        copied = true
                    }
                    SheetButton(
                        label = if (showQr) "隐藏二维码" else "显示二维码",
                        filled = false,
                        modifier = Modifier.weight(1f)
                    ) {
                        showQr = !showQr
                    }
                }
                if (qrBitmap != null) {
                    Spacer(Modifier.height(12.dp))
                    Box(
                        modifier = Modifier
                            .align(Alignment.CenterHorizontally)
                            .clip(RoundedCornerShape(16.dp))
                            .background(Color.White)
                            .padding(12.dp)
                    ) {
                        Image(
                            bitmap = qrBitmap.asImageBitmap(),
                            contentDescription = "砺儒云密钥二维码",
                            modifier = Modifier.size(180.dp)
                        )
                    }
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = "60 秒后自动隐藏 · 仅含 32 位密钥",
                        style = ScnuType.Caption,
                        modifier = Modifier.align(Alignment.CenterHorizontally)
                    )
                }
            }
            Spacer(Modifier.height(16.dp))
            Text("手动粘贴密钥", style = ScnuType.Overline)
            Spacer(Modifier.height(8.dp))
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(14.dp))
                    .background(ColorTokens.GlassControl)
                    .padding(horizontal = 14.dp, vertical = 14.dp)
            ) {
                BasicTextField(
                    value = value,
                    onValueChange = { value = it.trim() },
                    singleLine = true,
                    textStyle = TextStyle(fontSize = 15.sp, color = ColorTokens.TextPrimary, fontFeatureSettings = "tnum"),
                    cursorBrush = SolidColor(ColorTokens.TextPrimary),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii),
                    modifier = Modifier.fillMaxWidth()
                )
            }
            Spacer(Modifier.height(6.dp))
            Text(
                text = "${value.length} / 32",
                style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextTertiary),
                modifier = Modifier.align(Alignment.End)
            )
            Spacer(Modifier.height(12.dp))
            val ready = value.length == 32
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(48.dp)
                    .clip(RoundedCornerShape(14.dp))
                    .background(if (ready) ColorTokens.TextPrimary else ColorTokens.GlassControl)
                    .clickable(
                        interactionSource = remember { MutableInteractionSource() },
                        indication = null,
                        enabled = ready
                    ) {
                        onSave(value)
                        close.close()
                    },
                contentAlignment = Alignment.Center
            ) {
                Text(
                    text = "保存密钥",
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Medium,
                    color = if (ready) ColorTokens.OnInk else ColorTokens.TextTertiary
                )
            }
        }
    }
}

/**
 * 发现新版本：与密钥面板同一套弹出材质；支持跳过此版本。
 */
@Composable
fun RootUpdateOverlay(
    release: AppUpdater.Release,
    currentVersion: String,
    progress: Float?,
    onDownload: () -> Unit,
    onSkip: (() -> Unit)? = null,
    onDismiss: () -> Unit
) {
    val downloading = progress != null
    MorphOverlay(
        origin = null,
        onDismissed = onDismiss,
        containerModifier = Modifier
            .fillMaxWidth(0.86f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel.copy(alpha = 0.84f),
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        startCorner = 24.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.24f,
        dismissOnScrimTap = !downloading
    ) { close ->
        Column(modifier = Modifier.padding(22.dp)) {
            Text("发现新版本", style = ScnuType.Headline)
            Spacer(Modifier.height(4.dp))
            Text(
                text = "当前 $currentVersion · 最新 ${release.versionName}" + releaseSizeLabel(release.sizeBytes),
                style = ScnuType.Caption
            )
            if (release.notes.isNotBlank()) {
                Spacer(Modifier.height(14.dp))
                Text(
                    text = release.notes.trim(),
                    style = ScnuType.Subhead,
                    maxLines = 6,
                    overflow = TextOverflow.Ellipsis
                )
            }
            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                if (!downloading) {
                    SheetButton("稍后", filled = false, modifier = Modifier.weight(1f)) {
                        close.close()
                    }
                }
                SheetButton(
                    label = if (progress == null) "下载并安装" else "正在下载 ${(progress * 100).toInt()}%",
                    filled = true,
                    enabled = !downloading,
                    modifier = Modifier.weight(1f)
                ) {
                    onDownload()
                }
            }
            if (!downloading && onSkip != null) {
                Spacer(Modifier.height(10.dp))
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 36.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .clickable(
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null
                        ) {
                            onSkip()
                        },
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = "跳过此版本",
                        style = ScnuType.Caption.copy(color = ColorTokens.TextTertiary)
                    )
                }
            }
        }
    }
}

private fun releaseSizeLabel(bytes: Long): String =
    if (bytes <= 0L) "" else " · ${"%.1f".format(Locale.CHINA, bytes / 1024f / 1024f)} MB"

/**
 * 代理/VPN 拦截提示弹窗：校园教务与砺儒云请求失败且检测到代理开启时弹出。
 */
@Composable
fun RootProxyWarningOverlay(
    message: String,
    onRetry: (() -> Unit)?,
    onDismiss: () -> Unit
) {
    var shouldRetry by remember { mutableStateOf(false) }
    MorphOverlay(
        origin = null,
        onDismissed = {
            val retry = shouldRetry
            onDismiss()
            if (retry) onRetry?.invoke()
        },
        containerModifier = Modifier
            .fillMaxWidth(0.86f)
            .wrapContentHeight(),
        containerColor = ColorTokens.GlassPanel.copy(alpha = 0.88f),
        containerGlass = LocalGlassBackdrop.current,
        glassPanel = true,
        startCorner = 24.dp,
        endCorner = 24.dp,
        elevation = 20.dp,
        scrimAlpha = 0.24f
    ) { close ->
        Column(modifier = Modifier.padding(22.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    modifier = Modifier
                        .size(34.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(ColorTokens.GlassControl),
                    contentAlignment = Alignment.Center
                ) {
                    LinearGlyph(
                        glyph = Glyph.SHIELD,
                        tint = ColorTokens.UrgentAccent,
                        modifier = Modifier.size(18.dp)
                    )
                }
                Spacer(Modifier.width(12.dp))
                Text("请关闭代理后重试", style = ScnuType.Headline)
            }
            Spacer(Modifier.height(10.dp))
            Text(
                text = message,
                style = ScnuType.Subhead,
                color = ColorTokens.TextSecondary
            )
            Spacer(Modifier.height(20.dp))
            if (onRetry != null) {
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    SheetButton(label = "取消", filled = false, modifier = Modifier.weight(1f)) {
                        close.close()
                    }
                    SheetButton(label = "重试", filled = true, modifier = Modifier.weight(1f)) {
                        shouldRetry = true
                        close.close()
                    }
                }
            } else {
                SheetButton(label = "知道了", filled = true, modifier = Modifier.fillMaxWidth()) {
                    close.close()
                }
            }
        }
    }
}
