package com.azur.scnujw.data.network

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import okhttp3.FormBody
import okhttp3.Request
import org.jsoup.Jsoup
import org.jsoup.nodes.Element

/** 评教课程行：列表接口 xspj_cxXspjIndex?doType=query 的一条 items。 */
data class EvalCourse(
    val jxbId: String,
    val kchId: String,
    val jghId: String,
    val xsdm: String,
    val tjzt: String,
    val statusText: String,
    val teacher: String,
    val courseName: String,
    val className: String,
    val xsmc: String,
    val pjmbmcbId: String,
    val sfcjlrjs: String
) {
    /** tjzt：1 已提交；0 已保存；其余（-1 / 空）未评。 */
    val submitted: Boolean get() = tjzt == "1"

    /** 列表去重与评价表缓存的 key：同一教学班可能有多位教师，各评一份。 */
    val key: String get() = "$jxbId|$jghId"
}

/** 评价统计：bcgs 已保存 / tjgs 已提交 / wpgs 未评。 */
data class EvalStats(val saved: Int, val submitted: Int, val pending: Int)

/** 一个评分等级选项：id 即提交时的 pfdjdmxmb_id。 */
data class EvalOption(val id: String, val label: String)

data class EvalIndicator(
    val title: String,
    val pjzbxmId: String,
    val pfdjdmbId: String,
    val zsmbmcbId: String,
    val required: Boolean,
    val options: List<EvalOption>,
    val selected: String?
)

data class EvalForm(
    val xspfbId: String,
    val pjmbmc: String,
    val pjmbmcbId: String,
    val parentPjzbxmId: String,
    val indicators: List<EvalIndicator>,
    val comment: String,
    val courseInfo: String
)

/**
 * 学生评价（N401605）：列表、统计、评价表（只读查询）与保存、提交（写操作）。
 *
 * 请求、字段与解析照 ScnuJwxt v3.1（StudentEvalRepository / StudentEvalFormScreen 的 parseForm、buildFormBody），
 * 未经评价开放期实测；首跑由 DebugDump 落快照核对。
 * 与原版不同：评分选项 ID 从页面 radio 读取，不用写死的 5 个等级 ID。
 */
class EvaluationApi(private val session: AuthSessionManager) {

    private val json = Json { ignoreUnknownKeys = true; isLenient = true }
    private val base = AuthSessionManager.JWXT_BASE
    private val referer = "$base/xspjgl/xspj_cxXspjIndex.html?doType=details&gnmkdm=N401605&layout=default"

    private fun secrets(): List<String> = listOf(session.vault.studentId, session.vault.studentName)

    /** 全部评教课程：按 totalPage 逐页拉完合并（每页 15 条，最多 20 页）。 */
    suspend fun fetchCourses(): List<EvalCourse> = withContext(Dispatchers.IO) {
        val url = "$base/xspjgl/xspj_cxXspjIndex.html?doType=query&gnmkdm=N401605"
        val result = mutableListOf<EvalCourse>()
        var page = 1
        var totalPage = 1
        while (page <= totalPage && page <= 20) {
            val form = FormBody.Builder()
                .add("queryModel.showCount", "15")
                .add("queryModel.currentPage", page.toString())
                .add("nd", System.currentTimeMillis().toString())
                .build()
            val body = requireJson(post(url, form, acceptJson = true), "评价列表加载失败")
            DebugDump.once("evaluation_courses", url, body, secrets())
            val root = parseJson(body).objOrNull() ?: break
            totalPage = root.int("totalPage").coerceAtLeast(1)
            val items = root.array("items") ?: break
            if (items.isEmpty()) break
            result += items.mapNotNull { parseCourse(it) }
            page++
        }
        result.distinctBy { it.key }
    }

    private fun parseCourse(element: JsonElement): EvalCourse? {
        val item = element.objOrNull() ?: return null
        val jxbId = item.text("jxb_id")
        if (jxbId.isBlank()) return null
        return EvalCourse(
            jxbId = jxbId,
            kchId = item.text("kch_id"),
            jghId = item.text("jgh_id"),
            xsdm = item.text("xsdm"),
            tjzt = item.text("tjzt"),
            statusText = item.text("tjztmc"),
            teacher = item.text("jzgmc"),
            courseName = item.text("kcmc"),
            className = item.text("jxbmc"),
            xsmc = item.text("xsmc"),
            pjmbmcbId = item.text("pjmbmcb_id"),
            sfcjlrjs = item.text("sfcjlrjs")
        )
    }

    /** 已保存 / 已提交 / 未评门数；接口不带 gnmkdm，空表单。 */
    suspend fun fetchStats(): EvalStats = withContext(Dispatchers.IO) {
        val url = "$base/xspjgl/xspj_cxXspjqk.html"
        val body = requireJson(post(url, FormBody.Builder().build(), acceptJson = true), "评价统计加载失败")
        DebugDump.once("evaluation_stats", url, body, secrets())
        val root = parseJson(body).objOrNull() ?: error("评价统计格式异常")
        EvalStats(saved = root.int("bcgs"), submitted = root.int("tjgs"), pending = root.int("wpgs"))
    }

