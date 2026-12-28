package com.azur.scnujw.ui.screens

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.CompositingStrategy
import com.azur.scnujw.ui.theme.CoursePalette
import kotlin.math.PI
import kotlin.math.sin
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.repeatOnLifecycle
import androidx.compose.runtime.State
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.LoadingIndicator
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.ui.LoginStage
import com.azur.scnujw.ui.components.GlassRenderPolicy
import com.azur.scnujw.ui.components.ambientBackground
import com.azur.scnujw.ui.components.liquidGlass
import com.azur.scnujw.ui.components.rememberSafeLayerBackdrop
import com.azur.scnujw.ui.components.safeLayerBackdrop
import com.kyant.backdrop.Backdrop
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

private val FieldHeight = 64.dp
private val PillWidth = 204.dp

private val WorkingStages = setOf(LoginStage.SSO, LoginStage.BIND_MOODLE, LoginStage.SYNC, LoginStage.DONE)

/**
 * 登录页。
 *
 * 结构：背景课表色块墙（与课表课程块同材质，倾斜铺开、缓慢漂浮）→ 顶部标题「SCNU 教务」→
 * 屏幕下部输入卡（两个占位输入框，发丝线分隔）→ 登录按钮。输入卡与按钮的液态玻璃折射身后色块。
 * - 进入时色块墙逐列升起，标题、输入卡、按钮依次上移入场（错峰弹簧）。
 * - 提交后按钮收成进度胶囊，竖向滚动展示「认证 → 绑定砺儒云 → 同步」三阶段，完成时逐笔画出对勾。
 * - 失败时胶囊弹回按钮，输入卡水平抖动并触感反馈，错误文案竖直滑入。
 */
@Composable
fun LoginScreen(
    stage: LoginStage,
    error: String?,
    onLogin: (String, String) -> Unit,
    onInputChange: () -> Unit,
    /** 为 false 时入场动画停在起点等待：退出登录时主界面下沉过半才开始错峰入场。 */
    entranceReady: Boolean = true,
    modifier: Modifier = Modifier
) {
    val glass = rememberSafeLayerBackdrop()
    Box(modifier = modifier.fillMaxSize()) {
        // 环境光与课表色块墙一起录入玻璃背景源，输入卡与按钮从这里取画面；安全渲染模式下跳过离屏合成色块墙
        Box(Modifier.fillMaxSize().safeLayerBackdrop(glass).ambientBackground()) {
            if (GlassRenderPolicy.useBackdrop) {
                CourseTileWall(ready = entranceReady, modifier = Modifier.fillMaxSize())
            }
        }
        LoginContent(stage, error, onLogin, onInputChange, glass, entranceReady)
    }
}

