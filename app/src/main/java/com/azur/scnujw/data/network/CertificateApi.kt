package com.azur.scnujw.data.network

import android.util.Base64
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonObjectBuilder
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.ByteArrayOutputStream
import java.net.URLDecoder
import java.util.concurrent.TimeUnit
import kotlin.coroutines.cancellation.CancellationException

/**
 * 校务行（certificate.scnu.edu.cn/ec）电子证明的只读接口。
 *
 * 接口取自官方前端（Vue + axios，src/api/mall/home、src/api/user/login、src/api/http）：
 * - 登录：SSO 授权回调带 code → POST /login/user {code, loginType: "11"}（官方「免密登录」），
 *   返回 result.token、result.data[0]（用户信息，含 userId）、result.schoolConfig（含 schoolCode）；
 * - 之后请求头带 X-Authorization，请求体混入 schoolCode / userId（官方 mall wrapper）；响应 {errcode, errmsg, result}；
 * - 申请记录的「下载到本地」：GET /certificate/downloadCert，令牌放在 Authorization 查询参数里，直接返回文件。
 * 不调用发送邮箱（sendCert，含 sendType=2）、重新发送、支付等写接口。令牌只放内存；errmsg 为 Invalid token 时重新授权一次。
 * 失败信息带阶段前缀（授权 / 登录 / 列表 / 记录 / 预览 / 下载），界面上直接能看出卡在哪一步。
 */
class CertificateApi(private val session: AuthSessionManager) {

    data class CertType(val docNo: String, val title: String)
    data class CertRecord(val orderId: String, val title: String, val createTime: String, val status: String)
    /** 可查看的成绩单 / 证明种类：[id] 为官方 vcPrintTypeId，[kind] 为 fileProperty（0 成绩单、1 证明）。 */
    data class PrintDoc(val id: String, val title: String, val kind: Int)
    class Document(val bytes: ByteArray, val fileName: String, val mime: String)

    private data class Account(val token: String, val userId: String, val schoolCode: String)
    private class InvalidToken(path: String) : RuntimeException("$path 拒绝令牌（Invalid token）")

    // 证明文件与预览图由服务端现场生成，比普通接口慢（官方 axios 超时 90 秒）
    private val client = session.authClient.newBuilder()
        .readTimeout(90, TimeUnit.SECONDS)
        .callTimeout(120, TimeUnit.SECONDS)
        .build()
    private val json = Json { ignoreUnknownKeys = true; isLenient = true }
    private val loginMutex = Mutex()

    @Volatile private var account: Account? = null

    /** 退出登录：丢弃内存里的令牌。 */
    fun clear() {
        account = null
    }

    /** 可下载的电子证明（官方 getUserCertList）。官方此栏的按钮是发送邮箱，这里只列名称与预览。 */
    suspend fun fetchCertTypes(): List<CertType> = authorized { acc ->
        stage("列表") {
            rows(call("/certificate/getUserCertList", mallBody(acc), acc.token)).mapNotNull { row ->
                val docNo = row.text("docNo")
                if (docNo.isBlank()) null else CertType(docNo, row.text("title", "name").ifBlank { "电子证明" })
            }
        }
    }

    /** 申请记录（官方 getSendCertRecordList）。 */
    suspend fun fetchRecords(): List<CertRecord> = authorized { acc ->
        stage("记录") {
            rows(call("/certificate/getSendCertRecordList", mallBody(acc), acc.token)).mapNotNull { row ->
                val orderId = row.text("orderId")
                if (orderId.isBlank()) null else CertRecord(
                    orderId = orderId,
                    title = row.text("title", "name").ifBlank { "电子证明" },
                    createTime = row.text("createTime"),
                    status = row.text("tradeStatus", "status")
                )
            }
        }
    }

