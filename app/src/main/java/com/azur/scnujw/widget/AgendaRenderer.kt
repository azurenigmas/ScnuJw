package com.azur.scnujw.widget

import android.graphics.Paint
import android.graphics.RectF
import com.azur.scnujw.data.notification.ScnuNotifier
import com.azur.scnujw.util.DisplayTextFormatter
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * 考程与 DDL 待办小组件（4×2 可缩放至 2×2）：
 * 汇总即将到来的考试（天数倒计时 + 考场 + 座位）与未提交的砺儒云作业（<=48h 赤陶高亮）。
 */
internal object AgendaRenderer {

    private const val HOUR_MS = 3600_000L
    private const val DAY_MS = 24L * HOUR_MS
    private const val URGENT_WINDOW_MS = 48L * HOUR_MS

    private data class AgendaRow(
        val badge: String,
        val title: String,
        val subtitle: String,
        val trailing: String,
        val urgent: Boolean,
        val isExam: Boolean,
        val sortTime: Long
    )

    fun render(
        snap: WidgetSnapshot,
        w: Float,
        h: Float,
        scale: Float,
        dark: Boolean,
        radius: Float,
        fontScale: Float = 1f
    ): Pair<RenderResult, String> {
        val (bmp, canvas) = newCanvas(w, h, scale)
        val theme = WidgetTheme(dark)
        val p = WidgetPainter(canvas, theme, fontScale)
        val nowMs = snap.now.atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val timeFmt = DateTimeFormatter.ofPattern("MM-dd HH:mm", Locale.CHINA).withZone(ZoneId.systemDefault())

        val rows = buildList {
            snap.upcomingExams.filter { it.timestamp == 0L || it.timestamp > nowMs }.forEach { exam ->
                val place = DisplayTextFormatter.splitExamPlace(exam.location).room.ifBlank { exam.location }
                val seat = exam.seat.takeIf { it.isNotBlank() && !DisplayTextFormatter.isExamUnreleased(it) }?.let { "座位 $it" }
                val meta = listOf(place, seat).filterNotNull().filter { it.isNotBlank() }.joinToString(" · ")
                val remaining = if (exam.timestamp > nowMs) exam.timestamp - nowMs else null
                add(
                    AgendaRow(
                        badge = "考试",
                        title = DisplayTextFormatter.cleanCourseName(exam.name),
                        subtitle = meta.ifBlank { exam.timeText.ifBlank { "考场待定" } },
                        trailing = if (exam.timestamp > nowMs) {
                            DisplayTextFormatter.formatExamCountdown(exam.timestamp, nowMs, suffix = "后", compact = true)
                        } else {
                            "待定"
                        },
                        urgent = remaining != null && remaining <= URGENT_WINDOW_MS,
                        isExam = true,
                        sortTime = if (exam.timestamp > 0L) exam.timestamp else Long.MAX_VALUE - 1
                    )
                )
            }
            snap.pendingAssignments.filter { !it.submitted }.forEach { assignment ->
                val course = DisplayTextFormatter.cleanCourseName(assignment.courseName)
                val title = DisplayTextFormatter.cleanItemTitle(assignment.name, fallback = "${course}作业")
                val remaining = if (assignment.dueDate > 0L) assignment.dueDate - nowMs else null
                val sub = buildString {
                    append(course)
                    if (assignment.dueDate > 0L) append(" · ").append(timeFmt.format(Instant.ofEpochMilli(assignment.dueDate)))
                }
                add(
                    AgendaRow(
                        badge = "作业",
                        title = title,
                        subtitle = sub,
                        trailing = formatRemaining(remaining),
                        urgent = remaining != null && remaining in 1..URGENT_WINDOW_MS,
                        isExam = false,
                        sortTime = if (assignment.dueDate > 0L) assignment.dueDate else Long.MAX_VALUE
                    )
                )
            }
        }.sortedBy { it.sortTime }

        val hasUrgent = rows.any { it.urgent }
        val accent = if (hasUrgent) theme.urgent else null
        p.background(w, h, radius, ambientGlows(w, h, accent))

        if (!snap.signedIn) {
            p.placeholder(w, 0f, h, "登录后查看待办", "打开 SCNU 教务完成登录", compact = w < 220f)
            p.clipCorners(w, h, radius)
            return RenderResult(bmp, showNav = false, showToday = false, description = "考程与作业：未登录") to ScnuNotifier.TARGET_CARD_ASSIGNMENTS
        }

        val pad = WidgetMetrics.PAD
        val compact = w < 220f
        canvas.drawText("考程与作业", pad, pad + 18f, p.text(if (compact) 15f else 18f, 600, theme.textPrimary))
        val urgentCount = rows.count { it.urgent }
        if (urgentCount > 0) {
            p.pill(
                "$urgentCount 项临期",
                w - pad,
                pad + 13f,
                18f,
                9.5f,
                withAlpha(theme.urgent, if (dark) 0.22f else 0.14f),
                theme.urgent
            )
        } else if (rows.isNotEmpty()) {
            canvas.drawText(
                "${rows.size} 项待办",
                w - pad,
                pad + 17f,
                p.text(10.5f, 500, theme.textTertiary, tnum = true, align = Paint.Align.RIGHT)
            )
        }

        val top = pad + 32f
        val bottom = h - pad
        if (rows.isEmpty()) {
            val title = if (!snap.synced) "打开应用同步待办" else "暂无近期考试与作业"
            p.placeholder(w, top, bottom, title, null, compact = compact)
            p.clipCorners(w, h, radius)
            return RenderResult(bmp, showNav = false, showToday = false, description = title) to ScnuNotifier.TARGET_CARD_ASSIGNMENTS
        }

        val rowH = if (compact) 42f else 40f
        val gap = 6f
        val fit = ((bottom - top + gap) / (rowH + gap)).toInt().coerceAtLeast(1)
        var y = top
        rows.take(fit).forEach { row ->
            val barColor = if (row.urgent) theme.urgent else if (row.isExam) 0xFF5B8DB8.toInt() else 0xFF8C7BC4.toInt()
            val card = RectF(pad - 2f, y, w - pad + 2f, y + rowH)
            val cardBg = if (row.urgent) {
                withAlpha(theme.urgent, if (dark) 0.14f else 0.08f)
            } else {
                theme.rowSurface
            }
            val cardBorder = if (row.urgent) {
                withAlpha(theme.urgent, if (dark) 0.34f else 0.22f)
            } else {
                theme.rowBorder
            }
            p.rowCard(card, 11f, tintFill = cardBg, borderColor = cardBorder)
            p.roundRect(RectF(card.left + 7f, card.top + 8f, card.left + 10f, card.bottom - 8f), 1.5f, barColor)

            val rightEdge = card.right - 8f
            val pillBg = if (row.urgent) {
                withAlpha(theme.urgent, if (dark) 0.26f else 0.16f)
            } else {
                theme.control
            }
            val pillFg = if (row.urgent) theme.urgent else theme.textSecondary
            val pillW = p.pill(row.trailing, rightEdge, card.centerY(), 19f, 10f, pillBg, pillFg, padH = 7f)

            val tx = card.left + 18f
            val maxTitleW = rightEdge - pillW - 8f - tx
            p.drawText(row.title, tx, card.top + 17.5f, p.text(13f, 600, theme.textPrimary), maxTitleW)
            p.drawText("${row.badge} · ${row.subtitle}", tx, card.top + 32f, p.text(10.5f, 400, theme.textTertiary, tnum = true), maxTitleW)
            y += rowH + gap
        }

        p.clipCorners(w, h, radius)
        val firstTarget = if (rows.first().isExam) ScnuNotifier.TARGET_CARD_EXAMS else ScnuNotifier.TARGET_CARD_ASSIGNMENTS
        val desc = "考程与作业，共 ${rows.size} 项待办" + if (urgentCount > 0) "，其中 $urgentCount 项临期" else ""
        return RenderResult(bmp, showNav = false, showToday = false, description = desc) to firstTarget
    }

    private fun formatRemaining(remainingMs: Long?): String = when {
        remainingMs == null -> "待定"
        remainingMs <= 0L -> "已截止"
        remainingMs >= DAY_MS -> "${remainingMs / DAY_MS}天后"
        remainingMs >= HOUR_MS -> "${remainingMs / HOUR_MS}小时"
        else -> "${(remainingMs / 60_000L).coerceAtLeast(1L)}分钟"
    }
}
