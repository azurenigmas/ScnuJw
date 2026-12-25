package com.azur.scnujw.ui.icons

import androidx.annotation.DrawableRes
import androidx.compose.foundation.Canvas
import androidx.compose.material3.Icon
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.dp
import com.azur.scnujw.R

enum class Glyph {
    DOWNLOAD, CHECK, CHEVRON_LEFT, CHEVRON_RIGHT, CHEVRON_DOWN,
    REFRESH, KEY, CALENDAR, BELL, CLOSE, LINK,
    EYE, EYE_OFF, CHART, CLIPBOARD,
    EXPORT, SWAP, EVALUATE, FILTER,
    BOOK, CERTIFICATE, FOLDER,
    THEME, BATTERY, SHIELD, CLOCK
}

@DrawableRes
private fun Glyph.kubaiDrawableRes(): Int = when (this) {
    Glyph.DOWNLOAD -> R.drawable.ic_kubai_download
    Glyph.CHECK -> R.drawable.ic_kubai_check
    Glyph.CHEVRON_LEFT -> R.drawable.ic_kubai_chevron_left
    Glyph.CHEVRON_RIGHT -> R.drawable.ic_kubai_chevron_right
    Glyph.CHEVRON_DOWN -> R.drawable.ic_kubai_chevron_down
    Glyph.REFRESH -> R.drawable.ic_kubai_refresh
    Glyph.KEY -> R.drawable.ic_kubai_key
    Glyph.CALENDAR -> R.drawable.ic_kubai_calendar
    Glyph.BELL -> R.drawable.ic_kubai_bell
    Glyph.CLOSE -> R.drawable.ic_kubai_close
    Glyph.LINK -> R.drawable.ic_kubai_link
    Glyph.EYE -> R.drawable.ic_kubai_eye
    Glyph.EYE_OFF -> R.drawable.ic_kubai_eye_off
    Glyph.CHART -> R.drawable.ic_kubai_chart
    Glyph.CLIPBOARD -> R.drawable.ic_kubai_clipboard
    Glyph.EXPORT -> R.drawable.ic_kubai_export
    Glyph.SWAP -> R.drawable.ic_kubai_swap
    Glyph.EVALUATE -> R.drawable.ic_kubai_evaluate
    Glyph.FILTER -> R.drawable.ic_kubai_filter
    Glyph.BOOK -> R.drawable.ic_kubai_book
    Glyph.CERTIFICATE -> R.drawable.ic_kubai_certificate
    Glyph.FOLDER -> R.drawable.ic_kubai_folder
    Glyph.THEME -> R.drawable.ic_kubai_theme
    Glyph.BATTERY -> R.drawable.ic_kubai_battery
    Glyph.SHIELD -> R.drawable.ic_kubai_shield
    Glyph.CLOCK -> R.drawable.ic_kubai_clock
}

/**
 * 全应用统一使用 kubai087/kubai-icons 官方线性矢量图标（icons-line w=2）。
 * 仅在 CHECK 图标播放渐进描边动画（progress < 1f）时按官方路径分段绘制。
 */
@Composable
fun LinearGlyph(
    glyph: Glyph,
    tint: Color,
    modifier: Modifier = Modifier,
    strokeWidthDp: Float = 1.6f,
    progress: Float = 1f
) {
    if (glyph == Glyph.CHECK && progress < 0.999f) {
        Canvas(modifier = modifier) {
            val w = size.width
            val h = size.height
            val stroke = Stroke(
                width = (strokeWidthDp.coerceAtLeast(1.7f)).dp.toPx(),
                cap = StrokeCap.Round,
                join = StrokeJoin.Round
            )
            val path = Path().apply {
                moveTo(w * (2.991f / 24f), h * (11.784f / 24f))
                lineTo(w * (9.316f / 24f), h * (18.110f / 24f))
                lineTo(w * (20.991f / 24f), h * (5.290f / 24f))
            }
            val measure = PathMeasure().apply { setPath(path, false) }
            val length = measure.length
            if (length > 0f) {
                val dest = Path()
                measure.getSegment(0f, length * progress.coerceIn(0f, 1f), dest, true)
                drawPath(dest, tint, style = stroke)
            }
        }
        return
    }

    Icon(
        painter = painterResource(glyph.kubaiDrawableRes()),
        contentDescription = null,
        tint = tint,
        modifier = modifier
    )
}
