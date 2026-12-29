package com.azur.scnujw.data

import androidx.core.text.HtmlCompat
import com.azur.scnujw.data.local.Announcement
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.AssignmentAttachment
import com.azur.scnujw.data.local.MoodleCourse
import com.azur.scnujw.data.local.MoodleDao
import com.azur.scnujw.data.local.MoodleFile
import com.azur.scnujw.data.local.Quiz
import com.azur.scnujw.data.local.SyncDiff
import com.azur.scnujw.data.network.AuthSessionManager
import com.azur.scnujw.data.network.MoodleApi
import com.azur.scnujw.data.network.array
import com.azur.scnujw.data.network.arrOrNull
import com.azur.scnujw.data.network.child
import com.azur.scnujw.data.network.long
import com.azur.scnujw.data.network.objOrNull
import com.azur.scnujw.data.network.text
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import org.jsoup.Jsoup
import org.jsoup.safety.Safelist
import java.time.LocalDate
import java.time.ZoneId
import java.util.UUID

enum class MoodleSection { FILES, ANNOUNCEMENTS }

/**
 * 砺儒云数据仓。
 *
 * V3 修复：
 * - Moodle 时间字段单位是「秒」，旧实现直接当毫秒与 System.currentTimeMillis() 比较，
 *   导致所有带截止时间的作业被时间窗过滤掉、剩余时间全部显示「已截止」。现统一换算为毫秒落库。
 * - 只取当前学期课程：优先 timeline「进行中」分类，失败回退按开课时间筛选。
 * - 批改反馈位于响应顶层 feedback，而非 lastattempt.feedback；兼容小组提交 teamsubmission。
 * - 测验 / 公告 / 课件单项失败时保留本地旧数据，不再整体失败。
 */
