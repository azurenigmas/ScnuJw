package com.azur.scnujw

import android.annotation.SuppressLint
import android.app.DownloadManager
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.MediaStore
import android.util.Base64
import android.webkit.CookieManager
import android.webkit.JavascriptInterface
import android.webkit.URLUtil
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.EnterTransition
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.lifecycle.lifecycleScope
import com.azur.scnujw.data.network.AuthSessionManager
import com.azur.scnujw.ui.components.DetailTopBar
import com.azur.scnujw.ui.components.RoundIconButton
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuTheme
import com.azur.scnujw.ui.theme.ScnuType
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import java.io.File
import kotlin.coroutines.resume

/**
 * 通用 SSO 免登 WebView 桥：承载电子证明（校务行）与学生评价等低频官方页面。
 *
 * - 打开前确认会话：SSO 授权入口先在原生侧确认统一认证会话有效（失效则用已存账号重登）；教务页面确认教务会话。
 * - 以 App 的 CookieJar 为准：先清掉 WebView 里残留的旧 Cookie，再写入 sso / jwxt / certificate 三域。
 * - 落在 SSO 授权确认页时一次性注入 gotoApp()；仍落到 SSO 登录页时原生重登一次并重新打开。
 * - 登录跳转（SSO 页、回调页）期间页面被同色遮罩盖住，落地后遮罩下滑让出页面，不出现白屏闪烁。
 * - 普通下载交给系统 DownloadManager（带 Cookie 与 UA）；blob: 链接经 JS 转 Base64 回传后写入「下载」目录。
 * - 不记录任何导航 URL：校务行申请记录路由带明文 JWT。
 * - 本页只承载官方页面，评价的保存 / 提交由用户在官方页面上自行完成。
 */
class SsoBridgeActivity : ComponentActivity() {

    /** 最近一次主框架页面的 host：JS 桥只接受学校域名下页面的回传。 */
    @Volatile private var currentHost: String = ""

    private lateinit var session: AuthSessionManager

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        @Suppress("DEPRECATION")
        overridePendingTransition(R.anim.sso_enter, R.anim.sso_hold)

        val url = intent.getStringExtra(EXTRA_URL).orEmpty()
        val title = intent.getStringExtra(EXTRA_TITLE).orEmpty()
        val autoGotoApp = intent.getBooleanExtra(EXTRA_AUTO_GOTO_APP, false)
        session = (application as ScnuApplication).container.session

