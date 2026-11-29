package com.azur.scnujw.data

import com.azur.scnujw.data.local.Course

/** 节次 to (开始 HH:mm, 结束 HH:mm)。 */
typealias SectionTable = List<Pair<Int, Pair<String, String>>>

/**
 * 1-11 节作息时间，按校区分两套（学校官方作息）。课表界面与 .ics 导出共用。
 * 两套只有第 5-8 节（下午）不同；第 11 节校历未列，按南海部分课表的 20:40–21:20 两套共用。
 */
object SectionTimes {

    enum class Schedule { SHIPAI_SHANWEI, HEMC_NANHAI }

    /** 石牌校园、汕尾（滨海）校园。 */
    val shipaiShanwei: SectionTable = listOf(
        1 to ("08:30" to "09:10"),
        2 to ("09:20" to "10:00"),
        3 to ("10:20" to "11:00"),
        4 to ("11:10" to "11:50"),
        5 to ("14:30" to "15:10"),
        6 to ("15:20" to "16:00"),
        7 to ("16:10" to "16:50"),
        8 to ("17:00" to "17:40"),
        9 to ("19:00" to "19:40"),
        10 to ("19:50" to "20:30"),
        11 to ("20:40" to "21:20")
    )

    /** 大学城校园、南海校园。 */
    val hemcNanhai: SectionTable = listOf(
        1 to ("08:30" to "09:10"),
        2 to ("09:20" to "10:00"),
        3 to ("10:20" to "11:00"),
        4 to ("11:10" to "11:50"),
        5 to ("14:00" to "14:40"),
        6 to ("14:50" to "15:30"),
        7 to ("15:40" to "16:20"),
        8 to ("16:30" to "17:10"),
        9 to ("19:00" to "19:40"),
        10 to ("19:50" to "20:30"),
        11 to ("20:40" to "21:20")
    )

    /** 校区识别不出时使用，与旧版写死的汕尾作息一致。 */
    val default: SectionTable get() = shipaiShanwei

    /** 由教务返回的校区名（xqmc）判断作息；识别不出返回 null。 */
    fun scheduleOf(campus: String): Schedule? = when {
        "大学城" in campus || "南海" in campus -> Schedule.HEMC_NANHAI
        "石牌" in campus || "汕尾" in campus || "滨海" in campus -> Schedule.SHIPAI_SHANWEI
        else -> null
    }

    fun tableOf(schedule: Schedule): SectionTable = when (schedule) {
        Schedule.SHIPAI_SHANWEI -> shipaiShanwei
        Schedule.HEMC_NANHAI -> hemcNanhai
    }

    /** 学生所在校区的作息：取课表里出现最多的已识别校区；都识别不出时用默认。 */
    fun forCourses(courses: List<Course>): SectionTable =
        courses.mapNotNull { scheduleOf(it.campus) }
            .groupingBy { it }
            .eachCount()
            .maxByOrNull { it.value }
            ?.key
            ?.let(::tableOf)
            ?: default

    /** 单门课的作息：按该课自身校区，识别不出回退到 [fallback]。 */
    fun forCourse(course: Course, fallback: SectionTable = default): SectionTable =
        scheduleOf(course.campus)?.let(::tableOf) ?: fallback

    fun startOf(table: SectionTable, section: Int): String? = table.firstOrNull { it.first == section }?.second?.first
    fun endOf(table: SectionTable, section: Int): String? = table.firstOrNull { it.first == section }?.second?.second
}
