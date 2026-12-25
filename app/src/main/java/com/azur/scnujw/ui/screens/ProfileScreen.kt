package com.azur.scnujw.ui.screens

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.PowerManager
import android.provider.Settings
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsBottomHeight
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.app.NotificationManagerCompat
import androidx.lifecycle.compose.LifecycleResumeEffect
import com.azur.scnujw.data.AppThemeMode
import com.azur.scnujw.ui.components.DeckGlassAlpha
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.MinimalSegmented
import com.azur.scnujw.ui.components.RetryStatus
import com.azur.scnujw.ui.components.frostedGlass
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import com.kyant.backdrop.Backdrop
import kotlinx.coroutines.delay
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

private val RowDividerInset = 62.dp
private val BottomBarClearance = 124.dp
private val CardRadius = 24.dp
private val GroupRadius = 22.dp
private val StudentIdPattern = Regex("\\d{6,}")
private val BgTimeFormatter = DateTimeFormatter.ofPattern("MM-dd HH:mm", Locale.CHINA)

@Composable
fun SettingsScreen(
    studentName: String,
    studentId: String,
    termLabel: String,
    themeMode: AppThemeMode,
    onThemeModeChange: (AppThemeMode) -> Unit,
    moodleBound: Boolean,
    onOpenMoodleBind: () -> Unit,
    hideFreeDays: Boolean,
    onHideFreeDaysChange: (Boolean) -> Unit,
    notifyGrades: Boolean,
    onNotifyGradesChange: (Boolean) -> Unit,
    notifyExams: Boolean,
    onNotifyExamsChange: (Boolean) -> Unit,
    notifyMoodle: Boolean,
    onNotifyMoodleChange: (Boolean) -> Unit,
    notifyMessages: Boolean,
    onNotifyMessagesChange: (Boolean) -> Unit,
    onExportTimetable: () -> Unit,
    termStartLabel: String,
    onOpenDateCalibrator: () -> Unit,
    syncing: Boolean,
    lastSyncLabel: String,
    lastBgSyncAt: Long,
    lastBgSyncSummary: String,
    authBrokenReason: String,
    onSyncNow: () -> Unit,
    onLogout: () -> Unit,
    updateLabel: String,
    onCheckUpdate: () -> Unit,
    modifier: Modifier = Modifier,
    syncFailure: String? = null
) {
    val context = LocalContext.current
    var notificationsEnabled by remember { mutableStateOf(checkNotificationsEnabled(context)) }
    var ignoringBatteryOpt by remember { mutableStateOf(checkIgnoringBatteryOpt(context)) }

    LifecycleResumeEffect(Unit) {
        notificationsEnabled = checkNotificationsEnabled(context)
        ignoringBatteryOpt = checkIgnoringBatteryOpt(context)
        onPauseOrDispose { }
    }

    val bgLabel = when {
        lastBgSyncAt <= 0L -> "待调度"
        lastBgSyncSummary.isBlank() || lastBgSyncSummary == "正常" ->
            BgTimeFormatter.withZone(ZoneId.systemDefault()).format(Instant.ofEpochMilli(lastBgSyncAt))
        lastBgSyncSummary.contains("认证") ->
            "${BgTimeFormatter.withZone(ZoneId.systemDefault()).format(Instant.ofEpochMilli(lastBgSyncAt))} · 需重登"
        else ->
            "${BgTimeFormatter.withZone(ZoneId.systemDefault()).format(Instant.ofEpochMilli(lastBgSyncAt))} · 异常"
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp)
            .padding(bottom = BottomBarClearance)
    ) {
        // 页眉：与功能页完全同位、同字号（22sp Bold）+ 右侧学期状态胶囊
        ProfilePageHeader(
            termLabel = termLabel,
            syncing = syncing
        )

        IdentityCard(
            rawName = studentName,
            studentId = studentId,
            syncing = syncing,
            onSyncNow = onSyncNow
        )

        if (authBrokenReason.isNotBlank()) {
            Spacer(Modifier.height(10.dp))
            StatusAlertCard(
                title = "统一认证已失效",
                subtitle = authBrokenReason,
                actionLabel = "重新登录",
                accent = ColorTokens.Danger,
                onClick = onLogout
            )
        }

        if (!notificationsEnabled) {
            Spacer(Modifier.height(10.dp))
            StatusAlertCard(
                title = "系统通知权限未开启",
                subtitle = "开启后可及时收到新成绩、调停课与作业截止提醒",
                actionLabel = "去开启",
                accent = ColorTokens.UrgentAccent,
                onClick = { openNotificationSettings(context) }
            )
        }

        syncFailure?.let {
            Spacer(Modifier.height(10.dp))
            RetryStatus(
                message = it,
                onRetry = onSyncNow,
                loading = syncing
            )
        }

        GroupLabel(title = "外观")
        SettingsGroup {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 56.dp)
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                RowIcon(Glyph.THEME)
                Text(
                    text = "主题模式",
                    style = ProfileRowTitleStyle(),
                    modifier = Modifier.weight(1f)
                )
                MinimalSegmented(
                    labels = AppThemeMode.entries.map {
                        when (it) {
                            AppThemeMode.SYSTEM -> "系统"
                            AppThemeMode.LIGHT -> "浅色"
                            AppThemeMode.DARK -> "深色"
                        }
                    },
                    selectedIndex = AppThemeMode.entries.indexOf(themeMode).coerceAtLeast(0),
                    onSelect = { idx -> onThemeModeChange(AppThemeMode.entries[idx]) },
                    segmentWidth = 52.dp
                )
            }
        }

        GroupLabel(title = "课表")
        SettingsGroup {
            SwitchRow(Glyph.EYE_OFF, "隐藏无课的周末", hideFreeDays, onHideFreeDaysChange)
            RowDivider()
            ActionRow(Glyph.CALENDAR, "开学日期", termStartLabel, onClick = onOpenDateCalibrator)
            RowDivider()
            ActionRow(Glyph.EXPORT, "导出课表", onClick = onExportTimetable)
        }

        GroupLabel("账号与绑定")
        SettingsGroup {
            ActionRow(
                glyph = Glyph.KEY,
                title = "砺儒云绑定状态",
                value = if (moodleBound) "已绑定" else "未绑定",
                valueColor = if (moodleBound) ColorTokens.TextSecondary else ColorTokens.UrgentAccent,
                onClick = onOpenMoodleBind
            )
        }

        GroupLabel("通知")
        SettingsGroup {
            SwitchRow(Glyph.CHART, "新成绩发布", notifyGrades, onNotifyGradesChange)
            RowDivider()
            SwitchRow(Glyph.CLIPBOARD, "考试安排更新", notifyExams, onNotifyExamsChange)
            RowDivider()
            SwitchRow(Glyph.BELL, "砺儒云作业与公告", notifyMoodle, onNotifyMoodleChange)
            RowDivider()
            SwitchRow(Glyph.SWAP, "调课与停课提醒", notifyMessages, onNotifyMessagesChange)
        }

        GroupLabel("后台保活与通知诊断")
        SettingsGroup {
            ActionRow(
                glyph = Glyph.BELL,
                title = "系统通知权限",
                value = if (notificationsEnabled) "已开启" else "未开启",
                valueColor = if (notificationsEnabled) ColorTokens.TextSecondary else ColorTokens.UrgentAccent,
                onClick = { openNotificationSettings(context) }
            )
            RowDivider()
            ActionRow(
                glyph = Glyph.BATTERY,
                title = "忽略电池优化",
                value = if (ignoringBatteryOpt) "已忽略" else "去设置",
                valueColor = if (ignoringBatteryOpt) ColorTokens.TextSecondary else ColorTokens.UrgentAccent,
                onClick = { requestIgnoreBatteryOptimizations(context) }
            )
            RowDivider()
            ActionRow(
                glyph = Glyph.SHIELD,
                title = "自启动与后台运行",
                value = "系统管理",
                valueColor = ColorTokens.TextSecondary,
                onClick = { openAutostartOrAppDetails(context) }
            )
            RowDivider()
            InfoRow(glyph = Glyph.CLOCK, title = "后台巡检", value = bgLabel)
        }

        GroupLabel("关于")
        SettingsGroup {
            ActionRow(
                glyph = Glyph.DOWNLOAD,
                title = "检查更新",
                value = updateLabel,
                onClick = onCheckUpdate,
                valueColor = ColorTokens.TextSecondary
            )
        }

        Spacer(Modifier.height(24.dp))
        LogoutRow(onLogout = onLogout)
        Spacer(Modifier.windowInsetsBottomHeight(WindowInsets.navigationBars))
    }
}

