package com.azur.scnujw.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType

/**
 * 功能页预览卡统一版式：一个主数字 + 一行说明 + 3 行列表 + 截断尾注。
 * 高度预算：头部 60 + 分隔 14.5 + 3 x 40 + 尾注 16 = 210.5dp，加 2 x 18dp 内边距后落在 248dp 卡片内。
 */
const val DeckPreviewRows = 3

private val DeckRowHeight = 40.dp
private val DeckMoreHintHeight = 16.dp

/**
 * 预览头：左侧小标签 + 西文衬线主数字（单位基线对齐），右侧一行弱说明。
 * 提供 [trailing]（如学期胶囊）时，右侧改为「胶囊在上、说明在下」，右对齐。
 * 主数字逐字符滚轮更新（切换学期时滚动，不淡入淡出）。
 */
@Composable
fun DeckPreviewHeader(
    label: String,
    value: String,
    unit: String? = null,
    meta: String? = null,
    metaColor: Color = ColorTokens.TextMeta,
    trailing: (@Composable () -> Unit)? = null
) {
    Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.Bottom) {
        Column(modifier = Modifier.weight(1f)) {
            Text(label, style = ScnuType.Caption.copy(color = ColorTokens.TextSecondary))
            Row {
                // 无数据时显示「--」并降为三级色，避免大号破折号像一根粗横杠
                val empty = value == "--"
                val color = if (empty) ColorTokens.TextTertiary else ColorTokens.TextPrimary
                OdometerText(
                    value = value,
                    color = color,
                    // 26sp SemiBold，比例数字 + 字距 -3%；单位 13sp Regular 次级色、间距 3dp，数字与汉字主次分明。
                    // Regular 字重在大字号下笔画过细，与旁边的中文对不上
                    style = ScnuType.numeral(
                        fontSize = 26.sp,
                        fontWeight = FontWeight.SemiBold,
                        letterSpacing = (-0.78).sp,
                        lineHeight = 30.sp,
                        color = color,
                        proportional = true
                    ),
                    modifier = Modifier
                        .alignByBaseline()
                        .clipToBounds()
                )
                if (!unit.isNullOrBlank()) {
                    Spacer(Modifier.width(3.dp))
                    Text(
                        text = unit,
                        fontSize = 13.sp,
                        color = ColorTokens.TextSecondary,
                        modifier = Modifier.alignByBaseline()
                    )
                }
            }
        }
        if (trailing != null) {
            Spacer(Modifier.width(12.dp))
            Column(horizontalAlignment = Alignment.End) {
                trailing()
                if (!meta.isNullOrBlank()) {
                    Spacer(Modifier.height(6.dp))
                    Text(
                        text = meta,
                        style = ScnuType.numeric(fontSize = 11.5.sp, color = metaColor),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        textAlign = TextAlign.End,
                        modifier = Modifier.padding(bottom = 8.dp)
                    )
                }
            }
        } else if (!meta.isNullOrBlank()) {
            Spacer(Modifier.width(12.dp))
            Text(
                text = meta,
                style = ScnuType.numeric(
                    fontSize = 11.5.sp,
                    fontWeight = if (metaColor != ColorTokens.TextMeta) FontWeight.Medium else FontWeight.Normal,
                    color = metaColor
                ),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.End,
                modifier = Modifier.padding(bottom = 8.dp)
            )
        }
    }
}

/** 头部与列表之间的发丝线（上 12dp / 下 2dp）；传入 [progress] 时在同一高度内化为极细进度条。 */
@Composable
fun DeckPreviewDivider(progress: Float? = null) {
    if (progress != null) {
        val clamped = progress.coerceIn(0f, 1f)
        Box(
            modifier = Modifier
                .padding(top = 10.dp, bottom = 2.dp)
                .fillMaxWidth()
                .height(2.5.dp)
                .clip(RoundedCornerShape(2.dp))
                .background(ColorTokens.GlassControl)
        ) {
            if (clamped > 0f) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(clamped)
                        .height(2.5.dp)
                        .clip(RoundedCornerShape(2.dp))
                        .background(ColorTokens.TextPrimary.copy(alpha = 0.72f))
                )
            }
        }
    } else {
        Box(
            modifier = Modifier
                .padding(top = 12.dp, bottom = 2.dp)
                .fillMaxWidth()
                .height(0.5.dp)
                .background(ColorTokens.Hairline)
        )
    }
}

/**
 * 截断尾注：总数多于预览行数时贴卡片底部右对齐「查看全部 · 共 X 门 >」，提示列表不止这几条。
 * 不单独响应点击，点卡片任意位置即展开全屏。总数不超过预览行数时不显示。
 */
@Composable
fun ColumnScope.DeckMoreHint(total: Int, unit: String) {
    if (total <= DeckPreviewRows) return
    Spacer(Modifier.weight(1f))
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(DeckMoreHintHeight),
        horizontalArrangement = Arrangement.End,
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = "查看全部 · 共 $total $unit",
            style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextSecondary, lineHeight = 16.sp),
            maxLines = 1
        )
        Spacer(Modifier.width(3.dp))
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextSecondary,
            modifier = Modifier.size(10.dp),
            strokeWidthDp = 1.5f
        )
    }
}

/** 预览行：40dp，标题 + 副标题两行；可选左侧 2.5dp 强调条；右侧自定义尾部。 */
@Composable
fun DeckPreviewRow(
    title: String,
    subtitle: String?,
    modifier: Modifier = Modifier,
    accent: Color? = null,
    trailing: @Composable RowScope.() -> Unit = {}
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .height(DeckRowHeight),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (accent != null) {
            Box(
                modifier = Modifier
                    .width(2.5.dp)
                    .height(26.dp)
                    .clip(RoundedCornerShape(2.dp))
                    .background(accent)
            )
            Spacer(Modifier.width(10.dp))
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = title,
                fontSize = 13.5.sp,
                lineHeight = 18.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            if (!subtitle.isNullOrBlank()) {
                Text(
                    text = subtitle,
                    style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextMeta, lineHeight = 15.sp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        Spacer(Modifier.width(12.dp))
        trailing()
    }
}

/** 主卡阴影：功能页顶层卡与我的页身份卡共用同一套参数（远距弥散 + 近距接触）。后层卡片不画阴影。 */
object CardShadow {
    val Far = 14.dp
    val Near = 1.5.dp
    val FarAmbient = Color.Black.copy(alpha = 0.10f)
    val FarSpot = Color.Black.copy(alpha = 0.12f)
    val NearAmbient = Color.Black.copy(alpha = 0.08f)
    val NearSpot = Color.Black.copy(alpha = 0.10f)
}

/** 预览行尾部文字：强调态 13sp SemiBold 主色；弱化态 11.5sp 三级色。 */
@Composable
fun DeckTrailingText(text: String, emphasized: Boolean = true) {
    Text(
        text = text,
        style = if (emphasized) {
            ScnuType.numeric(fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = ColorTokens.TextPrimary)
        } else {
            ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextTertiary)
        },
        maxLines = 1
    )
}
