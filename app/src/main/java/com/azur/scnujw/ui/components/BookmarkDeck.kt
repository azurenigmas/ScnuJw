package com.azur.scnujw.ui.components

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.material3.ExperimentalMaterial3ExpressiveApi
import androidx.compose.material3.LoadingIndicator
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import kotlinx.coroutines.delay
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.screens.BoundsRef
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType
import kotlin.math.PI
import kotlin.math.roundToInt
import kotlin.math.sin

/** 卡片 28dp 圆角（M3 shape extra-large）、18dp 内边距；内部元素圆角按「外圆角 - 内边距」取值。 */
private val DeckCardHeight = 248.dp
private val DeckAreaHeight = 276.dp
internal val DeckCorner = 28.dp
private val TabOverlap = 2.dp
private val TabActiveHeight = 34.dp
private val TabInactiveHeight = 29.dp
private val TabRowHeight = TabActiveHeight + TabOverlap

/** 区块标题：瑞士无衬线 20sp SemiBold，默认上 20dp / 下 12dp；右侧可选轻量状态说明或胶囊。 */
@Composable
fun DeckSectionTitle(
    text: String,
    modifier: Modifier = Modifier,
    top: Dp = 20.dp,
    trailing: (@Composable () -> Unit)? = null
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .padding(start = 20.dp, end = 20.dp, top = top, bottom = 12.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = text,
            style = ScnuType.Title,
            modifier = Modifier.weight(1f)
        )
        if (trailing != null) {
            Spacer(Modifier.width(12.dp))
            trailing()
        }
    }
}

private fun depthOf(index: Int, active: Int, count: Int): Int = (index - active + count) % count

/**
 * 实体文件夹书签 + 三层立体堆叠卡片。
 *
 * - 激活书签纯白、34dp，底部不画边框并向下延伸 2dp 与顶层主卡融为一体；未激活书签 #E6E6E1、29dp，退到主卡后方。
 * - 后层卡片依次使用 StackSurface1 / StackSurface2，以底边为原点缩放，只露出 12dp / 22dp 下沿，不倾斜、不画阴影。
 * - 换位：所有卡片的「景深」是连续值，由同一个弹簧驱动；被选中的卡片先从牌堆底部被抽出（下沉 + 侧移），
 *   在景深交叉点越过前卡，再弹回顶层。zIndex 与颜色、缩放、倾角都由连续景深推导，全程零 Alpha 闪烁。
 * - 所有动画值只在布局摆放 / 绘制阶段读取，不触发卡片内容重组。
 */
