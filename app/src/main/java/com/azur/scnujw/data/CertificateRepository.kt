package com.azur.scnujw.data

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import com.azur.scnujw.data.network.CertificateApi
import com.azur.scnujw.data.network.CertificateApi.CertRecord
import com.azur.scnujw.data.network.CertificateApi.CertType
import com.azur.scnujw.data.network.CertificateApi.PrintDoc
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withContext
import java.util.concurrent.ConcurrentHashMap

/**
 * 电子证明：只放内存（不落库），退出登录时清空。
 * 列表、缩略图、下载三态都以 StateFlow 暴露；下载写入「下载/SCNU」后直接打开，再点一次按钮重新打开。
 * 成绩单 / 证明只取预览图（官方 getPdfPic），不下单；文件只从申请记录里的「下载到本地」取。
 */
class CertificateRepository(private val context: Context, private val api: CertificateApi) {

    data class State(
        val loading: Boolean = false,
        val loaded: Boolean = false,
        val error: String? = null,
        val transcripts: List<PrintDoc> = emptyList(),
        val proves: List<PrintDoc> = emptyList(),
        val types: List<CertType> = emptyList(),
        val records: List<CertRecord> = emptyList()
    )

    sealed interface Preview {
        data object Loading : Preview
        data class Ready(val bitmap: Bitmap) : Preview
        data class Failed(val message: String) : Preview
    }

    private val _state = MutableStateFlow(State())
    val state: StateFlow<State> = _state.asStateFlow()

    private val _previews = MutableStateFlow<Map<String, Preview>>(emptyMap())
    val previews: StateFlow<Map<String, Preview>> = _previews.asStateFlow()

    private val _downloads = MutableStateFlow<Map<String, DownloadCenter.DownloadState>>(emptyMap())
    val downloads: StateFlow<Map<String, DownloadCenter.DownloadState>> = _downloads.asStateFlow()

    /** 已保存的文件：再点下载按钮直接打开，不重复下载。 */
    private val saved = ConcurrentHashMap<String, Pair<Uri, String>>()

    /**
     * 拉取成绩单种类、证明种类、可下载证书与申请记录；[force] 为 false 时已有结果就不再请求。返回失败原因。
     * 四个接口互不依赖，并行请求（登录只发生一次，由 CertificateApi 内部加锁）。
     */
    suspend fun refresh(force: Boolean): String? {
        val current = _state.value
        if (current.loading || (!force && current.loaded)) return null
        _state.value = current.copy(loading = true, error = null)
        val (transcripts, proves, types, records) = coroutineScope {
            listOf(
                async { runCatching { api.fetchPrintDocs(CertificateApi.KIND_TRANSCRIPT) } },
                async { runCatching { api.fetchPrintDocs(CertificateApi.KIND_PROVE) } },
                async { runCatching { api.fetchCertTypes() } },
                async { runCatching { api.fetchRecords() } }
            ).map { it.await() }
        }
        @Suppress("UNCHECKED_CAST")
        val results = listOf(transcripts, proves, types, records) as List<Result<List<Any>>>
        // 文案带阶段（授权 / 登录 / 成绩单 / 证明 / 列表 / 记录），截图即可看出卡在哪一步
        val error = results.firstNotNullOfOrNull { it.exceptionOrNull() }
            ?.let { "电子证明查询失败：${it.message ?: it.javaClass.simpleName}" }
        _state.update { old ->
            @Suppress("UNCHECKED_CAST")
            old.copy(
                loading = false,
                loaded = old.loaded || results.any { it.isSuccess },
                error = error,
                transcripts = (transcripts as Result<List<PrintDoc>>).getOrDefault(old.transcripts),
                proves = (proves as Result<List<PrintDoc>>).getOrDefault(old.proves),
                types = (types as Result<List<CertType>>).getOrDefault(old.types),
                records = (records as Result<List<CertRecord>>).getOrDefault(old.records)
            )
        }
        return error
    }

