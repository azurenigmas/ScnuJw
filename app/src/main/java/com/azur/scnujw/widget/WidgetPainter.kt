package com.azur.scnujw.widget

import android.graphics.Canvas
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PorterDuff
import android.graphics.PorterDuffXfermode
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.Typeface
import android.os.Build
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint
import android.text.TextUtils
import androidx.compose.ui.graphics.toArgb
import com.azur.scnujw.ui.theme.CoursePalette
import kotlin.math.roundToInt

/**
 * 小组件配色：与 App 纯净浅色 / 深暮双主题（#F6F7FA / #0E1015）严格对齐。
 */
internal class WidgetTheme(val dark: Boolean) {
    val bgTop = if (dark) 0xFF171B25.toInt() else 0xFFFFFFFF.toInt()
    val bgBottom = if (dark) 0xFF0E1016.toInt() else 0xFFF4F6FA.toInt()
    val glowScale = if (dark) 0.36f else 0.32f
    val rowSurface = if (dark) 0x0CFFFFFF else 0x8AFFFFFF.toInt()
    val rowBorder = if (dark) 0x14FFFFFF else 0x0C000000
    val textPrimary = if (dark) 0xFFF3F5FA.toInt() else 0xFF12141A.toInt()
    val textSecondary = if (dark) 0xFFAAB2C4.toInt() else 0xFF565B68.toInt()
    val textTertiary = if (dark) 0xFF838C9E.toInt() else 0xFF717786.toInt()
    val hairline = if (dark) 0x17FFFFFF else 0x10000000
    val control = if (dark) 0x1AFFFFFF else 0x0B000000
    val ink = textPrimary
    val onInk = if (dark) 0xFF0E1016.toInt() else 0xFFFFFFFF.toInt()
    val urgent = if (dark) 0xFFFB923C.toInt() else 0xFFC2410C.toInt()
    val todayWash = if (dark) 0x10FFFFFF else 0x0A000000
    val border = if (dark) 0x1CFFFFFF else 0x12000000
    val pastAlpha = if (dark) 0.38f else 0.42f
}

internal class ToneColors(val tint: Int, val fill: Int, val content: Int, val accent: Int)

internal fun toneColors(tone: CoursePalette.CourseTone, theme: WidgetTheme): ToneColors {
    val tint = tone.tint.toArgb()
    return ToneColors(
        tint = tint,
        fill = tone.baseFor(theme.dark).toArgb(),
        content = tone.contentFor(theme.dark).toArgb(),
        accent = if (theme.dark) blend(tint, 0xFFFFFFFF.toInt(), 0.24f) else tint
    )
}

internal fun blend(a: Int, b: Int, t: Float): Int {
    fun ch(shift: Int): Int {
        val x = (a shr shift) and 0xFF
        val y = (b shr shift) and 0xFF
        return (x + (y - x) * t).roundToInt().coerceIn(0, 255)
    }
    return (0xFF shl 24) or (ch(16) shl 16) or (ch(8) shl 8) or ch(0)
}

internal fun withAlpha(color: Int, alpha: Float): Int =
    (((color ushr 24) * alpha).roundToInt().coerceIn(0, 255) shl 24) or (color and 0x00FFFFFF)

internal object WidgetFonts {
    private val cache = HashMap<Int, Typeface>()

    fun sans(weight: Int): Typeface = cache.getOrPut(weight) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            Typeface.create(Typeface.SANS_SERIF, weight, false)
        } else when {
            weight >= 700 -> Typeface.create(Typeface.SANS_SERIF, Typeface.BOLD)
            weight >= 500 -> Typeface.create("sans-serif-medium", Typeface.NORMAL)
            else -> Typeface.SANS_SERIF
        }
    }
}

