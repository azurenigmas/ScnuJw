package com.azur.scnujw.worker

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.NetworkType
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.widget.WidgetUpdater
import java.util.concurrent.TimeUnit

/**
 * 每 30 分钟静默巡检：拉取成绩、考试、砺儒云作业与公告、教务待阅消息，与本地库比对后发通知。
 * 发现新成绩时顺带静默重拉学业情况（慢接口，失败忽略）。
 */
class AcademicSyncWorker(
    appContext: Context,
    params: WorkerParameters
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val app = applicationContext as? ScnuApplication ?: return Result.failure()
        val container = app.container

        if (!container.vault.hasCredentials()) return Result.success()

        return runCatching {
            val outcome = container.sync.syncAllLenient()
            WidgetUpdater.refreshAll(applicationContext)
            container.notifier.publish(outcome.diff, container.settings.state.value)
            if (outcome.academicStale) runCatching { container.extras.refreshAcademic() }
            Result.success()
        }.getOrElse {
            Result.retry()
        }
    }

    companion object {
        private const val WORK_NAME = "scnu_30min_academic_sync"

        fun schedule(context: Context) {
            val constraints = Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build()

            val request = PeriodicWorkRequestBuilder<AcademicSyncWorker>(30, TimeUnit.MINUTES)
                .setConstraints(constraints)
                .build()

            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                WORK_NAME,
                ExistingPeriodicWorkPolicy.KEEP,
                request
            )
        }
    }
}
