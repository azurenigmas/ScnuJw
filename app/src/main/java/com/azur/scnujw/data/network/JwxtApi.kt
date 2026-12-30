package com.azur.scnujw.data.network

import com.azur.scnujw.BuildConfig
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.util.DisplayTextFormatter
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import okhttp3.FormBody
import okhttp3.Request
import org.jsoup.Jsoup
import java.time.LocalDateTime
import java.time.ZoneId
import java.util.Locale

/**
 * 教务业务接口（正方教务）：课表、成绩、考试、选课状态探测。
 *
 * V3 修复：
 * - 成绩 / 考试查询接口必须带 `doType=query`，否则正方返回的是查询页 HTML，
 *   旧实现因此始终报「会话已失效」，并连带中断砺儒云同步。
 * - 只按学期查询（默认当前学期），不再拉全量历史。
 * - 学期优先读取条目内的 `xnm` / `xqm` 代码，名称字段仅作兜底。
 */
class JwxtApi(private val session: AuthSessionManager) {

    private val json = Json { ignoreUnknownKeys = true; isLenient = true }

    suspend fun fetchTimetable(xnm: String, xqm: String): List<Course> = withContext(Dispatchers.IO) {
        val page = "${AuthSessionManager.JWXT_BASE}/kbcx/xskbcx_cxXskbcxIndex.html?gnmkdm=N2151&layout=default"
        warmUp(page, dumpTag = "timetable_page")

        val postUrl = "${AuthSessionManager.JWXT_BASE}/kbcx/xskbcx_cxXsKb.html?gnmkdm=N2151"
        val getUrl = "$postUrl&xnm=$xnm&xqm=$xqm"
        val candidates = listOf(
            Request.Builder()
                .url(postUrl)
                .post(
                    FormBody.Builder()
                        .add("xnm", xnm)
                        .add("xqm", xqm)
                        .add("kzlx", "ck")
                        .build()
                )
                .header("X-Requested-With", "XMLHttpRequest")
                .header("Accept", "application/json, text/javascript, */*; q=0.01")
                .header("Referer", page)
                .build(),
            Request.Builder()
                .url(getUrl)
                .get()
                .header("X-Requested-With", "XMLHttpRequest")
                .header("Accept", "application/json, text/javascript, */*; q=0.01")
                .header("Referer", page)
                .build()
        )

        var lastError: Throwable? = null
        var emptyValid: List<Course>? = null
        for ((index, request) in candidates.withIndex()) {
            val attempt = runCatching {
                val body = execute(request)
                DebugDump.once(if (index == 0) "timetable_post" else "timetable_get", request.url.toString(), body, secrets())
                val root = parseJson(body)
                val objectRoot = root.objOrNull() ?: error("课表响应格式异常")
                val kbList = objectRoot.array("kbList", "kbList2")
                val sjkList = objectRoot.array("sjkList")
                if (kbList == null && sjkList == null) {
                    val hint = clean(objectRoot.text("message", "msg", "error", "content"))
                    error(hint.ifBlank { "课表接口未返回课程列表（可能需先完成评教或教务暂未开放）" })
                }
                val result = mutableListOf<Course>()
                result += parseCourses(kbList, xnm, xqm)
                result += parseCourses(sjkList, xnm, xqm)
                val distinct = result.distinctBy { it.id }
                if (distinct.isEmpty() && objectRoot.child("xsxx") == null) {
                    error("课表接口返回空数据（缺少学生信息）")
                }
                distinct
            }
            if (attempt.isSuccess) {
                val courses = attempt.getOrThrow()
                if (courses.isNotEmpty()) return@withContext courses
                emptyValid = courses
            } else {
                lastError = attempt.exceptionOrNull()
            }
        }
        emptyValid?.let { return@withContext it }
        throw lastError ?: IllegalStateException("课表查询失败")
    }

