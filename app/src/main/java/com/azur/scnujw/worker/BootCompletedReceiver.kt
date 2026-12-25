package com.azur.scnujw.worker

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import com.azur.scnujw.data.notification.DeadlineReminderScheduler
import com.azur.scnujw.widget.WidgetUpdater

/**
 * 开机或应用覆盖更新后，重新挂载后台定时巡检、桌面小组件闹钟与截止提醒闹钟。
 */
class BootCompletedReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (action == Intent.ACTION_BOOT_COMPLETED || action == Intent.ACTION_MY_PACKAGE_REPLACED) {
            val appContext = context.applicationContext
            AcademicSyncWorker.schedule(appContext)
            WidgetUpdater.refreshAll(appContext)
            DeadlineReminderScheduler.reschedule(appContext)
        }
    }
}