internal class WidgetPainter(
    val canvas: Canvas,
    val theme: WidgetTheme,
    val fontScale: Float = 1f
) {

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
    private val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }

    fun text(
        size: Float,
        weight: Int,
        color: Int,
        tnum: Boolean = false,
        align: Paint.Align = Paint.Align.LEFT,
        tracking: Float = 0f
    ): TextPaint = TextPaint(Paint.ANTI_ALIAS_FLAG or Paint.SUBPIXEL_TEXT_FLAG or Paint.LINEAR_TEXT_FLAG).apply {
        textSize = size * fontScale.coerceIn(1f, 1.25f)
        typeface = WidgetFonts.sans(weight)
        this.color = color
        textAlign = align
        letterSpacing = tracking
        if (tnum) fontFeatureSettings = "tnum"
    }

    fun drawText(text: String, x: Float, baseline: Float, paint: TextPaint, maxWidth: Float = Float.MAX_VALUE) {
        val shown = if (maxWidth < Float.MAX_VALUE) ellipsize(text, paint, maxWidth) else text
        canvas.drawText(shown, x, baseline, paint)
    }

    fun ellipsize(text: String, paint: TextPaint, width: Float): String =
        TextUtils.ellipsize(text, paint, width.coerceAtLeast(0f), TextUtils.TruncateAt.END).toString()

    fun layout(
        text: CharSequence,
        paint: TextPaint,
        width: Float,
        maxLines: Int = Int.MAX_VALUE,
        spacing: Float = 1.12f,
        align: Layout.Alignment = Layout.Alignment.ALIGN_NORMAL
    ): StaticLayout = StaticLayout.Builder.obtain(text, 0, text.length, paint, width.toInt().coerceAtLeast(1))
        .setAlignment(align)
        .setIncludePad(false)
        .setLineSpacing(0f, spacing)
        .setBreakStrategy(Layout.BREAK_STRATEGY_HIGH_QUALITY)
        .setHyphenationFrequency(Layout.HYPHENATION_FREQUENCY_NONE)
        .setMaxLines(maxLines)
        .setEllipsize(TextUtils.TruncateAt.END)
        .build()

    fun drawLayout(layout: StaticLayout, x: Float, y: Float) {
        canvas.save()
        canvas.translate(x, y)
        layout.draw(canvas)
        canvas.restore()
    }

    fun roundRect(rect: RectF, radius: Float, color: Int) {
        fill.shader = null
        fill.color = color
        canvas.drawRoundRect(rect, radius, radius, fill)
    }

    fun circle(cx: Float, cy: Float, r: Float, color: Int) {
        fill.shader = null
        fill.color = color
        canvas.drawCircle(cx, cy, r, fill)
    }

    fun ring(cx: Float, cy: Float, r: Float, width: Float, color: Int) {
        stroke.shader = null
        stroke.strokeWidth = width
        stroke.color = color
        canvas.drawCircle(cx, cy, r, stroke)
    }

    fun line(x0: Float, y0: Float, x1: Float, y1: Float, width: Float, color: Int, round: Boolean = true) {
        stroke.shader = null
        stroke.strokeWidth = width
        stroke.color = color
        stroke.strokeCap = if (round) Paint.Cap.ROUND else Paint.Cap.BUTT
        canvas.drawLine(x0, y0, x1, y1, stroke)
    }

    fun background(w: Float, h: Float, radius: Float, glows: List<Glow>) {
        fill.shader = LinearGradient(0f, 0f, 0f, h, theme.bgTop, theme.bgBottom, Shader.TileMode.CLAMP)
        canvas.drawRect(0f, 0f, w, h, fill)
        glows.forEach { g ->
            val r = g.radius
            fill.shader = RadialGradient(
                g.cx, g.cy, r,
                intArrayOf(withAlpha(g.color, g.alpha * theme.glowScale), withAlpha(g.color, 0f)),
                null, Shader.TileMode.CLAMP
            )
            canvas.drawCircle(g.cx, g.cy, r, fill)
        }
        fill.shader = null
        stroke.shader = null
        stroke.strokeWidth = 0.7f
        stroke.color = theme.border
        canvas.drawRoundRect(0.35f, 0.35f, w - 0.35f, h - 0.35f, radius, radius, stroke)
    }

    fun clipCorners(w: Float, h: Float, radius: Float) {
        val path = Path().apply {
            addRoundRect(0f, 0f, w, h, radius, radius, Path.Direction.CW)
            fillType = Path.FillType.INVERSE_WINDING
        }
        val clear = Paint(Paint.ANTI_ALIAS_FLAG).apply { xfermode = PorterDuffXfermode(PorterDuff.Mode.CLEAR) }
        canvas.drawPath(path, clear)
    }

    fun rowCard(rect: RectF, radius: Float, tintFill: Int = theme.rowSurface, borderColor: Int = theme.rowBorder) {
        roundRect(rect, radius, tintFill)
        stroke.shader = null
        stroke.strokeWidth = 0.7f
        stroke.color = borderColor
        canvas.drawRoundRect(
            RectF(rect.left + 0.35f, rect.top + 0.35f, rect.right - 0.35f, rect.bottom - 0.35f),
            radius,
            radius,
            stroke
        )
    }

    fun tile(rect: RectF, radius: Float, tone: ToneColors, emphasized: Boolean = false) {
        val dark = theme.dark
        roundRect(rect, radius, tone.fill)

        fill.shader = LinearGradient(
            0f, rect.top, 0f, rect.bottom,
            withAlpha(tone.tint, if (dark) 0.04f else 0.05f),
            withAlpha(tone.tint, if (dark) 0.14f else 0.16f),
            Shader.TileMode.CLAMP
        )
        canvas.drawRoundRect(rect, radius, radius, fill)

        val sheenH = (rect.height() * 0.4f).coerceAtMost(22f)
        canvas.save()
        val clip = Path().apply { addRoundRect(rect, radius, radius, Path.Direction.CW) }
        canvas.clipPath(clip)
        fill.shader = LinearGradient(
            0f, rect.top, 0f, rect.top + sheenH,
            withAlpha(0xFFFFFFFF.toInt(), if (dark) 0.08f else 0.55f),
            0x00FFFFFF,
            Shader.TileMode.CLAMP
        )
        canvas.drawRect(rect.left, rect.top, rect.right, rect.top + sheenH, fill)
        canvas.restore()
        fill.shader = null

        val sw = 0.8f
        stroke.strokeWidth = sw
        stroke.shader = LinearGradient(
            0f, rect.top, 0f, rect.bottom,
            intArrayOf(
                withAlpha(0xFFFFFFFF.toInt(), if (dark) 0.16f else 0.92f),
                withAlpha(tone.tint, if (dark) 0.26f else 0.20f),
                withAlpha(tone.tint, if (dark) 0.48f else 0.46f)
            ),
            floatArrayOf(0f, 0.3f, 1f),
            Shader.TileMode.CLAMP
        )
        val inset = RectF(rect.left + sw / 2, rect.top + sw / 2, rect.right - sw / 2, rect.bottom - sw / 2)
        canvas.drawRoundRect(inset, radius - sw / 2, radius - sw / 2, stroke)
        stroke.shader = null

        if (emphasized) {
            val ew = 1.5f
            stroke.strokeWidth = ew
            stroke.color = withAlpha(tone.content, if (dark) 0.9f else 0.85f)
            val r2 = RectF(rect.left + ew / 2, rect.top + ew / 2, rect.right - ew / 2, rect.bottom - ew / 2)
            canvas.drawRoundRect(r2, radius - ew / 2, radius - ew / 2, stroke)
        }
    }

    enum class ChevronDir { LEFT, RIGHT, UP, DOWN }

    fun chevronButton(cx: Float, cy: Float, size: Float, left: Boolean) =
        chevronButton(cx, cy, size, if (left) ChevronDir.LEFT else ChevronDir.RIGHT)

    fun chevronButton(cx: Float, cy: Float, size: Float, dir: ChevronDir) {
        circle(cx, cy, size / 2, theme.control)
        val a = size * 0.13f
        val path = Path().apply {
            when (dir) {
                ChevronDir.LEFT -> {
                    moveTo(cx + a * 0.55f, cy - a * 1.15f)
                    lineTo(cx - a * 0.6f, cy)
                    lineTo(cx + a * 0.55f, cy + a * 1.15f)
                }
                ChevronDir.RIGHT -> {
                    moveTo(cx - a * 0.55f, cy - a * 1.15f)
                    lineTo(cx + a * 0.6f, cy)
                    lineTo(cx - a * 0.55f, cy + a * 1.15f)
                }
                ChevronDir.UP -> {
                    moveTo(cx - a * 1.15f, cy + a * 0.50f)
                    lineTo(cx, cy - a * 0.60f)
                    lineTo(cx + a * 1.15f, cy + a * 0.50f)
                }
                ChevronDir.DOWN -> {
                    moveTo(cx - a * 1.15f, cy - a * 0.50f)
                    lineTo(cx, cy + a * 0.60f)
                    lineTo(cx + a * 1.15f, cy - a * 0.50f)
                }
            }
        }
        stroke.shader = null
        stroke.strokeWidth = 1.6f
        stroke.color = theme.textPrimary
        stroke.strokeCap = Paint.Cap.ROUND
        stroke.strokeJoin = Paint.Join.ROUND
        canvas.drawPath(path, stroke)
    }

    /** 线性刷新圆弧箭头按钮（用于 4x2 日视图右上角快速刷新）。 */
    fun refreshButton(cx: Float, cy: Float, size: Float) {
        circle(cx, cy, size / 2, theme.control)
        val r = size * 0.24f
        stroke.shader = null
        stroke.strokeWidth = 1.5f
        stroke.color = theme.textPrimary
        stroke.strokeCap = Paint.Cap.ROUND
        stroke.strokeJoin = Paint.Join.ROUND
        val oval = RectF(cx - r, cy - r, cx + r, cy + r)
        canvas.drawArc(oval, -50f, 290f, false, stroke)
        val tipX = cx + r * 0.64f
        val tipY = cy - r * 0.76f
        val head = Path().apply {
            moveTo(tipX - 3.6f, tipY - 0.5f)
            lineTo(tipX + 0.5f, tipY + 0.2f)
            lineTo(tipX - 0.6f, tipY - 4.0f)
        }
        canvas.drawPath(head, stroke)
    }

    fun pill(
        text: String,
        right: Float,
        cy: Float,
        height: Float,
        textSize: Float,
        bg: Int,
        fg: Int,
        padH: Float = height * 0.45f,
        minWidth: Float = 0f
    ): Float {
        val p = text(textSize, 600, fg, align = Paint.Align.CENTER)
        val w = (p.measureText(text) + padH * 2).coerceAtLeast(minWidth)
        val r = RectF(right - w, cy - height / 2, right, cy + height / 2)
        roundRect(r, height / 2, bg)
        val fm = p.fontMetrics
        canvas.drawText(text, r.centerX(), cy - (fm.ascent + fm.descent) / 2, p)
        return w
    }

    fun centerBaseline(paint: TextPaint, cy: Float): Float {
        val fm = paint.fontMetrics
        return cy - (fm.ascent + fm.descent) / 2
    }
}

