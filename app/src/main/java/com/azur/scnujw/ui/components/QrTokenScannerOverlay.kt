package com.azur.scnujw.ui.components

import android.Manifest
import android.content.pm.PackageManager
import android.net.Uri
import android.view.ViewGroup
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.azur.scnujw.data.network.LanPairingClient
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.ColorTokens
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

private val HexToken32 = Regex("^[0-9a-fA-F]{32}$")

/**
 * 扫码识别结果：区分局域网配对二维码（手机推送给电脑）与传统 32 位密钥二维码（导入到手机）。
 */
sealed class ScannedQrResult {
    data class PairDesktop(val rawUri: String) : ScannedQrResult()
    data class RawToken(val token: String) : ScannedQrResult()
}

/**
 * 解析扫码内容：同时支持 `scnujw://pair?...` 与传统 `scnujw://token?t=...` / 32 位十六进制密钥。
 */
internal fun parseScannedQrResult(raw: String): ScannedQrResult? {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return null
    if (LanPairingClient.parseUri(trimmed) != null) {
        return ScannedQrResult.PairDesktop(trimmed)
    }
    val token = parseScannedMoodleToken(trimmed)
    if (token != null) {
        return ScannedQrResult.RawToken(token)
    }
    return null
}

/**
 * 解析扫码内容：支持 `scnujw://token?t=<32位hex>` 或直接 32 位十六进制密钥。
 */
internal fun parseScannedMoodleToken(raw: String): String? {
    val trimmed = raw.trim()
    if (trimmed.isEmpty()) return null
    if (HexToken32.matches(trimmed)) return trimmed.lowercase()
    return runCatching {
        val uri = Uri.parse(trimmed)
        if (!uri.scheme.equals("scnujw", ignoreCase = true)) return null
        val host = uri.host.orEmpty()
        if (!host.equals("token", ignoreCase = true)) return null
        val candidate = uri.getQueryParameter("t")
            ?: uri.getQueryParameter("token")
            ?: uri.lastPathSegment
        candidate?.trim()?.takeIf { HexToken32.matches(it) }?.lowercase()
    }.getOrNull()
}

/**
 * 全屏离线扫码浮层：基于 CameraX + ZXing Core，零 GMS 依赖，
 * 支持扫描电脑端局域网配对二维码（`scnujw://pair?...`）与传统 32 位密钥二维码。
 */
@Composable
fun RootQrTokenScannerOverlay(
    pairDesktopMode: Boolean = true,
    onScanned: (ScannedQrResult) -> Unit,
    onDismiss: () -> Unit
) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val haptic = LocalHapticFeedback.current

    var hasPermission by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED
        )
    }
    var permissionDenied by remember { mutableStateOf(false) }
    var invalidHint by remember { mutableStateOf<String?>(null) }

    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        hasPermission = granted
        permissionDenied = !granted
    }

    LaunchedEffect(Unit) {
        if (!hasPermission) {
            launcher.launch(Manifest.permission.CAMERA)
        }
    }

    BackHandler(onBack = onDismiss)

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Color.Black)
    ) {
        if (hasPermission) {
            CameraQrPreview(
                lifecycleOwner = lifecycleOwner,
                onRawDecoded = { text ->
                    val parsed = parseScannedQrResult(text)
                    if (parsed != null) {
                        haptic.performHapticFeedback(HapticFeedbackType.LongPress)
                        onScanned(parsed)
                    } else if (text.trim().startsWith("scnujw://pair", ignoreCase = true)) {
                        invalidHint = "二维码格式无效或非局域网地址，请在电脑端重新生成"
                    } else {
                        invalidHint = if (pairDesktopMode) {
                            "未识别到电脑端同步二维码，请对准 ScnuJw 同步码"
                        } else {
                            "未识别到 ScnuJw 密钥二维码，请对准电脑端同步码"
                        }
                    }
                }
            )
            ScannerMaskOverlay()
        } else {
            Column(
                modifier = Modifier
                    .align(Alignment.Center)
                    .padding(horizontal = 32.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Text(
                    text = if (permissionDenied) "未获得相机权限" else "正在请求相机权限",
                    color = Color.White,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.SemiBold
                )
                Text(
                    text = "仅用于本地离线扫描电脑端 ScnuJw 同步二维码，不上传任何画面。",
                    color = Color.White.copy(alpha = 0.72f),
                    fontSize = 13.sp,
                    textAlign = TextAlign.Center
                )
                if (permissionDenied) {
                    Spacer(Modifier.height(4.dp))
                    Box(
                        modifier = Modifier
                            .clip(RoundedCornerShape(12.dp))
                            .background(Color.White)
                            .clickable { launcher.launch(Manifest.permission.CAMERA) }
                            .padding(horizontal = 20.dp, vertical = 10.dp)
                    ) {
                        Text("重新授权", color = Color.Black, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                    }
                }
            }
        }

        // Top close bar
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .statusBarsPadding()
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Box(
                modifier = Modifier
                    .size(40.dp)
                    .clip(CircleShape)
                    .background(Color.Black.copy(alpha = 0.45f))
                    .clickable(onClick = onDismiss),
                contentAlignment = Alignment.Center
            ) {
                LinearGlyph(
                    glyph = Glyph.CLOSE,
                    tint = Color.White,
                    modifier = Modifier.size(18.dp)
                )
            }
            Text(
                text = if (pairDesktopMode) "扫码对齐电脑端" else "扫码同步电脑密钥",
                color = Color.White,
                fontSize = 16.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(Modifier.size(40.dp))
        }

        // Bottom guidance caption
        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(horizontal = 28.dp, vertical = 40.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                text = invalidHint ?: if (pairDesktopMode) {
                    "对准电脑端 ScnuJw 中的同步二维码"
                } else {
                    "对准电脑端「设置 / 插件」中的同步二维码"
                },
                color = if (invalidHint != null) ColorTokens.UrgentAccent else Color.White.copy(alpha = 0.88f),
                fontSize = 13.5.sp,
                fontWeight = FontWeight.Medium,
                textAlign = TextAlign.Center
            )
            Text(
                text = if (pairDesktopMode) {
                    "同 Wi-Fi 下将本机密钥加密同步至电脑端，双端共用不互顶"
                } else {
                    "扫码后双端共用同一份密钥，不会互相顶号"
                },
                color = Color.White.copy(alpha = 0.60f),
                fontSize = 12.sp,
                textAlign = TextAlign.Center
            )
        }
    }
}

