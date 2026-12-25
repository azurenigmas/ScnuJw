package com.azur.scnujw.data.notification

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.NotifiedEventStore
import com.azur.scnujw.data.WidgetCache
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * 考前与作业截止提醒调度器：
 * - 考试：考前一晚 20:00（若已过 20:00 则为当天 08:00，若距离开考不足 2 小时则跳过避免过晚打扰）；
 * - 作业：截止前 24 小时与 2 小时提醒，已提交作业自动跳过；
 * - 使用 NotifiedEventStore 防重，并通过 AlarmManager.setAndAllowWhileIdle 精准唤醒最近一条提醒。
 */
object DeadlineReminderScheduler {
    const val ACTION_DEADLINE_ALARM = "com.azur.scnujw.action.DEADLINE_ALARM"
    private const val EXTRA_KEY = "extra_key"
    private const val EXTRA_TITLE = "extra_title"
    private const val EXTRA_CONTENT = "extra_content"
    private const val EXTRA_TARGET_CARD = "extra_target_card"
    private const val ALARM_REQUEST_CODE = 7102
    private const val TAG = "ScnuDeadline"

    private data class PlannedReminder(
        val triggerAtMs: Long,
        val key: String,
        val title: String,
        val content: String,
        val targetCard: String
    )

    fun reschedule(context: Context, nowMs: Long = System.currentTimeMillis()) {
        val appContext = context.applicationContext
        val cache = WidgetCache.read(appContext)
        if (cache == null || !cache.signedIn) {
            cancel(appContext)
            return
        }
        val eventStore = NotifiedEventStore(appContext)
        val zone = ZoneId.systemDefault()
        val timeFmt = DateTimeFormatter.ofPattern("MM-dd HH:mm", Locale.CHINA).withZone(zone)
        val planned = mutableListOf<PlannedReminder>()

        cache.upcomingExams.forEach { exam ->
            if (exam.timestamp <= nowMs) return@forEach
            val examDate = Instant.ofEpochMilli(exam.timestamp).atZone(zone).toLocalDate()
            val eveAt = examDate.minusDays(1).atTime(20, 0).atZone(zone).toInstant().toEpochMilli()
            val morningAt = examDate.atTime(8, 0).atZone(zone).toInstant().toEpochMilli()
            val where = DisplayTextFormatter.splitExamPlace(exam.location).room.ifBlank { exam.location }
            val placeText = if (where.isBlank()) "" else " · $where"
            val name = DisplayTextFormatter.cleanCourseName(exam.name)

            if (eveAt > nowMs + 60_000L && eveAt < exam.timestamp) {
                planned += PlannedReminder(
                    triggerAtMs = eveAt,
                    key = "ddl:exam_eve:${exam.id}",
                    title = "明日考试提醒",
                    content = "《$name》${exam.timeText}$placeText",
                    targetCard = ScnuNotifier.TARGET_CARD_EXAMS
                )
            } else if (morningAt > nowMs + 60_000L && morningAt < exam.timestamp - 30 * 60_000L) {
                planned += PlannedReminder(
                    triggerAtMs = morningAt,
                    key = "ddl:exam_morn:${exam.id}",
                    title = "今日考试提醒",
                    content = "《$name》${exam.timeText}$placeText",
                    targetCard = ScnuNotifier.TARGET_CARD_EXAMS
                )
            }
        }

        cache.pendingAssignments.forEach { assignment ->
            if (assignment.submitted || assignment.dueDate <= nowMs) return@forEach
            val course = DisplayTextFormatter.cleanCourseName(assignment.courseName)
            val title = DisplayTextFormatter.cleanItemTitle(assignment.name, fallback = "${course}作业")
            val dueStr = timeFmt.format(Instant.ofEpochMilli(assignment.dueDate))

            val t24 = assignment.dueDate - 24L * 3600_000L
            if (t24 > nowMs + 60_000L) {
                planned += PlannedReminder(
                    triggerAtMs = t24,
                    key = "ddl:assign_24h:${assignment.id}",
                    title = "作业将于 24 小时后截止",
                    content = "《$course》$title · 截止 $dueStr",
                    targetCard = ScnuNotifier.TARGET_CARD_ASSIGNMENTS
                )
            }
            val t2 = assignment.dueDate - 2L * 3600_000L
            if (t2 > nowMs + 60_000L) {
                planned += PlannedReminder(
                    triggerAtMs = t2,
                    key = "ddl:assign_2h:${assignment.id}",
                    title = "作业将于 2 小时后截止",
                    content = "《$course》$title · 截止 $dueStr",
                    targetCard = ScnuNotifier.TARGET_CARD_ASSIGNMENTS
                )
            }
        }

        val next = planned
            .filterNot { eventStore.hasKey(it.key) }
            .minByOrNull { it.triggerAtMs }

        if (next == null) {
            cancel(appContext)
            return
        }

        val am = appContext.getSystemService(Context.ALARM_SERVICE) as? AlarmManager ?: return
        val pi = PendingIntent.getBroadcast(
            appContext,
            ALARM_REQUEST_CODE,
            Intent(appContext, DeadlineReminderReceiver::class.java).apply {
                action = ACTION_DEADLINE_ALARM
                putExtra(EXTRA_KEY, next.key)
                putExtra(EXTRA_TITLE, next.title)
                putExtra(EXTRA_CONTENT, next.content)
                putExtra(EXTRA_TARGET_CARD, next.targetCard)
            },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        runCatching {
            am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, next.triggerAtMs, pi)
        }.onFailure {
            Log.w(TAG, "schedule alarm failed", it)
        }
    }

    fun cancel(context: Context) {
        val am = context.getSystemService(Context.ALARM_SERVICE) as? AlarmManager ?: return
        val pi = PendingIntent.getBroadcast(
            context,
            ALARM_REQUEST_CODE,
            Intent(context, DeadlineReminderReceiver::class.java).apply {
                action = ACTION_DEADLINE_ALARM
            },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        am.cancel(pi)
    }

    internal fun handleAlarm(context: Context, intent: Intent) {
        val key = intent.getStringExtra(EXTRA_KEY).orEmpty()
        val title = intent.getStringExtra(EXTRA_TITLE).orEmpty()
        val content = intent.getStringExtra(EXTRA_CONTENT).orEmpty()
        val targetCard = intent.getStringExtra(EXTRA_TARGET_CARD) ?: ScnuNotifier.TARGET_CARD_ASSIGNMENTS
        if (key.isNotBlank() && title.isNotBlank()) {
            val app = context.applicationContext as? ScnuApplication
            val notifier = app?.container?.notifier ?: ScnuNotifier(context.applicationContext)
            notifier.notifyDeadline(key, title, content, targetCard)
        }
        reschedule(context.applicationContext)
    }
}

class DeadlineReminderReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != DeadlineReminderScheduler.ACTION_DEADLINE_ALARM) return
        val pending = goAsync()
        CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
            try {
                DeadlineReminderScheduler.handleAlarm(context.applicationContext, intent)
            } finally {
                pending.finish()
            }
        }
    }
}
