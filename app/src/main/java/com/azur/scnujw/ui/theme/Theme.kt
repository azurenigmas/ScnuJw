package com.azur.scnujw.ui.theme

import androidx.compose.animation.core.SpringSpec
import androidx.compose.animation.core.spring
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.MotionDurationScale
import android.animation.ValueAnimator
import androidx.compose.ui.graphics.Color

/**
 * 统一物理弹簧参数。全部动效由弹簧驱动，禁止 Crossfade / fadeIn / fadeOut。
 */
object AppMotion {
    @Composable
    fun reduced(): Boolean {
        val reduced by produceState(!ValueAnimator.areAnimatorsEnabled()) {
            val durationScale = coroutineContext[MotionDurationScale]
            snapshotFlow { durationScale?.scaleFactor == 0f || !ValueAnimator.areAnimatorsEnabled() }
                .collect { value = it }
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

    // 浮层收回：临界阻尼，准确落回原位，不过冲；比旧值更柔和
    fun <T> morphClose(): SpringSpec<T> = spring(dampingRatio = 1f, stiffness = 340f)

    // 液态玻璃胶囊指示器
    fun <T> liquidPill(): SpringSpec<T> = spring(dampingRatio = 0.66f, stiffness = 310f)

    // 书签卡片物理换位：放慢、轻微回弹
    fun <T> deckSwap(): SpringSpec<T> = spring(dampingRatio = 0.82f, stiffness = 190f)

    // 分段控件滑块
    fun <T> segment(): SpringSpec<T> = spring(dampingRatio = 0.80f, stiffness = 420f)

    // 节次栏展开 / 收起：几乎无过冲，避免反复重排
    fun <T> rail(): SpringSpec<T> = spring(dampingRatio = 0.92f, stiffness = 360f)

    // 果冻回弹（课程块按压、卡片收起）
    fun <T> jelly(): SpringSpec<T> = spring(dampingRatio = 0.52f, stiffness = 420f)

    /** 0..1 进度的收敛阈值：默认 0.01 会让动画在差 1% 时提前结束，下一帧直接跳到终点。 */
    const val PreciseThreshold = 0.0005f

    /** 复用给定弹簧的阻尼与刚度，只收紧收敛阈值；用于整页 / 整卡尺度的 0..1 进度。 */
    fun precise(spec: SpringSpec<Float>): SpringSpec<Float> =
        spring(dampingRatio = spec.dampingRatio, stiffness = spec.stiffness, visibilityThreshold = PreciseThreshold)
}

/**
 * 旧色板，保留为 [ColorTokens] 的别名，避免遗漏调用方；新代码请直接使用 [ColorTokens]。
 */
object PureMonoColors {
    val Background = ColorTokens.CanvasBg
    val OnBackground = ColorTokens.TextPrimary
    val Surface = ColorTokens.ControlTrack
    val SurfaceStrong = ColorTokens.StackSurface2
    val SecondaryText = ColorTokens.TextSecondary
    val TertiaryText = ColorTokens.TextTertiary
    val Hairline = ColorTokens.Hairline
    val HairlineSoft = ColorTokens.HairlineSoft
    val Ink = ColorTokens.TextPrimary
    val Danger = ColorTokens.Danger
}

/**
 * 课表液态玻璃色板：tint 为玻璃染色（中饱和），content 为文字（深色）。
 */
object CoursePalette {
    data class CourseTone(val tint: Color, val content: Color) {
        val container: Color get() = tint.copy(alpha = 0.22f)

        /** 玻璃不透明基底：与课表画布无关，保证网格线不会透出、展开 / 收回颜色连续。 */
        val base: Color get() = blendOnWhite(tint, 0.20f)

        /** 浮层面纱：与 [base] 一致，收回最后一帧与课程块完全同色。 */
        val veil: Color get() = base
    }

    private val tones = listOf(
        CourseTone(Color(0xFF5B8DB8), Color(0xFF173149)), // 雾霭蓝
        CourseTone(Color(0xFF5FA37A), Color(0xFF173824)), // 豆青绿
        CourseTone(Color(0xFFD08A5B), Color(0xFF47270F)), // 陶土
        CourseTone(Color(0xFF8C7BC4), Color(0xFF2A214B)), // 薰衣草
        CourseTone(Color(0xFFC9A54A), Color(0xFF3F310B)), // 亚麻
        CourseTone(Color(0xFF4FA6A6), Color(0xFF113636)), // 冰川青
        CourseTone(Color(0xFFC97A8C), Color(0xFF461B26)), // 干枯玫瑰
        CourseTone(Color(0xFF7D8696), Color(0xFF222731))  // 岩石灰
    )

    val size: Int get() = tones.size

    fun tone(index: Int): CourseTone = tones[((index % tones.size) + tones.size) % tones.size]

    fun toneForCourse(courseKey: String): CourseTone {
        val index = (courseKey.hashCode() and 0x7fffffff) % tones.size
        return tones[index]
    }

    private fun blendOnWhite(color: Color, alpha: Float): Color = Color(
        red = 1f - (1f - color.red) * alpha,
        green = 1f - (1f - color.green) * alpha,
        blue = 1f - (1f - color.blue) * alpha,
        alpha = 1f
    )
}

@Composable
fun ScnuTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = lightColorScheme(
            primary = ColorTokens.TextPrimary,
            onPrimary = ColorTokens.CardSurface,
            background = ColorTokens.CanvasBg,
            onBackground = ColorTokens.TextPrimary,
            surface = ColorTokens.CardSurface,
            onSurface = ColorTokens.TextPrimary,
            surfaceVariant = ColorTokens.ControlTrack,
            onSurfaceVariant = ColorTokens.TextSecondary,
            outline = ColorTokens.Hairline
        ),
        typography = Typography(),
        content = content
    )
}
