package com.azur.scnujw.ui

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.ui.graphics.graphicsLayer
import com.azur.scnujw.ui.theme.AppMotion
import androidx.compose.animation.core.spring
import androidx.compose.animation.expandIn
import androidx.compose.animation.shrinkOut
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.windowInsetsBottomHeight
import androidx.compose.ui.graphics.Brush
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import androidx.compose.runtime.CompositionLocalProvider
import com.azur.scnujw.ui.components.FloatingGlassNavBar
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.LocalGlassBackdrop
import com.azur.scnujw.ui.components.ambientBackground
import com.azur.scnujw.ui.components.ambientFill
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.CompositingStrategy
import com.azur.scnujw.ui.components.liquidGlassChip
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop
import com.azur.scnujw.ui.components.RootCourseDetailOverlay
import com.azur.scnujw.ui.components.RootExportOverlay
import com.azur.scnujw.ui.components.RootHubOverlay
import com.azur.scnujw.ui.components.RootSemesterCalibratorOverlay
import com.azur.scnujw.ui.components.RootTab
import com.azur.scnujw.ui.components.RootTabHost
import com.azur.scnujw.ui.components.RootTermPickerOverlay
import com.azur.scnujw.ui.components.RootTokenInputOverlay
import com.azur.scnujw.ui.components.RootWeekPickerOverlay
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.launch
import com.azur.scnujw.ui.screens.HubCard
import com.azur.scnujw.ui.screens.HubScreen
import com.azur.scnujw.ui.screens.HubService
import com.azur.scnujw.ui.screens.AcademicData
import com.azur.scnujw.ui.screens.isUnseen
import com.azur.scnujw.ui.components.RootMessagesOverlay
import com.azur.scnujw.ui.components.RootMessageDetailOverlay
import com.azur.scnujw.ui.components.RootFilteredDetailOverlay
import com.azur.scnujw.ui.components.RootEvaluationFormOverlay
import com.azur.scnujw.ui.components.RootEvaluationOverlay
import com.azur.scnujw.ui.components.RootEvalSubmitConfirmOverlay
import com.azur.scnujw.ui.components.RootCertificateOverlay
import com.azur.scnujw.ui.components.RootTextbookOverlay
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import com.azur.scnujw.ui.screens.SettingsScreen
import com.azur.scnujw.ui.screens.TimetableScreen
import com.azur.scnujw.ui.screens.courseToneKey
import com.azur.scnujw.ui.theme.ColorTokens
import kotlinx.coroutines.delay
import java.text.SimpleDateFormat
import java.time.LocalDate
import java.util.Date
import java.util.Locale

private data class CourseDetailTarget(val course: Course, val origin: Rect?)
private data class MessageDetailTarget(val message: com.azur.scnujw.data.local.JwxtMessage, val origin: Rect?)
private data class FilteredDetailTarget(val course: com.azur.scnujw.data.local.FilteredCourse, val origin: Rect?)
/** origin 为读取函数：卡片位置以收回那一刻为准，不用点击时的旧值。 */
private data class HubExpandTarget(val card: HubCard, val origin: () -> Rect)

private val SyncTimeFormat = SimpleDateFormat("MM-dd HH:mm", Locale.CHINA)

/**
 * @param onLogout 退出登录：由 SessionHost 先播放主界面下沉动画，播完再真正清空会话。
 */