@Composable
private fun LoginContent(
    stage: LoginStage,
    error: String?,
    onLogin: (String, String) -> Unit,
    onInputChange: () -> Unit,
    glass: Backdrop,
    entranceReady: Boolean
) {
    var account by rememberSaveable { mutableStateOf("") }
    // 第二个输入框（认证口令）不写入 saved state
    var hiddenText by remember { mutableStateOf("") }
    val working = stage in WorkingStages
    val canSubmit = !working && account.isNotBlank() && hiddenText.isNotBlank()

    val focusManager = LocalFocusManager.current
    val haptic = LocalHapticFeedback.current
    val secondFocus = remember { FocusRequester() }
    val submit: () -> Unit = {
        if (canSubmit) {
            focusManager.clearFocus()
            onLogin(account, hiddenText)
        }
    }

    // 错峰入场：标题、输入卡、按钮
    val appear = remember { List(3) { Animatable(0f) } }
    LaunchedEffect(entranceReady) {
        if (!entranceReady) return@LaunchedEffect
        appear.forEachIndexed { i, a ->
            launch {
                delay(60L + 60L * i)
                a.animateTo(1f, AppMotion.spatialTransition())
            }
        }
    }

    // 失败抖动：以初速度驱动果冻弹簧，围绕 0 衰减振荡
    val shake = remember { Animatable(0f) }
    val reducedMotion = AppMotion.reduced()
    LaunchedEffect(stage, reducedMotion) {
        if (stage == LoginStage.FAILED) {
            shake.snapTo(0f)
            if (!reducedMotion) {
                haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                shake.animateTo(0f, AppMotion.jelly(), initialVelocity = 320f)
            }
        }
    }

    BoxWithConstraints(
        modifier = Modifier
            .fillMaxSize()
            .systemBarsPadding()
            .imePadding()
    ) {
        val minContentHeight = maxHeight
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .heightIn(min = minContentHeight)
                .padding(horizontal = 20.dp)
        ) {
        Spacer(Modifier.height(88.dp))

        Column(
            modifier = Modifier
                .padding(horizontal = 6.dp)
                .graphicsLayer { translationY = (1f - appear[0].value) * 16.dp.toPx() }
        ) {
            Text(
                text = "SCNU 教务",
                style = ScnuType.Title.copy(
                    // 24 / 32sp SemiBold：比页面标题大一档即可，不用展示级大字
                    fontSize = 24.sp,
                    lineHeight = 32.sp,
                    fontWeight = FontWeight.SemiBold,
                    letterSpacing = (-0.3).sp,
                    color = ColorTokens.TextPrimary
                )
            )
        }

        // 弹性空白把输入卡与按钮压到屏幕下部；键盘弹出时随 imePadding 一起上移
        Spacer(Modifier.weight(1f))

        // M3 shape extra-large 28dp，与功能页卡片一致
        val cardShape = RoundedCornerShape(28.dp)
        Column(
            modifier = Modifier
                .graphicsLayer {
                    translationY = (1f - appear[1].value) * 16.dp.toPx()
                    translationX = shake.value.dp.toPx()
                }
                .fillMaxWidth()
                // 液态玻璃输入卡：取环境光背景折射，白色表面保底可读性
                .liquidGlass(glass, cardShape, surface = ColorTokens.CardSurface, surfaceAlpha = 0.6f)
                .clip(cardShape)
        ) {
            FloatingField(
                value = account,
                onValueChange = { typed ->
                    account = typed.filterNot(Char::isWhitespace)
                    onInputChange()
                },
                label = "学号",
                keyboardType = KeyboardType.Number,
                imeAction = ImeAction.Next,
                onImeAction = { secondFocus.requestFocus() },
                enabled = !working
            )
            Box(
                modifier = Modifier
                    .padding(start = 18.dp)
                    .fillMaxWidth()
                    .height(0.5.dp)
                    .background(ColorTokens.Hairline)
            )
            FloatingField(
                value = hiddenText,
                onValueChange = { typed ->
                    hiddenText = typed
                    onInputChange()
                },
                label = "统一身份认证密码",
                keyboardType = KeyboardType.Password,
                imeAction = ImeAction.Done,
                onImeAction = submit,
                enabled = !working,
                concealable = true,
                focusRequester = secondFocus
            )
        }

        // 错误文案：竖直滑入 / 滑出
        AnimatedContent(
            targetState = error,
            transitionSpec = {
                slideInVertically(AppMotion.segment()) { -it } togetherWith
                    slideOutVertically(AppMotion.segment()) { it }
            },
            modifier = Modifier
                .fillMaxWidth()
                .clipToBounds(),
            label = "loginError"
        ) { text ->
            if (text.isNullOrBlank()) {
                Box(Modifier.fillMaxWidth())
            } else {
                Text(
                    text = text,
                    style = ScnuType.Caption.copy(fontSize = 13.sp, lineHeight = 18.sp, color = ColorTokens.Danger),
                    modifier = Modifier.padding(start = 6.dp, end = 6.dp, top = 12.dp)
                )
            }
        }

        Spacer(Modifier.height(28.dp))

        LoginActionButton(
            stage = stage,
            enabled = canSubmit,
            onClick = submit,
            glass = glass,
            modifier = Modifier.graphicsLayer { translationY = (1f - appear[2].value) * 16.dp.toPx() }
        )

        Spacer(Modifier.height(48.dp))
    }
    }
}

/**
 * 课表色块墙：每列为（列首偏移，单位节）+ 若干（色调序号, 占几节），列首错开，像一张真实课表。
 * 色块不带文字，只用课程色玻璃材质。
 */