        setContent {
            ScnuTheme {
                var ready by remember { mutableStateOf(false) }
                LaunchedEffect(Unit) {
                    // 会话确认失败也继续打开：官方页面会自己引导登录
                    ensureSession(url)
                    syncCookies()
                    ready = true
                }
                BridgeScreen(
                    title = title,
                    url = url,
                    ready = ready,
                    autoGotoApp = autoGotoApp,
                    onClose = { finish() }
                )
            }
        }
    }

    override fun finish() {
        setResult(RESULT_OK)
        super.finish()
        @Suppress("DEPRECATION")
        overridePendingTransition(R.anim.sso_hold, R.anim.sso_exit)
    }

    /** SSO 授权入口：确认统一认证会话；教务页面：确认教务会话（拦截器负责静默重登）。 */
    private suspend fun ensureSession(url: String) {
        if (Uri.parse(url).host == SSO_HOST) session.ensureSsoSession(url) else session.ensureJwxtSessionAlive()
    }

    /** 以 App 的 CookieJar 为准：清掉 WebView 残留（上次停在登录页会留下未登录的会话 Cookie），再整体写入。 */
    private suspend fun syncCookies() {
        val manager = CookieManager.getInstance()
        manager.setAcceptCookie(true)
        suspendCancellableCoroutine { cont ->
            manager.removeAllCookies { if (cont.isActive) cont.resume(Unit) }
        }
        BRIDGE_HOSTS.forEach { host ->
            session.cookieJar.webViewCookies(host).forEach { cookie ->
                manager.setCookie("https://$host/", cookie)
            }
        }
        manager.flush()
    }

    @SuppressLint("SetJavaScriptEnabled")
    @Composable
    private fun BridgeScreen(
        title: String,
        url: String,
        ready: Boolean,
        autoGotoApp: Boolean,
        onClose: () -> Unit
    ) {
        val scope = rememberCoroutineScope()
        var webView by remember { mutableStateOf<WebView?>(null) }
        var canGoBack by remember { mutableStateOf(false) }
        var loadError by remember { mutableStateOf<String?>(null) }
        var progressTarget by remember { mutableFloatStateOf(0f) }
        var loading by remember { mutableStateOf(true) }
        // 页面落地前一直盖着遮罩：SSO 登录页、确认页、回调页都不露出来
        var revealed by remember { mutableStateOf(false) }
        val progress = remember { Animatable(0f) }
        LaunchedEffect(progressTarget) {
            if (progressTarget < progress.value) progress.snapTo(progressTarget)
            else progress.animateTo(progressTarget, AppMotion.rail())
        }
        // 兜底：跳转链异常停住时 20 秒后让出页面，交给用户在官方页面上处理
        LaunchedEffect(ready) {
            if (ready) {
                delay(20_000)
                revealed = true
            }
        }

        BackHandler(enabled = canGoBack) { webView?.goBack() }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .background(ColorTokens.CanvasBg)
        ) {
            Box(modifier = Modifier.statusBarsPadding()) {
                DetailTopBar(
                    title = title,
                    onBack = { if (webView?.canGoBack() == true) webView?.goBack() else onClose() },
                    trailing = { RoundIconButton(glyph = Glyph.CLOSE, label = "关闭", onClick = onClose) }
                )
            }
            // 2dp 进度线：跟随页面加载进度弹簧推进；加载完成后高度收起（不淡出）。
            // 证明预览生成需 20–30 秒，只显示进度，不判超时
            val lineHeight by animateDpAsState(
                targetValue = if (loading || !ready) 2.dp else 0.dp,
                animationSpec = AppMotion.microFeedback(),
                label = "bridgeProgress"
            )
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(lineHeight)
                    .background(ColorTokens.GlassControl)
                    .drawBehind {
                        drawRect(
                            color = ColorTokens.TextPrimary,
                            size = Size(size.width * progress.value.coerceAtLeast(0.04f), size.height)
                        )
                    }
            )

            Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                if (ready) {
                    AndroidView(
                        modifier = Modifier.fillMaxSize(),
                        factory = { context ->
                            WebView(context).apply {
                                // 与画布同色，页面首帧绘制前不露出纯白
                                setBackgroundColor(ColorTokens.CanvasBg.toArgb())
                                settings.javaScriptEnabled = true
                                settings.domStorageEnabled = true
                                settings.useWideViewPort = true
                                settings.loadWithOverviewMode = true
                                settings.mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                                CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
                                addJavascriptInterface(BlobBridge(context.applicationContext), BLOB_BRIDGE)

                                var gotoAppInjected = false
                                var reloginTried = false
                                webViewClient = object : WebViewClient() {
                                    override fun onPageStarted(view: WebView, pageUrl: String?, favicon: android.graphics.Bitmap?) {
                                        currentHost = Uri.parse(pageUrl.orEmpty()).host.orEmpty()
                                        loading = true
                                        loadError = null
                                    }

                                    override fun onPageFinished(view: WebView, pageUrl: String?) {
                                        loading = false
                                        canGoBack = view.canGoBack()
                                        CookieManager.getInstance().flush()
                                        val uri = Uri.parse(pageUrl.orEmpty())
                                        val onSso = uri.host == SSO_HOST
                                        // SSO 登录页、各应用的 /user/login 回调页都属于跳转链
                                        val onLoginPath = uri.path.orEmpty().contains("/user/login")
                                        when {
                                            onSso && onLoginPath -> {
                                                if (!reloginTried) {
                                                    // WebView 仍被要求登录：原生重登一次，重写 Cookie 后重新打开
                                                    reloginTried = true
                                                    scope.launch {
                                                        session.ensureSsoSession(url)
                                                        syncCookies()
                                                        view.loadUrl(url)
                                                    }
                                                } else {
                                                    revealed = true
                                                }
                                            }
                                            onSso && autoGotoApp && !gotoAppInjected &&
                                                uri.path.orEmpty().contains("/openapi/auth") -> {
                                                gotoAppInjected = true
                                                view.evaluateJavascript(
                                                    "if (typeof gotoApp === 'function') { gotoApp(); }",
                                                    null
                                                )
                                            }
                                            !onSso && !onLoginPath -> revealed = true
                                        }
                                    }

                                    override fun doUpdateVisitedHistory(view: WebView, pageUrl: String?, isReload: Boolean) {
                                        canGoBack = view.canGoBack()
                                    }

                                    override fun onReceivedError(
                                        view: WebView,
                                        request: WebResourceRequest,
                                        error: WebResourceError
                                    ) {
                                        if (request.isForMainFrame) {
                                            loading = false
                                            revealed = true
                                            loadError = "页面加载失败，请检查网络后重试"
                                        }
                                    }
                                }
                                webChromeClient = object : WebChromeClient() {
                                    override fun onProgressChanged(view: WebView, newProgress: Int) {
                                        progressTarget = newProgress / 100f
                                    }
                                }
                                setDownloadListener { downloadUrl, userAgent, disposition, mime, _ ->
                                    handleDownload(this, downloadUrl, userAgent, disposition, mime)
                                }
                                loadUrl(url)
                                webView = this
                            }
                        }
                    )
                }

                // 跳转链遮罩：首帧即显示（无入场动画），页面落地后整体下滑让出，不淡出。
                // 外层是 Column，写全名调用非作用域版本，避免解析成 ColumnScope.AnimatedVisibility
                androidx.compose.animation.AnimatedVisibility(
                    visible = !revealed,
                    enter = EnterTransition.None,
                    exit = slideOutVertically(AppMotion.spatialTransition()) { it },
                    modifier = Modifier.fillMaxSize()
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(ColorTokens.CanvasBg),
                        contentAlignment = Alignment.TopCenter
                    ) {
                        Text(
                            text = "正在打开$title",
                            style = ScnuType.Subhead,
                            modifier = Modifier.padding(top = 160.dp)
                        )
                    }
                }

                loadError?.let { message ->
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .background(ColorTokens.CanvasBg),
                        contentAlignment = Alignment.TopCenter
                    ) {
                        Text(text = message, style = ScnuType.Subhead, modifier = Modifier.padding(top = 160.dp))
                    }
                }
            }
        }
    }

    private fun handleDownload(
        view: WebView,
        downloadUrl: String,
        userAgent: String?,
        disposition: String?,
        mime: String?
    ) {
        val fileName = URLUtil.guessFileName(downloadUrl, disposition, mime)
        if (downloadUrl.startsWith("blob:")) {
            // blob 只在当前页面上下文有效：在页面内读出内容，转 Base64 交回原生侧落盘
            val script = """
                (function() {
                  fetch(${jsString(downloadUrl)}).then(function(r) { return r.blob(); }).then(function(b) {
                    var reader = new FileReader();
                    reader.onloadend = function() {
                      $BLOB_BRIDGE.save(String(reader.result), ${jsString(fileName)}, b.type || ${jsString(mime.orEmpty())});
                    };
                    reader.readAsDataURL(b);
                  });
                })();
            """.trimIndent()
            view.evaluateJavascript(script, null)
            return
        }
        runCatching {
            val request = DownloadManager.Request(Uri.parse(downloadUrl))
                .setMimeType(mime)
                .setTitle(fileName)
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
            CookieManager.getInstance().getCookie(downloadUrl)?.let { request.addRequestHeader("Cookie", it) }
            userAgent?.let { request.addRequestHeader("User-Agent", it) }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                request.setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, "SCNU/$fileName")
            } else {
                // Android 8–9 写公共目录需要存储权限，不申请，存应用专属下载目录
                request.setDestinationInExternalFilesDir(this, Environment.DIRECTORY_DOWNLOADS, fileName)
            }
            (getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager).enqueue(request)
        }.onSuccess {
            Toast.makeText(this, "已开始下载，完成后可在通知栏打开", Toast.LENGTH_SHORT).show()
        }.onFailure {
            Toast.makeText(this, "下载失败：${it.message ?: "未知错误"}", Toast.LENGTH_SHORT).show()
        }
    }

    /** blob 下载回传：仅接受学校域名页面；Android 10+ 写 MediaStore.Downloads，低版本写应用专属目录。 */
    private inner class BlobBridge(private val context: Context) {
        @JavascriptInterface
        fun save(dataUrl: String, fileName: String, mime: String) {
            if (!currentHost.endsWith("scnu.edu.cn")) return
            val result = runCatching {
                val base64 = dataUrl.substringAfter("base64,", "")
                require(base64.isNotEmpty()) { "文件内容为空" }
                val bytes = Base64.decode(base64, Base64.DEFAULT)
                val type = mime.ifBlank { "application/octet-stream" }
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    val values = ContentValues().apply {
                        put(MediaStore.Downloads.DISPLAY_NAME, fileName)
                        put(MediaStore.Downloads.MIME_TYPE, type)
                        put(MediaStore.Downloads.RELATIVE_PATH, "${Environment.DIRECTORY_DOWNLOADS}/SCNU")
                    }
                    val uri = context.contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                        ?: error("无法创建下载文件")
                    context.contentResolver.openOutputStream(uri)?.use { it.write(bytes) } ?: error("无法写入下载文件")
                    uri to type
                } else {
                    val dir = context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS) ?: error("存储不可用")
                    val file = File(dir, fileName).apply { writeBytes(bytes) }
                    androidx.core.content.FileProvider.getUriForFile(
                        context, "${context.packageName}.fileprovider", file
                    ) to type
                }
            }
            lifecycleScope.launch {
                result.onSuccess { (uri, type) ->
                    Toast.makeText(context, "已保存到「下载」目录", Toast.LENGTH_SHORT).show()
                    runCatching {
                        startActivity(
                            Intent(Intent.ACTION_VIEW)
                                .setDataAndType(uri, type)
                                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                        )
                    }
                }.onFailure {
                    Toast.makeText(context, "保存失败：${it.message ?: "未知错误"}", Toast.LENGTH_SHORT).show()
                }
            }
        }
    }

    private fun jsString(raw: String): String =
        "'" + raw.replace("\\", "\\\\").replace("'", "\\'").replace("\n", "") + "'"

    companion object {
        private const val EXTRA_URL = "url"
        private const val EXTRA_TITLE = "title"
        private const val EXTRA_AUTO_GOTO_APP = "auto_goto_app"
        private const val BLOB_BRIDGE = "ScnuBlob"
        private const val SSO_HOST = "sso.scnu.edu.cn"

        private val BRIDGE_HOSTS = listOf(SSO_HOST, "jwxt.scnu.edu.cn", "certificate.scnu.edu.cn")

        /** 校务行电子成绩单与电子证明：SSO 授权后落地 certificate.scnu.edu.cn/ec/mall/index。 */
        const val CERTIFICATE_URL =
            "https://sso.scnu.edu.cn/AccountService/openapi/auth.html?client_id=cdb03f1cb65b473e00ec8a5bd8f125eb" +
                "&response_type=code&redirect_url=https%3A%2F%2Fcertificate.scnu.edu.cn%2Fec%2Fuser%2Flogin"

        /** 学生评价官方页面（提交由用户在官方页面完成）。 */
        const val EVALUATION_URL =
            "https://jwxt.scnu.edu.cn/xspjgl/xspj_cxXspjIndex.html?doType=details&gnmkdm=N401605&layout=default"

        fun intent(context: Context, url: String, title: String, autoGotoApp: Boolean = false): Intent =
            Intent(context, SsoBridgeActivity::class.java)
                .putExtra(EXTRA_URL, url)
                .putExtra(EXTRA_TITLE, title)
                .putExtra(EXTRA_AUTO_GOTO_APP, autoGotoApp)
    }
}
