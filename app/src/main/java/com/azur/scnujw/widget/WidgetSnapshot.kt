package com.azur.scnujw.widget

import android.content.Context
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.SectionTable
import com.azur.scnujw.data.SectionTimes
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.WidgetCache
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.ui.screens.courseToneKey
import com.azur.scnujw.ui.theme.CoursePalette
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.LocalDateTime

/**
 * 小组件一次渲染所需的全部数据：优先读取轻量 JSON 缓存 [WidgetCache]，
 * 避免闹钟 / 解锁 / 跨天刷新时唤醒 SecureVault / Android Keystore。
 */
internal class WidgetSnapshot(
    val signedIn: Boolean,
    val synced: Boolean = true,
    val courses: List<Course>,
    val semesterStart: LocalDate,
    val hideFreeDays: Boolean,
    val termLabel: String,
    val now: LocalDateTime,
    val upcomingExams: List<Exam> = emptyList(),
    val pendingAssignments: List<Assignment> = emptyList(),
    val lastSyncAt: Long = 0L
) {
    val today: LocalDate get() = now.toLocalDate()
    val nowMinutes: Int get() = now.hour * 60 + now.minute

    private val toneIndex: Map<String, Int> = courses.map(::courseToneKey).distinct().sorted()
        .withIndex().associate { it.value to it.index }

    val sectionTable: SectionTable = SectionTimes.forCourses(courses)

    val thisWeek: Int get() = SemesterMath.weekOf(semesterStart.toEpochDay(), today)
    val effectiveWeek: Int get() = resolveEffectiveWeek(thisWeek, now)
    val autoAdvancedWeek: Boolean get() = effectiveWeek > thisWeek
    val daysUntilStart: Long get() = SemesterMath.daysUntilStart(semesterStart.toEpochDay(), today)
    val hasWeekend: Boolean = courses.any { it.dayOfWeek >= 6 }

    fun mondayOfWeek(week: Int): LocalDate = semesterStart.plusWeeks((week - 1).toLong())

    fun weekOfDate(date: LocalDate): Int? {
        val days = date.toEpochDay() - semesterStart.toEpochDay()
        if (days < 0) return null
        val week = (days / 7 + 1).toInt()
        return week.takeIf { it in 1..SemesterMath.MAX_WEEK }
    }

    fun coursesOfWeek(week: Int): List<Course> = courses.filter { WeekParser.includes(it.weekMask, week) }

    fun coursesOn(date: LocalDate): List<Course> {
        val week = weekOfDate(date) ?: return emptyList()
        val day = date.dayOfWeek.value
        return courses.filter { it.dayOfWeek == day && WeekParser.includes(it.weekMask, week) }
            .sortedWith(compareBy({ it.startSection }, { it.endSection }))
    }

    fun tone(course: Course): CoursePalette.CourseTone = CoursePalette.tone(toneIndex[courseToneKey(course)] ?: 0)

    fun displayName(course: Course): String = DisplayTextFormatter.cleanCourseName(course.name)

    fun minutesOf(course: Course): IntRange {
        val table = SectionTimes.forCourse(course, sectionTable)
        val start = SectionTimes.startOf(table, course.startSection)?.let(::toMinutes) ?: 0
        val end = SectionTimes.endOf(table, course.endSection)?.let(::toMinutes) ?: (start + 45)
        return start..end
    }

    fun startText(course: Course): String =
        SectionTimes.startOf(SectionTimes.forCourse(course, sectionTable), course.startSection) ?: "--:--"

    fun endText(course: Course): String =
        SectionTimes.endOf(SectionTimes.forCourse(course, sectionTable), course.endSection) ?: "--:--"

    fun isPast(course: Course, date: LocalDate): Boolean = when {
        date < today -> true
        date > today -> false
        else -> minutesOf(course).last <= nowMinutes
    }

    fun isOngoing(course: Course, date: LocalDate): Boolean =
        date == today && nowMinutes in minutesOf(course).first until minutesOf(course).last

    fun minutesUntilStart(course: Course, date: LocalDate): Int? {
        if (date != today) return null
        val diff = minutesOf(course).first - nowMinutes
        return diff.takeIf { it > 0 }
    }

    fun shouldPreviewTomorrow(): Boolean {
        val todayCourses = coursesOn(today)
        return shouldRolloverToTomorrow(
            todayCoursesEmpty = todayCourses.isEmpty(),
            allTodayFinished = todayCourses.isNotEmpty() && todayCourses.all { isPast(it, today) },
            isSundayEvening = now.dayOfWeek == DayOfWeek.SUNDAY && now.hour >= 18
        )
    }

    fun nextClassDay(after: LocalDate): Pair<LocalDate, List<Course>>? {
        for (i in 1..14) {
            val date = after.plusDays(i.toLong())
            val list = coursesOn(date)
            if (list.isNotEmpty()) return date to list
        }
        return null
    }

    companion object {
        fun toMinutes(text: String): Int {
            val parts = text.split(":")
            return (parts.getOrNull(0)?.toIntOrNull() ?: 0) * 60 + (parts.getOrNull(1)?.toIntOrNull() ?: 0)
        }

        /** 周日 18:00 后整周视图自动推进到下周，便于提前查看下周课表。 */
        fun resolveEffectiveWeek(thisWeek: Int, now: LocalDateTime): Int =
            if (now.dayOfWeek == DayOfWeek.SUNDAY && now.hour >= 18) {
                (thisWeek + 1).coerceAtMost(SemesterMath.MAX_WEEK)
            } else {
                thisWeek
            }

        /** 今日课程已全部上完（或周日傍晚）时自动切换到明日预告。 */
        fun shouldRolloverToTomorrow(
            todayCoursesEmpty: Boolean,
            allTodayFinished: Boolean,
            isSundayEvening: Boolean
        ): Boolean = allTodayFinished || (todayCoursesEmpty && isSundayEvening)

        suspend fun load(context: Context, now: LocalDateTime = LocalDateTime.now()): WidgetSnapshot =
            withContext(Dispatchers.IO) {
                val appContext = context.applicationContext
                val cached = WidgetCache.read(appContext)
                if (cached != null) {
                    val startEpoch = if (cached.semesterStartEpochDay > 0L) cached.semesterStartEpochDay
                    else SemesterMath.defaultSemesterStartEpochDay(SemesterMath.currentTerm(now.toLocalDate()))
                    return@withContext WidgetSnapshot(
                        signedIn = cached.signedIn,
                        synced = cached.synced,
                        courses = cached.courses,
                        semesterStart = LocalDate.ofEpochDay(startEpoch),
                        hideFreeDays = cached.hideFreeDays,
                        termLabel = cached.termLabel.ifBlank { SemesterMath.currentTerm(now.toLocalDate()).shortLabel },
                        now = now,
                        upcomingExams = cached.upcomingExams,
                        pendingAssignments = cached.pendingAssignments,
                        lastSyncAt = cached.lastSyncAt
                    )
                }

                // 仅当缓存文件尚未生成时回退读取非敏感 bootstrap + Room
                val container = (appContext as ScnuApplication).container
                val term = SemesterMath.currentTerm(now.toLocalDate())
                val settings = container.settings.state.value
                val signedIn = container.bootstrap.signedIn
                val rebuilt = WidgetCache.rebuildFromDatabase(appContext, container.database, settings, signedIn, now.toLocalDate())
                WidgetSnapshot(
                    signedIn = rebuilt.signedIn,
                    synced = rebuilt.synced,
                    courses = rebuilt.courses,
                    semesterStart = LocalDate.ofEpochDay(rebuilt.semesterStartEpochDay),
                    hideFreeDays = rebuilt.hideFreeDays,
                    termLabel = rebuilt.termLabel.ifBlank { term.shortLabel },
                    now = now,
                    upcomingExams = rebuilt.upcomingExams,
                    pendingAssignments = rebuilt.pendingAssignments,
                    lastSyncAt = rebuilt.lastSyncAt
                )
            }
    }
}