private val WallColumns: List<Pair<Float, List<Pair<Int, Int>>>> = listOf(
    0.6f to listOf(0 to 2, 4 to 3, 6 to 2, 1 to 2, 3 to 3, 5 to 2),
    0f to listOf(3 to 3, 1 to 2, 5 to 2, 7 to 3, 2 to 2, 0 to 2),
    1.2f to listOf(2 to 2, 7 to 2, 0 to 3, 4 to 2, 6 to 2, 1 to 3),
    0.3f to listOf(5 to 3, 3 to 2, 4 to 2, 6 to 2, 0 to 3, 7 to 2),
    0.9f to listOf(1 to 2, 6 to 3, 2 to 2, 3 to 2, 5 to 3, 4 to 2)
)
private val WallUnit = 52.dp
private val WallGap = 8.dp

/** 与课表课程块同圆角，[courseTileGlass] 的描边按 12dp 绘制。 */
private val WallCorner = 12.dp

/**
 * 背景课表色块墙：倾斜 12° 并放大铺满屏幕，上缘渐隐进环境光，不压标题。
 * - 入场：逐列错峰升起（弹簧位移 + 透明度）。
 * - 静止：各列以不同相位上下漂浮 6dp，9 秒一周期；进度只在绘制阶段读取，不触发重组。
 * - 材质：课程色 base 62% + 纵向染色 + 顶部镜面高光 + 渐变描边，与课表课程块一致；不做实时模糊
 *   （身后只有柔和的环境光，模糊前后几乎无差别），玻璃感由输入卡的透镜折射色块来体现。
 */
@Composable
private fun CourseTileWall(ready: Boolean, modifier: Modifier = Modifier) {
    val rise = remember { List(WallColumns.size) { Animatable(0f) } }
    LaunchedEffect(ready) {
        if (!ready) return@LaunchedEffect
        rise.forEachIndexed { i, a ->
            launch {
                delay(50L * i)
                a.animateTo(1f, AppMotion.spatialTransition())
            }
        }
    }
    val lifecycleOwner = LocalLifecycleOwner.current
    var isResumed by remember { mutableStateOf(true) }
    LaunchedEffect(lifecycleOwner) {
        lifecycleOwner.repeatOnLifecycle(Lifecycle.State.RESUMED) {
            isResumed = true
            try {
                kotlinx.coroutines.awaitCancellation()
            } finally {
                isResumed = false
            }
        }
    }
    val imeVisible = WindowInsets.ime.getBottom(LocalDensity.current) > 0
    val animateDrift = !AppMotion.reduced() && isResumed && !imeVisible
    val drift = if (animateDrift) rememberInfiniteTransition(label = "wallDrift").animateFloat(
        initialValue = 0f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(durationMillis = 9000, easing = LinearEasing)),
        label = "wallDriftPhase"
    ) else null
    val shape = RoundedCornerShape(WallCorner)

    Row(
        modifier = modifier
            .graphicsLayer {
                rotationZ = -12f
                scaleX = 1.3f
                scaleY = 1.3f
                compositingStrategy = CompositingStrategy.Offscreen
            }
            .drawWithContent {
                drawContent()
                drawRect(
                    brush = Brush.verticalGradient(
                        0f to Color.Transparent,
                        0.36f to Color.Black,
                        1f to Color.Black
                    ),
                    blendMode = BlendMode.DstIn
                )
            }
            .padding(horizontal = WallGap),
        horizontalArrangement = Arrangement.spacedBy(WallGap)
    ) {
        WallColumns.forEachIndexed { c, (lead, tiles) ->
            Column(
                modifier = Modifier
                    .weight(1f)
                    .graphicsLayer {
                        val r = rise[c].value
                        val wave = if (drift == null) 0f else sin((drift.value + c * 0.21f) * 2f * PI.toFloat())
                        translationY = (1f - r) * 72.dp.toPx() + wave * 6.dp.toPx()
                        alpha = r.coerceIn(0f, 1f)
                    },
                verticalArrangement = Arrangement.spacedBy(WallGap)
            ) {
                Spacer(Modifier.height(WallUnit * lead))
                tiles.forEach { (toneIndex, span) ->
                    val tone = CoursePalette.tone(toneIndex)
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(WallUnit * span + WallGap * (span - 1))
                            .clip(shape)
                            .background(tone.base.copy(alpha = TileGlassAlpha))
                            .courseTileGlass(tone)
                    )
                }
            }
        }
    }
}

/**
 * 登录按钮 ↔ 进度胶囊：宽度从满宽弹簧收到 [PillWidth]（只在布局阶段读取进度），
 * 胶囊内阶段文案竖向滚动；完成时逐笔画出对勾。
 */
