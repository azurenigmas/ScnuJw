package com.azur.scnujw.data

import java.time.DayOfWeek
import java.time.LocalDate
import java.time.temporal.TemporalAdjusters

/**
 * 学期参数与周次换算。
 * xnm = 学年起始年，xqm = "3"（第一学期）/ "12"（第二学期）。
 */
data class Term(val xnm: String, val xqm: String) {
    val label: String
        get() {
            val startYear = xnm.toIntOrNull() ?: return "$xnm 学年"
            val suffix = if (xqm == "3") "第一学期" else "第二学期"
            return "$startYear-${startYear + 1} 学年 $suffix"
        }

    val shortLabel: String
        get() {
            val startYear = xnm.toIntOrNull() ?: return xnm
            return "$startYear-${(startYear + 1) % 100} ${if (xqm == "3") "秋" else "春"}"
        }

    /** 持久化用的学期键，例如 `2026_3`。 */
    val key: String get() = "${xnm}_$xqm"
}

object SemesterMath {

    const val MAX_WEEK = 30

    fun currentTerm(today: LocalDate = LocalDate.now()): Term {
        val month = today.monthValue
        return when {
            month >= 8 -> Term(today.year.toString(), "3")
            month == 1 -> Term((today.year - 1).toString(), "3")
            else -> Term((today.year - 1).toString(), "12")
        }
    }

    fun nextTerm(term: Term): Term {
        val year = term.xnm.toIntOrNull() ?: return term
        return if (term.xqm == "3") Term(year.toString(), "12")
        else Term((year + 1).toString(), "3")
    }

    fun previousTerm(term: Term): Term {
        val year = term.xnm.toIntOrNull() ?: return term
        return if (term.xqm == "3") Term((year - 1).toString(), "12")
        else Term(year.toString(), "3")
    }

    fun recentTerms(
        count: Int = 8,
        today: LocalDate = LocalDate.now(),
        includeNext: Boolean = true
    ): List<Term> {
        val current = currentTerm(today)
        val list = mutableListOf<Term>()
        if (includeNext) list.add(nextTerm(current))
        list.add(current)
        repeat((count - 1).coerceAtLeast(0)) { list.add(previousTerm(list.last())) }
        return list
    }

    /** 某天所在周的周一。 */
    fun mondayOf(date: LocalDate): LocalDate = date.with(TemporalAdjusters.previousOrSame(DayOfWeek.MONDAY))

    /**
     * 默认推算的开学首周周一：秋季取 9 月 1 日所在周的周一，春季取 2 月 15 日所在周的周一。
     * 每个学期单独存储，用户可在「我的 → 开学首周」中直接设定「本周是第几周」。
     */
    fun defaultSemesterStartEpochDay(term: Term = currentTerm()): Long {
        val startYear = term.xnm.toIntOrNull() ?: LocalDate.now().year
        val date = if (term.xqm == "3") {
            LocalDate.of(startYear, 9, 1)
        } else {
            LocalDate.of(startYear + 1, 2, 15)
        }
        return mondayOf(date).toEpochDay()
    }

    /** 当前教学周（1..30）；开学前固定为第 1 周，是否开学由 [daysUntilStart] 判断。 */
    fun weekOf(startEpochDay: Long, today: LocalDate = LocalDate.now()): Int {
        val days = today.toEpochDay() - startEpochDay
        if (days < 0) return 1
        return (days / 7 + 1).toInt().coerceIn(1, MAX_WEEK)
    }

    /** 距开学首周周一还有几天；已开学返回 0。 */
    fun daysUntilStart(startEpochDay: Long, today: LocalDate = LocalDate.now()): Long =
        (startEpochDay - today.toEpochDay()).coerceAtLeast(0L)
}
