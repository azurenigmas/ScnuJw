package com.azur.scnujw.data.network

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Request

/**
 * 砺儒云（Moodle）REST 客户端。绑定 wstoken 后完全脱离网页会话过期限制。
 */
class MoodleApi(private val session: AuthSessionManager) {

    private val json = Json { ignoreUnknownKeys = true; isLenient = true }

    val token: String
        get() = session.vault.moodleWsToken

    suspend fun call(function: String, params: List<Pair<String, String>> = emptyList()): JsonElement =
        withContext(Dispatchers.IO) {
            val token = this@MoodleApi.token
            if (token.isBlank()) error("砺儒云密钥未绑定")

            val urlBuilder = HttpUrl.Builder()
                .scheme("https")
                .host("moodle.scnu.edu.cn")
                .addPathSegments("webservice/rest/server.php")
                .addQueryParameter("wstoken", token)
                .addQueryParameter("moodlewsrestformat", "json")
                .addQueryParameter("wsfunction", function)
            params.forEach { (key, value) -> urlBuilder.addQueryParameter(key, value) }

            val request = Request.Builder()
                .url(urlBuilder.build())
                .get()
                .header("Accept", "application/json")
                .build()

            val body = session.authClient.newCall(request).execute().use { response ->
                if (!response.isSuccessful) error("砺儒云请求失败 HTTP ${response.code}")
                response.body?.string().orEmpty()
            }
            if (body.isBlank()) error("砺儒云接口返回空响应")

            val root = runCatching { json.parseToJsonElement(body) }
                .getOrElse { error("砺儒云响应不是有效 JSON") }

            val errorObj = root as? JsonObject
            if (errorObj != null && errorObj.text("exception").isNotBlank()) {
                error("${errorObj.text("errorcode")}: ${errorObj.text("message")}")
            }
            root
        }

    /**
     * 文件下载链接拼接 wstoken，交由系统 DownloadManager 处理。
     */
    fun withToken(rawUrl: String): String {
        if (rawUrl.isBlank()) return rawUrl
        val token = this.token
        if (token.isBlank() || rawUrl.contains("token=", ignoreCase = true)) return rawUrl
        return if (rawUrl.contains("?")) "$rawUrl&token=$token" else "$rawUrl?token=$token"
    }

    fun assignmentFileUrl(rawUrl: String): String? {
        val url = rawUrl.toHttpUrlOrNull() ?: return null
        if (!url.isHttps || url.host != "moodle.scnu.edu.cn" || url.port != 443 ||
            url.username.isNotEmpty() || url.password.isNotEmpty()
        ) return null
        val path = url.encodedPath
        val normalized = when {
            path == "/pluginfile.php" || path.startsWith("/pluginfile.php/") -> "/webservice$path"
            path == "/webservice/pluginfile.php" || path.startsWith("/webservice/pluginfile.php/") -> path
            else -> return null
        }
        val builder = url.newBuilder().encodedPath(normalized).fragment(null)
        url.queryParameterNames.filter { it.equals("token", true) || it.equals("wstoken", true) }
            .forEach(builder::removeAllQueryParameters)
        return builder.build().toString()
    }

    fun authorizeAssignmentFile(rawUrl: String): String? {
        val fileUrl = assignmentFileUrl(rawUrl)?.toHttpUrlOrNull() ?: return null
        val currentToken = token.takeIf { it.isNotBlank() } ?: return null
        return fileUrl.newBuilder().addQueryParameter("token", currentToken).build().toString()
    }
}
