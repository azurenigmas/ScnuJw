package com.azur.scnujw.data.network

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.FormBody
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.Response
import okhttp3.Interceptor
import org.jsoup.Jsoup
import java.net.URLEncoder
import java.util.concurrent.TimeUnit

/**
 * 统一身份认证（OAuth2 Authorization Code）会话管理。
 *
 * - authClient：不挂拦截器，供登录链自身使用，避免递归。
 * - businessClient：挂 2 小时掉线无感续期拦截器，业务请求统一走它。
 */
class AuthSessionManager(val vault: SecureVault) {

    val cookieJar = MultiDomainCookieJar(vault)
    private val reLoginMutex = Mutex()

    private val baseClient: OkHttpClient = OkHttpClient.Builder()
        .cookieJar(cookieJar)
        .followRedirects(true)
        .followSslRedirects(true)
        .connectTimeout(15, TimeUnit.SECONDS)
        .writeTimeout(20, TimeUnit.SECONDS)
        .readTimeout(25, TimeUnit.SECONDS)
        .callTimeout(60, TimeUnit.SECONDS)
        .build()

    val authClient: OkHttpClient = baseClient

    val businessClient: OkHttpClient = baseClient.newBuilder()
        .addInterceptor(SilentReLoginInterceptor())
        .build()

    /**
     * 慢接口专用：学业情况培养方案树服务端异步计算约 30 秒。
     * 从 businessClient 派生，共用 CookieJar 与静默重登拦截器，只放宽读超时。
     */
    val slowClient: OkHttpClient = businessClient.newBuilder()
        .readTimeout(60, TimeUnit.SECONDS)
        .callTimeout(90, TimeUnit.SECONDS)
        .build()

    companion object {
        const val JWXT_BASE = "https://jwxt.scnu.edu.cn"
        const val SSO_BASE = "https://sso.scnu.edu.cn/AccountService"
        const val MOODLE_BASE = "https://moodle.scnu.edu.cn"

        const val JWXT_SSO_ENTRY =
            "$SSO_BASE/openapi/auth.html?client_id=9347e8e342e93da94c8ecf27a9de2599&response_type=code&redirect_url=$JWXT_BASE/sso/oauthLogin"
        const val MOODLE_SSO_ENTRY =
            "$SSO_BASE/openapi/auth.html?client_id=3f86b543c74eed80e7d72658699f6345&response_type=code&redirect_url=$MOODLE_BASE/auth/sso/login.php"

        private const val HEADER_RELOGIN = "X-Scnu-Relogin"
        private val TOKEN_REGEX = Regex("""\b[a-f0-9]{32}\b""", RegexOption.IGNORE_CASE)

        /** 砺儒小课堂（石字旁「砺」，勿写成「励」） */
        const val MOODLE_SERVICE = "砺儒小课堂"
        const val MOODLE_FALLBACK_SERVICE = "Moodle mobile web service"

        private const val MOODLE_MANAGE_URL = "$MOODLE_BASE/user/managetoken.php"
    }

    fun hasJwxtSession(): Boolean = cookieJar.hasSession("jwxt.scnu.edu.cn")

    fun hasMoodleSession(): Boolean = cookieJar.hasSession("moodle.scnu.edu.cn")

