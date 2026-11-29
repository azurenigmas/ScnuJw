package com.azur.scnujw.data.network

import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.ConcurrentHashMap

/**
 * 多域持久化 CookieJar：同时维护 sso / jwxt / moodle 三域会话，
 * 每次变更同步序列化进加密仓，进程重启后恢复。
 */
class MultiDomainCookieJar(private val vault: SecureVault?) : CookieJar {

    private val store = ConcurrentHashMap<String, MutableList<Cookie>>()
    private val lock = Any()

    init {
        restore()
    }

    override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
        if (cookies.isEmpty()) return
        val now = System.currentTimeMillis()
        synchronized(lock) {
            val list = store.getOrPut(url.host) { mutableListOf() }
            cookies.forEach { incoming ->
                list.removeAll { it.name == incoming.name && it.path == incoming.path }
                if (incoming.expiresAt > now) list.add(incoming)
            }
            persistLocked()
        }
    }

    override fun loadForRequest(url: HttpUrl): List<Cookie> {
        val now = System.currentTimeMillis()
        val result = mutableListOf<Cookie>()
        synchronized(lock) {
            store.forEach { (domain, cookies) ->
                if (url.host == domain || url.host.endsWith(".$domain")) {
                    cookies.removeAll { it.expiresAt <= now }
                    result.addAll(cookies.filter { it.matches(url) })
                }
            }
        }
        return result
    }

    fun cookiesFor(host: String): List<Cookie> = synchronized(lock) {
        store[host]?.toList() ?: emptyList()
    }

    fun hasSession(host: String): Boolean = cookiesFor(host).isNotEmpty()

    /** 多个 host 的未过期 Cookie，按 host 分组。 */
    fun cookiesForHosts(vararg hosts: String): Map<String, List<Cookie>> {
        val now = System.currentTimeMillis()
        return hosts.associateWith { host -> cookiesFor(host).filter { it.expiresAt > now } }
    }

    /**
     * 写入 android.webkit.CookieManager 用的 Set-Cookie 串。
     * 用 OkHttp 自带的 Cookie.toString()：expires 为 HTTP 日期格式，带 domain / path / secure / httponly。
     */
    fun webViewCookies(host: String): List<String> =
        cookiesForHosts(host)[host].orEmpty().map { it.toString() }

    fun clear() {
        synchronized(lock) {
            store.clear()
            vault?.cookieSnapshot = ""
        }
    }

    private fun persistLocked() {
        val target = vault ?: return
        val array = JSONArray()
        store.values.flatten().forEach { cookie ->
            array.put(JSONObject().apply {
                put("n", cookie.name)
                put("v", cookie.value)
                put("e", cookie.expiresAt)
                put("d", cookie.domain)
                put("p", cookie.path)
                put("h", cookie.hostOnly)
                put("s", cookie.secure)
                put("o", cookie.httpOnly)
            })
        }
        target.cookieSnapshot = array.toString()
    }

    private fun restore() {
        val raw = vault?.cookieSnapshot.orEmpty()
        if (raw.isBlank()) return
        runCatching {
            val array = JSONArray(raw)
            for (i in 0 until array.length()) {
                val obj = array.getJSONObject(i)
                val builder = Cookie.Builder()
                    .name(obj.getString("n"))
                    .value(obj.getString("v"))
                    .expiresAt(obj.getLong("e"))
                    .path(obj.optString("p", "/"))
                val domain = obj.getString("d")
                if (obj.optBoolean("h", false)) builder.hostOnlyDomain(domain) else builder.domain(domain)
                if (obj.optBoolean("s", false)) builder.secure()
                if (obj.optBoolean("o", false)) builder.httpOnly()
                val cookie = builder.build()
                store.getOrPut(cookie.domain) { mutableListOf() }.add(cookie)
            }
        }
    }
}
