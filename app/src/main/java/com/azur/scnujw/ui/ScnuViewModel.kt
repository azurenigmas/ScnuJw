package com.azur.scnujw.ui

import android.net.Uri
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.MoodleSection
import com.azur.scnujw.data.SyncModule
import com.azur.scnujw.data.SyncOutcome
import com.azur.scnujw.data.Term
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
import com.azur.scnujw.data.update.AppUpdater
import com.azur.scnujw.ui.screens.HubCard
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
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

sealed interface SessionState {
    data object LoggedOut : SessionState
    data class LoggedIn(val studentId: String) : SessionState
}

/** 登录进度：整个过程停留在登录页展示，DONE 之后才切到主界面。 */
enum class LoginStage { IDLE, SSO, BIND_MOODLE, SYNC, DONE, FAILED }

/** 应用内更新状态：Auto / Manual 检查共用一套流转。 */
sealed interface UpdateState {
    data object Idle : UpdateState
    data object Checking : UpdateState
    data object Latest : UpdateState
    data class Available(val release: AppUpdater.Release) : UpdateState
    data class Downloading(val release: AppUpdater.Release, val progress: Float) : UpdateState
    data class Failed(val message: String) : UpdateState
}

private val ActiveLoginStages = setOf(LoginStage.SSO, LoginStage.BIND_MOODLE, LoginStage.SYNC, LoginStage.DONE)

/** 完成态对勾的停留时间：对勾描边约 300ms，再留一点余量。 */
private const val LoginDoneHoldMs = 420L

/** 本地缓存首次读出之前的加载说明。 */
private const val LoadingLabel = "正在加载"

class ScnuViewModel(private val app: ScnuApplication) : AndroidViewModel(app) {

    private val container = app.container

    /** 当前学期：课表、同步、默认查询全部以它为准。 */
    val currentTerm: Term = SemesterMath.currentTerm()

