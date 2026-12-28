package com.azur.scnujw

import android.app.Activity
import android.app.ActivityManager
import android.app.Application
import android.app.ApplicationExitInfo
import android.content.Context
import android.content.Intent
import android.graphics.RuntimeShader
import android.os.Build
import android.os.Process
import android.util.Log
import java.io.File
import java.io.PrintWriter
import java.io.StringWriter
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.system.exitProcess

/**
 * 冷启动崩溃自诊与液态玻璃自动熔断：
 * 1. Java 未捕获异常：同步落盘并立即拉起独立进程 [:crash] 的原生诊断页，同学可一键复制堆栈。
 * 2. Native 崩溃（如 MagicOS 8 / Android 14 下 RenderThread SIGSEGV）：
 *    通过首帧熔断标记 + Android 11+ ApplicationExitInfo 在下次打开时自动识别、读取崩溃摘要、
 *    自动开启安全渲染模式（跳过 backdrop / RuntimeShader / RenderEffect），并弹出诊断页。
 *
 * 全部状态采用 filesDir 标记文件，保证主进程与 :crash 进程跨进程同步可见且无 SharedPreferences 脏缓存。
 */
object CrashGuard {

    private const val TAG = "ScnuCrashGuard"
    private const val DIR_NAME = "crash_guard"
    private const val FILE_SAFE_RENDER = "safe_render.flag"
    private const val FILE_BOOT_PENDING = "boot_pending.flag"
    private const val FILE_LAST_CRASH = "last_crash.txt"
    private const val FILE_LAST_EXIT_TS = "last_exit_ts.txt"
    private const val FILE_SHADER_PROBE_ERR = "shader_probe.txt"
    private const val FILE_EPOCH = "guard_epoch.txt"
    private const val SAFE_MODE_EPOCH = "2"

    const val EXTRA_REPORT = "extra_crash_report"
    const val EXTRA_REASON_SUMMARY = "extra_reason_summary"
    const val EXTRA_AUTO_SAFE_MODE = "extra_auto_safe_mode"

    @Volatile
    private var safeRenderCached: Boolean = false

    @Volatile
    private var installed: Boolean = false

    private fun dir(context: Context): File =
        File(context.applicationContext.filesDir, DIR_NAME).apply { mkdirs() }

    private fun safeRenderFile(context: Context): File = File(dir(context), FILE_SAFE_RENDER)
    private fun bootPendingFile(context: Context): File = File(dir(context), FILE_BOOT_PENDING)
    private fun lastCrashFile(context: Context): File = File(dir(context), FILE_LAST_CRASH)
    private fun lastExitTsFile(context: Context): File = File(dir(context), FILE_LAST_EXIT_TS)
    private fun shaderProbeErrFile(context: Context): File = File(dir(context), FILE_SHADER_PROBE_ERR)
    private fun epochFile(context: Context): File = File(dir(context), FILE_EPOCH)

    /** 升级到修复版时一次性清理旧版遗留的崩溃/熔断标记，避免覆盖安装后误弹旧报告。 */
    private fun migrateGuardEpochIfNeeded(context: Context) {
        runCatching {
            val ef = epochFile(context)
            if (ef.exists() && ef.readText().trim() == SAFE_MODE_EPOCH) return
            safeRenderFile(context).delete()
            bootPendingFile(context).delete()
            lastCrashFile(context).delete()
            lastExitTsFile(context).writeText(System.currentTimeMillis().toString())
            ef.writeText(SAFE_MODE_EPOCH)
        }
    }

