package com.azur.scnujw.data.network

import okhttp3.CookieJar
import okhttp3.Dns
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.io.IOException
import java.net.InetAddress
import java.net.Proxy
import java.net.URI
import java.net.URLDecoder
import java.net.UnknownHostException
import java.security.MessageDigest
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.Base64
import java.util.concurrent.TimeUnit
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLException
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager

/**
 * 解析后的局域网扫码配对载荷，对应电脑端 `pairing.go` 生成的 URI：
 * `scnujw://pair?u=<httpsUrl>&fp=<sha256B64Url>&n=<nonce>&k=<secretB64Url>&v=1`
 */
data class LanPairingPayload(
    val url: String,
    val host: String,
    val port: Int,
    val fingerprintBytes: ByteArray,
    val nonce: String,
    val secretBytes: ByteArray,
    val version: Int
) {
    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is LanPairingPayload) return false
        return url == other.url &&
            host == other.host &&
            port == other.port &&
            fingerprintBytes.contentEquals(other.fingerprintBytes) &&
            nonce == other.nonce &&
            secretBytes.contentEquals(other.secretBytes) &&
            version == other.version
    }

    override fun hashCode(): Int {
        var result = url.hashCode()
        result = 31 * result + host.hashCode()
        result = 31 * result + port
        result = 31 * result + fingerprintBytes.contentHashCode()
        result = 31 * result + nonce.hashCode()
        result = 31 * result + secretBytes.contentHashCode()
        result = 31 * result + version
        return result
    }
}

/**
 * 局域网 HTTPS 证书指纹固定 + HMAC-SHA256 配对客户端。
 * 全程走 TLS（不依赖明文流量），绕过手机代理直连内网，严格限制目标为 RFC1918 私有 IPv4。
 */
object LanPairingClient {

    private val JsonMediaType = "application/json; charset=utf-8".toMediaType()
    private val HexNonceRegex = Regex("^[0-9a-fA-F]{16,128}$")
    private val HexToken32Regex = Regex("^[0-9a-fA-F]{32}$")
    private val Base64UrlRegex = Regex("^[A-Za-z0-9_-]{43,44}=*$")

    private const val CONNECT_TIMEOUT_SEC = 6L
    private const val IO_TIMEOUT_SEC = 8L

    /**
     * 解析并校验 `scnujw://pair?...` 二维码内容，执行严格的 SSRF 守卫。
     */
    fun parseUri(raw: String): LanPairingPayload? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null

        val outer = runCatching { URI(trimmed) }.getOrNull() ?: return null
        if (!outer.scheme.equals("scnujw", ignoreCase = true)) return null
        if (!outer.host.equals("pair", ignoreCase = true)) return null

        val params = parseQueryParams(outer.rawQuery ?: return null)
        val version = params["v"]?.toIntOrNull() ?: return null
        if (version != 1) return null

        val targetRaw = params["u"]?.trim().orEmpty()
        if (targetRaw.isEmpty()) return null
        val targetUri = runCatching { URI(targetRaw) }.getOrNull() ?: return null
        if (!targetUri.scheme.equals("https", ignoreCase = true)) return null
        if (targetUri.rawUserInfo != null || targetUri.rawQuery != null || targetUri.rawFragment != null) {
            return null
        }
        if (targetUri.rawPath != "/pair") return null

        val port = targetUri.port
        if (port !in 1..65535) return null

        val host = targetUri.host ?: return null
        if (!isRfc1918PrivateIpv4(host)) return null

        val fpRaw = params["fp"]?.trim().orEmpty()
        val fpBytes = decodeBase64Url32(fpRaw) ?: return null

        val nonce = params["n"]?.trim().orEmpty()
        if (!HexNonceRegex.matches(nonce)) return null

        val secretRaw = params["k"]?.trim().orEmpty()
        val secretBytes = decodeBase64Url32(secretRaw) ?: return null

