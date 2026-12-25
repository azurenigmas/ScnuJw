package com.azur.scnujw.ui.components

import androidx.activity.BackEventCompat
import androidx.activity.compose.PredictiveBackHandler
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.AnimationVector1D
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.GraphicsLayerScope
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInParent
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import com.azur.scnujw.ui.theme.AppMotion
import com.kyant.backdrop.Backdrop
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlin.coroutines.cancellation.CancellationException
import kotlin.math.max
import kotlin.math.roundToInt

/**
 * 浮层关闭句柄：调用后播放收回动画，动画真正结束才回传 onDismissed。
 */
fun interface OverlayClose {
    fun close()
}

/** 起始几何的回退方式（没有来源元素时）。 */
enum class MorphFallback { SCALE, FROM_BOTTOM }

/**
 * 无起始内容时的「交接区」：形变进度低于该值时浮层整体淡出，来源元素在下方原位显示。
 * 仅用于没有 [MorphOverlay] startContent 的调用方（如课程块详情）。
 */
private const val HandoffEnd = 0.12f

/** 起始 / 结束内容交叉淡化区间，取 MDC MaterialContainerTransform 默认阈值 0 – 0.25。 */
private const val FadeEnd = 0.25f
private const val CloseContentHandoff = 0.78f
private const val ClosePreviewFull = 0.56f

/** 预测性返回：手势拉满时，形变进度回退的比例（跟手缩小）。 */
private const val BackShrink = 0.12f

/**
 * 容器形变浮层（Container Transform）。
 *
 * 1. 遮罩只做 alpha 渐变，与形变进度绑定。
 * 2. 同一个 Animatable 驱动展开、收回与预测性返回；animateTo(0) 返回即动画结束，再回传 onDismissed。
 * 3. 内容只测量一次，之后全部走 graphicsLayer（缩放 / 平移 / 圆角裁切），不触发重排。
 * 4. 提供 [startContent] 时按 MaterialContainerTransform 的做法：浮层同时承载起始内容（按来源尺寸测量）
 *    与结束内容（按全屏测量），两者按容器当前宽度等比缩放、顶部对齐。打开时在进度 0 – 0.25 内交接，
 *    收回时先收掉详情内容，再显示卡片预览，避免全屏文字留在已缩小的卡片里。
 *    进度为 0 时浮层画面与来源元素逐像素一致，收回结束的同一帧移除浮层、显示来源，没有整体淡出。
 * 5. 未提供 [startContent] 时沿用交接区方案，通过 [onCoverChange] 告知调用方何时隐藏 / 显示来源。
 */
