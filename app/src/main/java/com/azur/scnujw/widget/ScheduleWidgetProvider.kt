package com.azur.scnujw.widget

import android.app.AlarmManager
import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.os.Build
import android.os.Bundle
import android.util.Log
import android.view.View
import android.widget.RemoteViews
import com.azur.scnujw.MainActivity
import com.azur.scnujw.R
import com.azur.scnujw.data.notification.ScnuNotifier
import com.azur.scnujw.worker.AcademicSyncWorker
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId
import kotlin.math.sqrt

internal enum class WidgetKind(
    val key: String,
    val defaultWidthDp: Float,
    val defaultHeightDp: Float,
    val todayLabel: String
) {
    WEEK("week", 340f, 340f, "回到本周"),
    DAY("day", 340f, 180f, "回到今天"),
    AGENDA("agenda", 340f, 170f, "查看")
}

abstract class ScheduleWidgetProvider : AppWidgetProvider() {

    internal abstract val kind: WidgetKind

    override fun onUpdate(context: Context, appWidgetManager: AppWidgetManager, appWidgetIds: IntArray) {
        updateAsync(context, appWidgetIds)
    }

    override fun onAppWidgetOptionsChanged(
        context: Context,
        appWidgetManager: AppWidgetManager,
        appWidgetId: Int,
        newOptions: Bundle
    ) {
        updateAsync(context, intArrayOf(appWidgetId))
    }

    override fun onReceive(context: Context, intent: Intent) {
        super.onReceive(context, intent)
        when (intent.action) {
            ACTION_NAVIGATE -> {
                val id = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
                if (id == AppWidgetManager.INVALID_APPWIDGET_ID) return
                val delta = intent.getIntExtra(EXTRA_DELTA, 0)
                if (delta == 0) {
                    WidgetPrefs.setOffset(context, id, 0)
                } else {
                    val limit = if (kind == WidgetKind.WEEK) 90 else 30
                    val next = (WidgetPrefs.getOffset(context, id) + delta).coerceIn(-limit, limit)
                    WidgetPrefs.setOffset(context, id, next)
                }
                updateAsync(context, intArrayOf(id))
            }
            ACTION_REFRESH -> {
                AcademicSyncWorker.enqueueImmediateRefresh(context.applicationContext)
                val mgr = AppWidgetManager.getInstance(context)
                val ids = mgr.getAppWidgetIds(ComponentName(context, javaClass))
                if (ids.isNotEmpty()) updateAsync(context, ids)
            }
            ACTION_TICK, Intent.ACTION_DATE_CHANGED, Intent.ACTION_TIME_CHANGED, Intent.ACTION_TIMEZONE_CHANGED -> {
                val mgr = AppWidgetManager.getInstance(context)
                val ids = mgr.getAppWidgetIds(ComponentName(context, javaClass))
                if (ids.isNotEmpty()) updateAsync(context, ids)
            }
        }
    }

    override fun onDeleted(context: Context, appWidgetIds: IntArray) {
        appWidgetIds.forEach { WidgetPrefs.clear(context, it) }
    }

    override fun onDisabled(context: Context) {
        WidgetUpdater.syncAlarm(context)
    }

    private fun updateAsync(context: Context, ids: IntArray) {
        if (ids.isEmpty()) return
        val pending = goAsync()
        val providerClass = this@ScheduleWidgetProvider.javaClass
        scope.launch {
            try {
                WidgetUpdater.renderWidgets(context.applicationContext, providerClass, kind, ids)
                WidgetUpdater.syncAlarm(context.applicationContext)
            } catch (t: Throwable) {
                Log.w(TAG, "widget update failed", t)
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val ACTION_NAVIGATE = "com.azur.scnujw.widget.ACTION_NAVIGATE"
        const val ACTION_REFRESH = "com.azur.scnujw.widget.ACTION_REFRESH"
        const val ACTION_TICK = "com.azur.scnujw.widget.ACTION_TICK"
        const val EXTRA_DELTA = "delta"
        private const val TAG = "ScnuWidget"
        private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    }
}

class WeekWidgetProvider : ScheduleWidgetProvider() {
    override val kind = WidgetKind.WEEK
}

class DayWidgetProvider : ScheduleWidgetProvider() {
    override val kind = WidgetKind.DAY
}

class AgendaWidgetProvider : ScheduleWidgetProvider() {
    override val kind = WidgetKind.AGENDA
}

internal object WidgetPrefs {
    private const val PREF_NAME = "scnu_widget_state"

    private fun prefs(context: Context) = context.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)

    fun getOffset(context: Context, widgetId: Int, today: LocalDate = LocalDate.now()): Int {
        val p = prefs(context)
        val savedDay = p.getLong("day_$widgetId", Long.MIN_VALUE)
        if (savedDay != today.toEpochDay()) return 0
        return p.getInt("off_$widgetId", 0)
    }

    fun setOffset(context: Context, widgetId: Int, offset: Int, today: LocalDate = LocalDate.now()) {
        prefs(context).edit()
            .putInt("off_$widgetId", offset)
            .putLong("day_$widgetId", today.toEpochDay())
            .apply()
    }

    fun clear(context: Context, widgetId: Int) {
        prefs(context).edit()
            .remove("off_$widgetId")
            .remove("day_$widgetId")
            .apply()
    }
}

object WidgetUpdater {

