package com.azur.scnujw.widget

import android.content.Context
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.SectionTable
import com.azur.scnujw.data.SectionTimes
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.ui.screens.courseToneKey
import com.azur.scnujw.ui.theme.CoursePalette
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.time.LocalDate
import java.time.LocalDateTime

/**
 * 小组件一次渲染所需的全部数据：本学期课程、配色、作息、开学首周与「现在」。
 * 与课表页同一套规则：配色按课程键排序后稳定分配，作息按学生所在校区，周次按开学首周推算。
 */
internal class WidgetSnapshot(
    val signedIn: Boolean,
    val courses: List<Course>,
    val semesterStart: LocalDate,
    val hideFreeDays: Boolean,
    val termLabel: String,
    val now: LocalDateTime
) {
    val today: LocalDate get() = now.toLocalDate()
    val nowMinutes: Int get() = now.hour * 60 + now.minute

    private val toneIndex: Map<String, Int> = courses.map(::courseToneKey).distinct().sorted()
        .withIndex().associate { it.value to it.index }

    val sectionTable: SectionTable = SectionTimes.forCourses(courses)

    val thisWeek: Int get() = SemesterMath.weekOf(semesterStart.toEpochDay(), today)
    val daysUntilStart: Long get() = SemesterMath.daysUntilStart(semesterStart.toEpochDay(), today)
    val hasWeekend: Boolean = courses.any { it.dayOfWeek >= 6 }

    fun mondayOfWeek(week: Int): LocalDate = semesterStart.plusWeeks((week - 1).toLong())

    /** 日期所在教学周；开学前或超出学期返回 null。 */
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

    /** 课程起止（分钟），按该课自身校区的作息，识别不出回退到学生所在校区。 */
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

    /** [after] 之后（不含当天）两周内最近有课的一天。 */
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

        suspend fun load(context: Context, now: LocalDateTime = LocalDateTime.now()): WidgetSnapshot =
            withContext(Dispatchers.IO) {
                val container = (context.applicationContext as ScnuApplication).container
                val term = SemesterMath.currentTerm(now.toLocalDate())
                val settings = container.settings.state.value
                val signedIn = runCatching { container.vault.hasCredentials() }.getOrDefault(false)
                val courses = if (signedIn) {
                    runCatching { container.database.courseDao().getTerm(term.xnm, term.xqm) }.getOrDefault(emptyList())
                } else emptyList()
                WidgetSnapshot(
                    signedIn = signedIn,
                    courses = courses,
                    semesterStart = LocalDate.ofEpochDay(settings.semesterStartEpochDay),
                    hideFreeDays = settings.hideFreeDays,
                    termLabel = term.shortLabel,
                    now = now
                )
            }
    }
}
