package com.azur.scnujw

import com.azur.scnujw.widget.WidgetSnapshot
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDateTime

class WidgetLogicTest {

    @Test
    fun sundayEveningAdvancesWeekToNext() {
        val sundayAfternoon = LocalDateTime.of(2026, 11, 15, 17, 59) // Sunday
        val sundayEvening = LocalDateTime.of(2026, 11, 15, 18, 0)    // Sunday
        val mondayMorning = LocalDateTime.of(2026, 11, 16, 8, 0)     // Monday

        assertEquals(10, WidgetSnapshot.resolveEffectiveWeek(10, sundayAfternoon))
        assertEquals(11, WidgetSnapshot.resolveEffectiveWeek(10, sundayEvening))
        assertEquals(11, WidgetSnapshot.resolveEffectiveWeek(11, mondayMorning))
    }

    @Test
    fun tomorrowRolloverTriggersAfterLastClassOrSundayEvening() {
        assertFalse(
            WidgetSnapshot.shouldRolloverToTomorrow(
                todayCoursesEmpty = false,
                allTodayFinished = false,
                isSundayEvening = false
            )
        )
        assertTrue(
            WidgetSnapshot.shouldRolloverToTomorrow(
                todayCoursesEmpty = false,
                allTodayFinished = true,
                isSundayEvening = false
            )
        )
        assertTrue(
            WidgetSnapshot.shouldRolloverToTomorrow(
                todayCoursesEmpty = true,
                allTodayFinished = false,
                isSundayEvening = true
            )
        )
        assertFalse(
            WidgetSnapshot.shouldRolloverToTomorrow(
                todayCoursesEmpty = true,
                allTodayFinished = false,
                isSundayEvening = false
            )
        )
    }
}
