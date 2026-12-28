package com.azur.scnujw.ui.theme

import android.animation.ValueAnimator
import androidx.compose.animation.core.SpringSpec
import androidx.compose.animation.core.spring
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.MotionDurationScale
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density

/**
 * 统一物理弹簧参数。全部动效由弹簧驱动，禁止 Crossfade / fadeIn / fadeOut。
 */
object AppMotion {
    @Composable
    fun reduced(): Boolean {
        val reduced by produceState(!ValueAnimator.areAnimatorsEnabled()) {
            val durationScale = coroutineContext[MotionDurationScale]
            // Compose 1.13 的 MotionDurationScaleImpl.scaleFactor 首次读取会懒注册系统监听并写入 MutableFloatState，
            // 必须先在 snapshotFlow 的 ReadonlySnapshot 之外预热一次，否则必抛 Cannot modify a state object in a read-only snapshot。
            val initial = runCatching { durationScale?.scaleFactor == 0f }.getOrDefault(false) ||
                !ValueAnimator.areAnimatorsEnabled()
            value = initial
            if (durationScale != null) {
                runCatching {
                    snapshotFlow { durationScale.scaleFactor == 0f || !ValueAnimator.areAnimatorsEnabled() }
                        .collect { value = it }
                }
            }
        }
        return reduced
    }

    // 微交互（图标、拨杆、按钮）
    fun <T> microFeedback(): SpringSpec<T> = spring(dampingRatio = 0.75f, stiffness = 540f)

    // 页面与容器转场（无回弹，避免整页回弹露白）
    fun <T> spatialTransition(): SpringSpec<T> = spring(dampingRatio = 0.9f, stiffness = 380f)

    // 底栏切页：临界阻尼，略慢，保证 60/120fps 下平滑落位
    fun <T> tabPush(): SpringSpec<T> = spring(dampingRatio = 1f, stiffness = 300f)

    // 浮层展开：轻微回弹
    fun <T> morphOpen(): SpringSpec<T> = spring(dampingRatio = 0.86f, stiffness = 320f)

    // 浮层收回：临界阻尼，准确落回原位，不过冲
    fun <T> morphClose(): SpringSpec<T> = spring(dampingRatio = 1f, stiffness = 340f)

    // 液态玻璃胶囊指示器
    fun <T> liquidPill(): SpringSpec<T> = spring(dampingRatio = 0.72f, stiffness = 360f)

    // 书签卡片物理换位
    fun <T> deckSwap(): SpringSpec<T> = spring(dampingRatio = 0.82f, stiffness = 190f)

    // 分段控件滑块
    fun <T> segment(): SpringSpec<T> = spring(dampingRatio = 0.80f, stiffness = 420f)

    // 节次栏展开 / 收起
    fun <T> rail(): SpringSpec<T> = spring(dampingRatio = 0.92f, stiffness = 360f)

    // 果冻回弹（课程块按压、卡片收起）
    fun <T> jelly(): SpringSpec<T> = spring(dampingRatio = 0.52f, stiffness = 420f)

    // 状态胶囊 / 提示条进出场
    fun <T> chipEnter(): SpringSpec<T> = spring(dampingRatio = 0.85f, stiffness = 420f)
    fun <T> chipExit(): SpringSpec<T> = spring(dampingRatio = 1f, stiffness = 520f)

    // 列表错峰入场 / 选择器高亮
    fun <T> staggerItem(): SpringSpec<T> = spring(dampingRatio = 0.82f, stiffness = 360f)
    fun <T> pickerHighlight(): SpringSpec<T> = spring(dampingRatio = 0.78f, stiffness = 380f)

    // 开关滑块与轨道
    fun <T> switchThumb(): SpringSpec<T> = spring(dampingRatio = 0.62f, stiffness = 520f)
    fun <T> switchTrack(): SpringSpec<T> = spring(dampingRatio = 1f, stiffness = 420f)
    fun <T> jellySwitch(): SpringSpec<T> = spring(dampingRatio = 0.88f, stiffness = 680f)

    // 底部导航微动效
    fun <T> navRingBounce(): SpringSpec<T> = spring(dampingRatio = 0.42f, stiffness = 520f)
    fun <T> navDots(): SpringSpec<T> = spring(dampingRatio = 0.70f, stiffness = 260f)
    fun <T> navFan(): SpringSpec<T> = spring(dampingRatio = 0.46f, stiffness = 360f)

    // 课程块按压 / 节次提示轻晃 / 旋转收尾 / 退出按钮确认
    fun <T> pressFirm(): SpringSpec<T> = spring(dampingRatio = 0.80f, stiffness = 700f)
    fun <T> nudgeOut(): SpringSpec<T> = spring(dampingRatio = 0.60f, stiffness = 420f)
    fun <T> nudgeIn(): SpringSpec<T> = spring(dampingRatio = 0.75f, stiffness = 380f)
    fun <T> spinSettle(): SpringSpec<T> = spring(dampingRatio = 0.80f, stiffness = 260f)
    fun <T> statusArm(): SpringSpec<T> = spring(dampingRatio = 0.90f, stiffness = 420f)

