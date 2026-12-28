package com.azur.scnujw

import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast

/**
 * 独立进程 [:crash] 的极简纯原生诊断页。
 * 不依赖 Compose、Material3、Backdrop 或任何着色器，确保在主进程闪退后 100% 可正常展示，
 * 让同学无需懂 ADB 即可一键复制完整报错并切换安全模式进入应用。
 */
class CrashReportActivity : Activity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        val report = intent.getStringExtra(CrashGuard.EXTRA_REPORT)
            ?: "未获取到详细堆栈，请尝试点击下方「安全模式进入应用」。"
        val summary = intent.getStringExtra(CrashGuard.EXTRA_REASON_SUMMARY)
            ?: "上次启动发生异常退出"
        val autoSafe = intent.getBooleanExtra(CrashGuard.EXTRA_AUTO_SAFE_MODE, true)

        val dp = { value: Int ->
            TypedValue.applyDimension(
                TypedValue.COMPLEX_UNIT_DIP,
                value.toFloat(),
                resources.displayMetrics
            ).toInt()
        }

        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.parseColor("#F6F7FA"))
            setPadding(dp(20), dp(48), dp(20), dp(24))
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT
            )
        }

        val titleView = TextView(this).apply {
            text = "SCNU 教务 · 闪退诊断"
            setTextColor(Color.parseColor("#111111"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 20f)
            setTypeface(Typeface.DEFAULT_BOLD)
        }

        val hintView = TextView(this).apply {
            text = buildString {
                append(summary)
                append("\n\n请先点「一键复制报错信息」发给开发者；")
                if (autoSafe) {
                    append("已自动关闭液态玻璃特效，点「以安全模式进入应用」通常可正常打开。")
                } else {
                    append("然后可点「以安全模式进入应用」跳过图形特效重试。")
                }
            }
            setTextColor(Color.parseColor("#4A4D57"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            setLineSpacing(dp(4).toFloat(), 1f)
            setPadding(0, dp(10), 0, dp(16))
        }

        val copyBtn = makeButton(
            text = "一键复制报错信息（发给开发者）",
            bgColor = Color.parseColor("#111318"),
            textColor = Color.WHITE,
            dp = dp
        ) {
            copyToClipboard(report)
        }

        val safeLaunchBtn = makeButton(
            text = "以安全模式进入应用（关闭液态玻璃）",
            bgColor = Color.parseColor("#2563EB"),
            textColor = Color.WHITE,
            dp = dp
        ) {
            CrashGuard.setSafeRenderMode(this, true)
            CrashGuard.clearPendingAndUnread(this)
            restartMain()
        }

        val normalRetryBtn = makeButton(
            text = "恢复默认特效重试",
            bgColor = Color.parseColor("#E6E8EE"),
            textColor = Color.parseColor("#22252C"),
            dp = dp
        ) {
            CrashGuard.setSafeRenderMode(this, false)
            CrashGuard.clearPendingAndUnread(this)
            restartMain()
        }

        val logBox = ScrollView(this).apply {
            background = GradientDrawable().apply {
                setColor(Color.WHITE)
                cornerRadius = dp(12).toFloat()
                setStroke(dp(1), Color.parseColor("#DFE2E8"))
            }
            setPadding(dp(12), dp(12), dp(12), dp(12))
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                0,
                1f
            ).apply {
                topMargin = dp(14)
            }
        }

        val logText = TextView(this).apply {
            text = report
            setTextColor(Color.parseColor("#22252C"))
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f)
            typeface = Typeface.MONOSPACE
            setTextIsSelectable(true)
        }
        logBox.addView(logText)

        root.addView(titleView)
        root.addView(hintView)
        root.addView(copyBtn, buttonParams(dp, topMargin = 0))
        root.addView(safeLaunchBtn, buttonParams(dp, topMargin = 10))
        root.addView(normalRetryBtn, buttonParams(dp, topMargin = 10))
        root.addView(logBox)

        setContentView(root)
    }

    private fun makeButton(
        text: String,
        bgColor: Int,
        textColor: Int,
        dp: (Int) -> Int,
        onClick: () -> Unit
    ): Button = Button(this).apply {
        this.text = text
        isAllCaps = false
        setTextColor(textColor)
        setTextSize(TypedValue.COMPLEX_UNIT_SP, 14.5f)
        gravity = Gravity.CENTER
        background = GradientDrawable().apply {
            setColor(bgColor)
            cornerRadius = dp(12).toFloat()
        }
        setPadding(dp(16), dp(12), dp(16), dp(12))
        setOnClickListener { onClick() }
    }

    private fun buttonParams(dp: (Int) -> Int, topMargin: Int): LinearLayout.LayoutParams =
        LinearLayout.LayoutParams(
            ViewGroup.LayoutParams.MATCH_PARENT,
            ViewGroup.LayoutParams.WRAP_CONTENT
        ).apply {
            this.topMargin = dp(topMargin)
        }

    private fun copyToClipboard(text: String) {
        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        cm?.setPrimaryClip(ClipData.newPlainText("ScnuJw 崩溃诊断", text))
        Toast.makeText(this, "已复制到剪贴板，直接粘贴发给开发者即可", Toast.LENGTH_LONG).show()
    }

    private fun restartMain() {
        val intent = Intent(this, MainActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
        }
        startActivity(intent)
        finish()
    }
}