@Composable
private fun LoginActionButton(
    stage: LoginStage,
    enabled: Boolean,
    onClick: () -> Unit,
    glass: Backdrop,
    modifier: Modifier = Modifier
) {
    val working = stage in WorkingStages
    val morph by animateFloatAsState(
        targetValue = if (working) 1f else 0f,
        animationSpec = AppMotion.spatialTransition(),
        label = "loginMorph"
    )
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val pressScale by animateFloatAsState(
        targetValue = if (pressed && !working) 0.97f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "loginPress"
    )
    val pillPx = with(LocalDensity.current) { PillWidth.roundToPx() }

    Box(
        modifier = modifier
            .fillMaxWidth()
            .height(52.dp),
        contentAlignment = Alignment.Center
    ) {
        Box(
            modifier = Modifier
                .layout { measurable, constraints ->
                    val full = constraints.maxWidth
                    val narrow = pillPx.coerceAtMost(full)
                    val w = (full + (narrow - full) * morph).roundToInt().coerceIn(narrow, full)
                    val placeable = measurable.measure(Constraints.fixed(w, constraints.maxHeight))
                    layout(placeable.width, placeable.height) { placeable.place(0, 0) }
                }
                .graphicsLayer {
                    scaleX = pressScale
                    scaleY = pressScale
                }
                // 与输入卡同一套液态玻璃；可否提交只体现在文字颜色上
                .liquidGlass(glass, RoundedCornerShape(26.dp), surface = ColorTokens.CardSurface, surfaceAlpha = 0.6f)
                .clip(RoundedCornerShape(26.dp))
                .clickable(
                    interactionSource = interaction,
                    indication = null,
                    enabled = enabled && !working,
                    onClick = onClick
                ),
            contentAlignment = Alignment.Center
        ) {
            AnimatedContent(
                targetState = if (stage == LoginStage.FAILED) LoginStage.IDLE else stage,
                transitionSpec = {
                    slideInVertically(AppMotion.segment()) { it } togetherWith
                        slideOutVertically(AppMotion.segment()) { -it }
                },
                modifier = Modifier.clipToBounds(),
                label = "loginStage"
            ) { shown ->
                when (shown) {
                    LoginStage.DONE -> Row(verticalAlignment = Alignment.CenterVertically) {
                        DrawnCheck()
                        Spacer(Modifier.width(6.dp))
                        Text("已完成", style = buttonText(ColorTokens.TextPrimary))
                    }

                    LoginStage.SSO -> WorkingLabel("正在认证 · 1/3")
                    LoginStage.BIND_MOODLE -> WorkingLabel("绑定砺儒云 · 2/3")
                    LoginStage.SYNC -> WorkingLabel("同步数据 · 3/3")
                    else -> Text(
                        text = "登录",
                        style = buttonText(if (enabled) ColorTokens.TextPrimary else ColorTokens.TextTertiary)
                    )
                }
            }
        }
    }
}

/** 进行中阶段：M3 Expressive LoadingIndicator（形状变形指示器）+ 阶段文案。 */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
private fun WorkingLabel(text: String) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        LoadingIndicator(modifier = Modifier.size(22.dp), color = ColorTokens.TextPrimary)
        Spacer(Modifier.width(6.dp))
        Text(text, style = buttonText(ColorTokens.TextPrimary))
    }
}

private fun buttonText(color: Color) =
    ScnuType.numeric(fontSize = 15.sp, fontWeight = FontWeight.SemiBold, color = color, lineHeight = 20.sp)

/** 对勾逐笔画出（临界阻尼弹簧，不过冲）。 */
@Composable
private fun DrawnCheck() {
    val draw = remember { Animatable(0f) }
    LaunchedEffect(Unit) { draw.animateTo(1f, AppMotion.morphClose()) }
    LinearGlyph(
        glyph = Glyph.CHECK,
        tint = ColorTokens.TextPrimary,
        modifier = Modifier.size(18.dp),
        strokeWidthDp = 2f,
        progress = draw.value
    )
}

/**
 * 输入框：空时显示 18sp 占位文字，输入后占位消失；文字纵向居中，不做浮动标签，不画聚焦下划线。
 * 右侧：有内容且聚焦时弹出清除按钮；[concealable] 时常驻显示 / 隐藏切换。
 */
