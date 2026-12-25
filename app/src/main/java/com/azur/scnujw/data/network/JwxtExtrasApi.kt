package com.azur.scnujw.data.network

import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.AcademicOverview
import com.azur.scnujw.data.local.CurriculumCourse
import com.azur.scnujw.data.local.CurriculumNode
import com.azur.scnujw.data.local.FilteredCourse
import com.azur.scnujw.data.local.JwxtMessage
import com.azur.scnujw.data.local.SecondClassGrade
import com.azur.scnujw.data.local.Textbook
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import okhttp3.FormBody
import okhttp3.OkHttpClient
import okhttp3.Request
import org.jsoup.Jsoup
import java.security.MessageDigest

/** 学业情况一次抓取结果。树为空时 treeError 给出原因，调用方保留旧树。 */
data class AcademicSnapshot(
    val overview: AcademicOverview,
    val nodes: List<CurriculumNode>,
    val courses: List<CurriculumCourse>,
    val treeError: String?
)

/** 教务消息：待阅必有；已阅拉取失败时为 null，调用方保留旧数据。 */
data class MessageBatch(
    val unread: List<JwxtMessage>,
    val read: List<JwxtMessage>?
)

/** 学生评价只读探测结果。 */
data class EvaluationStatus(
    val open: Boolean,
    val pending: Int,
    val saved: Int,
    val submitted: Int
)

/**
 * 教务扩展接口：第二类课成绩、学业情况、待阅消息、选课筛选结果、学生评价统计。
 *
 * - 全部只读：只发查询类请求（文件名含 `_cx`），不触发任何保存 / 提交；评教的保存 / 提交在 [EvaluationApi]。
 * - 键名已按 2026-11-26 首跑快照核对（见各段注释）；debug 包每个接口落一次脱敏快照（DebugDump）。
 */