    /** 0..1 进度的收敛阈值：避免默认 0.01 在收尾处跳变。 */
    const val PreciseThreshold = 0.0005f

    /** 复用给定弹簧的阻尼与刚度，只收紧收敛阈值；用于整页 / 整卡尺度的 0..1 进度。 */
    fun precise(spec: SpringSpec<Float>): SpringSpec<Float> =
        spring(dampingRatio = spec.dampingRatio, stiffness = spec.stiffness, visibilityThreshold = PreciseThreshold)
}

/**
 * 课表液态玻璃色板：支持浅色与深暮双主题。
 * 深色模式下返回深色玻璃底与提亮后的高对比文字，确保课表与磁贴清晰易读。
 */
object CoursePalette {
    data class CourseTone(
        val tint: Color,
        private val lightContent: Color,
        private val darkContent: Color
    ) {
        val content: Color get() = if (ColorTokens.isDark) darkContent else lightContent

        fun contentFor(dark: Boolean): Color = if (dark) darkContent else lightContent

        val container: Color get() = tint.copy(alpha = if (ColorTokens.isDark) 0.28f else 0.22f)

        /** 玻璃不透明基底：保证展开 / 收回颜色连续。 */
        val base: Color get() = baseFor(ColorTokens.isDark)

        fun baseFor(dark: Boolean): Color =
            if (dark) blend(Color(0xFF161A24), tint, 0.34f) else blend(Color.White, tint, 0.18f)

        /** 浮层面纱：与 [base] 一致。 */
        val veil: Color get() = base
    }

    private val tones = listOf(
        CourseTone(Color(0xFF5B8DB8), Color(0xFF173149), Color(0xFFEAF4FF)), // 雾霭蓝
        CourseTone(Color(0xFF5FA37A), Color(0xFF173824), Color(0xFFE8FAF0)), // 豆青绿
        CourseTone(Color(0xFFD08A5B), Color(0xFF47270F), Color(0xFFFFEFE3)), // 陶土
        CourseTone(Color(0xFF8C7BC4), Color(0xFF2A214B), Color(0xFFF2EEFF)), // 薰衣草
        CourseTone(Color(0xFFC9A54A), Color(0xFF3F310B), Color(0xFFFFF5D9)), // 亚麻
        CourseTone(Color(0xFF4FA6A6), Color(0xFF113636), Color(0xFFE3FAFA)), // 冰川青
        CourseTone(Color(0xFFC97A8C), Color(0xFF461B26), Color(0xFFFFEBF0)), // 干枯玫瑰
        CourseTone(Color(0xFF7D8696), Color(0xFF222731), Color(0xFFF0F3F9))  // 岩石灰
    )

    val size: Int get() = tones.size

    fun tone(index: Int): CourseTone = tones[((index % tones.size) + tones.size) % tones.size]

    fun toneForCourse(courseKey: String): CourseTone {
        val index = (courseKey.hashCode() and 0x7fffffff) % tones.size
        return tones[index]
    }

    private fun blend(bg: Color, fg: Color, alpha: Float): Color = Color(
        red = bg.red + (fg.red - bg.red) * alpha,
        green = bg.green + (fg.green - bg.green) * alpha,
        blue = bg.blue + (fg.blue - bg.blue) * alpha,
        alpha = 1f
    )
}

@Composable
fun ScnuTheme(darkTheme: Boolean = false, content: @Composable () -> Unit) {
    val colors = if (darkTheme) DarkScnuColors else LightScnuColors
    remember(darkTheme) {
        ColorTokens.apply(darkTheme)
        darkTheme
    }
    val materialColors = if (darkTheme) {
        darkColorScheme(
            primary = colors.textPrimary,
            onPrimary = colors.onInk,
            background = colors.canvasBg,
            onBackground = colors.textPrimary,
            surface = colors.cardSurface,
            onSurface = colors.textPrimary,
            surfaceVariant = colors.controlTrack,
            onSurfaceVariant = colors.textSecondary,
            outline = colors.hairline
        )
    } else {
        lightColorScheme(
            primary = colors.textPrimary,
            onPrimary = colors.onInk,
            background = colors.canvasBg,
            onBackground = colors.textPrimary,
            surface = colors.cardSurface,
            onSurface = colors.textPrimary,
            surfaceVariant = colors.controlTrack,
            onSurfaceVariant = colors.textSecondary,
            outline = colors.hairline
        )
    }

    val baseDensity = LocalDensity.current
    val clampedDensity = remember(baseDensity) {
        Density(
            density = baseDensity.density,
            fontScale = baseDensity.fontScale.coerceIn(0.85f, 1.2f)
        )
    }

    CompositionLocalProvider(
        LocalScnuColors provides colors,
        LocalDensity provides clampedDensity
    ) {
        MaterialTheme(
            colorScheme = materialColors,
            typography = Typography(),
            content = content
        )
    }
}
