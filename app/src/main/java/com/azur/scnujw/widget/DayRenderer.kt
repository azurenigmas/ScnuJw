package com.azur.scnujw.widget

import android.graphics.Paint
import android.graphics.RectF
import com.azur.scnujw.data.local.Course
import java.time.LocalDate
import kotlin.math.roundToInt

/**
 * 日视图，按尺寸自适应三种版式：
 * - 条形（高度 < 110dp，如 4×1）：日期块 + 当前 / 下一节一行摘要；
 * - 紧凑（宽度 < 230dp，如 2×2）：聚焦当前 / 下一节，底部用圆点标出当天进度；
 * - 列表（4×2 及以上）：顶栏翻日 + 时间轴列表，正在上的课以玻璃卡片 + 进度条突出。
 */
internal object DayRenderer {

    private enum class Mode { STRIP, COMPACT, LIST }

    fun render(
        snap: WidgetSnapshot,
        dayOffset: Int,
        w: Float,
        h: Float,
        scale: Float,
        dark: Boolean,
        radius: Float
    ): RenderResult {
        val (bmp, canvas) = newCanvas(w, h, scale)
        val theme = WidgetTheme(dark)
        val p = WidgetPainter(canvas, theme)
        val mode = when {
            h < 110f -> Mode.STRIP
            w < 230f -> Mode.COMPACT
            else -> Mode.LIST
        }
        // 紧凑 / 条形版式不翻日，始终显示今天
        val offset = if (mode == Mode.LIST) dayOffset else 0
        val date = snap.today.plusDays(offset.toLong())
        val courses = snap.coursesOn(date)
        val ongoing = courses.firstOrNull { snap.isOngoing(it, date) }
        val upcoming = courses.firstOrNull { !snap.isPast(it, date) && !snap.isOngoing(it, date) }
        val focus = ongoing ?: upcoming
        val accent = (focus ?: courses.firstOrNull())?.let { toneColors(snap.tone(it), theme).tint }
        p.background(w, h, radius, ambientGlows(w, h, accent))

        if (!snap.signedIn) {
            p.placeholder(w, 0f, h, "登录后显示课表", if (mode == Mode.STRIP) null else "打开 SCNU 教务完成登录", compact = mode != Mode.LIST)
            p.clipCorners(w, h, radius)
            return RenderResult(bmp, false, false, "SCNU 课表：未登录")
        }

        when (mode) {
            Mode.LIST -> drawList(p, snap, date, offset, courses, ongoing, upcoming, w, h)
            Mode.COMPACT -> drawCompact(p, snap, date, courses, ongoing, focus, w, h)
            Mode.STRIP -> drawStrip(p, snap, date, courses, ongoing, focus, w, h)
        }
        p.clipCorners(w, h, radius)

        val desc = buildString {
            append("${date.monthValue}月${date.dayOfMonth}日 周${weekdayChar(date.dayOfWeek.value)}，")
            if (courses.isEmpty()) append("无课") else {
                append("${courses.size} 节课")
                focus?.let { append("，${if (it == ongoing) "正在上" else "下一节"}：${snap.displayName(it)} ${snap.startText(it)}") }
            }
        }
        return RenderResult(bmp, showNav = mode == Mode.LIST, showToday = mode == Mode.LIST && offset != 0, description = desc)
    }

    // ───────────────────────────── 列表 ─────────────────────────────

