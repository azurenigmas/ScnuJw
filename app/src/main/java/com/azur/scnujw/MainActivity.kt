package com.azur.scnujw

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.enableEdgeToEdge
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.azur.scnujw.ui.ScnuRoot
import com.azur.scnujw.ui.SessionState
import com.azur.scnujw.ui.ScnuViewModel
import com.azur.scnujw.ui.UpdateState
import com.azur.scnujw.ui.components.LocalGlassBackdrop
import com.azur.scnujw.ui.components.RootUpdateOverlay
import com.azur.scnujw.ui.components.SessionHost
import com.azur.scnujw.ui.screens.LoginScreen
import com.azur.scnujw.ui.theme.ScnuTheme
import com.azur.scnujw.worker.AcademicSyncWorker
import com.kyant.backdrop.backdrops.layerBackdrop
import com.kyant.backdrop.backdrops.rememberLayerBackdrop

class MainActivity : ComponentActivity() {

    private val viewModel: ScnuViewModel by viewModels {
        ScnuViewModel.factory((application as ScnuApplication))
    }

    private val notificationPermission = registerForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        // 各系统版本统一沉浸：Android 14 及以下也让内容铺到状态栏下，与 15+ 强制沉浸的 inset 行为一致
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        requestNotificationPermissionIfNeeded()
        AcademicSyncWorker.schedule(this)

        setContent {
            ScnuTheme {
                val session by viewModel.session.collectAsStateWithLifecycle()
                val loginStage by viewModel.loginStage.collectAsStateWithLifecycle()
                val loginError by viewModel.loginError.collectAsStateWithLifecycle()
                val update by viewModel.update.collectAsStateWithLifecycle()
                val pendingRelease = when (val state = update) {
                    is UpdateState.Available -> state.release
                    is UpdateState.Downloading -> state.release
                    else -> null
                }
                val updateBackdrop = rememberLayerBackdrop()

                Box(modifier = Modifier.fillMaxSize()) {
                    val backdropModifier = if (pendingRelease != null) {
                        Modifier.layerBackdrop(updateBackdrop)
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

                    // 应用内更新：登录页与主界面之上统一显示，下载期间锁定
                    pendingRelease?.let { release ->
                        CompositionLocalProvider(LocalGlassBackdrop provides updateBackdrop) {
                            RootUpdateOverlay(
                                release = release,
                                currentVersion = viewModel.appVersion,
                                progress = (update as? UpdateState.Downloading)?.progress,
                                onDownload = { viewModel.downloadUpdate(release) },
                                onDismiss = viewModel::dismissUpdate
                            )
                        }
                    }
                }
            }
        }
    }

    private fun openSelectionWeb() {
        val intent = Intent(this, CourseSelectionActivity::class.java)
        startActivity(intent)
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
