package com.azur.scnujw.data

import android.content.Context

/**
 * 仅存放非敏感启动状态，避免冷启动首帧阻塞在 Android Keystore / EncryptedSharedPreferences IPC 上。
 * 密码、wstoken 与 Cookie 仍严格存放在 [com.azur.scnujw.data.network.SecureVault]。
 */
class BootstrapPrefs(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    var signedIn: Boolean
        get() = prefs.getBoolean(KEY_SIGNED_IN, false)
        set(value) = prefs.edit().putBoolean(KEY_SIGNED_IN, value).apply()

    var studentId: String
        get() = prefs.getString(KEY_STUDENT_ID, "").orEmpty()
        set(value) = prefs.edit().putString(KEY_STUDENT_ID, value).apply()

    var studentName: String
        get() = prefs.getString(KEY_STUDENT_NAME, "").orEmpty()
        set(value) = prefs.edit().putString(KEY_STUDENT_NAME, value).apply()

    var themeMode: String
        get() = prefs.getString(KEY_THEME_MODE, AppThemeMode.SYSTEM.name).orEmpty()
            .ifBlank { AppThemeMode.SYSTEM.name }
        set(value) = prefs.edit().putString(KEY_THEME_MODE, value).apply()

    fun updateIdentity(signedIn: Boolean, studentId: String, studentName: String = this.studentName) {
        prefs.edit()
            .putBoolean(KEY_SIGNED_IN, signedIn)
            .putString(KEY_STUDENT_ID, studentId)
            .putString(KEY_STUDENT_NAME, studentName)
            .apply()
    }

    fun clearIdentity() {
        prefs.edit()
            .putBoolean(KEY_SIGNED_IN, false)
            .remove(KEY_STUDENT_ID)
            .remove(KEY_STUDENT_NAME)
            .apply()
    }

    fun hasMigratedFromVault(): Boolean = prefs.getBoolean(KEY_MIGRATED, false)

    fun markMigratedFromVault() {
        prefs.edit().putBoolean(KEY_MIGRATED, true).apply()
    }

    companion object {
        private const val PREFS_NAME = "scnu_bootstrap_prefs"
        private const val KEY_SIGNED_IN = "signed_in"
        private const val KEY_STUDENT_ID = "student_id"
        private const val KEY_STUDENT_NAME = "student_name"
        private const val KEY_THEME_MODE = "theme_mode"
        private const val KEY_MIGRATED = "vault_migrated"
    }
}