    /** 单门课的评价表 HTML，按原版 parseForm 规则解析。 */
    suspend fun fetchForm(course: EvalCourse): EvalForm = withContext(Dispatchers.IO) {
        val url = "$base/xspjgl/xspj_cxXspjDisplay.html?gnmkdm=N401605"
        val form = FormBody.Builder()
            .add("jxb_id", course.jxbId)
            .add("kch_id", course.kchId)
            .add("xsdm", course.xsdm)
            .add("jgh_id", course.jghId)
            .add("tjzt", course.tjzt)
            .add("pjmbmcb_id", course.pjmbmcbId)
            .add("sfcjlrjs", course.sfcjlrjs)
            .build()
        val (code, html) = post(url, form, acceptJson = false)
        if (code !in 200..299) error("评价表加载失败 HTTP $code")
        if (html.isBlank()) error("评价表为空")
        if (looksLikeLogin(html)) error("教务会话已失效，请重新登录")
        DebugDump.once("evaluation_form", url, html, secrets())
        parseEvalForm(html)
    }

    /** 保存（tjzt=0）。返回成功与否和提示文字。 */
    suspend fun save(course: EvalCourse, form: EvalForm, scores: Map<Int, String>, comment: String): Pair<Boolean, String> =
        write("$base/xspjgl/xspj_bcXspj.html?gnmkdm=N401605", buildEvalFields(course, form, scores, comment, submit = false))

    /** 提交（tjzt=1），提交后不可修改。 */
    suspend fun submit(course: EvalCourse, form: EvalForm, scores: Map<Int, String>, comment: String): Pair<Boolean, String> =
        write("$base/xspjgl/xspj_tjXspj.html?gnmkdm=N401605", buildEvalFields(course, form, scores, comment, submit = true))

    private suspend fun write(url: String, fields: List<Pair<String, String>>?): Pair<Boolean, String> =
        withContext(Dispatchers.IO) {
            if (fields == null) return@withContext false to "请至少完成一项评分"
            val builder = FormBody.Builder()
            fields.forEach { (k, v) -> builder.add(k, v) }
            val (code, body) = post(url, builder.build(), acceptJson = true)
            DebugDump.once("evaluation_write", url, body, secrets())
            if (code in 200..299 && looksLikeLogin(body)) return@withContext false to "教务会话已失效，请重新登录"
            judgeEvalResponse(code, body)
        }

    private fun post(url: String, form: FormBody, acceptJson: Boolean): Pair<Int, String> {
        val request = Request.Builder()
            .url(url)
            .post(form)
            .header("X-Requested-With", "XMLHttpRequest")
            .header("Origin", base)
            .header("Referer", referer)
            .header(
                "Accept",
                if (acceptJson) "application/json, text/javascript, */*; q=0.01"
                else "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
            )
            .build()
        session.businessClient.newCall(request).execute().use { response ->
            return response.code to response.body?.string().orEmpty()
        }
    }

    private fun requireJson(result: Pair<Int, String>, fallback: String): String {
        val (code, body) = result
        if (code !in 200..299) error("$fallback HTTP $code")
        if (body.isBlank()) error("$fallback：空响应")
        if (body.trimStart().startsWith("<")) {
            error(if (looksLikeLogin(body)) "教务会话已失效，请重新登录" else "评价尚未开放")
        }
        return body
    }

    private fun parseJson(body: String): JsonElement = runCatching {
        json.parseToJsonElement(body)
    }.getOrElse { error("教务响应不是有效 JSON") }

    private fun looksLikeLogin(body: String): Boolean =
        body.contains("login_slogin") ||
            body.contains("AccountService/user/login.html") ||
            body.contains("统一身份认证") ||
            body.contains("用户登录")
}

// ---------------------------------------------------------------- 纯函数（便于单元测试）