internal class Glow(val color: Int, val cx: Float, val cy: Float, val radius: Float, val alpha: Float)

internal fun ambientGlows(w: Float, h: Float, accent: Int? = null): List<Glow> = listOf(
    Glow(accent ?: CoursePalette.tone(0).tint.toArgb(), w * 0.94f, h * 0.06f, maxOf(w, h) * 0.62f, if (accent != null) 0.42f else 0.30f),
    Glow(CoursePalette.tone(3).tint.toArgb(), w * 0.02f, h * 0.52f, maxOf(w, h) * 0.52f, 0.20f),
    Glow(CoursePalette.tone(1).tint.toArgb(), w * 0.88f, h * 0.98f, maxOf(w, h) * 0.56f, 0.24f)
)

internal object WidgetMetrics {
    const val PAD = 14f
    const val HEADER = 42f
    const val BUTTON = 26f
    const val BUTTON_GAP = 6f
    const val TODAY_WIDTH = 46f

    const val BUTTON_CY = PAD + HEADER / 2f

    fun nextCx(w: Float) = w - PAD - BUTTON / 2f
    fun prevCx(w: Float) = w - PAD - BUTTON - BUTTON_GAP - BUTTON / 2f
    fun todayRight(w: Float) = w - PAD - BUTTON * 2 - BUTTON_GAP * 2
}

internal fun weekdayChar(day: Int): String = when (day) {
    1 -> "一"; 2 -> "二"; 3 -> "三"; 4 -> "四"; 5 -> "五"; 6 -> "六"; else -> "日"
}
