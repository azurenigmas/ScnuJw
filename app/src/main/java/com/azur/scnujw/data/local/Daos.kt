package com.azur.scnujw.data.local

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Transaction
import kotlinx.coroutines.flow.Flow

@Dao
abstract class CourseDao {
    @Query("SELECT * FROM courses")
    abstract fun observeAll(): Flow<List<Course>>

    @Query("SELECT * FROM courses WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun getTerm(xnm: String, xqm: String): List<Course>

    @Query("SELECT id FROM courses WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun idsForTerm(xnm: String, xqm: String): List<String>

    @Query("DELETE FROM courses WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun deleteTerm(xnm: String, xqm: String)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<Course>)

    @Transaction
    open suspend fun replaceTerm(xnm: String, xqm: String, items: List<Course>) {
        deleteTerm(xnm, xqm)
        if (items.isNotEmpty()) insertAll(items)
    }
}

@Dao
abstract class GradeDao {
    @Query("SELECT * FROM grades")
    abstract fun observeAll(): Flow<List<Grade>>

    @Query("SELECT * FROM grades WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun observeSnapshotForTerm(xnm: String, xqm: String): List<Grade>

    @Query("SELECT id FROM grades")
    abstract suspend fun allIds(): List<String>

    @Query("SELECT id FROM grades WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun idsForTerm(xnm: String, xqm: String): List<String>

    @Query("SELECT COUNT(*) FROM grades WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun countForTerm(xnm: String, xqm: String): Int

    @Query("DELETE FROM grades WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun deleteTerm(xnm: String, xqm: String)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<Grade>)

    @Transaction
    open suspend fun replaceTerm(xnm: String, xqm: String, items: List<Grade>) {
        deleteTerm(xnm, xqm)
        if (items.isNotEmpty()) insertAll(items)
    }
}

@Dao
abstract class ExamDao {
    @Query("SELECT * FROM exams")
    abstract fun observeAll(): Flow<List<Exam>>

    @Query("SELECT * FROM exams WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun getTerm(xnm: String, xqm: String): List<Exam>

    @Query("SELECT id FROM exams")
    abstract suspend fun allIds(): List<String>

    @Query("SELECT id FROM exams WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun idsForTerm(xnm: String, xqm: String): List<String>

    @Query("SELECT COUNT(*) FROM exams WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun countForTerm(xnm: String, xqm: String): Int

    @Query("DELETE FROM exams WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun deleteTerm(xnm: String, xqm: String)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<Exam>)

    @Transaction
    open suspend fun replaceTerm(xnm: String, xqm: String, items: List<Exam>) {
        deleteTerm(xnm, xqm)
        if (items.isNotEmpty()) insertAll(items)
    }
}

@Dao
abstract class MoodleDao {
    @Query("SELECT * FROM moodle_courses ORDER BY fullName")
    abstract fun observeCourses(): Flow<List<MoodleCourse>>

    @Query("SELECT * FROM moodle_assignments ORDER BY dueDate")
    abstract fun observeAssignments(): Flow<List<Assignment>>

    @Query("SELECT * FROM moodle_announcements ORDER BY created DESC")
    abstract fun observeAnnouncements(): Flow<List<Announcement>>

    @Query("SELECT * FROM moodle_quizzes ORDER BY closeDate")
    abstract fun observeQuizzes(): Flow<List<Quiz>>

    @Query("SELECT * FROM moodle_files ORDER BY courseId, section")
    abstract fun observeFiles(): Flow<List<MoodleFile>>

    @Query("SELECT * FROM moodle_assignments WHERE submitted = 0 AND (dueDate = 0 OR dueDate >= :minDueMs) ORDER BY CASE WHEN dueDate = 0 THEN 1 ELSE 0 END, dueDate")
    abstract suspend fun pendingAssignments(minDueMs: Long): List<Assignment>

    @Query("SELECT id FROM moodle_assignments")
    abstract suspend fun assignmentIds(): List<String>

    @Query("SELECT id FROM moodle_announcements")
    abstract suspend fun announcementIds(): List<String>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertCourses(items: List<MoodleCourse>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAssignments(items: List<Assignment>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAnnouncements(items: List<Announcement>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertQuizzes(items: List<Quiz>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertFiles(items: List<MoodleFile>)

    @Query("DELETE FROM moodle_courses")
    abstract suspend fun clearCourses()

    @Query("DELETE FROM moodle_assignments")
    abstract suspend fun clearAssignments()

    @Query("DELETE FROM moodle_announcements")
    abstract suspend fun clearAnnouncements()

    @Query("DELETE FROM moodle_quizzes")
    abstract suspend fun clearQuizzes()

    @Query("DELETE FROM moodle_files")
    abstract suspend fun clearFiles()

    @Transaction
    open suspend fun replaceAll(
        courses: List<MoodleCourse>,
        assignments: List<Assignment>,
        announcements: List<Announcement>,
        quizzes: List<Quiz>,
        files: List<MoodleFile>
    ) {
        clearCourses(); clearAssignments(); clearAnnouncements(); clearQuizzes(); clearFiles()
        if (courses.isNotEmpty()) insertCourses(courses)
        if (assignments.isNotEmpty()) insertAssignments(assignments)
        if (announcements.isNotEmpty()) insertAnnouncements(announcements)
        if (quizzes.isNotEmpty()) insertQuizzes(quizzes)
        if (files.isNotEmpty()) insertFiles(files)
    }
}

@Dao
abstract class AcademicProgressDao {
    @Query("SELECT * FROM academic_overview WHERE id = 0")
    abstract fun observeOverview(): Flow<AcademicOverview?>

    @Query("SELECT * FROM curriculum_nodes ORDER BY depth, sortIndex")
    abstract fun observeNodes(): Flow<List<CurriculumNode>>

    @Query("SELECT * FROM curriculum_courses ORDER BY nodeId, sortIndex")
    abstract fun observeCourses(): Flow<List<CurriculumCourse>>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertOverview(item: AcademicOverview)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertNodes(items: List<CurriculumNode>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertCourses(items: List<CurriculumCourse>)

    @Query("DELETE FROM academic_overview")
    abstract suspend fun clearOverview()

    @Query("DELETE FROM curriculum_nodes")
    abstract suspend fun clearNodes()

    @Query("DELETE FROM curriculum_courses")
    abstract suspend fun clearCourses()

    /** 摘要必写；树为空时保留旧树（子请求失败时不清掉已有缓存）。 */
    @Transaction
    open suspend fun replaceAll(
        overview: AcademicOverview,
        nodes: List<CurriculumNode>,
        courses: List<CurriculumCourse>
    ) {
        clearOverview()
        insertOverview(overview)
        if (nodes.isNotEmpty()) {
            clearNodes(); clearCourses()
            insertNodes(nodes)
            if (courses.isNotEmpty()) insertCourses(courses)
        }
    }
}

@Dao
abstract class SecondClassGradeDao {
    @Query("SELECT * FROM second_class_grades ORDER BY xnm DESC, xqm DESC, name")
    abstract fun observeAll(): Flow<List<SecondClassGrade>>

    @Query("DELETE FROM second_class_grades")
    abstract suspend fun clear()

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<SecondClassGrade>)

    @Transaction
    open suspend fun replaceAll(items: List<SecondClassGrade>) {
        clear()
        if (items.isNotEmpty()) insertAll(items)
    }
}

@Dao
abstract class JwxtMessageDao {
    @Query("SELECT * FROM jwxt_messages ORDER BY createdAt DESC")
    abstract fun observeAll(): Flow<List<JwxtMessage>>

    @Query("SELECT id FROM jwxt_messages")
    abstract suspend fun allIds(): List<String>

    @Query("SELECT id, seenAt FROM jwxt_messages WHERE seenAt > 0")
    abstract suspend fun seenEntries(): List<SeenEntry>

    @Query("UPDATE jwxt_messages SET seenAt = :at WHERE id = :id AND seenAt = 0")
    abstract suspend fun markSeen(id: String, at: Long)

    /** 一键已读：只给待阅里还没看过的打本地标记，不回写服务端。 */
    @Query("UPDATE jwxt_messages SET seenAt = :at WHERE read = 0 AND seenAt = 0")
    abstract suspend fun markAllSeen(at: Long)

    @Query("DELETE FROM jwxt_messages WHERE read = :read")
    abstract suspend fun deleteByRead(read: Boolean)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<JwxtMessage>)

    /** 按待阅 / 已阅分别整组替换；保留本地已看过的标记。 */
    @Transaction
    open suspend fun replaceGroup(read: Boolean, items: List<JwxtMessage>) {
        val seen = seenEntries().associate { it.id to it.seenAt }
        deleteByRead(read)
        if (items.isNotEmpty()) {
            insertAll(items.map { m -> seen[m.id]?.let { m.copy(seenAt = it) } ?: m })
        }
    }
}

@Dao
abstract class FilteredCourseDao {
    @Query("SELECT * FROM filtered_courses ORDER BY selectedAt DESC, name")
    abstract fun observeAll(): Flow<List<FilteredCourse>>

    @Query("SELECT id, seenAt FROM filtered_courses WHERE seenAt > 0")
    abstract suspend fun seenEntries(): List<SeenEntry>

    @Query("UPDATE filtered_courses SET seenAt = :at WHERE id = :id AND seenAt = 0")
    abstract suspend fun markSeen(id: String, at: Long)

    @Query("UPDATE filtered_courses SET seenAt = :at WHERE seenAt = 0")
    abstract suspend fun markAllSeen(at: Long)

    @Query("DELETE FROM filtered_courses")
    abstract suspend fun clear()

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<FilteredCourse>)

    /** 整表替换；保留本地已看过的标记。 */
    @Transaction
    open suspend fun replaceAll(items: List<FilteredCourse>) {
        val seen = seenEntries().associate { it.id to it.seenAt }
        clear()
        if (items.isNotEmpty()) {
            insertAll(items.map { c -> seen[c.id]?.let { c.copy(seenAt = it) } ?: c })
        }
    }
}

data class SeenEntry(val id: String, val seenAt: Long)

@Dao
abstract class TextbookDao {
    @Query("SELECT * FROM textbooks ORDER BY courseName, bookName")
    abstract fun observeAll(): Flow<List<Textbook>>

    @Query("DELETE FROM textbooks WHERE xnm = :xnm AND xqm = :xqm")
    abstract suspend fun deleteForTerm(xnm: String, xqm: String)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    abstract suspend fun insertAll(items: List<Textbook>)

    @Transaction
    open suspend fun replaceForTerm(xnm: String, xqm: String, items: List<Textbook>) {
        deleteForTerm(xnm, xqm)
        if (items.isNotEmpty()) insertAll(items)
    }
}