    private fun drawList(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        date: LocalDate,
        offset: Int,
        courses: List<Course>,
        ongoing: Course?,
        upcoming: Course?,
        w: Float,
        h: Float
    ) {
        val theme = p.theme
        val canvas = p.canvas
        val pad = WidgetMetrics.PAD

        // 顶栏
        val title = p.text(21f, 600, theme.textPrimary, tnum = true, tracking = -0.01f)
        val titleText = "${date.monthValue}月${date.dayOfMonth}日"
        canvas.drawText(titleText, pad, pad + 21f, title)
        val tag = p.text(13f, 500, theme.textSecondary)
        canvas.drawText("周${weekdayChar(date.dayOfWeek.value)}", pad + title.measureText(titleText) + 6f, pad + 21f, tag)

        val showToday = offset != 0
        val navLeft = if (showToday) WidgetMetrics.todayRight(w) - WidgetMetrics.TODAY_WIDTH else
            WidgetMetrics.prevCx(w) - WidgetMetrics.BUTTON / 2f
        val week = snap.weekOfDate(date)
        val parts = buildList {
            relativeDay(date, snap.today).takeIf { offset != 0 }?.let(::add)
            when {
                week != null -> add("第 $week 周")
                date < snap.semesterStart -> add("距开学 ${snap.semesterStart.toEpochDay() - date.toEpochDay()} 天")
                else -> add("假期")
            }
            add(if (courses.isEmpty()) "无课" else "${courses.size} 节课")
        }
        p.drawText(parts.joinToString(" · "), pad, pad + 37f, p.text(10.5f, 400, theme.textTertiary, tnum = true), navLeft - pad - 8f)

        p.chevronButton(WidgetMetrics.prevCx(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, left = true)
        p.chevronButton(WidgetMetrics.nextCx(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, left = false)
        if (showToday) {
            p.pill(
                "今天", WidgetMetrics.todayRight(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, 11.5f,
                theme.control, theme.textPrimary, minWidth = WidgetMetrics.TODAY_WIDTH
            )
        }

        val top = pad + WidgetMetrics.HEADER + 3f
        val bottom = h - pad + 2f

        val allDone = date == snap.today && courses.isNotEmpty() && courses.all { snap.isPast(it, date) }
        if (courses.isEmpty() || allDone) {
            val headline = when {
                allDone -> "今天的课都上完了"
                date == snap.today -> "今日无课"
                else -> "这天没有课"
            }
            p.placeholder(w, top - 4f, bottom - 4f, headline, nextPreview(snap, date))
            return
        }

        val rowH = 43f
        val gap = 4f
        val footerH = 14f
        val avail = bottom - top
        var fit = ((avail + gap) / (rowH + gap)).toInt().coerceAtLeast(1)
        var start = 0
        var hiddenBefore = 0
        var hiddenAfter = 0
        if (courses.size > fit) {
            fit = ((avail - footerH + gap) / (rowH + gap)).toInt().coerceAtLeast(1)
            val firstActive = courses.indexOfFirst { !snap.isPast(it, date) }.coerceAtLeast(0)
            start = firstActive.coerceAtMost(courses.size - fit)
            hiddenBefore = start
            hiddenAfter = courses.size - (start + fit)
        }
        val shown = courses.subList(start, (start + fit).coerceAtMost(courses.size))

        var y = top
        shown.forEach { c ->
            drawRow(p, snap, c, date, RectF(pad - 6f, y, w - pad + 6f, y + rowH), c == ongoing, c == upcoming)
            y += rowH + gap
        }
        if (hiddenBefore + hiddenAfter > 0) {
            val text = listOfNotNull(
                hiddenBefore.takeIf { it > 0 }?.let { "已结束 $it 节" },
                hiddenAfter.takeIf { it > 0 }?.let { "之后还有 $it 节" }
            ).joinToString(" · ")
            val fp = p.text(10.5f, 500, theme.textTertiary)
            canvas.drawText(text, pad, y + 8.5f, fp)
        }
    }

    private fun drawRow(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        c: Course,
        date: LocalDate,
        card: RectF,
        isOngoing: Boolean,
        isNext: Boolean
    ) {
        val theme = p.theme
        val canvas = p.canvas
        val tone = toneColors(snap.tone(c), theme)
        val past = snap.isPast(c, date)
        val layer = if (past) canvas.saveLayerAlpha(
            card.left, card.top, card.right, card.bottom, (theme.pastAlpha * 255).roundToInt()
        ) else -1

        if (isOngoing) p.tile(card, 12f, tone)
        val primary = if (isOngoing) tone.content else theme.textPrimary
        val secondary = if (isOngoing) withAlpha(tone.content, 0.72f) else theme.textSecondary
        val tertiary = if (isOngoing) withAlpha(tone.content, 0.6f) else theme.textTertiary

        val x0 = card.left + 6f
        val startP = p.text(13f, 600, primary, tnum = true)
        val endP = p.text(10.5f, 400, tertiary, tnum = true)
        val timeW = startP.measureText("00:00")
        canvas.drawText(snap.startText(c), x0, card.top + 18.5f, startP)
        canvas.drawText(snap.endText(c), x0, card.top + 33f, endP)

        val barX = x0 + timeW + 9f
        p.roundRect(RectF(barX, card.top + 6.5f, barX + 3f, card.bottom - 6.5f), 1.5f, tone.accent)
        val textX = barX + 3f + 10f
        val right = card.right - 8f

        var labelW = 0f
        if (isOngoing) {
            labelW = p.pill("进行中", right, card.top + 14f, 17f, 10f, theme.ink, theme.onInk) + 8f
        } else if (isNext && date == snap.today) {
            labelW = p.pill("下一节", right, card.top + 14f, 17f, 10f, theme.control, theme.textPrimary) + 8f
        }

        p.drawText(snap.displayName(c), textX, card.top + 18.5f, p.text(14f, 600, primary), right - labelW - textX)
        val meta = listOf(c.room.trim(), "${c.startSection}-${c.endSection} 节", c.teacher.trim())
            .filter { it.isNotBlank() }.joinToString("  ·  ")
        p.drawText(meta, textX, card.top + 33f, p.text(11f, 400, secondary), right - textX)

        if (isOngoing) {
            val range = snap.minutesOf(c)
            val frac = ((snap.nowMinutes - range.first).toFloat() / (range.last - range.first).coerceAtLeast(1)).coerceIn(0f, 1f)
            val py = card.bottom - 4f
            p.line(textX, py, right, py, 2f, withAlpha(tone.accent, 0.22f))
            if (frac > 0f) p.line(textX, py, textX + (right - textX) * frac, py, 2f, tone.accent)
        }
        if (layer >= 0) canvas.restoreToCount(layer)
    }

    // ───────────────────────────── 紧凑 ─────────────────────────────

    private fun drawCompact(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        date: LocalDate,
        courses: List<Course>,
        ongoing: Course?,
        focus: Course?,
        w: Float,
        h: Float
    ) {
        val theme = p.theme
        val canvas = p.canvas
        val pad = 15f
        val head = p.text(12.5f, 600, theme.textPrimary, tnum = true)
        val dateText = "${date.monthValue}月${date.dayOfMonth}日"
        canvas.drawText(dateText, pad, pad + 12f, head)
        canvas.drawText(
            "周${weekdayChar(date.dayOfWeek.value)}",
            pad + head.measureText(dateText) + 5f, pad + 12f, p.text(12.5f, 500, theme.textTertiary)
        )
        snap.weekOfDate(date)?.let { week ->
            canvas.drawText("第${week}周", w - pad, pad + 12f, p.text(10.5f, 500, theme.textTertiary, tnum = true, align = Paint.Align.RIGHT))
        }

        val dotsY = h - pad - 3f
        val maxW = w - pad * 2

        if (focus == null) {
            val headline = if (courses.isEmpty()) "今日无课" else "今天的课\n都上完了"
            val hl = p.layout(headline, p.text(17f, 600, theme.textPrimary), maxW, maxLines = 2, spacing = 1.1f)
            val next = snap.nextClassDay(date)
            val nameY = pad + 30f
            p.drawLayout(hl, pad, nameY)
            if (next != null) {
                val (d, list) = next
                val first = list.first()
                val base = (h - pad - 18f).coerceAtLeast(nameY + hl.height + 16f)
                canvas.drawText(
                    "${relativeDay(d, snap.today)} ${snap.startText(first)}",
                    pad, base, p.text(11f, 500, theme.textSecondary, tnum = true)
                )
                val tone = toneColors(snap.tone(first), theme)
                p.roundRect(RectF(pad, base + 6f, pad + 3f, base + 18f), 1.5f, tone.accent)
                p.drawText(snap.displayName(first), pad + 9f, base + 16f, p.text(12f, 600, theme.textPrimary), maxW - 9f)
            }
            if (courses.isNotEmpty()) drawDots(p, snap, date, courses, null, pad, dotsY, w)
            return
        }

        val tone = toneColors(snap.tone(focus), theme)
        val labelY = pad + 34f
        p.circle(pad + 3f, labelY - 3.6f, 3f, tone.accent)
        canvas.drawText(
            if (focus == ongoing) "进行中" else "下一节",
            pad + 10f, labelY, p.text(11f, 500, theme.textSecondary)
        )

        // 中段：课程名（自适应字号与行数）+ 时间 + 课室
        val midTop = labelY + 7f
        val midBottom = dotsY - 11f
        val timeLineH = 16f
        val roomLineH = 15f
        val room = focus.room.trim()
        val name = snap.displayName(focus)
        var reserved = timeLineH + 4f
        val withRoom = room.isNotEmpty() && midBottom - midTop - reserved - roomLineH >= 22f
        if (withRoom) reserved += roomLineH
        val availName = midBottom - midTop - reserved
        var nameLayout = p.layout(name, p.text(14f, 600, theme.textPrimary), maxW, maxLines = 1)
        for (size in floatArrayOf(18f, 17f, 16f, 15f, 14f)) {
            val paint = p.text(size, 600, theme.textPrimary, tracking = -0.01f)
            val lineH = (paint.fontMetrics.descent - paint.fontMetrics.ascent) * 1.06f
            val lines = (availName / lineH).toInt().coerceIn(1, 2)
            val l = p.layout(name, paint, maxW, maxLines = lines, spacing = 1.06f)
            nameLayout = l
            if (l.height <= availName && l.getEllipsisCount(l.lineCount - 1) == 0) break
        }
        p.drawLayout(nameLayout, pad, midTop)
        var y = midTop + nameLayout.height + 4f + 12f
        canvas.drawText(
            "${snap.startText(focus)} – ${snap.endText(focus)}",
            pad, y, p.text(12.5f, 600, theme.textPrimary, tnum = true)
        )
        if (withRoom) {
            y += roomLineH
            p.drawText(room, pad, y, p.text(11.5f, 400, theme.textSecondary), maxW)
        }
        if (focus == ongoing && dotsY - y >= 16f) {
            val range = snap.minutesOf(focus)
            val frac = ((snap.nowMinutes - range.first).toFloat() / (range.last - range.first).coerceAtLeast(1)).coerceIn(0f, 1f)
            val py = (y + dotsY) / 2f + 1f
            p.line(pad, py, w - pad, py, 2.2f, withAlpha(tone.accent, 0.22f))
            if (frac > 0f) p.line(pad, py, pad + (w - pad * 2) * frac, py, 2.2f, tone.accent)
        }

        drawDots(p, snap, date, courses, ongoing, pad, dotsY, w)
    }

    /** 当天进度圆点：已上完实心淡灰、进行中实心课程色带外环、未上空心课程色。右侧标出总节数。 */
    private fun drawDots(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        date: LocalDate,
        courses: List<Course>,
        ongoing: Course?,
        pad: Float,
        cy: Float,
        w: Float
    ) {
        val theme = p.theme
        val counter = p.text(10f, 500, theme.textTertiary, tnum = true, align = Paint.Align.RIGHT)
        val countText = "${courses.size} 节"
        p.canvas.drawText(countText, w - pad, p.centerBaseline(counter, cy), counter)
        val limit = w - pad - counter.measureText(countText) - 8f
        var x = pad + 3f
        courses.forEach { c ->
            if (x + 3f > limit) return
            val tone = toneColors(snap.tone(c), theme)
            when {
                c == ongoing -> {
                    p.ring(x, cy, 4.6f, 1.1f, withAlpha(tone.accent, 0.5f))
                    p.circle(x, cy, 2.8f, tone.accent)
                }
                snap.isPast(c, date) -> p.circle(x, cy, 2.8f, withAlpha(theme.textTertiary, 0.45f))
                else -> p.ring(x, cy, 2.5f, 1.3f, tone.accent)
            }
            x += 12f
        }
    }

    // ───────────────────────────── 条形 ─────────────────────────────

    private fun drawStrip(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        date: LocalDate,
        courses: List<Course>,
        ongoing: Course?,
        focus: Course?,
        w: Float,
        h: Float
    ) {
        val theme = p.theme
        val canvas = p.canvas
        val pad = WidgetMetrics.PAD
        val cy = h / 2f
        val wd = p.text(10.5f, 500, theme.textTertiary, align = Paint.Align.CENTER)
        val num = p.text(24f, 600, theme.textPrimary, tnum = true, align = Paint.Align.CENTER, tracking = -0.02f)
        val blockCx = pad + 17f
        canvas.drawText("周${weekdayChar(date.dayOfWeek.value)}", blockCx, cy - 7f, wd)
        canvas.drawText("${date.dayOfMonth}", blockCx, cy + 16f, num)
        val divX = pad + 40f
        p.line(divX, cy - 16f, divX, cy + 16f, 0.8f, theme.hairline, round = false)

        val x = divX + 13f
        val maxW = w - pad - x
        if (focus == null) {
            val headline = if (courses.isEmpty()) "今日无课" else "今天的课都上完了"
            canvas.drawText(headline, x, cy - 2f, p.text(14.5f, 600, theme.textPrimary))
            nextPreview(snap, date)?.let { p.drawText(it, x, cy + 15f, p.text(11.5f, 400, theme.textSecondary, tnum = true), maxW) }
            return
        }
        val tone = toneColors(snap.tone(focus), theme)
        p.roundRect(RectF(x, cy - 15f, x + 3f, cy + 15f), 1.5f, tone.accent)
        val tx = x + 11f
        val label = if (focus == ongoing) "进行中" else "下一节"
        val labelW = p.pill(label, w - pad, cy - 7f, 18f, 10f,
            if (focus == ongoing) theme.ink else theme.control,
            if (focus == ongoing) theme.onInk else theme.textPrimary)
        p.drawText(snap.displayName(focus), tx, cy - 2f, p.text(14.5f, 600, theme.textPrimary), w - pad - labelW - 8f - tx)
        val meta = listOf("${snap.startText(focus)} – ${snap.endText(focus)}", focus.room.trim())
            .filter { it.isNotBlank() }.joinToString("  ·  ")
        p.drawText(meta, tx, cy + 15f, p.text(11.5f, 400, theme.textSecondary, tnum = true), w - pad - tx)
    }

    // ───────────────────────────── 文案 ─────────────────────────────

    private fun nextPreview(snap: WidgetSnapshot, from: LocalDate): String? {
        val (d, list) = snap.nextClassDay(from) ?: return null
        val first = list.first()
        val more = if (list.size > 1) " 等 ${list.size} 节" else ""
        return "${relativeDay(d, snap.today)} ${snap.startText(first)} · ${snap.displayName(first)}$more"
    }

    fun relativeDay(date: LocalDate, today: LocalDate): String {
        val diff = date.toEpochDay() - today.toEpochDay()
        return when (diff) {
            0L -> "今天"
            1L -> "明天"
            2L -> "后天"
            -1L -> "昨天"
            -2L -> "前天"
            in 3L..6L -> "周${weekdayChar(date.dayOfWeek.value)}"
            else -> "${date.monthValue}月${date.dayOfMonth}日"
        }
    }
}
