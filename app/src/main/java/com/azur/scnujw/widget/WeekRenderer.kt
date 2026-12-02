package com.azur.scnujw.widget

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF
import com.azur.scnujw.data.SemesterMath
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.ui.screens.keepWordsTogether
import kotlin.math.roundToInt

internal class RenderResult(
    val bitmap: Bitmap,
    val showNav: Boolean,
    val showToday: Boolean,
    val description: String
)

internal fun newCanvas(w: Float, h: Float, scale: Float): Pair<Bitmap, Canvas> {
    val bmp = Bitmap.createBitmap(
        (w * scale).roundToInt().coerceAtLeast(1),
        (h * scale).roundToInt().coerceAtLeast(1),
        Bitmap.Config.ARGB_8888
    )
    val canvas = Canvas(bmp)
    canvas.scale(scale, scale)
    return bmp to canvas
}

/** 居中两行提示：标题 + 说明。 */
internal fun WidgetPainter.placeholder(
    w: Float,
    top: Float,
    bottom: Float,
    title: String,
    sub: String?,
    compact: Boolean = false
) {
    val cy = (top + bottom) / 2f
    val t = text(if (compact) 14f else 15f, 600, theme.textPrimary, align = Paint.Align.CENTER)
    val s = text(if (compact) 11f else 11.5f, 400, theme.textSecondary, align = Paint.Align.CENTER)
    val maxW = w - WidgetMetrics.PAD * 2
    if (sub.isNullOrBlank()) {
        drawText(title, w / 2f, centerBaseline(t, cy), t, maxW)
    } else {
        drawText(title, w / 2f, cy - 3f, t, maxW)
        drawText(sub, w / 2f, cy + 15f, s, maxW)
    }
}

/**
 * 整周视图：按时段分页展示（上午 1–4 节 / 下午 5–8 节 / 晚上 9–11 节），
 * 避免全天 11 节硬塞进 4×4 导致拥挤，同时让晚课清晰完整地呈现。
 * 顶栏 ∧ / ∨ 顺次切换时段并无缝跨周；默认按当前时间自动落位到对应时段。
 */
internal object WeekRenderer {

    internal enum class DaySlot(val index: Int, val label: String, val sections: IntRange) {
        MORNING(0, "上午", 1..4),
        AFTERNOON(1, "下午", 5..8),
        EVENING(2, "晚上", 9..11);

        val count: Int get() = sections.last - sections.first + 1
    }

    private val NameSizes = floatArrayOf(12f, 11.5f, 11f, 10.5f, 10f, 9.5f, 9f)

    fun defaultSlot(snap: WidgetSnapshot): DaySlot {
        val m = snap.nowMinutes
        return when {
            m < 12 * 60 + 10 -> DaySlot.MORNING
            m < 17 * 60 + 50 -> DaySlot.AFTERNOON
            else -> {
                val hasEvening = snap.coursesOfWeek(snap.thisWeek).any { it.endSection >= 9 }
                if (hasEvening) DaySlot.EVENING else DaySlot.AFTERNOON
            }
        }
    }