        return LanPairingPayload(
            url = "https://$host:$port/pair",
            host = host,
            port = port,
            fingerprintBytes = fpBytes,
            nonce = nonce,
            secretBytes = secretBytes,
            version = version
        )
    }

    /**
     * 将本机学号与 32 位砺儒云密钥签名后推送至电脑端一次性配对服务。
     * 调用方需在后台线程（如 Dispatchers.IO）执行。
     */
    fun pushToken(rawUri: String, studentId: String, token: String): Result<String> {
        val payload = parseUri(rawUri)
            ?: return Result.failure(IllegalArgumentException("二维码格式无效或非局域网地址，请在电脑端重新生成"))
        return pushToken(payload, studentId, token)
    }

    fun pushToken(payload: LanPairingPayload, studentId: String, token: String): Result<String> {
        val cleanStudentId = studentId.trim()
        val cleanToken = token.trim()
        if (cleanStudentId.isEmpty()) {
            return Result.failure(IllegalStateException("未读取到当前学号，请重新登录后重试"))
        }
        if (!HexToken32Regex.matches(cleanToken)) {
            return Result.failure(IllegalStateException("手机端砺儒云密钥无效，请先重新绑定"))
        }

        val macHex = computeMacHex(
            secretBytes = payload.secretBytes,
            nonce = payload.nonce,
            studentId = cleanStudentId,
            token = cleanToken
        )
        val jsonBody = JSONObject().apply {
            put("nonce", payload.nonce)
            put("student_id", cleanStudentId)
            put("token", cleanToken)
            put("mac", macHex)
        }.toString()

        val client = buildPinnedClient(payload)
        return try {
            val request = Request.Builder()
                .url(payload.url)
                .post(jsonBody.toRequestBody(JsonMediaType))
                .header("Accept", "application/json")
                .build()

            client.newCall(request).execute().use { response ->
                val respText = runCatching { response.body?.string().orEmpty() }.getOrDefault("")
                mapResponse(response.code, respText)
            }
        } catch (e: SSLException) {
            Result.failure(IllegalStateException("证书指纹校验失败，请重新扫描电脑端二维码", e))
        } catch (e: CertificateException) {
            Result.failure(IllegalStateException("证书指纹校验失败，请重新扫描电脑端二维码", e))
        } catch (e: IOException) {
            Result.failure(
                IllegalStateException(
                    "无法连接电脑端，请确认两台设备在同一 Wi-Fi 下；若校园网存在设备隔离，可改用复制密钥手动粘贴",
                    e
                )
            )
        } finally {
            runCatching { client.connectionPool.evictAll() }
            runCatching { client.dispatcher.executorService.shutdown() }
        }
    }

    internal fun computeMacHex(
        secretBytes: ByteArray,
        nonce: String,
        studentId: String,
        token: String
    ): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(secretBytes, "HmacSHA256"))
        val input = "v1|$nonce|$studentId|$token"
        val digest = mac.doFinal(input.toByteArray(Charsets.UTF_8))
        return buildString(digest.size * 2) {
            for (b in digest) {
                val v = b.toInt() and 0xFF
                append(HEX_CHARS[v ushr 4])
                append(HEX_CHARS[v and 0x0F])
            }
        }
    }

    internal fun isRfc1918PrivateIpv4(host: String): Boolean {
        val parts = host.split('.')
        if (parts.size != 4) return false
        val octets = IntArray(4)
        for (i in 0 until 4) {
            val part = parts[i]
            if (part.isEmpty() || part.length > 3) return false
            if (part.length > 1 && part[0] == '0') return false
            if (!part.all { it in '0'..'9' }) return false
            val value = part.toIntOrNull() ?: return false
            if (value !in 0..255) return false
            octets[i] = value
        }
        val first = octets[0]
        val second = octets[1]
        return when {
            first == 10 -> true
            first == 172 && second in 16..31 -> true
            first == 192 && second == 168 -> true
            else -> false
        }
    }

    private fun buildPinnedClient(payload: LanPairingPayload): OkHttpClient {
        val expectedFp = payload.fingerprintBytes.copyOf()
        val trustManager = object : X509TrustManager {
            override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?) {
                throw CertificateException("Client certificates are not supported")
            }

            override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) {
                if (chain.isNullOrEmpty()) {
                    throw CertificateException("Empty server certificate chain")
                }
                val digest = MessageDigest.getInstance("SHA-256").digest(chain[0].encoded)
                if (!MessageDigest.isEqual(digest, expectedFp)) {
                    throw CertificateException("Server certificate SHA-256 fingerprint mismatch")
                }
            }

            override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
        }

        val sslContext = SSLContext.getInstance("TLS").apply {
            init(null, arrayOf<TrustManager>(trustManager), null)
        }

        val literalDns = object : Dns {
            override fun lookup(hostname: String): List<InetAddress> {
                if (hostname == payload.host) {
                    return listOf(InetAddress.getByName(payload.host))
                }
                throw UnknownHostException("Blocked non-matching pairing host: $hostname")
            }
        }

        return OkHttpClient.Builder()
            .proxy(Proxy.NO_PROXY)
            .cookieJar(CookieJar.NO_COOKIES)
            .dns(literalDns)
            .followRedirects(false)
            .followSslRedirects(false)
            .connectTimeout(CONNECT_TIMEOUT_SEC, TimeUnit.SECONDS)
            .readTimeout(IO_TIMEOUT_SEC, TimeUnit.SECONDS)
            .writeTimeout(IO_TIMEOUT_SEC, TimeUnit.SECONDS)
            .sslSocketFactory(sslContext.socketFactory, trustManager)
            .hostnameVerifier { hostname, session ->
                if (hostname != payload.host) return@hostnameVerifier false
                val peerLeaf = runCatching { session.peerCertificates.firstOrNull() }.getOrNull()
                    ?: return@hostnameVerifier false
                val digest = runCatching {
                    MessageDigest.getInstance("SHA-256").digest(peerLeaf.encoded)
                }.getOrNull() ?: return@hostnameVerifier false
                MessageDigest.isEqual(digest, expectedFp)
            }
            .build()
    }

    private fun mapResponse(code: Int, body: String): Result<String> {
        val serverErr = extractServerError(body)
        return when (code) {
            200 -> Result.success("已将砺儒云密钥同步至电脑端")
            400 -> Result.failure(IllegalStateException(serverErr ?: "请求参数或密钥校验失败，请重试"))
            401 -> Result.failure(IllegalStateException("校验失败，请重新扫描电脑端二维码"))
            403 -> Result.failure(IllegalStateException("电脑端与手机端登录的学号不一致"))
            409 -> Result.failure(IllegalStateException("该二维码已被使用，请在电脑端刷新"))
            410 -> Result.failure(IllegalStateException("二维码已过期，请在电脑端重新生成"))
            else -> Result.failure(IllegalStateException(serverErr ?: "同步失败（HTTP $code），请重试"))
        }
    }

    private fun extractServerError(body: String): String? {
        if (body.isBlank()) return null
        return runCatching {
            JSONObject(body).optString("error").trim().takeIf { it.isNotEmpty() }
        }.getOrNull()
    }

    private fun parseQueryParams(rawQuery: String): Map<String, String> {
        val result = LinkedHashMap<String, String>()
        for (pair in rawQuery.split('&')) {
            if (pair.isEmpty()) continue
            val idx = pair.indexOf('=')
            val rawKey = if (idx >= 0) pair.substring(0, idx) else pair
            val rawVal = if (idx >= 0) pair.substring(idx + 1) else ""
            val key = runCatching { URLDecoder.decode(rawKey, Charsets.UTF_8.name()) }.getOrNull() ?: continue
            val value = runCatching { URLDecoder.decode(rawVal, Charsets.UTF_8.name()) }.getOrNull() ?: continue
            result[key] = value
        }
        return result
    }

    private fun decodeBase64Url32(value: String): ByteArray? {
        if (!Base64UrlRegex.matches(value)) return null
        return runCatching { Base64.getUrlDecoder().decode(value) }
            .getOrNull()
            ?.takeIf { it.size == 32 }
    }

    private val HEX_CHARS = charArrayOf(
        '0', '1', '2', '3', '4', '5', '6', '7',
        '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'
    )
}