@Composable
fun BookmarkDeck(
    tabLabels: List<String>,
    activeIndex: Int,
    onSelectIndex: (Int) -> Unit,
    /** 传出顶层卡片静止矩形的读取函数：形变每帧读最新值，全屏期间卡片位移后收回仍落在真实位置。 */
    onExpandActive: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier,
    hideActive: Boolean = false,
    tabIndicators: List<Color?> = emptyList(),
    cardContent: @Composable (index: Int) -> Unit
) {
    val count = tabLabels.size
    val ambient = LocalAmbientBackdrop.current
    val cardShape = remember { RoundedCornerShape(DeckCorner) }
    // 顶层卡片的静止矩形：在任何变换层之前取值，不受按压缩放 / 换位影响，作为形变收回的落点
    val cardRect = remember { BoundsRef() }
    val cardHeightPx = with(LocalDensity.current) { DeckCardHeight.toPx() }

    // 连续景深：depth(i) = from[i] + (to[i] - from[i]) * swap
    val swap = remember { Animatable(1f) }
    val fromDepth = remember(count) { FloatArray(count) { depthOf(it, activeIndex, count).toFloat() } }
    val toDepth = remember(count) { FloatArray(count) { depthOf(it, activeIndex, count).toFloat() } }
    var mover by remember { mutableIntStateOf(-1) }

    LaunchedEffect(activeIndex, count) {
        val targets = FloatArray(count) { depthOf(it, activeIndex, count).toFloat() }
        if (targets.contentEquals(toDepth) && swap.value >= 1f) return@LaunchedEffect
        val t = swap.value
        for (i in 0 until count) fromDepth[i] = fromDepth[i] + (toDepth[i] - fromDepth[i]) * t
        targets.copyInto(toDepth)
        mover = activeIndex
        swap.snapTo(0f)
        swap.animateTo(1f, AppMotion.deckSwap())
        mover = -1
    }

    fun depthAt(i: Int): Float = fromDepth[i] + (toDepth[i] - fromDepth[i]) * swap.value
    fun liftAt(i: Int): Float = if (i == mover) sin(PI.toFloat() * swap.value.coerceIn(0f, 1f)) else 0f

    Column(modifier = modifier.fillMaxWidth()) {
        // 书签行：整体下移 2dp 并高于卡片，激活书签的延伸部分盖住主卡上边框
        Row(
            modifier = Modifier
                .zIndex(2f)
                .offset(y = TabOverlap)
                .fillMaxWidth()
                .height(TabRowHeight)
                .padding(start = 16.dp + 18.dp, end = 24.dp),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.Bottom
        ) {
            tabLabels.forEachIndexed { index, label ->
                DeckTab(
                    label = label,
                    selected = index == activeIndex,
                    indicator = tabIndicators.getOrNull(index),
                    onClick = { onSelectIndex(index) }
                )
            }
        }

        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(DeckAreaHeight)
                .padding(horizontal = 16.dp)
                .onGloballyPositioned { c ->
                    val p = c.positionInRoot()
                    cardRect.rect = Rect(p.x, p.y, p.x + c.size.width, p.y + cardHeightPx)
                },
            contentAlignment = Alignment.TopCenter
        ) {
            (0 until count).forEach { index ->
                val interaction = remember { MutableInteractionSource() }
                val pressed by interaction.collectIsPressedAsState()
                val press by animateFloatAsState(
                    targetValue = if (pressed && index == activeIndex) 0.985f else 1f,
                    animationSpec = AppMotion.microFeedback(),
                    label = "deckPress$index"
                )
                val hidden = hideActive && index == activeIndex

                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(DeckCardHeight)
                        .layout { measurable, constraints ->
                            val placeable = measurable.measure(constraints)
                            layout(placeable.width, placeable.height) {
                                val d = depthAt(index)
                                placeable.placeWithLayer(0, 0, zIndex = count - d) {
                                    val lift = liftAt(index)
                                    val s = (1f - 0.045f * d.coerceIn(0f, 2.4f)) * press
                                    transformOrigin = TransformOrigin(0.5f, 1f)
                                    scaleX = s
                                    scaleY = s
                                    // 静止时不倾斜，只在换位抽出途中有轻微转角
                                    rotationZ = lift * 2.2f
                                    translationY = (exposureForDepth(d) + lift * 30f).dp.toPx()
                                    translationX = (lift * 14f).dp.toPx()
                                    clip = false
                                }
                            }
                        }
                        // 毛玻璃表面：取环境光背景源；表面色与不透明度随景深加深，后层露边更实。
                        // 投影由玻璃绘制在形状外侧（半透明表面下不透出阴影），只有顶层有，被抽出的卡片途中短暂带影。
                        // 形变浮层盖住期间只隐藏内容，表面与投影保留：浮层用同源同参的玻璃整幅盖住表面，
                        // 投影在浮层外侧继续可见，收回移除浮层那一帧没有阴影突现。
                        // 不画内缘高光：浮层盖住时高光会被遮住，移除那一帧突然出现；边缘由 0.5dp 描边承担
                        .frostedGlass(
                            backdrop = ambient,
                            shape = { cardShape },
                            surface = {
                                val d = depthAt(index)
                                surfaceForDepth(d).copy(alpha = alphaForDepth(d))
                            },
                            highlightAlpha = { 0f },
                            shadowAlpha = {
                                ((1f - depthAt(index).coerceIn(0f, 1f)) + 0.6f * liftAt(index)).coerceAtMost(1f)
                            }
                        )
                        .deckCardStroke()
                        .clip(cardShape)
                        .clickable(interactionSource = interaction, indication = null) {
                            if (index == activeIndex) onExpandActive { cardRect.rect } else onSelectIndex(index)
                        }
                        .padding(18.dp)
                ) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .graphicsLayer { alpha = if (hidden) 0f else 1f }
                    ) {
                        cardContent(index)
                    }
                }
            }
        }
    }
}

