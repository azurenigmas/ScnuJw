package com.azur.scnujw.ui.screens

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.animateDpAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.spring
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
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
import com.azur.scnujw.ui.components.RetryStatus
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
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.graphics.Shape
import com.azur.scnujw.ui.components.DeckGlassAlpha
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.frostedGlass
import com.kyant.backdrop.Backdrop
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import kotlinx.coroutines.delay

/** 卡片外边距 16 + 行内边距 18 + 图标 18 + 图标间距 12 = 64；分隔线从图标右侧起，与文字对齐。 */
private val RowDividerInset = 48.dp

/** 悬浮导航胶囊 56 + 胶囊离底 18 + 余量 24；系统导航栏 / 手势条高度另外叠加。 */
private val BottomBarClearance = 98.dp

private val CardRadius = 20.dp
private val GroupRadius = 18.dp

/** 学号一般为 12 位数字；砺儒云 fullname 会把学号直接拼在姓名前，这里拆开。 */
private val StudentIdPattern = Regex("\\d{6,}")

/**
 * 「我的」页。
 *
 * 结构：标题「我的」→ 纯排版身份卡（无头像，右上角同步按钮）→ 带线性图标的分组设置项 → 退出登录。
 * 卡片与功能页卡片同材质：环境光毛玻璃 + 外侧投影 + 0.5dp 描边（见 [profileGlass]）；本页数字统一为无衬线 tnum。
 */
@Composable
fun SettingsScreen(
    studentName: String,
    studentId: String,
    termLabel: String,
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
    onSyncNow: () -> Unit,
    onLogout: () -> Unit,
    updateLabel: String,
    onCheckUpdate: () -> Unit,
    modifier: Modifier = Modifier,
    syncFailure: String? = null
) {
    // 页面背景（环境光）由 RootTabHost 铺满整页，这里不再画底色
    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
    ) {
        Text(
            text = "我的",
            style = ScnuType.Title,
            modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 20.dp, bottom = 10.dp)
        )

        IdentityCard(
            rawName = studentName,
            studentId = studentId,
            syncing = syncing,
            onSyncNow = onSyncNow
        )
        syncFailure?.let {
            RetryStatus(it, onRetry = onSyncNow, modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
        }

        GroupLabel("课表")
        SettingsGroup {
            SwitchRow(Glyph.EYE_OFF, "隐藏无课的周末", hideFreeDays, onHideFreeDaysChange)
            RowDivider()
            ActionRow(Glyph.CALENDAR, "开学日期", termStartLabel, onClick = onOpenDateCalibrator)
            RowDivider()
            // 底部面板选格式：日历文件（本地 .ics）/ PDF（教务服务端生成）
            ActionRow(
                glyph = Glyph.EXPORT,
                title = "导出课表",
                onClick = onExportTimetable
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

        GroupLabel("关于")
        SettingsGroup {
            // 手动检查入口：发现新版本时弹层，已是最新或失败走底部提示
            ActionRow(
                glyph = Glyph.DOWNLOAD,
                title = "检查更新",
                value = updateLabel,
                onClick = onCheckUpdate,
                valueColor = ColorTokens.TextTertiary
            )
        }

        // 砺儒小课堂密钥不在公开界面展示（输入面板代码保留，未挂入口）。
        // 同步入口已在身份卡右上角，这里只留一行弱化的同步时间说明
        if (syncFailure == null) {
            Text(
                text = if (syncing) "正在同步…" else lastSyncLabel,
                style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta),
                modifier = Modifier.padding(start = 34.dp, end = 34.dp, top = 8.dp)
            )
        }

        Spacer(Modifier.height(28.dp))
        LogoutRow(onLogout = onLogout)

        Spacer(Modifier.height(BottomBarClearance))
        Spacer(Modifier.windowInsetsBottomHeight(WindowInsets.navigationBars))
    }
}

/**
 * 身份卡显示当前账号的姓名和学号，右上角提供同步入口。
 */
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
    val subtitle = if (name.isBlank() && id.isBlank()) {
        "同步后显示姓名"
    } else {
        id
    }

    Column(
        modifier = Modifier
            .padding(horizontal = 16.dp)
            .fillMaxWidth()
            .profileGlass(LocalAmbientBackdrop.current, shape)
            .padding(start = 20.dp, end = 16.dp, top = 20.dp, bottom = 18.dp)
    ) {
        Row(verticalAlignment = Alignment.Top) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = name.ifBlank { "同学" },
                    fontSize = 26.sp,
                    lineHeight = 32.sp,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = (-0.5).sp,
                    color = ColorTokens.TextPrimary,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (subtitle.isNotBlank()) {
                    Spacer(Modifier.height(4.dp))
                    Text(
                        text = subtitle,
                        style = ScnuType.numeric(fontSize = 13.sp, color = ColorTokens.TextSecondary),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
            }
            Spacer(Modifier.width(12.dp))
            SyncButton(syncing = syncing, onClick = onSyncNow)
        }
    }
}

/**
 * 同步按钮：36dp 圆形，线性循环箭头。同步中匀速旋转；结束时弹簧转到最近的整圈落位。
 */