class MoodleRepository(
    private val dao: MoodleDao,
    private val api: MoodleApi,
    private val session: AuthSessionManager
) {
    private val _sectionErrors = MutableStateFlow<Map<MoodleSection, String>>(emptyMap())
    val sectionErrors = _sectionErrors.asStateFlow()


    fun observeCourses(): Flow<List<MoodleCourse>> = dao.observeCourses()
    fun observeAssignments(): Flow<List<Assignment>> = dao.observeAssignments()
    fun observeAnnouncements(): Flow<List<Announcement>> = dao.observeAnnouncements()
    fun observeQuizzes(): Flow<List<Quiz>> = dao.observeQuizzes()
    fun observeFiles(): Flow<List<MoodleFile>> = dao.observeFiles()

    suspend fun refresh(): SyncDiff = withContext(Dispatchers.IO) {
        if (api.token.isBlank()) {
            session.fetchOrResetMoodleToken().getOrThrow()
        }
        runCatching { fetchAndStore() }
            .recoverCatching { error ->
                val message = error.message.orEmpty()
                if (message.contains("invalidtoken", ignoreCase = true) ||
                    message.contains("invalid token", ignoreCase = true)
                ) {
                    // 不再静默自动重置 token，避免手机与电脑端互相顶号；引导用户在手机端手动重绑
                    error("砺儒云密钥已失效，请在「我的 → 砺儒云绑定」中点击一键重新绑定")
                } else {
                    throw error
                }
            }.getOrThrow()
    }

    private suspend fun fetchAndStore(): SyncDiff {
        val siteInfo = api.call("core_webservice_get_site_info").objOrNull()
            ?: error("砺儒云站点信息解析失败")
        val userId = siteInfo.text("userid").toLongOrNull() ?: 0L
        siteInfo.text("fullname").takeIf { it.isNotBlank() }?.let { session.vault.studentName = it }

        val courses = fetchCurrentCourses(userId)
        val names = courses.associate { it.id to it.fullName }
        val courseParams = courses.mapIndexed { index, course ->
            "courseids[$index]" to course.id.toString()
        }

        val termStartMs = currentTermStartMillis()
        val assignments = if (courseParams.isEmpty()) emptyList() else fetchAssignments(courseParams, names, termStartMs)
        val quizzesResult = runCatching {
            if (courseParams.isEmpty()) emptyList() else fetchQuizzes(courseParams, names, termStartMs)
        }
        val announcementsResult = runCatching {
            if (courseParams.isEmpty()) Feed(emptyList()) else fetchAnnouncements(courseParams, names, termStartMs)
        }
        val filesResult = runCatching { fetchFiles(courses) }
        val quizzes = quizzesResult.getOrElse { dao.observeQuizzes().first() }
        val announcements = announcementsResult.getOrNull()?.items ?: dao.observeAnnouncements().first()
        val files = filesResult.getOrNull()?.items ?: dao.observeFiles().first()

        val previousAssignmentIds = dao.assignmentIds().toSet()
        val previousAnnouncementIds = dao.announcementIds().toSet()

        dao.replaceAll(courses, assignments, announcements, quizzes, files)
        _sectionErrors.value = buildMap {
            (announcementsResult.exceptionOrNull() ?: announcementsResult.getOrNull()?.failure
                ?: quizzesResult.exceptionOrNull())?.let {
                put(MoodleSection.ANNOUNCEMENTS, it.message ?: "网络异常")
            }
            (filesResult.exceptionOrNull() ?: filesResult.getOrNull()?.failure)?.let {
                put(MoodleSection.FILES, it.message ?: "网络异常")
            }
        }

        return SyncDiff(
            newAssignments = if (previousAssignmentIds.isEmpty()) emptyList()
            else assignments.filter { it.id !in previousAssignmentIds },
            newAnnouncements = if (previousAnnouncementIds.isEmpty()) emptyList()
            else announcements.filter { it.id !in previousAnnouncementIds }
        )
    }

    /**
     * 当前学期课程：
     * 1. core_course_get_enrolled_courses_by_timeline_classification(inprogress)
     * 2. 回退 core_enrol_get_users_courses，并按 startdate / enddate 过滤到本学期
     */
    private suspend fun fetchCurrentCourses(userId: Long): List<MoodleCourse> {
        val timeline = runCatching {
            api.call(
                "core_course_get_enrolled_courses_by_timeline_classification",
                listOf("classification" to "inprogress", "limit" to "0", "offset" to "0")
            ).objOrNull()?.array("courses")
        }.getOrNull()

        val fromTimeline = timeline?.let { parseCourses(it, filterByTerm = false) }.orEmpty()
        if (fromTimeline.isNotEmpty()) return fromTimeline.take(24)

        val all = api.call(
            "core_enrol_get_users_courses",
            listOf("userid" to userId.toString(), "returnusercount" to "0")
        ).arrOrNull() ?: error("无法读取砺儒云课程")
        val filtered = parseCourses(all, filterByTerm = true)
        if (filtered.isNotEmpty()) return filtered.take(24)

        // 课程未配置开课时间时，退化为最近访问的若干门
        return all.mapNotNull { it.objOrNull() }
            .sortedByDescending { it.long("lastaccess") }
            .mapNotNull { toCourse(it) }
            .take(12)
    }

    private fun parseCourses(array: JsonArray, filterByTerm: Boolean): List<MoodleCourse> {
        val nowSec = System.currentTimeMillis() / 1000
        val termStartSec = currentTermStartMillis() / 1000
        return array.mapNotNull { element ->
            val item = element.objOrNull() ?: return@mapNotNull null
            if (item.text("hidden") == "1" || item.text("hidden") == "true") return@mapNotNull null
            if (filterByTerm) {
                val start = item.long("startdate")
                val end = item.long("enddate")
                val started = start in 1..nowSec
                val notEnded = end == 0L || end >= nowSec - 14L * 24 * 3600
                val thisTerm = start >= termStartSec - 45L * 24 * 3600
                if (!(started && notEnded && thisTerm)) return@mapNotNull null
            }
            toCourse(item)
        }.distinctBy { it.id }
    }

    private fun toCourse(item: JsonObject): MoodleCourse? {
        val id = item.long("id")
        if (id <= 1L) return null
        return MoodleCourse(
            id = id,
            fullName = item.text("fullname", "displayname"),
            shortName = item.text("shortname")
        )
    }

    private suspend fun fetchAssignments(
        courseParams: List<Pair<String, String>>,
        names: Map<Long, String>,
        termStartMs: Long
    ): List<Assignment> {
        val root = api.call("mod_assign_get_assignments", courseParams)
        val coursesArray = root.objOrNull()?.array("courses") ?: error("无法读取砺儒云作业")

        val base = coursesArray.flatMap { element ->
            val course = element.objOrNull() ?: return@flatMap emptyList()
            val courseId = course.long("id")
            val courseName = names[courseId] ?: course.text("fullname")
            val list = course.array("assignments") ?: return@flatMap emptyList()
            list.mapNotNull { assignElement ->
                val assign = assignElement.objOrNull() ?: return@mapNotNull null
                val assignId = assign.long("id")
                if (assignId == 0L) return@mapNotNull null
                val due = assign.long("duedate").secondsToMillis()
                val opened = assign.long("allowsubmissionsfromdate").secondsToMillis()
                Assignment(
                    id = "assign-$assignId",
                    courseId = courseId,
                    courseName = courseName,
                    name = assign.text("name"),
                    intro = if (assign.long("introformat") == 2L) assign.text("intro").trim()
                    else HtmlCompat.fromHtml(
                        Jsoup.clean(assign.text("intro"), Safelist.basic()),
                        HtmlCompat.FROM_HTML_MODE_LEGACY
                    ).toString().trim(),
                    dueDate = due,
                    submitted = false,
                    attachmentsJson = JsonArray(assignmentAttachments(assignId, assign).map { file ->
                        buildJsonObject {
                            put("id", file.id)
                            put("name", file.name)
                            put("url", file.url)
                            put("size", file.size)
                            put("mimeType", file.mimeType)
                        }
                    }).toString()
                ) to opened
            }
        }

        val relevant = base
            .filter { (assignment, opened) ->
                when {
                    assignment.dueDate > 0L -> assignment.dueDate >= termStartMs
                    opened > 0L -> opened >= termStartMs
                    else -> true
                }
            }
            .map { it.first }
            .sortedBy { if (it.dueDate == 0L) Long.MAX_VALUE else it.dueDate }
            .take(60)

        return coroutineScope {
            relevant.chunked(6).flatMap { chunk ->
                chunk.map { assignment -> async { withStatus(assignment) } }.awaitAll()
            }
        }
    }

    private fun assignmentAttachments(assignId: Long, assignment: JsonObject): List<AssignmentAttachment> =
        (assignment.array("introattachments").orEmpty() + assignment.array("introfiles").orEmpty())
            .mapNotNull { entry ->
                val file = entry.objOrNull() ?: return@mapNotNull null
                val url = api.assignmentFileUrl(file.text("fileurl")) ?: return@mapNotNull null
                val name = file.text("filename").takeIf { it.isNotBlank() } ?: return@mapNotNull null
                AssignmentAttachment(
                    id = "attachment-$assignId-${UUID.nameUUIDFromBytes(url.toByteArray(Charsets.UTF_8))}",
                    name = name,
                    url = url,
                    size = file.long("filesize"),
                    mimeType = file.text("mimetype")
                )
            }.distinctBy { it.url }

    private suspend fun withStatus(assignment: Assignment): Assignment {
        val assignId = assignment.id.removePrefix("assign-")
        val statusRoot = runCatching {
            api.call(
                "mod_assign_get_submission_status",
                listOf("assignid" to assignId)
            ).objOrNull()
        }.getOrNull() ?: return assignment

        val lastAttempt = statusRoot.child("lastattempt")
        val submission = lastAttempt?.child("submission")
            ?.takeIf { it.text("status").isNotBlank() }
            ?: lastAttempt?.child("teamsubmission")
        val submissionStatus = submission?.text("status").orEmpty()
        val gradingStatus = lastAttempt?.text("gradingstatus").orEmpty()
        val feedback = statusRoot.child("feedback")
        val gradeText = plainText(feedback?.text("gradefordisplay").orEmpty())
        return assignment.copy(
            submitted = submissionStatus.equals("submitted", ignoreCase = true),
            graded = gradingStatus.equals("graded", ignoreCase = true) || gradeText.isNotBlank(),
            gradeText = gradeText
        )
    }

    private suspend fun fetchQuizzes(
        courseParams: List<Pair<String, String>>,
        names: Map<Long, String>,
        termStartMs: Long
    ): List<Quiz> {
        val root = api.call("mod_quiz_get_quizzes_by_courses", courseParams)
        val quizzes = root.objOrNull()?.array("quizzes") ?: return emptyList()
        return quizzes.mapNotNull { element ->
            val item = element.objOrNull() ?: return@mapNotNull null
            val id = item.long("id")
            if (id == 0L) return@mapNotNull null
            val courseId = item.long("course")
            Quiz(
                id = "quiz-$id",
                courseId = courseId,
                courseName = names[courseId] ?: item.text("coursename"),
                name = item.text("name"),
                openDate = item.long("timeopen").secondsToMillis(),
                closeDate = item.long("timeclose").secondsToMillis()
            )
        }.filter { it.closeDate == 0L || it.closeDate >= termStartMs }
    }

    private suspend fun fetchAnnouncements(
        courseParams: List<Pair<String, String>>,
        names: Map<Long, String>,
        termStartMs: Long
    ): Feed<Announcement> {
        val forumsRoot = api.call("mod_forum_get_forums_by_courses", courseParams)
        val forums = forumsRoot.arrOrNull() ?: error("无法读取课程公告列表")
        val parsed = forums.mapNotNull { element ->
            val forum = element.objOrNull() ?: return@mapNotNull null
            val id = forum.long("id")
            if (id == 0L) return@mapNotNull null
            ForumRef(id = id, courseId = forum.long("course"), type = forum.text("type"))
        }
        val news = parsed.filter { it.type.equals("news", ignoreCase = true) }
        val targets = (if (news.isNotEmpty()) news else parsed).take(12)

        val result = coroutineScope {
            targets.chunked(4).flatMap { chunk ->
                chunk.map { forum -> async { forum.courseId to runCatching { discussionsOf(forum, names) } } }.awaitAll()
            }
        }
        val failedCourses = result.filter { it.second.isFailure }.map { it.first }.toSet()
        val cached = if (failedCourses.isEmpty()) emptyList()
        else dao.observeAnnouncements().first().filter { it.courseId in failedCourses }
        val announcements = (result.flatMap { it.second.getOrNull().orEmpty() } + cached)
            .filter { it.created == 0L || it.created >= termStartMs }
            .distinctBy { it.id }
            .sortedByDescending { it.created }
            .take(40)
        return Feed(announcements, result.firstNotNullOfOrNull { it.second.exceptionOrNull() })
    }

    private suspend fun discussionsOf(forum: ForumRef, names: Map<Long, String>): List<Announcement> {
        // Moodle 默认按最后发帖时间倒序。sortby 只用于旧版分页接口。
        val discussions = api.call(
            "mod_forum_get_forum_discussions",
            listOf(
                "forumid" to forum.id.toString(),
                "page" to "0",
                "perpage" to "10"
            )
        ).objOrNull()?.array("discussions") ?: error("无法读取课程公告")

        return discussions.take(10).mapNotNull { element ->
            val discussion = element.objOrNull() ?: return@mapNotNull null
            val id = discussion.long("discussion").takeIf { it > 0L } ?: discussion.long("id")
            if (id == 0L) return@mapNotNull null
            Announcement(
                id = "disc-$id",
                courseId = forum.courseId,
                courseName = names[forum.courseId].orEmpty(),
                subject = discussion.text("name", "subject"),
                author = discussion.text("userfullname"),
                created = discussion.long("created", "timemodified").secondsToMillis(),
                message = plainText(discussion.text("message")).take(600)
            )
        }
    }

    private suspend fun fetchFiles(courses: List<MoodleCourse>): Feed<MoodleFile> {
        val perCourse = coroutineScope {
            courses.take(16).chunked(4).flatMap { chunk ->
                chunk.map { course -> async { course.id to runCatching { filesOf(course) } } }.awaitAll()
            }
        }
        val failedCourses = perCourse.filter { it.second.isFailure }.map { it.first }.toSet()
        val cached = if (failedCourses.isEmpty()) emptyList()
        else dao.observeFiles().first().filter { it.courseId in failedCourses }
        return Feed(
            (perCourse.flatMap { it.second.getOrNull().orEmpty() } + cached).distinctBy { it.id }.take(240),
            perCourse.firstNotNullOfOrNull { it.second.exceptionOrNull() }
        )
    }

    private suspend fun filesOf(course: MoodleCourse): List<MoodleFile> {
        val sections = api.call("core_course_get_contents", listOf("courseid" to course.id.toString())).arrOrNull()
            ?: error("无法读取课程课件")

        val result = mutableListOf<MoodleFile>()
        sections.forEach sectionLoop@{ sectionElement ->
            val section = sectionElement.objOrNull() ?: return@sectionLoop
            val sectionName = section.text("name")
            val modules = section.array("modules") ?: return@sectionLoop
            modules.forEach moduleLoop@{ moduleElement ->
                val module = moduleElement.objOrNull() ?: return@moduleLoop
                val modName = module.text("modname")
                if (modName != "resource" && modName != "folder") return@moduleLoop
                val contents = module.array("contents") ?: return@moduleLoop
                contents.forEach { fileElement ->
                    val file = fileElement.objOrNull() ?: return@forEach
                    if (file.text("type") != "" && file.text("type") != "file") return@forEach
                    val rawUrl = file.text("fileurl")
                    if (rawUrl.isBlank()) return@forEach
                    val key = file.text("filepath") + file.text("filename") + rawUrl
                    result += MoodleFile(
                        id = "file-${course.id}-${key.hashCode()}",
                        courseId = course.id,
                        courseName = course.fullName,
                        section = sectionName.ifBlank { module.text("name") },
                        fileName = file.text("filename"),
                        fileUrl = api.withToken(rawUrl),
                        size = file.long("filesize"),
                        mimeType = file.text("mimetype")
                    )
                }
            }
        }
        return result
    }

    /** 当前学期开学日往前推 3 周作为「本学期」下限（毫秒）。 */
    private fun currentTermStartMillis(): Long {
        val start = LocalDate.ofEpochDay(SemesterMath.defaultSemesterStartEpochDay(SemesterMath.currentTerm()))
            .minusWeeks(3)
        return start.atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
    }

    /** Moodle 时间戳为秒；兼容已是毫秒的值。 */
    private fun Long.secondsToMillis(): Long = when {
        this <= 0L -> 0L
        this > 100_000_000_000L -> this
        else -> this * 1000L
    }

    private fun plainText(raw: String): String {
        if (raw.isBlank()) return ""
        return Jsoup.parse(raw).text().trim()
    }

    private data class ForumRef(val id: Long, val courseId: Long, val type: String)
    private data class Feed<T>(val items: List<T>, val failure: Throwable? = null)
}