class JwxtExtrasApi(
    private val session: AuthSessionManager,
    private val jwxt: JwxtApi
) {

    private val json = Json { ignoreUnknownKeys = true; isLenient = true }
    private val base = AuthSessionManager.JWXT_BASE

    private fun secrets(): List<String> = listOf(session.vault.studentId, session.vault.studentName)

    // ---------------------------------------------------------------- 第二类课

    /**
     * 实测字段：kcmc / kch / jxbmc / jsxm / kkbmmc / cj（通过 / 不通过）/ kclbmc / kcgsmc / xnm / xqm / xnmmc / xqmmc。
     * 学时没有独立字段（xf 恒为 0），学时为空时不显示。
     */
    suspend fun fetchSecondClassGrades(): List<SecondClassGrade> = withContext(Dispatchers.IO) {
        val page = "$base/cjcx/cjcx_cxFzskXscj.html?gnmkdm=N305012&layout=default"
        val html = runCatching { get(session.businessClient, page) }.getOrDefault("")
        val endpoints = (
            discoverActions(html).filter { it.contains("cjcx_cx", true) && it.contains("doType=query", true) } +
                "$base/cjcx/cjcx_cxFzskXscj.html?doType=query&gnmkdm=N305012"
            ).distinct()

        var lastError: Throwable? = null
        for (url in endpoints) {
            val result = runCatching {
                val body = post(session.businessClient, url, jqGridForm(listOf("xnm" to "", "xqm" to ""), 200), page)
                DebugDump.once("second_class", url, body, secrets())
                parseSecondClass(extractArray(parseJson(body)))
            }
            if (result.isSuccess) return@withContext result.getOrThrow()
            lastError = result.exceptionOrNull()
        }
        throw lastError ?: IllegalStateException("第二类课成绩查询失败")
    }

    private fun parseSecondClass(array: JsonArray): List<SecondClassGrade> = array.mapNotNull { element ->
        val item = element.objOrNull() ?: return@mapNotNull null
        val name = jwxt.clean(item.text("kcmc", "kcmcDisplay"))
        if (name.isBlank()) return@mapNotNull null
        val yearName = item.text("xnmmc", "xnmc", "xn")
        val semesterName = item.text("xqmmc", "xqmc", "xq")
        val codeYear = item.text("xnm").takeIf { Regex("""\d{4}""").matches(it) }
        val codeSemester = item.text("xqm").takeIf { it == "3" || it == "12" || it == "16" }
        val term = if (codeYear != null && codeSemester != null) Term(codeYear, codeSemester)
        else jwxt.normalizeTerm(yearName, semesterName)
        val code = item.text("kch", "kcdm")
        val className = jwxt.clean(item.text("jxbmc", "jxb"))
        SecondClassGrade(
            id = "${term?.xnm.orEmpty()}|${term?.xqm.orEmpty()}|${code.ifBlank { name }}|$className|$name",
            xnm = term?.xnm.orEmpty(),
            xqm = term?.xqm.orEmpty(),
            termText = listOf(yearName, semesterName).filter { it.isNotBlank() }.joinToString(" "),
            code = code,
            name = name,
            className = className,
            teacher = jwxt.clean(item.text("jsxm", "xm", "jsmc", "rkjs")),
            college = jwxt.clean(item.text("kkbmmc", "kkxy", "kkbm")),
            hours = item.text("xs", "zxs", "xss"),
            score = jwxt.clean(item.text("cj", "zcj", "bfzcj", "cjmc")).ifBlank { "未出" },
            remark = jwxt.clean(item.text("cjbz", "bz", "cjbzmc")),
            category = jwxt.clean(item.text("kclbmc", "kcxzmc", "kclb")),
            belonging = jwxt.clean(item.text("kcgsmc", "kcgs"))
        )
    }.distinctBy { it.id }

    // ---------------------------------------------------------------- 学业情况

    /**
     * 实测结构（2026-11-26）：
     * - 培养方案树不走异步接口，节点直接写在首页内联脚本的 HTML 串里（同一节点按分支重复 2–3 次）：
     *   `<li id='li{ID}' … fxfyqjd_id='{父ID}' xfyqzjdgx='{0 或者 / 1 并且}'>`、
     *   `xfyqjd_id='{ID}' jdkcsx='{1 计划课程}' leaf='' sfmjd='{1 末节点}'`、
     *   `<p class='title1' id='p{ID}' yxxf='{获得}' yqzdxf='{要求}' sftg='{1 已满}'>" + "{名称}&nbsp;`。
     * - 末节点的课程由页面脚本（cxXsxyqkIndex.js 的 loadKc）POST 拉取：
     *   jdkcsx=1 → `xsxyqk_cxJxzxjhxfyqKcxx.html`，否则 → `xsxyqk_cxJxzxjhxfyqFKcxx.html`，
     *   参数 xfyqjd_id / xh_id / fromXh_id；返回数组，键名大写（KCH / KCMC / XF / XDZT / MAXCJ / JD …）。
     * 首页约 1MB、服务端计算约 30 秒，全部走 slowClient。
     */
    suspend fun fetchAcademic(): AcademicSnapshot = withContext(Dispatchers.IO) {
        val page = "$base/xsxy/xsxyqk_cxXsxyqkIndex.html?gnmkdm=N105515&layout=default"
        val html = get(session.slowClient, page)
        if (looksLikeLogin(html)) error("教务会话已失效，请重新登录")
        DebugDump.once("academic_index", page, html, secrets())

        val doc = Jsoup.parse(html, page)
        val errorTitle = doc.selectFirst(".error_title")?.text()?.trim().orEmpty()
        if (errorTitle.isNotBlank()) {
            error("教务系统当前未开放学业情况查询（$errorTitle）")
        }
        val xhId = doc.selectFirst("input#xh_id")?.attr("value").orEmpty()

        var treeError: String? = null
        val parsed = parseTreeNodes(html)
        val courses = if (parsed.isEmpty() || xhId.isBlank()) {
            emptyList()
        } else {
            runCatching { fetchLeafCourses(parsed.filter { it.leaf }, xhId, page) }
                .onFailure { treeError = "课程明细未取到：${it.message ?: "网络异常"}" }
                .getOrDefault(emptyList())
        }
        val byNode = courses.groupBy { it.nodeId }
        val nodes = normalizeTree(parsed.map { raw ->
            val list = byNode[raw.id].orEmpty()
            raw.node.copy(
                courseTotal = list.size,
                coursePassed = list.count { it.status == STATUS_PASSED }
            )
        })
        if (nodes.isEmpty()) treeError = "学业接口结构未识别"

        val text = doc.text()
        val (required, earned) = sumTopCredits(nodes)
        AcademicSnapshot(
            overview = AcademicOverview(
                gpa = Regex("""(?:GPA|平均学分绩点)\D{0,8}?(\d+(?:\.\d+)?)""").find(text)?.groupValues?.get(1).orEmpty(),
                plannedCount = count(text, """计划总课程\D{0,4}(\d+)"""),
                passedCount = count(text, """(?<![未外])已?通过\D{0,4}(\d+)"""),
                failedCount = count(text, """(?<!外)未通过\D{0,4}(\d+)"""),
                notTakenCount = count(text, """未修\D{0,4}(\d+)"""),
                inProgressCount = count(text, """在读\D{0,4}(\d+)"""),
                extraPassedCount = count(text, """计划外已?通过\D{0,4}(\d+)"""),
                extraFailedCount = count(text, """计划外未通过\D{0,4}(\d+)"""),
                statTime = Regex("""统计时间\s*[:：]?\s*(\d{4}[-/]\d{1,2}[-/]\d{1,2}(?:\s+\d{1,2}:\d{2}(?::\d{2})?)?)""")
                    .find(text)?.groupValues?.get(1).orEmpty(),
                requiredCredits = required,
                earnedCredits = earned,
                fetchedAt = System.currentTimeMillis()
            ),
            nodes = nodes,
            courses = courses.filter { c -> nodes.any { it.id == c.nodeId } },
            treeError = treeError
        )
    }

    /**
     * 毕业总进度：四大模块（通识 / 大类 / 专业 / 实践）的要求学分与已获学分分别求和；
     * 一个都匹配不到时取全部顶层节点。
     */
    fun sumTopCredits(nodes: List<CurriculumNode>): Pair<Double, Double> {
        val shallow = nodes.filter { it.depth <= 1 }
        val modules = shallow.filter { node -> TOP_MODULES.any { node.name.startsWith(it) } }
            .ifEmpty { nodes.filter { it.parentId.isBlank() } }
        return modules.sumOf { it.requiredCredits.coerceAtLeast(0.0) } to
            modules.sumOf { it.earnedCredits.coerceAtLeast(0.0) }
    }

    private class RawNode(val node: CurriculumNode, val leaf: Boolean, val planCourses: Boolean) {
        val id: String get() = node.id
    }

    private fun parseTreeNodes(html: String): List<RawNode> {
        // 1. 名称与学分：同一节点多次出现，取第一次带 yxxf 的那一处
        val titles = linkedMapOf<String, Triple<String, Double, Double>>()
        val satisfied = mutableMapOf<String, Boolean>()
        Regex("""<p class='title1' id='p([0-9A-Za-z_]+)'\s*(?:yxxf='([0-9.]*)')?\s*yqzdxf='([0-9.]*)'\s*sftg='([^']*)'>(?:"\s*\+\s*")?([^&"<]+)""")
            .findAll(html).forEach { m ->
                val id = m.groupValues[1]
                val earned = m.groupValues[2].toDoubleOrNull()
                val required = m.groupValues[3].toDoubleOrNull() ?: -1.0
                val name = m.groupValues[5].trim()
                val previous = titles[id]
                if (previous == null || (previous.third < 0 && earned != null)) {
                    titles[id] = Triple(name, required, earned ?: -1.0)
                }
                if (m.groupValues[4] == "1") satisfied[id] = true else satisfied.putIfAbsent(id, false)
            }
        // 2. 父节点与逻辑关系
        val parents = mutableMapOf<String, Pair<String, String>>()
        Regex("""<li id='li([0-9A-Za-z_]+)' class='[^']*' fxfyqjd_id='([^']*)'(?: xfyqzjdgx='([^']*)')?""")
            .findAll(html).forEach { m ->
                parents.putIfAbsent(m.groupValues[1], m.groupValues[2] to m.groupValues[3])
            }
        // 3. 末节点与课程来源
        val flags = mutableMapOf<String, Pair<Boolean, Boolean>>()
        Regex("""xfyqjd_id='([0-9A-Za-z_]+)'\s*jdkcsx='([^']*)'\s*leaf='[^']*'\s*sfmjd='([^']*)'""")
            .findAll(html).forEach { m ->
                flags.putIfAbsent(m.groupValues[1], (m.groupValues[3] == "1") to (m.groupValues[2] == "1"))
            }

        return titles.entries.mapIndexed { index, (id, t) ->
            val (name, required, earned) = t
            val (parentId, logicCode) = parents[id] ?: ("" to "")
            val (leaf, plan) = flags[id] ?: (false to true)
            RawNode(
                node = CurriculumNode(
                    id = id,
                    parentId = if (parentId == id) "" else parentId,
                    depth = 0,
                    sortIndex = index,
                    name = jwxt.clean(name),
                    requiredCredits = required,
                    earnedCredits = earned,
                    missingCredits = if (required >= 0) (required - earned.coerceAtLeast(0.0)).coerceAtLeast(0.0) else -1.0,
                    logic = LOGIC[logicCode].orEmpty(),
                    satisfied = satisfied[id] == true || (required > 0 && earned >= required),
                    courseTotal = 0,
                    coursePassed = 0
                ),
                leaf = leaf,
                planCourses = plan
            )
        }
    }

    /** 末节点课程：与页面脚本同一组只读查询接口，4 路并发。 */
    private suspend fun fetchLeafCourses(leaves: List<RawNode>, xhId: String, referer: String): List<CurriculumCourse> =
        coroutineScope {
            var dumped = false
            leaves.chunked(4).flatMap { group ->
                group.map { leaf ->
                    async(Dispatchers.IO) {
                        val endpoint = if (leaf.planCourses) "xsxyqk_cxJxzxjhxfyqKcxx" else "xsxyqk_cxJxzxjhxfyqFKcxx"
                        val url = "$base/xsxy/$endpoint.html"
                        val form = plainForm(listOf("fromXh_id" to "", "xfyqjd_id" to leaf.id, "xh_id" to xhId))
                        runCatching {
                            val body = post(session.slowClient, url, form, referer)
                            if (!dumped) {
                                dumped = true
                                DebugDump.once("academic_courses", url, body, secrets())
                            }
                            parseLeafCourses(parseJson(body), leaf.id)
                        }.getOrDefault(emptyList())
                    }
                }.awaitAll().flatten()
            }
        }

    private fun parseLeafCourses(root: JsonElement, nodeId: String): List<CurriculumCourse> {
        val array = when (root) {
            is JsonArray -> root
            is JsonObject -> root.array("items", "rows", "data") ?: JsonArray(emptyList())
            else -> JsonArray(emptyList())
        }
        return array.mapIndexedNotNull { index, element ->
            val item = element.objOrNull() ?: return@mapIndexedNotNull null
            val name = jwxt.clean(item.text("KCMC", "kcmc"))
            val code = item.text("KCH", "kch")
            if (name.isBlank() && code.isBlank()) return@mapIndexedNotNull null
            val status = STATUS[item.text("XDZT", "xdzt")].orEmpty()
            CurriculumCourse(
                id = "$nodeId|${item.text("KCH_ID", "kch_id").ifBlank { code.ifBlank { name } }}|$index",
                nodeId = nodeId,
                sortIndex = index,
                status = status,
                termText = listOf(item.text("XNMC", "xnmc"), item.text("XQMMC", "xqmmc"))
                    .filter { it.isNotBlank() }
                    .joinToString(" ")
                    .let { if (it.isBlank()) "" else "$it 学期".replace("学期 学期", "学期") },
                code = code,
                name = name.ifBlank { code },
                credit = item.text("XF", "xf"),
                bestScore = jwxt.clean(item.text("MAXCJ", "CJ", "maxcj", "cj")).takeIf { it != "未开放" }.orEmpty(),
                gpa = item.text("JD", "jd"),
                suggestedTerm = listOf(item.text("JYXDXNMC", "JYXDXNM"), item.text("JYXDXQMC"))
                    .filter { it.isNotBlank() }
                    .joinToString(" ")
            )
        }
    }

    /** 去重；父节点不存在的提为顶层；按父链长度计算层级。 */
    private fun normalizeTree(raw: List<CurriculumNode>): List<CurriculumNode> {
        val unique = raw.distinctBy { it.id }
        val ids = unique.map { it.id }.toSet()
        val fixed = unique.map { if (it.parentId.isNotBlank() && it.parentId !in ids) it.copy(parentId = "") else it }
        val parentOf = fixed.associate { it.id to it.parentId }
        return fixed.map { node ->
            var depth = 0
            var cursor = node.parentId
            while (cursor.isNotBlank() && depth < 8) {
                depth++
                cursor = parentOf[cursor].orEmpty()
            }
            node.copy(depth = depth)
        }
    }

    // ---------------------------------------------------------------- 待阅消息

    suspend fun fetchMessages(): MessageBatch = withContext(Dispatchers.IO) {
        val page = "$base/xtgl/index_cxDbsy.html?flag=1"
        val html = runCatching { get(session.businessClient, page) }.getOrDefault("")
        val flags = Regex("""flag\s*[=:]\s*['"]?(\d+)""").findAll(html)
            .map { it.groupValues[1] }.distinct().toList()
        val unreadFlag = flags.getOrNull(0) ?: "1"
        val readFlag = flags.firstOrNull { it != unreadFlag } ?: "2"
        val endpoints = (
            discoverActions(html).filter { it.contains("doType=query", true) } +
                "$base/xtgl/index_cxDbsy.html?doType=query"
            ).distinct()

        fun fetch(flag: String, read: Boolean): List<JwxtMessage> {
            var lastError: Throwable? = null
            for (endpoint in endpoints) {
                val url = if (endpoint.contains("flag=")) endpoint else "$endpoint&flag=$flag"
                val result = runCatching {
                    val body = post(session.businessClient, url, jqGridForm(listOf("flag" to flag), 50), page)
                    DebugDump.once("messages_$flag", url, body, secrets())
                    parseMessages(extractArray(parseJson(body)), read)
                }
                if (result.isSuccess) return result.getOrThrow()
                lastError = result.exceptionOrNull()
            }
            throw lastError ?: IllegalStateException("消息查询失败")
        }

        MessageBatch(
            unread = fetch(unreadFlag, read = false),
            read = runCatching { fetch(readFlag, read = true) }.getOrNull()
        )
    }

    private fun parseMessages(array: JsonArray, read: Boolean): List<JwxtMessage> = array.mapNotNull { element ->
        val item = element.objOrNull() ?: return@mapNotNull null
        // 实测（2026-11-26）：xxbt 与 xxnr 都是整段正文，形如「调课提醒:马德成老师于第12周…」；
        // 标题取冒号前的类别（调课提醒 / 停课提醒），取不到时用简称 xxbtjc
        val full = jwxt.clean(item.text("xxnr", "xxbt", "nr", "content"))
        val raw = jwxt.clean(item.text("xxbt", "xxbtjc", "bt", "title"))
        if (full.isBlank() && raw.isBlank()) return@mapNotNull null
        val prefix = Regex("""^([^:：]{2,10})[:：]""").find(full.ifBlank { raw })?.groupValues?.get(1)
        val title = prefix ?: jwxt.clean(item.text("xxbtjc")).ifBlank { "教务消息" }
        val content = full.ifBlank { raw }.let { text ->
            if (prefix != null) text.removePrefix(prefix).trimStart(':', '：', ' ') else text
        }
        val createdAt = item.text("cjsj", "fbsj", "tjsj", "fssj", "xxsj", "sj")
        JwxtMessage(
            id = sha256(title + content + createdAt),
            title = title,
            content = content,
            role = jwxt.clean(item.text("jsmc", "dxlxmc", "jsdm")),
            createdAt = createdAt,
            read = read
        )
    }.distinctBy { it.id }

    // ---------------------------------------------------------------- 选课筛选结果

    /**
     * 只读：被筛掉的教学班（N253513）。表单与解析照 ScnuJwxt v3.1 ScheduleRepository（未经实网核对，首跑看 DebugDump）。
     * 字段：kcmc / kch / jsxx（工号/姓名/职称）/ jxbmc / sksj / jxdd / jxms / xksj。
     */
    suspend fun fetchFilteredCourses(): List<FilteredCourse> = withContext(Dispatchers.IO) {
        val page = "$base/xsxk/tjxkyzb_cxSxResultTjxkYzb.html?gnmkdm=N253513&layout=default"
        val url = "$base/xsxk/tjxkyzb_cxSxResultTjxkYzb.html?doType=query&gnmkdm=N253513"
        runCatching { get(session.businessClient, page) }
        val form = plainForm(
            listOf(
                "currentPage" to "1",
                "currentResult" to "0",
                "entityOrField" to "false",
                "limit" to "15",
                "offset" to "0",
                "pageNo" to "0",
                "pageSize" to "15",
                "showCount" to "1500",
                "sortName" to " ",
                "sortOrder" to "asc"
            )
        )
        val body = post(session.businessClient, url, form, page)
        DebugDump.once("filtered_courses", url, body, secrets())
        parseFiltered(extractArray(parseJson(body)))
    }

    private fun parseFiltered(array: JsonArray): List<FilteredCourse> = array.mapNotNull { element ->
        val item = element.objOrNull() ?: return@mapNotNull null
        val name = jwxt.clean(item.text("kcmc"))
        if (name.isBlank()) return@mapNotNull null
        val code = item.text("kch", "kch_id")
        val className = jwxt.clean(item.text("jxbmc"))
        val selectedAt = item.text("xksj")
        fun lines(raw: String) = raw.replace(Regex("<br\\s*/?>", RegexOption.IGNORE_CASE), ", ").let(jwxt::clean)
        FilteredCourse(
            id = "$code|$className|$selectedAt|$name",
            name = name,
            code = code,
            teacher = item.text("jsxx").split("/").getOrNull(1)?.let(jwxt::clean).orEmpty(),
            className = className,
            time = lines(item.text("sksj")),
            place = lines(item.text("jxdd")),
            mode = jwxt.clean(item.text("jxms")),
            selectedAt = selectedAt
        )
    }.distinctBy { it.id }

    // ---------------------------------------------------------------- 学生评价

    /** 只读：GET 评价页，解析未评 / 已保存 / 已提交门次；不发任何保存或提交请求。 */
    suspend fun probeEvaluation(): EvaluationStatus = withContext(Dispatchers.IO) {
        val url = "$base/xspjgl/xspj_cxXspjIndex.html?doType=details&gnmkdm=N401605&layout=default"
        val body = get(session.businessClient, url)
        if (looksLikeLogin(body)) error("教务会话已失效，请重新登录")
        DebugDump.once("evaluation", url, body, secrets())
        val text = if (body.trimStart().startsWith("<")) Jsoup.parse(body).text() else body
        if (text.contains("未到评价时间") || text.contains("不在评价时间") || text.contains("评价已结束")) {
            return@withContext EvaluationStatus(open = false, pending = 0, saved = 0, submitted = 0)
        }
        EvaluationStatus(
            open = true,
            pending = count(text, """未评\D{0,6}(\d+)"""),
            saved = count(text, """已?保存\D{0,6}(\d+)"""),
            submitted = count(text, """已?提交\D{0,6}(\d+)""")
        )
    }

    // ---------------------------------------------------------------- 教材信息（只读）

    /**
     * 只读查询课程教材基础信息（N253545）：仅拉取名称、版本/版次、作者、出版社、ISBN 等信息，
     * 严格排除任何预订 / 退订 / 保存类接口（只允许 `_cx` 查询端点）。
     */
    suspend fun fetchTextbooks(term: Term): List<Textbook> = withContext(Dispatchers.IO) {
        val page = "$base/jcydgl/xsjcyd_cxXsjcydIndex.html?gnmkdm=N253545&layout=default"
        val html = get(session.businessClient, page)
        if (looksLikeLogin(html)) error("教务会话已失效，请重新登录")
        DebugDump.once("textbook_page", page, html, secrets())

        val doc = Jsoup.parse(html, page)
        val pageText = doc.text()

        // 同时扫描页面内联脚本与同模块外部 JS 中的只读 `_cx` 接口
        val scriptSource = buildString {
            append(html)
            doc.select("script[src]").map { it.absUrl("src") }
                .filter { src -> src.contains("jcyd", ignoreCase = true) || src.contains("xsjc", ignoreCase = true) }
                .distinct()
                .take(3)
                .forEach { src ->
                    runCatching {
                        val js = get(session.businessClient, src)
                        DebugDump.once("textbook_js", src, js, secrets())
                        append('\n').append(js)
                    }
                }
        }

        val discovered = discoverActions(scriptSource)
            .filter { url ->
                (url.contains("xsjcyd_cx", true) || url.contains("jcydgl/", true)) &&
                    !url.contains("layout=default", true)
            }
            .map { url ->
                val withQuery = if (url.contains("doType=", true)) url else {
                    if (url.contains("?")) "$url&doType=query" else "$url?doType=query"
                }
                if (withQuery.contains("gnmkdm=", true)) withQuery else "$withQuery&gnmkdm=N253545"
            }

        val endpoints = (
            discovered + listOf(
                "$base/jcydgl/xsjcyd_cxXsjcydIndex.html?doType=query&gnmkdm=N253545",
                "$base/jcydgl/xsjcyd_cxXsjcyd.html?doType=query&gnmkdm=N253545",
                "$base/jcydgl/xsjcyd_cxXsjcydxx.html?doType=query&gnmkdm=N253545",
                "$base/jcydgl/xsjcyd_cxXsjcydList.html?doType=query&gnmkdm=N253545"
            )
            ).distinct()

        var lastError: Throwable? = null
        for (url in endpoints) {
            val result = runCatching {
                val form = jqGridForm(
                    extra = listOf(
                        "xnm" to term.xnm,
                        "xqm" to term.xqm,
                        "jc" to "",
                        "kcmc" to ""
                    ),
                    showCount = 100
                )
                val body = post(session.businessClient, url, form, page)
                DebugDump.once("textbooks", url, body, secrets())
                parseTextbooks(extractArray(parseJson(body)), term)
            }
            if (result.isSuccess) return@withContext result.getOrThrow()
            lastError = result.exceptionOrNull()
        }

        // 若页面直接以静态表格输出教材信息，尝试从 HTML 兜底解析
        val fromTable = parseTextbooksFromHtml(doc, term)
        if (fromTable.isNotEmpty()) return@withContext fromTable

        if (pageText.contains("未开放") || pageText.contains("不在教材") || pageText.contains("暂未开放")) {
            error("教材信息暂未开放")
        }
        throw lastError ?: IllegalStateException("教材信息查询失败")
    }

    private fun parseTextbooks(array: JsonArray, fallbackTerm: Term): List<Textbook> = array.mapNotNull { element ->
        val item = element.objOrNull() ?: return@mapNotNull null
        val bookName = jwxt.clean(item.text("jcmc", "JCMC", "sm", "SM", "jc", "JC", "jc_mc", "bookName"))
        val courseName = jwxt.clean(item.text("kcmc", "KCMC", "kc", "KC", "kc_mc"))
        if (bookName.isBlank() && courseName.isBlank()) return@mapNotNull null

        val codeYear = item.text("xnm", "XNM").takeIf { Regex("""\d{4}""").matches(it) } ?: fallbackTerm.xnm
        val codeSemester = item.text("xqm", "XQM").takeIf { it == "3" || it == "12" || it == "16" } ?: fallbackTerm.xqm
        val courseCode = item.text("kch", "KCH", "kcdm", "KCDM", "kch_id")
        val className = jwxt.clean(item.text("jxbmc", "JXBMC", "jxb", "JXB"))
        val teacher = jwxt.clean(item.text("jsxm", "JSXM", "jzgmc", "JZGMC", "rkjs", "RKJS"))
        val author = jwxt.clean(item.text("zz", "ZZ", "zb", "ZB", "jczz", "JCZZ", "bzz", "BZZ", "zbr", "ZBR", "dyzz", "DYZZ"))
        val publisher = jwxt.clean(item.text("cbs", "CBS", "cbsmc", "CBSMC", "jccbs", "JCCBS", "cbdw", "CBDW"))
        val edition = jwxt.clean(item.text("bb", "BB", "bc", "BC", "jcbb", "JCBB", "bcmc", "BCMC", "bbh", "BBH", "cbbbh", "CBBBH"))
        val isbn = jwxt.clean(item.text("isbn", "ISBN", "sh", "SH", "jcsh", "JCSH", "jcbh", "JCBH", "cbh", "CBH"))
        val publishDate = jwxt.clean(item.text("cbsj", "CBSJ", "cbny", "CBNY", "cbrq", "CBRQ", "cbnf", "CBNF"))
        val price = jwxt.clean(item.text("dj", "DJ", "jcdj", "JCDJ", "jg", "JG", "lsj", "LSJ"))
        val category = jwxt.clean(item.text("jclb", "JCLB", "jclbmc", "JCLBMC", "jclx", "JCLX", "jclxmc", "JCLXMC", "jcxz", "JCXZ", "jcxzmc", "JCXZMC"))

        val displayBook = bookName.ifBlank { "未指定教材" }
        Textbook(
            id = "$codeYear|$codeSemester|${courseCode.ifBlank { courseName }}|$displayBook|${isbn.ifBlank { edition }}|$author",
            xnm = codeYear,
            xqm = codeSemester,
            courseName = courseName,
            courseCode = courseCode,
            className = className,
            teacher = teacher,
            bookName = displayBook,
            author = author,
            publisher = publisher,
            edition = edition,
            isbn = isbn,
            publishDate = publishDate,
            price = price,
            category = category
        )
    }.distinctBy { it.id }

    private fun parseTextbooksFromHtml(doc: org.jsoup.nodes.Document, term: Term): List<Textbook> {
        val result = mutableListOf<Textbook>()
        doc.select("table").forEach { table ->
            val headers = table.select("thead th, tr:first-child th").map { it.text().trim() }
            if (headers.isEmpty()) return@forEach
            val bookIdx = headers.indexOfFirst { "教材" in it || "书名" in it }
            if (bookIdx < 0) return@forEach
            val courseIdx = headers.indexOfFirst { "课程" in it && "号" !in it && "代码" !in it }
            val codeIdx = headers.indexOfFirst { "课程号" in it || "课程代码" in it }
            val teacherIdx = headers.indexOfFirst { "教师" in it }
            val authorIdx = headers.indexOfFirst { "作者" in it || "主编" in it || "编者" in it }
            val pubIdx = headers.indexOfFirst { "出版社" in it }
            val edIdx = headers.indexOfFirst { "版次" in it || "版本" in it }
            val isbnIdx = headers.indexOfFirst { "ISBN" in it.uppercase() || "书号" in it }
            val dateIdx = headers.indexOfFirst { "出版" in it && ("时间" in it || "日期" in it || "年月" in it) }
            val priceIdx = headers.indexOfFirst { "定价" in it || "单价" in it || "价格" in it }
            val catIdx = headers.indexOfFirst { "类别" in it || "类型" in it || "性质" in it }

            table.select("tbody tr").forEachIndexed { idx, row ->
                val cells = row.select("td").map { jwxt.clean(it.text()) }
                fun cell(i: Int) = if (i in cells.indices) cells[i] else ""
                val bookName = cell(bookIdx)
                val courseName = cell(courseIdx)
                if (bookName.isBlank() && courseName.isBlank()) return@forEachIndexed
                val edition = cell(edIdx)
                val isbn = cell(isbnIdx)
                val author = cell(authorIdx)
                result += Textbook(
                    id = "${term.xnm}|${term.xqm}|${cell(codeIdx).ifBlank { courseName }}|${bookName.ifBlank { "row$idx" }}|${isbn.ifBlank { edition }}|$author",
                    xnm = term.xnm,
                    xqm = term.xqm,
                    courseName = courseName,
                    courseCode = cell(codeIdx),
                    className = "",
                    teacher = cell(teacherIdx),
                    bookName = bookName.ifBlank { "未指定教材" },
                    author = author,
                    publisher = cell(pubIdx),
                    edition = edition,
                    isbn = isbn,
                    publishDate = cell(dateIdx),
                    price = cell(priceIdx),
                    category = cell(catIdx)
                )
            }
        }
        return result.distinctBy { it.id }
    }

    // ---------------------------------------------------------------- 工具

    /**
     * 从页面 HTML / 内联脚本提取查询类 action：`_path + '/xx/xx_cxYy.html?...'` 或直接字符串。
     * 只保留文件名含 `_cx` 的地址（正方查询类约定），排除保存 / 提交类接口。
     */
    private fun discoverActions(html: String): List<String> {
        if (html.isBlank()) return emptyList()
        val raw = Regex("""['"]((?:\.\./|/)?[A-Za-z]+/[A-Za-z]+_cx[A-Za-z0-9]*\.html(?:\?[^'"\s<>]*)?)['"]""")
            .findAll(html.replace("&amp;", "&"))
            .map { it.groupValues[1] }
        return raw.map { path ->
            val clean = path.removePrefix("../").removePrefix("/")
            "$base/$clean"
        }.distinct().toList()
    }

    private fun jqGridForm(extra: List<Pair<String, String>>, showCount: Int): FormBody {
        val builder = FormBody.Builder()
        extra.forEach { (k, v) -> builder.add(k, v) }
        builder.add("_search", "false")
            .add("nd", System.currentTimeMillis().toString())
            .add("queryModel.showCount", showCount.toString())
            .add("queryModel.currentPage", "1")
            .add("queryModel.sortName", "")
            .add("queryModel.sortOrder", "asc")
            .add("time", "0")
        return builder.build()
    }

    private fun plainForm(fields: List<Pair<String, String>>): FormBody {
        val builder = FormBody.Builder()
        fields.forEach { (k, v) -> builder.add(k, v) }
        return builder.build()
    }

    private fun get(client: OkHttpClient, url: String): String {
        val request = Request.Builder()
            .url(url)
            .get()
            .header("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
            .build()
        client.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("教务请求失败 HTTP ${response.code}")
            return response.body?.string().orEmpty()
        }
    }

    private fun post(client: OkHttpClient, url: String, form: FormBody, referer: String): String {
        val request = Request.Builder()
            .url(url)
            .post(form)
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Accept", "application/json, text/javascript, */*; q=0.01")
            .header("Referer", referer)
            .build()
        client.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("教务请求失败 HTTP ${response.code}")
            val body = response.body?.string().orEmpty()
            if (body.isBlank()) error("教务接口返回空响应")
            if (body.trimStart().startsWith("<")) {
                error(if (looksLikeLogin(body)) "教务会话已失效，请重新登录" else "教务接口返回了网页而不是数据")
            }
            return body
        }
    }

    private fun looksLikeLogin(body: String): Boolean =
        body.contains("login_slogin") ||
            body.contains("AccountService/user/login.html") ||
            body.contains("name=\"account\"")

    private fun parseJson(body: String): JsonElement = runCatching {
        json.parseToJsonElement(body)
    }.getOrElse { error("教务响应不是有效 JSON") }

    private fun extractArray(root: JsonElement): JsonArray = when (root) {
        is JsonArray -> root
        is JsonObject -> root.array("items", "rows", "data") ?: JsonArray(emptyList())
        else -> JsonArray(emptyList())
    }

    private fun count(text: String, pattern: String): Int =
        Regex(pattern).find(text)?.groupValues?.get(1)?.toIntOrNull() ?: 0

    private fun sha256(raw: String): String =
        MessageDigest.getInstance("SHA-256").digest(raw.toByteArray())
            .joinToString("") { "%02x".format(it) }

    companion object {
        private val TOP_MODULES = listOf("通识", "大类", "专业", "实践")

        /** 页面脚本 getJdgx：0 或者 / 1 并且。 */
        private val LOGIC = mapOf("0" to "或者", "1" to "并且", "2" to "或者", "3" to "或者", "4" to "或者")

        /** 页面脚本 getXdzt：1 在修 / 2 未过 / 3 未修 / 4、21 已修。 */
        const val STATUS_PASSED = "已修"
        private val STATUS = mapOf(
            "1" to "在修",
            "2" to "未过",
            "3" to "未修",
            "4" to STATUS_PASSED,
            "21" to STATUS_PASSED
        )
    }
}
