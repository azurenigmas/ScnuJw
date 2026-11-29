package com.azur.scnujw.data.network

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey

/**
 * 硬件级加密存储：统一认证账号、密码、砺儒云 wstoken 与 Cookie 快照。
 */
class SecureVault(context: Context) {

    private val masterKey = MasterKey.Builder(context)
        .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
        .build()

    private val prefs: SharedPreferences = EncryptedSharedPreferences.create(
        context,
        "scnu_secure_vault",
        masterKey,
        EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
        EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM
    )

    var studentId: String
        get() = prefs.getString("student_id", "") ?: ""
        set(value) = prefs.edit().putString("student_id", value).apply()

    var password: String
        get() = prefs.getString("password", "") ?: ""
        set(value) = prefs.edit().putString("password", value).apply()

    var moodleWsToken: String
        get() = prefs.getString("moodle_ws_token", "") ?: ""
        set(value) = prefs.edit().putString("moodle_ws_token", value).apply()

    var studentName: String
        get() = prefs.getString("student_name", "") ?: ""
        set(value) = prefs.edit().putString("student_name", value).apply()

    var cookieSnapshot: String
        get() = prefs.getString("cookie_snapshot", "") ?: ""
        set(value) = prefs.edit().putString("cookie_snapshot", value).apply()

    fun hasCredentials(): Boolean = studentId.isNotBlank() && password.isNotBlank()

    fun clearAll() = prefs.edit().clear().apply()
}
