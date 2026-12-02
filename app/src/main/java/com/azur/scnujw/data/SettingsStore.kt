package com.azur.scnujw.data

import android.content.Context
import com.azur.scnujw.widget.WidgetUpdater
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.time.LocalDate
import kotlin.math.abs

/**
 * 界面开关与开学首周日期（非敏感数据，放普通 SharedPreferences）。
 *
 * 开学首周按学期分别存储（`semester_start_<xnm>_<xqm>`）：新学期自动回到该学期的默认推算，
 * 不会沿用上学期的日期导致周次错乱；手动校准过的学期带 custom 标记。
 */
class SettingsStore(context: Context) {

    data class AppSettings(
        val hideFreeDays: Boolean,
        val notifyGrades: Boolean,
        val notifyExams: Boolean,
        val notifyAssignments: Boolean,
        val notifyAnnouncements: Boolean,
        val semesterStartEpochDay: Long,
        val semesterStartCustom: Boolean = false,
        val lastSyncAt: Long = 0L,
        val railHintSeen: Boolean = false,
        val notifyMessages: Boolean = true
    )

    private val appContext = context.applicationContext
    private val prefs = context.getSharedPreferences("scnu_ui_settings", Context.MODE_PRIVATE)
    private val term = SemesterMath.currentTerm()
    private val startKey = "semester_start_${term.key}"
    private val customKey = "semester_start_custom_${term.key}"

    private val _state = MutableStateFlow(load())
    val state: StateFlow<AppSettings> = _state.asStateFlow()

    fun setHideFreeDays(value: Boolean) = persist(_state.value.copy(hideFreeDays = value))
    fun setNotifyGrades(value: Boolean) = persist(_state.value.copy(notifyGrades = value))
    fun setNotifyExams(value: Boolean) = persist(_state.value.copy(notifyExams = value))
    fun setNotifyAssignments(value: Boolean) = persist(_state.value.copy(notifyAssignments = value))
    fun setNotifyAnnouncements(value: Boolean) = persist(_state.value.copy(notifyAnnouncements = value))
    fun setNotifyMessages(value: Boolean) = persist(_state.value.copy(notifyMessages = value))
    fun markSynced(at: Long = System.currentTimeMillis()) = persist(_state.value.copy(lastSyncAt = at))
    fun markRailHintSeen() = persist(_state.value.copy(railHintSeen = true))

    /** 直接设定开学首周周一（自动对齐到周一）。 */
    fun setSemesterStart(epochDay: Long) {
        val monday = SemesterMath.mondayOf(LocalDate.ofEpochDay(epochDay)).toEpochDay()
        val default = SemesterMath.defaultSemesterStartEpochDay(term)
        persist(_state.value.copy(semesterStartEpochDay = monday, semesterStartCustom = monday != default))
    }

    /** 设定「本周是第 [week] 周」。 */
    fun setCurrentWeek(week: Int) = setSemesterStart(SemesterMath.startForWeek(week))

    fun shiftSemesterStart(days: Long) = setSemesterStart(_state.value.semesterStartEpochDay + days)

    fun resetSemesterStart() = persist(
        _state.value.copy(
            semesterStartEpochDay = SemesterMath.defaultSemesterStartEpochDay(term),
            semesterStartCustom = false
        )
    )

    private fun persist(next: AppSettings) {
        val prev = _state.value
        prefs.edit()
            .putBoolean("hide_free_days", next.hideFreeDays)
            .putBoolean("notify_grades", next.notifyGrades)
            .putBoolean("notify_exams", next.notifyExams)
            .putBoolean("notify_assignments", next.notifyAssignments)
            .putBoolean("notify_announcements", next.notifyAnnouncements)
            .putBoolean("notify_messages", next.notifyMessages)
            .putLong(startKey, next.semesterStartEpochDay)
            .putBoolean(customKey, next.semesterStartCustom)
            .remove(LEGACY_START_KEY)
            .putLong("last_sync_at", next.lastSyncAt)
            .putBoolean("rail_hint_seen", next.railHintSeen)
            .apply()
        _state.value = next
        if (prev.hideFreeDays != next.hideFreeDays || prev.semesterStartEpochDay != next.semesterStartEpochDay) {
            WidgetUpdater.refreshAll(appContext)
        }
    }

    private fun load(): AppSettings {
        val default = SemesterMath.defaultSemesterStartEpochDay(term)
        val start: Long
        val custom: Boolean
        if (prefs.contains(startKey)) {
            start = prefs.getLong(startKey, default)
            custom = prefs.getBoolean(customKey, start != default)
        } else {
            // 迁移旧版单一键：只有与本学期默认值相差 6 周以内时才认为是本学期的校准值
            val legacy = if (prefs.contains(LEGACY_START_KEY)) prefs.getLong(LEGACY_START_KEY, default) else null
            if (legacy != null && abs(legacy - default) <= 42L) {
                start = legacy
                custom = legacy != default
            } else {
                start = default
                custom = false
            }
        }
        return AppSettings(
            hideFreeDays = prefs.getBoolean("hide_free_days", true),
            notifyGrades = prefs.getBoolean("notify_grades", true),
            notifyExams = prefs.getBoolean("notify_exams", true),
            notifyAssignments = prefs.getBoolean("notify_assignments", true),
            notifyAnnouncements = prefs.getBoolean("notify_announcements", true),
            semesterStartEpochDay = start,
            semesterStartCustom = custom,
            lastSyncAt = prefs.getLong("last_sync_at", 0L),
            railHintSeen = prefs.getBoolean("rail_hint_seen", false),
            notifyMessages = prefs.getBoolean("notify_messages", true)
        )
    }

    private companion object {
        const val LEGACY_START_KEY = "semester_start"
    }
}
