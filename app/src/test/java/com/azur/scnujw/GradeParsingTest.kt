package com.azur.scnujw

import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.data.network.JwxtApi
import com.azur.scnujw.data.network.calculateWeightedGpa
import com.azur.scnujw.data.network.calculateWeightedGpaOrNull
import com.azur.scnujw.data.network.effectiveGpa
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class GradeParsingTest {

    private val term = Term("2025", "3")

    @Test
    fun deferredExamFinalRecordReplacesDeferredPlaceholderRegardlessOfOrder() {
        val deferredFirst = """
            {
              "items": [
                {"kcmc": "数字信号处理", "kch": "DSP01", "ksxz": "正常考试", "cj": "缓考", "xf": "3.0", "jd": "0", "xnm": "2025", "xqm": "3", "jxb_id": "J1", "xh_id": "X1", "kcxzmc": "必修", "khfsmc": "考试"},
                {"kcmc": "数字信号处理", "kch": "DSP01", "ksxz": "缓考", "cj": "88", "xf": "3.0", "jd": "3.80", "xnm": "2025", "xqm": "3"}
              ]
            }
        """.trimIndent()

        val grades1 = JwxtApi.parseGradesJson(deferredFirst, term)
        assertEquals(1, grades1.size)
        assertEquals("88", grades1[0].score)
        assertEquals(3.80, grades1[0].gpa, 1e-6)
        assertEquals("J1", grades1[0].jxbId)
        assertEquals("X1", grades1[0].xhId)
        assertEquals("必修", grades1[0].courseType)
        assertEquals("考试", grades1[0].examMode)

        val finalFirst = """
            {
              "items": [
                {"kcmc": "数字信号处理", "kch": "DSP01", "ksxz": "缓考", "cj": "88", "xf": "3.0", "jd": "3.80", "xnm": "2025", "xqm": "3", "jxb_id": "J2", "xh_id": "X1"},
                {"kcmc": "数字信号处理", "kch": "DSP01", "ksxz": "正常考试", "cj": "缓考", "xf": "3.0", "jd": "0", "xnm": "2025", "xqm": "3", "jxb_id": "J1", "xh_id": "X1"}
              ]
            }
        """.trimIndent()

        val grades2 = JwxtApi.parseGradesJson(finalFirst, term)
        assertEquals(1, grades2.size)
        assertEquals("88", grades2[0].score)
        assertEquals(3.80, grades2[0].gpa, 1e-6)
        assertEquals("J2", grades2[0].jxbId)
    }

    @Test
    fun deferredExamFailedStillReplacesDeferredPlaceholder() {
        val body = """
            {
              "items": [
                {"kcmc": "通信原理", "kch": "CP01", "ksxz": "正常考试", "cj": "缓考", "xf": "3.0", "jd": "0", "xnm": "2025", "xqm": "3"},
                {"kcmc": "通信原理", "kch": "CP01", "ksxz": "缓考", "cj": "52", "xf": "3.0", "jd": "0", "xnm": "2025", "xqm": "3"}
              ]
            }
        """.trimIndent()

        val grades = JwxtApi.parseGradesJson(body, term)
        assertEquals(1, grades.size)
        assertEquals("52", grades[0].score)
        assertEquals(0.0, grades[0].gpa, 1e-6)
    }

    @Test
    fun pendingDeferredWithZeroGpaIsExcludedFromWeightedGpa() {
        val body = """
            {
              "items": [
                {"kcmc": "计算机网络", "kch": "CN01", "ksxz": "正常考试", "cj": "90", "xf": "3.0", "jd": "4.00", "xnm": "2025", "xqm": "3"},
                {"kcmc": "软件工程", "kch": "SE01", "ksxz": "正常考试", "cj": "缓考", "xf": "3.0", "jd": "0", "xnm": "2025", "xqm": "3"}
              ]
            }
        """.trimIndent()

        val grades = JwxtApi.parseGradesJson(body, term)
        assertEquals(2, grades.size)
        assertEquals(-1.0, grades[1].gpa, 1e-6)
        assertEquals(4.0, calculateWeightedGpa(grades), 1e-6)
    }

    @Test
    fun realFailAndAbsentKeepZeroGpa() {
        val body = """
            {
              "items": [
                {"kcmc": "课程A", "kch": "A1", "cj": "55", "xf": "2.0", "jd": "0", "xnm": "2025", "xqm": "3"},
                {"kcmc": "课程B", "kch": "B1", "cj": "缺考", "xf": "2.0", "jd": "0", "xnm": "2025", "xqm": "3"}
              ]
            }
        """.trimIndent()

        val grades = JwxtApi.parseGradesJson(body, term)
        assertEquals(0.0, grades[0].gpa, 1e-6)
        assertEquals(0.0, grades[1].gpa, 1e-6)
        assertEquals(0.0, calculateWeightedGpaOrNull(grades)!!, 1e-6)
    }

    @Test
    fun makeupExamPassingReplacesOriginalFailIncludingPassFailCourse() {
        val body = """
            {
              "items": [
                {"kcmc": "高等数学", "kch": "M1", "ksxz": "正常考试", "cj": "45", "xf": "4.0", "jd": "0", "xnm": "2025", "xqm": "3"},
                {"kcmc": "高等数学", "kch": "M1", "ksxz": "补考一", "cj": "60", "xf": "4.0", "jd": "1.0", "xnm": "2025", "xqm": "3"},
                {"kcmc": "体育", "kch": "PE1", "ksxz": "正常考试", "cj": "不通过", "xf": "1.0", "jd": "0", "xnm": "2025", "xqm": "3"},
                {"kcmc": "体育", "kch": "PE1", "ksxz": "补考一", "cj": "通过", "xf": "1.0", "jd": "", "xnm": "2025", "xqm": "3"}
              ]
            }
        """.trimIndent()

        val grades = JwxtApi.parseGradesJson(body, term)
        assertEquals(2, grades.size)
        assertEquals("60", grades[0].score)
        assertEquals(1.0, grades[0].gpa, 1e-6)
        assertEquals("通过", grades[1].score)
        assertEquals(-1.0, grades[1].gpa, 1e-6)
    }

    @Test
    fun cachedDeferredZeroGpaIsIgnoredByEffectiveGpaAndWeightedGpaOrNull() {
        val staleDeferred = Grade(
            id = "2025|3|SE01|软件工程",
            name = "软件工程",
            code = "SE01",
            score = "缓考",
            scoreValue = -1.0,
            gpa = 0.0,
            credit = 3.0,
            courseType = "必修",
            examMode = "考试",
            xnm = "2025",
            xqm = "3"
        )
        assertEquals(-1.0, staleDeferred.effectiveGpa(), 1e-6)
        assertNull(calculateWeightedGpaOrNull(listOf(staleDeferred)))
    }
}
