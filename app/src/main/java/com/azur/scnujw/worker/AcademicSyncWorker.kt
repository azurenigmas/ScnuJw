package com.azur.scnujw.worker

import android.content.Context
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.OutOfQuotaPolicy
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.azur.scnujw.ScnuApplication
import com.azur.scnujw.data.SyncOutcome
import com.azur.scnujw.data.WidgetCache
import com.azur.scnujw.data.notification.DeadlineReminderScheduler
import com.azur.scnujw.widget.WidgetUpdater
import kotlinx.coroutines.CancellationException
import java.util.concurrent.TimeUnit

/**
 * 每 30 分钟后台静默巡检：
 * - 拉取当前学期课表、成绩、考试、砺儒云作业与公告、教务调停课消息；
 * - 若遇到需要用户处理的统一认证失效（密码错误/验证码等），熔断巡检并发送高优提示通知；
 * - 完成后刷新 WidgetCache、等待全部桌面小组件完成重绘、重排考前与作业截止提醒。
 */
class AcademicSyncWorker(
    appContext: Context,
    params: WorkerParameters
) : CoroutineWorker(appContext, params) {

    override suspend fun doWork(): Result {
        val app = applicationContext as? ScnuApplication ?: return Result.failure()
        val container = app.container

        if (!container.vault.hasCredentials()) return Result.success()

        return try {
            val outcome = container.sync.syncAllLenient()
            if (!outcome.authRequiresUserAction.isNullOrBlank()) {
                val reason = outcome.authRequiresUserAction
                container.settings.setAuthBroken(reason)
                container.settings.markBackgroundFailure(summary = "认证已失效，请重新登录")
                container.notifier.notifyAuthExpired(reason)
                return Result.success()
            }

            if (outcome.failures.size >= SyncOutcome.CORE_MODULES) {
                val summary = outcome.failures.keys.joinToString("、") { it.label }
                container.settings.markBackgroundFailure(summary = "全部失败：$summary")
                return Result.retry()
            }

            val failureSummary = if (outcome.failures.isEmpty()) "" else {
                "部分失败：" + outcome.failures.keys.joinToString("、") { it.label }
            }
            container.settings.markSynced(isBackground = true, failureSummary = failureSummary)
            WidgetCache.rebuildFromDatabase(
                context = applicationContext,
                database = container.database,
                settings = container.settings.state.value,
                signedIn = true
            )
            WidgetUpdater.refreshAllSuspend(applicationContext)
            DeadlineReminderScheduler.reschedule(applicationContext)
            container.notifier.publish(outcome.diff, container.settings.state.value)
            if (outcome.academicStale) runCatching { container.extras.refreshAcademic() }
            Result.success()
        } catch (ce: CancellationException) {
            throw ce
        } catch (t: Throwable) {
            container.settings.markBackgroundFailure(summary = t.message ?: "网络异常")
            Result.retry()
        } finally {
            // 防止 Worker 进程在 1s 防抖落盘前被系统回收而丢失最新会话 Cookie
            runCatching { container.session.cookieJar.flush() }
        }
    }

    companion object {
        private const val WORK_NAME = "scnu_30min_academic_sync"
        private const val IMMEDIATE_WORK_NAME = "scnu_immediate_widget_sync"

        fun schedule(context: Context) {
            val constraints = Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build()

            val request = PeriodicWorkRequestBuilder<AcademicSyncWorker>(
                repeatInterval = 30,
                repeatIntervalTimeUnit = TimeUnit.MINUTES,
                flexTimeInterval = 15,
                flexTimeIntervalUnit = TimeUnit.MINUTES
            )
                .setConstraints(constraints)
                .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, 15, TimeUnit.MINUTES)
                .build()

            WorkManager.getInstance(context).enqueueUniquePeriodicWork(
                WORK_NAME,
                ExistingPeriodicWorkPolicy.UPDATE,
                request
            )
        }

        fun enqueueImmediateRefresh(context: Context) {
            val constraints = Constraints.Builder()
                .setRequiredNetworkType(NetworkType.CONNECTED)
                .build()
            val request = OneTimeWorkRequestBuilder<AcademicSyncWorker>()
                .setConstraints(constraints)
                .setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)
                .build()
            WorkManager.getInstance(context).enqueueUniqueWork(
                IMMEDIATE_WORK_NAME,
                ExistingWorkPolicy.REPLACE,
                request
            )
        }

        fun cancelAll(context: Context) {
            val wm = WorkManager.getInstance(context)
            wm.cancelUniqueWork(WORK_NAME)
            wm.cancelUniqueWork(IMMEDIATE_WORK_NAME)
        }
    }
}