@Composable
private fun ProfilePageHeader(
    termLabel: String,
    syncing: Boolean
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 4.dp, end = 4.dp, top = 18.dp, bottom = 14.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = "我的",
            style = ScnuType.Title.copy(
                fontSize = 22.sp,
                lineHeight = 28.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = (-0.4).sp
            ),
            modifier = Modifier.weight(1f)
        )
        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(12.dp))
                .background(ColorTokens.GlassControl)
                .padding(horizontal = 10.dp, vertical = 5.dp),
            contentAlignment = Alignment.Center
        ) {
            Text(
                text = if (syncing) "正在同步…" else termLabel,
                style = ScnuType.numeric(
                    fontSize = 11.5.sp,
                    fontWeight = FontWeight.Medium,
                    color = ColorTokens.TextSecondary,
                    lineHeight = 14.sp
                ),
                maxLines = 1
            )
        }
    }
}

@Composable
private fun ProfileRowTitleStyle() = ScnuType.Body.copy(
    fontSize = 15.sp,
    fontWeight = FontWeight.Medium,
    letterSpacing = (-0.1).sp,
    color = ColorTokens.TextPrimary
)

@Composable
private fun StatusAlertCard(
    title: String,
    subtitle: String,
    actionLabel: String,
    accent: Color,
    onClick: () -> Unit
) {
    val shape = RoundedCornerShape(GroupRadius)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(accent.copy(alpha = if (ColorTokens.isDark) 0.16f else 0.10f))
            .border(0.5.dp, accent.copy(alpha = 0.28f), shape)
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(title, fontSize = 14.5.sp, fontWeight = FontWeight.SemiBold, color = accent)
            Spacer(Modifier.height(2.dp))
            Text(subtitle, fontSize = 12.5.sp, fontWeight = FontWeight.Medium, color = ColorTokens.TextSecondary)
        }
        Spacer(Modifier.width(10.dp))
        Text(
            text = actionLabel,
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            color = accent
        )
    }
}

