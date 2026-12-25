package com.azur.scnujw.data

import com.azur.scnujw.data.local.AcademicOverview
import com.azur.scnujw.data.local.AppDatabase
import com.azur.scnujw.data.local.CurriculumCourse
import com.azur.scnujw.data.local.CurriculumNode
import com.azur.scnujw.data.local.FilteredCourse
import com.azur.scnujw.data.local.JwxtMessage
import com.azur.scnujw.data.local.SecondClassGrade
import com.azur.scnujw.data.local.SyncDiff
import com.azur.scnujw.data.local.Textbook
import com.azur.scnujw.data.network.EvaluationStatus
import com.azur.scnujw.data.network.JwxtExtrasApi
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.withContext

/**
 * 教务扩展数据：学业情况、第二类课、待阅消息落库与差量；学生评价探测不落库。
 */
class ExtrasRepository(
    private val db: AppDatabase,
    private val api: JwxtExtrasApi
) {

    fun observeOverview(): Flow<AcademicOverview?> = db.academicProgressDao().observeOverview()
    fun observeCurriculumNodes(): Flow<List<CurriculumNode>> = db.academicProgressDao().observeNodes()
    fun observeCurriculumCourses(): Flow<List<CurriculumCourse>> = db.academicProgressDao().observeCourses()
    fun observeSecondClass(): Flow<List<SecondClassGrade>> = db.secondClassGradeDao().observeAll()
    fun observeMessages(): Flow<List<JwxtMessage>> = db.jwxtMessageDao().observeAll()

    /** 学业情况：慢接口（约 30 秒）。树抓取失败时只更新摘要，保留旧树；返回树的失败原因。 */
    suspend fun refreshAcademic(): String? = withContext(Dispatchers.IO) {
        val snapshot = api.fetchAcademic()
        db.academicProgressDao().replaceAll(snapshot.overview, snapshot.nodes, snapshot.courses)
        snapshot.treeError
    }

    /** 第二类课：全部学年整表替换，显示时再按学期过滤。 */
    suspend fun refreshSecondClass(): Int = withContext(Dispatchers.IO) {
        val items = api.fetchSecondClassGrades()
        db.secondClassGradeDao().replaceAll(items)
        items.size
    }

    /**
     * 待阅 / 已阅消息。只对待阅里的新条目发通知；
     * 本地库为空（首次同步或刚清库）时不通知，避免把历史消息当成新消息。
     */
    suspend fun refreshMessages(): SyncDiff = withContext(Dispatchers.IO) {
        val dao = db.jwxtMessageDao()
        val oldIds = dao.allIds().toSet()
        val batch = api.fetchMessages()
        dao.replaceGroup(read = false, items = batch.unread)
        batch.read?.let { dao.replaceGroup(read = true, items = it) }
        val fresh = if (oldIds.isEmpty()) emptyList() else batch.unread.filter { it.id !in oldIds }
        SyncDiff(newMessages = fresh)
    }

    suspend fun markMessageSeen(id: String) = withContext(Dispatchers.IO) {
        db.jwxtMessageDao().markSeen(id, System.currentTimeMillis())
    }

    suspend fun markAllMessagesSeen() = withContext(Dispatchers.IO) {
        val now = System.currentTimeMillis()
        db.jwxtMessageDao().markAllSeen(now)
        db.filteredCourseDao().markAllSeen(now)
    }

    fun observeFiltered(): Flow<List<FilteredCourse>> = db.filteredCourseDao().observeAll()

    /** 选课筛选结果：整表替换，保留本地已看标记。不发通知。 */
    suspend fun refreshFiltered(): Int = withContext(Dispatchers.IO) {
        val items = api.fetchFilteredCourses()
        db.filteredCourseDao().replaceAll(items)
        items.size
    }

    suspend fun markFilteredSeen(id: String) = withContext(Dispatchers.IO) {
        db.filteredCourseDao().markSeen(id, System.currentTimeMillis())
    }

    suspend fun probeEvaluation(): EvaluationStatus = api.probeEvaluation()

    fun observeTextbooks(): Flow<List<Textbook>> = db.textbookDao().observeAll()

    /** 课程教材基础信息（只读，按学期落库；接口未返回任课教师时尝试用同学期课表兜底）。 */
    suspend fun refreshTextbooks(term: Term): Int = withContext(Dispatchers.IO) {
        val raw = api.fetchTextbooks(term)
        val items = if (raw.any { it.teacher.isBlank() }) {
            val courses = db.courseDao().getTerm(term.xnm, term.xqm)
            if (courses.isEmpty()) raw else raw.map { book ->
                if (book.teacher.isNotBlank()) book
                else book.copy(teacher = resolveTeacherFromTimetable(book, courses))
            }
        } else {
            raw
        }
        db.textbookDao().replaceForTerm(term.xnm, term.xqm, items)
        items.size
    }

    private fun resolveTeacherFromTimetable(book: Textbook, courses: List<com.azur.scnujw.data.local.Course>): String {
        val byClass = if (book.className.isNotBlank()) {
            courses.filter { it.className == book.className }
        } else emptyList()
        val byCode = if (byClass.isEmpty() && book.courseCode.isNotBlank()) {
            courses.filter { it.code == book.courseCode }
        } else emptyList()
        val byName = if (byClass.isEmpty() && byCode.isEmpty() && book.courseName.isNotBlank()) {
            val target = com.azur.scnujw.util.DisplayTextFormatter.cleanCourseName(book.courseName)
            courses.filter {
                com.azur.scnujw.util.DisplayTextFormatter.cleanCourseName(it.name)
                    .equals(target, ignoreCase = true)
            }
        } else emptyList()
        val matched = byClass.ifEmpty { byCode.ifEmpty { byName } }
        return matched.mapNotNull { it.teacher.takeIf(String::isNotBlank) }
            .distinct()
            .joinToString("、")
    }
}
