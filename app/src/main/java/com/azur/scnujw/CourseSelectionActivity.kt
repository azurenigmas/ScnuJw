package com.azur.scnujw

import android.annotation.SuppressLint
import android.os.Bundle
import android.webkit.CookieManager
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.viewinterop.AndroidView
import com.azur.scnujw.data.network.AuthSessionManager

/**
 * 选课直通车：把 App 内已登录的教务会话 Cookie 同步进系统 WebView，
 * 只在用户主动点击时打开，不做任何自动抢课。
 */
class CourseSelectionActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        val session = (application as ScnuApplication).container.session
        syncCookies(session)

        setContent {
            SelectionWebView(initialUrl = INITIAL_URL)
        }
    }

    private fun syncCookies(session: AuthSessionManager) {
        val manager = CookieManager.getInstance()
        manager.setAcceptCookie(true)
        session.cookieJar.cookiesFor("jwxt.scnu.edu.cn").forEach { cookie ->
            val value = "${cookie.name}=${cookie.value}; Path=${cookie.path}; " +
                (if (cookie.secure) "Secure; " else "") + "Expires=${cookie.expiresAt}"
            manager.setCookie("https://jwxt.scnu.edu.cn/", value)
        }
        session.cookieJar.cookiesFor("sso.scnu.edu.cn").forEach { cookie ->
            val value = "${cookie.name}=${cookie.value}; Path=${cookie.path}; " +
                (if (cookie.secure) "Secure; " else "") + "Expires=${cookie.expiresAt}"
            manager.setCookie("https://sso.scnu.edu.cn/", value)
        }
    }

    companion object {
        const val INITIAL_URL = "https://jwxt.scnu.edu.cn/xtgl/index_initMenu.html"
    }
}

@SuppressLint("SetJavaScriptEnabled")
@Composable
private fun SelectionWebView(initialUrl: String) {
    var loadError by remember { mutableStateOf<String?>(null) }

    Box(modifier = Modifier.fillMaxSize().background(Color.White)) {
        AndroidView(
            modifier = Modifier.fillMaxSize(),
            factory = { context ->
                WebView(context).apply {
                    settings.javaScriptEnabled = true
                    settings.domStorageEnabled = true
                    settings.useWideViewPort = true
                    settings.loadWithOverviewMode = true
                    settings.mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
                    CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
                    webViewClient = object : WebViewClient() {
                        override fun onReceivedError(
                            view: WebView,
                            request: android.webkit.WebResourceRequest,
                            error: android.webkit.WebResourceError
                        ) {
                            if (request.isForMainFrame) {
                                loadError = "页面加载失败，请检查网络或重新登录"
                            }
                        }
                    }
                    loadUrl(initialUrl)
                }
            }
        )
        loadError?.let {
            Text(text = it, modifier = Modifier.fillMaxSize().background(Color.White))
        }
    }
}
