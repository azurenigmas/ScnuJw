package com.azur.scnujw.data.network

/**
 * 日志脱敏：学号、姓名、URL 中的 token / code / ticket 参数、JWT 串一律屏蔽。
 * 校务行（certificate.scnu.edu.cn）的申请记录路由带明文 JWT，该域整体不允许记录。
 */
object LogRedactor {

    const val CERTIFICATE_HOST = "certificate.scnu.edu.cn"

    private const val MASK = "***"

    private val QUERY_SECRET = Regex(
        """([?&](?:token|code|ticket|wstoken|access_token|password)=)[^&#\s"']+""",
        RegexOption.IGNORE_CASE
    )
    private val JWT = Regex("""eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}""")

    /** 该 URL 是否禁止进入任何日志或落盘文件。 */
    fun isBlocked(url: String): Boolean = url.contains(CERTIFICATE_HOST, ignoreCase = true)

    fun redact(text: String, secrets: Collection<String> = emptyList()): String {
        var out = text
        secrets.filter { it.length >= 2 }.forEach { out = out.replace(it, MASK) }
        out = QUERY_SECRET.replace(out) { it.groupValues[1] + MASK }
        out = JWT.replace(out, MASK)
        return out
    }
}
