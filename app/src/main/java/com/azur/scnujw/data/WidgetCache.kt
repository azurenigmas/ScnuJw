package com.azur.scnujw.data

import android.content.Context
import android.util.Log
import com.azur.scnujw.data.local.AppDatabase
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.Exam
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.time.LocalDate

/**
 * 桌面小组件轻量 JSON 缓存（非敏感展示数据）：
 * 避免小组件闹钟 / 解锁 / 跨天刷新时唤醒 Keystore / EncryptedSharedPreferences。
 */
data class WidgetCacheData(
    val signedIn: Boolean = false,
    val synced: Boolean = false,
    val lastSyncAt: Long = 0L,
    val semesterStartEpochDay: Long = 0L,
    val hideFreeDays: Boolean = true,
    val termLabel: String = "",
    val courses: List<Course> = emptyList(),
    val upcomingExams: List<Exam> = emptyList(),
    val pendingAssignments: List<Assignment> = emptyList()
)

object WidgetCache {
    private const val FILE_NAME = "scnu_widget_cache.json"
    private const val TAG = "ScnuWidgetCache"

    private fun file(context: Context): File = File(context.applicationContext.filesDir, FILE_NAME)

    fun read(context: Context): WidgetCacheData? = runCatching {
        val target = file(context)
        if (!target.isFile) return null
        val root = JSONObject(target.readText(Charsets.UTF_8))
        val coursesArr = root.optJSONArray("courses") ?: JSONArray()
        val courses = buildList {
            for (i in 0 until coursesArr.length()) {
                val o = coursesArr.optJSONObject(i) ?: continue
                add(
                    Course(
                        id = o.optString("id"),
                        name = o.optString("name"),
                        code = o.optString("code"),
                        dayOfWeek = o.optInt("dayOfWeek"),
                        startSection = o.optInt("startSection"),
                        endSection = o.optInt("endSection"),
                        weekMask = o.optInt("weekMask"),
                        weeksText = o.optString("weeksText"),
                        room = o.optString("room"),
                        campus = o.optString("campus"),
                        teacher = o.optString("teacher"),
                        credit = o.optString("credit"),
                        category = o.optString("category"),
                        examMode = o.optString("examMode"),
                        className = o.optString("className"),
                        xnm = o.optString("xnm"),
                        xqm = o.optString("xqm")
                    )
                )
            }
        }
        val examsArr = root.optJSONArray("upcomingExams") ?: JSONArray()
        val exams = buildList {
            for (i in 0 until examsArr.length()) {
                val o = examsArr.optJSONObject(i) ?: continue
                add(
                    Exam(
                        id = o.optString("id"),
                        name = o.optString("name"),
                        timeText = o.optString("timeText"),
                        timestamp = o.optLong("timestamp"),
                        location = o.optString("location"),
                        seat = o.optString("seat"),
                        examType = o.optString("examType"),
                        xnm = o.optString("xnm"),
                        xqm = o.optString("xqm")
                    )
                )
            }
        }
        val assignArr = root.optJSONArray("pendingAssignments") ?: JSONArray()
        val assignments = buildList {
            for (i in 0 until assignArr.length()) {
                val o = assignArr.optJSONObject(i) ?: continue
                add(
                    Assignment(
                        id = o.optString("id"),
                        courseId = o.optLong("courseId"),
                        courseName = o.optString("courseName"),
                        name = o.optString("name"),
                        intro = "",
                        dueDate = o.optLong("dueDate"),
                        submitted = o.optBoolean("submitted", false)
                    )
                )
            }
        }
        WidgetCacheData(
            signedIn = root.optBoolean("signedIn", false),
            synced = root.optBoolean("synced", false),
            lastSyncAt = root.optLong("lastSyncAt", 0L),
            semesterStartEpochDay = root.optLong("semesterStartEpochDay", 0L),
            hideFreeDays = root.optBoolean("hideFreeDays", true),
            termLabel = root.optString("termLabel"),
            courses = courses,
            upcomingExams = exams,
            pendingAssignments = assignments
        )
    }.onFailure {
        Log.w(TAG, "read failed", it)
    }.getOrNull()