@Composable
private fun IdentityCard(
    rawName: String,
    studentId: String,
    syncing: Boolean,
    onSyncNow: () -> Unit
) {
    val shape = RoundedCornerShape(CardRadius)
    val name = remember(rawName) { rawName.replace(StudentIdPattern, "").trim() }
    val id = studentId.ifBlank { remember(rawName) { StudentIdPattern.find(rawName)?.value.orEmpty() } }
    val subtitle = if (name.isBlank() && id.isBlank()) "同步后显示姓名" else id

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .profileGlass(LocalAmbientBackdrop.current, shape)
            .padding(start = 20.dp, end = 16.dp, top = 18.dp, bottom = 18.dp)
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = name.ifBlank { "同学" },
                    fontSize = 24.sp,
                    lineHeight = 30.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.4).sp,
                    color = ColorTokens.TextPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (subtitle.isNotBlank()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = subtitle,
                        style = ScnuType.numeric(
                            fontSize = 13.sp,
                            fontWeight = FontWeight.Medium,
                            color = ColorTokens.TextSecondary
                        ),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            Spacer(Modifier.width(12.dp))
            TopBarRefreshButton(
                loading = syncing,
                onClick = onSyncNow,
                label = if (syncing) "正在同步" else "同步"
            )
        }
    }
}

@Composable
private fun GroupLabel(title: String) {
    Text(
        text = title,
        style = ScnuType.Overline.copy(
            fontSize = 13.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = 0.2.sp,
            color = ColorTokens.TextSecondary
        ),
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 4.dp, end = 4.dp, top = 22.dp, bottom = 10.dp)
    )
}