    fun render(
        snap: WidgetSnapshot,
        slotOffset: Int,
        w: Float,
        h: Float,
        scale: Float,
        dark: Boolean,
        radius: Float
    ): RenderResult {
        val (bmp, canvas) = newCanvas(w, h, scale)
        val theme = WidgetTheme(dark)
        val p = WidgetPainter(canvas, theme)
        p.background(w, h, radius, ambientGlows(w, h))

        if (!snap.signedIn) {
            p.placeholder(w, 0f, h, "登录后显示课表", "打开 SCNU 教务完成登录")
            p.clipCorners(w, h, radius)
            return RenderResult(bmp, showNav = false, showToday = false, description = "SCNU 课表：未登录")
        }

        val pad = WidgetMetrics.PAD
        val baseSlot = defaultSlot(snap)
        val maxTotal = SemesterMath.MAX_WEEK * 3 - 1
        val totalIndex = ((snap.thisWeek - 1) * 3 + baseSlot.index + slotOffset).coerceIn(0, maxTotal)
        val week = totalIndex / 3 + 1
        val slot = DaySlot.entries[totalIndex % 3]
        val monday = snap.mondayOfWeek(week)
        val weekCourses = snap.coursesOfWeek(week)
        val slotCourses = weekCourses.filter { it.endSection >= slot.sections.first && it.startSection <= slot.sections.last }
        val isDefaultView = week == snap.thisWeek && slot == baseSlot
        val showToday = !isDefaultView

        // ── 顶栏：第 N 周 + 日期 / 时段 + ∧ ∨ 翻页 ──
        val small = p.text(13f, 500, theme.textSecondary)
        val big = p.text(22f, 600, theme.textPrimary, tnum = true, tracking = -0.02f)
        val titleBase = pad + 21f
        var x = pad
        canvas.drawText("第", x, titleBase, small); x += small.measureText("第") + 2.5f
        canvas.drawText("$week", x, titleBase, big); x += big.measureText("$week") + 2.5f
        canvas.drawText("周", x, titleBase, small); x += small.measureText("周") + 8f

        val navLeft = if (showToday) WidgetMetrics.todayRight(w) - WidgetMetrics.TODAY_WIDTH else
            WidgetMetrics.prevCx(w) - WidgetMetrics.BUTTON / 2f
        val dateBadge = if (week == snap.thisWeek) {
            "${snap.today.monthValue}月${snap.today.dayOfMonth}日"
        } else {
            val sun = monday.plusDays(6)
            "${monday.monthValue}/${monday.dayOfMonth}–${sun.monthValue}/${sun.dayOfMonth}"
        }
        p.drawText(dateBadge, x, titleBase - 1f, p.text(12.5f, 500, theme.textTertiary, tnum = true), navLeft - x - 6f)

        // 第二行副标题：时段胶囊指示点 + 「下午 · 5–8 节 · 2026-27 秋」
        val subY = pad + 37f
        var sx = pad
        // 三段式微型时段指示点（上午 / 下午 / 晚上）
        for (i in 0..2) {
            val active = i == slot.index
            val dw = if (active) 10f else 4f
            p.roundRect(
                RectF(sx, subY - 5.5f, sx + dw, subY - 2f),
                1.75f,
                if (active) theme.ink else withAlpha(theme.textTertiary, 0.35f)
            )
            sx += dw + 3f
        }
        sx += 4f
        val slotText = "${slot.label} · ${slot.sections.first}–${slot.sections.last} 节"
        val subText = if (snap.daysUntilStart > 0) "$slotText · 距开学 ${snap.daysUntilStart} 天" else "$slotText · ${snap.termLabel}"
        p.drawText(subText, sx, subY, p.text(10.5f, 400, theme.textTertiary, tnum = true), navLeft - sx - 8f)

        p.chevronButton(WidgetMetrics.prevCx(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, WidgetPainter.ChevronDir.UP)
        p.chevronButton(WidgetMetrics.nextCx(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, WidgetPainter.ChevronDir.DOWN)
        if (showToday) {
            p.pill(
                if (week != snap.thisWeek) "本周" else "当前",
                WidgetMetrics.todayRight(w), WidgetMetrics.BUTTON_CY, WidgetMetrics.BUTTON, 11.5f,
                theme.control, theme.textPrimary, minWidth = WidgetMetrics.TODAY_WIDTH
            )
        }

        // ── 网格几何（不设左侧节次栏，把横向空间全留给课程卡片） ──
        val days = if (snap.hideFreeDays && !snap.hasWeekend) (1..5).toList() else (1..7).toList()
        val compactCols = days.size >= 7
        val gridLeft = pad
        val gridRight = w - pad
        val colGap = if (compactCols) 3.5f else 5f
        val colW = (gridRight - gridLeft - colGap * (days.size - 1)) / days.size
        fun colX(i: Int) = gridLeft + i * (colW + colGap)

        val dayTop = pad + WidgetMetrics.HEADER + 4f
        val dayH = 26f
        val gridTop = dayTop + dayH + 5f
        val gridBottom = h - pad

        val rowCount = slot.count
        val rowGap = 5f
        val rowH = (gridBottom - gridTop - rowGap * (rowCount - 1)) / rowCount
        fun rowTop(section: Int): Float = gridTop + (section - slot.sections.first) * (rowH + rowGap)
        fun rowBottom(section: Int): Float = rowTop(section) + rowH

        val todayIndex = days.indexOfFirst { monday.plusDays((it - 1).toLong()) == snap.today }

        // ── 日期头 ──
        days.forEachIndexed { i, day ->
            val date = monday.plusDays((day - 1).toLong())
            val isToday = i == todayIndex
            val cx = colX(i) + colW / 2f
            val wdText = if (compactCols) weekdayChar(day) else "周${weekdayChar(day)}"
            if (isToday) {
                val pillW = (colW * 0.86f).coerceIn(28f, 44f)
                p.roundRect(RectF(cx - pillW / 2f, dayTop + 2f, cx + pillW / 2f, dayTop + dayH - 2f), 11f, theme.ink)
                val tp = p.text(if (compactCols) 10.5f else 11.5f, 600, theme.onInk, align = Paint.Align.CENTER)
                canvas.drawText(wdText, cx, p.centerBaseline(tp, dayTop + dayH / 2f), tp)
            } else {
                val color = if (date < snap.today) theme.textTertiary else theme.textSecondary
                val tp = p.text(if (compactCols) 10.5f else 11.5f, 500, color, align = Paint.Align.CENTER)
                canvas.drawText(wdText, cx, p.centerBaseline(tp, dayTop + dayH / 2f), tp)
            }
        }

        // ── 空节槽：每节一块独立柔和圆角井，呼吸感更强 ──
        val well = if (dark) 0x0BFFFFFF else 0x08000000
        val todayWell = if (dark) 0x13FFFFFF else 0x0D000000
        val cellRadius = if (compactCols) 7f else 9f
        days.forEachIndexed { i, day ->
            val covered = BooleanArray(rowCount)
            slotCourses.filter { it.dayOfWeek == day }.forEach { c ->
                val s = c.startSection.coerceIn(slot.sections.first, slot.sections.last)
                val e = c.endSection.coerceIn(s, slot.sections.last)
                for (sec in s..e) covered[sec - slot.sections.first] = true
            }
            for (sec in slot.sections) {
                if (covered[sec - slot.sections.first]) continue
                p.roundRect(
                    RectF(colX(i), rowTop(sec), colX(i) + colW, rowBottom(sec)),
                    cellRadius,
                    if (i == todayIndex) todayWell else well
                )
            }
        }

        // ── 课程块 ──
        days.forEachIndexed { i, day ->
            val date = monday.plusDays((day - 1).toLong())
            val dayCourses = slotCourses.filter { it.dayOfWeek == day }
            layoutLanes(dayCourses, slot.sections).forEach { placed ->
                val c = placed.course
                val start = c.startSection.coerceIn(slot.sections.first, slot.sections.last)
                val end = c.endSection.coerceIn(start, slot.sections.last)
                val laneW = colW / placed.lanes
                val rect = RectF(
                    colX(i) + placed.lane * laneW + if (placed.lane > 0) 1f else 0f,
                    rowTop(start),
                    colX(i) + (placed.lane + 1) * laneW - if (placed.lane < placed.lanes - 1) 1f else 0f,
                    rowBottom(end)
                )
                val past = snap.isPast(c, date)
                val ongoing = snap.isOngoing(c, date)
                val tone = toneColors(snap.tone(c), theme)
                val layer = if (past) canvas.saveLayerAlpha(
                    rect.left - 2f, rect.top - 2f, rect.right + 2f, rect.bottom + 2f,
                    (theme.pastAlpha * 255).roundToInt()
                ) else -1
                p.tile(rect, cellRadius, tone, emphasized = ongoing)
                drawRichTileContent(p, snap, c, rect, tone, ongoing, compactCols)
                if (layer >= 0) canvas.restoreToCount(layer)
            }
        }

        if (slotCourses.isEmpty()) {
            val midY = (gridTop + gridBottom) / 2f
            val plate = RectF(gridLeft + 34f, midY - 26f, gridRight - 34f, midY + 26f)
            p.roundRect(plate, 16f, withAlpha(theme.bgTop, if (dark) 0.88f else 0.86f))
            p.placeholder(
                w = w,
                top = plate.top, bottom = plate.bottom,
                title = if (weekCourses.isEmpty()) "本周没有课程" else "本时段无课",
                sub = if (snap.daysUntilStart > 0) "距开学还有 ${snap.daysUntilStart} 天"
                else "点击右上角切换其他时段",
                compact = true
            )
        }

        p.clipCorners(w, h, radius)
        val desc = "第 $week 周${slot.label}课表，共 ${slotCourses.size} 节课"
        return RenderResult(bmp, showNav = true, showToday = showToday, description = desc)
    }

    private class Placed(val course: Course, val lane: Int, val lanes: Int)

    private fun layoutLanes(list: List<Course>, window: IntRange): List<Placed> {
        val sorted = list.sortedWith(
            compareBy(
                { it.startSection.coerceIn(window.first, window.last) },
                { -it.endSection.coerceIn(window.first, window.last) }
            )
        )
        val out = mutableListOf<Placed>()
        val cluster = mutableListOf<Pair<Course, Int>>()
        val laneEnds = mutableListOf<Int>()
        var clusterEnd = 0
        fun flush() {
            if (cluster.isEmpty()) return
            val lanes = cluster.maxOf { it.second } + 1
            cluster.forEach { (c, lane) -> out += Placed(c, lane, lanes) }
            cluster.clear(); laneEnds.clear(); clusterEnd = 0
        }
        sorted.forEach { c ->
            val s = c.startSection.coerceIn(window.first, window.last)
            val e = c.endSection.coerceIn(s, window.last)
            if (cluster.isNotEmpty() && s > clusterEnd) flush()
            var lane = laneEnds.indexOfFirst { it < s }
            if (lane < 0) { laneEnds += e; lane = laneEnds.lastIndex } else laneEnds[lane] = e
            cluster += c to lane
            clusterEnd = maxOf(clusterEnd, e)
        }
        flush()
        return out
    }

    /**
     * 宽松时段视图下的课程卡内容：
     * 课程名（粗体）+ 上课时间（等宽数字）+ 课室 + 教师（高度充裕时展示），
     * 进行中的课程在底缘画出细进度条。
     */
    private fun drawRichTileContent(
        p: WidgetPainter,
        snap: WidgetSnapshot,
        c: Course,
        rect: RectF,
        tone: ToneColors,
        ongoing: Boolean,
        compactCols: Boolean
    ) {
        val padH = if (rect.width() < 44f) 3.5f else 5.5f
        val padV = if (rect.height() < 58f) 4f else 6f
        val progressReserve = if (ongoing) 5.5f else 0f
        val w = rect.width() - padH * 2
        val h = rect.height() - padV * 2 - progressReserve
        if (w < 12f || h < 12f) return

        val name = keepWordsTogether(snap.displayName(c))
        val timeText = "${snap.startText(c)}–${snap.endText(c)}"
        val room = c.room.trim()
        val teacher = c.teacher.trim()

        val startIndex = if (compactCols || rect.width() < 48f) 2 else 0
        var chosenSize = NameSizes.last()
        var nameLayout = p.layout(name, p.text(chosenSize, 700, tone.content), w, maxLines = 2, spacing = 1.08f)
        for (idx in startIndex until NameSizes.size) {
            val sz = NameSizes[idx]
            val l = p.layout(name, p.text(sz, 700, tone.content), w, maxLines = 3, spacing = 1.08f)
            val need = l.height + if (h >= 72f) 34f else if (h >= 46f) 16f else 0f
            if (need <= h && l.getEllipsisCount(l.lineCount - 1) == 0) {
                chosenSize = sz
                nameLayout = l
                break
            }
            if (idx == NameSizes.lastIndex) {
                val lineH = p.text(sz, 700, tone.content).fontMetrics.let { (it.descent - it.ascent) * 1.08f }
                val maxLines = ((h - if (h >= 46f) 16f else 0f) / lineH).toInt().coerceIn(1, 3)
                chosenSize = sz
                nameLayout = p.layout(name, p.text(sz, 700, tone.content), w, maxLines = maxLines, spacing = 1.08f)
            }
        }

        val x = rect.left + padH
        var y = rect.top + padV
        val limitY = rect.bottom - padV - progressReserve
        p.drawLayout(nameLayout, x, y)
        y += nameLayout.height + 4.5f

        val metaSize = (chosenSize * 0.80f).coerceIn(8f, 9.5f)
        val metaColor = withAlpha(tone.content, 0.78f)
        val softColor = withAlpha(tone.content, 0.56f)

        // 上课时间：宽度够则单行「14:30–16:00」，窄列自动拆两行
        if (limitY - y >= metaSize + 2f) {
            val timePaint = p.text(metaSize, 500, metaColor, tnum = true)
            val timeStr = if (timePaint.measureText(timeText) <= w) timeText else "${snap.startText(c)}-\n${snap.endText(c)}"
            val tl = p.layout(timeStr, timePaint, w, maxLines = 2, spacing = 1.02f)
            if (y + tl.height <= limitY) {
                p.drawLayout(tl, x, y)
                y += tl.height + 3f
            }
        }

        // 教室
        if (room.isNotEmpty() && limitY - y >= metaSize + 2f) {
            val rl = p.layout(room, p.text(metaSize, 400, metaColor), w, maxLines = 2, spacing = 1.04f)
            if (y + rl.height <= limitY) {
                p.drawLayout(rl, x, y)
                y += rl.height + 2.5f
            }
        }

        // 教师（仅空间充裕时显示）
        if (teacher.isNotEmpty() && limitY - y >= metaSize + 2f) {
            val tel = p.layout(teacher, p.text((metaSize - 0.5f).coerceAtLeast(8f), 400, softColor), w, maxLines = 1)
            if (y + tel.height <= limitY) {
                p.drawLayout(tel, x, y)
            }
        }

        if (ongoing) {
            val range = snap.minutesOf(c)
            val frac = ((snap.nowMinutes - range.first).toFloat() / (range.last - range.first).coerceAtLeast(1)).coerceIn(0f, 1f)
            val py = rect.bottom - 4f
            p.line(x, py, rect.right - padH, py, 2f, withAlpha(tone.accent, 0.24f))
            if (frac > 0f) p.line(x, py, x + w * frac, py, 2f, tone.accent)
        }
    }
}
