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
        db.courseDao().replaceTerm(term.xnm, term.xqm, courses)
        courses.size
    }

    /** 单学期成绩：整学期替换，返回新增项。 */
    suspend fun refreshGrades(term: Term): SyncDiff = withContext(Dispatchers.IO) {
        val oldIds = db.gradeDao().idsForTerm(term.xnm, term.xqm).toSet()
        val grades = jwxt.fetchGrades(term)
        db.gradeDao().replaceTerm(term.xnm, term.xqm, grades)
        SyncDiff(newGrades = grades.filter { it.id !in oldIds })
    }

    /** 单学期考试：整学期替换，返回新增项。 */
    suspend fun refreshExams(term: Term): SyncDiff = withContext(Dispatchers.IO) {
        val oldIds = db.examDao().idsForTerm(term.xnm, term.xqm).toSet()
        val exams = jwxt.fetchExams(term)
        db.examDao().replaceTerm(term.xnm, term.xqm, exams)
        SyncDiff(newExams = exams.filter { it.id !in oldIds })
    }

    /** 成绩与考试分别执行，一项失败不影响另一项；两项都失败才抛出。 */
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

    suspend fun probeSelectionOpen(): Boolean = withContext(Dispatchers.IO) {
        jwxt.probeSelectionOpen()
    }
}