@Composable
fun MorphOverlay(
    origin: Rect?,
    onDismissed: () -> Unit,
    containerModifier: Modifier,
    modifier: Modifier = Modifier,
    /** 来源矩形的实时读取（只用位置，尺寸仍取 [origin]）：来源在浮层打开期间移动时，收回落到它的最新位置。 */
    liveOrigin: (() -> Rect)? = null,
    containerColor: Color = Color.White,
    containerColorEnd: Color = containerColor,
    /**
     * 容器玻璃背景源：提供时容器表面改为毛玻璃，参数与来源元素（功能页卡片）相同，进度 0 时两者像素一致；
     * 表面色在 [containerColor] → [containerColorEnd] 之间按进度插值。终点不透明时完全展开后切回实底、不再每帧模糊；
     * 终点半透明（弹出面板）则全程保持毛玻璃。
     */
    containerGlass: Backdrop? = null,
    /**
     * 弹出面板：容器改用 [glassPanel]（catalog Dialog 材质），遮罩改用 [PanelDim]（忽略 [scrimAlpha]）。
     * 需同时提供 [containerGlass]。
     */
    glassPanel: Boolean = false,
    veilColor: Color? = Color.White,
    scrimAlpha: Float = 0.34f,
    startCorner: Dp = 20.dp,
    endCorner: Dp = 0.dp,
    elevation: Dp = 0.dp,
    contentAlignment: Alignment = Alignment.Center,
    fallback: MorphFallback = MorphFallback.SCALE,
    dismissOnScrimTap: Boolean = true,
    /** 返回手势拦截器：返回 true 表示调用方已接管（例如弹出放弃未保存内容确认框），浮层保持打开。 */
    onBackIntercept: (() -> Boolean)? = null,
    onCoverChange: ((covering: Boolean) -> Unit)? = null,
    extraTranslationY: () -> Float = { 0f },
    /** 形变进度；调用方可提升出去，让浮层之外的元素（如底栏）在绘制阶段跟随同一进度。 */
    progress: Animatable<Float, AnimationVector1D> = remember {
        Animatable(0f, visibilityThreshold = AppMotion.PreciseThreshold)
    },
    startContent: (@Composable BoxScope.() -> Unit)? = null,
    content: @Composable BoxScope.(close: OverlayClose) -> Unit
) {
    val scope = rememberCoroutineScope()
    var hostOrigin by remember { mutableStateOf<Offset?>(null) }
    var target by remember { mutableStateOf<Rect?>(null) }
    var closing by remember { mutableStateOf(false) }
    var closeStart by remember { mutableStateOf(1f) }
    val latestDismiss by rememberUpdatedState(onDismissed)
    val latestCover by rememberUpdatedState(onCoverChange)
    val latestBackIntercept by rememberUpdatedState(onBackIntercept)
    val morphStart = startContent != null && origin != null

    val close = remember {
        OverlayClose {
            if (!closing) {
                closeStart = progress.value.coerceIn(0f, 1f)
                closing = true
                scope.launch {
                    progress.animateTo(0f, AppMotion.precise(AppMotion.morphClose()))
                    // 同一帧：显示来源 + 移除浮层
                    latestCover?.invoke(false)
                    latestDismiss()
                }
            }
        }
    }

    val ready = target != null && hostOrigin != null
    LaunchedEffect(ready) {
        if (ready && !closing) {
            // 有起始内容时浮层首帧即与来源重合，可立即隐藏来源
            if (morphStart) latestCover?.invoke(true)
            progress.animateTo(1f, AppMotion.precise(AppMotion.morphOpen()))
        }
    }
    if (!morphStart) {
        // 交接区方案：只在越过交接区边界时回调一次
        LaunchedEffect(Unit) {
            snapshotFlow { progress.value > HandoffEnd }
                .distinctUntilChanged()
                .collect { covering -> latestCover?.invoke(covering) }
        }
    }

    // 预测性返回：手势跟手回退形变进度；松手按当前进度续播收回，取消则弹回展开态
    PredictiveBackHandler(enabled = !closing) { events: Flow<BackEventCompat> ->
        val base = progress.value
        try {
            events.collect { e -> progress.snapTo(base * (1f - BackShrink * e.progress)) }
            if (latestBackIntercept?.invoke() == true) {
                scope.launch {
                    if (!closing) progress.animateTo(1f, AppMotion.precise(AppMotion.morphOpen()))
                }
            } else {
                close.close()
            }
        } catch (e: CancellationException) {
            scope.launch {
                if (!closing) progress.animateTo(1f, AppMotion.precise(AppMotion.morphOpen()))
            }
            throw e
        }
    }

    fun detailAlpha(p: Float): Float = if (closing && closeStart > FadeEnd) {
        ((p / closeStart - CloseContentHandoff) / (1f - CloseContentHandoff)).coerceIn(0f, 1f)
    } else {
        (p / FadeEnd).coerceIn(0f, 1f)
    }

    fun previewAlpha(p: Float): Float = if (closing && closeStart > FadeEnd) {
        ((CloseContentHandoff - p / closeStart) / (CloseContentHandoff - ClosePreviewFull)).coerceIn(0f, 1f)
    } else {
        1f - detailAlpha(p)
    }

    // 预览常驻组合；只在可见时放置。
    val showStart by remember { derivedStateOf { previewAlpha(progress.value) > 0f } }
    val showDetail by remember { derivedStateOf { detailAlpha(progress.value) > 0f } }
    // 终点不透明：玻璃只在形变途中启用，完全展开后切回实底；终点半透明：全程保持毛玻璃
    val glassOn by remember { derivedStateOf { progress.value < 1f } }
    // 先判终点透明度：半透明面板（课程详情等）短路、不读 glassOn。否则展开弹簧在终点过冲越过 1 再回落时，
    // glassOn 连翻三次，每次都重组并重建玻璃修饰符（模糊 + 透镜），收尾处圆角会顿一下
    val glass = containerGlass?.takeIf { containerColorEnd.alpha < 1f || glassOn }
    val density = LocalDensity.current

    /**
     * 容器当前圆角（本地坐标，已除缩放）。图层裁切与面板玻璃各自按当前进度现场计算，不经缓存中转：
     * 旧做法由图层块写入、玻璃绘制时读取，两者执行顺序不定，玻璃会拿到上一帧的圆角，
     * 展开停下后高光边与裁切边对不上（此前靠终点那次重组重建玻璃才碰巧对齐）。
     */
    fun currentRadius(): Float = with(density) {
        val t = target
        val host = hostOrigin
        if (t == null || host == null) return@with startCorner.toPx()
        val o = (liveOrigin?.invoke() ?: origin)?.translate(-host.x, -host.y) ?: when (fallback) {
            MorphFallback.SCALE -> scaledRect(t, 0.9f)
            MorphFallback.FROM_BOTTOM -> t.translate(0f, t.height + 48.dp.toPx())
        }
        val p = progress.value
        lerpF(startCorner.toPx(), endCorner.toPx(), p.coerceIn(0f, 1f)) / morphFrame(o, t, p).scale
    }

    val glassTransformsContainer = morphStart && glass != null && !glassPanel
    val transform: GraphicsLayerScope.() -> Unit = transform@{
        val t = target
        val host = hostOrigin
        if (t == null || host == null) {
            alpha = 0f
            return@transform
        }
        val o = (liveOrigin?.invoke() ?: origin)?.translate(-host.x, -host.y) ?: when (fallback) {
            MorphFallback.SCALE -> scaledRect(t, 0.9f)
            MorphFallback.FROM_BOTTOM -> t.translate(0f, t.height + 48.dp.toPx())
        }
        val p = progress.value
        val f = morphFrame(o, t, p)

        transformOrigin = TransformOrigin(0f, 0f)
        scaleX = f.scale
        scaleY = f.scale
        translationX = f.left - t.left - f.clipLeft * f.scale
        translationY = f.top - t.top + extraTranslationY()

        val radius = lerpF(startCorner.toPx(), endCorner.toPx(), p.coerceIn(0f, 1f)) / f.scale
        shape = MorphClipShape(f.clipLeft, f.clipWidth, f.clipHeight, radius)
        clip = true
        // 半透明玻璃表面下会透出系统投影，玻璃容器不画投影，靠遮罩与模糊区分层级
        shadowElevation = if (glass != null) 0f else elevation.toPx() * p.coerceIn(0f, 1f)
        alpha = when {
            morphStart -> 1f
            origin == null && fallback == MorphFallback.SCALE -> p.coerceIn(0f, 1f)
            origin != null -> (p / HandoffEnd).coerceIn(0f, 1f)
            else -> 1f
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .onGloballyPositioned { hostOrigin = it.positionInRoot() }
    ) {
        // 遮罩：只做透明度，跟随形变进度
        Box(
            modifier = Modifier
                .fillMaxSize()
                .graphicsLayer { alpha = progress.value.coerceIn(0f, 1f) }
                .background(if (glassPanel) PanelDim else Color.Black.copy(alpha = scrimAlpha))
                .pointerInput(dismissOnScrimTap) {
                    detectTapGestures { if (dismissOnScrimTap) close.close() }
                }
        )

        Box(modifier = Modifier.fillMaxSize(), contentAlignment = contentAlignment) {
            Box(
                modifier = containerModifier
                    .onGloballyPositioned { coords ->
                        // 容器尺寸变化（如课程抽屉展开「更多信息」）时同步更新目标矩形：裁切区跟随真实高度，
                        // 贴底容器向上生长时顶边也跟着走；尺寸与位置不变时不写状态
                        if (coords.size.width > 0 && coords.size.height > 0) {
                            val p = coords.positionInParent()
                            val r = Rect(p.x, p.y, p.x + coords.size.width, p.y + coords.size.height)
                            if (r != target) target = r
                        }
                    }
                    .then(if (glassTransformsContainer) Modifier else Modifier.graphicsLayer(transform))
                    .then(
                        if (glass != null && glassPanel) {
                            Modifier.glassPanel(
                                backdrop = glass,
                                shape = { RoundedCornerShape(currentRadius()) },
                                dim = { progress.value.coerceIn(0f, 1f) },
                                surface = containerColor
                            )
                        } else if (glass != null) {
                            // 圆角由上面的图层裁切负责，这里用矩形；投影会被裁掉，交给来源元素自己的投影
                            Modifier.frostedGlass(
                                backdrop = glass,
                                shape = { RectangleShape },
                                surface = { lerp(containerColor, containerColorEnd, progress.value.coerceIn(0f, 1f)) },
                                highlightAlpha = { 0f },
                                shadowAlpha = { 0f },
                                // Backdrop 按同一变换反向取样，让环境光固定在窗口坐标。
                                layerBlock = transform.takeIf { glassTransformsContainer }
                            )
                        } else {
                            Modifier.drawBehind {
                                drawRect(lerp(containerColor, containerColorEnd, progress.value.coerceIn(0f, 1f)))
                            }
                        }
                    )
                    .pointerInput(Unit) { detectTapGestures { } }
            ) {
                if (startContent != null && origin != null) {
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .graphicsLayer { alpha = detailAlpha(progress.value) }
                            .drawWithContent { if (showDetail) drawContent() }
                    ) {
                        content(close)
                    }
                    // 预览按来源尺寸测量，宽度跟随容器等比缩放、顶部对齐。
                    Box(
                        modifier = Modifier
                            .layout { measurable, _ ->
                                val w = origin.width.roundToInt().coerceAtLeast(1)
                                val h = origin.height.roundToInt().coerceAtLeast(1)
                                val placeable = measurable.measure(Constraints.fixed(w, h))
                                layout(placeable.width, placeable.height) {
                                    if (showStart) placeable.place(0, 0)
                                }
                            }
                            .graphicsLayer {
                                val t = target
                                val host = hostOrigin
                                if (t == null || host == null) return@graphicsLayer
                                val src = liveOrigin?.invoke() ?: origin
                                val f = morphFrame(src.translate(-host.x, -host.y), t, progress.value)
                                val k = f.clipWidth / origin.width.coerceAtLeast(1f)
                                transformOrigin = TransformOrigin(0f, 0f)
                                scaleX = k
                                scaleY = k
                                translationX = f.clipLeft
                                alpha = previewAlpha(progress.value)
                            },
                        content = startContent
                    )
                } else {
                    content(close)

                    // 面纱：前半程淡出，收回时反向淡入，与来源元素颜色衔接
                    if (origin != null && veilColor != null) {
                        Box(
                            modifier = Modifier
                                .matchParentSize()
                                .graphicsLayer {
                                    alpha = 1f - ((progress.value - 0.04f) / 0.46f).coerceIn(0f, 1f)
                                }
                                .background(veilColor)
                        )
                    }
                }
            }
        }
    }
}