    fun isCrashProcess(context: Context): Boolean {
        val processName = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            Application.getProcessName()
        } else {
            ""
        }
        return processName.endsWith(":crash")
    }

    fun isSafeRenderMode(): Boolean = safeRenderCached

    fun refreshSafeRenderMode(context: Context): Boolean {
        val flag = runCatching {
            val f = safeRenderFile(context)
            if (!f.exists()) false
            else if (f.readText().trim() == SAFE_MODE_EPOCH) true
            else {
                // 清理旧版因 MotionDurationScale 崩溃误置的安全模式标记
                f.delete()
                false
            }
        }.getOrDefault(false)
        safeRenderCached = flag
        return flag
    }

    fun setSafeRenderMode(context: Context, enabled: Boolean) {
        safeRenderCached = enabled
        runCatching {
            val f = safeRenderFile(context)
            if (enabled) f.writeText(SAFE_MODE_EPOCH) else f.delete()
        }
    }

    fun clearPendingAndUnread(context: Context) {
        runCatching { bootPendingFile(context).delete() }
        runCatching { lastCrashFile(context).delete() }
    }

    fun install(application: Application) {
        if (installed) return
        installed = true
        val appContext = application.applicationContext
        migrateGuardEpochIfNeeded(appContext)
        refreshSafeRenderMode(appContext)
        probeRuntimeShaderIfNeeded(appContext)

        val previous = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, throwable ->
            handleUncaughtException(appContext, thread, throwable, previous)
        }
    }

    /**
     * 预检 RuntimeShader 编译能力：若系统图形栈直接拒绝 AGSL，首次启动即自动降级避免闪退。
     */
    private fun probeRuntimeShaderIfNeeded(context: Context) {
        if (safeRenderCached || Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
        val probeShader = """
            uniform float2 size;
            layout(color) uniform half4 color;
            half4 main(float2 coord) {
                return color * step(0.0, size.x);
            }
        """.trimIndent()
        runCatching {
            RuntimeShader(probeShader)
        }.onFailure { err ->
            Log.e(TAG, "RuntimeShader probe failed, enabling safe render mode", err)
            setSafeRenderMode(context, true)
            runCatching {
                shaderProbeErrFile(context).writeText(stackTraceToString(err))
            }
        }
    }

    /**
     * 在 MainActivity.onCreate 最早阶段调用：
     * - 检查是否有上次未展示的 Java 崩溃或系统记录的 Native 闪退；
     * - 若上次在首帧阶段崩掉，自动开启安全渲染模式并跳转到原生诊断页（返回 true，调用方应 finish）；
     * - 否则点燃本次首帧熔断器（返回 false）。
     */
    fun checkPreviousCrashAndArmBootFuse(activity: Activity): Boolean {
        val context = activity.applicationContext
        refreshSafeRenderMode(context)

        val unreadJavaCrash = runCatching {
            val f = lastCrashFile(context)
            if (f.exists()) f.readText().takeIf { it.isNotBlank() } else null
        }.getOrNull()

        val hadPendingBoot = runCatching { bootPendingFile(context).exists() }.getOrDefault(false)
        val systemExit = readLatestAbnormalExit(context)

        val triggeredByCrash = unreadJavaCrash != null || systemExit != null ||
            (hadPendingBoot && Build.VERSION.SDK_INT < Build.VERSION_CODES.R)

        if (triggeredByCrash) {
            // 若上次在首帧崩溃或出现 Native/渲染层崩溃，自动启用安全渲染模式
            val shouldAutoSafe = hadPendingBoot ||
                systemExit?.isNativeOrSignal == true ||
                looksLikeRenderCrash(unreadJavaCrash) ||
                looksLikeRenderCrash(systemExit?.detail)
            if (shouldAutoSafe && !safeRenderCached) {
                setSafeRenderMode(context, true)
            }

            runCatching { bootPendingFile(context).delete() }
            runCatching { lastCrashFile(context).delete() }
            systemExit?.let { markExitReported(context, it.timestamp) }

            val summary = when {
                systemExit != null -> "系统记录上次异常退出：${systemExit.reasonLabel}"
                unreadJavaCrash != null -> "上次运行发生未捕获异常"
                else -> "上次启动未完成首帧渲染即异常退出"
            }

            val report = buildString {
                appendLine("=== ScnuJw 启动诊断报告 ===")
                appendDeviceHeader(context)
                appendLine("触发来源: $summary")
                appendLine("上次首帧未完成: $hadPendingBoot")
                appendLine("已自动开启安全渲染模式: $safeRenderCached")
                val probeErr = runCatching { shaderProbeErrFile(context).takeIf { it.exists() }?.readText() }.getOrNull()
                if (!probeErr.isNullOrBlank()) {
                    appendLine()
                    appendLine("--- RuntimeShader 预检失败 ---")
                    appendLine(probeErr.take(1500))
                }
                if (systemExit != null) {
                    appendLine()
                    appendLine("--- 系统退出记录 (ApplicationExitInfo) ---")
                    appendLine("Reason: ${systemExit.reasonLabel} (${systemExit.reasonCode})")
                    appendLine("Status: ${systemExit.status}  Importance: ${systemExit.importance}")
                    appendLine("Time: ${formatTime(systemExit.timestamp)}")
                    if (systemExit.description.isNotBlank()) {
                        appendLine("Description: ${systemExit.description}")
                    }
                    if (systemExit.detail.isNotBlank()) {
                        appendLine()
                        appendLine("--- 系统 Trace / Tombstone 摘要 ---")
                        appendLine(systemExit.detail)
                    }
                }
                if (!unreadJavaCrash.isNullOrBlank()) {
                    appendLine()
                    appendLine("--- Java 异常记录 ---")
                    appendLine(unreadJavaCrash)
                }
            }

            launchCrashReportActivity(context, report, summary, autoSafeMode = safeRenderCached)
            return true
        }

        // 上次若只是用户秒退（REASON_USER_REQUESTED 等），清除残留标记后重新武装首帧熔断器
        if (hadPendingBoot) {
            runCatching { bootPendingFile(context).delete() }
        }
        armBootFuse(context)
        return false
    }

    private fun armBootFuse(context: Context) {
        if (safeRenderCached) return
        runCatching {
            bootPendingFile(context).writeText(System.currentTimeMillis().toString())
        }
    }

    /** 首帧稳定展示一段时间后解除熔断器。 */
    fun markBootHealthy(context: Context) {
        runCatching { bootPendingFile(context).delete() }
    }

    private fun handleUncaughtException(
        context: Context,
        thread: Thread,
        throwable: Throwable,
        previous: Thread.UncaughtExceptionHandler?
    ) {
        val report = runCatching {
            val stack = stackTraceToString(throwable)
            val duringBoot = runCatching { bootPendingFile(context).exists() }.getOrDefault(false)
            val autoSafe = duringBoot || looksLikeRenderCrash(stack)
            if (autoSafe) {
                setSafeRenderMode(context, true)
            }
            val text = buildString {
                appendLine("=== ScnuJw 崩溃报告 ===")
                appendDeviceHeader(context)
                @Suppress("DEPRECATION")
                appendLine("崩溃线程: ${thread.name} (id=${thread.id})")
                appendLine("发生于首帧阶段: $duringBoot")
                appendLine("已自动开启安全渲染模式: $safeRenderCached")
                appendLine()
                appendLine("--- 异常堆栈 ---")
                appendLine(stack)
            }
            lastCrashFile(context).writeText(text)
            text to autoSafe
        }.getOrNull()

        if (report != null) {
            val (text, autoSafe) = report
            val summary = "${throwable.javaClass.simpleName}: ${throwable.message.orEmpty().take(120)}"
            val launched = runCatching {
                launchCrashReportActivity(context, text, summary, autoSafeMode = autoSafe)
                true
            }.getOrDefault(false)
            if (launched) {
                runCatching { Thread.sleep(250L) }
                Process.killProcess(Process.myPid())
                exitProcess(10)
            }
        }
        previous?.uncaughtException(thread, throwable)
    }

    private fun launchCrashReportActivity(
        context: Context,
        report: String,
        summary: String,
        autoSafeMode: Boolean
    ) {
        val intent = Intent(context, CrashReportActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
            putExtra(EXTRA_REPORT, report.take(24_000))
            putExtra(EXTRA_REASON_SUMMARY, summary)
            putExtra(EXTRA_AUTO_SAFE_MODE, autoSafeMode)
        }
        context.startActivity(intent)
    }

    private data class ExitRecord(
        val timestamp: Long,
        val reasonCode: Int,
        val reasonLabel: String,
        val status: Int,
        val importance: Int,
        val description: String,
        val detail: String,
        val isNativeOrSignal: Boolean
    )

    private fun readLatestAbnormalExit(context: Context): ExitRecord? {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return null
        return runCatching {
            val am = context.getSystemService(Context.ACTIVITY_SERVICE) as? ActivityManager ?: return null
            val lastReportedTs = lastExitTsFile(context).takeIf { it.exists() }?.readText()?.trim()?.toLongOrNull() ?: 0L
            val reasons = am.getHistoricalProcessExitReasons(context.packageName, 0, 8)
            val mainProcess = context.packageName
            val match = reasons.firstOrNull { info ->
                info.processName == mainProcess &&
                    info.timestamp > lastReportedTs &&
                    isAbnormalExitReason(info.reason)
            } ?: return null

            val detail = readExitTraceExcerpt(match)
            ExitRecord(
                timestamp = match.timestamp,
                reasonCode = match.reason,
                reasonLabel = exitReasonName(match.reason),
                status = match.status,
                importance = match.importance,
                description = match.description.orEmpty(),
                detail = detail,
                isNativeOrSignal = match.reason == ApplicationExitInfo.REASON_CRASH_NATIVE ||
                    match.reason == ApplicationExitInfo.REASON_SIGNALED
            )
        }.getOrNull()
    }

    private fun isAbnormalExitReason(reason: Int): Boolean = when (reason) {
        ApplicationExitInfo.REASON_CRASH,
        ApplicationExitInfo.REASON_CRASH_NATIVE,
        ApplicationExitInfo.REASON_ANR,
        ApplicationExitInfo.REASON_INITIALIZATION_FAILURE,
        ApplicationExitInfo.REASON_SIGNALED -> true
        else -> false
    }

    private fun exitReasonName(reason: Int): String = when (reason) {
        ApplicationExitInfo.REASON_CRASH -> "REASON_CRASH (Java 异常)"
        ApplicationExitInfo.REASON_CRASH_NATIVE -> "REASON_CRASH_NATIVE (底层 Native 闪退)"
        ApplicationExitInfo.REASON_ANR -> "REASON_ANR (主线程无响应)"
        ApplicationExitInfo.REASON_INITIALIZATION_FAILURE -> "REASON_INITIALIZATION_FAILURE (启动初始化失败)"
        ApplicationExitInfo.REASON_SIGNALED -> "REASON_SIGNALED (系统信号终止)"
        else -> "REASON_$reason"
    }

    private fun readExitTraceExcerpt(info: ApplicationExitInfo): String {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return ""
        return runCatching {
            info.traceInputStream?.use { stream ->
                val raw = stream.readBytes()
                if (raw.isEmpty()) return ""
                // Native tombstone 可能是 protobuf 二进制或文本；过滤出可读行便于发给开发者分析
                val text = String(raw, Charsets.UTF_8)
                val printable = text.count { it == '\n' || it == '\r' || it == '\t' || it.code in 32..126 }
                if (printable.toFloat() / text.length.coerceAtLeast(1) > 0.7f) {
                    text.take(6000)
                } else {
                    extractPrintableStrings(raw, maxChars = 4000)
                }
            }.orEmpty()
        }.getOrDefault("")
    }

    private fun extractPrintableStrings(bytes: ByteArray, maxChars: Int): String {
        val out = StringBuilder()
        val run = StringBuilder()
        for (b in bytes) {
            val c = b.toInt() and 0xFF
            if (c in 32..126) {
                run.append(c.toChar())
            } else {
                if (run.length >= 6) {
                    out.append(run).append('\n')
                    if (out.length >= maxChars) break
                }
                run.setLength(0)
            }
        }
        if (run.length >= 6 && out.length < maxChars) {
            out.append(run)
        }
        return out.toString().take(maxChars)
    }

    private fun markExitReported(context: Context, timestamp: Long) {
        runCatching { lastExitTsFile(context).writeText(timestamp.toString()) }
    }

    private fun looksLikeRenderCrash(text: String?): Boolean {
        if (text.isNullOrBlank()) return false
        val lower = text.lowercase(Locale.ROOT)
        return listOf(
            "backdrop", "runtimeshader", "rendereffect", "renderthread",
            "rendernode", "graphicslayer", "libhwui", "libskia", "agsl", "vulkan", "adreno", "sigsegv"
        ).any { it in lower }
    }

    private fun StringBuilder.appendDeviceHeader(context: Context) {
        appendLine("时间: ${formatTime(System.currentTimeMillis())}")
        appendLine("应用: ${context.packageName} v${BuildConfig.VERSION_NAME} (${BuildConfig.VERSION_CODE}, ${BuildConfig.BUILD_TYPE})")
        appendLine("设备: ${Build.MANUFACTURER} ${Build.BRAND} ${Build.MODEL} (${Build.DEVICE})")
        appendLine("系统: Android ${Build.VERSION.RELEASE} (API ${Build.VERSION.SDK_INT})")
        appendLine("ROM: ${Build.DISPLAY}")
        appendLine("指纹: ${Build.FINGERPRINT}")
        appendLine("ABI: ${Build.SUPPORTED_ABIS.joinToString(",")}")
    }

    private fun stackTraceToString(t: Throwable): String {
        val sw = StringWriter()
        t.printStackTrace(PrintWriter(sw))
        return sw.toString()
    }

    private fun formatTime(ms: Long): String =
        SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.CHINA).format(Date(ms))
}
