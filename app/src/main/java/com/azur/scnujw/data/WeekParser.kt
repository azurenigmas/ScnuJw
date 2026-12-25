package com.azur.scnujw.data

/**
 * 教务周次文本解析：支持 "1-16周"、"1-7周(单)"、"2,4,6-12周(双)"、"1-5周,7-9周"、"第1-16周"。
 *
 * 正方的单 / 双标记写在「周」字之后，作用于从上一个「周」到它之间的所有分段：
 * "1-3,5-7周(单)" 中 1-3 与 5-7 都只取单周；"1-7周(单),9-16周" 中 9-16 不受影响。
 * 同一分段内的多个区间（空格分隔）都会计入，不再只取前两个数字。
 */
object WeekParser {

    private val RANGE = Regex("""(\d+)\s*[-－~～至]\s*(\d+)|(\d+)""")

    fun parseWeekNumbers(zcd: String): List<Int> {
        if (zcd.isBlank()) return emptyList()
        val weeks = sortedSetOf<Int>()
        val pending = mutableListOf<String>()

        fun flush(parityFrom: String) {
            val single = parityFrom.contains("单")
            val double = parityFrom.contains("双")
            pending.forEach { segment ->
                RANGE.findAll(segment).forEach { match ->
                    val (a, b, one) = match.destructured
                    val range = if (one.isNotEmpty()) {
                        one.toInt()..one.toInt()
                    } else {
                        val x = a.toInt(); val y = b.toInt()
                        minOf(x, y)..maxOf(x, y)
                    }
                    for (week in range) {
                        if (week !in 1..MAX) continue
                        if (single && week % 2 == 0) continue
                        if (double && week % 2 == 1) continue
                        weeks += week
                    }
                }
            }
            pending.clear()
        }

        zcd.replace("第", "")
            .split(',', '，', '、', ';', '；')
            .map { it.trim() }
            .filter { it.isNotEmpty() }
            .forEach { segment ->
                val weekAt = segment.indexOf('周')
                if (weekAt < 0) {
                    pending += segment
                } else {
                    pending += segment.substring(0, weekAt)
                    flush(segment.substring(weekAt))
                }
            }
        // 末尾没有「周」字的分段：无单双限制
        flush("")
        return weeks.toList()
    }

    fun toMask(text: String): Int {
        var mask = 0
        parseWeekNumbers(text).forEach { week -> mask = mask or (1 shl (week - 1)) }
        return mask
    }

    fun includes(mask: Int, week: Int): Boolean =
        week in 1..MAX && (mask and (1 shl (week - 1))) != 0

    private const val MAX = 31
}