    /**
     * 指定学期成绩。主接口 cjcx_cxXsgrcj，失败回退 cjcx_cxDgXscj，两者都带 doType=query。
     */
    suspend fun fetchGrades(term: Term): List<Grade> = withContext(Dispatchers.IO) {
        warmUp("${AuthSessionManager.JWXT_BASE}/cjcx/cjcx_cxDgXscj.html?gnmkdm=N305005&layout=default", dumpTag = "grades_page")
        val endpoints = listOf(
            "${AuthSessionManager.JWXT_BASE}/cjcx/cjcx_cxXsgrcj.html?doType=query&gnmkdm=N305005",
            "${AuthSessionManager.JWXT_BASE}/cjcx/cjcx_cxDgXscj.html?doType=query&gnmkdm=N305005"
        )
        var lastError: Throwable? = null
        for (url in endpoints) {
            val form = FormBody.Builder()
                .add("xnm", term.xnm)
                .add("xqm", term.xqm)
                .add("kcbj", "")
                .add("_search", "false")
                .add("nd", System.currentTimeMillis().toString())
                .add("queryModel.showCount", "200")
                .add("queryModel.currentPage", "1")
                .add("queryModel.sortName", "")
                .add("queryModel.sortOrder", "asc")
                .add("time", "0")
                .build()
            val request = Request.Builder()
                .url(url)
                .post(form)
                .header("X-Requested-With", "XMLHttpRequest")
                .header("Accept", "application/json, text/javascript, */*; q=0.01")
                .header("Referer", "${AuthSessionManager.JWXT_BASE}/cjcx/cjcx_cxDgXscj.html?gnmkdm=N305005&layout=default")
                .build()
            val result = runCatching {
                val body = execute(request)
                DebugDump.once("grades", url, body, secrets())
                parseGrades(extractArray(parseJson(body)), term)
            }
            if (result.isSuccess) return@withContext result.getOrThrow()
            lastError = result.exceptionOrNull()
        }
        throw lastError ?: IllegalStateException("成绩查询失败")
    }

    /**
     * 指定学期考试。主接口 kscx_cxXsksxxIndex，失败回退 kscx_cxXsksxx，两者都带 doType=query。
     */
    suspend fun fetchExams(term: Term): List<Exam> = withContext(Dispatchers.IO) {
        warmUp("${AuthSessionManager.JWXT_BASE}/kwgl/kscx_cxXsksxxIndex.html?gnmkdm=N358105&layout=default")
        val endpoints = listOf(
            "${AuthSessionManager.JWXT_BASE}/kwgl/kscx_cxXsksxxIndex.html?doType=query&gnmkdm=N358105",
            "${AuthSessionManager.JWXT_BASE}/kwgl/kscx_cxXsksxx.html?doType=query&gnmkdm=N358105"
        )
        var lastError: Throwable? = null
        for (url in endpoints) {
            val form = FormBody.Builder()
                .add("xnm", term.xnm)
                .add("xqm", term.xqm)
                .add("cx_xnm", term.xnm)
                .add("cx_xqm", term.xqm)
                .add("ksmcdmb_id", "")
                .add("kch", "")
                .add("kc", "")
                .add("ksrq", "")
                .add("kkbm_id", "")
                .add("_search", "false")
                .add("nd", System.currentTimeMillis().toString())
                .add("queryModel.showCount", "100")
                .add("queryModel.currentPage", "1")
                .add("queryModel.sortName", "")
                .add("queryModel.sortOrder", "asc")
                .add("time", "0")
                .build()
            val request = Request.Builder()
                .url(url)
                .post(form)
                .header("X-Requested-With", "XMLHttpRequest")
                .header("Accept", "application/json, text/javascript, */*; q=0.01")
                .header("Referer", "${AuthSessionManager.JWXT_BASE}/kwgl/kscx_cxXsksxxIndex.html?gnmkdm=N358105&layout=default")
                .build()
            val result = runCatching { parseExams(extractArray(parseJson(execute(request))), term) }
            if (result.isSuccess) return@withContext result.getOrThrow()
            lastError = result.exceptionOrNull()
        }
        throw lastError ?: IllegalStateException("考试查询失败")
    }

