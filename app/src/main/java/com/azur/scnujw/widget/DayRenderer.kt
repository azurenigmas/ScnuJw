package com.azur.scnujw.widget

import android.graphics.Paint
import android.graphics.RectF
import com.azur.scnujw.data.local.Course
import java.time.LocalDate
import kotlin.math.roundToInt

/**
 * 日视图渲染器，支撑三种独立小组件版式：
 * - STRIP（4×1）：日期块 + 当前 / 下一节摘要 + 倒计时胶囊；
 * - COMPACT（2×2）：聚焦当前 / 下一节 + 当天进度圆点；全部结束后自动切换为明日首节（周日晚预告周一）；
 * - LIST（4×2 及以上）：日程时间轴 + 进行中进度条 + 右上快速刷新 + 全部结束后无缝切换完整「明日预告」并可切回今日。
 */
internal object DayRenderer {

    enum class Mode { STRIP, COMPACT, LIST }

    fun render(
        snap: WidgetSnapshot,
        dayOffset: Int,
        w: Float,
        h: Float,
        scale: Float,
        dark: Boolean,
        radius: Float,
        fontScale: Float = 1f,
        forcedMode: Mode? = null
    ): RenderResult {
        val (bmp, canvas) = newCanvas(w, h, scale)
        val theme = WidgetTheme(dark)
        val p = WidgetPainter(canvas, theme, fontScale)
        val mode = forcedMode ?: when {
            h < 110f -> Mode.STRIP
            w < 230f -> Mode.COMPACT
            else -> Mode.LIST
        }

        if (!snap.signedIn) {
            p.background(w, h, radius, ambientGlows(w, h))
            p.placeholder(w, 0f, h, "登录后显示课表", if (mode == Mode.STRIP) null else "打开 SCNU 教务完成登录", compact = mode != Mode.LIST)
            p.clipCorners(w, h, radius)
            return RenderResult(bmp, showNav = false, showToday = false, showRefresh = false, description = "SCNU 课表：未登录")
        }

        if (!snap.synced && snap.courses.isEmpty()) {
            p.background(w, h, radius, ambientGlows(w, h))
            p.placeholder(w, 0f, h, "打开应用同步课表", if (mode == Mode.STRIP) null else "首次同步后自动显示日程", compact = mode != Mode.LIST)
            p.clipCorners(w, h, radius)
            return RenderResult(bmp, showNav = false, showToday = false, showRefresh = false, description = "SCNU 课表：待同步")
        }

        val todayCourses = snap.coursesOn(snap.today)
        val autoTomorrow = mode == Mode.LIST && dayOffset == 0 && snap.shouldPreviewTomorrow() &&
            snap.nextClassDay(snap.today)?.first == snap.today.plusDays(1)
        val effectiveOffset = when {
            mode != Mode.LIST -> 0
            autoTomorrow -> 1
            else -> dayOffset
        }
        val date = snap.today.plusDays(effectiveOffset.toLong())
        val courses = snap.coursesOn(date)
        val ongoing = courses.firstOrNull { snap.isOngoing(it, date) }
        val upcoming = courses.firstOrNull { !snap.isPast(it, date) && !snap.isOngoing(it, date) }
        val focus = ongoing ?: upcoming
        val accent = (focus ?: courses.firstOrNull())?.let { toneColors(snap.tone(it), theme).tint }
        p.background(w, h, radius, ambientGlows(w, h, accent))

        when (mode) {
            Mode.LIST -> drawList(p, snap, date, effectiveOffset, autoTomorrow, todayCourses.isNotEmpty(), courses, ongoing, upcoming, w, h)
            Mode.COMPACT -> drawCompact(p, snap, date, courses, ongoing, focus, w, h)
            Mode.STRIP -> drawStrip(p, snap, date, courses, ongoing, focus, w, h)
        }
        p.clipCorners(w, h, radius)

        val desc = buildString {
            append("${date.monthValue}月${date.dayOfMonth}日 周${weekdayChar(date.dayOfWeek.value)}，")
            if (autoTomorrow) append("明日预告，")
            if (courses.isEmpty()) append("无课") else {
                append("${courses.size} 节课")
                focus?.let { append("，${if (it == ongoing) "正在上" else "下一节"}：${snap.displayName(it)} ${snap.startText(it)}") }
            }
        }
        return RenderResult(
            bitmap = bmp,
            showNav = mode == Mode.LIST,
            showToday = mode == Mode.LIST && (effectiveOffset != 0 || autoTomorrow),
            showRefresh = mode == Mode.LIST,
            description = desc
        )
    }

