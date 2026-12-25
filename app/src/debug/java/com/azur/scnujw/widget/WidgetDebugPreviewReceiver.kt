package com.azur.scnujw.widget

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.util.Log
import com.azur.scnujw.data.WeekParser
import com.azur.scnujw.data.local.Course
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.io.File
import java.io.FileOutputStream
import java.time.LocalDate
import java.time.LocalDateTime

/**
 * 仅 debug 包生效：导出各尺寸与明暗主题下的小组件渲染图到 externalFilesDir/widget_previews，
 * 用于真机视觉走查与生成系统选择器预览图。
 */
class WidgetDebugPreviewReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        val pending = goAsync()
        CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
            try {
                val outDir = File(context.getExternalFilesDir(null), "widget_previews").apply { mkdirs() }
                val sample = buildSampleSnapshot()

                save(outDir, "preview_week_light.png", WeekRenderer.render(sample, 0, 340f, 340f, 2f, false, 24f).bitmap)
                save(outDir, "preview_week_dark.png", WeekRenderer.render(sample, 0, 340f, 340f, 2f, true, 24f).bitmap)
                save(outDir, "preview_week_afternoon_light.png", WeekRenderer.render(sample, 1, 340f, 340f, 2f, false, 24f).bitmap)
                save(outDir, "preview_week_evening_light.png", WeekRenderer.render(sample, 2, 340f, 340f, 2f, false, 24f).bitmap)
                save(outDir, "preview_day_list_light.png", DayRenderer.render(sample, 0, 340f, 180f, 2f, false, 24f).bitmap)
                save(outDir, "preview_day_list_dark.png", DayRenderer.render(sample, 0, 340f, 180f, 2f, true, 24f).bitmap)
                save(outDir, "preview_day_compact_light.png", DayRenderer.render(sample, 0, 165f, 165f, 2f, false, 24f).bitmap)
                save(outDir, "preview_day_compact_dark.png", DayRenderer.render(sample, 0, 165f, 165f, 2f, true, 24f).bitmap)
                save(outDir, "preview_day_strip_light.png", DayRenderer.render(sample, 0, 340f, 78f, 2f, false, 22f).bitmap)
                save(outDir, "preview_day_strip_dark.png", DayRenderer.render(sample, 0, 340f, 78f, 2f, true, 22f).bitmap)

                val live = WidgetSnapshot.load(context)
                if (live.signedIn && live.courses.isNotEmpty()) {
                    save(outDir, "live_week_light.png", WeekRenderer.render(live, 0, 340f, 340f, 2f, false, 24f).bitmap)
                    save(outDir, "live_day_light.png", DayRenderer.render(live, 0, 340f, 180f, 2f, false, 24f).bitmap)
                }
                Log.i("ScnuWidgetPreview", "exported to ${outDir.absolutePath}")
            } catch (t: Throwable) {
                Log.e("ScnuWidgetPreview", "export failed", t)
            } finally {
                pending.finish()
            }
        }
    }

    private fun save(dir: File, name: String, bmp: Bitmap) {
        FileOutputStream(File(dir, name)).use { out ->
            bmp.compress(Bitmap.CompressFormat.PNG, 100, out)
        }
        bmp.recycle()
    }

    private fun buildSampleSnapshot(): WidgetSnapshot {
        val semesterStart = LocalDate.of(2026, 9, 7) // 周一
        // 第 10 周周三 10:35（第 3 节进行中，1-2 节已结束，下午 5-6 节未开始）
        val now = LocalDateTime.of(2026, 11, 11, 10, 35)
        val mask = WeekParser.toMask("1-16周")
        fun c(id: String, name: String, code: String, day: Int, s: Int, e: Int, room: String, teacher: String) = Course(
            id = id, name = name, code = code, dayOfWeek = day, startSection = s, endSection = e,
            weekMask = mask, weeksText = "1-16周", room = room, campus = "汕尾校区",
            teacher = teacher, credit = "3.0", category = "必修", examMode = "考试",
            className = "", xnm = "2026", xqm = "3"
        )
        val courses = listOf(
            c("1", "计算机网络", "C01", 1, 1, 2, "南教 302", "陈明"),
            c("2", "数字信号处理", "C02", 1, 5, 6, "北教 204", "林岚"),
            c("3", "软件工程", "C03", 2, 3, 4, "南教 105", "周远"),
            c("4", "嵌入式系统设计", "C04", 2, 7, 8, "实验楼 401", "吴峰"),
            c("5", "通信原理", "C05", 3, 1, 2, "北教 108", "许清"),
            c("6", "计算机网络", "C01", 3, 3, 4, "南教 302", "陈明"),
            c("7", "JAVA语言程序设计", "C06", 3, 5, 6, "机房 202", "赵宁"),
            c("8", "大学体育", "C07", 4, 3, 4, "田径场", "刘健"),
            c("9", "数字信号处理", "C02", 4, 5, 6, "北教 204", "林岚"),
            c("10", "软件工程", "C03", 5, 1, 2, "南教 105", "周远"),
            c("11", "物联网安全导论", "C08", 5, 5, 6, "南教 408", "沈忱"),
            c("12", "形势与政策", "C09", 2, 9, 10, "南教 101", "李明"),
            c("13", "科技创新实践", "C10", 4, 9, 11, "实验楼 203", "王涛")
        )
        return WidgetSnapshot(
            signedIn = true,
            courses = courses,
            semesterStart = semesterStart,
            hideFreeDays = true,
            termLabel = "2026-27 秋",
            now = now
        )
    }
}
