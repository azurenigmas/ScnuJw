package com.azur.scnujw.data.local

import androidx.room.Entity
import androidx.room.PrimaryKey

@Entity(tableName = "courses")
data class Course(
    @PrimaryKey val id: String,
    val name: String,
    val code: String,
    val dayOfWeek: Int,
    val startSection: Int,
    val endSection: Int,
    val weekMask: Int,
    val weeksText: String,
    val room: String,
    val campus: String,
    val teacher: String,
    val credit: String,
    val category: String,
    val examMode: String,
    val className: String,
    val xnm: String,
    val xqm: String
)

@Entity(tableName = "grades")
data class Grade(
    @PrimaryKey val id: String,
    val name: String,
    val code: String,
    val score: String,
    val scoreValue: Double,
    val gpa: Double,
    val credit: Double,
    val courseType: String,
    val examMode: String,
    val xnm: String,
    val xqm: String,
    /** 教学班 ID 与学生 ID：查成绩详情（cjcx_cxCjxqGjh）用，列表接口的 jxb_id / xh_id。 */
    val jxbId: String = "",
    val xhId: String = ""
)

@Entity(tableName = "exams")
data class Exam(
    @PrimaryKey val id: String,
    val name: String,
    val timeText: String,
    val timestamp: Long,
    val location: String,
    val seat: String,
    val examType: String,
    val xnm: String,
    val xqm: String
)

@Entity(tableName = "moodle_courses")
data class MoodleCourse(
    @PrimaryKey val id: Long,
    val fullName: String,
    val shortName: String
)

@Entity(tableName = "moodle_assignments")
data class Assignment(
    @PrimaryKey val id: String,
    val courseId: Long,
    val courseName: String,
    val name: String,
    val intro: String,
    val dueDate: Long,
    val submitted: Boolean,
    val graded: Boolean = false,
    val gradeText: String = "",
    val attachmentsJson: String? = null
)

data class AssignmentAttachment(
    val id: String,
    val name: String,
    val url: String,
    val size: Long,
    val mimeType: String
)

@Entity(tableName = "moodle_announcements")
data class Announcement(
    @PrimaryKey val id: String,
    val courseId: Long,
    val courseName: String,
    val subject: String,
    val author: String,
    val created: Long,
    val message: String
)

@Entity(tableName = "moodle_quizzes")
data class Quiz(
    @PrimaryKey val id: String,
    val courseId: Long,
    val courseName: String,
    val name: String,
    val openDate: Long,
    val closeDate: Long
)

@Entity(tableName = "moodle_files")
data class MoodleFile(
    @PrimaryKey val id: String,
    val courseId: Long,
    val courseName: String,
    val section: String,
    val fileName: String,
    val fileUrl: String,
    val size: Long,
    val mimeType: String
)

/**
 * 学业情况首页摘要。只保存一行（id 固定为 0），整表替换。
 * 学分合计由四个顶层模块求和得出，服务端不返回总计行。
 */
@Entity(tableName = "academic_overview")
data class AcademicOverview(
    @PrimaryKey val id: Int = 0,
    val gpa: String,
    val plannedCount: Int,
    val passedCount: Int,
    val failedCount: Int,
    val notTakenCount: Int,
    val inProgressCount: Int,
    val extraPassedCount: Int,
    val extraFailedCount: Int,
    val statTime: String,
    val requiredCredits: Double,
    val earnedCredits: Double,
    val fetchedAt: Long
)

/**
 * 培养方案树节点。parentId 为空表示顶层模块（通识 / 大类 / 专业 / 实践）。
 * sortIndex 保持服务端顺序。
 */
@Entity(tableName = "curriculum_nodes")
data class CurriculumNode(
    @PrimaryKey val id: String,
    val parentId: String,
    val depth: Int,
    val sortIndex: Int,
    val name: String,
    val requiredCredits: Double,
    val earnedCredits: Double,
    val missingCredits: Double,
    val logic: String,
    val satisfied: Boolean,
    val courseTotal: Int,
    val coursePassed: Int
)

/** 培养方案叶子节点下的课程明细。 */
@Entity(tableName = "curriculum_courses")
data class CurriculumCourse(
    @PrimaryKey val id: String,
    val nodeId: String,
    val sortIndex: Int,
    val status: String,
    val termText: String,
    val code: String,
    val name: String,
    val credit: String,
    val bestScore: String,
    val gpa: String,
    val suggestedTerm: String
)

/** 第二类课成绩。xnm / xqm 已规范化为与主成绩相同的取值（2025 / 3、12）。 */
@Entity(tableName = "second_class_grades")
data class SecondClassGrade(
    @PrimaryKey val id: String,
    val xnm: String,
    val xqm: String,
    val termText: String,
    val code: String,
    val name: String,
    val className: String,
    val teacher: String,
    val college: String,
    val hours: String,
    val score: String,
    val remark: String,
    val category: String,
    val belonging: String
)

/**
 * 教务「待阅 / 已阅」消息（调课、停课提醒等）。
 * 服务端无消息 ID，id = SHA-256(title + content + createdAt)。
 * seenAt 只记录 App 内是否看过，不回写服务端。
 */
@Entity(tableName = "jwxt_messages")
data class JwxtMessage(
    @PrimaryKey val id: String,
    val title: String,
    val content: String,
    val role: String,
    val createdAt: String,
    val read: Boolean,
    val seenAt: Long = 0L
)

/**
 * 选课筛选结果（N253513，被筛掉的教学班）。只读查询，进收件箱「筛选」分段。
 * 服务端无 ID，id = 课程号 | 教学班 | 选课时间 | 课程名。seenAt 只记录 App 内是否看过。
 */
@Entity(tableName = "filtered_courses")
data class FilteredCourse(
    @PrimaryKey val id: String,
    val name: String,
    val code: String,
    val teacher: String,
    val className: String,
    val time: String,
    val place: String,
    val mode: String,
    val selectedAt: String,
    val seenAt: Long = 0L
)

/**
 * 课程教材基础信息（N253545，只读展示教材名称、版本/版次、作者、出版社、ISBN 等，不提供预订渠道）。
 */
@Entity(tableName = "textbooks")
data class Textbook(
    @PrimaryKey val id: String,
    val xnm: String,
    val xqm: String,
    val courseName: String,
    val courseCode: String,
    val className: String,
    val teacher: String,
    val bookName: String,
    val author: String,
    val publisher: String,
    val edition: String,
    val isbn: String,
    val publishDate: String,
    val price: String,
    val category: String
)

/**
 * 一次同步得到的新增项集合，用于通知差量。
 */
data class SyncDiff(
    val newGrades: List<Grade> = emptyList(),
    val newExams: List<Exam> = emptyList(),
    val newAssignments: List<Assignment> = emptyList(),
    val newAnnouncements: List<Announcement> = emptyList(),
    val newMessages: List<JwxtMessage> = emptyList()
) {
    val isEmpty: Boolean
        get() = newGrades.isEmpty() && newExams.isEmpty() &&
            newAssignments.isEmpty() && newAnnouncements.isEmpty() && newMessages.isEmpty()

    operator fun plus(other: SyncDiff) = SyncDiff(
        newGrades = newGrades + other.newGrades,
        newExams = newExams + other.newExams,
        newAssignments = newAssignments + other.newAssignments,
        newAnnouncements = newAnnouncements + other.newAnnouncements,
        newMessages = newMessages + other.newMessages
    )
}