@Composable
private fun FloatingField(
    value: String,
    onValueChange: (String) -> Unit,
    label: String,
    keyboardType: KeyboardType,
    imeAction: ImeAction,
    onImeAction: () -> Unit,
    enabled: Boolean,
    concealable: Boolean = false,
    focusRequester: FocusRequester? = null
) {
    var focused by remember { mutableStateOf(false) }
    var revealed by remember { mutableStateOf(false) }
    val trailingInset = if (concealable) 88.dp else 52.dp

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .height(FieldHeight)
    ) {
        // 纯占位：输入后即消失，不上浮、不缩小
        if (value.isEmpty()) {
            Text(
                text = label,
                style = ScnuType.Body.copy(fontSize = 18.sp, lineHeight = 24.sp, color = ColorTokens.TextTertiary),
                maxLines = 1,
                modifier = Modifier
                    .align(Alignment.CenterStart)
                    .padding(start = 18.dp)
            )
        }

        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            enabled = enabled,
            singleLine = true,
            textStyle = ScnuType.Body.copy(fontSize = 18.sp, lineHeight = 24.sp, color = ColorTokens.TextPrimary),
            cursorBrush = SolidColor(ColorTokens.TextPrimary),
            visualTransformation = if (concealable && !revealed) PasswordVisualTransformation() else VisualTransformation.None,
            keyboardOptions = KeyboardOptions(keyboardType = keyboardType, imeAction = imeAction),
            keyboardActions = KeyboardActions(
                onNext = { onImeAction() },
                onDone = { onImeAction() }
            ),
            modifier = Modifier
                .fillMaxSize()
                .semantics { contentDescription = label }
                .then(if (focusRequester != null) Modifier.focusRequester(focusRequester) else Modifier)
                .onFocusChanged { focused = it.isFocused },
            decorationBox = { inner ->
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(start = 18.dp, end = trailingInset),
                    contentAlignment = Alignment.CenterStart
                ) {
                    inner()
                }
            }
        )

        Row(
            modifier = Modifier
                .align(Alignment.CenterEnd)
                .padding(end = 8.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            AnimatedVisibility(
                visible = enabled && focused && value.isNotEmpty(),
                enter = scaleIn(AppMotion.microFeedback()),
                exit = scaleOut(AppMotion.microFeedback())
            ) {
                FieldIcon(label = if (concealable) "清除密码" else "清除学号", onClick = { onValueChange("") }) {
                    LinearGlyph(
                        glyph = Glyph.CLOSE,
                        tint = ColorTokens.TextTertiary,
                        modifier = Modifier.size(14.dp),
                        strokeWidthDp = 1.6f
                    )
                }
            }
            if (concealable) {
                val shown by animateFloatAsState(
                    targetValue = if (revealed) 1f else 0f,
                    animationSpec = AppMotion.microFeedback(),
                    label = "eyeSwap"
                )
                FieldIcon(
                    label = if (revealed) "隐藏密码" else "显示密码",
                    onClick = { revealed = !revealed }
                ) {
                    // 隐藏时显示「睁眼」（点按显示），显示时显示「闭眼」（点按隐藏），两枚图标弹簧缩放交替
                    LinearGlyph(
                        glyph = Glyph.EYE,
                        tint = ColorTokens.TextSecondary,
                        modifier = Modifier
                            .size(18.dp)
                            .graphicsLayer {
                                scaleX = 1f - shown
                                scaleY = 1f - shown
                            }
                    )
                    LinearGlyph(
                        glyph = Glyph.EYE_OFF,
                        tint = ColorTokens.TextSecondary,
                        modifier = Modifier
                            .size(18.dp)
                            .graphicsLayer {
                                scaleX = shown
                                scaleY = shown
                            }
                    )
                }
            }
        }

    }
}

@Composable
private fun FieldIcon(label: String, onClick: () -> Unit, content: @Composable BoxScope.() -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.86f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "fieldIcon"
    )
    Box(
        modifier = Modifier
            .size(48.dp)
            .semantics { contentDescription = label }
            .clickable(interactionSource = interaction, indication = null, role = Role.Button, onClick = onClick)
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .clip(CircleShape),
        contentAlignment = Alignment.Center,
        content = content
    )
}
