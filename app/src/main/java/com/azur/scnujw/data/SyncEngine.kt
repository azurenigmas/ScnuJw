package com.azur.scnujw.data

import com.azur.scnujw.data.local.SyncDiff
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

enum class SyncModule(val label: String) {
    TIMETABLE("课表"), GRADES("成绩"), EXAMS("考试"), MOODLE("砺儒云"), MESSAGES("消息")
}

/**
 * 同步结果：新增项 + 各模块失败原因（为空表示全部成功）。
 */
data class SyncOutcome(
    val diff: SyncDiff,
    val failures: Map<SyncModule, String>,
    /** 有新成绩：学业情况需要静默重拉。 */
    val academicStale: Boolean = false
) {
    companion object {
        /** 参与统计的核心模块数：课表 / 成绩 / 考试 / 砺儒云 / 消息。 */
        const val CORE_MODULES = 5
    }
}

/**
 * 当前学期同步：课表 / 成绩（含第二类课）/ 考试 / 砺儒云 / 教务消息。
 * 每个模块独立执行，单点失败不阻断其余模块。
 * 学业情况为约 30 秒的慢接口，不在这里拉取，由调用方按 academicStale 决定是否重拉。
 */
class SyncEngine(
    private val academic: AcademicRepository,
    private val moodle: MoodleRepository,
    private val extras: ExtrasRepository
) {

    /** 后台巡检使用。 */
    suspend fun syncAllLenient(): SyncOutcome = syncCurrentTerm()

    /** 手动同步使用：返回逐项失败原因，由界面提示。 */
    suspend fun syncAllStrict(): SyncOutcome = syncCurrentTerm()

    private suspend fun syncCurrentTerm(): SyncOutcome = withContext(Dispatchers.IO) {
        val term = SemesterMath.currentTerm()
        var diff = SyncDiff()
        val failures = mutableMapOf<SyncModule, String>()

        runCatching { academic.refreshTimetable(term) }
            .onFailure { failures[SyncModule.TIMETABLE] = it.message ?: "网络异常" }
        runCatching { academic.refreshGrades(term) }
            .onSuccess { diff += it }
            .onFailure { failures[SyncModule.GRADES] = it.message ?: "网络异常" }
        // 第二类课随成绩模块拉取，失败不计入失败摘要（多数学生没有记录，接口也可能未开放）
        runCatching { extras.refreshSecondClass() }
        runCatching { academic.refreshExams(term) }
            .onSuccess { diff += it }
            .onFailure { failures[SyncModule.EXAMS] = it.message ?: "网络异常" }
        runCatching { moodle.refresh() }
            .onSuccess { diff += it }
            .onFailure { failures[SyncModule.MOODLE] = it.message ?: "网络异常" }
        runCatching { extras.refreshMessages() }
            .onSuccess { diff += it }
            .onFailure { failures[SyncModule.MESSAGES] = it.message ?: "网络异常" }
        // 选课筛选结果随消息拉取，失败不计入失败摘要（非选课期接口可能无数据或未开放）
        runCatching { extras.refreshFiltered() }

        SyncOutcome(diff, failures, academicStale = diff.newGrades.isNotEmpty())
    }
}
