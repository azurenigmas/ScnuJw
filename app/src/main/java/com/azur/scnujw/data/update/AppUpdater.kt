package com.azur.scnujw.data.update

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import com.azur.scnujw.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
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
 * 应用内更新：并发竞速检查与测速择优下载，兼顾国内直连与代理网络速度。
 *
 * - 检查更新：并发请求 GitHub Releases API 与国内可达 CDN 静态 `latest.json`（jsDelivr / GitHub Pages），
 *   取有效响应中的最新版本，避免单个源被阻断导致长时间卡死。
 * - 下载安装包：先对所有候选源（`latest.json` 指定的自定义国内 CDN、GitHub 直连、`gh-proxy.com`、
 *   `hk.gh-proxy.com`）做短超时并发 HEAD 测速，按响应延迟从快到慢依次下载，
 *   并在安装前强制校验文件大小与 SHA-256 摘要。
 */
class AppUpdater(private val context: Context) {

    data class Release(
        val versionName: String,
        val tag: String,
        val notes: String,
        val apkUrl: String,
        val sizeBytes: Long,
        /** 文件摘要，形如 `sha256:...`，没有时为 null。 */
        val digest: String?,
        /** 可选的国内直连 CDN 下载地址（来自 `latest.json` 的 `cdnApkUrl`）。 */
        val cdnApkUrl: String? = null
    )

    sealed interface Check {
        data class Newer(val release: Release) : Check
        data object Latest : Check
        data class Failed(val reason: String) : Check
    }

    private val fastCheckClient = OkHttpClient.Builder()
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(8, TimeUnit.SECONDS)
        .callTimeout(10, TimeUnit.SECONDS)
        .build()

    private val probeClient = OkHttpClient.Builder()
        .connectTimeout(4, TimeUnit.SECONDS)
        .readTimeout(4, TimeUnit.SECONDS)
        .callTimeout(5, TimeUnit.SECONDS)
        .build()

    private val downloadClient = OkHttpClient.Builder()
        .connectTimeout(8, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .callTimeout(10, TimeUnit.MINUTES)
        .build()

    fun currentVersionName(): String = BuildConfig.VERSION_NAME

    suspend fun check(): Check = withContext(Dispatchers.IO) {
        if (BuildConfig.DEBUG) return@withContext Check.Failed("应用内更新仅支持正式版")

        val results = coroutineScope {
            val apiJob = async { fetchFromGitHubApi() }
            val manifestJobs = MANIFEST_ENDPOINTS.map { url -> async { fetchFromManifest(url) } }
            (listOf(apiJob) + manifestJobs).awaitAll()
        }

        val successes = results.mapNotNull { it.getOrNull() }
        if (successes.isEmpty()) {
            val reason = results.firstNotNullOfOrNull { it.exceptionOrNull()?.message } ?: "网络异常"
            return@withContext Check.Failed(reason)
        }

        // 若多个源均返回，选取版本号最高且优先合并 cdnApkUrl / digest 信息
        val best = successes.reduce { acc, item ->
            when {
                isNewer(item.versionName, acc.versionName) -> item.copy(
                    cdnApkUrl = item.cdnApkUrl ?: acc.cdnApkUrl,
                    digest = item.digest ?: acc.digest
                )
                isNewer(acc.versionName, item.versionName) -> acc.copy(
                    cdnApkUrl = acc.cdnApkUrl ?: item.cdnApkUrl,
                    digest = acc.digest ?: item.digest
                )
                else -> acc.copy(
                    cdnApkUrl = acc.cdnApkUrl ?: item.cdnApkUrl,
                    digest = acc.digest ?: item.digest,
                    sizeBytes = if (acc.sizeBytes > 0L) acc.sizeBytes else item.sizeBytes,
                    notes = acc.notes.ifBlank { item.notes }
                )
            }
        }
        if (!isNewer(best.versionName, currentVersionName())) Check.Latest else Check.Newer(best)
    }

    private fun fetchFromGitHubApi(): Result<Release> = runCatching {
        val request = Request.Builder()
            .url("$API_BASE/releases/latest")
            .header("Accept", "application/vnd.github+json")
            .header("User-Agent", USER_AGENT)
            .build()
        fastCheckClient.newCall(request).execute().use { response ->
            if (!response.isSuccessful) {
                error(if (response.code == 404) "仓库或 Release 还不存在" else "HTTP ${response.code}")
            }
            val body = response.body?.string().orEmpty()
            if (body.isBlank()) error("响应为空")
            val root = Json.parseToJsonElement(body).jsonObject
            val tag = root.string("tag_name") ?: error("响应缺少版本号")
            val asset = root["assets"]?.jsonArray
                ?.map { it.jsonObject }
                ?.firstOrNull { it.string("name") == RELEASE_APK_NAME }
                ?: error("该版本未附带正式版 APK")
            val url = asset.string("browser_download_url") ?: error("附件缺少下载地址")
            val version = tag.removePrefix("v").removePrefix("V")
            Release(
                versionName = version,
                tag = tag,
                notes = root.string("body").orEmpty(),
                apkUrl = url,
                sizeBytes = asset["size"]?.jsonPrimitive?.longOrNull ?: 0L,
                digest = asset.string("digest")
            )
        }
    }

    private fun fetchFromManifest(url: String): Result<Release> = runCatching {
        val request = Request.Builder()
            .url(url)
            .header("Accept", "application/json")
            .header("Cache-Control", "no-cache")
            .header("User-Agent", USER_AGENT)
            .build()
        fastCheckClient.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("HTTP ${response.code}")
            val body = response.body?.string().orEmpty()
            if (body.isBlank()) error("响应为空")
            val root = Json.parseToJsonElement(body).jsonObject
            val tag = root.string("tag") ?: error("清单缺少 tag")
            val version = (root.string("version") ?: tag).removePrefix("v").removePrefix("V")
            val apkUrl = root.string("apkUrl")
                ?: "https://github.com/$REPO/releases/download/$tag/$RELEASE_APK_NAME"
            val sha256 = root.string("sha256")?.takeIf { it.isNotBlank() }?.let {
                if (it.contains(':')) it else "sha256:$it"
            }
            Release(
                versionName = version,
                tag = tag,
                notes = root.string("notes").orEmpty(),
                apkUrl = apkUrl,
                sizeBytes = root["sizeBytes"]?.jsonPrimitive?.longOrNull ?: 0L,
                digest = sha256,
                cdnApkUrl = root.string("cdnApkUrl")?.takeIf { it.isNotBlank() }
            )
        }
    }