    fun write(context: Context, data: WidgetCacheData) {
        runCatching {
            val root = JSONObject().apply {
                put("signedIn", data.signedIn)
                put("synced", data.synced)
                put("lastSyncAt", data.lastSyncAt)
                put("semesterStartEpochDay", data.semesterStartEpochDay)
                put("hideFreeDays", data.hideFreeDays)
                put("termLabel", data.termLabel)
                put("courses", JSONArray().apply {
                    data.courses.forEach { c ->
                        put(JSONObject().apply {
                            put("id", c.id)
                            put("name", c.name)
                            put("code", c.code)
                            put("dayOfWeek", c.dayOfWeek)
                            put("startSection", c.startSection)
                            put("endSection", c.endSection)
                            put("weekMask", c.weekMask)
                            put("weeksText", c.weeksText)
                            put("room", c.room)
                            put("campus", c.campus)
                            put("teacher", c.teacher)
                            put("credit", c.credit)
                            put("category", c.category)
                            put("examMode", c.examMode)
                            put("className", c.className)
                            put("xnm", c.xnm)
                            put("xqm", c.xqm)
                        })
                    }
                })
                put("upcomingExams", JSONArray().apply {
                    data.upcomingExams.forEach { e ->
                        put(JSONObject().apply {
                            put("id", e.id)
                            put("name", e.name)
                            put("timeText", e.timeText)
                            put("timestamp", e.timestamp)
                            put("location", e.location)
                            put("seat", e.seat)
                            put("examType", e.examType)
                            put("xnm", e.xnm)
                            put("xqm", e.xqm)
                        })
                    }
                })
                put("pendingAssignments", JSONArray().apply {
                    data.pendingAssignments.forEach { a ->
                        put(JSONObject().apply {
                            put("id", a.id)
                            put("courseId", a.courseId)
                            put("courseName", a.courseName)
                            put("name", a.name)
                            put("dueDate", a.dueDate)
                            put("submitted", a.submitted)
                        })
                    }
                })
            }
            val target = file(context)
            val tmp = File(target.parentFile, "$FILE_NAME.tmp")
            tmp.writeText(root.toString(), Charsets.UTF_8)
            if (!tmp.renameTo(target)) {
                target.writeText(root.toString(), Charsets.UTF_8)
                tmp.delete()
            }
        }.onFailure {
            Log.w(TAG, "write failed", it)
        }
    }

    suspend fun rebuildFromDatabase(
        context: Context,
        database: AppDatabase,
        settings: SettingsStore.AppSettings,
        signedIn: Boolean,
        today: LocalDate = LocalDate.now()
    ): WidgetCacheData = withContext(Dispatchers.IO) {
        val term = SemesterMath.currentTerm(today)
        val nowMs = System.currentTimeMillis()
        val courses = if (signedIn) runCatching {
            database.courseDao().getTerm(term.xnm, term.xqm)
        }.getOrDefault(emptyList()) else emptyList()
        val exams = if (signedIn) runCatching {
            database.examDao().getTerm(term.xnm, term.xqm)
                .filter { it.timestamp == 0L || it.timestamp > nowMs - 2L * 3600_000L }
                .sortedBy { if (it.timestamp == 0L) Long.MAX_VALUE else it.timestamp }
                .take(12)
        }.getOrDefault(emptyList()) else emptyList()
        val assignments = if (signedIn) runCatching {
            database.moodleDao().pendingAssignments(nowMs - 24L * 3600_000L).take(16)
        }.getOrDefault(emptyList()) else emptyList()
        val data = WidgetCacheData(
            signedIn = signedIn,
            synced = settings.lastSyncAt > 0L,
            lastSyncAt = settings.lastSyncAt,
            semesterStartEpochDay = settings.semesterStartEpochDay,
            hideFreeDays = settings.hideFreeDays,
            termLabel = term.shortLabel,
            courses = courses,
            upcomingExams = exams,
            pendingAssignments = assignments
        )
        write(context, data)
        data
    }

    fun clear(context: Context) {
        runCatching { file(context).delete() }
    }
}
