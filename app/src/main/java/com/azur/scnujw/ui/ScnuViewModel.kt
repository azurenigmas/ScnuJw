package com.azur.scnujw.ui

import android.net.Uri
import androidx.core.app.NotificationManagerCompat
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.AppThemeMode
import com.azur.scnujw.data.MoodleSection
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.SyncModule
import com.azur.scnujw.data.SyncOutcome
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.WidgetCache
import com.azur.scnujw.data.export.IcsExporter
import com.azur.scnujw.data.local.AcademicOverview
import com.azur.scnujw.data.local.Announcement
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.CurriculumCourse
import com.azur.scnujw.data.local.CurriculumNode
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.data.local.FilteredCourse
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.data.local.JwxtMessage
import com.azur.scnujw.data.local.MoodleFile
import com.azur.scnujw.data.local.Quiz
import com.azur.scnujw.data.local.SecondClassGrade
import com.azur.scnujw.data.local.Textbook
import com.azur.scnujw.data.network.GradeDetailItem
import com.azur.scnujw.data.network.LanPairingClient
import com.azur.scnujw.data.network.ProxyDetector
import com.azur.scnujw.data.notification.DeadlineReminderScheduler
import com.azur.scnujw.data.update.AppUpdater
import com.azur.scnujw.ui.screens.HubCard
import com.azur.scnujw.widget.WidgetUpdater
import com.azur.scnujw.worker.AcademicSyncWorker
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.time.Duration
import java.time.LocalDate
import java.time.LocalDateTime

sealed interface SessionState {
    data object LoggedOut : SessionState
    data class LoggedIn(val studentId: String) : SessionState
}

data class DeepLinkTarget(
    val tab: String? = null,
    val week: Int? = null,
    val card: String? = null,
    val openMessages: Boolean = false
)

data class ProxyWarningState(
    val message: String = "检测到当前已开启代理或 VPN，校园教务与砺儒云需直连网络访问，请关闭代理后重试。",
    val onRetry: (() -> Unit)? = null
)

enum class LoginStage { IDLE, SSO, BIND_MOODLE, SYNC, DONE, FAILED }

sealed interface UpdateState {
    data object Idle : UpdateState
    data object Checking : UpdateState
    data object Latest : UpdateState
    data class Available(val release: AppUpdater.Release) : UpdateState
    data class Downloading(val release: AppUpdater.Release, val progress: Float) : UpdateState
    data class Failed(val message: String) : UpdateState
}

private val ActiveLoginStages = setOf(LoginStage.SSO, LoginStage.BIND_MOODLE, LoginStage.SYNC, LoginStage.DONE)
private const val LoginDoneHoldMs = 420L
private const val LoadingLabel = "正在加载"
private const val AUTO_REFRESH_STALE_MS = 15L * 60_000L

class ScnuViewModel(private val app: ScnuApplication) : AndroidViewModel(app) {

    private val container = app.container

    /** 响应式「今天」日期：跨午夜与回到前台时刷新，驱动周次与当前学期无缝滚动。 */
    private val _todayDate = MutableStateFlow(LocalDate.now())
    val todayDate: StateFlow<LocalDate> = _todayDate.asStateFlow()

    val currentTermFlow: StateFlow<Term> = _todayDate
        .map { SemesterMath.currentTerm(it) }
        .stateIn(viewModelScope, SharingStarted.Eagerly, SemesterMath.currentTerm(_todayDate.value))

    val currentTerm: Term get() = currentTermFlow.value

    /** 首帧直接从非敏感 BootstrapPrefs 恢复登录态，绝不阻塞主线程在 Keystore IPC。 */
    private val _session = MutableStateFlow<SessionState>(
        if (container.bootstrap.signedIn && container.bootstrap.studentId.isNotBlank()) {
            SessionState.LoggedIn(container.bootstrap.studentId)
        } else {
            SessionState.LoggedOut
        }
    )
    val session: StateFlow<SessionState> = _session.asStateFlow()

    private val _busy = MutableStateFlow<String?>(null)
    val busy: StateFlow<String?> = _busy.asStateFlow()

    private val _message = MutableStateFlow<String?>(null)
    val message: StateFlow<String?> = _message.asStateFlow()

    private val _loginStage = MutableStateFlow(LoginStage.IDLE)
    val loginStage: StateFlow<LoginStage> = _loginStage.asStateFlow()

    private val _loginError = MutableStateFlow<String?>(null)
    val loginError: StateFlow<String?> = _loginError.asStateFlow()

    private val _moodleToken = MutableStateFlow("")
    val moodleToken: StateFlow<String> = _moodleToken.asStateFlow()

    private val _studentName = MutableStateFlow(container.bootstrap.studentName)
    val studentName: StateFlow<String> = _studentName.asStateFlow()

    private val _selectedTerm = MutableStateFlow(currentTerm)
    val selectedTerm: StateFlow<Term> = _selectedTerm.asStateFlow()

    private val _timetableTerm = MutableStateFlow(currentTerm)
    val timetableTerm: StateFlow<Term> = _timetableTerm.asStateFlow()

