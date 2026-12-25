package com.azur.scnujw.data.network

import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import com.azur.scnujw.data.BootstrapPrefs
import java.io.File

/**
 * 硬件级加密存储：统一认证账号、密码、砺儒云 wstoken 与 Cookie 快照。
 * 内置 Keystore 损坏自愈：若解密失败或密钥失效，自动清理损坏文件并重建空加密仓，避免启动崩溃。
 */
class SecureVault(
    context: Context,
    private val bootstrap: BootstrapPrefs = BootstrapPrefs(context)
) {

    private val appContext = context.applicationContext
    private val prefs: SharedPreferences = openPrefsWithRecovery(appContext)

    var studentId: String
        get() = prefs.getString("student_id", "") ?: ""
        set(value) {
            prefs.edit().putString("student_id", value).apply()
            bootstrap.updateIdentity(signedIn = hasCredentials(), studentId = value)
        }

    var password: String
        get() = prefs.getString("password", "") ?: ""
        set(value) {
            prefs.edit().putString("password", value).apply()
            bootstrap.updateIdentity(signedIn = value.isNotBlank() && studentId.isNotBlank(), studentId = studentId)
        }

    var moodleWsToken: String
        get() = prefs.getString("moodle_ws_token", "") ?: ""
        set(value) = prefs.edit().putString("moodle_ws_token", value).apply()

    var studentName: String
        get() = prefs.getString("student_name", "") ?: ""
        set(value) {
            prefs.edit().putString("student_name", value).apply()
            bootstrap.studentName = value
        }

    var cookieSnapshot: String
        get() = prefs.getString("cookie_snapshot", "") ?: ""
        set(value) = prefs.edit().putString("cookie_snapshot", value).apply()

    fun hasCredentials(): Boolean = studentId.isNotBlank() && password.isNotBlank()

    fun syncBootstrap() {
        val signedIn = hasCredentials()
        if (signedIn) {
            bootstrap.updateIdentity(true, studentId, studentName)
        } else {
            bootstrap.clearIdentity()
        }
        bootstrap.markMigratedFromVault()
    }

    fun clearAll() {
        prefs.edit().clear().apply()
        bootstrap.clearIdentity()
    }

    private fun openPrefsWithRecovery(context: Context): SharedPreferences {
        return runCatching { createEncryptedPrefs(context) }.getOrElse { error ->
            Log.w(TAG, "EncryptedSharedPreferences corrupted, clearing vault", error)
            runCatching {
                context.deleteSharedPreferences(VAULT_NAME)
                val prefsDir = File(context.applicationInfo.dataDir, "shared_prefs")
                File(prefsDir, "$VAULT_NAME.xml").delete()
            }
            bootstrap.clearIdentity()
            runCatching { createEncryptedPrefs(context) }.getOrElse { fallbackError ->
                Log.e(TAG, "Keystore unavailable, falling back to private prefs", fallbackError)
                context.getSharedPreferences("${VAULT_NAME}_fallback", Context.MODE_PRIVATE)
            }
        }
    }

    private fun createEncryptedPrefs(context: Context): SharedPreferences {
        val masterKey = MasterKey.Builder(context)
            .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
            .build()
        return EncryptedSharedPreferences.create(
            context,
            VAULT_NAME,
            masterKey,
            EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
            EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM
        )
    }

    companion object {
        private const val VAULT_NAME = "scnu_secure_vault"
        private const val TAG = "ScnuSecureVault"
    }
}
