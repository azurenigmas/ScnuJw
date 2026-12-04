package com.azur.scnujw.ui.icons

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import kotlin.math.cos
import kotlin.math.sin

enum class Glyph {
    DOWNLOAD, CHECK, CHEVRON_LEFT, CHEVRON_RIGHT, CHEVRON_DOWN,
    REFRESH, KEY, CALENDAR, BELL, CLOSE, LINK,
    EYE, EYE_OFF, CHART, CLIPBOARD,
    EXPORT, SWAP, EVALUATE, FILTER,
    BOOK, CERTIFICATE, FOLDER
}

/**
 * 全部图标为自绘线性矢量，不使用任何图标字体或 Emoji。
 */
@Composable
fun LinearGlyph(
    glyph: Glyph,
    tint: Color,
    modifier: Modifier = Modifier,
    strokeWidthDp: Float = 1.6f,
    progress: Float = 1f
) {
    Canvas(modifier = modifier) {
        val w = size.width
        val h = size.height
        val stroke = Stroke(
            width = strokeWidthDp.dp.toPx(),
            cap = StrokeCap.Round,
            join = StrokeJoin.Round
        )

        when (glyph) {
            Glyph.DOWNLOAD -> {
                drawLine(tint, Offset(w * 0.5f, h * 0.16f), Offset(w * 0.5f, h * 0.62f), stroke.width, StrokeCap.Round)
                val arrow = Path().apply {
                    moveTo(w * 0.32f, h * 0.46f)
                    lineTo(w * 0.5f, h * 0.64f)
                    lineTo(w * 0.68f, h * 0.46f)
                }
                drawPath(arrow, tint, style = stroke)
                drawLine(tint, Offset(w * 0.22f, h * 0.82f), Offset(w * 0.78f, h * 0.82f), stroke.width, StrokeCap.Round)
            }

            Glyph.CHECK -> {
                val path = Path().apply {
                    moveTo(w * 0.24f, h * 0.52f)
                    lineTo(w * 0.43f, h * 0.71f)
                    lineTo(w * 0.78f, h * 0.30f)
                }
                if (progress >= 1f) {
                    drawPath(path, tint, style = stroke)
                } else {
                    val measure = PathMeasure().apply { setPath(path, false) }
                    val length = measure.length
                    if (length > 0f) {
                        val dest = Path()
                        measure.getSegment(0f, length * progress.coerceIn(0f, 1f), dest, true)
                        drawPath(dest, tint, style = stroke)
                    }
                }
            }

            Glyph.CHEVRON_LEFT -> {
                val path = Path().apply {
                    moveTo(w * 0.60f, h * 0.22f)
                    lineTo(w * 0.36f, h * 0.50f)
                    lineTo(w * 0.60f, h * 0.78f)
                }
                drawPath(path, tint, style = stroke)
            }

            Glyph.CHEVRON_RIGHT -> {
                val path = Path().apply {
                    moveTo(w * 0.40f, h * 0.22f)
                    lineTo(w * 0.64f, h * 0.50f)
                    lineTo(w * 0.40f, h * 0.78f)
                }
                drawPath(path, tint, style = stroke)
            }

            Glyph.CHEVRON_DOWN -> {
                val path = Path().apply {
                    moveTo(w * 0.24f, h * 0.40f)
                    lineTo(w * 0.50f, h * 0.64f)
                    lineTo(w * 0.76f, h * 0.40f)
                }
                drawPath(path, tint, style = stroke)
            }

            Glyph.REFRESH -> {
                // 闭合循环箭头：弧线从 -60° 顺时针扫 300°，缺口在正上方；
                // 箭头尖严格落在弧线终点，两翼沿切线反方向 ±40° 展开，旋转时视觉重心稳定。
                val cx = w * 0.5f
                val cy = h * 0.5f
                val r = w * 0.31f
                val startDeg = -60f
                val sweepDeg = 300f
                drawArc(
                    color = tint,
                    startAngle = startDeg,
                    sweepAngle = sweepDeg,
                    useCenter = false,
                    topLeft = Offset(cx - r, cy - r),
                    size = Size(r * 2f, r * 2f),
                    style = stroke
                )
                val end = Math.toRadians((startDeg + sweepDeg).toDouble())
                val tip = Offset(cx + r * cos(end).toFloat(), cy + r * sin(end).toFloat())
                // 顺时针切线方向
                val tx = -sin(end).toFloat()
                val ty = cos(end).toFloat()
                val wing = w * 0.19f
                fun backWing(deg: Double): Offset {
                    val a = Math.toRadians(deg)
                    val bx = -tx
                    val by = -ty
                    val rx = (bx * cos(a) - by * sin(a)).toFloat()
                    val ry = (bx * sin(a) + by * cos(a)).toFloat()
                    return Offset(tip.x + rx * wing, tip.y + ry * wing)
                }
                val head = Path().apply {
                    val a = backWing(40.0)
                    val b = backWing(-40.0)
                    moveTo(a.x, a.y)
                    lineTo(tip.x, tip.y)
                    lineTo(b.x, b.y)
                }
                drawPath(head, tint, style = stroke)
            }

            Glyph.KEY -> {
                drawCircle(
                    color = tint,
                    radius = w * 0.16f,
                    center = Offset(w * 0.34f, h * 0.38f),
                    style = stroke
                )
                drawLine(tint, Offset(w * 0.45f, h * 0.49f), Offset(w * 0.78f, h * 0.82f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.62f, h * 0.66f), Offset(w * 0.52f, h * 0.76f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.72f, h * 0.76f), Offset(w * 0.62f, h * 0.86f), stroke.width, StrokeCap.Round)
            }

            Glyph.CALENDAR -> {
                drawRoundRect(
                    color = tint,
                    topLeft = Offset(w * 0.16f, h * 0.22f),
                    size = Size(w * 0.68f, h * 0.62f),
                    cornerRadius = CornerRadius(w * 0.10f),
                    style = stroke
                )
                drawLine(tint, Offset(w * 0.16f, h * 0.42f), Offset(w * 0.84f, h * 0.42f), stroke.width)
                drawLine(tint, Offset(w * 0.34f, h * 0.12f), Offset(w * 0.34f, h * 0.28f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.66f, h * 0.12f), Offset(w * 0.66f, h * 0.28f), stroke.width, StrokeCap.Round)
            }

            Glyph.BELL -> {
                val body = Path().apply {
                    moveTo(w * 0.18f, h * 0.72f)
                    lineTo(w * 0.82f, h * 0.72f)
                    lineTo(w * 0.70f, h * 0.56f)
                    lineTo(w * 0.70f, h * 0.40f)
                    cubicTo(w * 0.70f, h * 0.22f, w * 0.30f, h * 0.22f, w * 0.30f, h * 0.40f)
                    lineTo(w * 0.30f, h * 0.56f)
                    close()
                }
                drawPath(body, tint, style = stroke)
                val tongue = Path().apply {
                    moveTo(w * 0.42f, h * 0.80f)
                    cubicTo(w * 0.42f, h * 0.92f, w * 0.58f, h * 0.92f, w * 0.58f, h * 0.80f)
                }
                drawPath(tongue, tint, style = stroke)
            }

            Glyph.CLOSE -> {
                drawLine(tint, Offset(w * 0.24f, h * 0.24f), Offset(w * 0.76f, h * 0.76f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.76f, h * 0.24f), Offset(w * 0.24f, h * 0.76f), stroke.width, StrokeCap.Round)
            }

            Glyph.LINK -> {
                drawArc(
                    color = tint,
                    startAngle = 40f,
                    sweepAngle = 220f,
                    useCenter = false,
                    topLeft = Offset(w * 0.20f, h * 0.30f),
                    size = Size(w * 0.42f, h * 0.42f),
                    style = stroke
                )
                drawArc(
                    color = tint,
                    startAngle = 220f,
                    sweepAngle = 220f,
                    useCenter = false,
                    topLeft = Offset(w * 0.38f, h * 0.28f),
                    size = Size(w * 0.42f, h * 0.42f),
                    style = stroke
                )
            }

            Glyph.EYE -> {
                // 与 EYE_OFF 同一轮廓与瞳孔，只去掉斜杠，两者切换时视觉重心不变
                val eye = Path().apply {
                    moveTo(w * 0.12f, h * 0.50f)
                    quadraticTo(w * 0.50f, h * 0.14f, w * 0.88f, h * 0.50f)
                    quadraticTo(w * 0.50f, h * 0.86f, w * 0.12f, h * 0.50f)
                    close()
                }
                drawPath(eye, tint, style = stroke)
                drawCircle(tint, radius = w * 0.11f, center = Offset(w * 0.5f, h * 0.5f), style = stroke)
            }

            Glyph.EYE_OFF -> {
                val eye = Path().apply {
                    moveTo(w * 0.12f, h * 0.50f)
                    quadraticTo(w * 0.50f, h * 0.14f, w * 0.88f, h * 0.50f)
                    quadraticTo(w * 0.50f, h * 0.86f, w * 0.12f, h * 0.50f)
                    close()
                }
                drawPath(eye, tint, style = stroke)
                drawCircle(tint, radius = w * 0.11f, center = Offset(w * 0.5f, h * 0.5f), style = stroke)
                drawLine(tint, Offset(w * 0.20f, h * 0.18f), Offset(w * 0.80f, h * 0.82f), stroke.width, StrokeCap.Round)
            }

            Glyph.CHART -> {
                drawLine(tint, Offset(w * 0.28f, h * 0.60f), Offset(w * 0.28f, h * 0.80f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.50f, h * 0.40f), Offset(w * 0.50f, h * 0.80f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.72f, h * 0.20f), Offset(w * 0.72f, h * 0.80f), stroke.width, StrokeCap.Round)
            }

            Glyph.CLIPBOARD -> {
                drawRoundRect(
                    color = tint,
                    topLeft = Offset(w * 0.22f, h * 0.18f),
                    size = Size(w * 0.56f, h * 0.68f),
                    cornerRadius = CornerRadius(w * 0.09f),
                    style = stroke
                )
                drawLine(tint, Offset(w * 0.40f, h * 0.18f), Offset(w * 0.60f, h * 0.18f), stroke.width * 2.2f, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.36f, h * 0.46f), Offset(w * 0.64f, h * 0.46f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.36f, h * 0.62f), Offset(w * 0.56f, h * 0.62f), stroke.width, StrokeCap.Round)
            }

            Glyph.EXPORT -> {
                // 导出：开口托盘 + 向上箭头，与 DOWNLOAD（向下箭头 + 底线）区分
                drawLine(tint, Offset(w * 0.5f, h * 0.62f), Offset(w * 0.5f, h * 0.14f), stroke.width, StrokeCap.Round)
                val arrow = Path().apply {
                    moveTo(w * 0.32f, h * 0.32f)
                    lineTo(w * 0.5f, h * 0.14f)
                    lineTo(w * 0.68f, h * 0.32f)
                }
                drawPath(arrow, tint, style = stroke)
                val tray = Path().apply {
                    moveTo(w * 0.20f, h * 0.52f)
                    lineTo(w * 0.20f, h * 0.84f)
                    lineTo(w * 0.80f, h * 0.84f)
                    lineTo(w * 0.80f, h * 0.52f)
                }
                drawPath(tray, tint, style = stroke)
            }

            Glyph.SWAP -> {
                // 调换：上行向右、下行向左两支箭头（调课 / 停课）
                drawLine(tint, Offset(w * 0.18f, h * 0.36f), Offset(w * 0.80f, h * 0.36f), stroke.width, StrokeCap.Round)
                val right = Path().apply {
                    moveTo(w * 0.66f, h * 0.22f)
                    lineTo(w * 0.80f, h * 0.36f)
                    lineTo(w * 0.66f, h * 0.50f)
                }
                drawPath(right, tint, style = stroke)
                drawLine(tint, Offset(w * 0.82f, h * 0.64f), Offset(w * 0.20f, h * 0.64f), stroke.width, StrokeCap.Round)
                val left = Path().apply {
                    moveTo(w * 0.34f, h * 0.50f)
                    lineTo(w * 0.20f, h * 0.64f)
                    lineTo(w * 0.34f, h * 0.78f)
                }
                drawPath(left, tint, style = stroke)
            }

            Glyph.EVALUATE -> {
                // 评教：五角星轮廓（打分），外径 0.36w、内径 0.15w，顶点朝上，视觉重心略下移
                val cx = w * 0.5f
                val cy = h * 0.53f
                val outer = w * 0.36f
                val inner = w * 0.15f
                val star = Path().apply {
                    for (i in 0 until 10) {
                        val r = if (i % 2 == 0) outer else inner
                        val a = Math.toRadians((-90.0 + i * 36.0))
                        val x = cx + r * cos(a).toFloat()
                        val y = cy + r * sin(a).toFloat()
                        if (i == 0) moveTo(x, y) else lineTo(x, y)
                    }
                    close()
                }
                drawPath(star, tint, style = stroke)
            }

            Glyph.FILTER -> {
                // 筛选：漏斗，上沿宽、收口后接一段短颈
                val funnel = Path().apply {
                    moveTo(w * 0.18f, h * 0.24f)
                    lineTo(w * 0.82f, h * 0.24f)
                    lineTo(w * 0.58f, h * 0.52f)
                    lineTo(w * 0.58f, h * 0.78f)
                    lineTo(w * 0.42f, h * 0.70f)
                    lineTo(w * 0.42f, h * 0.52f)
                    close()
                }
                drawPath(funnel, tint, style = stroke)
            }

            Glyph.BOOK -> {
                // 教材：摊开的书页，中脊垂直，左右微弧收拢
                val leftPage = Path().apply {
                    moveTo(w * 0.50f, h * 0.26f)
                    quadraticTo(w * 0.34f, h * 0.19f, w * 0.16f, h * 0.23f)
                    lineTo(w * 0.16f, h * 0.75f)
                    quadraticTo(w * 0.34f, h * 0.71f, w * 0.50f, h * 0.79f)
                }
                val rightPage = Path().apply {
                    moveTo(w * 0.50f, h * 0.26f)
                    quadraticTo(w * 0.66f, h * 0.19f, w * 0.84f, h * 0.23f)
                    lineTo(w * 0.84f, h * 0.75f)
                    quadraticTo(w * 0.66f, h * 0.71f, w * 0.50f, h * 0.79f)
                }
                drawPath(leftPage, tint, style = stroke)
                drawPath(rightPage, tint, style = stroke)
                drawLine(tint, Offset(w * 0.50f, h * 0.26f), Offset(w * 0.50f, h * 0.79f), stroke.width, StrokeCap.Round)
            }

            Glyph.CERTIFICATE -> {
                // 电子证明：圆角文档 + 两行正文 + 右下角印章圆环
                val doc = Path().apply {
                    moveTo(w * 0.52f, h * 0.82f)
                    lineTo(w * 0.24f, h * 0.82f)
                    quadraticTo(w * 0.18f, h * 0.82f, w * 0.18f, h * 0.76f)
                    lineTo(w * 0.18f, h * 0.22f)
                    quadraticTo(w * 0.18f, h * 0.16f, w * 0.24f, h * 0.16f)
                    lineTo(w * 0.72f, h * 0.16f)
                    quadraticTo(w * 0.78f, h * 0.16f, w * 0.78f, h * 0.22f)
                    lineTo(w * 0.78f, h * 0.50f)
                }
                drawPath(doc, tint, style = stroke)
                drawLine(tint, Offset(w * 0.32f, h * 0.34f), Offset(w * 0.64f, h * 0.34f), stroke.width, StrokeCap.Round)
                drawLine(tint, Offset(w * 0.32f, h * 0.50f), Offset(w * 0.52f, h * 0.50f), stroke.width, StrokeCap.Round)
                drawCircle(tint, radius = w * 0.14f, center = Offset(w * 0.70f, h * 0.69f), style = stroke)
            }

            Glyph.FOLDER -> {
                // 文件夹：顶部左侧小耳标 + 圆角矩形主体（用于课件）
                val folder = Path().apply {
                    moveTo(w * 0.16f, h * 0.30f)
                    quadraticTo(w * 0.16f, h * 0.22f, w * 0.24f, h * 0.22f)
                    lineTo(w * 0.42f, h * 0.22f)
                    lineTo(w * 0.50f, h * 0.32f)
                    lineTo(w * 0.78f, h * 0.32f)
                    quadraticTo(w * 0.84f, h * 0.32f, w * 0.84f, h * 0.38f)
                    lineTo(w * 0.84f, h * 0.72f)
                    quadraticTo(w * 0.84f, h * 0.78f, w * 0.78f, h * 0.78f)
                    lineTo(w * 0.22f, h * 0.78f)
                    quadraticTo(w * 0.16f, h * 0.78f, w * 0.16f, h * 0.72f)
                    close()
                }
                drawPath(folder, tint, style = stroke)
            }
        }
    }
}