@Composable
private fun SettingsGroup(content: @Composable ColumnScope.() -> Unit) {
    val shape = RoundedCornerShape(GroupRadius)
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .profileGlass(LocalAmbientBackdrop.current, shape),
        content = content
    )
}

private fun Modifier.profileGlass(
    backdrop: Backdrop,
    shape: Shape,
    tint: () -> Float = { 0f },
    tintColor: Color = ColorTokens.Danger
): Modifier = this
    .frostedGlass(
        backdrop = backdrop,
        shape = { shape },
        surface = { lerp(ColorTokens.CardSurface.copy(alpha = DeckGlassAlpha), tintColor, tint()) },
        highlightAlpha = { 0f }
    )
    .border(0.5.dp, ColorTokens.CardStroke, shape)
    .clip(shape)

@Composable
private fun RowDivider() {
    HorizontalDivider(
        thickness = 0.5.dp,
        color = ColorTokens.Hairline,
        modifier = Modifier.padding(start = RowDividerInset)
    )
}

@Composable
private fun RowIcon(glyph: Glyph) {
    Box(
        modifier = Modifier
            .size(32.dp)
            .clip(RoundedCornerShape(10.dp))
            .background(ColorTokens.GlassControl),
        contentAlignment = Alignment.Center
    ) {
        LinearGlyph(
            glyph = glyph,
            tint = ColorTokens.TextPrimary.copy(alpha = 0.88f),
            modifier = Modifier.size(17.dp)
        )
    }
    Spacer(Modifier.width(14.dp))
}

@Composable
private fun pressScale(interaction: MutableInteractionSource): Float {
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.985f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "rowPress"
    )
    return scale
}

@Composable
private fun SwitchRow(glyph: Glyph, title: String, checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val scale = pressScale(interaction)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clickable(interactionSource = interaction, indication = null) { onCheckedChange(!checked) }
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RowIcon(glyph)
        Text(title, style = ProfileRowTitleStyle(), modifier = Modifier.weight(1f))
        MonoSwitch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
private fun ActionRow(
    glyph: Glyph,
    title: String,
    value: String? = null,
    onClick: () -> Unit,
    valueColor: Color = ColorTokens.TextSecondary
) {
    val interaction = remember { MutableInteractionSource() }
    val scale = pressScale(interaction)
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clickable(interactionSource = interaction, indication = null, onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RowIcon(glyph)
        Text(title, style = ProfileRowTitleStyle())
        if (value == null) {
            Spacer(Modifier.weight(1f))
        } else {
            Spacer(Modifier.width(12.dp))
            Text(
                text = value,
                style = ScnuType.numeric(
                    fontSize = 13.5.sp,
                    fontWeight = FontWeight.Medium,
                    color = valueColor
                ),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.End,
                modifier = Modifier.weight(1f)
            )
            Spacer(Modifier.width(6.dp))
        }
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(14.dp),
            strokeWidthDp = 1.5f
        )
    }
}

@Composable
private fun InfoRow(glyph: Glyph, title: String, value: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .padding(horizontal = 16.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RowIcon(glyph)
        Text(title, style = ProfileRowTitleStyle())
        Spacer(Modifier.width(12.dp))
        Text(
            text = value,
            style = ScnuType.numeric(
                fontSize = 13.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextSecondary
            ),
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.End,
            modifier = Modifier.weight(1f)
        )
    }
}

@Composable
private fun LogoutRow(onLogout: () -> Unit) {
    var armed by remember { mutableStateOf(false) }
    var leaving by remember { mutableStateOf(false) }
    LaunchedEffect(armed) {
        if (armed) {
            delay(3000)
            if (!leaving) armed = false
        }
    }
    val background by animateFloatAsState(
        targetValue = if (armed) 1f else 0f,
        animationSpec = AppMotion.statusArm(),
        label = "logoutArm"
    )
    val shape = RoundedCornerShape(GroupRadius)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 54.dp)
            .profileGlass(LocalAmbientBackdrop.current, shape, tint = { background })
            .clickable(
                interactionSource = remember { MutableInteractionSource() },
                indication = null
            ) {
                if (!leaving) {
                    val confirmed = armed
                    armed = true
                    if (confirmed) {
                        leaving = true
                        onLogout()
                    }
                }
            },
        contentAlignment = Alignment.Center
    ) {
        AnimatedContent(
            targetState = when {
                leaving -> 2
                armed -> 1
                else -> 0
            },
            transitionSpec = {
                slideInVertically(AppMotion.segment()) { it } togetherWith
                    slideOutVertically(AppMotion.segment()) { -it }
            },
            modifier = Modifier.clipToBounds(),
            label = "logoutText"
        ) { phase ->
            Text(
                text = when (phase) {
                    2 -> "正在退出"
                    1 -> "再次点击确认退出"
                    else -> "退出登录"
                },
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
                color = if (phase > 0) ColorTokens.OnInk else ColorTokens.Danger
            )
        }
    }
}