    private fun drawList(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        date: LocalDate,
        offset: Int,
        autoTomorrow: Boolean,
        hasTodayCourses: Boolean,
        courses: List<Course>,
        ongoing: Course?,
        upcoming: Course?,
        w: Float,
        h: Float
    ) {
        val theme = p.theme
        val canvas = p.canvas
        val pad = WidgetMetrics.PAD

        val title = p.text(20f, 600, theme.textPrimary, tnum = true, tracking = -0.01f)
        val titleText = "${date.monthValue}月${date.dayOfMonth}日"
        canvas.drawText(titleText, pad, pad + 20f, title)
        val tag = p.text(12.5f, 500, theme.textSecondary)
        val afterTitleX = pad + title.measureText(titleText) + 6f
        canvas.drawText("周${weekdayChar(date.dayOfWeek.value)}", afterTitleX, pad + 20f, tag)

        val showToday = offset != 0 || autoTomorrow
        val navLeft = if (showToday) WidgetMetrics.todayRight(w) - WidgetMetrics.TODAY_WIDTH - WidgetMetrics.BUTTON - WidgetMetrics.BUTTON_GAP
        else WidgetMetrics.prevCx(w) - WidgetMetrics.BUTTON / 2f - WidgetMetrics.BUTTON - WidgetMetrics.BUTTON_GAP

        if (autoTomorrow) {
            val pillX = afterTitleX + tag.measureText("周${weekdayChar(date.dayOfWeek.value)}") + 7f
            if (pillX + 52f < navLeft) {
                val pillW = p.pill(
                    "明日预告", pillX + 52f, pad + 15f, 17f, 9.5f,
                    withAlpha(theme.urgent, if (theme.dark) 0.22f else 0.14f),
                    theme.urgent
                )
                @Suppress("UNUSED_VARIABLE") val ignored = pillW
            }
        }

        val week = snap.weekOfDate(date)
        val parts = buildList {
            if (autoTomorrow && hasTodayCourses) add("今日已结束")
            else relativeDay(date, snap.today).takeIf { offset != 0 }?.let(::add)
            when {
                week != null -> add("第 $week 周")
                date < snap.semesterStart -> add("距开学 ${snap.semesterStart.toEpochDay() - date.toEpochDay()} 天")
                else -> add("假期")
            }
            add(if (courses.isEmpty()) "无课" else "${courses.size} 节课")
        }
        p.drawText(parts.joinToString(" · "), pad, pad + 36f, p.text(10.5f, 400, theme.textTertiary, tnum = true), navLeft - pad - 4f)

        // 右侧按钮组（从右到左）：下翻、上翻、快速刷新、回到今天
        p.chevronButton(WidgetMetrics.nextCx(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, left = false)
        p.chevronButton(WidgetMetrics.prevCx(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, left = true)
        val refreshCx = WidgetMetrics.todayRight(w) - WidgetMetrics.BUTTON / 2f
        p.refreshButton(refreshCx, WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON)
        if (showToday) {
            p.pill(
                if (autoTomorrow) "看今天" else "今天",
                refreshCx - WidgetMetrics.BUTTON / 2f - WidgetMetrics.BUTTON_GAP,
                WidgetMetrics.BUTTON_CY,
                WidgetMetrics.BUTTON,
                11f,
                theme.control,
                theme.textPrimary,
                minWidth = WidgetMetrics.TODAY_WIDTH
            )
        }

        val top = pad + WidgetMetrics.HEADER + 3f
        val bottom = h - pad + 2f

        val allDone = date == snap.today && courses.isNotEmpty() && courses.all { snap.isPast(it, date) }
        if (courses.isEmpty() || allDone) {
            val headline = when {
                allDone -> "今天的课都上完了"
                snap.daysUntilStart > 0 && date == snap.today -> "距开学还有 ${snap.daysUntilStart} 天"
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
            canvas.drawText(text, pad, y + 8.5f, p.text(10.5f, 500, theme.textTertiary))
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

        if (isOngoing) p.tile(card, 12f, tone) else p.rowCard(card, 11f)
        val primary = if (isOngoing) tone.content else theme.textPrimary
        val secondary = if (isOngoing) withAlpha(tone.content, 0.80f) else theme.textSecondary
        val tertiary = if (isOngoing) withAlpha(tone.content, 0.66f) else theme.textTertiary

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
        val minsAway = snap.minutesUntilStart(c, date)
        if (isOngoing) {
            labelW = p.pill("进行中", right, card.top + 14f, 17f, 10f, theme.ink, theme.onInk) + 8f
        } else if (isNext && date == snap.today) {
            val badge = if (minsAway != null && minsAway < 60) "${minsAway}分钟后" else "下一节"
            val bg = if (minsAway != null && minsAway <= 20) withAlpha(theme.urgent, 0.16f) else theme.control
            val fg = if (minsAway != null && minsAway <= 20) theme.urgent else theme.textPrimary
            labelW = p.pill(badge, right, card.top + 14f, 17f, 10f, bg, fg) + 8f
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
            val next = snap.nextClassDay(date)
            if (next != null) {
                val (d, list) = next
                val first = list.first()
                val tone = toneColors(snap.tone(first), theme)
                val labelY = pad + 34f
                p.circle(pad + 3f, labelY - 3.6f, 3f, theme.urgent)
                canvas.drawText(
                    "${relativeDay(d, snap.today)}首节",
                    pad + 10f, labelY, p.text(11f, 600, theme.urgent)
                )
                val midTop = labelY + 8f
                val nameLayout = p.layout(snap.displayName(first), p.text(16f, 600, theme.textPrimary), maxW, maxLines = 2, spacing = 1.08f)
                p.drawLayout(nameLayout, pad, midTop)
                var y = midTop + nameLayout.height + 16f
                canvas.drawText(
                    "${snap.startText(first)} – ${snap.endText(first)}",
                    pad, y, p.text(12.5f, 600, theme.textPrimary, tnum = true)
                )
                val room = first.room.trim()
                if (room.isNotEmpty() && y + 16f < dotsY - 6f) {
                    y += 15f
                    p.drawText(room, pad, y, p.text(11.5f, 400, theme.textSecondary), maxW)
                }
                if (courses.isNotEmpty()) {
                    drawDots(p, snap, date, courses, null, pad, dotsY, w)
                } else {
                    canvas.drawText("共 ${list.size} 节", w - pad, p.centerBaseline(p.text(10f, 500, theme.textTertiary), dotsY), p.text(10f, 500, theme.textTertiary, tnum = true, align = Paint.Align.RIGHT))
                }
                p.roundRect(RectF(pad, h - pad - 22f, pad + 3f, h - pad - 12f), 1.5f, tone.accent)
            } else {
                val headline = if (courses.isEmpty()) "今日无课" else "今天的课\n都上完了"
                val hl = p.layout(headline, p.text(17f, 600, theme.textPrimary), maxW, maxLines = 2, spacing = 1.1f)
                p.drawLayout(hl, pad, pad + 30f)
                if (courses.isNotEmpty()) drawDots(p, snap, date, courses, null, pad, dotsY, w)
            }
            return
        }

        val tone = toneColors(snap.tone(focus), theme)
        val labelY = pad + 34f
        val minsAway = snap.minutesUntilStart(focus, date)
        val statusText = when {
            focus == ongoing -> "进行中"
            minsAway != null && minsAway < 60 -> "${minsAway}分钟后"
            else -> "下一节"
        }
        val statusColor = if (minsAway != null && minsAway <= 20) theme.urgent else theme.textSecondary
        p.circle(pad + 3f, labelY - 3.6f, 3f, if (minsAway != null && minsAway <= 20) theme.urgent else tone.accent)
        canvas.drawText(statusText, pad + 10f, labelY, p.text(11f, 500, statusColor))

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
        val minsAway = snap.minutesUntilStart(focus, date)
        val label = when {
            focus == ongoing -> "进行中"
            minsAway != null && minsAway < 60 -> "${minsAway}分钟后"
            else -> "下一节"
        }
        val pillBg = when {
            focus == ongoing -> theme.ink
            minsAway != null && minsAway <= 20 -> withAlpha(theme.urgent, 0.18f)
            else -> theme.control
        }
        val pillFg = when {
            focus == ongoing -> theme.onInk
            minsAway != null && minsAway <= 20 -> theme.urgent
            else -> theme.textPrimary
        }
        val labelW = p.pill(label, w - pad, cy - 7f, 18f, 10f, pillBg, pillFg)
        p.drawText(snap.displayName(focus), tx, cy - 2f, p.text(14.5f, 600, theme.textPrimary), w - pad - labelW - 8f - tx)
        val meta = listOf("${snap.startText(focus)} – ${snap.endText(focus)}", focus.room.trim())
            .filter { it.isNotBlank() }.joinToString("  ·  ")
        p.drawText(meta, tx, cy + 15f, p.text(11.5f, 400, theme.textSecondary, tnum = true), w - pad - tx)
    }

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
