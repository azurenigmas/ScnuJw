package com.azur.scnujw.data.notification

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.azur.scnujw.MainActivity
import com.azur.scnujw.R
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.NotifiedEventStore
import com.azur.scnujw.data.SettingsStore
import com.azur.scnujw.data.local.SyncDiff
import com.azur.scnujw.data.network.effectiveGpa
import com.azur.scnujw.util.DisplayTextFormatter
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

/**
 * 通知中心（3 通道、线程安全 DateTimeFormatter、分组折叠、防重与深链跳转）。
 * - 前台同步：仅记录已通知键并返回简明摘要，避免系统弹窗打扰正在使用的用户。
 * - 后台巡检：按类别分组推送通知，单批超过 3 条时使用 InboxStyle 汇总。
 */
class ScnuNotifier(
    private val context: Context,
    private val eventStore: NotifiedEventStore = NotifiedEventStore(context)
) {

    private val appContext = context.applicationContext

    fun ensureChannels() {
        val manager = appContext.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val highAlerts = NotificationChannel(
            CHANNEL_HIGH_ALERTS,
            "成绩与调停课",
            NotificationManager.IMPORTANCE_HIGH
        ).apply {
            description = "新成绩发布以及教务调课、停课提醒"
            enableVibration(true)
        }
        val deadlines = NotificationChannel(
            CHANNEL_DEADLINES,
            "考试与作业截止提醒",
            NotificationManager.IMPORTANCE_HIGH
        ).apply {
            description = "考前提醒及砺儒云作业截止前 24 小时 / 2 小时提醒"
            enableVibration(true)
        }
        val moodleUpdates = NotificationChannel(
            CHANNEL_MOODLE_UPDATES,
            "砺儒云动态",
            NotificationManager.IMPORTANCE_DEFAULT
        ).apply {
            description = "新增考试安排、砺儒云作业与课程公告动态"
        }
        manager.createNotificationChannels(listOf(highAlerts, deadlines, moodleUpdates))
    }

    /**
     * 处理同步差量：返回可用于前台 Toast 的摘要；在后台时直接发布系统通知。
     */
    fun publish(
        diff: SyncDiff,
        settings: SettingsStore.AppSettings,
        forceBackground: Boolean = false
    ): String? {
        if (diff.isEmpty) return null

        val freshGradeIds = eventStore.filterNew(
            NotifiedEventStore.MODULE_GRADES,
            diff.newGrades.map { "${it.id}:${it.score.trim()}" }
        ).toSet()
        val freshGrades = diff.newGrades.filter { "${it.id}:${it.score.trim()}" in freshGradeIds }

        val freshExamIds = eventStore.filterNew(
            NotifiedEventStore.MODULE_EXAMS,
            diff.newExams.map { it.id }
        ).toSet()
        val freshExams = diff.newExams.filter { it.id in freshExamIds }

        val freshAssignIds = eventStore.filterNew(
            NotifiedEventStore.MODULE_ASSIGNMENTS,
            diff.newAssignments.map { it.id }
        ).toSet()
        val freshAssignments = diff.newAssignments.filter { it.id in freshAssignIds }

        val freshAnnIds = eventStore.filterNew(
            NotifiedEventStore.MODULE_ANNOUNCEMENTS,
            diff.newAnnouncements.map { it.id }
        ).toSet()
        val freshAnnouncements = diff.newAnnouncements.filter { it.id in freshAnnIds }

        val freshMsgIds = eventStore.filterNew(
            NotifiedEventStore.MODULE_MESSAGES,
            diff.newMessages.map { it.id }
        ).toSet()
        val freshMessages = diff.newMessages.filter { it.id in freshMsgIds }

        val summaryParts = buildList {
            if (freshGrades.isNotEmpty() && settings.notifyGrades) add("${freshGrades.size} 门新成绩")
            if (freshExams.isNotEmpty() && settings.notifyExams) add("${freshExams.size} 场新考试")
            if (freshAssignments.isNotEmpty() && settings.notifyAssignments) add("${freshAssignments.size} 项新作业")
            if (freshAnnouncements.isNotEmpty() && settings.notifyAnnouncements) add("${freshAnnouncements.size} 条新公告")
            if (freshMessages.isNotEmpty() && settings.notifyMessages) add("${freshMessages.size} 条调停课消息")
        }
        if (summaryParts.isEmpty()) return null

        val foreground = !forceBackground && ScnuApplication.isInForeground
        if (foreground) {
            return "发现新动态：" + summaryParts.joinToString("、")
        }

        ensureChannels()

        if (settings.notifyGrades && freshGrades.isNotEmpty()) {
            publishGroup(
                channel = CHANNEL_HIGH_ALERTS,
                groupKey = GROUP_GRADES,
                summaryId = SUMMARY_ID_GRADES,
                summaryTitle = "新成绩发布",
                targetTab = TARGET_TAB_HUB,
                targetCard = TARGET_CARD_GRADES,
                items = freshGrades.map { grade ->
                    val effectiveGpa = grade.effectiveGpa()
                    val gpaText = if (effectiveGpa >= 0) " (绩点 ${format(effectiveGpa)})" else ""
                    NotifyEntry(
                        id = notifId("grade", grade.id),
                        title = "新成绩发布",
                        text = "《${DisplayTextFormatter.cleanCourseName(grade.name)}》${grade.score}$gpaText"
                    )
                }
            )
        }

        if (settings.notifyExams && freshExams.isNotEmpty()) {
            publishGroup(
                channel = CHANNEL_MOODLE_UPDATES,
                groupKey = GROUP_EXAMS,
                summaryId = SUMMARY_ID_EXAMS,
                summaryTitle = "新增考试安排",
                targetTab = TARGET_TAB_HUB,
                targetCard = TARGET_CARD_EXAMS,
                items = freshExams.map { exam ->
                    val where = if (exam.location.isBlank()) "" else " · ${exam.location}"
                    NotifyEntry(
                        id = notifId("exam", exam.id),
                        title = "新增考试安排",
                        text = "《${DisplayTextFormatter.cleanCourseName(exam.name)}》${exam.timeText}$where"
                    )
                }
            )
        }

        if (settings.notifyAssignments && freshAssignments.isNotEmpty()) {
            publishGroup(
                channel = CHANNEL_MOODLE_UPDATES,
                groupKey = GROUP_ASSIGNMENTS,
                summaryId = SUMMARY_ID_ASSIGNMENTS,
                summaryTitle = "砺儒云新作业",
                targetTab = TARGET_TAB_HUB,
                targetCard = TARGET_CARD_ASSIGNMENTS,
                items = freshAssignments.map { assignment ->
                    val due = if (assignment.dueDate > 0) " · 截止 ${formatMillis(assignment.dueDate)}" else ""
                    val course = DisplayTextFormatter.cleanCourseName(assignment.courseName)
                    val title = DisplayTextFormatter.cleanItemTitle(assignment.name, fallback = "${course}作业")
                    NotifyEntry(
                        id = notifId("assign", assignment.id),
                        title = "砺儒云新作业",
                        text = "《$course》$title$due"
                    )
                }
            )
        }

        if (settings.notifyAnnouncements && freshAnnouncements.isNotEmpty()) {
            publishGroup(
                channel = CHANNEL_MOODLE_UPDATES,
                groupKey = GROUP_ANNOUNCEMENTS,
                summaryId = SUMMARY_ID_ANNOUNCEMENTS,
                summaryTitle = "砺儒云新公告",
                targetTab = TARGET_TAB_HUB,
                targetCard = TARGET_CARD_ANNOUNCEMENTS,
                items = freshAnnouncements.map { ann ->
                    NotifyEntry(
                        id = notifId("ann", ann.id),
                        title = "砺儒云新公告",
                        text = "《${DisplayTextFormatter.cleanCourseName(ann.courseName)}》${ann.subject}"
                    )
                }
            )
        }

        if (settings.notifyMessages && freshMessages.isNotEmpty()) {
            publishGroup(
                channel = CHANNEL_HIGH_ALERTS,
                groupKey = GROUP_MESSAGES,
                summaryId = SUMMARY_ID_MESSAGES,
                summaryTitle = "调课与停课提醒",
                targetTab = TARGET_TAB_TIMETABLE,
                targetCard = null,
                openMessages = true,
                items = freshMessages.map { msg ->
                    NotifyEntry(
                        id = notifId("msg", msg.id),
                        title = msg.title,
                        text = msg.content.ifBlank { msg.title }
                    )
                }
            )
        }

        return null
    }

    fun notifyDeadline(
        key: String,
        title: String,
        content: String,
        targetCard: String
    ) {
        if (eventStore.hasKey(key)) return
        eventStore.markSent(listOf(key))
        notifySingle(
            id = notifId("ddl", key),
            title = title,
            content = content,
            channel = CHANNEL_DEADLINES,
            groupKey = GROUP_DEADLINES,
            targetTab = TARGET_TAB_HUB,
            targetCard = targetCard
        )
    }

    fun notifyAuthExpired(reason: String) {
        val key = "auth_expired_${reason.hashCode()}"
        if (!canPost()) return
        ensureChannels()
        notifySingle(
            id = AUTH_EXPIRED_ID,
            title = "统一认证已失效，请重新登录",
            content = reason.ifBlank { "后台巡检已暂停，打开应用重新登录即可恢复。" },
            channel = CHANNEL_HIGH_ALERTS,
            groupKey = GROUP_AUTH,
            targetTab = TARGET_TAB_SETTINGS,
            targetCard = null
        )
        eventStore.markSent(listOf(key))
    }

    private fun publishGroup(
        channel: String,
        groupKey: String,
        summaryId: Int,
        summaryTitle: String,
        targetTab: String,
        targetCard: String?,
        openMessages: Boolean = false,
        items: List<NotifyEntry>
    ) {
        if (items.isEmpty() || !canPost()) return
        val manager = NotificationManagerCompat.from(appContext)
        val groupSummary = items.size > 1
        items.take(3).forEach { entry ->
            val builder = NotificationCompat.Builder(appContext, channel)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(entry.title)
                .setContentText(entry.text)
                .setStyle(NotificationCompat.BigTextStyle().bigText(entry.text))
                .setGroup(groupKey)
                .setPriority(if (channel == CHANNEL_MOODLE_UPDATES) NotificationCompat.PRIORITY_DEFAULT else NotificationCompat.PRIORITY_HIGH)
                .setCategory(NotificationCompat.CATEGORY_MESSAGE)
                .setContentIntent(buildPendingIntent(entry.id, targetTab, targetCard, openMessages))
                .setAutoCancel(true)
            if (groupSummary) {
                builder.setGroupAlertBehavior(NotificationCompat.GROUP_ALERT_SUMMARY)
            }
            runCatching { manager.notify(entry.id, builder.build()) }
        }
        if (groupSummary) {
            val inbox = NotificationCompat.InboxStyle().setBigContentTitle(summaryTitle)
            items.take(5).forEach { inbox.addLine(it.text) }
            if (items.size > 5) inbox.setSummaryText("另有 ${items.size - 5} 条动态")
            val summary = NotificationCompat.Builder(appContext, channel)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(summaryTitle)
                .setContentText("共 ${items.size} 条新动态")
                .setStyle(inbox)
                .setGroup(groupKey)
                .setGroupSummary(true)
                .setGroupAlertBehavior(NotificationCompat.GROUP_ALERT_SUMMARY)
                .setContentIntent(buildPendingIntent(summaryId, targetTab, targetCard, openMessages))
                .setAutoCancel(true)
                .build()
            runCatching { manager.notify(summaryId, summary) }
        }
    }

    private fun notifySingle(
        id: Int,
        title: String,
        content: String,
        channel: String,
        groupKey: String,
        targetTab: String,
        targetCard: String?,
        openMessages: Boolean = false
    ) {
        if (!canPost()) return
        ensureChannels()
        val notification = NotificationCompat.Builder(appContext, channel)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(content)
            .setStyle(NotificationCompat.BigTextStyle().bigText(content))
            .setGroup(groupKey)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(NotificationCompat.CATEGORY_REMINDER)
            .setContentIntent(buildPendingIntent(id, targetTab, targetCard, openMessages))
            .setAutoCancel(true)
            .build()
        runCatching { NotificationManagerCompat.from(appContext).notify(id, notification) }
    }

    private fun buildPendingIntent(
        requestCode: Int,
        targetTab: String,
        targetCard: String?,
        openMessages: Boolean = false
    ): PendingIntent {
        val intent = Intent(appContext, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            putExtra(EXTRA_TARGET_TAB, targetTab)
            if (targetCard != null) putExtra(EXTRA_TARGET_CARD, targetCard)
            if (openMessages) putExtra(EXTRA_OPEN_MESSAGES, true)
        }
        return PendingIntent.getActivity(
            appContext,
            requestCode,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    private fun canPost(): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(appContext, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            return false
        }
        return NotificationManagerCompat.from(appContext).areNotificationsEnabled()
    }

    private fun notifId(prefix: String, raw: String): Int = ("$prefix:$raw".hashCode() and 0x7fffffff).coerceAtLeast(100)

    private fun format(value: Double): String = String.format(Locale.CHINA, "%.2f", value)

    private fun formatMillis(epochMs: Long): String =
        DateTimeFormatter.ofPattern("MM-dd HH:mm", Locale.CHINA)
            .withZone(ZoneId.systemDefault())
            .format(Instant.ofEpochMilli(epochMs))

    private data class NotifyEntry(val id: Int, val title: String, val text: String)

    companion object {
        const val CHANNEL_HIGH_ALERTS = "scnu_high_alerts"
        const val CHANNEL_DEADLINES = "scnu_deadlines"
        const val CHANNEL_MOODLE_UPDATES = "scnu_moodle_updates"

        const val EXTRA_TARGET_TAB = "extra_target_tab"
        const val EXTRA_TARGET_WEEK = "extra_target_week"
        const val EXTRA_TARGET_CARD = "extra_target_card"
        const val EXTRA_OPEN_MESSAGES = "extra_open_messages"

        const val TARGET_TAB_TIMETABLE = "TIMETABLE"
        const val TARGET_TAB_HUB = "HUB"
        const val TARGET_TAB_SETTINGS = "SETTINGS"

        const val TARGET_CARD_GRADES = "GRADES"
        const val TARGET_CARD_EXAMS = "EXAMS"
        const val TARGET_CARD_ASSIGNMENTS = "ASSIGNMENTS"
        const val TARGET_CARD_ANNOUNCEMENTS = "ANNOUNCEMENTS"

        private const val GROUP_GRADES = "scnu_group_grades"
        private const val GROUP_EXAMS = "scnu_group_exams"
        private const val GROUP_ASSIGNMENTS = "scnu_group_assignments"
        private const val GROUP_ANNOUNCEMENTS = "scnu_group_announcements"
        private const val GROUP_MESSAGES = "scnu_group_messages"
        private const val GROUP_DEADLINES = "scnu_group_deadlines"
        private const val GROUP_AUTH = "scnu_group_auth"

        private const val SUMMARY_ID_GRADES = 9001
        private const val SUMMARY_ID_EXAMS = 9002
        private const val SUMMARY_ID_ASSIGNMENTS = 9003
        private const val SUMMARY_ID_ANNOUNCEMENTS = 9004
        private const val SUMMARY_ID_MESSAGES = 9005
        private const val AUTH_EXPIRED_ID = 9099
    }
}
