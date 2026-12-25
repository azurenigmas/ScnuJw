package com.azur.scnujw

import com.azur.scnujw.data.network.MultiDomainCookieJar
import okhttp3.Cookie
import okhttp3.HttpUrl.Companion.toHttpUrl
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MultiDomainCookieJarTest {

    @Test
    fun hostOnlyAndWildcardDomainCookiesSurviveRestore() {
        var persisted = ""
        val future = System.currentTimeMillis() + 3_600_000L

        val writerJar = MultiDomainCookieJar(
            snapshotReader = { persisted },
            snapshotWriter = { persisted = it },
            debounceMs = 0L
        )

        val jwxtUrl = "https://jwxt.scnu.edu.cn/kbcx/".toHttpUrl()
        val ssoUrl = "https://sso.scnu.edu.cn/AccountService/".toHttpUrl()
        val moodleUrl = "https://moodle.scnu.edu.cn/".toHttpUrl()

        val hostOnlyCookie = Cookie.Builder()
            .name("JSESSIONID")
            .value("abc123")
            .hostOnlyDomain("jwxt.scnu.edu.cn")
            .path("/")
            .expiresAt(future)
            .secure()
            .httpOnly()
            .build()

        val domainCookie = Cookie.Builder()
            .name("SCNU_SSO")
            .value("xyz789")
            .domain("scnu.edu.cn")
            .path("/")
            .expiresAt(future)
            .secure()
            .build()

        writerJar.saveFromResponse(jwxtUrl, listOf(hostOnlyCookie))
        writerJar.saveFromResponse(ssoUrl, listOf(domainCookie))

        assertTrue(persisted.isNotBlank())

        // Simulate process restart with a fresh jar reading the serialized snapshot
        val restoredJar = MultiDomainCookieJar(
            snapshotReader = { persisted },
            snapshotWriter = { persisted = it },
            debounceMs = 0L
        )

        val jwxtCookies = restoredJar.loadForRequest(jwxtUrl)
        assertTrue(jwxtCookies.any { it.name == "JSESSIONID" && it.value == "abc123" })
        assertTrue(jwxtCookies.any { it.name == "SCNU_SSO" && it.value == "xyz789" })

        val moodleCookies = restoredJar.loadForRequest(moodleUrl)
        assertTrue(moodleCookies.any { it.name == "SCNU_SSO" && it.value == "xyz789" })
        assertFalse(moodleCookies.any { it.name == "JSESSIONID" })

        assertTrue(restoredJar.hasSession("jwxt.scnu.edu.cn"))
        assertEquals(1, restoredJar.cookiesFor("sso.scnu.edu.cn").size)
    }

    @Test
    fun clearRemovesPersistedSnapshot() {
        var persisted = ""
        val future = System.currentTimeMillis() + 3_600_000L
        val jar = MultiDomainCookieJar(
            snapshotReader = { persisted },
            snapshotWriter = { persisted = it },
            debounceMs = 0L
        )
        val url = "https://jwxt.scnu.edu.cn/".toHttpUrl()
        val cookie = Cookie.Builder()
            .name("JSESSIONID")
            .value("to-clear")
            .hostOnlyDomain("jwxt.scnu.edu.cn")
            .path("/")
            .expiresAt(future)
            .build()
        jar.saveFromResponse(url, listOf(cookie))
        assertTrue(jar.hasSession("jwxt.scnu.edu.cn"))

        jar.clear()
        assertFalse(jar.hasSession("jwxt.scnu.edu.cn"))
        assertEquals("", persisted)
    }
}
