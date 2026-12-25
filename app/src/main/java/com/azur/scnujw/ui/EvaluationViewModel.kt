package com.azur.scnujw.ui

import com.azur.scnujw.data.network.EvalCourse
import com.azur.scnujw.data.network.EvalForm
import com.azur.scnujw.data.network.EvalStats
import com.azur.scnujw.data.network.EvaluationApi
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import java.util.concurrent.atomic.AtomicInteger

data class EvaluationUiState(
    val courses: List<EvalCourse> = emptyList(),
    val stats: EvalStats? = null,
    val loading: Boolean = false,
    val error: String? = null,
    val forms: Map<String, EvalForm> = emptyMap(),
    val preloadProgress: String? = null
) {
    val pending: Int get() = stats?.pending ?: courses.count { !it.submitted }
}

data class EvalFormState(
    val course: EvalCourse,
    val form: EvalForm? = null,
    val loading: Boolean = false,
    val error: String? = null,
    val scores: Map<Int, String> = emptyMap(),
    val comment: String = "",
    val initialScores: Map<Int, String> = emptyMap(),
    val initialComment: String = "",
    val saving: Boolean = false,
    val confirmSubmit: Boolean = false,
    val confirmDiscard: Boolean = false
) {
    val readOnly: Boolean get() = course.submitted
    val dirty: Boolean
        get() = !readOnly && form != null && (scores != initialScores || comment != initialComment)
}

const val EvalCommentLimit = 500
private const val FullAgreeLabel = "完全同意"

fun EvalForm.fullAgreeScores(): Map<Int, String> = indicators.withIndex().mapNotNull { (i, indicator) ->
    (indicator.options.firstOrNull { it.label == FullAgreeLabel } ?: indicator.options.firstOrNull())
        ?.let { i to it.id }
}.toMap()

private fun EvalForm.initialScores(): Map<Int, String> = indicators.withIndex().mapNotNull { (i, indicator) ->
    indicator.selected?.let { i to it }
}.toMap()