    private const val MAX_BITMAP_PIXELS = 2_000_000f
    private const val ALARM_REQUEST_CODE = 7041
    private const val UNLOCK_THROTTLE_MS = 5L * 60_000L

    @Volatile private var lastUnlockRefreshMs = 0L

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private val providers = listOf(
        WeekWidgetProvider::class.java to WidgetKind.WEEK,
        DayWidgetProvider::class.java to WidgetKind.DAY,
        AgendaWidgetProvider::class.java to WidgetKind.AGENDA
    )

    fun refreshAll(context: Context) {
        val appContext = context.applicationContext
        scope.launch {
            runCatching { refreshAllSuspend(appContext) }
                .onFailure { Log.w("ScnuWidget", "refreshAll failed", it) }
        }
    }

    suspend fun refreshIfUnlockThrottledSuspend(context: Context) {
        val now = System.currentTimeMillis()
        if (now - lastUnlockRefreshMs < UNLOCK_THROTTLE_MS) return
        lastUnlockRefreshMs = now
        refreshAllSuspend(context)
    }

    suspend fun refreshAllSuspend(context: Context) {
        val mgr = AppWidgetManager.getInstance(context)
        val active = providers.mapNotNull { (cls, kind) ->
            val ids = mgr.getAppWidgetIds(ComponentName(context, cls))
            if (ids.isEmpty()) null else Triple(cls, kind, ids)
        }
        if (active.isEmpty()) {
            cancelAlarm(context)
            return
        }
        val snap = WidgetSnapshot.load(context)
        active.forEach { (cls, kind, ids) ->
            renderWithSnapshot(context, cls, kind, ids, snap)
        }
        scheduleNextTick(context, snap)
    }

    internal suspend fun renderWidgets(
        context: Context,
        providerClass: Class<out ScheduleWidgetProvider>,
        kind: WidgetKind,
        ids: IntArray
    ) {
        val snap = WidgetSnapshot.load(context)
        renderWithSnapshot(context, providerClass, kind, ids, snap)
    }