/** 某一进度下的容器几何：可见矩形 + 等比缩放 + 裁切区（容器本地坐标）。 */
private class MorphFrame(
    val left: Float,
    val top: Float,
    val scale: Float,
    val clipLeft: Float,
    val clipWidth: Float,
    val clipHeight: Float
)

private fun morphFrame(o: Rect, t: Rect, p: Float): MorphFrame {
    val left = lerpF(o.left, t.left, p)
    val top = lerpF(o.top, t.top, p)
    val w = lerpF(o.width, t.width, p).coerceAtLeast(1f)
    val h = lerpF(o.height, t.height, p).coerceAtLeast(1f)
    // 等比缩放：取宽 / 高比例中较大者，再用裁切补齐另一维
    val s = max(w / t.width, h / t.height).coerceAtLeast(0.02f)
    val clipW = (w / s).coerceAtMost(t.width)
    val clipH = (h / s).coerceAtMost(t.height)
    return MorphFrame(left, top, s, (t.width - clipW) / 2f, clipW, clipH)
}

private class MorphClipShape(
    private val clipLeft: Float,
    private val clipWidth: Float,
    private val clipHeight: Float,
    private val radius: Float
) : Shape {
    override fun createOutline(size: Size, layoutDirection: LayoutDirection, density: Density): Outline =
        Outline.Rounded(
            RoundRect(
                left = clipLeft,
                top = 0f,
                right = clipLeft + clipWidth,
                bottom = clipHeight.coerceAtMost(size.height),
                cornerRadius = CornerRadius(radius.coerceAtLeast(0f))
            )
        )
}

private fun lerpF(start: Float, stop: Float, fraction: Float): Float = start + (stop - start) * fraction

private fun scaledRect(rect: Rect, scale: Float): Rect {
    val w = rect.width * scale
    val h = rect.height * scale
    val cx = rect.center.x
    val cy = rect.center.y
    return Rect(cx - w / 2f, cy - h / 2f, cx + w / 2f, cy + h / 2f)
}