    /**
     * 向服务器确认教务会话仍有效：经 businessClient GET 菜单页，
     * 过期时由拦截器静默重登并重放。供 WebView 桥打开前同步 Cookie 使用。
     */
    suspend fun ensureJwxtSessionAlive(): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val html = execute(
                businessClient,
                Request.Builder().url("$JWXT_BASE/xtgl/index_initMenu.html").get().build()
            )
            if (looksLikeLoginPage(html)) error("教务会话已失效，请重新登录")
        }
    }

    /**
     * 完整 SSO OAuth2 登录，签发教务 JSESSIONID。
     */
    suspend fun loginJwxtViaSso(account: String, password: String): Result<Unit> =
        reLoginMutex.withLock {
            withContext(Dispatchers.IO) {
                runCatching {
                    require(account.isNotBlank()) { "学号不能为空" }
                    require(password.isNotBlank()) { "密码不能为空" }

                    // 1. 初始化教务前置 Cookie：必须 GET，HEAD 会被 WAF 拦为 403
                    execute(authClient, Request.Builder().url("$JWXT_BASE/").get().build())

                    // 2. 触发 OAuth2 授权跳转，落地 SSO 登录页
                    execute(authClient, Request.Builder().url(JWXT_SSO_ENTRY).get().build())

                    // 3. 明文提交账号密码，仅由 HTTPS TLS 保护
                    val form = FormBody.Builder()
                        .add("account", account)
                        .add("password", password)
                        .build()
                    val loginRequest = Request.Builder()
                        .url("$SSO_BASE/user/login.html")
                        .post(form)
                        .header("Origin", "https://sso.scnu.edu.cn")
                        .header("Referer", "$SSO_BASE/user/login.html")
                        .build()

                    val (loginHtml, landedUrl) = authClient.newCall(loginRequest).execute().use { response ->
                        (response.body?.string().orEmpty()) to response.request.url.toString()
                    }

                    if (landedUrl.contains("jwxt.scnu.edu.cn")) {
                        vault.studentId = account
                        vault.password = password
                        return@runCatching
                    }

                    when {
                        loginHtml.contains("rancode") || loginHtml.contains("验证码") ->
                            error("登录失败次数过多，统一认证要求输入验证码，请先在浏览器完成一次登录")

                        loginHtml.contains("密码错误") || loginHtml.contains("账号或密码") ||
                            loginHtml.contains("用户名或密码") ->
                            error("统一身份认证账号或密码错误")

                        loginHtml.contains("用户不存在") || loginHtml.contains("账号不存在") ->
                            error("统一身份认证账号不存在")
                    }

                    // 4. 授权确认页：确认按钮绑定 javascript:gotoApp()，无 form
                    val confirmHtml = if (loginHtml.contains("gotoApp")) {
                        loginHtml
                    } else {
                        // 已登录但确认页未随 POST 返回时，再走一次授权入口
                        execute(authClient, Request.Builder().url(JWXT_SSO_ENTRY).get().build())
                    }

                    val targetUrl = extractGotoAppUrl(confirmHtml, JWXT_SSO_ENTRY)
                    val landed = authClient.newCall(Request.Builder().url(targetUrl).get().build())
                        .execute().use { it.request.url.toString() }

                    if (!landed.contains("jwxt.scnu.edu.cn")) {
                        error("教务 OAuth2 回调未落地（$landed），请检查统一认证状态")
                    }

                    vault.studentId = account
                    vault.password = password
                }
            }
        }

    /**
     * 确保统一认证（SSO）自身的会话有效：教务会话还在，不代表 SSO 会话还在。
     * GET 授权入口；落到 SSO 登录页时用加密仓里的账号密码重新登录一次。
     * 只建立 SSO 会话，不执行确认页的 gotoApp()，授权由随后打开的 WebView 自己完成。
     * 供免登 WebView 打开校务行等第三方应用前调用。
     */
    suspend fun ensureSsoSession(entryUrl: String): Result<Unit> =
        reLoginMutex.withLock {
            withContext(Dispatchers.IO) {
                runCatching {
                    val (html, landed) = fetchWithUrl(Request.Builder().url(entryUrl).get().build())
                    if (!onSsoLoginPage(html, landed)) return@runCatching
                    require(vault.hasCredentials()) { "未保存统一认证账号，请重新登录" }

                    val form = FormBody.Builder()
                        .add("account", vault.studentId)
                        .add("password", vault.password)
                        .build()
                    val (loginHtml, loginLanded) = fetchWithUrl(
                        Request.Builder()
                            .url("$SSO_BASE/user/login.html")
                            .post(form)
                            .header("Origin", "https://sso.scnu.edu.cn")
                            .header("Referer", landed)
                            .build()
                    )
                    if (onSsoLoginPage(loginHtml, loginLanded)) {
                        when {
                            loginHtml.contains("rancode") || loginHtml.contains("验证码") ->
                                error("统一认证要求输入验证码，请先在浏览器完成一次登录")
                            loginHtml.contains("密码错误") || loginHtml.contains("账号或密码") ||
                                loginHtml.contains("用户名或密码") ->
                                error("统一身份认证账号或密码错误")
                            else -> error("统一认证登录未成功")
                        }
                    }
                }
            }
        }

    /**
     * 第三方应用（校务行等）的 OAuth2 授权码：先确认 SSO 会话（失效则用已存账号重登），
     * 落在授权确认页时执行 gotoApp() 的跳转，返回回调地址上的 code。只取 code，不访问应用自己的登录接口。
     */
    suspend fun authorizeCode(entryUrl: String): String =
        reLoginMutex.withLock {
            withContext(Dispatchers.IO) {
                val trace = mutableListOf<String>()
                try {
                    authorizeCodeTraced(entryUrl, trace)
                } finally {
                    lastAuthorizeTrace = trace.toList()
                }
            }
        }

    /** 最近一次 authorizeCode 经过的每一跳：方法、状态码、host + path，不含查询参数（code 不会出现在这里）。 */
    @Volatile var lastAuthorizeTrace: List<String> = emptyList()
        private set

    private fun authorizeCodeTraced(entryUrl: String, trace: MutableList<String>): String {
        fun fetch(request: Request): Pair<String, String> =
            authClient.newCall(request).execute().use { response ->
                generateSequence(response) { it.priorResponse }.toList().asReversed().forEach { hop ->
                    val url = hop.request.url
                    trace += "${hop.request.method} ${hop.code} ${url.host}${url.encodedPath}"
                }
                (response.body?.string().orEmpty()) to response.request.url.toString()
            }
        /** 取到 code 时记下它落在哪个地址上（只记 host + path）。 */
        fun found(url: String): String? = codeOf(url)?.also {
            val u = url.toHttpUrlOrNull()
            trace += "code 取自 ${u?.host}${u?.encodedPath}"
        }

        // 授权入口只走到拿到第一个 code 为止：会话有效时 GET 入口就会签发 code，
        // 之前先确认会话再取码，等于连签两个 code，只用后一个
        var (html, landed) = fetch(Request.Builder().url(entryUrl).get().build())
        found(landed)?.let { return it }
        if (onSsoLoginPage(html, landed)) {
            trace += "落在统一认证登录页，用已存账号登录"
            require(vault.hasCredentials()) { "未保存统一认证账号，请重新登录" }
            val form = FormBody.Builder()
                .add("account", vault.studentId)
                .add("password", vault.password)
                .build()
            val (loginHtml, loginLanded) = fetch(
                Request.Builder()
                    .url("$SSO_BASE/user/login.html")
                    .post(form)
                    .header("Origin", "https://sso.scnu.edu.cn")
                    .header("Referer", landed)
                    .build()
            )
            found(loginLanded)?.let { return it }
            if (onSsoLoginPage(loginHtml, loginLanded)) {
                when {
                    loginHtml.contains("rancode") || loginHtml.contains("验证码") ->
                        error("统一认证要求输入验证码，请先在浏览器完成一次登录")
                    loginHtml.contains("密码错误") || loginHtml.contains("账号或密码") ||
                        loginHtml.contains("用户名或密码") ->
                        error("统一身份认证账号或密码错误")
                    else -> error("统一认证登录未成功")
                }
            }
            html = loginHtml
            landed = loginLanded
        }
        // 授权确认页执行 gotoApp()；登录后落在别处时再走一次入口（此前尚未签发 code）
        val hasGotoApp = html.contains("gotoApp")
        val target = if (hasGotoApp) extractGotoAppUrl(html, entryUrl) else entryUrl
        target.toHttpUrlOrNull().let { trace += "gotoApp=${hasGotoApp} 跳转目标 ${it?.host}${it?.encodedPath}" }
        val final = fetch(Request.Builder().url(target).get().build()).second
        return found(final) ?: error("统一认证未返回授权码")
    }

    /** 回调地址上的 code：SSO 自身页面上的同名参数不算。 */
    private fun codeOf(url: String): String? =
        url.toHttpUrlOrNull()
            ?.takeIf { !it.host.equals("sso.scnu.edu.cn", ignoreCase = true) }
            ?.queryParameter("code")
            ?.takeIf { it.isNotBlank() }

    private fun fetchWithUrl(request: Request): Pair<String, String> =
        authClient.newCall(request).execute().use { response ->
            (response.body?.string().orEmpty()) to response.request.url.toString()
        }

    private fun onSsoLoginPage(html: String, landedUrl: String): Boolean =
        landedUrl.contains("AccountService/user/login") ||
            html.contains("name=\"account\"") ||
            html.contains("name='account'")

    /**
     * 复用 SSO 会话建立砺儒云会话，并获取「砺儒小课堂」的 wstoken。
     *
     * 1. 先 POST /login/token.php 直取 token，避免重置导致小程序掉线。
     * 2. 失败后进入 /user/managetoken.php，定位服务行，走二次确认重置，
     *    从 #copytoclipboardtoken 读取 32 位十六进制密钥。
     */
    suspend fun fetchOrResetMoodleToken(forceReset: Boolean = false): Result<String> =
        withContext(Dispatchers.IO) {
            runCatching {
                if (!forceReset && vault.moodleWsToken.isNotBlank()) {
                    return@runCatching vault.moodleWsToken
                }

                tryDirectToken(vault.studentId, vault.password)?.let { token ->
                    vault.moodleWsToken = token
                    return@runCatching token
                }

                ensureMoodleSession()

                var manageHtml = get(MOODLE_MANAGE_URL)
                if (looksLikeLoginPage(manageHtml)) {
                    ensureMoodleSession()
                    manageHtml = get(MOODLE_MANAGE_URL)
                }
                if (looksLikeLoginPage(manageHtml)) {
                    error("砺儒云会话建立失败，请重新登录")
                }

                val doc = Jsoup.parse(manageHtml, MOODLE_MANAGE_URL)
                val row = doc.select("table tr").firstOrNull { row ->
                    row.text().contains(MOODLE_SERVICE)
                } ?: doc.select("table tr").firstOrNull { row ->
                    row.text().contains(MOODLE_FALLBACK_SERVICE, ignoreCase = true)
                } ?: error("安全密钥页未找到「$MOODLE_SERVICE」服务行")

                val anchor = row.select("a[href*=resetwstoken]").firstOrNull()
                val resetUrl = when {
                    anchor == null -> ""
                    anchor.hasAttr("abs:href") -> anchor.absUrl("href")
                    else -> resolve(MOODLE_BASE, anchor.attr("href"))
                }

                val token = if (resetUrl.isNotBlank()) {
                    resetTokenThroughConfirm(resetUrl)
                } else {
                    TOKEN_REGEX.find(row.text())?.value
                        ?: error("安全密钥页未提供重置链接，也未显示明文密钥")
                }

                vault.moodleWsToken = token.trim()
                token.trim()
            }
        }

    /**
     * 手动粘贴密钥兜底。
     */
    fun saveMoodleTokenManually(raw: String): Boolean {
        val token = raw.trim()
        if (!TOKEN_REGEX.matches(token)) return false
        vault.moodleWsToken = token
        return true
    }

    private fun tryDirectToken(account: String, password: String): String? {
        if (account.isBlank() || password.isBlank()) return null
        return runCatching {
            val body = postForm(
                "$MOODLE_BASE/login/token.php",
                listOf(
                    "username" to account,
                    "password" to password,
                    "service" to MOODLE_SERVICE
                )
            )
            val obj = Json { ignoreUnknownKeys = true }
                .parseToJsonElement(body)
                .jsonObject
            obj["token"]?.jsonPrimitive?.contentOrNull
                ?.trim()
                ?.takeIf { TOKEN_REGEX.matches(it) }
        }.getOrNull()
    }

    private fun resetTokenThroughConfirm(resetUrl: String): String {
        var pageHtml = get(resetUrl)

        if (TOKEN_REGEX.find(Jsoup.parse(pageHtml, resetUrl).text()) == null) {
            val confirmDoc = Jsoup.parse(pageHtml, resetUrl)
            val confirmForm = confirmDoc.select("form").firstOrNull { form ->
                form.select("input[name=confirm]").isNotEmpty() ||
                    form.select("input[name=sesskey]").isNotEmpty() ||
                    form.text().contains("重置") ||
                    form.text().contains("继续", ignoreCase = true) ||
                    form.text().contains("确定")
            }

            pageHtml = if (confirmForm != null) {
                val action = confirmForm.absUrl("action").ifBlank { resetUrl }
                val fields = confirmForm.select("input[name]").map {
                    it.attr("name") to it.attr("value")
                }
                if (confirmForm.attr("method").equals("get", ignoreCase = true)) {
                    val query = fields.joinToString("&") { (name, value) ->
                        "${encode(name)}=${encode(value)}"
                    }
                    val separator = if (action.contains("?")) "&" else "?"
                    get("$action$separator$query")
                } else {
                    postForm(action, fields)
                }
            } else {
                val confirmLink = confirmDoc
                    .select("a.btn-primary, a[href*=confirm=1]")
                    .firstOrNull()
                    ?.absUrl("href")
                if (confirmLink.isNullOrBlank()) pageHtml else get(confirmLink)
            }
        }

        val finalDoc = Jsoup.parse(pageHtml)
        val clipboard = finalDoc.selectFirst("#copytoclipboardtoken")
        val fromSelector = clipboard?.text()?.trim()?.takeIf { TOKEN_REGEX.matches(it) }
        return fromSelector
            ?: clipboard?.text()?.let { TOKEN_REGEX.find(it)?.value }
            ?: TOKEN_REGEX.find(finalDoc.text())?.value
            ?: error("重置后未能从 #copytoclipboardtoken 提取到 32 位密钥")
    }

    private fun postForm(url: String, fields: List<Pair<String, String>>): String {
        val builder = FormBody.Builder()
        fields.forEach { (name, value) -> builder.add(name, value) }
        return post(url, builder.build())
    }

    private fun encode(value: String): String = URLEncoder.encode(value, "UTF-8")

    private fun ensureMoodleSession() {
        val first = get(MOODLE_SSO_ENTRY)
        if (looksLikeLoginPage(first)) {
            error("统一认证会话已失效，请重新登录")
        }
        if (first.contains("gotoApp")) {
            val target = extractGotoAppUrl(first, MOODLE_SSO_ENTRY)
            get(target)
        }
    }

    private fun get(url: String): String =
        execute(authClient, Request.Builder().url(url).get().build())

    private fun post(url: String, body: RequestBody): String =
        execute(
            authClient,
            Request.Builder()
                .url(url)
                .post(body)
                .header("Origin", MOODLE_BASE)
                .header("Referer", url)
                .build()
        )

    private fun execute(client: OkHttpClient, request: Request): String =
        client.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("请求失败 HTTP ${response.code}")
            response.body?.string().orEmpty()
        }

    private fun looksLikeLoginPage(html: String): Boolean =
        html.contains("login_slogin") ||
            html.contains("/AccountService/user/login.html") ||
            html.contains("name=\"account\"") ||
            html.contains("name='account'")

    /**
     * 从授权确认页的 gotoApp() 函数体中提取真实跳转地址。
     */
    private fun extractGotoAppUrl(html: String, fallback: String): String {
        val body = Regex("""function\s+gotoApp\s*\([^)]*\)\s*\{([\s\S]*?)\}""")
            .find(html)?.groupValues?.get(1)

        val source = body ?: html
        val candidates = listOf(
            Regex("""location(?:\.href)?\s*=\s*["']([^"']+)["']"""),
            Regex("""["']((?:https?:)?//[^"']+|[A-Za-z0-9_./?=&%-]+\?[^"']+)["']"""),
            Regex("""["'](/[^"']+)["']""")
        )
        val raw = candidates.firstNotNullOfOrNull { regex ->
            regex.find(source)?.groupValues?.get(1)?.takeIf { it.isNotBlank() }
        } ?: return fallback

        return when {
            raw.startsWith("http") -> raw
            raw.startsWith("//") -> "https:$raw"
            raw.startsWith("/") -> "https://sso.scnu.edu.cn$raw"
            else -> "$SSO_BASE/$raw"
        }
    }

    private fun resolve(base: String, href: String): String = when {
        href.startsWith("http") -> href
        href.startsWith("//") -> "https:$href"
        href.startsWith("/") -> "https://moodle.scnu.edu.cn$href"
        else -> "$base/$href"
    }

    /**
     * 检测教务 2 小时会话过期：重定向回登录页 / SSO，或响应体含登录页特征。
     * 命中后持互斥锁静默重登，并透明重放原请求（带标记，只重试一次）。
     */
    private inner class SilentReLoginInterceptor : Interceptor {
        override fun intercept(chain: Interceptor.Chain): Response {
            val request = chain.request()
            val response = chain.proceed(request)

            if (request.header(HEADER_RELOGIN) != null) return response
            if (!vault.hasCredentials()) return response

            val landedUrl = response.request.url.toString()
            var expired = response.code == 401 ||
                landedUrl.contains("login_slogin.html") ||
                landedUrl.contains("AccountService/user/login.html")

            if (!expired) {
                val peek = runCatching { response.peekBody(8192).string() }.getOrNull().orEmpty()
                if (peek.contains("login_slogin") || peek.contains("AccountService/user/login.html")) {
                    expired = true
                }
            }

            if (!expired) return response

            response.close()
            runBlocking { loginJwxtViaSso(vault.studentId, vault.password) }
            return chain.proceed(request.newBuilder().header(HEADER_RELOGIN, "1").build())
        }
    }
}
