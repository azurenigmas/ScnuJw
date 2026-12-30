package com.azur.scnujw.ui

import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.windowInsetsBottomHeight
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.FilteredCourse
import com.azur.scnujw.data.local.JwxtMessage
import com.azur.scnujw.data.notification.ScnuNotifier
import com.azur.scnujw.ui.components.FloatingGlassNavBar
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.LocalGlassBackdrop
import com.azur.scnujw.ui.components.RootCertificateOverlay
import com.azur.scnujw.ui.components.RootCourseDetailOverlay
import com.azur.scnujw.ui.components.RootEvalDiscardConfirmOverlay
import com.azur.scnujw.ui.components.RootEvalSubmitConfirmOverlay
import com.azur.scnujw.ui.components.RootEvaluationFormOverlay
import com.azur.scnujw.ui.components.RootEvaluationOverlay
import com.azur.scnujw.ui.components.RootExportOverlay
import com.azur.scnujw.ui.components.RootFilteredDetailOverlay
import com.azur.scnujw.ui.components.RootHubOverlay
import com.azur.scnujw.ui.components.RootMessageDetailOverlay
import com.azur.scnujw.ui.components.RootMessagesOverlay
import com.azur.scnujw.ui.components.RootQrTokenScannerOverlay
import com.azur.scnujw.ui.components.RootSemesterCalibratorOverlay
import com.azur.scnujw.ui.components.RootTab
import com.azur.scnujw.ui.components.RootTabHost
import com.azur.scnujw.ui.components.RootTermPickerOverlay
import com.azur.scnujw.ui.components.RootTextbookOverlay
import com.azur.scnujw.ui.components.RootTokenInputOverlay
import com.azur.scnujw.ui.components.RootWeekPickerOverlay
import com.azur.scnujw.ui.components.ScannedQrResult
import com.azur.scnujw.ui.components.ambientBackground
import com.azur.scnujw.ui.components.ambientFill
import com.azur.scnujw.ui.components.liquidGlassChip
import com.azur.scnujw.ui.screens.AcademicData
import com.azur.scnujw.ui.screens.HubCard
import com.azur.scnujw.ui.screens.HubScreen
import com.azur.scnujw.ui.screens.HubService
import com.azur.scnujw.ui.screens.SettingsScreen
import com.azur.scnujw.ui.screens.TimetableScreen
import com.azur.scnujw.ui.screens.courseToneKey
import com.azur.scnujw.ui.screens.isUnseen
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

private data class CourseDetailTarget(val course: Course, val origin: Rect?)
private data class MessageDetailTarget(val message: JwxtMessage, val origin: Rect?)
private data class FilteredDetailTarget(val course: FilteredCourse, val origin: Rect?)
private data class HubExpandTarget(val card: HubCard, val origin: () -> Rect)

private val SyncTimeFormatter = DateTimeFormatter.ofPattern("MM-dd HH:mm", Locale.CHINA)