internal fun Modifier.deckCardStroke(corner: Dp = DeckCorner): Modifier = drawWithContent {
    drawContent()
    val stroke = 0.5.dp.toPx()
    val radius = corner.toPx() - stroke / 2f
    drawRoundRect(
        color = ColorTokens.CardStroke,
        topLeft = Offset(stroke / 2f, stroke / 2f),
        size = Size(size.width - stroke, size.height - stroke),
        cornerRadius = CornerRadius(radius),
        style = Stroke(stroke)
    )
    // 顶部微高光线：模拟毛玻璃上缘受光面，起止各留出圆角区，不干扰书签接缝与形变收口
    val inset = (corner.toPx() * 0.9f).coerceAtMost(size.width * 0.25f)
    if (size.width > inset * 2f) {
        drawLine(
            brush = androidx.compose.ui.graphics.Brush.horizontalGradient(
                colors = listOf(Color.Transparent, ColorTokens.RimHighlight, Color.Transparent),
                startX = inset,
                endX = size.width - inset
            ),
            start = Offset(inset, stroke),
            end = Offset(size.width - inset, stroke),
            strokeWidth = 0.8.dp.toPx()
        )
    }
}

/** 景深 → 露出厚度（dp）：0 / 12 / 22。 */
private fun exposureForDepth(d: Float): Float = when {
    d <= 0f -> 0f
    d <= 1f -> 12f * d
    else -> 12f + 10f * (d - 1f)
}

/**
 * 景深 → 表面色：三层都用 CardSurface 白，层次只靠不透明度。
 * 旧版后层用 StackSurface1 / 2 灰，叠在玻璃上像一块实心灰板，读不出材质。
 */
private fun surfaceForDepth(@Suppress("UNUSED_PARAMETER") d: Float): Color = ColorTokens.CardSurface

/** 顶层玻璃表面不透明度；后层逐级加实，只露 12 / 22dp 的下沿仍读得出层次。 */
internal val DeckGlassAlpha: Float get() = ColorTokens.DeckGlassAlphaValue

/** 景深 → 表面不透明度：0.42 / 0.62 / 0.74。 */
private fun alphaForDepth(d: Float): Float = when {
    d <= 0f -> DeckGlassAlpha
    d <= 1f -> DeckGlassAlpha + (0.62f - DeckGlassAlpha) * d
    else -> 0.62f + 0.12f * (d - 1f).coerceAtMost(1f)
}

/**
 * 书签轮廓：上两角 10dp 圆角，底边平直。高度与底边位置由激活进度决定，只在绘制阶段读取。
 * 玻璃表面与描边共用这一份路径。
 */
private fun tabPath(size: Size, density: androidx.compose.ui.unit.Density, active: Float): Path = with(density) {
    val radius = 10.dp.toPx()
    val overlap = TabOverlap.toPx()
    val tabH = (TabInactiveHeight + (TabActiveHeight - TabInactiveHeight) * active).toPx()
    // 激活态向下延伸 2dp 与主卡融合；未激活态停在主卡上边缘之上
    val bottom = size.height - overlap * (1f - active)
    val top = (bottom - tabH - overlap * active).coerceAtLeast(0f)
    Path().apply {
        moveTo(0f, bottom)
        lineTo(0f, top + radius)
        arcTo(Rect(0f, top, radius * 2f, top + radius * 2f), 180f, 90f, false)
        lineTo(size.width - radius, top)
        arcTo(Rect(size.width - radius * 2f, top, size.width, top + radius * 2f), 270f, 90f, false)
        lineTo(size.width, bottom)
    }
}

/** 按值比较：激活进度不变时玻璃复用轮廓缓存，进度变化时重建。 */
private data class TabShape(private val active: Float) : Shape {
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: androidx.compose.ui.unit.Density): Outline =
        Outline.Generic(tabPath(size, density, active).apply { close() })
}

/**
 * 单个书签：高度、底色、文字色都由同一个弹簧值驱动，只在绘制阶段读取；无涟漪、无闪烁。
 */