    private val _session = MutableStateFlow<SessionState>(
        if (container.vault.hasCredentials()) {
            SessionState.LoggedIn(container.vault.studentId)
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

    /** 登录页的错误文案：只在登录页展示，与主界面 toast 分开，避免进入主界面后残留。 */
    private val _loginError = MutableStateFlow<String?>(null)
    val loginError: StateFlow<String?> = _loginError.asStateFlow()

    private val _moodleToken = MutableStateFlow(container.vault.moodleWsToken)
    val moodleToken: StateFlow<String> = _moodleToken.asStateFlow()

    private val _studentName = MutableStateFlow(container.vault.studentName)
    val studentName: StateFlow<String> = _studentName.asStateFlow()

    /** 成绩 / 考试查看的学期，默认且同步只针对当前学期。 */
    private val _selectedTerm = MutableStateFlow(currentTerm)
    val selectedTerm: StateFlow<Term> = _selectedTerm.asStateFlow()

    /** 正在按需查询的学期（用于学期选择器的加载态）。 */
    private val termQueries = MutableStateFlow<Set<Term>>(emptySet())
    val termLoading = combine(_selectedTerm, termQueries) { term, queries -> term in queries }
        .stateIn(viewModelScope, SharingStarted.Eagerly, false)
    private val termFailures = MutableStateFlow<Map<Term, Map<HubCard, String>>>(emptyMap())
    private val syncFailures = MutableStateFlow<Map<SyncModule, String>>(emptyMap())
    private val academicFailure = MutableStateFlow<String?>(null)
    private val _syncFailureSummary = MutableStateFlow<String?>(null)
    val syncFailureSummary = _syncFailureSummary.asStateFlow()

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
                val message = "砺儒云同步失败：$it"
                put(HubCard.ASSIGNMENTS, message)
                put(HubCard.FILES, message)
                put(HubCard.ANNOUNCEMENTS, message)
            }
            academic?.let { put(HubCard.ACADEMIC, it) }
        }
    }.stateIn(viewModelScope, SharingStarted.Eagerly, emptyMap())

    private val _selectionOpen = MutableStateFlow<Boolean?>(null)
    val selectionOpen: StateFlow<Boolean?> = _selectionOpen.asStateFlow()

    /** 学业情况慢接口（约 30 秒）进行中：全屏页顶栏下方显示不定进度线，不阻塞缓存内容。 */
    private val _academicLoading = MutableStateFlow(false)
    val academicLoading: StateFlow<Boolean> = _academicLoading.asStateFlow()

    /** 学生评价（功能页「评教」卡）：列表、统计与评价表状态，只在内存。 */
    val evaluationVm = EvaluationViewModel(viewModelScope, container.evaluationApi) { _message.value = it }
    val evaluation: StateFlow<EvaluationUiState> = evaluationVm.state
    val evaluationForm: StateFlow<EvalFormState?> = evaluationVm.form

    val settings = container.settings.state

    private val courses: StateFlow<List<Course>> = container.academic.observeCourses()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    private val allGrades: StateFlow<List<Grade>> = container.academic.observeGrades()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    private val allExams: StateFlow<List<Exam>> = container.academic.observeExams()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val grades: StateFlow<List<Grade>> = combine(allGrades, _selectedTerm) { list, term ->
        list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val exams: StateFlow<List<Exam>> = combine(allExams, _selectedTerm) { list, term ->
        list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
            .sortedBy { if (it.timestamp == 0L) Long.MAX_VALUE else it.timestamp }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    /**
     * 第二类课：按全部学年拉取落库，显示时跟随顶栏学期过滤（与主成绩同一套 xnm / xqm）。
     * 所选学期没有记录时为空列表，成绩页整段不出现。
     */
    val secondClassGrades: StateFlow<List<SecondClassGrade>> =
        combine(container.extras.observeSecondClass(), _selectedTerm) { list, term ->
            list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
        }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val academicOverview: StateFlow<AcademicOverview?> = container.extras.observeOverview()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), null)

    val curriculumNodes: StateFlow<List<CurriculumNode>> = container.extras.observeCurriculumNodes()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val curriculumCourses: StateFlow<List<CurriculumCourse>> = container.extras.observeCurriculumCourses()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val messages: StateFlow<List<JwxtMessage>> = container.extras.observeMessages()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    /** 选课筛选结果（收件箱「筛选」分段）。 */
    val filteredCourses: StateFlow<List<FilteredCourse>> = container.extras.observeFiltered()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    /** 教材基础信息（N253545，只读，跟随当前选中学期过滤）。 */
    private val allTextbooks: StateFlow<List<Textbook>> = container.extras.observeTextbooks()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val textbooks: StateFlow<List<Textbook>> = combine(allTextbooks, _selectedTerm) { list, term ->
        list.filter { it.xnm == term.xnm && it.xqm == term.xqm }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    private val _textbookLoading = MutableStateFlow(false)
    val textbookLoading: StateFlow<Boolean> = _textbookLoading.asStateFlow()

    private val _textbookError = MutableStateFlow<String?>(null)
    val textbookError: StateFlow<String?> = _textbookError.asStateFlow()

    /** 已拉取过的教材学期：避免每次打开重复发请求，手动刷新传 force=true。 */
    private val loadedTextbookTerms = mutableSetOf<Term>()

    /** 可选学期：下学期 + 当前学期起往前，截止到入学年份（学号前四位），历史与当前最多 8 个。 */
    val terms: StateFlow<List<Term>> = _session.map { state ->
        val id = (state as? SessionState.LoggedIn)?.studentId.orEmpty()
        val enrollYear = id.take(4).toIntOrNull()?.takeIf { it in 2000..2100 }
        SemesterMath.recentTerms(8).filter { term ->
            enrollYear == null || (term.xnm.toIntOrNull() ?: 0) >= enrollYear
        }.ifEmpty { listOf(currentTerm) }
    }.stateIn(viewModelScope, SharingStarted.Eagerly, listOf(currentTerm))

    /** 课表固定显示当前学期，不受成绩学期选择影响。 */
    val termCourses: StateFlow<List<Course>> = courses.map { list ->
        list.filter { it.xnm == currentTerm.xnm && it.xqm == currentTerm.xqm }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val assignments: StateFlow<List<Assignment>> = container.moodle.observeAssignments()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val announcements: StateFlow<List<Announcement>> = container.moodle.observeAnnouncements()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val quizzes: StateFlow<List<Quiz>> = container.moodle.observeQuizzes()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val files: StateFlow<List<MoodleFile>> = container.moodle.observeFiles()
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    val downloadStates = container.downloads.states

    /** 应用内更新：启动时静默检查，设置页可手动检查。 */
    private val _update = MutableStateFlow<UpdateState>(UpdateState.Idle)
    val update: StateFlow<UpdateState> = _update.asStateFlow()

    /** 当前版本号（设置页「检查更新」行的值）。 */
    val appVersion: String = container.updater.currentVersionName()

    /** Room 流首次回值之前为 false：区分「数据库还没读完」与「确实没有数据」。 */
    private fun Flow<*>.firstLoaded(): StateFlow<Boolean> =
        map { true }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), false)

    private val gradesLoaded = container.academic.observeGrades().firstLoaded()
    private val examsLoaded = container.academic.observeExams().firstLoaded()
    private val overviewLoaded = container.extras.observeOverview().firstLoaded()
    private val assignmentsLoaded = container.moodle.observeAssignments().firstLoaded()
    private val filesLoaded = container.moodle.observeFiles().firstLoaded()
    private val announcementsLoaded = container.moodle.observeAnnouncements().firstLoaded()

    /**
     * 功能页各卡片的加载说明；卡片没有这一项时不在加载。
     * 列表为空且正在读库 / 同步 / 查询学期 / 拉学业情况时，卡片显示加载态而不是「暂无」。
     */
    val hubLoading: StateFlow<Map<HubCard, String>> = combine(
        combine(gradesLoaded, examsLoaded, _selectedTerm, termLoading, _busy) { grades, exams, term, termLoading, busy ->
            val pending = if (termLoading) "正在查询 ${term.shortLabel}"
            else syncLabel(busy).takeIf { term == currentTerm }
            buildMap {
                (if (!grades) LoadingLabel else pending)?.let { put(HubCard.GRADES, it) }
                (if (!exams) LoadingLabel else pending)?.let { put(HubCard.EXAMS, it) }
            }
        },
        combine(overviewLoaded, _academicLoading) { overview, academicLoading ->
            val label = when {
                !overview -> LoadingLabel
                academicLoading -> "正在获取学业情况"
                else -> null
            }
            label?.let { mapOf(HubCard.ACADEMIC to it) }.orEmpty()
        },
        combine(assignmentsLoaded, filesLoaded, announcementsLoaded, _busy) { assignments, files, announcements, busy ->
            val pending = syncLabel(busy)
            buildMap {
                (if (!assignments) LoadingLabel else pending)?.let { put(HubCard.ASSIGNMENTS, it) }
                (if (!files) LoadingLabel else pending)?.let { put(HubCard.FILES, it) }
                (if (!announcements) LoadingLabel else pending)?.let { put(HubCard.ANNOUNCEMENTS, it) }
            }
        }
    ) { query, academic, moodle -> query + academic + moodle }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), HubCard.entries.associateWith { LoadingLabel })

    /** 只有同步类的忙碌状态算加载（重置密钥、探测选课不算）。 */
    private fun syncLabel(busy: String?): String? = busy?.takeIf { it.contains("同步") }

    init {
        // 冷启动已登录：拉一次评教列表与统计（只读查询），评价表随后在后台预加载
        if (container.vault.hasCredentials()) probeEvaluation()
        // 冷启动检查一次更新：失败静默，只有发现新版本才弹层
        checkUpdate(manual = false)
    }

    fun login(account: String, password: String) {
        if (_busy.value != null || _loginStage.value in ActiveLoginStages) return
        viewModelScope.launch {
            _loginError.value = null
            _loginStage.value = LoginStage.SSO
            _busy.value = "正在统一身份认证"
            val loginResult = container.session.loginJwxtViaSso(account.trim(), password)
            if (loginResult.isFailure) {
                _loginError.value = loginResult.exceptionOrNull()?.message ?: "登录失败"
                _busy.value = null
                _loginStage.value = LoginStage.FAILED
                return@launch
            }

            // 绑定与同步仍留在登录页展示；部分失败不阻断进入主界面，摘要交给主界面 toast
            _loginStage.value = LoginStage.BIND_MOODLE
            _busy.value = "正在绑定砺儒云密钥"
            val tokenResult = container.session.fetchOrResetMoodleToken()
            _moodleToken.value = container.vault.moodleWsToken

            _loginStage.value = LoginStage.SYNC
            _busy.value = "正在同步本学期数据"
            val outcome = runCatching { container.sync.syncAllStrict() }
            updateSyncFailures(outcome)
            _busy.value = null
            syncIdentity()
            outcome.getOrNull()?.let { if (it.failures.size < SyncOutcome.CORE_MODULES) container.settings.markSynced() }

            val summary = when {
                outcome.isFailure -> "登录成功，同步未完成：${outcome.exceptionOrNull()?.message ?: "网络异常"}"
                tokenResult.isFailure && outcome.getOrNull()?.failures?.isNotEmpty() == true ->
                    "登录成功，砺儒云绑定失败，可在「我的」中手动绑定"
                else -> describe(outcome.getOrThrow(), prefix = "登录成功")
            }

            // 对勾画完再切换，保证用户看到完成态
            _loginStage.value = LoginStage.DONE
            delay(LoginDoneHoldMs)
            // 保持 DONE：登录页滑走期间胶囊不弹回按钮；退出登录时再重置为 IDLE
            _session.value = SessionState.LoggedIn(account.trim())
            _message.value = summary
            afterSync(outcome.getOrNull())
        }
    }

    /** 登录页输入变化时清除错误文案。 */
    fun clearLoginError() {
        _loginError.value = null
        if (_loginStage.value == LoginStage.FAILED) _loginStage.value = LoginStage.IDLE
    }

    fun refreshAll() {
        if (_busy.value != null) return
        viewModelScope.launch {
            _busy.value = "正在同步本学期数据"
            _syncFailureSummary.value = null
            val outcome = runCatching { container.sync.syncAllStrict() }
            updateSyncFailures(outcome)
            _syncFailureSummary.value = outcome.fold(
                onSuccess = { result ->
                    result.failures.takeIf { it.isNotEmpty() }?.keys
                        ?.joinToString("、") { it.label }?.let { "同步失败：$it" }
                },
                onFailure = { "同步失败：${it.message ?: "网络异常"}" }
            )
            _busy.value = null
            syncIdentity()
            outcome.getOrNull()?.let { if (it.failures.size < SyncOutcome.CORE_MODULES) container.settings.markSynced() }
            outcome.getOrNull()?.takeIf { it.failures.isEmpty() }?.let {
                _message.value = describe(it, prefix = "同步完成")
            }
            if (_selectedTerm.value != currentTerm) loadTerm(_selectedTerm.value)
            afterSync(outcome.getOrNull())
        }
    }

    /** 同步之后：刷新桌面小组件；有新成绩或学业情况从未拉取过时静默重拉学业情况；重新探测学生评价与本学期教材。 */
    private fun afterSync(outcome: SyncOutcome?) {
        com.azur.scnujw.widget.WidgetUpdater.refreshAll(app)
        probeEvaluation()
        refreshTextbooks(term = currentTerm, force = true, silent = true)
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

    /** 学业情况：慢接口。[silent] 为 true 时失败不提示（后台静默重拉）。 */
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
            _academicLoading.value = false
            if (!silent && academicFailure.value == null) _message.value = "学业情况已更新"
        }
    }

    /** 电子证明（校务行）：只读，数据只在内存。 */
    val certificate = container.certificate.state
    val certificatePreviews = container.certificate.previews
    val certificateDownloads = container.certificate.downloads

    /** 打开电子证明页时调用：已有结果不重复请求；[force] 为 true 时（刷新按钮）重新拉取。 */
    fun refreshCertificate(force: Boolean = false) {
        viewModelScope.launch { container.certificate.refresh(force) }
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

    /** 打开收件箱时静默刷新一次筛选结果；失败保留本地缓存。 */
    fun refreshFiltered() {
        viewModelScope.launch { runCatching { container.extras.refreshFiltered() } }
    }

    /** 刷新评教列表与统计（静默）；失败时保留上一次结果。 */
    fun probeEvaluation() = evaluationVm.refresh()

    /**
     * 拉取教材基础信息（只读）。
     * [force] 为 false 时，若该学期已拉取过且无报错则不重复请求；[silent] 为 true 时静默刷新不弹提示。
     */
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
                }
            )
        }
    }

    /** 当前学期课表导出为 .ics，写入用户选择的位置（系统文件选择器返回的 Uri）。 */
    fun exportTimetable(uri: Uri) {
        viewModelScope.launch {
            val result = runCatching {
                val ics = IcsExporter.export(termCourses.value, currentTerm, settings.value.semesterStartEpochDay)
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

    fun icsFileName(): String = IcsExporter.fileName(currentTerm)

    /** 当前学期课表 PDF：教务服务端生成，原样写入用户选择的位置。 */
    fun exportTimetablePdf(uri: Uri) {
        viewModelScope.launch {
            _message.value = "正在生成课表 PDF"
            val result = runCatching {
                val bytes = container.academic.fetchSchedulePdf(currentTerm)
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

    fun pdfFileName(): String = "课表-${currentTerm.shortLabel}.pdf"

    /** 成绩详情：按课程 id 缓存在内存，不落库。 */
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
                    _gradeDetailErrors.update { it + (grade.id to (error.message ?: "成绩详情查询失败")) }
                }
            )
        }
    }

    fun resetMoodleToken() {
        if (_busy.value != null) return
        viewModelScope.launch {
            _busy.value = "正在重置砺儒云密钥"
            val result = container.session.fetchOrResetMoodleToken(forceReset = true)
            if (result.isSuccess) {
                _moodleToken.value = container.vault.moodleWsToken
                runCatching { container.moodle.refresh() }
                _message.value = "砺儒云密钥已重置"
            } else {
                _message.value = "密钥重置失败：${result.exceptionOrNull()?.message ?: "网络异常"}"
            }
            _busy.value = null
        }
    }

    fun saveMoodleTokenManually(raw: String) {
        val saved = container.session.saveMoodleTokenManually(raw)
        if (saved) {
            _moodleToken.value = container.vault.moodleWsToken
            viewModelScope.launch {
                val result = runCatching { container.moodle.refresh() }
                _message.value = if (result.isSuccess) {
                    "砺儒云密钥已保存，作业已刷新"
                } else {
                    "密钥已保存，刷新失败：${result.exceptionOrNull()?.message ?: "网络异常"}"
                }
            }
        } else {
            _message.value = "密钥格式无效，需为 32 位十六进制"
        }
    }

    fun probeSelection() {
        if (_busy.value != null) return
        viewModelScope.launch {
            _busy.value = "正在探测选课入口"
            val result = runCatching { container.academic.probeSelectionOpen() }
            _busy.value = null
            _selectionOpen.value = result.getOrNull()
            if (result.isFailure) {
                _message.value = "选课入口探测失败：${result.exceptionOrNull()?.message ?: "网络异常"}"
            }
        }
    }

    /** 切换查看学期：非当前学期按需单独查询，不参与后台同步。 */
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
        } finally {
            termQueries.update { it - term }
        }
    }

    fun setHideFreeDays(value: Boolean) = container.settings.setHideFreeDays(value)
    fun setNotifyGrades(value: Boolean) = container.settings.setNotifyGrades(value)
    fun setNotifyExams(value: Boolean) = container.settings.setNotifyExams(value)
    fun setNotifyAssignments(value: Boolean) = container.settings.setNotifyAssignments(value)
    fun setNotifyAnnouncements(value: Boolean) = container.settings.setNotifyAnnouncements(value)
    fun setNotifyMessages(value: Boolean) = container.settings.setNotifyMessages(value)
    fun markRailHintSeen() = container.settings.markRailHintSeen()

    /** 砺儒云作业与公告合并为一个通知开关。 */
    fun setNotifyMoodle(value: Boolean) {
        container.settings.setNotifyAssignments(value)
        container.settings.setNotifyAnnouncements(value)
    }

    fun resetSemesterStart() = container.settings.resetSemesterStart()

    /** 设定开学首周周一。 */
    fun setSemesterStart(epochDay: Long) = container.settings.setSemesterStart(epochDay)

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

    /**
     * 检查更新：[manual] 为 false（启动时）失败静默，只有发现新版本才弹层；
     * 手动检查时把「已是最新」与失败原因写进底部提示。
     */
    fun checkUpdate(manual: Boolean = false) {
        val current = _update.value
        if (current is UpdateState.Checking || current is UpdateState.Downloading) return
        viewModelScope.launch {
            _update.value = UpdateState.Checking
            when (val result = container.updater.check()) {
                is AppUpdater.Check.Newer -> _update.value = UpdateState.Available(result.release)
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

    /** 下载新版本并拉起系统安装界面。 */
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

    /** 收起更新弹层；下载中不允许关闭。 */
    fun dismissUpdate() {
        if (_update.value !is UpdateState.Downloading) _update.value = UpdateState.Idle
    }

    fun logout() {
        container.session.cookieJar.clear()
        container.certificate.clear()
        container.vault.clearAll()
        _moodleToken.value = ""
        _studentName.value = ""
        _selectedTerm.value = currentTerm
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
        // 退出动画已在主界面播完；不再写入 toast，避免下次登录后残留「已退出登录」
        _message.value = null
        _loginError.value = null
        _loginStage.value = LoginStage.IDLE
        com.azur.scnujw.widget.WidgetUpdater.refreshAll(app)
    }

    fun clearMessage() {
        _message.value = null
    }

    private fun syncIdentity() {
        _studentName.value = container.vault.studentName
        _moodleToken.value = container.vault.moodleWsToken
    }

    companion object {
        fun factory(app: ScnuApplication) = viewModelFactory {
            initializer { ScnuViewModel(app) }
        }
    }
}
