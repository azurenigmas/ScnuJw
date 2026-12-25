package com.azur.scnujw.ui.screens

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Image
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import com.azur.scnujw.ui.components.RetryStatus
import com.azur.scnujw.ui.components.RetryStyle
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.CertificateRepository
import com.azur.scnujw.data.CertificateRepository.Preview
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.network.CertificateApi.CertRecord
import com.azur.scnujw.ui.components.DeckLoadingState
import com.azur.scnujw.ui.components.DeckStatus
import com.azur.scnujw.ui.components.DownloadButton
import com.azur.scnujw.ui.components.ExpandableContent
import com.azur.scnujw.ui.components.MinimalSegmented
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType

/**
 * 电子证明全屏列表：摘要行 + 成绩单 / 证明 / 申请记录分段（照搬作业页分段）→ 分组卡片行。
 * 成绩单与证明行点开为手风琴（与课件、学业模块同一实现：箭头旋转 + [ExpandableContent]），展开时才请求预览图。
 * 「证明」段末尾并入官方「可下载」证书（getUserCertList），只列名称与预览。
 * 只读：只取预览图，不下单、不发邮箱；文件只从申请记录里的「下载到本地」取。
 */
@Composable
fun CertificateImmersiveList(
    state: CertificateRepository.State,
    previews: Map<String, Preview>,
    downloads: Map<String, DownloadCenter.DownloadState>,
    tab: Int,
    onTabChange: (Int) -> Unit,
    onLoadPreview: (String) -> Unit,
    onDownloadRecord: (CertRecord) -> Unit,
    modifier: Modifier = Modifier,
    onRefresh: () -> Unit = {}
) {
    val topInset = LocalDetailTopInset.current
    // 首个结果到达之前一直算加载（打开页面那一刻请求可能还没发出）
    val loading = if (state.loading || (!state.loaded && state.error == null)) "正在获取电子证明" else null

    // 成绩单 / 证明两段统一成（预览键, 名称）
    val previewItems: List<Pair<String, String>> = when (tab) {
        0 -> state.transcripts.map { it.id to it.title }
        1 -> state.proves.map { it.id to it.title } + state.types.map { it.docNo to it.title }
        else -> emptyList()
    }
    val summary = when (tab) {
        0 -> "${previewItems.size} 种成绩单"
        1 -> "${previewItems.size} 种证明"
        else -> "${state.records.size} 条申请记录"
    }

    Column(modifier = modifier.fillMaxSize().padding(top = topInset)) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 20.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = summary,
                style = ScnuType.numeric(fontSize = 13.sp, fontWeight = FontWeight.Medium, color = ColorTokens.TextSecondary),
                modifier = Modifier.weight(1f)
            )
            MinimalSegmented(
                labels = listOf("成绩单", "证明", "申请记录"),
                selectedIndex = tab,
                onSelect = onTabChange
            )
        }

        val empty = if (tab == 2) state.records.isEmpty() else previewItems.isEmpty()
        if (state.error != null) {
            if (empty) {
                Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                    RetryStatus(
                        message = state.error,
                        onRetry = onRefresh,
                        loading = state.loading,
                        style = RetryStyle.CENTERED
                    )
                }
            } else {
                RetryStatus(
                    message = state.error,
                    onRetry = onRefresh,
                    loading = state.loading,
                    style = RetryStyle.CARD,
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp)
                )
            }
        }
        if (empty && state.error == null) {
            DeckStatus(
                loading = loading,
                glyph = Glyph.LINK,
                emptyText = when (tab) {
                    0 -> "校务行暂无可查看的成绩单"
                    1 -> "校务行暂无可查看的证明"
                    else -> "暂无申请记录"
                }
            )
        } else if (!empty) CompositionLocalProvider(LocalDetailTopInset provides 0.dp) {
            LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = detailListPadding()) {
                if (tab != 2) {
                    itemsIndexed(previewItems, key = { _, it -> "doc-${it.first}" }, contentType = { _, _ -> "cert_preview_row" }) { index, (key, title) ->
                        PreviewRow(
                            key = key,
                            title = title,
                            index = index,
                            count = previewItems.size,
                            preview = previews[key],
                            onExpand = { onLoadPreview(key) }
                        )
                    }
                } else {
                    itemsIndexed(state.records, key = { _, it -> "record-${it.orderId}" }, contentType = { _, _ -> "cert_record_row" }) { index, record ->
                        CertRecordRow(
                            record = record,
                            index = index,
                            count = state.records.size,
                            download = downloads[CertificateRepository.recordKey(record)] ?: DownloadCenter.DownloadState(),
                            onDownload = { onDownloadRecord(record) }
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun PreviewRow(
    key: String,
    title: String,
    index: Int,
    count: Int,
    preview: Preview?,
    onExpand: () -> Unit
) {
    var expanded by rememberSaveable(key) { mutableStateOf(false) }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.985f else 1f, AppMotion.microFeedback(), label = "certRowPress")
    val rotation by animateFloatAsState(if (expanded) 180f else 0f, AppMotion.microFeedback(), label = "certChevron")

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .groupedRow(index, count)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    scaleX = scale
                    scaleY = scale
                }
                .clickable(interactionSource = interaction, indication = null) {
                    expanded = !expanded
                    if (expanded) onExpand()
                }
                .heightIn(min = 62.dp)
                .padding(start = 18.dp, end = 16.dp, top = 12.dp, bottom = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                text = title,
                fontSize = 15.5.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f)
            )
            Spacer(Modifier.width(8.dp))
            LinearGlyph(
                glyph = Glyph.CHEVRON_DOWN,
                tint = ColorTokens.TextTertiary,
                modifier = Modifier
                    .size(14.dp)
                    .graphicsLayer { rotationZ = rotation },
                strokeWidthDp = 1.5f
            )
        }
        ExpandableContent(expanded) {
            CertPreview(preview, title, onRetry = onExpand)
        }
    }
}

