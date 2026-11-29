package com.azur.scnujw.data.notification

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import com.azur.scnujw.MainActivity
import com.azur.scnujw.R
import com.azur.scnujw.data.SettingsStore
import com.azur.scnujw.data.local.SyncDiff
import com.azur.scnujw.util.DisplayTextFormatter
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

class ScnuNotifier(private val context: Context) {

    private val timeFormat = SimpleDateFormat("MM-dd HH:mm", Locale.CHINA)

    fun publish(diff: SyncDiff, settings: SettingsStore.AppSettings) {
        if (diff.isEmpty) return
        ensureChannel()

        if (settings.notifyGrades) {
            diff.newGrades.take(3).forEach { grade ->
                val gpaText = if (grade.gpa >= 0) "（绩点 ${format(grade.gpa)}）" else ""
                notify("新成绩发布", "《${grade.name}》成绩已出：${grade.score}$gpaText", grade.id.hashCode())
            }
        }
        if (settings.notifyExams) {
            diff.newExams.take(3).forEach { exam ->
                val where = if (exam.location.isBlank()) "" else " · ${exam.location}"
                notify("新增考试安排", "《${exam.name}》${exam.timeText}$where", exam.id.hashCode())
            }
        }
        if (settings.notifyAssignments) {
            diff.newAssignments.take(3).forEach { assignment ->
                val due = if (assignment.dueDate > 0) {
                    " · 截止 ${timeFormat.format(Date(assignment.dueDate))}"
                } else ""
                val course = DisplayTextFormatter.cleanCourseName(assignment.courseName)
                val title = DisplayTextFormatter.cleanItemTitle(assignment.name, fallback = "${course}作业")
                notify("砺儒云新作业", "《$course》$title$due", assignment.id.hashCode())
            }
        }
        if (settings.notifyAnnouncements) {
            diff.newAnnouncements.take(3).forEach { announcement ->
                notify(
                    "砺儒云新公告",
                    "《${announcement.courseName}》${announcement.subject}",
                    announcement.id.hashCode()
                )
            }
        }
        if (settings.notifyMessages) {
            diff.newMessages.take(3).forEach { message ->
                notify(
                    title = message.title,
                    content = message.content.ifBlank { message.title },
                    id = message.id.hashCode(),
                    channel = MESSAGE_CHANNEL_ID
                )
            }
        }
    }

    fun notify(
        title: String,
        content: String,
        id: Int = System.currentTimeMillis().toInt(),
        channel: String = CHANNEL_ID
    ) {
        if (ContextCompat.checkSelfPermission(
                context,
                Manifest.permission.POST_NOTIFICATIONS
            ) != PackageManager.PERMISSION_GRANTED && android.os.Build.VERSION.SDK_INT >= 33
        ) return

        ensureChannel()
        val launch = PendingIntent.getActivity(
            context,
            0,
            Intent(context, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP
            },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )

        val notification = NotificationCompat.Builder(context, channel)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle(title)
            .setContentText(content)
            .setStyle(NotificationCompat.BigTextStyle().bigText(content))
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setContentIntent(launch)
            .setAutoCancel(true)
            .build()

        runCatching {
            NotificationManagerCompat.from(context).notify(id, notification)
        }
    }

    private fun ensureChannel() {
        val manager = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val channel = NotificationChannel(
            CHANNEL_ID,
            "教务与砺儒云动态",
            NotificationManager.IMPORTANCE_HIGH
        ).apply {
            description = "新成绩、考试安排、砺儒云作业与公告提醒"
            enableVibration(true)
        }
        val messages = NotificationChannel(
            MESSAGE_CHANNEL_ID,
            "调课与停课",
            NotificationManager.IMPORTANCE_HIGH
        ).apply {
            description = "教务系统待阅事宜中的调课、停课提醒"
            enableVibration(true)
        }
        manager.createNotificationChannel(channel)
        manager.createNotificationChannel(messages)
    }

    private fun format(value: Double): String = String.format(Locale.CHINA, "%.2f", value)

    companion object {
        const val CHANNEL_ID = "scnu_academic_updates"
        const val MESSAGE_CHANNEL_ID = "scnu_jwxt_messages"
    }
}