@Composable
private fun CameraQrPreview(
    lifecycleOwner: androidx.lifecycle.LifecycleOwner,
    onRawDecoded: (String) -> Unit
) {
    val context = LocalContext.current
    val mainExecutor = remember(context) { ContextCompat.getMainExecutor(context) }
    val analysisExecutor = remember { Executors.newSingleThreadExecutor() }
    val handled = remember { AtomicBoolean(false) }

    val reader = remember {
        MultiFormatReader().apply {
            setHints(
                mapOf(
                    DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                    DecodeHintType.TRY_HARDER to true
                )
            )
        }
    }

    var cameraProvider by remember { mutableStateOf<ProcessCameraProvider?>(null) }

    DisposableEffect(Unit) {
        onDispose {
            runCatching { cameraProvider?.unbindAll() }
            analysisExecutor.shutdown()
        }
    }

    AndroidView(
        modifier = Modifier.fillMaxSize(),
        factory = { ctx ->
            val previewView = PreviewView(ctx).apply {
                layoutParams = ViewGroup.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT
                )
                scaleType = PreviewView.ScaleType.FILL_CENTER
            }
            val future = ProcessCameraProvider.getInstance(ctx)
            future.addListener({
                val provider = runCatching { future.get() }.getOrNull() ?: return@addListener
                cameraProvider = provider
                val preview = Preview.Builder().build().also {
                    it.surfaceProvider = previewView.surfaceProvider
                }
                val analysis = ImageAnalysis.Builder()
                    .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                    .build()
                    .also { imgAnalysis ->
                        imgAnalysis.setAnalyzer(analysisExecutor) { image ->
                            try {
                                if (handled.get()) return@setAnalyzer
                                val decoded = decodeQrFromYuv(reader, image)
                                if (decoded != null) {
                                    if (parseScannedQrResult(decoded) != null) {
                                        if (handled.compareAndSet(false, true)) {
                                            mainExecutor.execute { onRawDecoded(decoded) }
                                        }
                                    } else {
                                        mainExecutor.execute { onRawDecoded(decoded) }
                                    }
                                }
                            } finally {
                                image.close()
                            }
                        }
                    }
                runCatching {
                    provider.unbindAll()
                    provider.bindToLifecycle(
                        lifecycleOwner,
                        CameraSelector.DEFAULT_BACK_CAMERA,
                        preview,
                        analysis
                    )
                }
            }, mainExecutor)
            previewView
        }
    )
}

private fun decodeQrFromYuv(reader: MultiFormatReader, image: ImageProxy): String? {
    val plane = image.planes.firstOrNull() ?: return null
    val buffer = plane.buffer
    val data = ByteArray(buffer.remaining())
    buffer.get(data)
    val width = image.width
    val height = image.height
    val rowStride = plane.rowStride

    val yData = if (rowStride == width) {
        data
    } else {
        ByteArray(width * height).also { out ->
            for (y in 0 until height) {
                val srcPos = y * rowStride
                if (srcPos + width <= data.size) {
                    System.arraycopy(data, srcPos, out, y * width, width)
                }
            }
        }
    }

    val source = PlanarYUVLuminanceSource(yData, width, height, 0, 0, width, height, false)
    return runCatching {
        reader.decodeWithState(BinaryBitmap(HybridBinarizer(source))).text
    }.getOrNull().also {
        reader.reset()
    }
}

@Composable
private fun ScannerMaskOverlay() {
    Canvas(
        modifier = Modifier
            .fillMaxSize()
            .graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }
    ) {
        val boxSize = (minOf(size.width, size.height) * 0.64f).coerceIn(220.dp.toPx(), 300.dp.toPx())
        val left = (size.width - boxSize) / 2f
        val top = (size.height - boxSize) / 2f - 24.dp.toPx()
        val corner = 24.dp.toPx()

        drawRect(Color.Black.copy(alpha = 0.56f))
        drawRoundRect(
            color = Color.Transparent,
            topLeft = Offset(left, top),
            size = Size(boxSize, boxSize),
            cornerRadius = CornerRadius(corner, corner),
            blendMode = BlendMode.Clear
        )
        drawRoundRect(
            color = Color.White.copy(alpha = 0.90f),
            topLeft = Offset(left, top),
            size = Size(boxSize, boxSize),
            cornerRadius = CornerRadius(corner, corner),
            style = Stroke(width = 2.dp.toPx())
        )
    }
}
