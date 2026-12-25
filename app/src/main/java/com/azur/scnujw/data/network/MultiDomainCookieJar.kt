package com.azur.scnujw.data.network

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.ConcurrentHashMap

/**
 * 多域持久化 CookieJar：同时维护 sso / jwxt / moodle 三域会话。
 * - saveFromResponse 与 restore 统一按去除前导点并小写的 domain 归桶，避免域名 Cookie 恢复后键不匹配。
 * - 持久化采用 1 秒防抖合并写入 IO 线程，避免每跳重定向都触发全量加密落盘。
 */
class MultiDomainCookieJar(
    private val snapshotReader: () -> String,
    private val snapshotWriter: (String) -> Unit,
    private val debounceMs: Long = 1000L
) : CookieJar {

    constructor(vault: SecureVault?) : this(
        snapshotReader = { vault?.cookieSnapshot.orEmpty() },
        snapshotWriter = { serialized -> vault?.cookieSnapshot = serialized }
    )

    private val store = ConcurrentHashMap<String, MutableList<Cookie>>()
    private val lock = Any()
    private val persistScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var persistJob: Job? = null
    @Volatile private var dirty = false

    init {
        restore()
    }

    override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
        if (cookies.isEmpty()) return
        val now = System.currentTimeMillis()
        synchronized(lock) {
            cookies.forEach { incoming ->
                val key = normalizeDomain(incoming.domain.ifBlank { url.host })
                val list = store.getOrPut(key) { mutableListOf() }
                list.removeAll { it.name == incoming.name && it.path == incoming.path && normalizeDomain(it.domain) == key }
                if (incoming.expiresAt > now) list.add(incoming)
            }
            schedulePersistLocked()
        }
    }

    override fun loadForRequest(url: HttpUrl): List<Cookie> {
        val now = System.currentTimeMillis()
        val host = normalizeDomain(url.host)
        val result = mutableListOf<Cookie>()
        synchronized(lock) {
            var pruned = false
            store.forEach { (domain, cookies) ->
                if (host == domain || host.endsWith(".$domain")) {
                    if (cookies.removeAll { it.expiresAt <= now }) pruned = true
                    result.addAll(cookies.filter { it.matches(url) })
                }
            }
            if (pruned) schedulePersistLocked()
        }
        return result
    }

    fun cookiesFor(host: String): List<Cookie> {
        val normalized = normalizeDomain(host)
        return synchronized(lock) {
            buildList {
                store.forEach { (domain, cookies) ->
                    if (normalized == domain || normalized.endsWith(".$domain")) {
                        addAll(cookies)
                    }
                }
            }
        }
    }

    fun hasSession(host: String): Boolean {
        val now = System.currentTimeMillis()
        return cookiesFor(host).any { it.expiresAt > now }
    }

    fun cookiesForHosts(vararg hosts: String): Map<String, List<Cookie>> {
        val now = System.currentTimeMillis()
        return hosts.associateWith { host -> cookiesFor(host).filter { it.expiresAt > now } }
    }

    fun webViewCookies(host: String): List<String> =
        cookiesForHosts(host)[host].orEmpty().map { it.toString() }

    /** 立即把内存中的 Cookie 变更刷新到加密仓（退出/登录完成等关键节点调用）。 */
    fun flush() {
        val serialized = synchronized(lock) {
            persistJob?.cancel()
            persistJob = null
            if (!dirty) return
            dirty = false
            serializeLocked()
        }
        snapshotWriter(serialized)
    }

    fun clear() {
        synchronized(lock) {
            persistJob?.cancel()
            persistJob = null
            dirty = false
            store.clear()
        }
        snapshotWriter("")
    }

    private fun schedulePersistLocked() {
        dirty = true
        if (debounceMs <= 0L) {
            val serialized = serializeLocked()
            dirty = false
            snapshotWriter(serialized)
            return
        }
        persistJob?.cancel()
        persistJob = persistScope.launch {
            delay(debounceMs)
            val serialized = synchronized(lock) {
                if (!dirty) return@launch
                dirty = false
                serializeLocked()
            }
            snapshotWriter(serialized)
        }
    }

    private fun serializeLocked(): String {
        val array = JSONArray()
        store.values.flatten().forEach { cookie ->
            array.put(JSONObject().apply {
                put("n", cookie.name)
                put("v", cookie.value)
                put("e", cookie.expiresAt)
                put("d", normalizeDomain(cookie.domain))
                put("p", cookie.path)
                put("h", cookie.hostOnly)
                put("s", cookie.secure)
                put("o", cookie.httpOnly)
            })
        }
        return array.toString()
    }

    private fun restore() {
        val raw = snapshotReader()
        if (raw.isBlank()) return
        val now = System.currentTimeMillis()
        runCatching {
            val array = JSONArray(raw)
            synchronized(lock) {
                store.clear()
                for (i in 0 until array.length()) {
                    val obj = array.getJSONObject(i)
                    val expires = obj.getLong("e")
                    if (expires <= now) continue
                    val domain = normalizeDomain(obj.getString("d"))
                    val builder = Cookie.Builder()
                        .name(obj.getString("n"))
                        .value(obj.getString("v"))
                        .expiresAt(expires)
                        .path(obj.optString("p", "/"))
                    if (obj.optBoolean("h", false)) builder.hostOnlyDomain(domain) else builder.domain(domain)
                    if (obj.optBoolean("s", false)) builder.secure()
                    if (obj.optBoolean("o", false)) builder.httpOnly()
                    val cookie = builder.build()
                    val key = normalizeDomain(cookie.domain)
                    val list = store.getOrPut(key) { mutableListOf() }
                    list.removeAll { it.name == cookie.name && it.path == cookie.path }
                    list.add(cookie)
                }
            }
        }
    }

    companion object {
        fun normalizeDomain(domain: String): String =
            domain.trim().removePrefix(".").lowercase()
    }
}