/** 评价表解析：规则同原版 JS parseForm；选项从每行 radio 读取。 */
internal fun parseEvalForm(html: String): EvalForm {
    val doc = Jsoup.parse(html)
    val panel = doc.selectFirst("div.panel-pjdx")
    val pjmbmcbId = panel?.attr("data-pjmbmcb_id").orEmpty()
        .ifBlank { doc.selectFirst("input[name=pjmbmcb_id]")?.attr("value").orEmpty() }
    val globalPfdjdmbId = doc.selectFirst("input[name=pfdjdmb_id]")?.attr("value").orEmpty()
    val parentId = doc.selectFirst("table.table-xspj")?.attr("data-pjzbxm_id").orEmpty()

    val indicators = doc.select("tr.tr-xspj").mapNotNull { tr ->
        val id = tr.attr("data-pjzbxm_id")
        if (id.isBlank()) return@mapNotNull null
        val title = tr.select("td, th").firstOrNull { it.select("input[type=radio]").isEmpty() }
            ?.text()?.trim().orEmpty()
        if (title.isBlank()) return@mapNotNull null
        val radios = tr.select("input[type=radio]")
        val options = radios.mapNotNull { radio ->
            val optionId = radio.optionId()
            if (optionId.isBlank()) null else EvalOption(optionId, radio.optionLabel())
        }.distinctBy { it.id }
        EvalIndicator(
            title = title,
            pjzbxmId = id,
            pfdjdmbId = tr.attr("data-pfdjdmb_id").ifBlank { globalPfdjdmbId },
            zsmbmcbId = tr.attr("data-zsmbmcb_id").ifBlank { pjmbmcbId },
            required = tr.attr("data-sfbt") == "1",
            options = options,
            selected = radios.firstOrNull { it.hasAttr("checked") }?.optionId()?.takeIf { it.isNotBlank() }
        )
    }

    val comment = doc.selectFirst("textarea[name=py], textarea.py, textarea")?.let { it.`val`().ifBlank { it.text() } }
        ?: doc.selectFirst("#pyDiv .input-xspj, #pyDiv")?.text()?.removePrefix("评语：")?.removePrefix("评语:")
        ?: ""
    val courseInfo = doc.select("div.row .col-sm-8, div.col-sm-8")
        .firstOrNull { it.text().contains("当前评价课程为") }?.text()?.trim().orEmpty()

    return EvalForm(
        xspfbId = panel?.attr("data-xspfb_id").orEmpty(),
        pjmbmc = panel?.attr("data-pjmbmc").orEmpty(),
        pjmbmcbId = pjmbmcbId,
        parentPjzbxmId = parentId,
        indicators = indicators,
        comment = comment.trim(),
        courseInfo = courseInfo
    )
}

private fun Element.optionId(): String =
    attr("data-pfdjdmxmb_id").ifBlank { attr("data-value") }.ifBlank { attr("value") }

private fun Element.optionLabel(): String {
    val parent = parent() ?: return attr("value")
    return parent.selectFirst("span")?.text()?.trim().orEmpty().ifBlank { parent.text().trim() }
}

/**
 * 保存 / 提交表单，字段顺序照原版 buildFormBody。
 * k 只给已评分的指标连续编号；一项都没评或 parentPjzbxmId 为空时返回 null（不发请求）。
 */
internal fun buildEvalFields(
    course: EvalCourse,
    form: EvalForm,
    scores: Map<Int, String>,
    comment: String,
    submit: Boolean
): List<Pair<String, String>>? {
    if (form.parentPjzbxmId.isBlank()) return null
    val rated = form.indicators.withIndex().mapNotNull { (i, indicator) ->
        scores[i]?.takeIf { it.isNotBlank() }?.let { indicator to it }
    }
    if (rated.isEmpty()) return null
    val state = if (submit) "1" else "0"
    val m = "modelList[0]"
    return buildList {
        add("ztpjbl" to "100")
        add("jszdpjbl" to "0")
        add("xykzpjbl" to "0")
        add("jxb_id" to course.jxbId)
        add("kch_id" to course.kchId)
        add("jgh_id" to course.jghId)
        add("xsdm" to course.xsdm)
        add("sfcjlrjs" to course.sfcjlrjs)
        add("tjzt" to state)
        add("$m.pjmbmcb_id" to form.pjmbmcbId.ifBlank { course.pjmbmcbId })
        add("$m.pjmbmc" to form.pjmbmc)
        add("$m.pjdxdm" to "01")
        add("$m.fxzgf" to "")
        add("$m.py" to comment)
        add("$m.xspfb_id" to form.xspfbId)
        add("$m.pjzt" to state)
        add("$m.xspjList[0].pjzbxm_id" to form.parentPjzbxmId)
        rated.forEachIndexed { k, (indicator, optionId) ->
            val p = "$m.xspjList[0].childXspjList[$k]"
            add("$p.pjzbxm_id" to indicator.pjzbxmId)
            add("$p.pfdjdmxmb_id" to optionId)
            add("$p.pfdjdmb_id" to indicator.pfdjdmbId)
            add("$p.zsmbmcb_id" to indicator.zsmbmcbId)
        }
    }
}

/**
 * 保存 / 提交响应判定（照原版 saveEvalForm）：
 * 非 200 失败；空响应成功；JSON flag 为 1 成功、否则取 msg；纯文本含「成功」且不含失败类字样为成功。
 */
internal fun judgeEvalResponse(code: Int, body: String): Pair<Boolean, String> {
    if (code !in 200..299) return false to "请求失败($code)"
    val text = body.trim()
    if (text.isEmpty()) return true to ""
    val obj = runCatching { Json.parseToJsonElement(text) }.getOrNull() as? JsonObject
    if (obj != null) {
        val flag = (obj["flag"] as? JsonPrimitive)?.content
        return if (flag == "1") true to obj.text("msg") else false to obj.text("msg").ifBlank { "操作失败" }
    }
    val plain = (runCatching { Json.parseToJsonElement(text) }.getOrNull() as? JsonPrimitive)?.content ?: text
    val failed = listOf("未成功", "不成功", "失败", "错误", "异常", "请完成").any { plain.contains(it) }
    return if (plain.contains("成功") && !failed) true to plain else false to plain.take(80)
}
