package com.azur.scnujw.data

import android.content.Context

/**
 * 持久化已通知事件键，防止重复推送、首次同步刷屏以及截止提醒重复触发。
 */
class NotifiedEventStore(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    private val lock = Any()

    fun hasKey(key: String): Boolean = synchronized(lock) {
        prefs.getBoolean(key, false)
    }

    fun markSent(keys: Collection<String>) {
        if (keys.isEmpty()) return
        synchronized(lock) {
            val edit = prefs.edit()
            keys.forEach { edit.putBoolean(it, true) }
            edit.apply()
            trimIfNeeded()
        }
    }

    fun isBaselineRecorded(module: String): Boolean = synchronized(lock) {
        prefs.getBoolean("baseline_$module", false)
    }

    fun markBaselineRecorded(module: String) = synchronized(lock) {
        prefs.edit().putBoolean("baseline_$module", true).apply()
    }

    /** 过滤未曾通知过的条目并立即记为已通知；若尚未建立基线，则仅建立基线并返回空列表。 */
    fun filterNew(module: String, items: List<String>): List<String> = synchronized(lock) {
        if (items.isEmpty()) {
            if (!isBaselineRecorded(module)) markBaselineRecorded(module)
            return emptyList()
        }
        val baselineDone = prefs.getBoolean("baseline_$module", false)
        val edit = prefs.edit()
        if (!baselineDone) {
            edit.putBoolean("baseline_$module", true)
            items.forEach { edit.putBoolean("${module}:$it", true) }
            edit.apply()
            return emptyList()
        }
        val fresh = mutableListOf<String>()
        items.forEach { id ->
            val key = "${module}:$id"
            if (!prefs.getBoolean(key, false)) {
                fresh += id
                edit.putBoolean(key, true)
            }
        }
        if (fresh.isNotEmpty()) edit.apply()
        trimIfNeeded()
        fresh
    }

    fun clear() = synchronized(lock) {
        prefs.edit().clear().apply()
    }

    private fun trimIfNeeded() {
        val all = prefs.all
        if (all.size <= MAX_ENTRIES) return
        val edit = prefs.edit()
        all.keys.filterNot { it.startsWith("baseline_") }.take(all.size - MAX_ENTRIES).forEach {
            edit.remove(it)
        }
        edit.apply()
    }

    companion object {
        private const val PREFS_NAME = "scnu_notified_events"
        private const val MAX_ENTRIES = 1200

        const val MODULE_GRADES = "grade"
        const val MODULE_EXAMS = "exam"
        const val MODULE_ASSIGNMENTS = "assign"
        const val MODULE_ANNOUNCEMENTS = "ann"
        const val MODULE_MESSAGES = "msg"
    }
}
