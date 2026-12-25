package com.azur.scnujw.ui.components

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.Alignment
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.dp
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens

/**
 * 下载按钮三态：线性下载图标 -> 环形实时进度 -> PathMeasure 描边对勾。
 */
@Composable
fun DownloadButton(
    state: DownloadCenter.DownloadState,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    fileName: String = ""
) {
    val checkProgress by animateFloatAsState(
        targetValue = if (state.done) 1f else 0f,
        animationSpec = AppMotion.microFeedback(),
        label = "checkStroke"
    )
    val interaction = remember { MutableInteractionSource() }
    val ink = ColorTokens.Ink

    val active = state.downloadId != 0L && !state.done && !state.failed
    val label = when {
        state.done -> "打开文件"
        state.failed -> "重试下载"
        active -> "正在下载 ${(state.progress * 100).toInt()}%"
        else -> "下载文件"
    }
    Box(
        modifier = modifier
            .size(48.dp)
            .semantics { contentDescription = listOf(label, fileName).filter { it.isNotBlank() }.joinToString("，") }
            .clickable(
                interactionSource = interaction,
                indication = null,
                enabled = !active,
                role = Role.Button,
                onClick = onClick
            ),
        contentAlignment = Alignment.Center
    ) {
        Canvas(Modifier.size(34.dp)) {
            val w = size.width
            val h = size.height
            val stroke = Stroke(
                width = 1.5.dp.toPx(),
                cap = StrokeCap.Round,
                join = StrokeJoin.Round
            )

            drawCircle(
                color = ink.copy(alpha = 0.14f),
                radius = w / 2f - 1.dp.toPx(),
                style = Stroke(width = 0.7.dp.toPx())
            )

            when {
                state.done -> {
                    val check = Path().apply {
                        moveTo(w * 0.26f, h * 0.52f)
                        lineTo(w * 0.44f, h * 0.70f)
                        lineTo(w * 0.76f, h * 0.33f)
                    }
                    val measure = PathMeasure().apply { setPath(check, false) }
                    val length = measure.length
                    val end = length * checkProgress.coerceIn(0f, 1f)
                    if (end > 0f) {
                        val dest = Path()
                        measure.getSegment(0f, end, dest, true)
                        drawPath(dest, ink, style = stroke)
                    }
                }

                state.failed -> {
                    drawLine(ink, Offset(w * 0.32f, h * 0.32f), Offset(w * 0.68f, h * 0.68f), stroke.width, StrokeCap.Round)
                    drawLine(ink, Offset(w * 0.68f, h * 0.32f), Offset(w * 0.32f, h * 0.68f), stroke.width, StrokeCap.Round)
                }

                state.downloadId != 0L -> {
                    drawArc(
                        color = ink.copy(alpha = 0.18f),
                        startAngle = -90f,
                        sweepAngle = 360f,
                        useCenter = false,
                        style = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round)
                    )
                    drawArc(
                        color = ink,
                        startAngle = -90f,
                        sweepAngle = 360f * state.progress.coerceIn(0f, 1f),
                        useCenter = false,
                        style = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round)
                    )
                    val percentage = (state.progress * 100).toInt()
                    drawCircle(color = ink, radius = 1.2.dp.toPx(), center = Offset(w / 2f, h / 2f))
                    if (percentage >= 100) {
                        drawArc(
                            color = ink,
                            startAngle = -90f,
                            sweepAngle = 359.9f,
                            useCenter = false,
                            style = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round)
                        )
                    }
                }

                else -> {
                    drawLine(ink, Offset(w * 0.5f, h * 0.24f), Offset(w * 0.5f, h * 0.58f), stroke.width, StrokeCap.Round)
                    val arrow = Path().apply {
                        moveTo(w * 0.36f, h * 0.46f)
                        lineTo(w * 0.5f, h * 0.60f)
                        lineTo(w * 0.64f, h * 0.46f)
                    }
                    drawPath(arrow, ink, style = stroke)
                    drawLine(ink, Offset(w * 0.32f, h * 0.74f), Offset(w * 0.68f, h * 0.74f), stroke.width, StrokeCap.Round)
                }
            }
        }
    }
}