/** 预览图：服务端现场生成，首次约 20–30 秒；加载中与失败都占住固定高度，避免卡片来回跳动。 */
@Composable
private fun CertPreview(preview: Preview?, title: String, onRetry: () -> Unit) {
    val shape = RoundedCornerShape(12.dp)
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 18.dp, end = 18.dp, bottom = 16.dp)
    ) {
        when (preview) {
            is Preview.Ready -> {
                val bitmap = remember(preview.bitmap) { preview.bitmap.asImageBitmap() }
                Image(
                    bitmap = bitmap,
                    contentDescription = title,
                    contentScale = ContentScale.FillWidth,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(shape)
                        .border(0.5.dp, ColorTokens.CardStroke, shape)
                )
            }
            is Preview.Failed -> Box(Modifier.fillMaxWidth().height(200.dp), contentAlignment = Alignment.Center) {
                RetryStatus(preview.message, onRetry = onRetry, style = RetryStyle.CENTERED)
            }
            else -> Box(Modifier.fillMaxWidth().height(200.dp)) {
                DeckLoadingState(text = "正在生成预览")
            }
        }
    }
}

@Composable
private fun CertRecordRow(
    record: CertRecord,
    index: Int,
    count: Int,
    download: DownloadCenter.DownloadState,
    onDownload: () -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .groupedRow(index, count)
            .heightIn(min = 66.dp)
            .padding(start = 18.dp, end = 12.dp, top = 12.dp, bottom = 12.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = record.title,
                fontSize = 15.5.sp,
                fontWeight = FontWeight.Medium,
                color = ColorTokens.TextPrimary,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis
            )
            val meta = listOf(messageTimeLabel(record.createTime), record.status)
                .filter { it.isNotBlank() }
                .joinToString(" · ")
            if (meta.isNotBlank()) {
                Spacer(Modifier.height(3.dp))
                Text(
                    text = meta,
                    style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextMeta),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }
        }
        Spacer(Modifier.width(12.dp))
        DownloadButton(state = download, onClick = onDownload)
    }
}
