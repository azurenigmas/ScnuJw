package com.azur.scnujw

import com.azur.scnujw.data.network.ProxyDetector
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ProxyDetectorTest {

    @Test
    fun detectsJvmProxyProperties() {
        assertFalse(ProxyDetector.hasJvmHttpProxy(null, null))
        assertFalse(ProxyDetector.hasJvmHttpProxy("", "   "))
        assertTrue(ProxyDetector.hasJvmHttpProxy("127.0.0.1", null))
        assertTrue(ProxyDetector.hasJvmHttpProxy(null, "127.0.0.1"))
    }

    @Test
    fun distinguishesBusinessErrorsFromNetworkFailures() {
        assertTrue(ProxyDetector.isBusinessError("学号或密码错误"))
        assertTrue(ProxyDetector.isBusinessError("教材信息暂未开放"))
        assertTrue(ProxyDetector.isBusinessError("学校未开放学业进度查询"))
        assertFalse(ProxyDetector.isBusinessError("网络异常"))
        assertFalse(ProxyDetector.isBusinessError("connect timed out"))
        assertFalse(ProxyDetector.isBusinessError("HTTP 502 Bad Gateway"))
        assertFalse(ProxyDetector.isBusinessError(null))
    }
}
