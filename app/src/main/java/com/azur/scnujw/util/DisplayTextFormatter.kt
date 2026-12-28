package com.azur.scnujw.util

import java.time.Instant
import java.time.ZoneId
import java.time.temporal.ChronoUnit

/**
 * 前端数据清洗工具层：所有接口原始文本在进入 UI 渲染前，统一在这里标准化。
 */
object DisplayTextFormatter {

    /** 课程名尾部冗余的学期 / 学年 / 校区括号后缀。 */
    private val CourseSuffix =
        Regex("""\s*[\(（][^\)）]*(?:学期|学年|汕尾|20\d{2}|\d{2}-\d{2})[^\)）]*[\)）]\s*$""")

    /** 考试时间："2025-06-23(09:00-11:00)" / "2025-06-23 09:00-11:00" / "2025年06月23日 09:00~11:00"。 */
    private val ExamTime =
        Regex("""(\d{4})\D{1,2}(\d{1,2})\D{1,2}(\d{1,2})\D*?(\d{1,2}:\d{2})\s*[-–~～至]\s*(\d{1,2}:\d{2})""")

    /** 仅有日期没有时段的兜底。 */
    private val ExamDateOnly = Regex("""(\d{4})\D{1,2}(\d{1,2})\D{1,2}(\d{1,2})""")

    private val LeadingNumber = Regex("""-?\d+(?:\.\d+)?""")

    /**
     * 标题开头的序号前缀：`一、` `二．` `3.` `4、` `（五）` `(6)`。
     * 点号后不能紧跟数字，避免误删 `2.5 节练习`、`1.1 实验` 这类小节编号。
     */
    private val ItemOrdinalPrefix = Regex(
        """^\s*(?:(?:[一二三四五六七八九十百]+|\d{1,3})\s*[、．.](?!\d)|[（(]\s*(?:[一二三四五六七八九十百]+|\d{1,3})\s*[)）])\s*"""
    )

    /**
     * 剥离砺儒云课程名中冗余的学期与校区括号后缀：
     * `Linux操作系统与应用(26-27上学期)` → `Linux操作系统与应用`，
     * `Java语言程序设计(汕尾26-27第一学期)` → `Java语言程序设计`。
     * 可能叠加多个后缀，最多循环剥离 3 次；剥离后为空则保留原文。
     */
    fun cleanCourseName(raw: String): String {
        var text = raw.trim()
        repeat(3) {
            val next = CourseSuffix.replace(text, "").trim()
            if (next == text || next.isEmpty()) return text
            text = next
        }
        return text
    }

    private val Whitespace = Regex("""\s+""")

    /**
     * 课表课程名与砺儒云课程名是否指同一门课：两边先剥离学期后缀，再忽略空白与大小写比较，
     * 相等或一方包含另一方即视为同一门（`JAVA语言程序设计` 匹配 `Java语言程序设计(汕尾26-27第一学期)`）。
     * 少于 2 个字的名字只做相等比较，避免误配。
     */
    fun sameCourse(a: String, b: String): Boolean {
        val x = courseKey(a)
        val y = courseKey(b)
        if (x.isEmpty() || y.isEmpty()) return false
        if (x == y) return true
        if (x.length < 2 || y.length < 2) return false
        return x.contains(y) || y.contains(x)
    }

    private fun courseKey(raw: String): String = cleanCourseName(raw).replace(Whitespace, "").lowercase()

    /**
     * 清洗作业 / 活动标题：去掉开头的序号前缀（`二、实验报告` → `实验报告`），
     * 保留「第 N 次作业」等有意义的写法。清洗后为空（原文只有「二、」）时返回 [fallback]。
     */
    fun cleanItemTitle(raw: String, fallback: String): String {
        val text = ItemOrdinalPrefix.replace(raw.trim(), "").trim()
        return text.ifEmpty { fallback }
    }

    /** 文件扩展名：点号后 1–5 位字母数字、且至少含一个字母（`.pdf` `.docx` `.mp4`），不误删 `实验1.1` 这类编号。 */
    private val FileExtension = Regex("""\.(?=[0-9]*[A-Za-z])[A-Za-z0-9]{1,5}$""")

    /** 去掉文件名扩展名：`上机实验1.pdf` → `上机实验1`；去掉后为空则保留原文。 */
    fun stripFileExtension(fileName: String): String {
        val text = fileName.trim()
        return FileExtension.replace(text, "").trimEnd().ifEmpty { text }
    }

    data class ExamSchedule(
        val monthDay: String,
        val timeRange: String,
        val year: String
    )