    /** 下载到 cacheDir/update/；先并发测速排序，再按最快节点依次尝试。 */
    suspend fun download(release: Release, onProgress: (Float) -> Unit = {}): Result<File> =
        withContext(Dispatchers.IO) {
            val dir = File(context.cacheDir, UPDATE_DIR).apply { mkdirs() }
            dir.listFiles()?.forEach { it.delete() }
            val target = File(dir, "app-${release.versionName}.apk")

            val candidates = buildList {
                release.cdnApkUrl?.let { add(it) }
                add(release.apkUrl)
                DOWNLOAD_MIRRORS.forEach { prefix -> add(prefix + release.apkUrl) }
            }.distinct()

            // 并发 HEAD 测速：代理环境下直连 GitHub / 国内 CDN 会最先返回，无代理环境下可达镜像胜出
            val ranked = coroutineScope {
                candidates.mapIndexed { idx, url ->
                    async {
                        val ms = probeLatencyMs(url, release.sizeBytes)
                        Triple(url, ms, idx)
                    }
                }.awaitAll()
                    .sortedWith(compareBy<Triple<String, Long, Int>> { it.second }.thenBy { it.third })
                    .map { it.first }
            }

            var lastError = "下载失败"
            for (url in ranked) {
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

    private fun probeLatencyMs(url: String, expectedSize: Long): Long {
        val start = System.nanoTime()
        return runCatching {
            val req = Request.Builder()
                .url(url)
                .head()
                .header("User-Agent", USER_AGENT)
                .build()
            probeClient.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return Long.MAX_VALUE
                val cl = resp.header("Content-Length")?.toLongOrNull() ?: -1L
                if (expectedSize > 0L && cl > 0L && cl != expectedSize) return Long.MAX_VALUE
                ((System.nanoTime() - start) / 1_000_000L).coerceAtLeast(1L)
            }
        }.getOrDefault(Long.MAX_VALUE)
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
        private val MANIFEST_ENDPOINTS = listOf(
            "https://azurenigmas.github.io/ScnuJw/latest.json",
            "https://gh-proxy.com/https://raw.githubusercontent.com/$REPO/main/website/latest.json",
            "https://hk.gh-proxy.com/https://raw.githubusercontent.com/$REPO/main/website/latest.json"
        )
        private val DOWNLOAD_MIRRORS = listOf(
            "https://gh-proxy.com/",
            "https://hk.gh-proxy.com/"
        )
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
