package com.azur.scnujw.data.update

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import com.azur.scnujw.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.security.MessageDigest
import java.util.Locale
import java.util.concurrent.TimeUnit

/**
 * 应用内更新：查询 GitHub Releases 的最新版本，下载 APK 到 cacheDir/update/，再拉起系统安装界面。
 *
 * - 直连 GitHub 失败（超时 / 非 2xx）时自动改用 ghproxy.net 前缀重试一次。
 * - 安装一律走系统确认，不做静默安装。
 */
class AppUpdater(private val context: Context) {

    data class Release(
        val versionName: String,
        val tag: String,
        val notes: String,
        val apkUrl: String,
        val sizeBytes: Long,
        /** GitHub 新版 API 附带的摘要，形如 `sha256:...`，没有时为 null。 */
        val digest: String?
    )

    sealed interface Check {
        data class Newer(val release: Release) : Check
        data object Latest : Check
        data class Failed(val reason: String) : Check
    }

    private val checkClient = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(20, TimeUnit.SECONDS)
        .callTimeout(30, TimeUnit.SECONDS)
        .build()

    private val downloadClient = checkClient.newBuilder()
        .readTimeout(60, TimeUnit.SECONDS)
        .callTimeout(15, TimeUnit.MINUTES)
        .build()

    fun currentVersionName(): String = BuildConfig.VERSION_NAME

    suspend fun check(): Check = withContext(Dispatchers.IO) {
        if (BuildConfig.DEBUG) return@withContext Check.Failed("应用内更新仅支持正式版")

        runCatching {
            val request = Request.Builder()
                .url("$API_BASE/releases/latest")
                .header("Accept", "application/vnd.github+json")
                .header("User-Agent", USER_AGENT)
                .build()
            checkClient.newCall(request).execute().use { response ->
                if (!response.isSuccessful) {
                    // 仓库不存在、或存在但还没有任何 Release，GitHub 都返回 404
                    return@use Check.Failed(
                        if (response.code == 404) "仓库或 Release 还不存在" else "HTTP ${response.code}"
                    )
                }
                val body = response.body?.string().orEmpty()
                if (body.isBlank()) return@use Check.Failed("响应为空")
                val root = Json.parseToJsonElement(body).jsonObject
                val tag = root.string("tag_name") ?: return@use Check.Failed("响应缺少版本号")
                val asset = root["assets"]?.jsonArray
                    ?.map { it.jsonObject }
                    ?.firstOrNull { it.string("name") == RELEASE_APK_NAME }
                    ?: return@use Check.Failed("该版本未附带正式版 APK")
                val url = asset.string("browser_download_url") ?: return@use Check.Failed("附件缺少下载地址")
                val version = tag.removePrefix("v").removePrefix("V")
                if (!isNewer(version, currentVersionName())) {
                    Check.Latest
                } else {
                    Check.Newer(
                        Release(
                            versionName = version,
                            tag = tag,
                            notes = root.string("body").orEmpty(),
                            apkUrl = url,
                            sizeBytes = asset["size"]?.jsonPrimitive?.longOrNull ?: 0L,
                            digest = asset.string("digest")
                        )
                    )
                }
            }
        }.getOrElse { Check.Failed(it.message ?: "网络异常") }
    }

    /** 下载到 cacheDir/update/；[onProgress] 在 IO 线程回调，0..1。 */
    suspend fun download(release: Release, onProgress: (Float) -> Unit = {}): Result<File> =
        withContext(Dispatchers.IO) {
            val dir = File(context.cacheDir, UPDATE_DIR).apply { mkdirs() }
            dir.listFiles()?.forEach { it.delete() }
            val target = File(dir, "app-${release.versionName}.apk")
            val urls = listOf(release.apkUrl, MIRROR_PREFIX + release.apkUrl)
            var lastError = "下载失败"
            for (url in urls) {
                onProgress(0f)
                val fetched = runCatching { fetch(url, target, release.sizeBytes, onProgress) }
                if (fetched.isFailure) {
                    lastError = fetched.exceptionOrNull()?.message ?: "下载失败"
                    target.delete()
                    continue
                }
                val sizeOk = release.sizeBytes <= 0L || target.length() == release.sizeBytes
                if (!sizeOk) {
                    lastError = "安装包大小不符"
                    target.delete()
                    continue
                }
                val digestOk = release.digest?.let { expected ->
                    verifyDigest(target, expected)
                } ?: true
                if (!digestOk) {
                    lastError = "安装包校验失败"
                    target.delete()
                    continue
                }
                return@withContext Result.success(target)
            }
            Result.failure(IllegalStateException(lastError))
        }

