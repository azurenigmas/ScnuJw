package com.azur.scnujw

import android.app.Application
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build
import android.util.Log
import com.azur.scnujw.data.AcademicRepository
import com.azur.scnujw.data.CertificateRepository
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.ExtrasRepository
import com.azur.scnujw.data.MoodleRepository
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
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class ScnuApplication : Application() {

    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        DebugDump.init(this)
        container = AppContainer(this)
        if (BuildConfig.DEBUG) {
            registerCertificateProbe()
            registerTextbookProbe()
        }
    }

    /**
     * 仅 debug 包：`adb shell am broadcast -a com.azur.scnujw.DEBUG_CERT_PROBE` 在后台跑一遍电子证明只读接口
     * （列表 + 每种成绩单 / 证明的预览），结果写进 logcat（ScnuProbe）与 ScnuDump 快照，不需要手动点界面。
     */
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
                    // 每类只取第一种的预览：预览由服务端现场生成（约 1.5MB 整页图），不批量请求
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

    /**
     * 仅 debug 包：`adb shell am broadcast -a com.azur.scnujw.DEBUG_TEXTBOOK_PROBE` 在后台跑一遍教材只读查询，
     * 供实机核对正方 N253545 页面脚本与 JSON 字段（结果落到 ScnuDump 快照）。
     */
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

    private companion object {
        const val PROBE_ACTION = "com.azur.scnujw.DEBUG_CERT_PROBE"
        const val TEXTBOOK_PROBE_ACTION = "com.azur.scnujw.DEBUG_TEXTBOOK_PROBE"
        const val PROBE_TAG = "ScnuProbe"
    }
}

class AppContainer(context: Context) {
    val vault = SecureVault(context)
    val session = AuthSessionManager(vault)
    val database = AppDatabase.build(context)
    val settings = SettingsStore(context)

    val jwxtApi = JwxtApi(session)
    val jwxtExtrasApi = JwxtExtrasApi(session, jwxtApi)
    val evaluationApi = EvaluationApi(session)
    val moodleApi = MoodleApi(session)

    val academic = AcademicRepository(database, jwxtApi)
    val extras = ExtrasRepository(database, jwxtExtrasApi)
    val moodle = MoodleRepository(database.moodleDao(), moodleApi, session)
    val sync = SyncEngine(academic, moodle, extras)

    val certificateApi = CertificateApi(session)
    val certificate = CertificateRepository(context, certificateApi)

    val downloads = DownloadCenter(context)
    val notifier = ScnuNotifier(context)
    val updater = AppUpdater(context)
}
