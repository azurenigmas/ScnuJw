package com.azur.scnujw.data.export

import com.azur.scnujw.data.SectionTimes
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import java.security.MessageDigest
import java.time.LocalDate
import java.time.LocalTime
import java.time.ZoneOffset
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter

/**
 * 课表导出为 RFC 5545 日历文件（纯本地，零网络请求）。
 *
 * - 每门课按实际生效周次逐周展开为独立 VEVENT，单双周与不连续周不依赖 RRULE。
 * - 时区固定 Asia/Shanghai（+08:00，无夏令时），文件内带 VTIMEZONE。
 * - CRLF 换行，单行超过 75 字节按 UTF-8 字节折行，文本按规范转义。
 */
object IcsExporter {

    data class Result(val text: String, val eventCount: Int)

    private val LOCAL = DateTimeFormatter.ofPattern("yyyyMMdd'T'HHmmss")
    private const val CRLF = "\r\n"

    fun export(
        courses: List<Course>,
        term: Term,
        semesterStartEpochDay: Long,
        now: ZonedDateTime = ZonedDateTime.now(ZoneOffset.UTC)
    ): Result {
        val lines = mutableListOf(
            "BEGIN:VCALENDAR",
            "VERSION:2.0",
            "PRODID:-//SCNU JW//Timetable Export//ZH",
            "CALSCALE:GREGORIAN",
            "METHOD:PUBLISH",
            "X-WR-CALNAME:${escape("SCNU 课表 ${term.label}")}",
            "X-WR-TIMEZONE:Asia/Shanghai",
            "BEGIN:VTIMEZONE",
            "TZID:Asia/Shanghai",
            "BEGIN:STANDARD",
            "DTSTART:19700101T000000",
            "TZOFFSETFROM:+0800",
            "TZOFFSETTO:+0800",
            "TZNAME:CST",
            "END:STANDARD",
            "END:VTIMEZONE"
        )
        val stamp = now.withZoneSameInstant(ZoneOffset.UTC).format(LOCAL) + "Z"
        val monday = LocalDate.ofEpochDay(semesterStartEpochDay)
        var count = 0
        // 每门课按自身校区取作息，识别不出时用学生所在校区
        val fallbackTable = SectionTimes.forCourses(courses)

        courses.sortedWith(compareBy({ it.dayOfWeek }, { it.startSection })).forEach { course ->
            val table = SectionTimes.forCourse(course, fallbackTable)
            val start = SectionTimes.startOf(table, course.startSection)?.let(LocalTime::parse) ?: return@forEach
            val end = SectionTimes.endOf(table, course.endSection)?.let(LocalTime::parse) ?: return@forEach
            val weeks = WeekParser.parseWeekNumbers(course.weeksText).ifEmpty {
                // 「全学期」等无数字文本：回退到已解析的掩码
                (1..31).filter { WeekParser.includes(course.weekMask, it) }
            }
            weeks.forEach { week ->
                val date = monday.plusDays((week - 1) * 7L + (course.dayOfWeek - 1))
                val location = listOf(course.campus, course.room).filter { it.isNotBlank() }.joinToString(" ")
                val description = buildList {
                    if (course.teacher.isNotBlank()) add("教师：${course.teacher}")
                    add("节次：第 ${course.startSection}-${course.endSection} 节")
                    add("周次：${course.weeksText}（第 $week 周）")
                }.joinToString("\n")
                lines += "BEGIN:VEVENT"
                lines += "UID:${uid(course.id, week)}@scnujw"
                lines += "DTSTAMP:$stamp"
                lines += "DTSTART;TZID=Asia/Shanghai:${date.atTime(start).format(LOCAL)}"
                lines += "DTEND;TZID=Asia/Shanghai:${date.atTime(end).format(LOCAL)}"
                lines += "SUMMARY:${escape(course.name)}"
                if (location.isNotBlank()) lines += "LOCATION:${escape(location)}"
                lines += "DESCRIPTION:${escape(description)}"
                lines += "BEGIN:VALARM"
                lines += "ACTION:DISPLAY"
                lines += "DESCRIPTION:${escape(course.name)}"
                lines += "TRIGGER:-PT15M"
                lines += "END:VALARM"
                lines += "END:VEVENT"
                count++
            }
        }
        lines += "END:VCALENDAR"
        return Result(lines.joinToString(CRLF) { fold(it) } + CRLF, count)
    }

    fun fileName(term: Term): String = "SCNU课表_${term.xnm}-${term.xnm.toInt() + 1}-${if (term.xqm == "3") 1 else 2}.ics"

    /** RFC 5545 3.3.11：反斜杠、分号、逗号转义，换行写成 \n。 */
    internal fun escape(raw: String): String = raw
        .replace("\\", "\\\\")
        .replace(";", "\\;")
        .replace(",", "\\,")
        .replace("\r\n", "\\n")
        .replace("\n", "\\n")

    /** RFC 5545 3.1：每行不超过 75 字节，续行以单个空格开头；不切断 UTF-8 多字节字符。 */
    internal fun fold(line: String): String {
        if (line.toByteArray(Charsets.UTF_8).size <= 75) return line
        val out = StringBuilder()
        var used = 0
        var limit = 75
        var i = 0
        while (i < line.length) {
            val cp = line.codePointAt(i)
            val chars = Character.charCount(cp)
            val bytes = String(Character.toChars(cp)).toByteArray(Charsets.UTF_8).size
            if (used + bytes > limit) {
                out.append(CRLF).append(' ')
                used = 0
                limit = 74
            }
            out.appendCodePoint(cp)
            used += bytes
            i += chars
        }
        return out.toString()
    }

    private fun uid(courseId: String, week: Int): String =
        MessageDigest.getInstance("SHA-1").digest("$courseId#$week".toByteArray())
            .joinToString("") { "%02x".format(it) }
}
