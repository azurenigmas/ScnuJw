package com.azur.scnujw.data

import com.azur.scnujw.data.local.SyncDiff
import com.azur.scnujw.data.network.AuthSessionManager
import com.azur.scnujw.data.network.SessionExpiredException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import java.time.LocalDate

enum class SyncModule(val label: String) {
    TIMETABLE("课表"), GRADES("成绩"), EXAMS("考试"), MOODLE("砺儒云"), MESSAGES("消息")
}

/**
 * 同步结果：新增项 + 各模块失败原因 + 需用户重新认证时的熔断原因。
 */
data class SyncOutcome(
    val diff: SyncDiff,
    val failures: Map<SyncModule, String>,
    val academicStale: Boolean = false,
    val authRequiresUserAction: String? = null
) {
    companion object {
        const val CORE_MODULES = 5
    }
}

/**
 * 当前学期并发同步：先预热一次教务会话（防止并发触发四次重登），再并行拉取课表 / 成绩 / 考试 / 砺儒云 / 消息。
 */
class SyncEngine(
    private val academic: AcademicRepository,
    private val moodle: MoodleRepository,
    private val extras: ExtrasRepository,
    private val session: AuthSessionManager
) {

    suspend fun syncAllLenient(today: LocalDate = LocalDate.now()): SyncOutcome = syncCurrentTerm(today)

    suspend fun syncAllStrict(today: LocalDate = LocalDate.now()): SyncOutcome = syncCurrentTerm(today)

    private suspend fun syncCurrentTerm(today: LocalDate): SyncOutcome = withContext(Dispatchers.IO) {
        val term = SemesterMath.currentTerm(today)
        var authBrokenReason: String? = null

        fun captureAuthError(t: Throwable): String {
            if (t is CancellationException) throw t
            if (t is SessionExpiredException && t.requiresUserAction) {
                authBrokenReason = t.message ?: "统一认证已失效，请重新登录"
            } else if (AuthSessionManager.isUserActionRequired(t.message)) {
                authBrokenReason = t.message ?: "统一认证已失效，请重新登录"
            }
            return t.message ?: "网络异常"
        }

        // 先预热一次 JWXT 会话，避免后续四个并发教务请求同时撞上重登互斥锁
        val prewarm = session.ensureJwxtSessionAlive()
        val prewarmError = prewarm.exceptionOrNull()
        val jwxtAuthFatal = prewarmError != null && (
            (prewarmError is SessionExpiredException && prewarmError.requiresUserAction) ||
                AuthSessionManager.isUserActionRequired(prewarmError.message)
            )
        if (jwxtAuthFatal) {
            authBrokenReason = prewarmError.message ?: "统一认证已失效，请重新登录"
        }

        coroutineScope {
            val timetableDeferred = async {
                if (jwxtAuthFatal) return@async Result.failure<Int>(prewarmError)
                runCatching { academic.refreshTimetable(term) }
            }
            val gradesDeferred = async {
                if (jwxtAuthFatal) return@async Result.failure<SyncDiff>(prewarmError)
                runCatching { academic.refreshGrades(term) }
            }
            val secondClassDeferred = async {
                if (jwxtAuthFatal) return@async Result.failure<Int>(prewarmError)
                runCatching { extras.refreshSecondClass() }
            }
            val examsDeferred = async {
                if (jwxtAuthFatal) return@async Result.failure<SyncDiff>(prewarmError)
                runCatching { academic.refreshExams(term) }
            }
            val moodleDeferred = async {
                runCatching { moodle.refresh() }
            }
            val messagesDeferred = async {
                if (jwxtAuthFatal) return@async Result.failure<SyncDiff>(prewarmError)
                runCatching { extras.refreshMessages() }
            }
            val filteredDeferred = async {
                if (jwxtAuthFatal) return@async Result.failure<Int>(prewarmError)
                runCatching { extras.refreshFiltered() }
            }

            var diff = SyncDiff()
            val failures = mutableMapOf<SyncModule, String>()

            timetableDeferred.await().onFailure { failures[SyncModule.TIMETABLE] = captureAuthError(it) }
            gradesDeferred.await()
                .onSuccess { diff += it }
                .onFailure { failures[SyncModule.GRADES] = captureAuthError(it) }
            secondClassDeferred.await()
            examsDeferred.await()
                .onSuccess { diff += it }
                .onFailure { failures[SyncModule.EXAMS] = captureAuthError(it) }
            moodleDeferred.await()
                .onSuccess { diff += it }
                .onFailure { failures[SyncModule.MOODLE] = captureAuthError(it) }
            messagesDeferred.await()
                .onSuccess { diff += it }
                .onFailure { failures[SyncModule.MESSAGES] = captureAuthError(it) }
            filteredDeferred.await()

            SyncOutcome(
                diff = diff,
                failures = failures,
                academicStale = diff.newGrades.isNotEmpty(),
                authRequiresUserAction = authBrokenReason
            )
        }
    }
}
