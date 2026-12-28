package com.azur.scnujw

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.azur.scnujw.data.AppThemeMode
import com.azur.scnujw.data.notification.ScnuNotifier
import com.azur.scnujw.ui.DeepLinkTarget
import com.azur.scnujw.ui.ScnuRoot
import com.azur.scnujw.ui.ScnuViewModel
import com.azur.scnujw.ui.SessionState
import com.azur.scnujw.ui.UpdateState
import com.azur.scnujw.ui.components.LocalGlassBackdrop
import com.azur.scnujw.ui.components.RootProxyWarningOverlay
import com.azur.scnujw.ui.components.RootUpdateOverlay
import com.azur.scnujw.ui.components.SessionHost
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop
import com.azur.scnujw.ui.screens.LoginScreen
import com.azur.scnujw.ui.theme.ScnuTheme

class MainActivity : ComponentActivity() {

    private val viewModel: ScnuViewModel by viewModels {
        ScnuViewModel.factory(application as ScnuApplication)
    }

    private var notificationRequestedOnce = false

    private val notificationPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (CrashGuard.checkPreviousCrashAndArmBootFuse(this)) {
            finish()
            return
        }
        runCatching { enableEdgeToEdge() }
        handleDeepLink(intent)

        setContent {
            val settings by viewModel.settings.collectAsStateWithLifecycle()
            val systemDark = isSystemInDarkTheme()
            val darkTheme = when (settings.themeMode) {
                AppThemeMode.SYSTEM -> systemDark
                AppThemeMode.LIGHT -> false
                AppThemeMode.DARK -> true
            }

            LaunchedEffect(darkTheme) {
                val style = if (darkTheme) {
                    SystemBarStyle.dark(Color.TRANSPARENT)
                } else {
                    SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                }
                runCatching { enableEdgeToEdge(statusBarStyle = style, navigationBarStyle = style) }
            }

            ScnuTheme(darkTheme = darkTheme) {
                val session by viewModel.session.collectAsStateWithLifecycle()
                val loginStage by viewModel.loginStage.collectAsStateWithLifecycle()
                val loginError by viewModel.loginError.collectAsStateWithLifecycle()
                val update by viewModel.update.collectAsStateWithLifecycle()
                val proxyWarning by viewModel.proxyWarning.collectAsStateWithLifecycle()
                val pendingRelease = when (val state = update) {
                    is UpdateState.Available -> state.release
                    is UpdateState.Downloading -> state.release
                    else -> null
                }
                val updateBackdrop = rememberSafeLayerBackdrop()

                // 延迟至首次进入主界面后再申请通知权限，避免登录前打断用户
                LaunchedEffect(session) {
                    if (session is SessionState.LoggedIn && !notificationRequestedOnce) {
                        notificationRequestedOnce = true
                        requestNotificationPermissionIfNeeded()
                    }
                }

                Box(modifier = Modifier.fillMaxSize()) {
                    val backdropModifier = if (pendingRelease != null || proxyWarning != null) {
                        Modifier.safeLayerBackdrop(updateBackdrop)
                    } else {
                        Modifier
                    }
                    Box(backdropModifier.fillMaxSize()) {
                        SessionHost(
                            loggedIn = session is SessionState.LoggedIn,
                            onLogoutAnimated = viewModel::logout,
                            login = { entranceReady ->
                                LoginScreen(
                                    entranceReady = entranceReady,
                                    stage = loginStage,
                                    error = loginError,
                                    onLogin = viewModel::login,
                                    onInputChange = viewModel::clearLoginError
                                )
                            },
                            main = { requestLogout, playEntrance, entranceReady ->
                                ScnuRoot(
                                    viewModel = viewModel,
                                    onLogout = requestLogout,
                                    playEntrance = playEntrance,
                                    entranceReady = entranceReady
                                )
                            }
                        )
                    }

                    pendingRelease?.let { release ->
                        CompositionLocalProvider(LocalGlassBackdrop provides updateBackdrop) {
                            RootUpdateOverlay(
                                release = release,
                                currentVersion = viewModel.appVersion,
                                progress = (update as? UpdateState.Downloading)?.progress,
                                onDownload = { viewModel.downloadUpdate(release) },
                                onSkip = { viewModel.skipUpdateVersion(release.versionName) },
                                onDismiss = viewModel::dismissUpdate
                            )
                        }
                    }

                    proxyWarning?.let { warning ->
                        CompositionLocalProvider(LocalGlassBackdrop provides updateBackdrop) {
                            RootProxyWarningOverlay(
                                message = warning.message,
                                onRetry = warning.onRetry,
                                onDismiss = viewModel::dismissProxyWarning
                            )
                        }
                    }
                }
            }
        }

        window.decorView.postDelayed({
            CrashGuard.markBootHealthy(this)
        }, 1500L)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleDeepLink(intent)
    }

    private fun handleDeepLink(intent: Intent?) {
        if (intent == null) return
        val tab = intent.getStringExtra(ScnuNotifier.EXTRA_TARGET_TAB)
        val week = intent.getIntExtra(ScnuNotifier.EXTRA_TARGET_WEEK, -1).takeIf { it > 0 }
        val card = intent.getStringExtra(ScnuNotifier.EXTRA_TARGET_CARD)
        val openMessages = intent.getBooleanExtra(ScnuNotifier.EXTRA_OPEN_MESSAGES, false)
        if (tab != null || week != null || card != null || openMessages) {
            viewModel.submitDeepLink(DeepLinkTarget(tab = tab, week = week, card = card, openMessages = openMessages))
            intent.removeExtra(ScnuNotifier.EXTRA_TARGET_TAB)
            intent.removeExtra(ScnuNotifier.EXTRA_TARGET_WEEK)
            intent.removeExtra(ScnuNotifier.EXTRA_TARGET_CARD)
            intent.removeExtra(ScnuNotifier.EXTRA_OPEN_MESSAGES)
        }
    }

    private fun requestNotificationPermissionIfNeeded() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
        val granted = ContextCompat.checkSelfPermission(
            this,
            Manifest.permission.POST_NOTIFICATIONS
        ) == PackageManager.PERMISSION_GRANTED
        if (!granted) {
            notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}