@Composable
private fun SyncButton(syncing: Boolean, onClick: () -> Unit) {
    TopBarRefreshButton(
        loading = syncing,
        onClick = onClick,
        label = if (syncing) "正在同步" else "同步"
    )
}

/** 分组标题：左缩进 34dp = 卡片外边距 16 + 行内边距 18，与行首图标左对齐。 */
@Composable
private fun GroupLabel(text: String) {
    Text(
        text = text,
        style = ScnuType.Overline,
        modifier = Modifier.padding(start = 34.dp, end = 34.dp, top = 28.dp, bottom = 8.dp)
    )
}

@Composable
private fun SettingsGroup(content: @Composable ColumnScope.() -> Unit) {
    val shape = RoundedCornerShape(GroupRadius)
    Column(
        modifier = Modifier
            .padding(horizontal = 16.dp)
            .fillMaxWidth()
            .profileGlass(LocalAmbientBackdrop.current, shape),
        content = content
    )
}

/**
 * 「我的」页卡片材质，与功能页卡片一致：取环境光背景源的毛玻璃（CardSurface × [DeckGlassAlpha]），
 * 投影画在形状外侧，不画内缘高光，边缘由 0.5dp 描边承担。
 * [tint] 为强调色 [tintColor] 的混入比例（退出登录确认态），只在绘制阶段读取，动画不触发重组。
 */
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

/** 内缩分隔线：从图标右侧开始，与行内文字左对齐。 */
@Composable
private fun RowDivider() {
    HorizontalDivider(
        thickness = 0.5.dp,
        color = ColorTokens.Hairline,
        modifier = Modifier.padding(start = RowDividerInset)
    )
}

/** 行首图标：统一 18dp、1.5dp 描边、次级色。 */
@Composable
private fun RowIcon(glyph: Glyph) {
    LinearGlyph(
        glyph = glyph,
        tint = ColorTokens.TextSecondary,
        modifier = Modifier.size(18.dp),
        strokeWidthDp = 1.5f
    )
    Spacer(Modifier.width(12.dp))
}

/** 按压时整行轻微下沉，作为统一的触控反馈。 */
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
            .height(52.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clickable(interactionSource = interaction, indication = null) { onCheckedChange(!checked) }
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RowIcon(glyph)
        Text(title, style = ScnuType.Body, modifier = Modifier.weight(1f))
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
            .height(52.dp)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clickable(interactionSource = interaction, indication = null, onClick = onClick)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RowIcon(glyph)
        Text(title, style = ScnuType.Body)
        if (value == null) {
            Spacer(Modifier.weight(1f))
        } else {
            Spacer(Modifier.width(12.dp))
            Text(
                text = value,
                style = ScnuType.numeric(fontSize = 14.sp, color = valueColor),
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

/** 只读信息行：无点击、无箭头。 */
@Composable
private fun InfoRow(glyph: Glyph, title: String, value: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(52.dp)
            .padding(horizontal = 18.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        RowIcon(glyph)
        Text(title, style = ScnuType.Body)
        Spacer(Modifier.width(12.dp))
        Text(
            text = value,
            style = ScnuType.numeric(fontSize = 14.sp, color = ColorTokens.TextTertiary),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.End,
            modifier = Modifier.weight(1f)
        )
    }
}

/** 退出登录：第一次点击变为确认态，3 秒内再次点击才退出。 */
@Composable
private fun LogoutRow(onLogout: () -> Unit) {
    var armed by remember { mutableStateOf(false) }
    // 已确认退出：保持红色并显示「正在退出」直到主界面下沉完成，不再被 3 秒计时复位，也不再响应点击
    var leaving by remember { mutableStateOf(false) }
    LaunchedEffect(armed) {
        if (armed) {
            delay(3000)
            if (!leaving) armed = false
        }
    }
    val background by animateFloatAsState(
        targetValue = if (armed) 1f else 0f,
        animationSpec = spring(dampingRatio = 0.9f, stiffness = 420f),
        label = "logoutArm"
    )
    val shape = RoundedCornerShape(GroupRadius)
    Box(
        modifier = Modifier
            .padding(horizontal = 16.dp)
            .fillMaxWidth()
            .height(52.dp)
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
        // 0 退出登录 → 1 再次点击确认退出 → 2 正在退出：同一套竖向滚动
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
                fontWeight = FontWeight.Medium,
                color = if (phase > 0) Color.White else ColorTokens.Danger
            )
        }
    }
}

/**
 * 开关：40×24，开启态深炭灰 [ColorTokens.SwitchOn]（不再用纯黑）。
 * 滑块弹簧移动，移动途中横向拉伸，按压时滑块变宽。
 */
@Composable
private fun MonoSwitch(checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val position = remember { Animatable(if (checked) 1f else 0f) }
    LaunchedEffect(checked) {
        position.animateTo(if (checked) 1f else 0f, spring(dampingRatio = 0.62f, stiffness = 520f))
    }
    val track by animateFloatAsState(
        targetValue = if (checked) 1f else 0f,
        animationSpec = spring(dampingRatio = 1f, stiffness = 420f),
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
            // 关闭态轨道用半透明黑，在玻璃卡片上不显出不透明灰块
            .background(lerp(Color.Black.copy(alpha = 0.10f), ColorTokens.SwitchOn, track))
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
                .background(Color.White)
        )
    }
}