@Composable
fun ScnuRoot(
    viewModel: ScnuViewModel,
    onLogout: () -> Unit = viewModel::logout,
    /** 由登录页切入时为 true：课表顶栏与网格从 16dp 下方错峰上移入场。冷启动已登录为 false，直接静止显示。 */
    playEntrance: Boolean = false,
    entranceReady: Boolean = true
) {
    var currentTab by remember { mutableStateOf(RootTab.TIMETABLE) }
    val settings by viewModel.settings.collectAsState()
    val thisWeek = remember(settings.semesterStartEpochDay) {
        SemesterMath.weekOf(settings.semesterStartEpochDay)
    }
    val daysUntilStart = remember(settings.semesterStartEpochDay) {
        SemesterMath.daysUntilStart(settings.semesterStartEpochDay)
    }

    val termCourses by viewModel.termCourses.collectAsState()
    val grades by viewModel.grades.collectAsState()
    val exams by viewModel.exams.collectAsState()
    val selectedTerm by viewModel.selectedTerm.collectAsState()
    val terms by viewModel.terms.collectAsState()
    val assignments by viewModel.assignments.collectAsState()
    val quizzes by viewModel.quizzes.collectAsState()
    val announcements by viewModel.announcements.collectAsState()
    val files by viewModel.files.collectAsState()
    val downloadStates by viewModel.downloadStates.collectAsState()
    val moodleToken by viewModel.moodleToken.collectAsState()
    val studentName by viewModel.studentName.collectAsState()
    val session by viewModel.session.collectAsState()
    val busy by viewModel.busy.collectAsState()
    val message by viewModel.message.collectAsState()
    val termLoading by viewModel.termLoading.collectAsState()
    val academicOverview by viewModel.academicOverview.collectAsState()
    val curriculumNodes by viewModel.curriculumNodes.collectAsState()
    val curriculumCourses by viewModel.curriculumCourses.collectAsState()
    val academicLoading by viewModel.academicLoading.collectAsState()
    val secondClass by viewModel.secondClassGrades.collectAsState()
    val messages by viewModel.messages.collectAsState()
    val evaluation by viewModel.evaluation.collectAsState()
    val hubLoading by viewModel.hubLoading.collectAsState()
    val hubErrors by viewModel.hubErrors.collectAsState()
    val syncFailureSummary by viewModel.syncFailureSummary.collectAsState()
    val gradeDetails by viewModel.gradeDetails.collectAsState()
    val gradeDetailLoading by viewModel.gradeDetailLoading.collectAsState()
    val gradeDetailErrors by viewModel.gradeDetailErrors.collectAsState()
    val certificate by viewModel.certificate.collectAsState()
    val certificatePreviews by viewModel.certificatePreviews.collectAsState()
    val certificateDownloads by viewModel.certificateDownloads.collectAsState()
    val textbooks by viewModel.textbooks.collectAsState()
    val textbookLoading by viewModel.textbookLoading.collectAsState()
    val textbookError by viewModel.textbookError.collectAsState()
    val academic = remember(academicOverview, curriculumNodes, curriculumCourses) {
        AcademicData(academicOverview, curriculumNodes, curriculumCourses)
    }
    val filteredCourses by viewModel.filteredCourses.collectAsState()
    val hasUnseenMessages = remember(messages, filteredCourses) {
        messages.any { it.isUnseen() } || filteredCourses.any { it.isUnseen() }
    }
    val evaluationForm by viewModel.evaluationForm.collectAsState()

    // 应用内更新：状态由冷启动检查 / 设置页手动检查驱动，弹层在 MainActivity 层显示
    val update by viewModel.update.collectAsState()
    val updateLabel = when (val state = update) {
        is UpdateState.Checking -> "正在检查"
        is UpdateState.Downloading -> "正在下载 ${(state.progress * 100).toInt()}%"
        else -> "v${viewModel.appVersion}"
    }

    // 评价表全屏页从课程行原位展开；行位置在点击时记下
    var evalFormOrigin by remember { mutableStateOf<Rect?>(null) }
    val exportLauncher = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/calendar")) { uri ->
        if (uri != null) viewModel.exportTimetable(uri)
    }
    val pdfLauncher = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/pdf")) { uri ->
        if (uri != null) viewModel.exportTimetablePdf(uri)
    }

    var detail by remember { mutableStateOf<CourseDetailTarget?>(null) }
    // 浮层是否已完全盖住来源元素：只有盖住期间才隐藏来源，收回进入交接区时来源立即恢复
    var detailCovering by remember { mutableStateOf(false) }
    var expanded by remember { mutableStateOf<HubExpandTarget?>(null) }
    var hubCovering by remember { mutableStateOf(false) }
    var termPickerOrigin by remember { mutableStateOf<Rect?>(null) }
    var termPickerOpen by remember { mutableStateOf(false) }
    var calibratorOpen by remember { mutableStateOf(false) }
    var exportPanelOpen by remember { mutableStateOf(false) }
    var tokenInputOpen by remember { mutableStateOf(false) }
    var weekPickerOrigin by remember { mutableStateOf<Rect?>(null) }
    var weekPickerOpen by remember { mutableStateOf(false) }
    var messagesOrigin by remember { mutableStateOf<Rect?>(null) }
    var messagesOpen by remember { mutableStateOf(false) }
    var messageDetail by remember { mutableStateOf<MessageDetailTarget?>(null) }
    var filteredDetail by remember { mutableStateOf<FilteredDetailTarget?>(null) }
    // 电子证明：原生页面，可从功能页 Bento 磁贴或成绩 / 学业顶栏胶囊原位形变展开；打开时拉取（已有结果不重复请求）
    var certificateOrigin by remember { mutableStateOf<Rect?>(null) }
    var certificateLiveOrigin by remember { mutableStateOf<(() -> Rect)?>(null) }
    var certificateOpen by remember { mutableStateOf(false) }
    var certificateFromBento by remember { mutableStateOf(false) }
    var certificateCovering by remember { mutableStateOf(false) }
    val openCertificateFromChip: (Rect) -> Unit = { rect ->
        if (!certificateOpen) {
            certificateOrigin = rect
            certificateLiveOrigin = null
            certificateFromBento = false
            certificateCovering = false
            certificateOpen = true
            viewModel.refreshCertificate()
        }
    }
    val openCertificateFromBento: (() -> Rect) -> Unit = { getRect ->
        if (!certificateOpen) {
            certificateOrigin = getRect()
            certificateLiveOrigin = getRect
            certificateFromBento = true
            certificateCovering = false
            certificateOpen = true
            viewModel.refreshCertificate()
        }
    }
    // 教学评价与教材信息：从功能页「教务服务」Bento 磁贴原位形变展开
    var evaluationOrigin by remember { mutableStateOf<(() -> Rect)?>(null) }
    var evaluationCovering by remember { mutableStateOf(false) }
    val openEvaluation: (() -> Rect) -> Unit = { getRect ->
        if (evaluationOrigin == null) {
            evaluationCovering = false
            evaluationOrigin = getRect
            if (evaluation.courses.isEmpty() && !evaluation.loading) viewModel.evaluationVm.refresh()
        }
    }
    var textbookOrigin by remember { mutableStateOf<(() -> Rect)?>(null) }
    var textbookCovering by remember { mutableStateOf(false) }
    val openTextbooks: (() -> Rect) -> Unit = { getRect ->
        if (textbookOrigin == null) {
            textbookCovering = false
            textbookOrigin = getRect
            viewModel.refreshTextbooks(force = false, silent = true)
        }
    }
    val hiddenService = when {
        evaluationCovering -> HubService.EVALUATION
        textbookCovering -> HubService.TEXTBOOKS
        certificateCovering && certificateFromBento -> HubService.CERTIFICATE
        else -> null
    }
    val scope = rememberCoroutineScope()
    // 课表入场进度放在根级：切标签页离开再回来不重播。写法同登录页错峰入场（延迟 60 + 60·i ms，只做位移）
    val entrance = remember { List(2) { Animatable(if (playEntrance) 0f else 1f) } }
    LaunchedEffect(entranceReady) {
        if (entranceReady && entrance[0].value < 1f) {
            entrance.forEachIndexed { i, a ->
                launch {
                    delay(60L + 60L * i)
                    a.animateTo(1f, AppMotion.spatialTransition())
                }
            }
        }
    }
    // 全屏浮层形变进度：提升到根级，底栏与底部渐隐取最大值同步位移
    val hubProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val messagesProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val evaluationProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val textbookProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val certificateProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val navInsets = WindowInsets.navigationBars
    val glassBackdrop = rememberLayerBackdrop()
    val ambientBackdrop = rememberLayerBackdrop()

    val studentId = (session as? SessionState.LoggedIn)?.studentId.orEmpty()
    val startDate = LocalDate.ofEpochDay(settings.semesterStartEpochDay)
    val thisTerm = viewModel.currentTerm

    // 周数上限：取课表中出现的最大周次，至少 20 周
    val maxWeek = remember(termCourses) {
        val highest = (SemesterMath.MAX_WEEK downTo 1).firstOrNull { week ->
            termCourses.any { WeekParser.includes(it.weekMask, week) }
        } ?: 0
        maxOf(20, highest)
    }
    val pagerState = rememberPagerState(
        initialPage = (thisWeek - 1).coerceIn(0, SemesterMath.MAX_WEEK - 1)
    ) { maxOf(maxWeek, thisWeek).coerceAtMost(SemesterMath.MAX_WEEK) }
    LaunchedEffect(thisWeek) {
        pagerState.scrollToPage((thisWeek - 1).coerceIn(0, pagerState.pageCount - 1))
    }

    // 同学期内课程稳定分配 8 色，避免哈希撞色
    val toneIndex = remember(termCourses) {
        termCourses.map(::courseToneKey).distinct().sorted()
            .withIndex()
            .associate { it.value to it.index }
    }

    // 非课表页按返回先回到课表页（浮层自身的返回优先级更高，后注册先响应）
    BackHandler(enabled = currentTab != RootTab.TIMETABLE) {
        currentTab = RootTab.TIMETABLE
    }

    val openTermPicker: (Rect) -> Unit = { rect ->
        termPickerOrigin = rect
        termPickerOpen = true
    }

    // 浮层铺满整个窗口（含状态栏），只有标签页内容让出状态栏：全屏形变的遮罩与容器一起覆盖、一起收回
    CompositionLocalProvider(LocalAmbientBackdrop provides ambientBackdrop) {
    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(ColorTokens.CanvasBg)
    ) {
        // 环境光背景源：铺满整窗、静止不动，只录环境光。页面内的玻璃（卡片堆、书签）和功能页形变浮层都从这里取，
        // 二者采样同一画面。它被标签页盖住，不直接可见；功能页自己的背景画同一份环境光，静止时像素对齐
        Box(
            Modifier
                .fillMaxSize()
                .layerBackdrop(ambientBackdrop)
                .ambientBackground()
        )
        // 标签页内容同时录入玻璃背景源，底栏等悬浮玻璃从这里取背后的画面。
        // 页面背景由容器铺满整页（含状态栏区域），功能页的环境光背景也在这里画，状态栏下方不再有接缝
        // 标签页与功能页形变浮层一起录入玻璃背景源：弹出面板（学期选择等）无论从页面还是全屏浮层里打开，都模糊身后真实的画面
        Box(Modifier.fillMaxSize().layerBackdrop(glassBackdrop)) {
        RootTabHost(
            selected = currentTab,
            modifier = Modifier.fillMaxSize(),
            // 三个标签页统一铺环境光，相对屏幕固定（反向抵消切页位移），与根级环境光源对齐，切页途中玻璃不错位
            pageBackground = { _, shift -> ambientBackground(shift) }
        ) { tab ->
            when (tab) {
                RootTab.TIMETABLE -> TimetableScreen(
                    pagerState = pagerState,
                    thisWeek = thisWeek,
                    semesterStart = startDate,
                    termLabel = thisTerm.shortLabel,
                    daysUntilStart = daysUntilStart,
                    courses = termCourses,
                    toneIndex = toneIndex,
                    hideFreeDays = settings.hideFreeDays,
                    entranceOffset = { i -> 1f - entrance[i].value },
                    hiddenCourseId = if (detailCovering) detail?.course?.id else null,
                    showRailHint = !settings.railHintSeen,
                    onRailHintConsumed = viewModel::markRailHintSeen,
                    onOpenCourseDetail = { course, rect ->
                        if (detail == null) {
                            detailCovering = false
                            detail = CourseDetailTarget(course, rect)
                        }
                    },
                    onOpenWeekPicker = { rect ->
                        weekPickerOrigin = rect
                        weekPickerOpen = true
                    },
                    hasUnseenMessages = hasUnseenMessages,
                    onOpenMessages = { rect ->
                        if (!messagesOpen) {
                            messagesOrigin = rect
                            messagesOpen = true
                            viewModel.refreshFiltered()
                        }
                    }
                )

                RootTab.HUB -> HubScreen(
                    grades = grades,
                    exams = exams,
                    term = selectedTerm,
                    assignments = assignments,
                    files = files,
                    announcements = announcements,
                    quizzes = quizzes,
                    onExpand = { card, rect ->
                        if (expanded == null) {
                            hubCovering = false
                            expanded = HubExpandTarget(card, rect)
                        }
                    },
                    hiddenCard = if (hubCovering) expanded?.card else null,
                    hiddenService = hiddenService,
                    onRequestTermPicker = openTermPicker,
                    onOpenEvaluation = openEvaluation,
                    onOpenTextbooks = openTextbooks,
                    onOpenCertificate = openCertificateFromBento,
                    academic = academic,
                    evaluation = evaluation,
                    textbooks = textbooks,
                    textbookLoading = textbookLoading,
                    certificate = certificate,
                    loading = hubLoading,
                    errors = hubErrors,
                    onRetry = viewModel::retryHub
                )

                RootTab.SETTINGS -> SettingsScreen(
                    studentName = studentName,
                    studentId = studentId,
                    termLabel = thisTerm.label,
                    hideFreeDays = settings.hideFreeDays,
                    onHideFreeDaysChange = viewModel::setHideFreeDays,
                    notifyGrades = settings.notifyGrades,
                    onNotifyGradesChange = viewModel::setNotifyGrades,
                    notifyExams = settings.notifyExams,
                    onNotifyExamsChange = viewModel::setNotifyExams,
                    notifyMoodle = settings.notifyAssignments && settings.notifyAnnouncements,
                    onNotifyMoodleChange = viewModel::setNotifyMoodle,
                    notifyMessages = settings.notifyMessages,
                    onNotifyMessagesChange = viewModel::setNotifyMessages,
                    onExportTimetable = { exportPanelOpen = true },
                    termStartLabel = buildString {
                        append("${startDate.monthValue}月${startDate.dayOfMonth}日")
                        if (daysUntilStart > 0) append(" · 未开学")
                    },
                    onOpenDateCalibrator = { calibratorOpen = true },
                    syncing = busy != null,
                    lastSyncLabel = if (settings.lastSyncAt > 0L) {
                        "上次同步 ${SyncTimeFormat.format(Date(settings.lastSyncAt))}"
                    } else {
                        "尚未同步"
                    },
                    onSyncNow = viewModel::refreshAll,
                    syncFailure = syncFailureSummary,
                    onLogout = onLogout,
                    updateLabel = updateLabel,
                    onCheckUpdate = { viewModel.checkUpdate(manual = true) }
                )
            }
        }

        // 功能页卡片形变浮层：画在底栏与渐隐之下，卡片被底栏遮住的部分在形变全程保持被遮住，收回末帧与静止态一致
        expanded?.let { target ->
            RootHubOverlay(
                card = target.card,
                origin = target.origin,
                progress = hubProgress,
                term = selectedTerm,
                onRequestTermPicker = openTermPicker,
                grades = grades,
                exams = exams,
                assignments = assignments,
                files = files,
                announcements = announcements,
                quizzes = quizzes,
                downloadStates = downloadStates,
                onDownload = viewModel::download,
                onCoverChange = { hubCovering = it },
                onDismiss = {
                    hubCovering = false
                    expanded = null
                },
                academic = academic,
                academicLoading = academicLoading,
                onRefreshAcademic = { viewModel.refreshAcademic() },
                secondClass = secondClass,
                onOpenCertificate = openCertificateFromChip,
                loading = hubLoading,
                errors = hubErrors,
                onRetry = viewModel::retryHub,
                gradeDetails = gradeDetails,
                gradeDetailLoading = gradeDetailLoading,
                gradeDetailErrors = gradeDetailErrors,
                onLoadGradeDetail = viewModel::loadGradeDetail
            )
        }

        // 教学评价全屏页：从功能页「教务服务」Bento 磁贴原位形变展开
        evaluationOrigin?.let { originFn ->
            RootEvaluationOverlay(
                origin = originFn,
                progress = evaluationProgress,
                state = evaluation,
                onOpenCourse = { course, rect ->
                    if (evaluationForm == null) {
                        evalFormOrigin = rect
                        viewModel.evaluationVm.open(course)
                    }
                },
                onRefresh = viewModel.evaluationVm::refresh,
                onCoverChange = { evaluationCovering = it },
                onDismiss = {
                    evaluationCovering = false
                    evaluationOrigin = null
                }
            )
        }

        // 教材信息全屏页（只读）：从功能页「教务服务」Bento 磁贴原位形变展开
        textbookOrigin?.let { originFn ->
            RootTextbookOverlay(
                origin = originFn,
                progress = textbookProgress,
                term = selectedTerm,
                textbooks = textbooks,
                loading = textbookLoading,
                error = textbookError,
                onRequestTermPicker = openTermPicker,
                onRefresh = { viewModel.refreshTextbooks(force = true, silent = false) },
                onCoverChange = { textbookCovering = it },
                onDismiss = {
                    textbookCovering = false
                    textbookOrigin = null
                }
            )
        }

        // 消息全屏页：与功能页全屏同层（底栏与渐隐之下），详情面板从这里的行原位展开
        if (messagesOpen) {
            RootMessagesOverlay(
                origin = messagesOrigin,
                progress = messagesProgress,
                messages = messages,
                onOpenMessage = { message, rect ->
                    if (messageDetail == null) {
                        viewModel.markMessageSeen(message.id)
                        messageDetail = MessageDetailTarget(message, rect)
                    }
                },
                onMarkAllSeen = viewModel::markAllMessagesSeen,
                onDismiss = { messagesOpen = false },
                filtered = filteredCourses,
                onOpenFiltered = { course, rect ->
                    if (filteredDetail == null) {
                        viewModel.markFilteredSeen(course.id)
                        filteredDetail = FilteredDetailTarget(course, rect)
                    }
                }
            )
        }

        // 评价表全屏页：盖在评教全屏页之上，收回落回课程行
        evaluationForm?.let { formState ->
            RootEvaluationFormOverlay(
                state = formState,
                origin = evalFormOrigin,
                onScore = viewModel.evaluationVm::setScore,
                onToggleAll = viewModel.evaluationVm::toggleAll,
                onComment = viewModel.evaluationVm::setComment,
                onSave = viewModel.evaluationVm::save,
                onSubmit = viewModel.evaluationVm::requestSubmit,
                onReload = viewModel.evaluationVm::reload,
                onDismiss = viewModel.evaluationVm::closeForm
            )
        }

        // 电子证明全屏页：可盖在功能页或成绩 / 学业全屏页之上，收回落回来源磁贴或顶栏胶囊
        if (certificateOpen) {
            RootCertificateOverlay(
                origin = certificateOrigin,
                liveOrigin = certificateLiveOrigin,
                fromBento = certificateFromBento,
                onCoverChange = { certificateCovering = it },
                state = certificate,
                previews = certificatePreviews,
                downloads = certificateDownloads,
                onRefresh = { viewModel.refreshCertificate(force = true) },
                onLoadPreview = viewModel::loadCertificatePreview,
                onDownloadRecord = viewModel::downloadCertificateRecord,
                onDismiss = {
                    certificateCovering = false
                    certificateOpen = false
                },
                progress = certificateProgress,
                startCorner = if (certificateFromBento) 22.dp else 16.dp
            )
        }
        }

        // 底部渐隐：内容滚过悬浮导航栏时渐隐到环境光，不直接撞上胶囊；不拦截触摸。
        // 原样铺出该位置的环境光，再用纵向遮罩控制不透明度（上缘 0 → 96dp 处 0.94，其下保持），与页面背景无色差。
        // 功能页卡片展开时随形变进度整体下滑退出，收回时同步归位（只在绘制阶段读取进度）。
        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .graphicsLayer {
                    val p = maxOf(
                        hubProgress.value,
                        messagesProgress.value,
                        evaluationProgress.value,
                        textbookProgress.value,
                        certificateProgress.value
                    )
                    translationY = p * size.height
                    compositingStrategy = CompositingStrategy.Offscreen
                }
                .drawWithContent {
                    drawContent()
                    drawRect(
                        brush = Brush.verticalGradient(
                            colors = listOf(Color.Transparent, Color.Black.copy(alpha = 0.94f)),
                            startY = 0f,
                            endY = 96.dp.toPx()
                        ),
                        blendMode = BlendMode.DstIn
                    )
                }
        ) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(96.dp)
                    .ambientFill(ambientBackdrop)
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .windowInsetsBottomHeight(WindowInsets.navigationBars)
                    .ambientFill(ambientBackdrop)
            )
        }

        CompositionLocalProvider(LocalGlassBackdrop provides glassBackdrop) {
            FloatingGlassNavBar(
                selectedTab = currentTab,
                onSelectTab = { currentTab = it },
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .navigationBarsPadding()
                    .padding(bottom = 18.dp)
                    .graphicsLayer {
                        val p = maxOf(
                            hubProgress.value,
                            messagesProgress.value,
                            evaluationProgress.value,
                            textbookProgress.value,
                            certificateProgress.value
                        )
                        translationY = p *
                            (size.height + 18.dp.toPx() + navInsets.getBottom(this))
                    }
            )
        }

        // 弹出面板取根级玻璃背景源做毛玻璃
        CompositionLocalProvider(LocalGlassBackdrop provides glassBackdrop) {
        detail?.let { target ->
            RootCourseDetailOverlay(
                course = target.course,
                origin = target.origin,
                toneIndex = toneIndex[courseToneKey(target.course)] ?: 0,
                assignments = assignments,
                onCoverChange = { detailCovering = it },
                onDismiss = {
                    detailCovering = false
                    detail = null
                }
            )
        }

        messageDetail?.let { target ->
            RootMessageDetailOverlay(
                message = target.message,
                origin = target.origin,
                onDismiss = { messageDetail = null }
            )
        }

        if (evaluationForm?.confirmSubmit == true) {
            RootEvalSubmitConfirmOverlay(
                onConfirm = viewModel.evaluationVm::confirmSubmit,
                onDismiss = viewModel.evaluationVm::dismissConfirm
            )
        }

        filteredDetail?.let { target ->
            RootFilteredDetailOverlay(
                course = target.course,
                origin = target.origin,
                onDismiss = { filteredDetail = null }
            )
        }

        if (termPickerOpen) {
            RootTermPickerOverlay(
                terms = terms,
                current = selectedTerm,
                thisTerm = thisTerm,
                origin = termPickerOrigin,
                onSelect = viewModel::selectTerm,
                onDismiss = { termPickerOpen = false }
            )
        }

        if (weekPickerOpen) {
            RootWeekPickerOverlay(
                weekCount = pagerState.pageCount,
                current = pagerState.currentPage + 1,
                thisWeek = thisWeek,
                origin = weekPickerOrigin,
                onSelect = { week ->
                    scope.launch {
                        pagerState.animateScrollToPage(
                            (week - 1).coerceIn(0, pagerState.pageCount - 1),
                            animationSpec = AppMotion.spatialTransition()
                        )
                    }
                },
                onDismiss = { weekPickerOpen = false }
            )
        }

        if (calibratorOpen) {
            RootSemesterCalibratorOverlay(
                startDate = startDate,
                custom = settings.semesterStartCustom,
                onPick = { date -> viewModel.setSemesterStart(date.toEpochDay()) },
                onReset = viewModel::resetSemesterStart,
                onDismiss = { calibratorOpen = false }
            )
        }

        if (exportPanelOpen) {
            RootExportOverlay(
                canExportCalendar = termCourses.isNotEmpty(),
                onExportCalendar = { exportLauncher.launch(viewModel.icsFileName()) },
                onExportPdf = { pdfLauncher.launch(viewModel.pdfFileName()) },
                onDismiss = { exportPanelOpen = false }
            )
        }

        if (tokenInputOpen) {
            RootTokenInputOverlay(
                bound = moodleToken.isNotBlank(),
                onSave = viewModel::saveMoodleTokenManually,
                onDismiss = { tokenInputOpen = false }
            )
        }
        }

        // 顶部状态胶囊：同步中 / 学期查询中（胶囊从中心生长，无淡入淡出）
        val inHub = expanded != null || evaluationOrigin != null || textbookOrigin != null || certificateOpen || currentTab == RootTab.HUB
        val status = busy?.takeUnless { inHub && it.contains("同步") }
            ?: if (!inHub && termLoading) "正在查询 ${selectedTerm.shortLabel}" else null
        var shownStatus by remember { mutableStateOf("") }
        if (status != null) shownStatus = status
        AnimatedVisibility(
            visible = status != null,
            enter = expandIn(spring(dampingRatio = 0.85f, stiffness = 420f), expandFrom = Alignment.Center),
            exit = shrinkOut(spring(dampingRatio = 1f, stiffness = 520f), shrinkTowards = Alignment.Center),
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(top = 8.dp)
                .clip(RoundedCornerShape(14.dp))
        ) {
            // 液态玻璃小胶囊：取标签页内容做折射，文字回到主色
            Text(
                text = shownStatus,
                fontSize = 12.sp,
                color = ColorTokens.TextPrimary,
                maxLines = 1,
                modifier = Modifier
                    .liquidGlassChip(glassBackdrop, RoundedCornerShape(14.dp), surfaceAlpha = 0.72f)
                    .padding(horizontal = 14.dp, vertical = 8.dp)
            )
        }

        // 结果提示：底栏上方，3.2 秒后自动收起
        var shownMessage by remember { mutableStateOf<String?>(null) }
        var lastMessage by remember { mutableStateOf("") }
        LaunchedEffect(message) {
            val text = message ?: return@LaunchedEffect
            shownMessage = text
            lastMessage = text
            delay(3200)
            shownMessage = null
            viewModel.clearMessage()
        }
        AnimatedVisibility(
            visible = shownMessage != null,
            enter = expandIn(spring(dampingRatio = 0.85f, stiffness = 420f), expandFrom = Alignment.Center),
            exit = shrinkOut(spring(dampingRatio = 1f, stiffness = 520f), shrinkTowards = Alignment.Center),
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(start = 24.dp, end = 24.dp, bottom = 90.dp)
                .clip(RoundedCornerShape(16.dp))
        ) {
            Text(
                text = shownMessage ?: lastMessage,
                fontSize = 13.sp,
                lineHeight = 18.sp,
                color = ColorTokens.TextPrimary,
                modifier = Modifier
                    .liquidGlassChip(glassBackdrop, RoundedCornerShape(16.dp), surfaceAlpha = 0.72f)
                    .padding(horizontal = 16.dp, vertical = 11.dp)
            )
        }
    }
    }
}