    /** 证明缩略图（官方 getCertImage {docNo}）：返回结构未经实测，图片列表 / 单个字符串 / 对象字段都接受，列表取最后一张。 */
    suspend fun fetchCertImage(docNo: String): ByteArray = authorized { acc ->
        stage("预览") {
            val result = call("/certificate/getCertImage", mallBody(acc, "docNo" to docNo), acc.token)
            val list = result.objOrNull()?.array("data") ?: result.arrOrNull()
            val last: JsonElement? = list?.lastOrNull() ?: result
            val raw = ((last as? JsonPrimitive)?.contentOrNull
                ?: last.objOrNull()?.text("url", "imageUrl", "pdfImageUrl", "smallImageList", "data"))
                .orEmpty().trim()
            require(raw.isNotBlank()) { "预览图未返回" }
            imageBytes(raw)
        }
    }

    /** 电子成绩单（[KIND_TRANSCRIPT]）/ 电子证明（[KIND_PROVE]）可查看的文件种类（官方 printType {fileProperty}）。 */
    suspend fun fetchPrintDocs(kind: Int): List<PrintDoc> = authorized { acc ->
        stage(if (kind == KIND_TRANSCRIPT) "成绩单" else "证明") {
            rows(call("/electronicDocument/printType", mallJson(acc) { put("fileProperty", kind) }, acc.token))
                .mapNotNull { row ->
                    val id = row.text("vcPrintTypeId")
                    if (id.isBlank()) null
                    else PrintDoc(id, row.text("printType", "title", "name").ifBlank { "电子文件" }, kind)
                }
        }
    }

    /**
     * 预览图（官方 getPdfPic mixin：{fileProperty: vcPrintTypeId, ...选项}）。
     * 先取二级菜单（成绩单 pmType / 证明 proveMenu），与官方顺序一致；菜单为空时官方直接取预览，
     * 有菜单时这里按默认（不勾选、不选学期）取。只取预览图，不调用下单 / 发送接口。
     */
    suspend fun fetchDocPreview(doc: PrintDoc): ByteArray = authorized { acc ->
        stage("预览") {
            // 二级菜单只用于与官方顺序一致；失败不影响取预览（令牌失效会在 getPdfPic 上再次暴露）
            runCatching {
                if (doc.kind == KIND_TRANSCRIPT) {
                    call("/electronicDocument/pmType", mallJson(acc) { put("fileProperty", doc.id) }, acc.token)
                } else {
                    call(
                        "/electronicDocument/proveMenu",
                        mallJson(acc) {
                            put("fileProperty", doc.id)
                            put("menuLevel", if (doc.id == PROVE_LEVEL_ONE) "1" else "")
                        },
                        acc.token
                    )
                }
            }
            val result = call(
                "/electronicDocument/getPdfPic",
                mallJson(acc) { put("fileProperty", doc.id) },
                acc.token
            ).objOrNull()
            // 官方把 smallImageList 当字符串用（pdfPic.trim()）；数组也接受，取第一张
            val raw = when (val images = result?.get("smallImageList")) {
                is JsonArray -> (images.firstOrNull() as? JsonPrimitive)?.contentOrNull
                is JsonPrimitive -> images.contentOrNull
                else -> null
            }.orEmpty().trim()
            // checkField 非空时是服务端给的提示（例如不满足申请条件）
            val hint = result?.text("checkField").orEmpty()
            require(raw.isNotBlank()) { hint.ifBlank { "预览图未返回" } }
            imageBytes(raw)
        }
    }

    /** 申请记录里的文件下载（官方「下载到本地」downloadCert）。 */
    suspend fun downloadRecord(record: CertRecord, onProgress: (Float) -> Unit): Document = authorized { acc ->
        stage("下载") {
            fetchDocument(
                url = "$BASE/certificate/downloadCert".toHttpUrl().newBuilder()
                    .addQueryParameter("orderId", record.orderId)
                    .addQueryParameter("schoolCode", acc.schoolCode)
                    .addQueryParameter("userId", acc.userId)
                    .addQueryParameter("Authorization", acc.token)
                    .build()
                    .toString(),
                fallbackName = "${record.title}.pdf",
                onProgress = onProgress
            )
        }
    }

    // ---------------------------------------------------------------- 登录与通用请求

