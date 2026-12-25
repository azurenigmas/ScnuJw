package com.azur.scnujw

import com.azur.scnujw.data.AcademicRepository
import com.azur.scnujw.data.local.Grade
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class GradeDiffFilterTest {

    private fun grade(id: String, name: String, score: String) = Grade(
        id = id,
        name = name,
        code = id,
        score = score,
        scoreValue = score.toDoubleOrNull() ?: -1.0,
        gpa = -1.0,
        credit = 2.0,
        courseType = "必修",
        examMode = "考试",
        xnm = "2026",
        xqm = "3"
    )

    @Test
    fun baselineSyncEmitsNothing() {
        val incoming = listOf(grade("g1", "计算机网络", "90"), grade("g2", "数字信号处理", "未出"))
        val result = AcademicRepository.filterNewGrades(emptyList(), incoming)
        assertTrue(result.isEmpty())
    }

    @Test
    fun unreleasedScoreDoesNotNotifyUntilRealScoreAppears() {
        val previous = listOf(
            grade("g1", "计算机网络", "90"),
            grade("g2", "数字信号处理", "未出")
        )

        // Still unreleased -> no notification
        val stillPending = listOf(
            grade("g1", "计算机网络", "90"),
            grade("g2", "数字信号处理", "未出"),
            grade("g3", "软件工程", "未出"),
            grade("g4", "通信原理", "")
        )
        assertTrue(AcademicRepository.filterNewGrades(previous, stillPending).isEmpty())

        // Real score published for g2 and new g3 -> both emit notifications
        val published = listOf(
            grade("g1", "计算机网络", "90"),
            grade("g2", "数字信号处理", "88"),
            grade("g3", "软件工程", "92")
        )
        val fresh = AcademicRepository.filterNewGrades(previous, published)
        assertEquals(listOf("g2", "g3"), fresh.map { it.id })
    }

    @Test
    fun scoreUpdateEmitsNotification() {
        val previous = listOf(grade("g1", "计算机网络", "85"))
        val updated = listOf(grade("g1", "计算机网络", "89"))
        val fresh = AcademicRepository.filterNewGrades(previous, updated)
        assertEquals(1, fresh.size)
        assertEquals("89", fresh.first().score)
    }
}
