package com.azur.scnujw

import android.app.Activity
import android.app.Application
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build
import android.os.Bundle
import android.util.Log
import com.azur.scnujw.data.AcademicRepository
import com.azur.scnujw.data.BootstrapPrefs
import com.azur.scnujw.data.CertificateRepository
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.ExtrasRepository
import com.azur.scnujw.data.MoodleRepository
import com.azur.scnujw.data.NotifiedEventStore
import com.azur.scnujw.data.SettingsStore
import com.azur.scnujw.data.SyncEngine
import com.azur.scnujw.data.local.AppDatabase
import com.azur.scnujw.data.network.AuthSessionManager
import com.azur.scnujw.data.network.CertificateApi
import com.azur.scnujw.data.network.DebugDump
import com.azur.scnujw.data.network.EvaluationApi
import com.azur.scnujw.data.network.JwxtApi
import com.azur.scnujw.data.network.JwxtExtrasApi
import com.azur.scnujw.data.network.MoodleApi
import com.azur.scnujw.data.network.SecureVault
import com.azur.scnujw.data.notification.ScnuNotifier
import com.azur.scnujw.data.update.AppUpdater
import com.azur.scnujw.worker.AcademicSyncWorker
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicInteger

class ScnuApplication : Application() {

    lateinit var container: AppContainer
        private set

    private val startedActivities = AtomicInteger(0)

    override fun onCreate() {
        super.onCreate()
        if (CrashGuard.isCrashProcess(this)) return
        CrashGuard.install(this)
        DebugDump.init(this)
        container = AppContainer(this)
        registerActivityLifecycleCallbacks(object : ActivityLifecycleCallbacks {
            override fun onActivityStarted(activity: Activity) {
                isInForeground = startedActivities.incrementAndGet() > 0
            }

            override fun onActivityStopped(activity: Activity) {
                isInForeground = startedActivities.decrementAndGet().coerceAtLeast(0) > 0
            }

            override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) = Unit
            override fun onActivityResumed(activity: Activity) = Unit
            override fun onActivityPaused(activity: Activity) = Unit
            override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) = Unit
            override fun onActivityDestroyed(activity: Activity) = Unit
        })

        // 仅做轻量幂等操作：建通知渠道 + 后台挂载定期任务，不在主线程触碰 Keystore、Room 或同步调度 WorkManager
        runCatching { container.notifier.ensureChannels() }
            .onFailure { Log.w(PROBE_TAG, "ensureChannels failed", it) }
        CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
            runCatching { AcademicSyncWorker.schedule(this@ScnuApplication) }
                .onFailure { Log.w(PROBE_TAG, "WorkManager schedule failed", it) }
        }

        if (BuildConfig.DEBUG) {
            runCatching {
                registerCertificateProbe()
                registerTextbookProbe()
            }.onFailure { Log.w(PROBE_TAG, "register debug probes failed", it) }
        }
    }

    private fun registerCertificateProbe() {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                scope.launch {
                    val repo = container.certificate
                    val error = repo.refresh(force = true)
                    val state = repo.state.value
                    Log.i(PROBE_TAG, "refresh error=$error transcripts=${state.transcripts.map { it.title }} " +
                        "proves=${state.proves.map { it.title }} types=${state.types.size} records=${state.records.size}")
                    listOfNotNull(
                        state.transcripts.firstOrNull(),
                        state.proves.firstOrNull { "在读证明" in it.title } ?: state.proves.firstOrNull()
                    ).forEach { doc ->
                        repo.loadPreview(doc.id)
                        val preview = repo.previews.value[doc.id]
                        val text = when (preview) {
                            is CertificateRepository.Preview.Ready -> "ok ${preview.bitmap.width}x${preview.bitmap.height}"
                            is CertificateRepository.Preview.Failed -> "failed ${preview.message}"
                            else -> "pending"
                        }
                        Log.i(PROBE_TAG, "preview [${doc.kind}] ${doc.title}: $text")
                    }
                    Log.i(PROBE_TAG, "done")
                }
            }
        }
        val filter = IntentFilter(PROBE_ACTION)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            registerReceiver(receiver, filter, Context.RECEIVER_EXPORTED)
        } else {
            @Suppress("UnspecifiedRegisterReceiverFlag")
            registerReceiver(receiver, filter)
        }
    }

    private fun registerTextbookProbe() {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) {
                scope.launch {
                    val term = com.azur.scnujw.data.SemesterMath.currentTerm()
                    val result = runCatching { container.extras.refreshTextbooks(term) }
                    result.fold(
                        onSuccess = { count -> Log.i(PROBE_TAG, "textbooks ${term.key}: count=$count") },
                        onFailure = { err -> Log.w(PROBE_TAG, "textbooks ${term.key} failed: ${err.message}") }
                    )
                }
            }
        }
        val filter = IntentFilter(TEXTBOOK_PROBE_ACTION)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            registerReceiver(receiver, filter, Context.RECEIVER_EXPORTED)
        } else {
            @Suppress("UnspecifiedRegisterReceiverFlag")
            registerReceiver(receiver, filter)
        }
    }

    companion object {
        @Volatile var isInForeground: Boolean = false
            private set

        private const val PROBE_ACTION = "com.azur.scnujw.DEBUG_CERT_PROBE"
        private const val TEXTBOOK_PROBE_ACTION = "com.azur.scnujw.DEBUG_TEXTBOOK_PROBE"
        private const val PROBE_TAG = "ScnuProbe"
    }
}

class AppContainer(context: Context) {
    private val appContext = context.applicationContext

    val bootstrap: BootstrapPrefs by lazy { BootstrapPrefs(appContext) }
    val settings: SettingsStore by lazy { SettingsStore(appContext, bootstrap) }
    val notifiedEvents: NotifiedEventStore by lazy { NotifiedEventStore(appContext) }
    val notifier: ScnuNotifier by lazy { ScnuNotifier(appContext, notifiedEvents) }

    // 全部重型依赖（Keystore、OkHttp、Room）均延迟初始化，避免拖慢冷启动首帧
    val vault: SecureVault by lazy { SecureVault(appContext, bootstrap) }
    val session: AuthSessionManager by lazy { AuthSessionManager(vault) }
    val database: AppDatabase by lazy { AppDatabase.build(appContext) }

    val jwxtApi: JwxtApi by lazy { JwxtApi(session) }
    val jwxtExtrasApi: JwxtExtrasApi by lazy { JwxtExtrasApi(session, jwxtApi) }
    val evaluationApi: EvaluationApi by lazy { EvaluationApi(session) }
    val moodleApi: MoodleApi by lazy { MoodleApi(session) }

    val academic: AcademicRepository by lazy { AcademicRepository(database, jwxtApi) }
    val extras: ExtrasRepository by lazy { ExtrasRepository(database, jwxtExtrasApi) }
    val moodle: MoodleRepository by lazy { MoodleRepository(database.moodleDao(), moodleApi, session) }
    val sync: SyncEngine by lazy { SyncEngine(academic, moodle, extras, session) }

    val certificateApi: CertificateApi by lazy { CertificateApi(session) }
    val certificate: CertificateRepository by lazy { CertificateRepository(appContext, certificateApi) }

    val downloads: DownloadCenter by lazy { DownloadCenter(appContext) }
    val updater: AppUpdater by lazy { AppUpdater(appContext) }
}