    private suspend fun <T> authorized(block: (Account) -> T): T = withContext(Dispatchers.IO) {
        val current = account ?: login(stale = null)
        try {
            block(current)
        } catch (_: InvalidToken) {
            try {
                block(login(stale = current))
            } catch (e: InvalidToken) {
                // 刚换到的令牌也被拒：不是过期，是请求本身（请求头 / 请求体）不被认可
                error("新令牌仍被拒：${e.message}")
            }
        }
    }

    /** 并发请求只登录一次：等锁期间别人已换上新令牌时直接用。 */
    private suspend fun login(stale: Account?): Account = loginMutex.withLock {
        account?.takeIf { it != stale }?.let { return@withLock it }
        // 官方登录页进入时先取学校列表（POST /school/getSchoolList），把第一所学校设为 schoolConfig，
        // 之后 user wrapper 把 schoolCode 混进 /login/user 请求体。缺了它服务端回 Invalid token。
        // 先取学校再取 code，code 签发后立刻使用
        val schoolCode = stage("学校") {
            rows(call("/school/getSchoolList", buildJsonObject { }, null))
                .firstOrNull()?.text("schoolCode").orEmpty()
                .also { require(it.isNotBlank()) { "学校列表未返回 schoolCode" } }
        }
        val code = stage("授权") { session.authorizeCode(SSO_ENTRY) }
        stage("登录") {
            // 登录接口本身返回 Invalid token 时不能当成令牌过期：外层 authorized 不会重试登录，只会原样报「过期」
            val result = try {
                call(
                    path = "/login/user",
                    body = buildJsonObject {
                        put("code", code)
                        put("loginType", "11")
                        put("schoolCode", schoolCode)
                    },
                    token = null
                )
            } catch (_: InvalidToken) {
                // 取码路径只含方法、状态码、host + path，不含 code，可直接显示在界面上
                val trace = session.lastAuthorizeTrace.joinToString("\n")
                DebugDump.onceJson("certificate_authorize_trace", trace, secrets())
                error("登录接口返回 Invalid token\n取码路径：\n$trace")
            }
            val obj = result.objOrNull() ?: error("未返回结果")
            val token = obj.text("token")
            // 结构骨架只含键名与值类型，不含任何值，可直接显示在界面上
            require(token.isNotBlank()) { "未返回令牌，result 结构 ${skeleton(obj).toString().take(240)}" }
            // 只记录令牌形态（分段数、长度、是否自带 Bearer），不记录内容
            DebugDump.onceJson(
                "certificate_token_shape",
                "segments=${token.split('.').size} length=${token.length} bearer=${token.startsWith("Bearer", ignoreCase = true)}",
                secrets()
            )
            val user = obj.array("data")?.firstOrNull().objOrNull() ?: obj.child("data", "userInfo")
            val school = obj.child("schoolConfig")
            Account(
                token = token,
                userId = user?.text("userId", "id").orEmpty(),
                schoolCode = school?.text("schoolCode").orEmpty().ifBlank { user?.text("schoolCode").orEmpty() }
            ).also {
                require(it.userId.isNotBlank()) { "未返回 userId" }
                require(it.schoolCode.isNotBlank()) { "未返回 schoolCode" }
                account = it
            }
        }
    }

    /** 给失败信息加阶段前缀；令牌失效与协程取消原样抛出，交给重登 / 取消逻辑。 */
    private inline fun <T> stage(name: String, block: () -> T): T = try {
        block()
    } catch (e: InvalidToken) {
        throw e
    } catch (e: CancellationException) {
        throw e
    } catch (e: Throwable) {
        throw IllegalStateException("$name：${e.message ?: e.javaClass.simpleName}", e)
    }

    /** 官方 mall wrapper：请求体混入 schoolCode 与 userId。 */
    private fun mallBody(acc: Account, vararg extra: Pair<String, String>): JsonObject =
        mallJson(acc) { extra.forEach { (key, value) -> put(key, value) } }