@Composable
private fun DeckTab(label: String, selected: Boolean, indicator: Color? = null, onClick: () -> Unit) {
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val active by animateFloatAsState(
        targetValue = if (selected) 1f else 0f,
        animationSpec = AppMotion.segment(),
        label = "deckTab"
    )
    val press by animateFloatAsState(
        targetValue = if (pressed) 0.96f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "deckTabPress"
    )
    val textColor by animateColorAsState(
        targetValue = if (selected) ColorTokens.TextPrimary else ColorTokens.TextSecondary,
        animationSpec = AppMotion.segment(),
        label = "deckTabText"
    )
    val ambient = LocalAmbientBackdrop.current

    Box(
        modifier = Modifier
            .fillMaxHeight()
            .graphicsLayer {
                scaleX = press
                scaleY = press
                transformOrigin = TransformOrigin(0.5f, 1f)
            }
            // 方案 A：保留手绘书签轮廓，表面换成与主卡同源同参的毛玻璃。
            // 激活书签与主卡同色同不透明度，接缝处像素一致；未激活书签用 TabInactive 70%。
            // 书签不画投影和高光：二者沿整条轮廓绘制，会在与主卡相接的底边露出一条线
            .frostedGlass(
                backdrop = ambient,
                shape = { TabShape(active) },
                surface = {
                    lerp(
                        ColorTokens.CardSurface.copy(alpha = 0.28f),
                        ColorTokens.CardSurface.copy(alpha = DeckGlassAlpha),
                        active
                    )
                },
                highlightAlpha = { 0f },
                shadowAlpha = { 0f }
            )
            .drawBehind {
                // 只描顶边与两侧，底边不画
                drawPath(
                    path = tabPath(size, this, active),
                    color = ColorTokens.CardStroke,
                    style = Stroke(width = 0.5.dp.toPx())
                )
            }
            .clickable(interactionSource = interaction, indication = null, onClick = onClick)
            .padding(horizontal = 16.dp),
        contentAlignment = Alignment.BottomCenter
    ) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.graphicsLayer {
                // 文字始终居中于书签可见部分（主卡上沿之上），中心距底 = 延伸量 + 书签高 / 2
                val tabH = TabInactiveHeight + (TabActiveHeight - TabInactiveHeight) * active
                translationY = -(TabOverlap + tabH / 2f - 9.dp).toPx()
            }
        ) {
            Text(
                text = label,
                fontSize = 13.sp,
                lineHeight = 18.sp,
                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                color = textColor
            )
            if (indicator != null) {
                Spacer(Modifier.width(5.dp))
                Box(
                    modifier = Modifier
                        .size(5.dp)
                        .clip(androidx.compose.foundation.shape.CircleShape)
                        .background(indicator)
                )
            }
        }
    }
}

/**
 * 克制空状态：线性图标 + 单行状态文案。
 */