    private fun renderWithSnapshot(
        context: Context,
        providerClass: Class<out ScheduleWidgetProvider>,
        kind: WidgetKind,
        ids: IntArray,
        snap: WidgetSnapshot
    ) {
        val mgr = AppWidgetManager.getInstance(context)
        val dark = isDarkMode(context)
        val radius = resolveCornerRadiusDp(context)
        val density = context.resources.displayMetrics.density
        val fontScale = context.resources.configuration.fontScale.coerceIn(1f, 1.25f)

        ids.forEach { id ->
            val options = mgr.getAppWidgetOptions(id)
            val (w, h) = resolveSizeDp(context, options, kind)
            val scale = resolveScale(w, h, density)
            val offset = WidgetPrefs.getOffset(context, id, snap.today)
            var deepLinkCard: String? = null
            val result = when (kind) {
                WidgetKind.WEEK -> WeekRenderer.render(snap, offset, w, h, scale, dark, radius, fontScale)
                WidgetKind.DAY -> DayRenderer.render(snap, offset, w, h, scale, dark, radius, fontScale)
                WidgetKind.AGENDA -> {
                    val (r, target) = AgendaRenderer.render(snap, w, h, scale, dark, radius, fontScale)
                    deepLinkCard = target
                    r
                }
            }

            val views = RemoteViews(context.packageName, R.layout.widget_schedule)
            views.setImageViewBitmap(R.id.widget_image, result.bitmap)
            views.setContentDescription(R.id.widget_image, result.description)
            val targetTab = if (kind == WidgetKind.AGENDA) ScnuNotifier.TARGET_TAB_HUB else ScnuNotifier.TARGET_TAB_TIMETABLE
            views.setOnClickPendingIntent(
                R.id.widget_root,
                openAppIntent(context, id, targetTab, result.targetWeek, deepLinkCard)
            )

            if (result.showNav || result.showRefresh) {
                views.setViewVisibility(R.id.widget_nav, View.VISIBLE)
                if (result.showNav) {
                    views.setViewVisibility(R.id.btn_prev, View.VISIBLE)
                    views.setViewVisibility(R.id.btn_next, View.VISIBLE)
                    views.setOnClickPendingIntent(R.id.btn_prev, navIntent(context, providerClass, id, -1))
                    views.setOnClickPendingIntent(R.id.btn_next, navIntent(context, providerClass, id, +1))
                } else {
                    views.setViewVisibility(R.id.btn_prev, View.GONE)
                    views.setViewVisibility(R.id.btn_next, View.GONE)
                }
                if (result.showRefresh) {
                    views.setViewVisibility(R.id.btn_refresh, View.VISIBLE)
                    views.setOnClickPendingIntent(R.id.btn_refresh, refreshIntent(context, providerClass, id))
                } else {
                    views.setViewVisibility(R.id.btn_refresh, View.GONE)
                }
                if (result.showToday) {
                    views.setViewVisibility(R.id.btn_today, View.VISIBLE)
                    views.setContentDescription(R.id.btn_today, kind.todayLabel)
                    views.setOnClickPendingIntent(R.id.btn_today, navIntent(context, providerClass, id, 0))
                } else {
                    views.setViewVisibility(R.id.btn_today, View.GONE)
                }
            } else {
                views.setViewVisibility(R.id.widget_nav, View.GONE)
            }

            mgr.updateAppWidget(id, views)
        }
    }

    internal fun syncAlarm(context: Context) {
        val mgr = AppWidgetManager.getInstance(context)
        val hasAny = providers.any { (cls, _) ->
            mgr.getAppWidgetIds(ComponentName(context, cls)).isNotEmpty()
        }
        if (!hasAny) {
            cancelAlarm(context)
            return
        }
        scope.launch {
            runCatching {
                val snap = WidgetSnapshot.load(context)
                scheduleNextTick(context, snap)
            }
        }
    }

    private fun scheduleNextTick(context: Context, snap: WidgetSnapshot) {
        val now = LocalDateTime.now()
        val today = now.toLocalDate()
        val nowMin = now.hour * 60 + now.minute
        val candidates = mutableListOf<LocalDateTime>()

        candidates += today.plusDays(1).atStartOfDay().plusSeconds(15)
        // 周日 18:00 触发下周预览
        if (now.dayOfWeek.value == 7 && now.hour < 18) {
            candidates += today.atTime(18, 0).plusSeconds(5)
        }

        val todayCourses = snap.coursesOn(today)
        todayCourses.forEach { c ->
            val range = snap.minutesOf(c)
            if (range.first > nowMin) {
                candidates += today.atTime(range.first / 60, range.first % 60).plusSeconds(5)
                if (range.first - nowMin in 1..60) {
                    candidates += now.plusMinutes(5)
                }
            }
            if (range.last > nowMin) {
                candidates += today.atTime(range.last / 60, range.last % 60).plusSeconds(5)
            }
            if (nowMin in range.first until range.last) {
                candidates += now.plusMinutes(10)
            }
        }
        snap.sectionTable.forEach { (_, pair) ->
            val s = WidgetSnapshot.toMinutes(pair.first)
            val e = WidgetSnapshot.toMinutes(pair.second)
            if (s > nowMin) candidates += today.atTime(s / 60, s % 60).plusSeconds(5)
            if (e > nowMin) candidates += today.atTime(e / 60, e % 60).plusSeconds(5)
        }

        val next = candidates.filter { it.isAfter(now.plusSeconds(20)) }.minOrNull() ?: return
        val triggerAt = next.atZone(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val am = context.getSystemService(Context.ALARM_SERVICE) as? AlarmManager ?: return
        val pi = tickIntent(context)
        runCatching {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S && am.canScheduleExactAlarms()) {
                am.setExactAndAllowWhileIdle(AlarmManager.RTC, triggerAt, pi)
            } else {
                am.setAndAllowWhileIdle(AlarmManager.RTC, triggerAt, pi)
            }
        }.onFailure {
            am.set(AlarmManager.RTC, triggerAt, pi)
        }
    }