    private fun mallJson(acc: Account, fill: JsonObjectBuilder.() -> Unit): JsonObject = buildJsonObject {
        fill()
        // 官方 schoolConfig.schoolCode 是数字（getSchoolList 原样返回），能转成数字就按数字发
        val numeric = acc.schoolCode.toLongOrNull()
        if (numeric != null) put("schoolCode", numeric) else put("schoolCode", acc.schoolCode)
        put("userId", acc.userId)
    }

    /**
     * 与官方响应拦截器一致：errcode 0 取 result；1 视为无数据；1000 / 1001 / -1100 / -2002 / -3000 报错；其余取 result。
     */
    private fun call(path: String, body: JsonObject, token: String?): JsonElement? {
        val builder = Request.Builder()
            .url(BASE + path)
            // 按字节构建：String 版本会给 Content-Type 自动补「; charset=utf-8」，官方只发 application/json
            .post(body.toString().toByteArray(Charsets.UTF_8).toRequestBody(JSON_TYPE))
            .header("Accept", "application/json, text/plain, */*")
            // 官方 axios 请求拦截器给每个请求加的自定义头（登录 loading: true → "1"），会随请求发到服务端
            .header("loading", "1")
            .header("Origin", ORIGIN)
            .header("Referer", "$ORIGIN/ec/")
        token?.let { builder.header("X-Authorization", it) }
        val tag = "certificate" + path.replace('/', '_')
        val (status, text) = client.newCall(builder.build()).execute().use { response ->
            response.code to response.body?.string().orEmpty()
        }
        if (status !in 200..299) {
            DebugDump.onceJson("${tag}_http", "HTTP $status\n${text.take(300)}", secrets())
            error("HTTP $status")
        }
        val root = runCatching { json.parseToJsonElement(text) }.getOrNull().objOrNull()
        if (root == null) {
            DebugDump.onceJson("${tag}_raw", text.take(300), secrets())
            error("返回格式无法识别")
        }
        // 登录响应含个人信息：只记录结构骨架（键名与值类型），不记录任何值
        DebugDump.onceJson(tag, if (path == "/login/user") skeleton(root).toString() else text, secrets())
        val message = root.text("errmsg")
        if (message == INVALID_TOKEN) throw InvalidToken(path)
        return when (val errcode = root.text("errcode")) {
            "1" -> null
            "1000", "1001", "-1100", "-2002", "-3000" -> error(message.ifBlank { "errcode $errcode" })
            // 登录：官方 default 分支照样取 result，但非 0 时 result 里没有令牌，把 errcode / errmsg 带出来
            else -> if (path == "/login/user" && errcode != "0") {
                error("errcode ${errcode.ifBlank { "空" }}：${message.ifBlank { "无 errmsg" }}")
            } else root["result"]
        }
    }

    private fun skeleton(element: JsonElement): JsonElement = when (element) {
        is JsonObject -> JsonObject(element.mapValues { (_, value) -> skeleton(value) })
        is JsonArray -> JsonArray(listOfNotNull(element.firstOrNull()?.let(::skeleton)))
        is JsonNull -> JsonPrimitive("null")
        is JsonPrimitive -> JsonPrimitive(
            when {
                element.isString -> "string"
                element.contentOrNull == "true" || element.contentOrNull == "false" -> "boolean"
                else -> "number"
            }
        )
    }

    private fun rows(result: JsonElement?): List<JsonObject> =
        (result.objOrNull()?.array("data") ?: result.arrOrNull()).orEmpty().mapNotNull { it.objOrNull() }

    private fun imageBytes(raw: String): ByteArray = when {
        raw.startsWith("data:") -> Base64.decode(raw.substringAfter("base64,"), Base64.DEFAULT)
        raw.startsWith("http") || raw.startsWith("/") -> {
            val url = if (raw.startsWith("/")) "$ORIGIN$raw" else raw
            client.newCall(Request.Builder().url(url).get().header("Referer", "$ORIGIN/ec/").build())
                .execute()
                .use { response ->
                    if (!response.isSuccessful) error("预览图下载失败 HTTP ${response.code}")
                    response.body?.bytes() ?: error("预览图为空")
                }
        }
        else -> Base64.decode(raw, Base64.DEFAULT)
    }