    /** [key] 为成绩单 / 证明的 vcPrintTypeId，或可下载证书的 docNo。 */
    suspend fun loadPreview(key: String) {
        when (_previews.value[key]) {
            is Preview.Loading, is Preview.Ready -> return
            else -> Unit
        }
        _previews.update { it + (key to Preview.Loading) }
        val doc = _state.value.let { s -> (s.transcripts + s.proves).firstOrNull { it.id == key } }
        val result = runCatching {
            val bytes = if (doc != null) api.fetchDocPreview(doc) else api.fetchCertImage(key)
            withContext(Dispatchers.Default) { decode(bytes) } ?: error("预览图无法解码")
        }
        val preview: Preview = result.fold(
            onSuccess = { Preview.Ready(it) },
            // 展开区已在对应行内，去掉「预览：」阶段前缀；服务端原文（如「该打印类型没有数据」）保留
            onFailure = { Preview.Failed(it.message?.removePrefix("预览：") ?: "预览图获取失败") }
        )
        _previews.update { it + (key to preview) }
    }

    /** 下载申请记录里的文件（官方「下载到本地」）；返回失败原因（成功为 null）。 */
    suspend fun downloadRecord(record: CertRecord): String? =
        download("record-${record.orderId}") { progress -> api.downloadRecord(record, progress) }

    fun clear() {
        api.clear()
        saved.clear()
        _state.value = State()
        _previews.value = emptyMap()
        _downloads.value = emptyMap()
    }

    private suspend fun download(
        key: String,
        fetch: suspend ((Float) -> Unit) -> CertificateApi.Document
    ): String? {
        saved[key]?.let { (uri, mime) -> if (PublicDownloads.open(context, uri, mime)) return null }
        val existing = _downloads.value[key]
        if (existing != null && existing.downloadId != 0L && !existing.done && !existing.failed) return null

        // 进度按整百分比更新，避免每个数据块都刷新界面
        var lastPercent = -1
        setDownload(key, DownloadCenter.DownloadState(downloadId = IN_APP_DOWNLOAD))
        val result = runCatching {
            val document = fetch { progress ->
                val percent = (progress * 100).toInt()
                if (percent != lastPercent) {
                    lastPercent = percent
                    setDownload(key, DownloadCenter.DownloadState(downloadId = IN_APP_DOWNLOAD, progress = progress))
                }
            }
            val uri = withContext(Dispatchers.IO) {
                PublicDownloads.save(context, document.bytes, document.fileName, document.mime)
            }
            (uri to document.mime).also { saved[key] = it }
        }
        return result.fold(
            onSuccess = { (uri, mime) ->
                setDownload(key, DownloadCenter.DownloadState(downloadId = IN_APP_DOWNLOAD, progress = 1f, done = true))
                PublicDownloads.open(context, uri, mime)
                null
            },
            onFailure = {
                setDownload(key, DownloadCenter.DownloadState(failed = true))
                "下载失败：${it.message ?: "网络异常"}"
            }
        )
    }

    private fun setDownload(key: String, state: DownloadCenter.DownloadState) {
        _downloads.update { it + (key to state) }
    }

    /**
     * 预览图是 300dpi 整页拼图（实测成绩单 2480×7016，两页 A4 竖拼）：降采样到宽度不超过 [MAX_PREVIEW_WIDTH]，
     * 并用 RGB_565（预览是不透明 JPEG），原尺寸 ARGB 约 70MB，降采样后约 9MB。
     */
    private fun decode(bytes: ByteArray): Bitmap? {
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        var sample = 1
        while (bounds.outWidth / sample > MAX_PREVIEW_WIDTH) sample *= 2
        return BitmapFactory.decodeByteArray(
            bytes, 0, bytes.size,
            BitmapFactory.Options().apply {
                inSampleSize = sample
                inPreferredConfig = Bitmap.Config.RGB_565
            }
        )
    }

    companion object {
        /** 应用内下载没有系统下载 ID，用固定非零值让下载按钮进入进度态。 */
        private const val IN_APP_DOWNLOAD = 1L
        private const val MAX_PREVIEW_WIDTH = 1440

        fun recordKey(record: CertRecord) = "record-${record.orderId}"
    }
}