    private val _timetableLoading = MutableStateFlow(false)
    val timetableLoading: StateFlow<Boolean> = _timetableLoading.asStateFlow()

    private val loadedTimetableTerms = mutableSetOf<Term>()

    private val _deepLink = MutableStateFlow<DeepLinkTarget?>(null)
    val deepLink: StateFlow<DeepLinkTarget?> = _deepLink.asStateFlow()

    private val termQueries = MutableStateFlow<Set<Term>>(emptySet())
    val termLoading = combine(_selectedTerm, termQueries) { term, queries -> term in queries }
        .stateIn(viewModelScope, SharingStarted.Eagerly, false)
    private val termFailures = MutableStateFlow<Map<Term, Map<HubCard, String>>>(emptyMap())
    private val syncFailures = MutableStateFlow<Map<SyncModule, String>>(emptyMap())
    private val academicFailure = MutableStateFlow<String?>(null)
    private val _syncFailureSummary = MutableStateFlow<String?>(null)
    val syncFailureSummary = _syncFailureSummary.asStateFlow()

    private val _proxyWarning = MutableStateFlow<ProxyWarningState?>(null)
    val proxyWarning: StateFlow<ProxyWarningState?> = _proxyWarning.asStateFlow()

    fun dismissProxyWarning() {
        _proxyWarning.value = null
    }

    private fun maybeShowProxyWarning(reason: String?, onRetry: (() -> Unit)? = null): Boolean {
        if (ProxyDetector.isBusinessError(reason)) return false
        if (!ProxyDetector.isProxyOrVpnActive(app)) return false
        if (_proxyWarning.value == null) {
            _proxyWarning.value = ProxyWarningState(onRetry = onRetry)
        }
        return true
    }

    val hubErrors = combine(_selectedTerm, termFailures, syncFailures, academicFailure, container.moodle.sectionErrors) {
        term, failures, sync, academic, moodle ->
        buildMap {
            if (term == currentTerm) {
                sync[SyncModule.GRADES]?.let { put(HubCard.GRADES, "成绩查询失败：$it") }
                sync[SyncModule.EXAMS]?.let { put(HubCard.EXAMS, "考试查询失败：$it") }
            } else {
                putAll(failures[term].orEmpty())
            }
            moodle[MoodleSection.FILES]?.let { put(HubCard.FILES, "课件加载失败：$it") }
            moodle[MoodleSection.ANNOUNCEMENTS]?.let { put(HubCard.ANNOUNCEMENTS, "公告加载失败：$it") }
            sync[SyncModule.MOODLE]?.let {
                val msg = "砺儒云同步失败：$it"
                put(HubCard.ASSIGNMENTS, msg)
                put(HubCard.FILES, msg)
                put(HubCard.ANNOUNCEMENTS, msg)
            }
            academic?.let { put(HubCard.ACADEMIC, it) }
        }
    }.stateIn(viewModelScope, SharingStarted.Eagerly, emptyMap())

    private val _academicLoading = MutableStateFlow(false)
    val academicLoading: StateFlow<Boolean> = _academicLoading.asStateFlow()

    val evaluationVm by lazy {
        EvaluationViewModel(
            scope = viewModelScope,
            api = container.evaluationApi,
            toast = { _message.value = it },
            onNetworkError = { reason, retry -> maybeShowProxyWarning(reason, retry) }
        )
    }
    val evaluation: StateFlow<EvaluationUiState> get() = evaluationVm.state
    val evaluationForm: StateFlow<EvalFormState?> get() = evaluationVm.form

    val settings = container.settings.state