    private fun cancelAlarm(context: Context) {
        val am = context.getSystemService(Context.ALARM_SERVICE) as? AlarmManager ?: return
        am.cancel(tickIntent(context))
    }

    private fun tickIntent(context: Context): PendingIntent {
        val intent = Intent(context, WidgetTickReceiver::class.java).apply {
            action = ScheduleWidgetProvider.ACTION_TICK
        }
        return PendingIntent.getBroadcast(
            context,
            ALARM_REQUEST_CODE,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    private fun openAppIntent(
        context: Context,
        widgetId: Int,
        targetTab: String,
        targetWeek: Int?,
        targetCard: String?
    ): PendingIntent {
        val intent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
            putExtra(ScnuNotifier.EXTRA_TARGET_TAB, targetTab)
            if (targetWeek != null) putExtra(ScnuNotifier.EXTRA_TARGET_WEEK, targetWeek)
            if (targetCard != null) putExtra(ScnuNotifier.EXTRA_TARGET_CARD, targetCard)
        }
        return PendingIntent.getActivity(
            context,
            widgetId * 20,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    private fun navIntent(
        context: Context,
        providerClass: Class<out ScheduleWidgetProvider>,
        widgetId: Int,
        delta: Int
    ): PendingIntent {
        val intent = Intent(context, providerClass).apply {
            action = ScheduleWidgetProvider.ACTION_NAVIGATE
            putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widgetId)
            putExtra(ScheduleWidgetProvider.EXTRA_DELTA, delta)
        }
        val code = widgetId * 20 + when (delta) {
            -1 -> 1
            1 -> 2
            else -> 3
        }
        return PendingIntent.getBroadcast(
            context,
            code,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    private fun refreshIntent(
        context: Context,
        providerClass: Class<out ScheduleWidgetProvider>,
        widgetId: Int
    ): PendingIntent {
        val intent = Intent(context, providerClass).apply {
            action = ScheduleWidgetProvider.ACTION_REFRESH
            putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widgetId)
        }
        return PendingIntent.getBroadcast(
            context,
            widgetId * 20 + 4,
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
    }

    private fun isDarkMode(context: Context): Boolean =
        (context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES

    private fun resolveCornerRadiusDp(context: Context): Float {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val px = runCatching {
                context.resources.getDimension(android.R.dimen.system_app_widget_background_radius)
            }.getOrDefault(0f)
            val dp = px / context.resources.displayMetrics.density
            if (dp in 14f..36f) return dp
        }
        return 24f
    }

    private fun resolveSizeDp(context: Context, options: Bundle, kind: WidgetKind): Pair<Float, Float> {
        val landscape = context.resources.configuration.orientation == Configuration.ORIENTATION_LANDSCAPE
        val minW = options.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, 0)
        val maxW = options.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH, 0)
        val minH = options.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, 0)
        val maxH = options.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT, 0)
        val rawW = (if (landscape) maxW else minW).takeIf { it > 0 }?.toFloat() ?: kind.defaultWidthDp
        val rawH = (if (landscape) minH else maxH).takeIf { it > 0 }?.toFloat() ?: kind.defaultHeightDp
        return rawW.coerceAtLeast(110f) to rawH.coerceAtLeast(56f)
    }

    private fun resolveScale(w: Float, h: Float, density: Float): Float {
        val rawPixels = w * h * density * density
        val capped = if (rawPixels > MAX_BITMAP_PIXELS) sqrt(MAX_BITMAP_PIXELS / (w * h)) else density
        return capped.coerceIn(1.25f, 4f)
    }
}

class WidgetTickReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val appContext = context.applicationContext
        val isUnlock = intent.action == Intent.ACTION_USER_PRESENT
        val pending = goAsync()
        CoroutineScope(SupervisorJob() + Dispatchers.Default).launch {
            try {
                if (isUnlock) {
                    WidgetUpdater.refreshIfUnlockThrottledSuspend(appContext)
                } else {
                    WidgetUpdater.refreshAllSuspend(appContext)
                }
            } catch (t: Throwable) {
                Log.w("ScnuWidget", "tick refresh failed", t)
            } finally {
                pending.finish()
            }
        }
    }
}