    /** 将 `2025-06-23(09:00-11:00)` 拆为 `06/23`、`09:00–11:00`、`2025`；无法识别时返回 null。 */
    fun parseExamSchedule(raw: String): ExamSchedule? {
        val text = raw.trim()
        if (text.isEmpty()) return null
        ExamTime.find(text)?.let { m ->
            val (year, month, day, start, end) = m.destructured
            return ExamSchedule(
                monthDay = "${month.padStart(2, '0')}/${day.padStart(2, '0')}",
                timeRange = "${start.padStart(5, '0')}–${end.padStart(5, '0')}",
                year = year
            )
        }
        ExamDateOnly.find(text)?.let { m ->
            val (year, month, day) = m.destructured
            return ExamSchedule(
                monthDay = "${month.padStart(2, '0')}/${day.padStart(2, '0')}",
                timeRange = "",
                year = year
            )
        }
        return null
    }

    data class ExamPlace(val room: String, val campus: String)

    /** 教务在考务未公布时，时间/考场/校区/座位字段统一返回「未放开不可查」等占位文案。 */
    fun isExamUnreleased(raw: String): Boolean {
        val text = raw.trim()
        return text.contains("未放开") || text.contains("未开放")
    }

    /**
     * 把考场拆成「房间」与「校区」：以「校区」结尾的片段视为校区，其余为房间。
     * 例如 `石牌校区 北教-302` → room = `北教-302`，campus = `石牌校区`。
     * 考务未放开时占位文案不作为考场或校区展示。
     */
    fun splitExamPlace(raw: String): ExamPlace {
        val parts = raw.trim()
            .split(Regex("""[\s/|·,，]+"""))
            .filter { it.isNotBlank() && !isExamUnreleased(it) }
            .distinct()
        if (parts.isEmpty()) return ExamPlace(room = "", campus = "")
        val campus = parts.firstOrNull { it.endsWith("校区") }.orEmpty()
        val room = parts.filter { it != campus }.joinToString(" ")
        return ExamPlace(room = room, campus = campus)
    }

    /**
     * 考试卡副标题：`06/23 09:00–11:00 · 北教-302`；
     * 考务未放开时只保留一条提示，不把「未放开不可查」从时间、地点重复拼多遍。
     */
    fun formatExamCardSubtitle(timeText: String, location: String): String {
        val schedule = parseExamSchedule(timeText)
        val timePart = schedule?.let { "${it.monthDay} ${it.timeRange}".trim() } ?: timeText.trim()
        val place = splitExamPlace(location)
        return listOf(timePart, place.room)
            .filter { it.isNotBlank() }
            .distinct()
            .joinToString(" · ")
    }

    /**
     * 作业分数：`95.00 / 100.00` → `95`，`88.5` → `88.5`；非数字文本（如「优秀」）原样返回。
     */
    fun formatScore(raw: String): String {
        val text = raw.trim()
        val match = LeadingNumber.find(text) ?: return text
        val value = match.value.toDoubleOrNull() ?: return text
        return if (value == Math.floor(value)) value.toLong().toString()
        else String.format(java.util.Locale.CHINA, "%.1f", value).trimEnd('0').trimEnd('.')
    }

    /** 文本是否以数字开头（可用衬线大数字展示）。 */
    fun isNumericScore(raw: String): Boolean = LeadingNumber.find(raw.trim())?.range?.first == 0

    /**
     * 目标时间距今天的自然日历天数差（按本地日期相减，保证 01/04 与 01/05 永远相差 1 天，
     * 不会因为按 24 小时向下取整导致相邻两天的考试显示同一天数）。
     */
    fun calendarDaysUntil(
        targetMs: Long,
        nowMs: Long,
        zone: ZoneId = ZoneId.systemDefault()
    ): Long {
        val today = Instant.ofEpochMilli(nowMs).atZone(zone).toLocalDate()
        val targetDate = Instant.ofEpochMilli(targetMs).atZone(zone).toLocalDate()
        return ChronoUnit.DAYS.between(today, targetDate)
    }

    /** 考试倒计时：跨自然日按日历天数显示，当日开考再按小时 / 分钟显示。 */
    fun formatExamCountdown(
        targetMs: Long,
        nowMs: Long,
        suffix: String = "后",
        compact: Boolean = false,
        zone: ZoneId = ZoneId.systemDefault()
    ): String {
        val left = (targetMs - nowMs).coerceAtLeast(0L)
        val days = calendarDaysUntil(targetMs, nowMs, zone)
        val gap = if (compact) "" else " "
        return when {
            days > 0L -> "$days${gap}天$suffix"
            left >= 3600_000L -> "${left / 3600_000L}${gap}小时$suffix"
            else -> "${(left / 60_000L).coerceAtLeast(1L)}${gap}分钟$suffix"
        }
    }
}