    // 单一 Room 流（初始为 null 以区分「未读完库」与「确无数据」），消除重复 DAO 订阅
    private val courses: StateFlow<List<Course>> = container.academic.observeCourses()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    private val rawGrades: StateFlow<List<Grade>?> = container.academic.observeGrades()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    private val rawExams: StateFlow<List<Exam>?> = container.academic.observeExams()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    private val rawOverview: StateFlow<AcademicOverview?> = container.extras.observeOverview()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)
    private val overviewLoaded = MutableStateFlow(false)

    private val rawAssignments: StateFlow<List<Assignment>?> = container.moodle.observeAssignments()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    private val rawAnnouncements: StateFlow<List<Announcement>?> = container.moodle.observeAnnouncements()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    private val rawFiles: StateFlow<List<MoodleFile>?> = container.moodle.observeFiles()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    val grades: StateFlow<List<Grade>> = combine(rawGrades, _selectedTerm) { list, term ->
        list.orEmpty().filter { it.xnm == term.xnm && it.xqm == term.xqm }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val exams: StateFlow<List<Exam>> = combine(rawExams, _selectedTerm) { list, term ->
        list.orEmpty().filter { it.xnm == term.xnm && it.xqm == term.xqm }
            .sortedBy { if (it.timestamp == 0L) Long.MAX_VALUE else it.timestamp }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val secondClassGrades: StateFlow<List<SecondClassGrade>> =
        combine(container.extras.observeSecondClass(), _selectedTerm) { list, term ->
            list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
        }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val academicOverview: StateFlow<AcademicOverview?> = rawOverview

    val curriculumNodes: StateFlow<List<CurriculumNode>> = container.extras.observeCurriculumNodes()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val curriculumCourses: StateFlow<List<CurriculumCourse>> = container.extras.observeCurriculumCourses()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val messages: StateFlow<List<JwxtMessage>> = container.extras.observeMessages()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val filteredCourses: StateFlow<List<FilteredCourse>> = container.extras.observeFiltered()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    private val allTextbooks: StateFlow<List<Textbook>> = container.extras.observeTextbooks()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val textbooks: StateFlow<List<Textbook>> = combine(allTextbooks, _selectedTerm) { list, term ->
        list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    private val _textbookLoading = MutableStateFlow(false)
    val textbookLoading: StateFlow<Boolean> = _textbookLoading.asStateFlow()

    private val _textbookError = MutableStateFlow<String?>(null)
    val textbookError: StateFlow<String?> = _textbookError.asStateFlow()

    private val loadedTextbookTerms = mutableSetOf<Term>()

    val terms: StateFlow<List<Term>> = combine(_session, _todayDate) { state, today ->
        val id = (state as? SessionState.LoggedIn)?.studentId.orEmpty()
        val enrollYear = id.take(4).toIntOrNull()?.takeIf { it in 2000..2100 }
        SemesterMath.recentTerms(8, today = today).filter { term ->
            enrollYear == null || (term.xnm.toIntOrNull() ?: 0) >= enrollYear
        }.ifEmpty { listOf(SemesterMath.currentTerm(today)) }
    }.stateIn(viewModelScope, SharingStarted.Eagerly, listOf(currentTerm))

    val termCourses: StateFlow<List<Course>> = combine(courses, _timetableTerm) { list, term ->
        list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val assignments: StateFlow<List<Assignment>> = rawAssignments.map { it.orEmpty() }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val announcements: StateFlow<List<Announcement>> = rawAnnouncements.map { it.orEmpty() }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val quizzes: StateFlow<List<Quiz>> = container.moodle.observeQuizzes()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val files: StateFlow<List<MoodleFile>> = rawFiles.map { it.orEmpty() }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val downloadStates = container.downloads.states

    private val _update = MutableStateFlow<UpdateState>(UpdateState.Idle)
    val update: StateFlow<UpdateState> = _update.asStateFlow()

    val appVersion: String = container.updater.currentVersionName()

    val hubLoading: StateFlow<Map<HubCard, String>> = combine(
        combine(rawGrades, rawExams, _selectedTerm, termLoading, _busy) { g, e, term, termLoading, busy ->
            val pending = if (termLoading) "正在查询 ${term.shortLabel}"
            else syncLabel(busy).takeIf { term == currentTerm }
            buildMap {
                (if (g == null) LoadingLabel else pending)?.let { put(HubCard.GRADES, it) }
                (if (e == null) LoadingLabel else pending)?.let { put(HubCard.EXAMS, it) }
            }
        },
        combine(overviewLoaded, _academicLoading) { loaded, academicLoading ->
            val label = when {
                !loaded -> LoadingLabel
                academicLoading -> "正在获取学业情况"
                else -> null
            }
            label?.let { mapOf(HubCard.ACADEMIC to it) }.orEmpty()
        },
        combine(rawAssignments, rawFiles, rawAnnouncements, _busy) { a, f, ann, busy ->
            val pending = syncLabel(busy)
            buildMap {
                (if (a == null) LoadingLabel else pending)?.let { put(HubCard.ASSIGNMENTS, it) }
                (if (f == null) LoadingLabel else pending)?.let { put(HubCard.FILES, it) }
                (if (ann == null) LoadingLabel else pending)?.let { put(HubCard.ANNOUNCEMENTS, it) }
            }
        }
    ) { query, academic, moodle -> query + academic + moodle }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), HubCard.entries.associateWith { LoadingLabel })

    private fun syncLabel(busy: String?): String? = busy?.takeIf { it.contains("同步") }

    init {
        // 异步预热加密仓与 CookieJar（及旧版升级一次性迁移 bootstrap）
        viewModelScope.launch(Dispatchers.IO) {
            val vault = container.vault
            val migrated = container.bootstrap.hasMigratedFromVault()
            if (!migrated) vault.syncBootstrap()
            val hasCreds = vault.hasCredentials()
            if (hasCreds && _session.value !is SessionState.LoggedIn) {
                _session.value = SessionState.LoggedIn(vault.studentId)
            } else if (!hasCreds && _session.value is SessionState.LoggedIn && migrated) {
                _session.value = SessionState.LoggedOut
            }
            _moodleToken.value = vault.moodleWsToken
            if (vault.studentName.isNotBlank()) _studentName.value = vault.studentName
            container.session.cookieJar
        }

        // 标记 overview 已完成首次读库
        viewModelScope.launch {
            container.extras.observeOverview().collect {
                if (!overviewLoaded.value) overviewLoaded.value = true
            }
        }

        // 午夜跨天定时器：自动推进「今天」和学期
        viewModelScope.launch {
            while (true) {
                val now = LocalDateTime.now()
                val nextMidnight = now.toLocalDate().plusDays(1).atStartOfDay().plusSeconds(2)
                val waitMs = Duration.between(now, nextMidnight).toMillis().coerceAtLeast(1_000L)
                delay(waitMs)
                refreshToday()
            }
        }

        // 延迟 1500ms 静默检查更新，不抢冷启动首帧资源
        viewModelScope.launch {
            delay(1500)
            checkUpdate(manual = false)
        }
    }

    fun refreshToday() {
        val now = LocalDate.now()
        val prev = _todayDate.value
        if (now != prev) {
            val prevTerm = SemesterMath.currentTerm(prev)
            val newTerm = SemesterMath.currentTerm(now)
            _todayDate.value = now
            if (newTerm != prevTerm) {
                container.settings.refreshForTerm(newTerm)
                if (_selectedTerm.value == prevTerm) _selectedTerm.value = newTerm
                if (_timetableTerm.value == prevTerm) _timetableTerm.value = newTerm
            }
        }
    }

    fun onForegroundResume() {
        refreshToday()
        refreshIfStale()
    }

    /** 回到前台时若距离上次同步超过 15 分钟则静默自动刷新。 */
    private fun refreshIfStale() {
        if (_session.value !is SessionState.LoggedIn) return
        if (_busy.value != null) return
        if (settings.value.authBrokenReason.isNotBlank()) return
        val last = settings.value.lastSyncAt
        if (last <= 0L || System.currentTimeMillis() - last >= AUTO_REFRESH_STALE_MS) {
            refreshAll(silent = true)
        }
    }

    fun submitDeepLink(target: DeepLinkTarget) {
        _deepLink.value = target
    }

    fun consumeDeepLink() {
        _deepLink.value = null
    }

    fun login(account: String, password: String) {
        if (_busy.value != null || _loginStage.value in ActiveLoginStages) return
        viewModelScope.launch {
            _loginError.value = null
            _loginStage.value = LoginStage.SSO
            _busy.value = "正在统一身份认证"
            val loginResult = container.session.loginJwxtViaSso(account.trim(), password)
            if (loginResult.isFailure) {
                val errMsg = loginResult.exceptionOrNull()?.message ?: "登录失败"
                _loginError.value = errMsg
                _busy.value = null
                _loginStage.value = LoginStage.FAILED
                maybeShowProxyWarning(errMsg)
                return@launch
            }

            _loginStage.value = LoginStage.BIND_MOODLE
            _busy.value = "正在绑定砺儒云密钥"
            val tokenResult = container.session.fetchOrResetMoodleToken()
            _moodleToken.value = container.vault.moodleWsToken

            _loginStage.value = LoginStage.SYNC
            _busy.value = "正在同步本学期数据"
            val outcome = runCatching { container.sync.syncAllStrict(_todayDate.value) }
            updateSyncFailures(outcome)
            _busy.value = null
            syncIdentity()
            outcome.getOrNull()?.let {
                if (it.failures.size < SyncOutcome.CORE_MODULES) container.settings.markSynced()
            }

            val summary = when {
                outcome.isFailure -> "登录成功，同步未完成：${outcome.exceptionOrNull()?.message ?: "网络异常"}"
                tokenResult.isFailure && outcome.getOrNull()?.failures?.isNotEmpty() == true ->
                    "登录成功，砺儒云绑定失败，可在「我的」中手动绑定"
                else -> describe(outcome.getOrThrow(), prefix = "登录成功")
            }

            _loginStage.value = LoginStage.DONE
            delay(LoginDoneHoldMs)
            _session.value = SessionState.LoggedIn(account.trim())
            _message.value = summary
            afterSync(outcome.getOrNull())
        }
    }

    fun clearLoginError() {
        _loginError.value = null
        if (_loginStage.value == LoginStage.FAILED) _loginStage.value = LoginStage.IDLE
    }

    fun refreshAll(silent: Boolean = false, onFinished: ((Boolean) -> Unit)? = null) {
        if (_busy.value != null) {
            onFinished?.invoke(false)
            return
        }
        viewModelScope.launch {
            _busy.value = if (silent) "正在更新数据" else "正在同步本学期数据"
            _syncFailureSummary.value = null
            val outcome = runCatching { container.sync.syncAllStrict(_todayDate.value) }
            updateSyncFailures(outcome)
            val result = outcome.getOrNull()
            if (result?.authRequiresUserAction != null) {
                container.settings.setAuthBroken(result.authRequiresUserAction)
            }
            _syncFailureSummary.value = outcome.fold(
                onSuccess = { r ->
                    r.failures.takeIf { it.isNotEmpty() }?.keys
                        ?.joinToString("、") { it.label }?.let { "同步失败：$it" }
                },
                onFailure = { "同步失败：${it.message ?: "网络异常"}" }
            )
            val failureReason = outcome.fold(
                onSuccess = { r -> r.failures.values.firstOrNull() },
                onFailure = { it.message ?: "网络异常" }
            )
            if (failureReason != null) {
                maybeShowProxyWarning(failureReason) { refreshAll(silent = false) }
            }
            _busy.value = null
            syncIdentity()
            result?.let {
                if (it.failures.size < SyncOutcome.CORE_MODULES) container.settings.markSynced()
                val fgDigest = container.notifier.publish(it.diff, container.settings.state.value)
                if (fgDigest != null) {
                    _message.value = fgDigest
                } else if (!silent && it.failures.isEmpty()) {
                    _message.value = describe(it, prefix = "同步完成")
                }
            }
            if (_selectedTerm.value != currentTerm) loadTerm(_selectedTerm.value)
            if (_timetableTerm.value != currentTerm) refreshTimetableTerm(_timetableTerm.value, force = true, silent = true)
            afterSync(result)
            onFinished?.invoke(result != null && result.failures.isEmpty())
        }
    }

    private fun afterSync(outcome: SyncOutcome?) {
        viewModelScope.launch(Dispatchers.IO) {
            WidgetCache.rebuildFromDatabase(
                context = app,
                database = container.database,
                settings = container.settings.state.value,
                signedIn = container.bootstrap.signedIn,
                today = _todayDate.value
            )
            WidgetUpdater.refreshAll(app)
            DeadlineReminderScheduler.reschedule(app)
        }
        if (outcome == null) return
        if (outcome.academicStale || academicOverview.value == null) refreshAcademic(silent = true)
    }

    private fun describe(outcome: SyncOutcome, prefix: String): String = when {
        outcome.failures.isEmpty() && outcome.diff.isEmpty -> "$prefix，暂无新内容"
        outcome.failures.isEmpty() -> "$prefix，有新内容"
        else -> "$prefix，部分失败：" + outcome.failures.entries.joinToString("；") { (module, reason) ->
            "${module.label}：$reason"
        }
    }

    private fun updateSyncFailures(outcome: Result<SyncOutcome>) {
        syncFailures.value = outcome.getOrNull()?.failures ?: SyncModule.entries.associateWith {
            outcome.exceptionOrNull()?.message ?: "网络异常"
        }
    }

    fun refreshAcademic(silent: Boolean = false) {
        if (_academicLoading.value) return
        viewModelScope.launch {
            _academicLoading.value = true
            academicFailure.value = null
            val result = runCatching { container.extras.refreshAcademic() }
            academicFailure.value = result.fold(
                onSuccess = { it?.let { reason -> "培养方案未取到：$reason" } },
                onFailure = { "学业情况查询失败：${it.message ?: "网络异常"}" }
            )
            if (!silent && academicFailure.value != null) {
                maybeShowProxyWarning(academicFailure.value) { refreshAcademic(silent = false) }
            }
            _academicLoading.value = false
            if (!silent && academicFailure.value == null) _message.value = "学业情况已更新"
        }
    }

    val certificate = container.certificate.state
    val certificatePreviews = container.certificate.previews
    val certificateDownloads = container.certificate.downloads

    fun refreshCertificate(force: Boolean = false) {
        viewModelScope.launch {
            container.certificate.refresh(force)
            val err = container.certificate.state.value.error
            if (err != null) {
                maybeShowProxyWarning(err) { refreshCertificate(force = true) }
            }
        }
    }

    fun loadCertificatePreview(docNo: String) {
        viewModelScope.launch { container.certificate.loadPreview(docNo) }
    }

    fun downloadCertificateRecord(record: com.azur.scnujw.data.network.CertificateApi.CertRecord) {
        viewModelScope.launch { container.certificate.downloadRecord(record)?.let { _message.value = it } }
    }

    fun markMessageSeen(id: String) {
        viewModelScope.launch { runCatching { container.extras.markMessageSeen(id) } }
    }

    fun markAllMessagesSeen() {
        viewModelScope.launch { runCatching { container.extras.markAllMessagesSeen() } }
    }

    fun markFilteredSeen(id: String) {
        viewModelScope.launch { runCatching { container.extras.markFilteredSeen(id) } }
    }

    fun refreshFiltered() {
        viewModelScope.launch { runCatching { container.extras.refreshFiltered() } }
    }

    fun probeEvaluation() = evaluationVm.refresh()

    fun refreshTextbooks(
        term: Term = _selectedTerm.value,
        force: Boolean = false,
        silent: Boolean = true
    ) {
        if (_textbookLoading.value) return
        if (!force && term in loadedTextbookTerms && _textbookError.value == null) return
        viewModelScope.launch {
            _textbookLoading.value = true
            _textbookError.value = null
            val result = runCatching { container.extras.refreshTextbooks(term) }
            _textbookLoading.value = false
            if (_session.value !is SessionState.LoggedIn) return@launch
            result.fold(
                onSuccess = {
                    loadedTextbookTerms += term
                    if (!silent) _message.value = "教材信息已更新"
                },
                onFailure = { err ->
                    val reason = err.message ?: "网络异常"
                    if (term == _selectedTerm.value) {
                        _textbookError.value = if (reason.contains("未开放")) reason else "教材信息查询失败：$reason"
                    }
                    if (!silent) {
                        maybeShowProxyWarning(reason) { refreshTextbooks(term = term, force = true, silent = false) }
                    }
                }
            )
        }
    }

    fun semesterStartFor(term: Term): Pair<Long, Boolean> = container.settings.semesterStartFor(term)

    fun selectTimetableTerm(term: Term) {
        if (term == _timetableTerm.value) return
        _timetableTerm.value = term
        refreshTimetableTerm(term = term, force = false, silent = true)
    }

    fun refreshTimetableTerm(
        term: Term = _timetableTerm.value,
        force: Boolean = true,
        silent: Boolean = false
    ) {
        if (!force && term in loadedTimetableTerms) return
        viewModelScope.launch {
            _timetableLoading.value = true
            val result = runCatching { container.academic.refreshTimetable(term) }
            if (term == _timetableTerm.value) _timetableLoading.value = false
            if (_session.value !is SessionState.LoggedIn) return@launch
            result.fold(
                onSuccess = { count ->
                    loadedTimetableTerms += term
                    if (term == currentTerm) afterSync(null)
                    if (!silent) {
                        _message.value = if (count > 0) "${term.shortLabel} 课表已更新" else "${term.shortLabel} 暂无课表"
                    }
                },
                onFailure = { err ->
                    val reason = err.message ?: "网络异常"
                    if (!silent || term == _timetableTerm.value) {
                        _message.value = "${term.shortLabel} 课表查询失败：$reason"
                    }
                    maybeShowProxyWarning(reason) { refreshTimetableTerm(term = term, force = true, silent = false) }
                }
            )
        }
    }

    fun exportTimetable(uri: Uri) {
        val term = _timetableTerm.value
        val startEpochDay = if (term == currentTerm) {
            settings.value.semesterStartEpochDay
        } else {
            container.settings.semesterStartFor(term).first
        }
        viewModelScope.launch {
            val result = runCatching {
                val ics = IcsExporter.export(termCourses.value, term, startEpochDay)
                withContext(Dispatchers.IO) {
                    app.contentResolver.openOutputStream(uri, "wt")?.use { it.write(ics.text.toByteArray(Charsets.UTF_8)) }
                        ?: error("无法写入所选位置")
                }
                ics.eventCount
            }
            _message.value = result.fold(
                onSuccess = { "已导出 $it 个日程" },
                onFailure = { "导出失败：${it.message ?: "写入异常"}" }
            )
        }
    }

    fun icsFileName(): String = IcsExporter.fileName(_timetableTerm.value)

    fun exportTimetablePdf(uri: Uri) {
        val term = _timetableTerm.value
        viewModelScope.launch {
            _message.value = "正在生成课表 PDF"
            val result = runCatching {
                val bytes = container.academic.fetchSchedulePdf(term)
                withContext(Dispatchers.IO) {
                    app.contentResolver.openOutputStream(uri, "wt")?.use { it.write(bytes) }
                        ?: error("无法写入所选位置")
                }
            }
            _message.value = result.fold(
                onSuccess = { "课表 PDF 已导出" },
                onFailure = { "导出失败：${it.message ?: "网络异常"}" }
            )
        }
    }

    fun pdfFileName(): String = "课表-${_timetableTerm.value.shortLabel}.pdf"

    private val _gradeDetails = MutableStateFlow<Map<String, List<GradeDetailItem>>>(emptyMap())
    val gradeDetails: StateFlow<Map<String, List<GradeDetailItem>>> = _gradeDetails.asStateFlow()

    private val _gradeDetailLoading = MutableStateFlow<Set<String>>(emptySet())
    val gradeDetailLoading = _gradeDetailLoading.asStateFlow()
    private val _gradeDetailErrors = MutableStateFlow<Map<String, String>>(emptyMap())
    val gradeDetailErrors = _gradeDetailErrors.asStateFlow()

    fun loadGradeDetail(grade: Grade) {
        if (_gradeDetails.value.containsKey(grade.id) || grade.id in _gradeDetailLoading.value) return
        viewModelScope.launch {
            _gradeDetailLoading.update { it + grade.id }
            _gradeDetailErrors.update { it - grade.id }
            val result = runCatching { container.academic.fetchGradeDetail(grade) }
            _gradeDetailLoading.update { it - grade.id }
            if (_session.value !is SessionState.LoggedIn) return@launch
            result.fold(
                onSuccess = { items -> _gradeDetails.update { it + (grade.id to items) } },
                onFailure = { error ->
                    val reason = error.message ?: "成绩详情查询失败"
                    _gradeDetailErrors.update { it + (grade.id to reason) }
                    maybeShowProxyWarning(reason) { loadGradeDetail(grade) }
                }
            )
        }
    }

    fun resetMoodleToken(onSuccess: (() -> Unit)? = null) {
        if (_busy.value != null) return
        viewModelScope.launch {
            _busy.value = "正在绑定砺儒云密钥"
            val result = container.session.fetchOrResetMoodleToken(forceReset = true)
            if (result.isSuccess) {
                _moodleToken.value = container.vault.moodleWsToken
                runCatching { container.moodle.refresh() }
                _message.value = "砺儒云已重新绑定"
                onSuccess?.invoke()
            } else {
                _message.value = "绑定失败：${result.exceptionOrNull()?.message ?: "网络异常"}"
            }
            _busy.value = null
        }
    }

    fun saveMoodleTokenManually(raw: String) {
        saveMoodleTokenInternal(raw, successMsg = "砺儒云密钥已保存，作业已刷新")
    }

    /**
     * 扫描电脑端局域网配对二维码后，将本机学号与砺儒云密钥经证书固定 HTTPS + HMAC 推送给电脑端。
     */
    fun pairDesktopWithQr(rawUri: String, onDone: (Boolean, String) -> Unit = { _, _ -> }) {
        if (_busy.value != null) {
            val msg = "正在执行其他操作，请稍后再试"
            _message.value = msg
            onDone(false, msg)
            return
        }
        viewModelScope.launch {
            _busy.value = "正在同步密钥至电脑端"
            val result = withContext(Dispatchers.IO) {
                val studentId = container.vault.studentId.trim()
                    .ifBlank { (_session.value as? SessionState.LoggedIn)?.studentId.orEmpty().trim() }
                val token = container.vault.moodleWsToken.trim()
                    .ifBlank { _moodleToken.value.trim() }
                if (token.length != 32) {
                    return@withContext Result.failure<String>(
                        IllegalStateException("手机端尚未绑定有效的砺儒云密钥，请先自动绑定")
                    )
                }
                if (studentId.isBlank()) {
                    return@withContext Result.failure<String>(
                        IllegalStateException("未读取到当前学号，请重新登录后重试")
                    )
                }
                LanPairingClient.pushToken(
                    rawUri = rawUri,
                    studentId = studentId,
                    token = token
                )
            }
            _busy.value = null
            result.fold(
                onSuccess = { okMsg ->
                    _message.value = okMsg
                    onDone(true, okMsg)
                },
                onFailure = { err ->
                    val errMsg = err.message ?: "同步至电脑端失败，请重试"
                    _message.value = errMsg
                    onDone(false, errMsg)
                }
            )
        }
    }

    private fun saveMoodleTokenInternal(raw: String, successMsg: String) {
        val saved = container.session.saveMoodleTokenManually(raw)
        if (saved) {
            _moodleToken.value = container.vault.moodleWsToken
            viewModelScope.launch {
                val result = runCatching { container.moodle.refresh() }
                _message.value = if (result.isSuccess) {
                    successMsg
                } else {
                    "密钥已保存，刷新失败：${result.exceptionOrNull()?.message ?: "网络异常"}"
                }
            }
        } else {
            _message.value = "密钥格式无效，需为 32 位十六进制"
        }
    }

    fun selectTerm(term: Term) {
        if (term == _selectedTerm.value) return
        _selectedTerm.value = term
        _textbookError.value = null
        viewModelScope.launch { loadTerm(term) }
        refreshTextbooks(term = term, force = false, silent = true)
    }

    fun retryHub(card: HubCard) {
        when (card) {
            HubCard.ACADEMIC -> refreshAcademic()
            HubCard.GRADES, HubCard.EXAMS -> {
                val term = _selectedTerm.value
                viewModelScope.launch { loadTerm(term) }
            }
            else -> refreshAll()
        }
    }

    fun refreshMoodleOnly() {
        if (_busy.value != null) return
        viewModelScope.launch {
            _busy.value = "正在同步砺儒云"
            val result = runCatching { container.moodle.refresh() }
            _busy.value = null
            result.fold(
                onSuccess = {
                    syncFailures.update { it - SyncModule.MOODLE }
                    afterSync(null)
                    _message.value = if (it.isEmpty) "砺儒云已更新" else "发现新作业或公告"
                },
                onFailure = {
                    val reason = it.message ?: "网络异常"
                    syncFailures.update { map -> map + (SyncModule.MOODLE to reason) }
                    _message.value = "砺儒云同步失败：$reason"
                    maybeShowProxyWarning(reason) { refreshMoodleOnly() }
                }
            )
        }
    }

    private suspend fun loadTerm(term: Term) {
        if (term in termQueries.value || (term == currentTerm && syncLabel(_busy.value) != null)) return
        termQueries.update { it + term }
        try {
            val failures = buildMap {
                runCatching { container.academic.refreshGrades(term) }.onFailure {
                    put(HubCard.GRADES, "成绩查询失败：${it.message ?: "网络异常"}")
                }
                runCatching { container.academic.refreshExams(term) }.onFailure {
                    put(HubCard.EXAMS, "考试查询失败：${it.message ?: "网络异常"}")
                }
            }
            if (term == currentTerm) {
                syncFailures.update { prior ->
                    (prior - SyncModule.GRADES - SyncModule.EXAMS) + failures.map { (card, message) ->
                        val module = if (card == HubCard.GRADES) SyncModule.GRADES else SyncModule.EXAMS
                        module to message.substringAfter('：')
                    }
                }
            } else {
                termFailures.update { it + (term to failures) }
            }
            if (failures.isNotEmpty()) {
                maybeShowProxyWarning(failures.values.firstOrNull()) {
                    viewModelScope.launch { loadTerm(term) }
                }
            }
            if (term == currentTerm) afterSync(null)
        } finally {
            termQueries.update { it - term }
        }
    }

    fun setThemeMode(mode: AppThemeMode) = container.settings.setThemeMode(mode)
    fun setHideFreeDays(value: Boolean) = container.settings.setHideFreeDays(value)
    fun setNotifyGrades(value: Boolean) = container.settings.setNotifyGrades(value)
    fun setNotifyExams(value: Boolean) = container.settings.setNotifyExams(value)
    fun setNotifyAssignments(value: Boolean) = container.settings.setNotifyAssignments(value)
    fun setNotifyAnnouncements(value: Boolean) = container.settings.setNotifyAnnouncements(value)
    fun setNotifyMessages(value: Boolean) = container.settings.setNotifyMessages(value)
    fun markRailHintSeen() = container.settings.markRailHintSeen()

    fun setNotifyMoodle(value: Boolean) {
        container.settings.setNotifyAssignments(value)
        container.settings.setNotifyAnnouncements(value)
    }

    fun resetSemesterStart() = container.settings.resetSemesterStart(currentTerm)
    fun setSemesterStart(epochDay: Long) = container.settings.setSemesterStart(epochDay, currentTerm)

    fun download(file: MoodleFile) {
        val state = container.downloads.stateOf(file.id)
        if (state.done) {
            if (!container.downloads.open(file)) _message.value = "无法打开文件"
        } else if (file.id.startsWith("attachment-")) {
            container.downloads.enqueue(file, container.moodleApi.authorizeAssignmentFile(file.fileUrl))
        } else {
            container.downloads.enqueue(file)
        }
    }

    fun checkUpdate(manual: Boolean = false) {
        val current = _update.value
        if (current is UpdateState.Checking || current is UpdateState.Downloading) return
        viewModelScope.launch {
            _update.value = UpdateState.Checking
            when (val result = container.updater.check()) {
                is AppUpdater.Check.Newer -> {
                    val skipped = container.settings.state.value.skippedVersion
                    if (!manual && skipped == result.release.versionName) {
                        _update.value = UpdateState.Idle
                    } else {
                        _update.value = UpdateState.Available(result.release)
                    }
                }
                AppUpdater.Check.Latest -> {
                    _update.value = UpdateState.Latest
                    if (manual) _message.value = "已是最新版本 $appVersion"
                }
                is AppUpdater.Check.Failed -> {
                    _update.value = UpdateState.Failed(result.reason)
                    if (manual) _message.value = "检查更新失败：${result.reason}"
                }
            }
        }
    }

    fun skipUpdateVersion(versionName: String) {
        container.settings.setSkippedVersion(versionName)
        if (_update.value !is UpdateState.Downloading) _update.value = UpdateState.Idle
    }

    fun downloadUpdate(release: AppUpdater.Release) {
        if (_update.value is UpdateState.Downloading) return
        viewModelScope.launch {
            _update.value = UpdateState.Downloading(release, 0f)
            val result = container.updater.download(release) { progress ->
                _update.value = UpdateState.Downloading(release, progress)
            }
            result.fold(
                onSuccess = { apk ->
                    _update.value = UpdateState.Idle
                    container.updater.install(apk).onFailure { error ->
                        _message.value = error.message ?: "无法拉起安装界面"
                    }
                },
                onFailure = { error ->
                    _update.value = UpdateState.Failed(error.message ?: "下载失败")
                    _message.value = "下载失败：${error.message ?: "网络异常"}"
                }
            )
        }
    }

    fun dismissUpdate() {
        if (_update.value !is UpdateState.Downloading) _update.value = UpdateState.Idle
    }

    fun logout() {
        container.session.cookieJar.clear()
        container.certificate.clear()
        container.vault.clearAll()
        container.bootstrap.clearIdentity()
        container.notifiedEvents.clear()
        container.settings.clearAuthBroken()
        WidgetCache.clear(app)
        AcademicSyncWorker.cancelAll(app)
        DeadlineReminderScheduler.cancel(app)
        runCatching { NotificationManagerCompat.from(app).cancelAll() }

        viewModelScope.launch(Dispatchers.IO) {
            runCatching { container.database.clearAllTables() }
            WidgetUpdater.refreshAll(app)
        }

        _moodleToken.value = ""
        _studentName.value = ""
        _selectedTerm.value = currentTerm
        _timetableTerm.value = currentTerm
        _timetableLoading.value = false
        loadedTimetableTerms.clear()
        termFailures.value = emptyMap()
        syncFailures.value = emptyMap()
        academicFailure.value = null
        _syncFailureSummary.value = null
        _gradeDetails.value = emptyMap()
        _gradeDetailErrors.value = emptyMap()
        _textbookError.value = null
        loadedTextbookTerms.clear()
        evaluationVm.clear()
        _session.value = SessionState.LoggedOut
        _message.value = null
        _loginError.value = null
        _loginStage.value = LoginStage.IDLE
    }

    fun clearMessage() {
        _message.value = null
    }

    private fun syncIdentity() {
        _studentName.value = container.vault.studentName
        _moodleToken.value = container.vault.moodleWsToken
        container.vault.syncBootstrap()
    }

    companion object {
        fun factory(app: ScnuApplication) = viewModelFactory {
            initializer { ScnuViewModel(app) }
        }
    }
}