@Composable
fun DeckEmptyState(
    glyph: Glyph,
    text: String,
    modifier: Modifier = Modifier
) {
    Column(
        modifier = modifier.fillMaxSize(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        LinearGlyph(
            glyph = glyph,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(20.dp),
            strokeWidthDp = 1.2f
        )
        Spacer(Modifier.height(8.dp))
        Text(text = text, style = ScnuType.Subhead)
    }
}

/** 加载态：M3 Expressive LoadingIndicator（登录页同款形状变形指示器）+ 单行说明，版式与 [DeckEmptyState] 对齐。 */
@OptIn(ExperimentalMaterial3ExpressiveApi::class)
@Composable
fun DeckLoadingState(text: String, modifier: Modifier = Modifier) {
    val visible = delayedIndicator(true)
    Column(
        modifier = modifier.fillMaxSize(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        if (visible) {
            LoadingIndicator(modifier = Modifier.size(28.dp), color = ColorTokens.TextSecondary)
            Spacer(Modifier.height(4.dp))
            Text(text = text, style = ScnuType.Subhead)
        }
    }
}

@Composable
internal fun delayedIndicator(requested: Boolean): Boolean {
    var visible by remember(requested) { mutableStateOf(false) }
    LaunchedEffect(requested) {
        if (requested) {
            delay(300)
            visible = true
        }
    }
    return visible
}

internal enum class RetryStyle {
    /** 独立圆角卡片条：用于列表上方或设置页内，与卡片边线对齐 */
    CARD,
    /** 居中空态：用于整块区域无缓存且加载失败时 */
    CENTERED,
    /** 内嵌紧凑条：用于已带圆角外框的展开卡片内部（如成绩明细） */
    INLINE
}

@Composable
internal fun RetryStatus(
    message: String,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    loading: Boolean = false,
    style: RetryStyle = RetryStyle.CARD
) {
    when (style) {
        RetryStyle.CENTERED -> {
            Column(
                modifier = modifier
                    .fillMaxWidth()
                    .padding(horizontal = 32.dp, vertical = 20.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center
            ) {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(ColorTokens.GlassControl),
                    contentAlignment = Alignment.Center
                ) {
                    LinearGlyph(
                        glyph = Glyph.REFRESH,
                        tint = ColorTokens.TextSecondary,
                        modifier = Modifier.size(20.dp)
                    )
                }
                Spacer(Modifier.height(12.dp))
                Text(
                    text = message,
                    style = ScnuType.Subhead,
                    color = ColorTokens.TextSecondary,
                    textAlign = TextAlign.Center,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis
                )
                Spacer(Modifier.height(16.dp))
                RetryPillButton(
                    label = if (loading) "正在重试" else "重新加载",
                    enabled = !loading,
                    prominent = true,
                    onClick = onRetry
                )
            }
        }

        RetryStyle.INLINE -> {
            Row(
                modifier = modifier
                    .fillMaxWidth()
                    .padding(horizontal = 18.dp, vertical = 12.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(
                    text = message,
                    modifier = Modifier.weight(1f),
                    style = ScnuType.Subhead,
                    color = ColorTokens.TextSecondary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Spacer(Modifier.width(12.dp))
                RetryPillButton(
                    label = if (loading) "重试中" else "重试",
                    enabled = !loading,
                    prominent = false,
                    onClick = onRetry
                )
            }
        }

        RetryStyle.CARD -> {
            val shape = RoundedCornerShape(18.dp)
            Row(
                modifier = modifier
                    .fillMaxWidth()
                    .clip(shape)
                    .background(ColorTokens.CardSurface.copy(alpha = 0.88f))
                    .border(0.5.dp, ColorTokens.CardStroke, shape)
                    .padding(start = 14.dp, end = 12.dp, top = 12.dp, bottom = 12.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(
                    modifier = Modifier
                        .width(3.dp)
                        .height(24.dp)
                        .clip(CircleShape)
                        .background(ColorTokens.Danger.copy(alpha = 0.72f))
                )
                Spacer(Modifier.width(12.dp))
                Text(
                    text = message,
                    modifier = Modifier.weight(1f),
                    style = ScnuType.Subhead,
                    color = ColorTokens.TextPrimary,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis
                )
                Spacer(Modifier.width(12.dp))
                RetryPillButton(
                    label = if (loading) "同步中" else "重试",
                    enabled = !loading,
                    prominent = false,
                    onClick = onRetry
                )
            }
        }
    }
}

@Composable
private fun RetryPillButton(
    label: String,
    enabled: Boolean,
    prominent: Boolean,
    onClick: () -> Unit
) {
    val shape = if (prominent) CircleShape else RoundedCornerShape(10.dp)
    val bg = when {
        !enabled -> ColorTokens.GlassControl
        prominent -> ColorTokens.Ink
        else -> ColorTokens.GlassControl
    }
    val fg = when {
        !enabled -> ColorTokens.TextTertiary
        prominent -> ColorTokens.OnInk
        else -> ColorTokens.TextPrimary
    }
    Box(
        modifier = Modifier
            .heightIn(min = if (prominent) 38.dp else 34.dp)
            .clip(shape)
            .background(bg)
            .clickable(
                enabled = enabled,
                interactionSource = remember { MutableInteractionSource() },
                indication = null,
                onClick = onClick
            )
            .padding(
                horizontal = if (prominent) 22.dp else 14.dp,
                vertical = if (prominent) 9.dp else 7.dp
            ),
        contentAlignment = Alignment.Center
    ) {
        Text(
            text = label,
            fontSize = if (prominent) 13.5.sp else 13.sp,
            fontWeight = FontWeight.Medium,
            color = fg,
            maxLines = 1,
            softWrap = false
        )
    }
}

private enum class DeckPhase { LOADING, EMPTY, CONTENT }

/**
 * 卡片 / 全屏列表主体的三态：加载中 → 空状态 / 内容。
 * 数据未到时显示加载态而不是空状态；三态之间纵向推拉 + scale 0.95（spatialTransition），不淡入淡出。
 * [loading] 为 null 表示不在加载；[isEmpty] 为 false 时总是显示内容。
 */
@Composable
fun DeckBody(
    isEmpty: Boolean,
    loading: String?,
    glyph: Glyph,
    emptyText: String,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit
) {
    val phase = when {
        !isEmpty -> DeckPhase.CONTENT
        loading != null -> DeckPhase.LOADING
        else -> DeckPhase.EMPTY
    }
    // 退场中的加载态保留最后一句说明
    var shownLoading by remember { mutableStateOf("") }
    if (loading != null) shownLoading = loading
    AnimatedContent(
        targetState = phase,
        transitionSpec = {
            (slideInVertically(AppMotion.spatialTransition()) { it } +
                scaleIn(AppMotion.spatialTransition(), initialScale = 0.95f)) togetherWith
                (slideOutVertically(AppMotion.spatialTransition()) { -it } +
                    scaleOut(AppMotion.spatialTransition(), targetScale = 0.95f))
        },
        modifier = modifier
            .fillMaxSize()
            .clipToBounds(),
        label = "deckBody"
    ) { target ->
        when (target) {
            DeckPhase.LOADING -> DeckLoadingState(shownLoading)
            DeckPhase.EMPTY -> DeckEmptyState(glyph = glyph, text = emptyText)
            DeckPhase.CONTENT -> Box(Modifier.fillMaxSize()) { content() }
        }
    }
}

/** 只有加载 / 空两态（列表内容由调用方自己排）：用于全屏列表里的空位。 */
@Composable
fun DeckStatus(loading: String?, glyph: Glyph, emptyText: String, modifier: Modifier = Modifier) {
    DeckBody(isEmpty = true, loading = loading, glyph = glyph, emptyText = emptyText, modifier = modifier) {}
}

/**
 * 轻量分段控件（Linear / iOS 浮起风格）：
 * 外轨道 34dp / 内边距 3dp / 圆角 10dp / ControlTrack；
 * 滑块圆角 7dp（同心 10 - 3）/ 纯白 / 2dp 轻投影；滑动 spring(0.80, 420)。
 */
@Composable
fun MinimalSegmented(
    labels: List<String>,
    selectedIndex: Int,
    onSelect: (Int) -> Unit,
    modifier: Modifier = Modifier,
    segmentWidth: Dp = 68.dp
) {
    val position = remember { Animatable(selectedIndex.toFloat()) }
    LaunchedEffect(selectedIndex) {
        position.animateTo(selectedIndex.toFloat(), AppMotion.segment())
    }
    val cellWidth = segmentWidth.coerceAtLeast(48.dp)
    val stepPx = with(LocalDensity.current) { cellWidth.toPx() }
    val thumbShape = RoundedCornerShape(7.dp)
    val largeText = LocalDensity.current.fontScale >= 1.3f
    val trackHeight = if (largeText) 52.dp else 34.dp
    val thumbColor = if (ColorTokens.isDark) ColorTokens.GlassSelected else ColorTokens.CardSurface

    Box(
        modifier = modifier.selectableGroup(),
        contentAlignment = Alignment.Center
    ) {
        Box(
            modifier = Modifier
                .width(cellWidth * labels.size + 6.dp)
                .height(trackHeight)
                .clip(RoundedCornerShape(10.dp))
                .background(ColorTokens.GlassControl)
                .padding(3.dp)
        ) {
            Box(
                modifier = Modifier
                    .offset { IntOffset((position.value * stepPx).roundToInt(), 0) }
                    .width(cellWidth)
                    .fillMaxHeight()
                    .shadow(
                        elevation = if (ColorTokens.isDark) 0.dp else 2.dp,
                        shape = thumbShape,
                        ambientColor = Color.Black.copy(alpha = 0.08f),
                        spotColor = Color.Black.copy(alpha = 0.12f)
                    )
                    .background(thumbColor, thumbShape)
            )
        }
        Row(Modifier.padding(horizontal = 3.dp)) {
            labels.forEachIndexed { index, label ->
                val selected = index == selectedIndex
                val color by animateColorAsState(
                    targetValue = if (selected) ColorTokens.TextPrimary else ColorTokens.TextSecondary,
                    animationSpec = AppMotion.segment(),
                    label = "segText$index"
                )
                Box(
                    modifier = Modifier
                        .width(cellWidth)
                        .heightIn(min = maxOf(48.dp, trackHeight))
                        .selectable(
                            selected = selected,
                            interactionSource = remember { MutableInteractionSource() },
                            indication = null,
                            role = Role.Tab
                        ) { onSelect(index) },
                    contentAlignment = Alignment.Center
                ) {
                    Text(
                        text = label,
                        fontSize = 13.sp,
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                        color = color,
                        textAlign = TextAlign.Center,
                        maxLines = if (largeText) 2 else 1
                    )
                }
            }
        }
    }
}
