package com.azur.scnujw.data

import android.app.DownloadManager
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Environment
import androidx.core.content.FileProvider
import com.azur.scnujw.data.local.MoodleFile
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.File

/**
 * 课件下载：移交系统 DownloadManager，三态由轮询查询驱动。
 */
class DownloadCenter(private val context: Context) {

    data class DownloadState(
        val downloadId: Long = 0L,
        val progress: Float = 0f,
        val done: Boolean = false,
        val failed: Boolean = false
    )

    private val manager = context.getSystemService(Context.DOWNLOAD_SERVICE) as DownloadManager
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _states = MutableStateFlow<Map<String, DownloadState>>(emptyMap())
    val states: StateFlow<Map<String, DownloadState>> = _states.asStateFlow()

    private val savedDownloads = context.getSharedPreferences("moodle_downloads", Context.MODE_PRIVATE)

    fun stateOf(fileId: String): DownloadState = _states.value[fileId] ?: DownloadState()

    @Synchronized
    fun enqueue(file: MoodleFile, authorizedUrl: String? = file.fileUrl) {
        val attachment = file.id.startsWith("attachment-")
        val savedId = if (attachment) savedDownloads.getLong(file.id, 0L) else 0L
        val existing = _states.value[file.id] ?: if (savedId == 0L) DownloadState() else readState(savedId)
        if (existing.done && destination(file).isFile) {
            _states.update { it + (file.id to existing) }
            open(file)
            return
        }
        if (existing.downloadId != 0L && !existing.done && !existing.failed) {
            if (file.id !in _states.value) track(file.id, existing)
            return
        }
        runCatching {
            val url = requireNotNull(authorizedUrl)
            if (existing.failed && existing.downloadId != 0L) {
                manager.remove(existing.downloadId)
            }
            if (attachment) check(destination(file).parentFile?.let { it.isDirectory || it.mkdirs() } == true)
            val request = DownloadManager.Request(Uri.parse(url))
                .setTitle(file.fileName)
                .setDescription(file.courseName)
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
                .setDestinationInExternalFilesDir(
                    context,
                    Environment.DIRECTORY_DOWNLOADS,
                    destinationName(file)
                )
                .setAllowedOverMetered(true)
                .setAllowedOverRoaming(false)

            val id = manager.enqueue(request)
            if (attachment) savedDownloads.edit().putLong(file.id, id).apply()
            track(file.id, DownloadState(downloadId = id))
        }.onFailure {
            _states.update { it + (file.id to existing.copy(done = false, failed = true)) }
        }
    }

    fun open(file: MoodleFile): Boolean {
        val target = destination(file)
        if (!target.isFile) {
            _states.update { it - file.id }
            return false
        }
        return runCatching {
            val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", target)
            val intent = Intent(Intent.ACTION_VIEW).apply {
                setDataAndType(uri, file.mimeType.ifBlank { "*/*" })
                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
            }
            context.startActivity(intent)
        }.isSuccess
    }

    private fun track(fileId: String, initial: DownloadState) {
        val downloadId = initial.downloadId
        _states.update { it + (fileId to initial) }
        scope.launch {
            while (true) {
                val state = readState(downloadId)
                _states.update { current ->
                    if (current[fileId]?.downloadId == downloadId) current + (fileId to state) else current
                }
                if (state.done || state.failed) break
                delay(1000)
            }
        }
    }

    private fun readState(downloadId: Long): DownloadState = runCatching {
        val query = DownloadManager.Query().setFilterById(downloadId)
        manager.query(query).use { cursor ->
            if (cursor == null || !cursor.moveToFirst()) return@use DownloadState(downloadId, failed = true)
            val status = cursor.getInt(cursor.getColumnIndexOrThrow(DownloadManager.COLUMN_STATUS))
            val downloaded = cursor.getLong(cursor.getColumnIndexOrThrow(DownloadManager.COLUMN_BYTES_DOWNLOADED_SO_FAR))
            val total = cursor.getLong(cursor.getColumnIndexOrThrow(DownloadManager.COLUMN_TOTAL_SIZE_BYTES))
            val progress = if (total > 0) (downloaded.toFloat() / total).coerceIn(0f, 1f) else 0f
            when (status) {
                DownloadManager.STATUS_SUCCESSFUL -> DownloadState(downloadId, 1f, done = true)
                DownloadManager.STATUS_FAILED -> DownloadState(downloadId, progress, failed = true)
                else -> DownloadState(downloadId, progress)
            }
        }
    }.getOrElse { DownloadState(downloadId, failed = true) }

    private fun destination(file: MoodleFile): File =
        File(context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS), destinationName(file))

    private fun destinationName(file: MoodleFile): String {
        val name = sanitize(file.fileName)
        return if (file.id.startsWith("attachment-")) "${file.id}/$name" else name
    }

    private fun sanitize(name: String): String {
        val cleaned = name.replace(Regex("""[\\/:*?"<>|]"""), "_").trim()
        return cleaned.takeUnless { it.isBlank() || it == "." || it == ".." } ?: "moodle_file"
    }
}