@Composable
private fun MonoSwitch(checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val position = remember { Animatable(if (checked) 1f else 0f) }
    LaunchedEffect(checked) {
        position.animateTo(if (checked) 1f else 0f, AppMotion.switchThumb())
    }
    val track by animateFloatAsState(
        targetValue = if (checked) 1f else 0f,
        animationSpec = AppMotion.switchTrack(),
        label = "switchTrack"
    )
    val thumbWidth by animateDpAsState(
        targetValue = if (pressed) 21.dp else 18.dp,
        animationSpec = AppMotion.microFeedback(),
        label = "switchThumbW"
    )
    val stretch = (kotlin.math.abs(position.velocity) * 0.04f).coerceIn(0f, 0.25f)

    val trackWidth = 40.dp
    val inset = 3.dp
    Box(
        modifier = Modifier
            .size(width = trackWidth, height = 24.dp)
            .clip(CircleShape)
            .background(lerp(ColorTokens.SwitchTrackOff, ColorTokens.SwitchOn, track))
            .clickable(interactionSource = interaction, indication = null) { onCheckedChange(!checked) },
        contentAlignment = Alignment.CenterStart
    ) {
        val travel = trackWidth - thumbWidth - inset * 2
        Box(
            modifier = Modifier
                .offset(x = inset + travel * position.value.coerceIn(-0.1f, 1.1f))
                .graphicsLayer {
                    scaleX = 1f + stretch
                    scaleY = 1f - stretch * 0.3f
                }
                .size(width = thumbWidth, height = 18.dp)
                .clip(CircleShape)
                .background(ColorTokens.SwitchThumb)
        )
    }
}

private fun checkNotificationsEnabled(context: Context): Boolean =
    runCatching { NotificationManagerCompat.from(context).areNotificationsEnabled() }.getOrDefault(true)

private fun checkIgnoringBatteryOpt(context: Context): Boolean {
    val pm = context.getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return false
    return runCatching { pm.isIgnoringBatteryOptimizations(context.packageName) }.getOrDefault(false)
}

private fun openNotificationSettings(context: Context) {
    val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
            putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
        }
    } else {
        Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
            data = Uri.fromParts("package", context.packageName, null)
        }
    }
    intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    runCatching { context.startActivity(intent) }
}

private fun requestIgnoreBatteryOptimizations(context: Context) {
    val intent = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
        data = Uri.parse("package:${context.packageName}")
        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
    runCatching { context.startActivity(intent) }.onFailure {
        openAppDetails(context)
    }
}

private fun openAutostartOrAppDetails(context: Context) {
    val oplusIntents = listOf(
        Intent().setComponent(ComponentName("com.coloros.safecenter", "com.coloros.safecenter.startupapp.StartupAppListActivity")),
        Intent().setComponent(ComponentName("com.oplus.battery", "com.oplus.powermanager.fuelgaue.PowerUsageModelActivity")),
        Intent().setComponent(ComponentName("com.oppo.safe", "com.oppo.safe.permission.startup.StartupAppListActivity"))
    )
    for (candidate in oplusIntents) {
        candidate.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (runCatching { context.startActivity(candidate) }.isSuccess) return
    }
    openAppDetails(context)
}

private fun openAppDetails(context: Context) {
    val intent = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
        data = Uri.fromParts("package", context.packageName, null)
        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
    }
    runCatching { context.startActivity(intent) }
}
