package com.azur.scnujw.data

import android.content.Context
import com.azur.scnujw.widget.WidgetUpdater
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.time.LocalDate
import kotlin.math.abs

enum class AppThemeMode(val label: String) {
    SYSTEM("跟随系统"),
    LIGHT("浅色"),
    DARK("深色");

    companion object {
        fun fromName(raw: String?): AppThemeMode =
            entries.firstOrNull { it.name == raw } ?: SYSTEM
    }
}

/**
 * 界面开关、主题模式、后台巡检状态与开学首周日期（非敏感数据，放普通 SharedPreferences）。
 *
 * 开学首周按学期分别存储（`semester_start_<xnm>_<xqm>`）：跨学期自动切换为新学期默认推算。
 */
class SettingsStore(
    context: Context,
    private val bootstrap: BootstrapPrefs = BootstrapPrefs(context)
) {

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
        val notifyMessages: Boolean = true,
        val themeMode: AppThemeMode = AppThemeMode.SYSTEM,
        val lastBgSyncAt: Long = 0L,
        val lastBgSyncSummary: String = "",
        val authBrokenReason: String = "",
        val skippedVersion: String = ""
    )

    private val appContext = context.applicationContext
    private val prefs = context.getSharedPreferences("scnu_ui_settings", Context.MODE_PRIVATE)

    private val _state = MutableStateFlow(load(SemesterMath.currentTerm()))
    val state: StateFlow<AppSettings> = _state.asStateFlow()

    fun setHideFreeDays(value: Boolean) = persist(_state.value.copy(hideFreeDays = value))
    fun setNotifyGrades(value: Boolean) = persist(_state.value.copy(notifyGrades = value))
    fun setNotifyExams(value: Boolean) = persist(_state.value.copy(notifyExams = value))
    fun setNotifyAssignments(value: Boolean) = persist(_state.value.copy(notifyAssignments = value))
    fun setNotifyAnnouncements(value: Boolean) = persist(_state.value.copy(notifyAnnouncements = value))
    fun setNotifyMessages(value: Boolean) = persist(_state.value.copy(notifyMessages = value))
    fun markRailHintSeen() = persist(_state.value.copy(railHintSeen = true))

    fun setThemeMode(mode: AppThemeMode) {
        bootstrap.themeMode = mode.name
        persist(_state.value.copy(themeMode = mode))
    }

    fun setSkippedVersion(version: String) = persist(_state.value.copy(skippedVersion = version))

    fun setAuthBroken(reason: String) = persist(_state.value.copy(authBrokenReason = reason))

    fun clearAuthBroken() {
        if (_state.value.authBrokenReason.isNotBlank()) {
            persist(_state.value.copy(authBrokenReason = ""))
        }
    }

    fun markSynced(
        at: Long = System.currentTimeMillis(),
        isBackground: Boolean = false,
        failureSummary: String = ""
    ) {
        val current = _state.value
        val next = if (isBackground) {
            current.copy(
                lastSyncAt = at,
                lastBgSyncAt = at,
                lastBgSyncSummary = failureSummary.ifBlank { "正常" },
                authBrokenReason = ""
            )
        } else {
            current.copy(
                lastSyncAt = at,
                authBrokenReason = ""
            )
        }
        persist(next)
    }

    fun markBackgroundFailure(at: Long = System.currentTimeMillis(), summary: String) {
        persist(_state.value.copy(lastBgSyncAt = at, lastBgSyncSummary = summary))
    }

    /** 跨学期时刷新当前学期的开学首周设置。 */
    fun refreshForTerm(term: Term = SemesterMath.currentTerm()) {
        val loaded = load(term)
        if (loaded.semesterStartEpochDay != _state.value.semesterStartEpochDay ||
            loaded.semesterStartCustom != _state.value.semesterStartCustom
        ) {
            _state.value = _state.value.copy(
                semesterStartEpochDay = loaded.semesterStartEpochDay,
                semesterStartCustom = loaded.semesterStartCustom
            )
        }
    }

    /** 查询指定学期的开学首周（已校准值或默认推算），不改变当前学期状态。 */
    fun semesterStartFor(term: Term): Pair<Long, Boolean> {
        val loaded = load(term)
        return loaded.semesterStartEpochDay to loaded.semesterStartCustom
    }

    /** 直接设定开学首周周一（非周一自动对齐到所在周周一）。 */
    fun setSemesterStart(epochDay: Long, term: Term = SemesterMath.currentTerm()) {
        val monday = SemesterMath.mondayOf(LocalDate.ofEpochDay(epochDay)).toEpochDay()
        val default = SemesterMath.defaultSemesterStartEpochDay(term)
        persist(_state.value.copy(semesterStartEpochDay = monday, semesterStartCustom = monday != default), term)
    }

    fun resetSemesterStart(term: Term = SemesterMath.currentTerm()) = persist(
        _state.value.copy(
            semesterStartEpochDay = SemesterMath.defaultSemesterStartEpochDay(term),
            semesterStartCustom = false
        ),
        term
    )

    private fun persist(next: AppSettings, term: Term = SemesterMath.currentTerm()) {
        val prev = _state.value
        val startKey = "semester_start_${term.key}"
        val customKey = "semester_start_custom_${term.key}"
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
            .putString("theme_mode", next.themeMode.name)
            .putLong("last_bg_sync_at", next.lastBgSyncAt)
            .putString("last_bg_sync_summary", next.lastBgSyncSummary)
            .putString("auth_broken_reason", next.authBrokenReason)
            .putString("skipped_version", next.skippedVersion)
            .apply()
        _state.value = next
        if (prev.hideFreeDays != next.hideFreeDays ||
            prev.semesterStartEpochDay != next.semesterStartEpochDay ||
            prev.themeMode != next.themeMode
        ) {
            WidgetUpdater.refreshAll(appContext)
        }
    }

    private fun load(term: Term): AppSettings {
        val startKey = "semester_start_${term.key}"
        val customKey = "semester_start_custom_${term.key}"
        val default = SemesterMath.defaultSemesterStartEpochDay(term)
        val start: Long
        val custom: Boolean
        if (prefs.contains(startKey)) {
            start = prefs.getLong(startKey, default)
            custom = prefs.getBoolean(customKey, start != default)
        } else {
            val legacy = if (prefs.contains(LEGACY_START_KEY)) prefs.getLong(LEGACY_START_KEY, default) else null
            if (legacy != null && abs(legacy - default) <= 42L) {
                start = legacy
                custom = legacy != default
            } else {
                start = default
                custom = false
            }
        }
        val mode = AppThemeMode.fromName(prefs.getString("theme_mode", bootstrap.themeMode))
        bootstrap.themeMode = mode.name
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
            notifyMessages = prefs.getBoolean("notify_messages", true),
            themeMode = mode,
            lastBgSyncAt = prefs.getLong("last_bg_sync_at", 0L),
            lastBgSyncSummary = prefs.getString("last_bg_sync_summary", "").orEmpty(),
            authBrokenReason = prefs.getString("auth_broken_reason", "").orEmpty(),
            skippedVersion = prefs.getString("skipped_version", "").orEmpty()
        )
    }

    private companion object {
        const val LEGACY_START_KEY = "semester_start"
    }
}