class EvaluationViewModel(
    private val scope: CoroutineScope,
    private val api: EvaluationApi,
    private val toast: (String) -> Unit,
    private val onNetworkError: (String?, () -> Unit) -> Unit = { _, _ -> }
) {
    private val _state = MutableStateFlow(EvaluationUiState())
    val state: StateFlow<EvaluationUiState> = _state.asStateFlow()

    private val _form = MutableStateFlow<EvalFormState?>(null)
    val form: StateFlow<EvalFormState?> = _form.asStateFlow()

    private var refreshJob: Job? = null

    fun refresh() {
        if (refreshJob?.isActive == true) return
        refreshJob = scope.launch {
            _state.update { it.copy(loading = true) }
            val stats = runCatching { api.fetchStats() }
            val courses = runCatching { api.fetchCourses() }
            val errMsg = courses.exceptionOrNull()?.let { it.message ?: "评价列表加载失败" }
            _state.update { s ->
                s.copy(
                    loading = false,
                    stats = stats.getOrNull() ?: s.stats,
                    courses = courses.getOrElse { s.courses },
                    error = errMsg
                )
            }
            if (errMsg != null) onNetworkError(errMsg) { refresh() }
            courses.getOrNull()?.let { preload(it) }
        }
    }

    /** 限制评价表预加载并发为 3，防止瞬间拥堵教务服务器。 */
    private suspend fun preload(courses: List<EvalCourse>) = coroutineScope {
        val todo = courses.filter { it.key !in _state.value.forms }
        if (todo.isEmpty()) return@coroutineScope
        val done = AtomicInteger(0)
        val semaphore = Semaphore(3)
        _state.update { it.copy(preloadProgress = "加载评价表单 0/${todo.size}...") }
        todo.map { course ->
            async {
                semaphore.withPermit {
                    runCatching { api.fetchForm(course) }.getOrNull()
                        ?.takeIf { it.indicators.isNotEmpty() }
                        ?.let { form -> _state.update { it.copy(forms = it.forms + (course.key to form)) } }
                }
                val n = done.incrementAndGet()
                _state.update { it.copy(preloadProgress = "加载评价表单 $n/${todo.size}...") }
            }
        }.awaitAll()
        _state.update { it.copy(preloadProgress = null) }
    }

    fun open(course: EvalCourse) {
        val cached = _state.value.forms[course.key]
        if (cached != null) {
            _form.value = EvalFormState(course = course).withForm(cached)
            return
        }
        _form.value = EvalFormState(course = course, loading = true)
        scope.launch { load(course) }
    }

    fun reload() {
        val course = _form.value?.course ?: return
        _form.update { it?.copy(loading = true, error = null) }
        scope.launch { load(course) }
    }

    private suspend fun load(course: EvalCourse) {
        val result = runCatching { api.fetchForm(course) }
        val errMsg = result.exceptionOrNull()?.let { it.message ?: "评价表加载失败" }
        _form.update { current ->
            if (current?.course?.key != course.key) current
            else result.fold(
                onSuccess = { current.withForm(it) },
                onFailure = { current.copy(loading = false, error = errMsg) }
            )
        }
        if (errMsg != null) onNetworkError(errMsg) { reload() }
        result.getOrNull()?.takeIf { it.indicators.isNotEmpty() }?.let { form ->
            _state.update { it.copy(forms = it.forms + (course.key to form)) }
        }
    }

    private fun EvalFormState.withForm(form: EvalForm): EvalFormState {
        val initScores = form.initialScores()
        val initComment = form.comment.take(EvalCommentLimit)
        return copy(
            form = form,
            loading = false,
            error = null,
            scores = initScores,
            comment = initComment,
            initialScores = initScores,
            initialComment = initComment,
            confirmDiscard = false
        )
    }

    fun requestDiscardConfirm() {
        _form.update { it?.copy(confirmDiscard = true) }
    }

    fun dismissDiscardConfirm() {
        _form.update { it?.copy(confirmDiscard = false) }
    }

    fun closeForm() {
        _form.value = null
    }

    fun setScore(index: Int, optionId: String) {
        _form.update { s -> if (s == null || s.readOnly || s.saving) s else s.copy(scores = s.scores + (index to optionId)) }
    }

    fun toggleAll() {
        _form.update { s ->
            val form = s?.form
            if (s == null || form == null || s.readOnly || s.saving) return@update s
            val target = form.fullAgreeScores()
            if (target.isNotEmpty() && s.scores == target) s.copy(scores = emptyMap()) else s.copy(scores = target)
        }
    }

    fun setComment(text: String) {
        _form.update { s -> if (s == null || s.readOnly || text.length > EvalCommentLimit) s else s.copy(comment = text) }
    }

    fun save() = write(submit = false)

    fun saveAndClose(onSaved: () -> Unit) {
        val s = _form.value ?: return
        val form = s.form ?: return
        if (s.readOnly || s.saving) return
        precheck(s, form)?.let { toast(it); return }
        _form.update { it?.copy(saving = true, confirmDiscard = false) }
        scope.launch {
            val result = runCatching { api.save(s.course, form, s.scores, s.comment) }
            val (ok, msg) = result.getOrElse { false to (it.message ?: "网络异常") }
            toast(if (ok) "草稿已保存" else "保存失败：$msg")
            _form.update { cur ->
                if (cur?.course?.key != s.course.key) cur
                else cur.copy(
                    saving = false,
                    initialScores = if (ok) cur.scores else cur.initialScores,
                    initialComment = if (ok) cur.comment else cur.initialComment
                )
            }
            if (ok) {
                _state.update { it.copy(forms = it.forms - s.course.key) }
                refresh()
                onSaved()
            }
        }
    }

    fun requestSubmit() {
        val s = _form.value ?: return
        val form = s.form ?: return
        if (s.readOnly || s.saving) return
        precheck(s, form)?.let { toast(it); return }
        val missing = form.indicators.withIndex()
            .filter { (i, indicator) -> indicator.required && s.scores[i].isNullOrBlank() }
            .map { it.value.title }
        if (missing.isNotEmpty()) {
            toast("还有 ${missing.size} 项必填指标未评：" + missing.joinToString("、"))
            return
        }
        _form.update { it?.copy(confirmSubmit = true) }
    }

    fun dismissConfirm() {
        _form.update { it?.copy(confirmSubmit = false) }
    }

    fun confirmSubmit() {
        _form.update { it?.copy(confirmSubmit = false) }
        write(submit = true)
    }

    private fun precheck(s: EvalFormState, form: EvalForm): String? = when {
        form.parentPjzbxmId.isBlank() -> "表单解析异常，请重新加载该课程"
        s.scores.values.none { it.isNotBlank() } -> "请至少完成一项评分"
        else -> null
    }

    private fun write(submit: Boolean) {
        val s = _form.value ?: return
        val form = s.form ?: return
        if (s.readOnly || s.saving) return
        if (!submit) precheck(s, form)?.let { toast(it); return }
        _form.update { it?.copy(saving = true) }
        scope.launch {
            val result = runCatching {
                if (submit) api.submit(s.course, form, s.scores, s.comment)
                else api.save(s.course, form, s.scores, s.comment)
            }
            val (ok, msg) = result.getOrElse { false to (it.message ?: "网络异常") }
            val verb = if (submit) "提交" else "保存"
            toast(if (ok) "${verb}成功" else "${verb}失败：$msg")
            _form.update { cur ->
                if (cur?.course?.key != s.course.key) cur
                else cur.copy(
                    saving = false,
                    course = if (ok) cur.course.copy(tjzt = if (submit) "1" else "0") else cur.course,
                    initialScores = if (ok) cur.scores else cur.initialScores,
                    initialComment = if (ok) cur.comment else cur.initialComment
                )
            }
            if (ok) {
                _state.update { it.copy(forms = it.forms - s.course.key) }
                refresh()
            }
        }
    }

    fun clear() {
        refreshJob?.cancel()
        _state.value = EvaluationUiState()
        _form.value = null
    }
}