@Composable
fun ScnuRoot(
    viewModel: ScnuViewModel,
    onLogout: () -> Unit = viewModel::logout,
    playEntrance: Boolean = false,
    entranceReady: Boolean = true
) {
    val scope = rememberCoroutineScope()
    val haptic = LocalHapticFeedback.current

    var currentTabName by rememberSaveable { mutableStateOf(RootTab.TIMETABLE.name) }
    val currentTab = remember(currentTabName) {
        runCatching { RootTab.valueOf(currentTabName) }.getOrDefault(RootTab.TIMETABLE)
    }
    val selectTab: (RootTab) -> Unit = { currentTabName = it.name }

    val settings by viewModel.settings.collectAsStateWithLifecycle()
    val today by viewModel.todayDate.collectAsStateWithLifecycle()
    val thisTerm by viewModel.currentTermFlow.collectAsStateWithLifecycle()
    val thisWeek = remember(settings.semesterStartEpochDay, today) {
        SemesterMath.weekOf(settings.semesterStartEpochDay, today)
    }
    val daysUntilStart = remember(settings.semesterStartEpochDay, today) {
        SemesterMath.daysUntilStart(settings.semesterStartEpochDay, today)
    }

    val termCourses by viewModel.termCourses.collectAsStateWithLifecycle()
    val timetableTerm by viewModel.timetableTerm.collectAsStateWithLifecycle()
    val timetableLoading by viewModel.timetableLoading.collectAsStateWithLifecycle()
    val selectedTerm by viewModel.selectedTerm.collectAsStateWithLifecycle()
    val terms by viewModel.terms.collectAsStateWithLifecycle()

    val isCurrentTimetableTerm = timetableTerm == thisTerm
    val timetableStartEpochDay = remember(timetableTerm, thisTerm, settings.semesterStartEpochDay) {
        if (timetableTerm == thisTerm) settings.semesterStartEpochDay
        else viewModel.semesterStartFor(timetableTerm).first
    }
    val timetableStartDate = LocalDate.ofEpochDay(timetableStartEpochDay)
    val timetableThisWeek = remember(timetableTerm, thisTerm, timetableStartEpochDay, today) {
        if (timetableTerm == thisTerm) SemesterMath.weekOf(timetableStartEpochDay, today) else 1
    }
    val timetableDaysUntilStart = remember(timetableStartEpochDay, today) {
        SemesterMath.daysUntilStart(timetableStartEpochDay, today)
    }
    val busy by viewModel.busy.collectAsStateWithLifecycle()
    val message by viewModel.message.collectAsStateWithLifecycle()
    val termLoading by viewModel.termLoading.collectAsStateWithLifecycle()
    val deepLink by viewModel.deepLink.collectAsStateWithLifecycle()

    // 回到前台时检查跨午夜与 15 分钟陈旧自动刷新
    LifecycleResumeEffect(Unit) {
        viewModel.onForegroundResume()
        onPauseOrDispose { }
    }

    val exportLauncher = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/calendar")) { uri ->
        if (uri != null) viewModel.exportTimetable(uri)
    }
    val pdfLauncher = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/pdf")) { uri ->
        if (uri != null) viewModel.exportTimetablePdf(uri)
    }

    var detail by remember { mutableStateOf<CourseDetailTarget?>(null) }
    var detailCovering by remember { mutableStateOf(false) }

    var expandedCardName by rememberSaveable { mutableStateOf<String?>(null) }
    var expanded by remember { mutableStateOf<HubExpandTarget?>(null) }
    LaunchedEffect(expandedCardName) {
        val name = expandedCardName
        if (name != null && expanded?.card?.name != name) {
            runCatching { HubCard.valueOf(name) }.getOrNull()?.let { card ->
                expanded = HubExpandTarget(card) { Rect.Zero }
            }
        } else if (name == null && expanded != null) {
            expanded = null
        }
    }
    var hubCovering by remember { mutableStateOf(false) }

    var termPickerOrigin by remember { mutableStateOf<Rect?>(null) }
    var termPickerOpen by rememberSaveable { mutableStateOf(false) }
    var timetableTermPickerOrigin by remember { mutableStateOf<Rect?>(null) }
    var timetableTermPickerOpen by rememberSaveable { mutableStateOf(false) }
    var calibratorOpen by rememberSaveable { mutableStateOf(false) }
    var exportPanelOpen by rememberSaveable { mutableStateOf(false) }
    var tokenInputOpen by rememberSaveable { mutableStateOf(false) }
    var qrScannerOpen by rememberSaveable { mutableStateOf(false) }
    var weekPickerOrigin by remember { mutableStateOf<Rect?>(null) }
    var weekPickerOpen by rememberSaveable { mutableStateOf(false) }
    var messagesOrigin by remember { mutableStateOf<Rect?>(null) }
    var messagesOpen by rememberSaveable { mutableStateOf(false) }
    var messageDetail by remember { mutableStateOf<MessageDetailTarget?>(null) }
    var filteredDetail by remember { mutableStateOf<FilteredDetailTarget?>(null) }

    var certificateOrigin by remember { mutableStateOf<Rect?>(null) }
    var certificateLiveOrigin by remember { mutableStateOf<(() -> Rect)?>(null) }
    var certificateOpen by rememberSaveable { mutableStateOf(false) }
    var certificateFromBento by rememberSaveable { mutableStateOf(false) }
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

    var evaluationOrigin by remember { mutableStateOf<(() -> Rect)?>(null) }
    var evaluationCovering by remember { mutableStateOf(false) }
    val openEvaluation: (() -> Rect) -> Unit = { getRect ->
        if (evaluationOrigin == null) {
            evaluationCovering = false
            evaluationOrigin = getRect
            if (viewModel.evaluation.value.courses.isEmpty() && !viewModel.evaluation.value.loading) {
                viewModel.evaluationVm.refresh()
            }
        }
    }
    var evalFormOrigin by remember { mutableStateOf<Rect?>(null) }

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

    val hubProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val messagesProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val evaluationProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val textbookProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val certificateProgress = remember { Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold) }
    val navInsets = WindowInsets.navigationBars
    val glassBackdrop = rememberSafeLayerBackdrop()
    val ambientBackdrop = rememberSafeLayerBackdrop()

    val startDate = LocalDate.ofEpochDay(settings.semesterStartEpochDay)

    val maxWeek = remember(termCourses) {
        val highest = (SemesterMath.MAX_WEEK downTo 1).firstOrNull { week ->
            termCourses.any { WeekParser.includes(it.weekMask, week) }
        } ?: 0
        maxOf(20, highest)
    }
    val pagerState = rememberPagerState(
        initialPage = (timetableThisWeek - 1).coerceIn(0, SemesterMath.MAX_WEEK - 1)
    ) { maxOf(maxWeek, timetableThisWeek).coerceAtMost(SemesterMath.MAX_WEEK) }
    LaunchedEffect(timetableTerm, timetableThisWeek) {
        pagerState.scrollToPage((timetableThisWeek - 1).coerceIn(0, pagerState.pageCount - 1))
    }

    // 响应小组件 / 通知的深链跳转
    LaunchedEffect(deepLink) {
        val target = deepLink ?: return@LaunchedEffect
        when (target.tab) {
            ScnuNotifier.TARGET_TAB_HUB -> selectTab(RootTab.HUB)
            ScnuNotifier.TARGET_TAB_SETTINGS -> selectTab(RootTab.SETTINGS)
            ScnuNotifier.TARGET_TAB_TIMETABLE -> selectTab(RootTab.TIMETABLE)
        }
        target.week?.let { w ->
            pagerState.scrollToPage((w - 1).coerceIn(0, pagerState.pageCount - 1))
        }
        target.card?.let { cardName ->
            runCatching { HubCard.valueOf(cardName) }.getOrNull()?.let { card ->
                selectTab(RootTab.HUB)
                expandedCardName = card.name
                expanded = HubExpandTarget(card) { Rect.Zero }
            }
        }
        if (target.openMessages) {
            messagesOrigin = null
            messagesOpen = true
            viewModel.refreshFiltered()
        }
        viewModel.consumeDeepLink()
    }

    val toneIndex = remember(termCourses) {
        termCourses.map(::courseToneKey).distinct().sorted()
            .withIndex()
            .associate { it.value to it.index }
    }

    BackHandler(enabled = currentTab != RootTab.TIMETABLE) {
        selectTab(RootTab.TIMETABLE)
    }

    val openTermPicker: (Rect) -> Unit = { rect ->
        termPickerOrigin = rect
        termPickerOpen = true
    }

    val triggerManualRefresh: () -> Unit = {
        viewModel.refreshAll(silent = false) { ok ->
            if (ok) haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
        }
    }

    CompositionLocalProvider(LocalAmbientBackdrop provides ambientBackdrop) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(ColorTokens.CanvasBg)
        ) {
            Box(
                Modifier
                    .fillMaxSize()
                    .safeLayerBackdrop(ambientBackdrop)
                    .ambientBackground()
            )
            Box(Modifier.fillMaxSize().safeLayerBackdrop(glassBackdrop)) {
                RootTabHost(
                    selected = currentTab,
                    modifier = Modifier.fillMaxSize(),
                    pageBackground = { _, shift -> ambientBackground(shift) }
                ) { tab ->
                    when (tab) {
                        RootTab.TIMETABLE -> {
                            // 仅在课表页内订阅消息未读态，避免下载进度 / 成绩等变动引起整棵树重组
                            val messages by viewModel.messages.collectAsStateWithLifecycle()
                            val filteredCourses by viewModel.filteredCourses.collectAsStateWithLifecycle()
                            val hasUnseenMessages = remember(messages, filteredCourses) {
                                messages.any { it.isUnseen() } || filteredCourses.any { it.isUnseen() }
                            }
                            TimetableScreen(
                                pagerState = pagerState,
                                thisWeek = timetableThisWeek,
                                semesterStart = timetableStartDate,
                                today = today,
                                termLabel = timetableTerm.shortLabel,
                                isCurrentTerm = isCurrentTimetableTerm,
                                daysUntilStart = timetableDaysUntilStart,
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
                                onOpenTermPicker = { rect ->
                                    timetableTermPickerOrigin = rect
                                    timetableTermPickerOpen = true
                                },
                                hasUnseenMessages = hasUnseenMessages,
                                onOpenMessages = { rect ->
                                    if (!messagesOpen) {
                                        messagesOrigin = rect
                                        messagesOpen = true
                                        viewModel.refreshFiltered()
                                    }
                                },
                                isRefreshing = if (isCurrentTimetableTerm) {
                                    busy != null && busy?.contains("更新") != true
                                } else {
                                    timetableLoading
                                },
                                isTermLoading = timetableLoading,
                                onRefresh = {
                                    if (isCurrentTimetableTerm) {
                                        triggerManualRefresh()
                                    } else {
                                        viewModel.refreshTimetableTerm(timetableTerm, force = true, silent = false)
                                    }
                                }
                            )
                        }

                        RootTab.HUB -> {
                            val grades by viewModel.grades.collectAsStateWithLifecycle()
                            val exams by viewModel.exams.collectAsStateWithLifecycle()
                            val assignments by viewModel.assignments.collectAsStateWithLifecycle()
                            val quizzes by viewModel.quizzes.collectAsStateWithLifecycle()
                            val announcements by viewModel.announcements.collectAsStateWithLifecycle()
                            val files by viewModel.files.collectAsStateWithLifecycle()
                            val academicOverview by viewModel.academicOverview.collectAsStateWithLifecycle()
                            val curriculumNodes by viewModel.curriculumNodes.collectAsStateWithLifecycle()
                            val curriculumCourses by viewModel.curriculumCourses.collectAsStateWithLifecycle()
                            val evaluation by viewModel.evaluation.collectAsStateWithLifecycle()
                            val textbooks by viewModel.textbooks.collectAsStateWithLifecycle()
                            val textbookLoading by viewModel.textbookLoading.collectAsStateWithLifecycle()
                            val certificate by viewModel.certificate.collectAsStateWithLifecycle()
                            val hubLoading by viewModel.hubLoading.collectAsStateWithLifecycle()
                            val hubErrors by viewModel.hubErrors.collectAsStateWithLifecycle()
                            val academic = remember(academicOverview, curriculumNodes, curriculumCourses) {
                                AcademicData(academicOverview, curriculumNodes, curriculumCourses)
                            }
                            HubScreen(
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
                                        expandedCardName = card.name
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
                        }

                        RootTab.SETTINGS -> {
                            val studentName by viewModel.studentName.collectAsStateWithLifecycle()
                            val session by viewModel.session.collectAsStateWithLifecycle()
                            val moodleToken by viewModel.moodleToken.collectAsStateWithLifecycle()
                            val syncFailureSummary by viewModel.syncFailureSummary.collectAsStateWithLifecycle()
                            val update by viewModel.update.collectAsStateWithLifecycle()
                            val studentId = (session as? SessionState.LoggedIn)?.studentId.orEmpty()
                            val updateLabel = when (val state = update) {
                                is UpdateState.Checking -> "正在检查"
                                is UpdateState.Downloading -> "正在下载 ${(state.progress * 100).toInt()}%"
                                else -> "v${viewModel.appVersion}"
                            }
                            val lastSyncLabel = if (settings.lastSyncAt > 0L) {
                                "上次同步 " + SyncTimeFormatter.withZone(ZoneId.systemDefault())
                                    .format(Instant.ofEpochMilli(settings.lastSyncAt))
                            } else {
                                "尚未同步"
                            }
                            SettingsScreen(
                                studentName = studentName,
                                studentId = studentId,
                                termLabel = thisTerm.shortLabel,
                                themeMode = settings.themeMode,
                                onThemeModeChange = viewModel::setThemeMode,
                                moodleBound = moodleToken.isNotBlank(),
                                onOpenMoodleBind = { tokenInputOpen = true },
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
                                lastSyncLabel = lastSyncLabel,
                                lastBgSyncAt = settings.lastBgSyncAt,
                                lastBgSyncSummary = settings.lastBgSyncSummary,
                                authBrokenReason = settings.authBrokenReason,
                                onSyncNow = triggerManualRefresh,
                                syncFailure = syncFailureSummary,
                                onLogout = onLogout,
                                updateLabel = updateLabel,
                                onCheckUpdate = { viewModel.checkUpdate(manual = true) }
                            )
                        }
                    }
                }

                // 功能页全屏浮层：局部订阅 downloadStates 等高频流，隔离课表与我的页重组
                expanded?.let { target ->
                    val grades by viewModel.grades.collectAsStateWithLifecycle()
                    val exams by viewModel.exams.collectAsStateWithLifecycle()
                    val assignments by viewModel.assignments.collectAsStateWithLifecycle()
                    val quizzes by viewModel.quizzes.collectAsStateWithLifecycle()
                    val announcements by viewModel.announcements.collectAsStateWithLifecycle()
                    val files by viewModel.files.collectAsStateWithLifecycle()
                    val downloadStates by viewModel.downloadStates.collectAsStateWithLifecycle()
                    val academicOverview by viewModel.academicOverview.collectAsStateWithLifecycle()
                    val curriculumNodes by viewModel.curriculumNodes.collectAsStateWithLifecycle()
                    val curriculumCourses by viewModel.curriculumCourses.collectAsStateWithLifecycle()
                    val academicLoading by viewModel.academicLoading.collectAsStateWithLifecycle()
                    val secondClass by viewModel.secondClassGrades.collectAsStateWithLifecycle()
                    val hubLoading by viewModel.hubLoading.collectAsStateWithLifecycle()
                    val hubErrors by viewModel.hubErrors.collectAsStateWithLifecycle()
                    val gradeDetails by viewModel.gradeDetails.collectAsStateWithLifecycle()
                    val gradeDetailLoading by viewModel.gradeDetailLoading.collectAsStateWithLifecycle()
                    val gradeDetailErrors by viewModel.gradeDetailErrors.collectAsStateWithLifecycle()
                    val academic = remember(academicOverview, curriculumNodes, curriculumCourses) {
                        AcademicData(academicOverview, curriculumNodes, curriculumCourses)
                    }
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
                            expandedCardName = null
                            expanded = null
                        },
                        academic = academic,
                        academicLoading = academicLoading,
                        onRefreshAcademic = { viewModel.refreshAcademic() },
                        onRefreshHub = {
                            when (target.card) {
                                HubCard.ASSIGNMENTS, HubCard.FILES, HubCard.ANNOUNCEMENTS -> viewModel.refreshMoodleOnly()
                                HubCard.ACADEMIC -> viewModel.refreshAcademic()
                                HubCard.GRADES, HubCard.EXAMS -> viewModel.retryHub(target.card)
                            }
                        },
                        hubBusy = busy != null,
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

                evaluationOrigin?.let { originFn ->
                    val evaluation by viewModel.evaluation.collectAsStateWithLifecycle()
                    val evaluationForm by viewModel.evaluationForm.collectAsStateWithLifecycle()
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

                textbookOrigin?.let { originFn ->
                    val textbooks by viewModel.textbooks.collectAsStateWithLifecycle()
                    val textbookLoading by viewModel.textbookLoading.collectAsStateWithLifecycle()
                    val textbookError by viewModel.textbookError.collectAsStateWithLifecycle()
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

                if (messagesOpen) {
                    val messages by viewModel.messages.collectAsStateWithLifecycle()
                    val filteredCourses by viewModel.filteredCourses.collectAsStateWithLifecycle()
                    RootMessagesOverlay(
                        origin = messagesOrigin,
                        progress = messagesProgress,
                        messages = messages,
                        onOpenMessage = { msg, rect ->
                            if (messageDetail == null) {
                                viewModel.markMessageSeen(msg.id)
                                messageDetail = MessageDetailTarget(msg, rect)
                            }
                        },
                        onMarkAllSeen = viewModel::markAllMessagesSeen,
                        onDismiss = { messagesOpen = false },
                        thisTerm = thisTerm,
                        filtered = filteredCourses,
                        onOpenFiltered = { course, rect ->
                            if (filteredDetail == null) {
                                viewModel.markFilteredSeen(course.id)
                                filteredDetail = FilteredDetailTarget(course, rect)
                            }
                        }
                    )
                }

                val evaluationForm by viewModel.evaluationForm.collectAsStateWithLifecycle()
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
                        onBackDirty = viewModel.evaluationVm::requestDiscardConfirm,
                        onDismiss = viewModel.evaluationVm::closeForm
                    )
                }

                if (certificateOpen) {
                    val certificate by viewModel.certificate.collectAsStateWithLifecycle()
                    val certificatePreviews by viewModel.certificatePreviews.collectAsStateWithLifecycle()
                    val certificateDownloads by viewModel.certificateDownloads.collectAsStateWithLifecycle()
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
                    onSelectTab = selectTab,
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
                            translationY = p * (size.height + 18.dp.toPx() + navInsets.getBottom(this))
                        }
                )
            }

            CompositionLocalProvider(LocalGlassBackdrop provides glassBackdrop) {
                detail?.let { target ->
                    val assignments by viewModel.assignments.collectAsStateWithLifecycle()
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

                val evalForm by viewModel.evaluationForm.collectAsStateWithLifecycle()
                if (evalForm?.confirmSubmit == true) {
                    RootEvalSubmitConfirmOverlay(
                        onConfirm = viewModel.evaluationVm::confirmSubmit,
                        onDismiss = viewModel.evaluationVm::dismissConfirm
                    )
                }
                if (evalForm?.confirmDiscard == true) {
                    RootEvalDiscardConfirmOverlay(
                        onSaveDraft = {
                            viewModel.evaluationVm.saveAndClose {
                                viewModel.evaluationVm.closeForm()
                            }
                        },
                        onDiscard = {
                            viewModel.evaluationVm.dismissDiscardConfirm()
                            viewModel.evaluationVm.closeForm()
                        },
                        onDismiss = viewModel.evaluationVm::dismissDiscardConfirm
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

                if (timetableTermPickerOpen) {
                    RootTermPickerOverlay(
                        terms = terms,
                        current = timetableTerm,
                        thisTerm = thisTerm,
                        origin = timetableTermPickerOrigin,
                        onSelect = viewModel::selectTimetableTerm,
                        onDismiss = { timetableTermPickerOpen = false }
                    )
                }

                if (weekPickerOpen) {
                    RootWeekPickerOverlay(
                        weekCount = pagerState.pageCount,
                        current = pagerState.currentPage + 1,
                        thisWeek = timetableThisWeek,
                        origin = weekPickerOrigin,
                        onSelect = { week ->
                            haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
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
                    val moodleToken by viewModel.moodleToken.collectAsStateWithLifecycle()
                    RootTokenInputOverlay(
                        bound = moodleToken.isNotBlank(),
                        tokenValue = moodleToken,
                        onAutoBind = { viewModel.resetMoodleToken() },
                        onScanPairDesktop = {
                            tokenInputOpen = false
                            qrScannerOpen = true
                        },
                        onSave = viewModel::saveMoodleTokenManually,
                        onDismiss = { tokenInputOpen = false }
                    )
                }
            }

            if (qrScannerOpen) {
                RootQrTokenScannerOverlay(
                    pairDesktopMode = true,
                    onScanned = { result ->
                        qrScannerOpen = false
                        when (result) {
                            is ScannedQrResult.PairDesktop -> {
                                viewModel.pairDesktopWithQr(result.rawUri) { ok, _ ->
                                    if (ok) {
                                        haptic.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                    }
                                }
                            }
                            is ScannedQrResult.RawToken -> {
                                viewModel.saveMoodleTokenManually(result.token)
                            }
                        }
                    },
                    onDismiss = { qrScannerOpen = false }
                )
            }

            val inHub = expanded != null || evaluationOrigin != null || textbookOrigin != null || certificateOpen || currentTab == RootTab.HUB
            val status = busy?.takeUnless { inHub && it.contains("同步") }
                ?: if (!inHub && termLoading) "正在查询 ${selectedTerm.shortLabel}" else null
            var shownStatus by remember { mutableStateOf("") }
            LaunchedEffect(status) {
                if (status != null) shownStatus = status
            }
            AnimatedVisibility(
                visible = status != null,
                enter = expandIn(AppMotion.chipEnter(), expandFrom = Alignment.Center),
                exit = shrinkOut(AppMotion.chipExit(), shrinkTowards = Alignment.Center),
                modifier = Modifier
                    .align(Alignment.TopCenter)
                    .statusBarsPadding()
                    .padding(top = 8.dp)
                    .clip(RoundedCornerShape(14.dp))
            ) {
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
                enter = expandIn(AppMotion.chipEnter(), expandFrom = Alignment.Center),
                exit = shrinkOut(AppMotion.chipExit(), shrinkTowards = Alignment.Center),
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