    /**
     * 先打开功能页，部分正方版本会在此登记 gnmkdm 权限；失败忽略。
     * 传 [dumpTag] 时 debug 包记录一次页面 HTML，用于核对页面脚本里的接口与参数（成绩详情、课表 PDF）。
     */
    private fun warmUp(url: String, dumpTag: String? = null) {
        runCatching {
            val request = Request.Builder()
                .url(url)
                .get()
                .header("Accept", "text/html,application/xhtml+xml")
                .build()
            session.businessClient.newCall(request).execute().use { response ->
                if (dumpTag != null && BuildConfig.DEBUG) DebugDump.once(dumpTag, url, response.body?.string().orEmpty(), secrets())
            }
        }
    }

    private fun secrets(): List<String> = listOf(session.vault.studentId, session.vault.studentName)

    /**
     * 成绩详情（平时 / 期中 / 期末等分项）。只读查询。
     * 页面脚本 cxDgXscj.js 的 ckCjxqLink：POST cjcx_cxCjxqGjh.html，参数 jxb_id / xnm / xqm / xh_id / kcmc，返回 HTML 弹窗片段。
     * 分项行按三列解析：名称 / 比例（含 %）/ 成绩；首跑以 DebugDump 快照核对。
     */
    suspend fun fetchGradeDetail(grade: Grade): List<GradeDetailItem> = withContext(Dispatchers.IO) {
        if (grade.jxbId.isBlank()) error("该课程缺少教学班信息，请先同步成绩")
        val page = "${AuthSessionManager.JWXT_BASE}/cjcx/cjcx_cxDgXscj.html?gnmkdm=N305005&layout=default"
        val url = "${AuthSessionManager.JWXT_BASE}/cjcx/cjcx_cxCjxqGjh.html?gnmkdm=N305005"
        val form = FormBody.Builder()
            .add("jxb_id", grade.jxbId)
            .add("xnm", grade.xnm)
            .add("xqm", grade.xqm)
            .add("xh_id", grade.xhId)
            .add("kcmc", grade.name)
            .build()
        val request = Request.Builder()
            .url(url)
            .post(form)
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Accept", "text/html, */*; q=0.01")
            .header("Referer", page)
            .build()
        val html = execute(request, expectJson = false)
        DebugDump.once("grade_detail", url, html, secrets())
        if (looksLikeLogin(html)) error("教务会话已失效，请重新登录")
        parseGradeDetail(html)
    }

    private fun parseGradeDetail(html: String): List<GradeDetailItem> =
        Jsoup.parse(html).select("tr").mapNotNull { tr ->
            val cells = tr.select("td").map { clean(it.text()) }
            if (cells.size < 3 || !cells[1].contains("%")) return@mapNotNull null
            val name = cells[0].replace("【", "").replace("】", "").trim()
            if (name.isBlank()) return@mapNotNull null
            GradeDetailItem(name = name, weight = cells[1].replace(" ", ""), score = cells[2])
        }.distinct()

    /**
     * 课表 PDF（学校服务端生成）。只读查询。
     * 页面脚本 xskbcx.js 的 #shcPDF：
     * 1. POST kbdy/bjkbdy_cxXnxqsfkz.html（kzlx=dy）检查打印开关，响应含 "true" 表示不允许打印；
     * 2. 本校 kbpdfsfkyl=0、exceltopdf=0，走表单提交 kbcx/xskbcx_cxXsShcPdf.html?doType=table，直接返回文件流。
     * 学生信息取自课表接口的 xsxx；显示字段 xszd.* 取自 kbdy/bjkbdy_cxKbzdxsxx.html。
     */
    suspend fun fetchSchedulePdf(xnm: String, xqm: String): ByteArray = withContext(Dispatchers.IO) {
        val base = AuthSessionManager.JWXT_BASE
        val page = "$base/kbcx/xskbcx_cxXskbcxIndex.html?gnmkdm=N2151&layout=default"
        warmUp(page)

        val kbRequest = Request.Builder()
            .url("$base/kbcx/xskbcx_cxXsKb.html?gnmkdm=N2151&xnm=$xnm&xqm=$xqm")
            .get()
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Accept", "application/json, text/javascript, */*; q=0.01")
            .header("Referer", page)
            .build()
        val xsxx = parseJson(execute(kbRequest)).objOrNull()?.child("xsxx") ?: error("未取到学生信息，无法导出课表")

        val fieldRequest = Request.Builder()
            .url("$base/kbdy/bjkbdy_cxKbzdxsxx.html")
            .post(FormBody.Builder().add("kbzl", "xscx").add("doType", "query").build())
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Accept", "application/json, text/javascript, */*; q=0.01")
            .header("Referer", page)
            .build()
        val shown = (runCatching { parseJson(execute(fieldRequest)) }.getOrNull() as? JsonArray)
            .orEmpty()
            .mapNotNull { it.objOrNull() }
            .associate { it.text("ZDM") to (it.text("SFXS") == "1") }

        val year = xsxx.text("XNM").ifBlank { xnm }
        val semester = xsxx.text("XQM").ifBlank { xqm }
        val fields = buildList {
            add("xnm" to year)
            add("xqm" to semester)
            add("xnmc" to xsxx.text("XNMC"))
            add("xqmmc" to xsxx.text("XQMMC"))
            add("jgmc" to xsxx.text("JGMC"))
            add("xm" to xsxx.text("XM"))
            add("xxdm" to xsxx.text("XXDM"))
            SCHEDULE_FIELDS.forEach { add("xszd.$it" to (shown[it] ?: false).toString()) }
            add("modelList[0].xnm" to year)
            add("modelList[0].xqm" to semester)
            add("modelList[0].xnmc" to xsxx.text("XNMC"))
            add("modelList[0].xqmmc" to xsxx.text("XQMMC"))
            add("modelList[0].xh_id" to xsxx.text("XH_ID"))
            add("modelList[0].xh" to xsxx.text("XH"))
            add("modelList[0].xm" to xsxx.text("XM"))
            add("modelList[0].bjmc" to xsxx.text("BJMC"))
            add("modelList[0].xsdm" to "")
            add("xsdm" to "")
            add("modelList[0].kclbdm" to "")
            add("modelList[0].kclxdm" to "")
            add("kclbdm" to "")
            add("kclxdm" to "")
        }

        val policy = Request.Builder()
            .url("$base/kbdy/bjkbdy_cxXnxqsfkz.html")
            .post(formOf(fields + ("kzlx" to "dy")))
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Referer", page)
            .build()
        val policyBody = execute(policy, expectJson = false)
        DebugDump.once("schedule_pdf_policy", "$base/kbdy/bjkbdy_cxXnxqsfkz.html", policyBody, secrets())
        if (policyBody.contains("true")) error("该学年学期课表当前时间段不允许打印")

        val download = Request.Builder()
            .url("$base/kbcx/xskbcx_cxXsShcPdf.html?doType=table")
            .post(formOf(fields))
            .header("Accept", "application/pdf,*/*")
            .header("Referer", page)
            .build()
        session.businessClient.newCall(download).execute().use { response ->
            if (!response.isSuccessful) error("教务请求失败 HTTP ${response.code}")
            val bytes = response.body?.bytes() ?: ByteArray(0)
            val isPdf = bytes.size > 4 && String(bytes, 0, 4, Charsets.US_ASCII) == "%PDF"
            if (!isPdf) {
                val text = String(bytes, 0, minOf(bytes.size, 8192), Charsets.UTF_8)
                DebugDump.once("schedule_pdf", "$base/kbcx/xskbcx_cxXsShcPdf.html?doType=table", text, secrets())
                error(if (looksLikeLogin(text)) "教务会话已失效，请重新登录" else "教务没有返回 PDF 文件")
            }
            bytes
        }
    }

    private fun formOf(fields: List<Pair<String, String>>): FormBody {
        val builder = FormBody.Builder()
        fields.forEach { (k, v) -> builder.add(k, v) }
        return builder.build()
    }

    private fun looksLikeLogin(body: String): Boolean =
        body.contains("login_slogin") ||
            body.contains("AccountService/user/login.html") ||
            body.contains("name=\"account\"")

    private fun execute(request: Request, expectJson: Boolean = true): String {
        session.businessClient.newCall(request).execute().use { response ->
            if (!response.isSuccessful) error("教务请求失败 HTTP ${response.code}")
            val body = response.body?.string().orEmpty()
            if (body.isBlank()) error("教务接口返回空响应")
            if (expectJson && body.trimStart().startsWith("<")) {
                val loginPage = body.contains("login_slogin") ||
                    body.contains("AccountService/user/login.html") ||
                    body.contains("name=\"account\"")
                error(if (loginPage) "教务会话已失效，请重新登录" else "教务接口返回了网页而不是数据")
            }
            return body
        }
    }

    private fun parseJson(body: String): JsonElement = runCatching {
        json.parseToJsonElement(body)
    }.getOrElse {
        error("教务响应不是有效 JSON，可能被 WAF 拦截")
    }

    private fun extractArray(root: JsonElement): JsonArray = when (root) {
        is JsonArray -> root
        is JsonObject -> root.array("items", "rows", "data") ?: JsonArray(emptyList())
        else -> JsonArray(emptyList())
    }

    private fun parseCourses(array: JsonArray?, xnm: String, xqm: String): List<Course> {
        if (array == null) return emptyList()
        return array.mapNotNull { element ->
            val item = element.objOrNull() ?: return@mapNotNull null
            val day = item.int("xqj")
            val sections = Regex("""\d+""").findAll(item.text("jcs")).map { it.value.toInt() }.toList()
            if (day !in 1..7 || sections.isEmpty()) return@mapNotNull null

            val start = sections.minOrNull() ?: return@mapNotNull null
            val end = sections.maxOrNull() ?: return@mapNotNull null
            val weeksText = item.text("zcd", "zcmc")
            val mask = WeekParser.toMask(weeksText)
            if (mask == 0) return@mapNotNull null

            Course(
                id = "$xnm|$xqm|${item.text("kch")}|$day|$start|$end|$weeksText",
                name = clean(item.text("kcmc")),
                code = item.text("kch"),
                dayOfWeek = day,
                startSection = start.coerceIn(1, 11),
                endSection = end.coerceIn(1, 11),
                weekMask = mask,
                weeksText = if (weeksText.isBlank()) "全学期" else weeksText,
                room = clean(item.text("cdmc", "jscdmc")),
                campus = clean(item.text("xqmc")),
                teacher = clean(item.text("xm", "jsmc")),
                credit = item.text("xf"),
                category = item.text("kcxz", "kclx"),
                examMode = item.text("khfsmc"),
                className = item.text("jxbmc"),
                xnm = xnm,
                xqm = xqm
            )
        }
    }

    /**
     * 成绩字段：xnm / xqm（代码）或 xnmmc / xqmmc（名称）、kch / kcmc / kcxzmc / xf / jd / cj / khfsmc。
     * - 「通过」类或「缓考 / 未出 / 免修」等未最终评定状态：教务可能返回空串或 0，绩点统一记 -1，不显示 0.00 且不参与加权；
     * - 同一学期同一课程存在多条记录时（如正常考试记「缓考 / 45」，缓考或补考记录为最终成绩），按有效性与成绩优先级择优合并，
     *   避免原先 `distinctBy` 只保留第一条导致缓考/补考新成绩被丢弃。
     */
    internal fun parseGradesJson(body: String, requested: Term): List<Grade> =
        Companion.parseGradesJson(body, requested)

    internal fun parseGrades(array: JsonArray, requested: Term): List<Grade> =
        Companion.parseGrades(array, requested)

    /**
     * 考试字段：xnm / xqm 或 xnmc / xqmmc、kcmc / kssj / cdmc / cdxqmc / zwh / ksmc。
     */
    private fun parseExams(array: JsonArray, requested: Term): List<Exam> {
        return array.mapNotNull { element ->
            val item = element.objOrNull() ?: return@mapNotNull null
            val name = clean(item.text("kcmc"))
            if (name.isBlank()) return@mapNotNull null
            val yearName = item.text("xnmc").ifBlank { item.text("xnmmc") }
            val term = termOf(item, yearName, item.text("xqmmc")) ?: requested
            if (term != requested) return@mapNotNull null
            val timeText = clean(item.text("kssj", "ksrq", "kssjc"))
            val timestamp = parseExamTime(timeText)
            val campus = cleanExamField(item.text("cdxqmc", "xqmc"))
            val room = cleanExamField(item.text("cdmc"))
            Exam(
                id = "${term.xnm}|${term.xqm}|$name|$timeText|${item.text("ksmc")}",
                name = name,
                timeText = timeText.ifBlank { "时间待定" },
                timestamp = timestamp,
                location = listOf(room, campus).filter { it.isNotBlank() }.distinct().joinToString(" "),
                seat = cleanExamField(item.text("zwh", "zwxh", "zwh1")),
                examType = clean(item.text("ksmc", "ksfs")),
                xnm = term.xnm,
                xqm = term.xqm
            )
        }.distinctBy { it.id }
    }

    /** 优先代码字段 xnm(2025) / xqm(3|12)，其次名称字段。 */
    private fun termOf(item: JsonObject, yearName: String, semesterName: String): Term? {
        val codeYear = item.text("xnm").takeIf { Regex("""\d{4}""").matches(it) }
        val codeSemester = item.text("xqm").takeIf { it == "3" || it == "12" || it == "16" }
        if (codeYear != null && codeSemester != null) return Term(codeYear, codeSemester)
        return normalizeTerm(yearName, semesterName)
    }

    /**
     * xnmmc 形如 "2025-2026"，落库统一为起始年；xqmmc 的 1 / 2 映射为 3 / 12。
     */
    internal fun normalizeTerm(yearName: String, semesterName: String): Term? {
        val year = Regex("""(\d{4})""").find(yearName)?.value ?: return null
        val name = semesterName.trim()
        val semester = when {
            name == "12" || name == "2" || name.contains("二") -> "12"
            name == "3" || name == "1" || name.contains("一") -> "3"
            name.contains("2") -> "12"
            name.contains("1") -> "3"
            else -> return null
        }
        return Term(year, semester)
    }

    private fun parseExamTime(raw: String): Long {
        val match = Regex("""(\d{4})-(\d{1,2})-(\d{1,2})[ T(（]?(\d{1,2}):(\d{2})""").find(raw)
            ?: Regex("""(\d{4})/(\d{1,2})/(\d{1,2})\s*(\d{1,2}):(\d{2})""").find(raw)
            ?: Regex("""(\d{4})年(\d{1,2})月(\d{1,2})日\D*(\d{1,2}):(\d{2})""").find(raw)
            ?: return 0L
        val values = match.groupValues.drop(1).mapNotNull { it.toIntOrNull() }
        if (values.size < 5) return 0L
        return runCatching {
            LocalDateTime.of(values[0], values[1], values[2], values[3], values[4])
                .atZone(ZoneId.systemDefault())
                .toInstant()
                .toEpochMilli()
        }.getOrDefault(0L)
    }

    private fun cleanExamField(raw: String): String {
        val text = clean(raw)
        return if (DisplayTextFormatter.isExamUnreleased(text)) "" else text
    }

    internal fun clean(raw: String): String = cleanText(raw)

    companion object {
        private val lenientJson = Json { ignoreUnknownKeys = true; isLenient = true }

        internal fun parseGradesJson(body: String, requested: Term): List<Grade> {
            val root = runCatching { lenientJson.parseToJsonElement(body) }
                .getOrElse { error("教务响应不是有效 JSON，可能被 WAF 拦截") }
            val array = when (root) {
                is JsonArray -> root
                is JsonObject -> root.array("items", "rows", "data") ?: JsonArray(emptyList())
                else -> JsonArray(emptyList())
            }
            return parseGrades(array, requested)
        }

        internal fun parseGrades(array: JsonArray, requested: Term): List<Grade> {
            data class Candidate(val grade: Grade, val examNature: String)

            val merged = linkedMapOf<String, Candidate>()
            array.forEach { element ->
                val item = element.objOrNull() ?: return@forEach
                val name = cleanText(item.text("kcmc", "kcmcDisplay"))
                if (name.isBlank()) return@forEach
                val term = resolveTerm(item, item.text("xnmmc"), item.text("xqmmc")) ?: requested
                if (term != requested) return@forEach
                val code = item.text("kch")
                val score = item.text("cj", "zzcj", "bfzcj", "score", "zcj").ifBlank { "未出" }
                val credit = item.double("xf", "credit").let { if (it < 0) 0.0 else it }
                val rawGpa = item.text("jd", "xfjd", "cjjd").toDoubleOrNull() ?: -1.0
                val gpa = normalizeGradeGpa(score, rawGpa)
                val candidate = Candidate(
                    grade = Grade(
                        id = "${term.xnm}|${term.xqm}|${code.ifBlank { name }}|$name",
                        name = name,
                        code = code,
                        score = score,
                        scoreValue = score.filter { it.isDigit() || it == '.' }.toDoubleOrNull() ?: -1.0,
                        gpa = gpa,
                        credit = credit,
                        courseType = item.text("kcxzmc", "kcxz", "kclx"),
                        examMode = item.text("khfsmc", "ksfsmc"),
                        xnm = term.xnm,
                        xqm = term.xqm,
                        jxbId = item.text("jxb_id"),
                        xhId = item.text("xh_id")
                    ),
                    examNature = item.text("ksxz", "ksxzmc")
                )
                val existing = merged[candidate.grade.id]
                if (existing == null) {
                    merged[candidate.grade.id] = candidate
                } else if (isBetterGradeCandidate(candidate.grade, candidate.examNature, existing.grade, existing.examNature)) {
                    merged[candidate.grade.id] = Candidate(
                        grade = fillMissingGradeMeta(candidate.grade, existing.grade),
                        examNature = candidate.examNature
                    )
                } else {
                    merged[candidate.grade.id] = Candidate(
                        grade = fillMissingGradeMeta(existing.grade, candidate.grade),
                        examNature = existing.examNature
                    )
                }
            }
            return merged.values.map { it.grade }
        }

        private fun resolveTerm(item: JsonObject, yearName: String, semesterName: String): Term? {
            val codeYear = item.text("xnm").takeIf { Regex("""\d{4}""").matches(it) }
            val codeSemester = item.text("xqm").takeIf { it == "3" || it == "12" || it == "16" }
            if (codeYear != null && codeSemester != null) return Term(codeYear, codeSemester)
            val year = Regex("""(\d{4})""").find(yearName)?.value ?: return null
            val name = semesterName.trim()
            val semester = when {
                name == "12" || name == "2" || name.contains("二") -> "12"
                name == "3" || name == "1" || name.contains("一") -> "3"
                name.contains("2") -> "12"
                name.contains("1") -> "3"
                else -> return null
            }
            return Term(year, semester)
        }

        private fun cleanText(raw: String): String = raw
            .replace(Regex("<[^>]+>"), " ")
            .replace("&nbsp;", " ")
            .replace(Regex("\\s+"), " ")
            .trim()
    }
}

/** 成绩详情分项：名称（平时 / 期中 / 期末…）、比例（如 30%）、成绩。不落库，按需拉取。 */
data class GradeDetailItem(
    val name: String,
    val weight: String,
    val score: String
)

/** 是否属于「未最终评定 / 缓考 / 免修」等不计入绩点的占位状态（不含缺考/旷考/不及格等真实零绩点）。 */
fun isPendingGradeScore(score: String): Boolean {
    val s = score.trim()
    if (s.isEmpty() || s == "未出" || s == "—" || s == "-") return true
    return s.contains("缓考") ||
        s.contains("暂缓") ||
        s.contains("待定") ||
        s.contains("未录") ||
        s.contains("免修") ||
        s.contains("免听") ||
        s.contains("免考")
}

internal fun normalizeGradeGpa(score: String, rawGpa: Double): Double =
    if (isPendingGradeScore(score) && rawGpa <= 0.0) -1.0 else rawGpa

/** 有效绩点：对历史缓存中残留的「缓考 + 0.00」同样按 -1 处理，避免误显示 GPA 0.00 或拉低加权绩点。 */
fun Grade.effectiveGpa(): Double = normalizeGradeGpa(score, gpa)

fun calculateWeightedGpaOrNull(grades: List<Grade>): Double? {
    val valid = grades.filter { it.effectiveGpa() >= 0 && it.credit > 0 }
    if (valid.isEmpty()) return null
    return valid.sumOf { it.effectiveGpa() * it.credit } / valid.sumOf { it.credit }
}

fun calculateWeightedGpa(grades: List<Grade>): Double = calculateWeightedGpaOrNull(grades) ?: 0.0

private fun gradeTextRank(raw: String): Int {
    val s = raw.trim()
    val upper = s.uppercase(Locale.ROOT)
    return when {
        s.isEmpty() || isPendingGradeScore(s) -> -1
        s.contains("不及格") || s.contains("不合格") || s.contains("不通过") || s.contains("未通过") ||
            s.contains("缺考") || s.contains("旷考") || s.contains("违纪") || s.contains("作弊") ||
            s.contains("取消") || upper == "F" || upper == "NP" -> 0
        s.contains("优秀") || s == "优" || upper == "A+" || upper == "A" || upper == "A-" -> 5
        s.contains("良好") || s == "良" || upper == "B+" || upper == "B" || upper == "B-" -> 4
        s.contains("中等") || s == "中" || upper == "C+" || upper == "C" || upper == "C-" -> 3
        s.contains("及格") || s.contains("合格") || s.contains("通过") || upper == "D+" || upper == "D" || upper == "P" -> 2
        else -> 1
    }
}

private fun isPassingGrade(grade: Grade): Boolean =
    grade.gpa > 0.0 || grade.scoreValue >= 60.0 || gradeTextRank(grade.score) >= 2

private fun isRetakeOrDeferredNature(ksxz: String): Boolean {
    val s = ksxz.trim()
    return s.contains("缓考") || s.contains("补考") || s.contains("重修") || s.contains("清考")
}

private fun isBetterGradeCandidate(
    candidate: Grade,
    candidateNature: String,
    current: Grade,
    currentNature: String
): Boolean {
    val candPending = isPendingGradeScore(candidate.score)
    val currPending = isPendingGradeScore(current.score)
    if (candPending != currPending) return !candPending

    val candPassing = isPassingGrade(candidate)
    val currPassing = isPassingGrade(current)
    if (candPassing != currPassing) return candPassing

    if (candidate.gpa >= 0.0 && current.gpa >= 0.0 && candidate.gpa != current.gpa) {
        return candidate.gpa > current.gpa
    }
    if (candidate.scoreValue != current.scoreValue) {
        return candidate.scoreValue > current.scoreValue
    }
    val candRank = gradeTextRank(candidate.score)
    val currRank = gradeTextRank(current.score)
    if (candRank != currRank) return candRank > currRank

    val candFollowUp = isRetakeOrDeferredNature(candidateNature)
    val currFollowUp = isRetakeOrDeferredNature(currentNature)
    if (candFollowUp != currFollowUp) return candFollowUp

    return false
}

private fun fillMissingGradeMeta(primary: Grade, fallback: Grade): Grade = primary.copy(
    credit = if (primary.credit > 0.0) primary.credit else fallback.credit,
    courseType = primary.courseType.ifBlank { fallback.courseType },
    examMode = primary.examMode.ifBlank { fallback.examMode },
    jxbId = primary.jxbId.ifBlank { fallback.jxbId },
    xhId = primary.xhId.ifBlank { fallback.xhId }
)

/** 课表 PDF 的显示字段开关（xskbcx.js 里 requestMap["xszd.*"] 的全部键）。 */
private val SCHEDULE_FIELDS = listOf(
    "sj", "cd", "js", "jszc", "jxb", "jxbzc", "xkrs", "xkbz", "kcxszc", "zhxs", "zxs", "khfs", "ksfs",
    "xf", "skfsmc", "kch", "zfj", "cxbj", "kcxz", "kcbj", "kczxs", "bklxdjmc", "zyhxkcbj", "cdlbmc",
    "ktmc", "qqqh", "skpthyh"
)