    fun unknownSourcesAllowed(): Boolean =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.O || context.packageManager.canRequestPackageInstalls()

    fun openUnknownSourcesSettings() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
        val intent = Intent(
            Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
            Uri.parse("package:${context.packageName}")
        ).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        runCatching { context.startActivity(intent) }
    }

    /** 确认 APK 属于当前应用后拉起系统安装界面。签名与覆盖安装由系统校验。 */
    fun install(apk: File): Result<Unit> = runCatching {
        check(apk.exists()) { "安装包不存在" }
        val archive = context.packageManager.getPackageArchiveInfo(apk.absolutePath, 0)
            ?: error("无法读取安装包")
        check(archive.packageName == context.packageName) { "安装包与当前应用的包名不一致" }
        if (!unknownSourcesAllowed()) {
            openUnknownSourcesSettings()
            error("请先允许安装未知应用")
        }
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", apk)
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        context.startActivity(intent)
    }

    private fun fetch(url: String, target: File, expectedSize: Long, onProgress: (Float) -> Unit) {
        val request = Request.Builder()
            .url(url)
            .header("User-Agent", USER_AGENT)
            .build()
        downloadClient.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("HTTP ${response.code}")
            val body = response.body ?: error("响应为空")
            // 镜像可能给出 chunked 传输，拿不到长度时退回 Release 里记录的附件大小
            val total = body.contentLength().takeIf { it > 0 } ?: expectedSize
            body.byteStream().use { input ->
                target.outputStream().use { output ->
                    val buffer = ByteArray(64 * 1024)
                    var written = 0L
                    while (true) {
                        val read = input.read(buffer)
                        if (read < 0) break
                        output.write(buffer, 0, read)
                        written += read
                        if (total > 0) onProgress((written.toFloat() / total).coerceIn(0f, 1f))
                    }
                }
            }
        }
    }

    private fun verifyDigest(file: File, expected: String): Boolean {
        val algorithm = expected.substringBefore(':').uppercase(Locale.ROOT)
        val value = expected.substringAfter(':', missingDelimiterValue = "").lowercase(Locale.ROOT)
        if (value.isBlank()) return true
        val actual = runCatching {
            val digest = MessageDigest.getInstance(algorithm)
            file.inputStream().use { input ->
                val buffer = ByteArray(64 * 1024)
                while (true) {
                    val read = input.read(buffer)
                    if (read < 0) break
                    digest.update(buffer, 0, read)
                }
            }
            digest.digest().joinToString("") { "%02x".format(it) }
        }.getOrNull() ?: return false
        return actual == value
    }

    private fun JsonObject.string(key: String): String? = this[key]?.jsonPrimitive?.contentOrNull

    companion object {
        const val REPO = "azurenigmas/ScnuJw"
        private const val API_BASE = "https://api.github.com/repos/$REPO"
        private const val MIRROR_PREFIX = "https://ghproxy.net/"
        private const val USER_AGENT = "ScnuJw-Android"
        private const val RELEASE_APK_NAME = "app-release.apk"
        private const val UPDATE_DIR = "update"

        /** 三段数字比较；远端不大于当前即视为没有更新。 */
        fun isNewer(remote: String, current: String): Boolean {
            val r = parseVersion(remote) ?: return false
            val c = parseVersion(current) ?: return false
            for (i in 0 until maxOf(r.size, c.size)) {
                val a = r.getOrElse(i) { 0 }
                val b = c.getOrElse(i) { 0 }
                if (a != b) return a > b
            }
            return false
        }

        private fun parseVersion(raw: String): List<Int>? = raw.trim()
            .removePrefix("v")
            .removePrefix("V")
            .substringBefore('-')
            .split('.')
            .mapNotNull { it.toIntOrNull() }
            .takeIf { it.isNotEmpty() }
    }
}
