package com.azur.scnujw.data.network

import android.content.Context
import android.util.Log
import com.azur.scnujw.BuildConfig
import java.io.File
import java.util.concurrent.ConcurrentHashMap

/**
 * 首跑实机字段核对：只在 debug 包生效。
 *
 * 学业情况、培养方案树、教务消息、第二类课、校务行电子证明的键名未经抓包确认，
 * 每个 tag 每进程只记录一次脱敏后的响应体前 6KB：
 * - Logcat：`adb logcat -s ScnuDump`
 * - 文件：cacheDir/debug_dumps/<tag>.txt
 * certificate.scnu.edu.cn 的 URL 一律不记录（带明文令牌）；校务行接口只经 [onceJson] 记录抹掉令牌字段的响应体。
 */
object DebugDump {

    private const val TAG = "ScnuDump"
    private const val LIMIT = 6 * 1024
    private const val FILE_LIMIT = 2 * 1024 * 1024
    private const val CHUNK = 3000
    private const val MASK = "***"

    /** JSON 里的令牌字段值：token / Authorization / X-Authorization。 */
    private val TOKEN_FIELD = Regex(""""((?:x-)?(?:token|authorization))"\s*:\s*"[^"]*"""", RegexOption.IGNORE_CASE)

    private val done = ConcurrentHashMap.newKeySet<String>()
    @Volatile private var dir: File? = null

    fun init(context: Context) {
        if (!BuildConfig.DEBUG) return
        dir = File(context.cacheDir, "debug_dumps").apply { mkdirs() }
    }

    fun once(tag: String, url: String, body: String, secrets: Collection<String>) {
        if (!BuildConfig.DEBUG) return
        if (LogRedactor.isBlocked(url)) return
        if (!done.add(tag)) return
        write(tag, "URL: $url", body, secrets)
    }

    /** 不带 URL 的 JSON 响应：先抹掉令牌字段，再走通用脱敏。 */
    fun onceJson(tag: String, body: String, secrets: Collection<String>) {
        if (!BuildConfig.DEBUG) return
        if (!done.add(tag)) return
        val stripped = TOKEN_FIELD.replace(body) { "\"${it.groupValues[1]}\":\"$MASK\"" }
        write(tag, "URL: (不记录)", stripped, secrets)
    }

    private fun write(tag: String, source: String, body: String, secrets: Collection<String>) {
        runCatching {
            val head = "$source\nLENGTH: ${body.length}\n\n"
            val text = LogRedactor.redact(head + body.take(LIMIT), secrets)
            text.chunked(CHUNK).forEachIndexed { i, part -> Log.d(TAG, "[$tag #$i] $part") }
            // 文件存完整响应体（上限 2MB，同样脱敏）：学业情况首页约 1MB，结构只能从全文核对
            dir?.let { File(it, "$tag.txt").writeText(LogRedactor.redact(head + body.take(FILE_LIMIT), secrets)) }
        }
    }
}