    private fun fetchDocument(url: String, fallbackName: String, onProgress: (Float) -> Unit): Document {
        val request = Request.Builder().url(url).get().header("Referer", "$ORIGIN/ec/").build()
        return client.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("HTTP ${response.code}")
            val body = response.body ?: error("下载内容为空")
            val mime = body.contentType()?.let { "${it.type}/${it.subtype}" }.orEmpty()
            if (mime.contains("json") || mime.startsWith("text/")) {
                // 出错时服务端返回 JSON 而不是文件
                val root = runCatching { json.parseToJsonElement(body.string()) }.getOrNull().objOrNull()
                val message = root?.text("errmsg").orEmpty()
                if (message == INVALID_TOKEN) throw InvalidToken("/certificate/downloadCert")
                error(message.ifBlank { "服务器未返回文件" })
            }
            val total = body.contentLength()
            val out = ByteArrayOutputStream(if (total in 1..Int.MAX_VALUE) total.toInt() else 64 * 1024)
            body.byteStream().use { input ->
                val buffer = ByteArray(16 * 1024)
                var read = 0L
                while (true) {
                    val n = input.read(buffer)
                    if (n < 0) break
                    out.write(buffer, 0, n)
                    read += n
                    if (total > 0) onProgress((read.toFloat() / total).coerceIn(0f, 1f))
                }
            }
            val name = fileNameOf(response.header("Content-Disposition"), fallbackName)
            val type = when {
                mime.isNotBlank() && mime != "application/octet-stream" -> mime
                name.endsWith(".pdf", ignoreCase = true) -> "application/pdf"
                else -> "application/octet-stream"
            }
            Document(out.toByteArray(), name, type)
        }
    }

    private fun fileNameOf(disposition: String?, fallback: String): String {
        val raw = disposition.orEmpty()
        val encoded = Regex("""filename\*\s*=\s*(?:UTF-8'')?([^;]+)""", RegexOption.IGNORE_CASE)
            .find(raw)?.groupValues?.get(1)
        val plain = Regex("""filename\s*=\s*"?([^";]+)"?""", RegexOption.IGNORE_CASE)
            .find(raw)?.groupValues?.get(1)
        val name = (encoded ?: plain)?.trim()?.let { runCatching { URLDecoder.decode(it, "UTF-8") }.getOrDefault(it) }
        return (name?.takeIf { it.isNotBlank() } ?: fallback).replace(Regex("""[\\/:*?"<>|]"""), "_")
    }

    private fun secrets(): List<String> = listOf(session.vault.studentId, session.vault.studentName)

    companion object {
        /** 校务行 SSO 授权入口：回调落地 certificate.scnu.edu.cn/ec/user/login?code=... */
        const val SSO_ENTRY =
            "https://sso.scnu.edu.cn/AccountService/openapi/auth.html?client_id=cdb03f1cb65b473e00ec8a5bd8f125eb" +
                "&response_type=code&redirect_url=https%3A%2F%2Fcertificate.scnu.edu.cn%2Fec%2Fuser%2Flogin"

        private const val ORIGIN = "https://certificate.scnu.edu.cn"

        /** 官方 myGlobal.js 的 baseUrl。 */
        private const val BASE = "$ORIGIN/ec/private-xm"
        private const val INVALID_TOKEN = "Invalid token"

        /** 官方 printType 的 fileProperty：0 电子成绩单、1 电子证明。 */
        const val KIND_TRANSCRIPT = 0
        const val KIND_PROVE = 1

        /** 官方 getProve：只有这一种证明的二级菜单 menuLevel 传 "1"，其余传空串。 */
        private const val PROVE_LEVEL_ONE = "9697464f-3923-48ef-b3b4-3bf8a2aa3e50"
        private val JSON_TYPE = "application/json".toMediaType()
    }
}
