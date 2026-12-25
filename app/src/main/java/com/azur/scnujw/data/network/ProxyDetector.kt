package com.azur.scnujw.data.network

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import java.net.NetworkInterface

/**
 * 检测设备是否开启了系统 HTTP 代理或 VPN（含 Clash / v2ray / Sing-box 等透明代理），
 * 用于校园网直连同步失败时给出「请关闭代理后重试」的弹窗提示。
 */
object ProxyDetector {

    private val vpnInterfacePrefixes = listOf("tun", "ppp", "wg", "utun")

    private val businessErrorKeywords = listOf(
        "密码",
        "账号",
        "验证码",
        "未开放",
        "无权限",
        "无权访问",
        "已关闭",
        "未绑定",
        "密钥格式无效",
        "未查询到",
        "暂未开放",
        "已提交",
        "不能为空"
    )

    fun isProxyOrVpnActive(context: Context): Boolean {
        if (hasJvmHttpProxy()) return true
        if (hasSystemProxyOrVpn(context)) return true
        return hasActiveVpnInterface()
    }

    /** 区分业务拒绝（密码错、未开放等）与可能受代理影响的网络/网关失败。 */
    fun isBusinessError(reason: String?): Boolean {
        val text = reason?.trim().orEmpty()
        if (text.isEmpty()) return false
        return businessErrorKeywords.any { text.contains(it, ignoreCase = true) }
    }

    internal fun hasJvmHttpProxy(
        httpHost: String? = System.getProperty("http.proxyHost"),
        httpsHost: String? = System.getProperty("https.proxyHost")
    ): Boolean = !httpHost.isNullOrBlank() || !httpsHost.isNullOrBlank()

    private fun hasSystemProxyOrVpn(context: Context): Boolean {
        val cm = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
            ?: return false
        return runCatching {
            val defaultProxy = cm.defaultProxy
            if (defaultProxy != null) {
                val hasHost = !defaultProxy.host.isNullOrBlank() && defaultProxy.port > 0
                val hasPac = defaultProxy.pacFileUrl != null && defaultProxy.pacFileUrl.toString().isNotBlank()
                if (hasHost || hasPac) return@runCatching true
            }
            val active = cm.activeNetwork
            val activeCaps = active?.let { cm.getNetworkCapabilities(it) }
            if (activeCaps?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true) {
                return@runCatching true
            }
            @Suppress("DEPRECATION")
            cm.allNetworks.any { network ->
                cm.getNetworkCapabilities(network)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
            }
        }.getOrDefault(false)
    }

    private fun hasActiveVpnInterface(): Boolean = runCatching {
        val interfaces = NetworkInterface.getNetworkInterfaces() ?: return@runCatching false
        while (interfaces.hasMoreElements()) {
            val iface = interfaces.nextElement()
            if (!iface.isUp || iface.isLoopback) continue
            val name = iface.name?.lowercase().orEmpty()
            if (vpnInterfacePrefixes.any { name.startsWith(it) }) return@runCatching true
        }
        false
    }.getOrDefault(false)
}
