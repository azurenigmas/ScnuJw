package com.azur.scnujw.data

import com.azur.scnujw.data.local.AppDatabase
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.data.local.SyncDiff
import com.azur.scnujw.data.network.GradeDetailItem
import com.azur.scnujw.data.network.JwxtApi
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.withContext

class AcademicRepository(
    private val db: AppDatabase,
    private val jwxt: JwxtApi
) {

    fun observeCourses(): Flow<List<Course>> = db.courseDao().observeAll()
    fun observeGrades(): Flow<List<Grade>> = db.gradeDao().observeAll()
    fun observeExams(): Flow<List<Exam>> = db.examDao().observeAll()

    suspend fun hasData(term: Term): Boolean = withContext(Dispatchers.IO) {
        db.gradeDao().countForTerm(term.xnm, term.xqm) > 0 ||
            db.examDao().countForTerm(term.xnm, term.xqm) > 0
    }

    suspend fun refreshTimetable(term: Term) = withContext(Dispatchers.IO) {
        val courses = jwxt.fetchTimetable(term.xnm, term.xqm)
        if (courses.isEmpty() && db.courseDao().idsForTerm(term.xnm, term.xqm).isNotEmpty()) {
            error("教务返回空课表，已保留本地缓存")
        }
        db.courseDao().replaceTerm(term.xnm, term.xqm, courses)
        courses.size
    }

    /** 单学期成绩：整学期替换，按 (id, score) 差量比较并过滤「未出」占位记录。 */
    suspend fun refreshGrades(term: Term): SyncDiff = withContext(Dispatchers.IO) {
        val previous = db.gradeDao().observeSnapshotForTerm(term.xnm, term.xqm)
        val grades = jwxt.fetchGrades(term)
        db.gradeDao().replaceTerm(term.xnm, term.xqm, grades)
        SyncDiff(newGrades = filterNewGrades(previous, grades))
    }

    /** 单学期考试：整学期替换，返回新增项（本地为空时作为基线不发通知）。 */
    suspend fun refreshExams(term: Term): SyncDiff = withContext(Dispatchers.IO) {
        val oldIds = db.examDao().idsForTerm(term.xnm, term.xqm).toSet()
        val exams = jwxt.fetchExams(term)
        db.examDao().replaceTerm(term.xnm, term.xqm, exams)
        val fresh = if (oldIds.isEmpty()) emptyList() else exams.filter { it.id !in oldIds }
        SyncDiff(newExams = fresh)
    }

    suspend fun refreshTerm(term: Term): SyncDiff = withContext(Dispatchers.IO) {
        val grades = runCatching { refreshGrades(term) }
        val exams = runCatching { refreshExams(term) }
        if (grades.isFailure && exams.isFailure) {
            throw grades.exceptionOrNull() ?: IllegalStateException("查询失败")
        }
        (grades.getOrNull() ?: SyncDiff()) + (exams.getOrNull() ?: SyncDiff())
    }

    suspend fun fetchGradeDetail(grade: Grade): List<GradeDetailItem> = jwxt.fetchGradeDetail(grade)

    suspend fun fetchSchedulePdf(term: Term): ByteArray = jwxt.fetchSchedulePdf(term.xnm, term.xqm)

    companion object {
        /**
         * 判断有效的新出成绩：
         * - 忽略 score 为空或等于「未出」的占位条目；
         * - 按 (id, score) 差量比较，既不会在首次拉取「未出」时误报，也能在「未出」变为真实分数时触发通知；
         * - 当本地学期无历史记录（基线同步）时返回空列表，避免首次同步刷屏。
         */
        fun filterNewGrades(previous: List<Grade>, incoming: List<Grade>): List<Grade> {
            if (previous.isEmpty()) return emptyList()
            val prevScores = previous.associate { it.id to it.score.trim() }
            return incoming.filter { grade ->
                val score = grade.score.trim()
                if (score.isBlank() || score == "未出") return@filter false
                val oldScore = prevScores[grade.id]
                oldScore == null || oldScore.isBlank() || oldScore == "未出" || oldScore != score
            }
        }
    }
}
