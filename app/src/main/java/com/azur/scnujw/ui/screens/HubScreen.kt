package com.azur.scnujw.ui.screens

import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.CertificateRepository
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.AcademicOverview
import com.azur.scnujw.data.local.Announcement
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.CurriculumCourse
import com.azur.scnujw.data.local.CurriculumNode
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.data.network.effectiveGpa
import com.azur.scnujw.data.local.MoodleFile
import com.azur.scnujw.data.local.Quiz
import com.azur.scnujw.data.local.SecondClassGrade
import com.azur.scnujw.data.local.Textbook
import com.azur.scnujw.data.network.GradeDetailItem
import com.azur.scnujw.ui.EvaluationUiState
import com.azur.scnujw.ui.components.DeckGlassAlpha
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.OdometerText
import com.azur.scnujw.ui.components.RetryStatus
import com.azur.scnujw.ui.components.RetryStyle
import com.azur.scnujw.ui.components.deckCardStroke
import com.azur.scnujw.ui.components.frostedGlass
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.CoursePalette
import com.azur.scnujw.ui.theme.ScnuType
import com.azur.scnujw.util.DisplayTextFormatter
import java.util.Locale

/** 功能页六张核心学业 / 砺儒云全屏入口；评教、教材与电子证明归入下方 Bento 教务服务区。 */
enum class HubCard { GRADES, EXAMS, ACADEMIC, ASSIGNMENTS, FILES, ANNOUNCEMENTS }

/** 功能页下方 Bento 教务服务区三张按需磁贴。 */
enum class HubService { EVALUATION, TEXTBOOKS, CERTIFICATE }

object HubCardTitles {
    fun titleOf(card: HubCard): String = when (card) {
        HubCard.GRADES -> "成绩"
        HubCard.EXAMS -> "考试"
        HubCard.ACADEMIC -> "学业"
        HubCard.ASSIGNMENTS -> "作业"
        HubCard.FILES -> "课件"
        HubCard.ANNOUNCEMENTS -> "公告"
    }
}

private val BentoHeroCorner = 24.dp
private val BentoTileCorner = 22.dp
private const val MINUTE_MS = 60L * 1000L
private const val HOUR_MS = 60L * MINUTE_MS
private const val DAY_MS = 24L * HOUR_MS
private const val URGENT_WINDOW_MS = 48L * HOUR_MS

/** 学业情况相关数据：工作台磁贴与全屏页共用。 */
data class AcademicData(
    val overview: AcademicOverview? = null,
    val nodes: List<CurriculumNode> = emptyList(),
    val courses: List<CurriculumCourse> = emptyList()
)

/**
 * 功能页：Editorial Frosted-Glass Bento 工作台。
 *
 * 彻底告别书签堆叠的二次点击与遮挡，全部高频 / 低频模块按信息权重以错落玻璃磁贴铺开，一屏直达：
 * 1. 页眉：大标题「功能」+ 实时焦点脉冲胶囊（临期作业 / 待评教 / 近期考试 / 学期）；
 * 2. 砺儒云：作业 Hero 卡片（完成环 + 待交倒计时预览）+ 课件 / 公告双列计数磁贴；
 * 3. 学业：眉行内嵌学期切换胶囊 + 成绩（大号绩点 + 柱状分布条）/ 考试（倒计时 + 考场标签）双高卡 + 学业进度环形卡；
 * 4. 教务服务：教学评价 / 教材信息（只读）+ 电子证明（2 + 1 错落服务区）。
 */
@Composable
fun HubScreen(
    grades: List<Grade>,
    exams: List<Exam>,
    term: Term,
    assignments: List<Assignment>,
    files: List<MoodleFile>,
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    academic: AcademicData,
    onExpand: (HubCard, () -> Rect) -> Unit,
    onRequestTermPicker: (Rect) -> Unit,
    onOpenEvaluation: (() -> Rect) -> Unit,
    onOpenTextbooks: (() -> Rect) -> Unit,
    onOpenCertificate: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier,
    hiddenCard: HubCard? = null,
    hiddenService: HubService? = null,
    evaluation: EvaluationUiState = EvaluationUiState(),
    textbooks: List<Textbook> = emptyList(),
    textbookLoading: Boolean = false,
    certificate: CertificateRepository.State = CertificateRepository.State(),
    loading: Map<HubCard, String> = emptyMap(),
    errors: Map<HubCard, String> = emptyMap(),
    onRetry: (HubCard) -> Unit = {}
) {
    val now = System.currentTimeMillis()
    val pendingAssignments = remember(assignments) {
        assignments.filter { !it.submitted }
            .sortedBy { if (it.dueDate <= 0L) Long.MAX_VALUE else it.dueDate }
    }
    val urgentCount = remember(pendingAssignments, now) {
        pendingAssignments.count { it.dueDate > now && (it.dueDate - now) <= URGENT_WINDOW_MS }
    }
    val nextExam = remember(exams, now) {
        exams.filter { it.timestamp > now }.minByOrNull { it.timestamp }
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 16.dp)
            .padding(bottom = 124.dp)
    ) {
        // 0. 页眉：标题 + 动态焦点状态胶囊（临期作业可点击直达作业页）
        HubPageHeader(
            urgentAssignments = urgentCount,
            pendingEvals = evaluation.pending,
            nextExam = nextExam,
            now = now,
            termLabel = term.shortLabel,
            onUrgentAssignmentsClick = { onExpand(HubCard.ASSIGNMENTS) { Rect.Zero } }
        )

        // 1. 砺儒云工作区（1 Hero + 2 Compact）
        BentoSectionEyebrow(
            title = "砺儒云",
            trailing = {
                val summary = when {
                    errors[HubCard.ASSIGNMENTS] != null -> "同步异常"
                    loading[HubCard.ASSIGNMENTS] != null && assignments.isEmpty() -> "同步中"
                    assignments.isEmpty() -> "Moodle"
                    pendingAssignments.isEmpty() -> "全部已完成"
                    else -> "已完成 ${assignments.size - pendingAssignments.size} / ${assignments.size}"
                }
                Text(
                    text = summary,
                    style = ScnuType.numeric(
                        fontSize = 11.5.sp,
                        color = if (errors[HubCard.ASSIGNMENTS] != null) ColorTokens.Danger else ColorTokens.TextMeta
                    )
                )
            }
        )
        AssignmentsHeroTile(
            assignments = assignments,
            pending = pendingAssignments,
            urgentCount = urgentCount,
            now = now,
            loading = loading[HubCard.ASSIGNMENTS],
            error = errors[HubCard.ASSIGNMENTS],
            hidden = hiddenCard == HubCard.ASSIGNMENTS,
            onClick = { rect -> onExpand(HubCard.ASSIGNMENTS, rect) }
        )
        Spacer(Modifier.height(10.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            FilesCompactTile(
                files = files,
                loading = loading[HubCard.FILES],
                error = errors[HubCard.FILES],
                hidden = hiddenCard == HubCard.FILES,
                onClick = { rect -> onExpand(HubCard.FILES, rect) },
                modifier = Modifier.weight(1f)
            )
            AnnouncementsCompactTile(
                announcements = announcements,
                quizzes = quizzes,
                loading = loading[HubCard.ANNOUNCEMENTS],
                error = errors[HubCard.ANNOUNCEMENTS],
                hidden = hiddenCard == HubCard.ANNOUNCEMENTS,
                onClick = { rect -> onExpand(HubCard.ANNOUNCEMENTS, rect) },
                modifier = Modifier.weight(1f)
            )
        }

        // 2. 学业数据区（眉行直接带学期选择器 + 成绩/考试双高数据卡 + 学业进度环形卡）
        Spacer(Modifier.height(22.dp))
        BentoSectionEyebrow(
            title = "学业",
            trailing = { TermChip(term = term, onClick = onRequestTermPicker) }
        )
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            GradesMetricTile(
                grades = grades,
                loading = loading[HubCard.GRADES],
                error = errors[HubCard.GRADES],
                hidden = hiddenCard == HubCard.GRADES,
                onClick = { rect -> onExpand(HubCard.GRADES, rect) },
                modifier = Modifier.weight(1.04f)
            )
            ExamsMetricTile(
                exams = exams,
                nextExam = nextExam,
                now = now,
                loading = loading[HubCard.EXAMS],
                error = errors[HubCard.EXAMS],
                hidden = hiddenCard == HubCard.EXAMS,
                onClick = { rect -> onExpand(HubCard.EXAMS, rect) },
                modifier = Modifier.weight(0.96f)
            )
        }
        Spacer(Modifier.height(10.dp))
        AcademicProgressBannerTile(
            academic = academic,
            loading = loading[HubCard.ACADEMIC],
            error = errors[HubCard.ACADEMIC],
            hidden = hiddenCard == HubCard.ACADEMIC,
            onClick = { rect -> onExpand(HubCard.ACADEMIC, rect) }
        )

        // 3. 教务服务区（低频与按需开放：2 + 1 错落磁贴）
        Spacer(Modifier.height(22.dp))
        BentoSectionEyebrow(
            title = "教务服务",
            trailing = {
                Text(
                    text = "按需查看",
                    style = ScnuType.Caption.copy(color = ColorTokens.TextMeta)
                )
            }
        )
        ServiceBentoSection(
            evaluation = evaluation,
            textbooks = textbooks,
            textbookLoading = textbookLoading,
            certificate = certificate,
            hiddenService = hiddenService,
            onOpenEvaluation = onOpenEvaluation,
            onOpenTextbooks = onOpenTextbooks,
            onOpenCertificate = onOpenCertificate
        )
    }
}

// ---------------------------------------------------------------- 页眉与区块眉行

@Composable
private fun HubPageHeader(
    urgentAssignments: Int,
    pendingEvals: Int,
    nextExam: Exam?,
    now: Long,
    termLabel: String,
    onUrgentAssignmentsClick: () -> Unit = {}
) {
    val examDays = nextExam?.let { DisplayTextFormatter.calendarDaysUntil(it.timestamp, now).coerceAtLeast(0L).toInt() }
    val (pillText, pillAccent) = when {
        urgentAssignments > 0 -> "$urgentAssignments 项作业临期" to ColorTokens.UrgentAccent
        examDays != null && examDays <= 14 -> {
            val label = if (examDays == 0) "今日有考试" else "距考试 $examDays 天"
            label to CoursePalette.tone(0).content
        }
        pendingEvals > 0 -> "$pendingEvals 门待评教" to CoursePalette.tone(2).content
        else -> termLabel to null
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 4.dp, end = 4.dp, top = 18.dp, bottom = 14.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = "功能",
            style = ScnuType.Title.copy(
                fontSize = 22.sp,
                lineHeight = 28.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = (-0.4).sp
            ),
            modifier = Modifier.weight(1f)
        )
        HeaderFocusPill(
            text = pillText,
            accent = pillAccent,
            onClick = if (urgentAssignments > 0) onUrgentAssignmentsClick else null
        )
    }
}

@Composable
private fun HeaderFocusPill(
    text: String,
    accent: Color?,
    onClick: (() -> Unit)? = null
) {
    val bg = accent?.copy(alpha = 0.13f) ?: ColorTokens.GlassControl
    val fg = accent ?: ColorTokens.TextSecondary
    Row(
        modifier = Modifier
            .clip(RoundedCornerShape(12.dp))
            .background(bg)
            .then(
                if (onClick != null) Modifier.clickable(role = Role.Button, onClick = onClick) else Modifier
            )
            .padding(horizontal = 10.dp, vertical = 5.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (accent != null) {
            Box(
                modifier = Modifier
                    .size(5.dp)
                    .clip(CircleShape)
                    .background(accent)
            )
            Spacer(Modifier.width(6.dp))
        }
        Text(
            text = text,
            style = ScnuType.numeric(
                fontSize = 11.5.sp,
                fontWeight = if (accent != null) FontWeight.SemiBold else FontWeight.Medium,
                color = fg,
                lineHeight = 14.sp
            ),
            maxLines = 1
        )
    }
}

@Composable
private fun BentoSectionEyebrow(
    title: String,
    trailing: (@Composable () -> Unit)? = null
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 4.dp, end = 4.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = title,
            style = ScnuType.Overline.copy(
                fontSize = 13.sp,
                fontWeight = FontWeight.SemiBold,
                letterSpacing = 0.2.sp,
                color = ColorTokens.TextSecondary
            ),
            modifier = Modifier.weight(1f)
        )
        if (trailing != null) {
            Spacer(Modifier.width(12.dp))
            trailing()
        }
    }
}

// ---------------------------------------------------------------- 统一毛玻璃 Bento 容器

@Composable
private fun BentoGlassCard(
    onClick: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier,
    corner: Dp = BentoTileCorner,
    washTint: Color? = null,
    hidden: Boolean = false,
    fillHeight: Boolean = true,
    padding: Dp = 16.dp,
    content: @Composable ColumnScope.() -> Unit
) {
    val ambient = LocalAmbientBackdrop.current
    val shape = remember(corner) { RoundedCornerShape(corner) }
    val bounds = remember { BoundsRef() }
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val scale by animateFloatAsState(
        targetValue = if (pressed) 0.976f else 1f,
        animationSpec = AppMotion.microFeedback(),
        label = "bentoPress"
    )

    // 形变浮层盖住期间只隐藏内部内容，保留毛玻璃底座与外侧投影：
    // 浮层用同源同参的环境光毛玻璃整幅覆盖表面，外侧投影保持连续，收回末帧移除浮层时零闪烁、零投影突现。
    Box(
        modifier = modifier
            .onGloballyPositioned { bounds.rect = it.boundsInRoot() }
            .graphicsLayer {
                scaleX = scale
                scaleY = scale
            }
            .frostedGlass(
                backdrop = ambient,
                shape = { shape },
                surface = { ColorTokens.CardSurface.copy(alpha = DeckGlassAlpha) },
                highlightAlpha = { 0f },
                shadowAlpha = { 0.86f }
            )
            .deckCardStroke(corner)
            .clip(shape)
            .clickable(interactionSource = interaction, indication = null, role = Role.Button) {
                onClick { bounds.rect }
            }
    ) {
        Column(
            modifier = Modifier
                .then(if (fillHeight) Modifier.fillMaxSize() else Modifier.fillMaxWidth())
                .graphicsLayer { alpha = if (hidden) 0f else 1f }
                .bentoWash(washTint)
                .padding(padding),
            content = content
        )
    }
}

private fun Modifier.bentoWash(washTint: Color?): Modifier = if (washTint == null) this else drawBehind {
    drawCircle(
        brush = Brush.radialGradient(
            colors = listOf(washTint.copy(alpha = 0.11f), Color.Transparent),
            center = Offset(size.width * 0.92f, size.height * 0.12f),
            radius = maxOf(size.width, size.height) * 0.72f
        ),
        center = Offset(size.width * 0.92f, size.height * 0.12f),
        radius = maxOf(size.width, size.height) * 0.72f
    )
}

/**
 * 供根级 MorphOverlay.startContent 复用：与功能页 Bento 磁贴像素级一致的角晕、描边与内层内容。
 */
@Composable
fun HubCardMorphStart(
    card: HubCard,
    grades: List<Grade>,
    exams: List<Exam>,
    assignments: List<Assignment>,
    files: List<MoodleFile>,
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    academic: AcademicData,
    loading: Map<HubCard, String> = emptyMap(),
    errors: Map<HubCard, String> = emptyMap()
) {
    val now = remember { System.currentTimeMillis() }
    val pendingAssignments = remember(assignments) {
        assignments.filter { !it.submitted }
            .sortedBy { if (it.dueDate <= 0L) Long.MAX_VALUE else it.dueDate }
    }
    val urgentCount = remember(pendingAssignments, now) {
        pendingAssignments.count { it.dueDate > now && (it.dueDate - now) <= URGENT_WINDOW_MS }
    }
    val nextExam = remember(exams, now) {
        exams.filter { it.timestamp > now }.minByOrNull { it.timestamp }
    }
    val corner = if (card == HubCard.ASSIGNMENTS) BentoHeroCorner else BentoTileCorner
    val padding = if (card == HubCard.ASSIGNMENTS) 18.dp else 16.dp
    val washTint = when (card) {
        HubCard.ASSIGNMENTS -> if (urgentCount > 0) ColorTokens.UrgentAccent else CoursePalette.tone(0).tint
        HubCard.GRADES -> if (grades.isNotEmpty()) CoursePalette.tone(1).tint else null
        HubCard.EXAMS -> if (nextExam != null) CoursePalette.tone(4).tint else null
        HubCard.ACADEMIC -> CoursePalette.tone(0).tint
        else -> null
    }
    Column(
        modifier = Modifier
            .fillMaxSize()
            .bentoWash(washTint)
            .deckCardStroke(corner)
            .padding(padding)
    ) {
        when (card) {
            HubCard.ASSIGNMENTS -> AssignmentsHeroBody(
                assignments = assignments,
                pending = pendingAssignments,
                urgentCount = urgentCount,
                now = now,
                loading = loading[card],
                error = errors[card]
            )
            HubCard.FILES -> FilesCompactBody(files = files, loading = loading[card], error = errors[card])
            HubCard.ANNOUNCEMENTS -> AnnouncementsCompactBody(
                announcements = announcements,
                quizzes = quizzes,
                loading = loading[card],
                error = errors[card]
            )
            HubCard.GRADES -> GradesMetricBody(grades = grades, loading = loading[card], error = errors[card])
            HubCard.EXAMS -> ExamsMetricBody(
                exams = exams,
                nextExam = nextExam,
                now = now,
                loading = loading[card],
                error = errors[card]
            )
            HubCard.ACADEMIC -> AcademicProgressBannerBody(
                academic = academic,
                loading = loading[card],
                error = errors[card]
            )
        }
    }
}

/** 供「教务服务」三个 Bento 磁贴的 MorphOverlay.startContent 复用，收回末帧与磁贴逐像素对齐。 */
@Composable
fun ServiceTileMorphStart(
    service: HubService,
    evaluation: EvaluationUiState = EvaluationUiState(),
    textbooks: List<Textbook> = emptyList(),
    textbookLoading: Boolean = false,
    certificate: CertificateRepository.State = CertificateRepository.State()
) {
    val padding = if (service == HubService.CERTIFICATE) 0.dp else 16.dp
    Column(
        modifier = Modifier
            .fillMaxSize()
            .deckCardStroke(BentoTileCorner)
            .padding(padding)
    ) {
        when (service) {
            HubService.EVALUATION -> EvaluationServiceBody(evaluation)
            HubService.TEXTBOOKS -> TextbookServiceBody(textbooks, textbookLoading)
            HubService.CERTIFICATE -> CertificateServiceBody(certificate)
        }
    }
}

@Composable
private fun IconBadge(
    glyph: Glyph,
    tone: CoursePalette.CourseTone,
    size: Dp = 30.dp,
    iconSize: Dp = 15.dp,
    corner: Dp = 9.dp
) {
    Box(
        modifier = Modifier
            .size(size)
            .clip(RoundedCornerShape(corner))
            .background(tone.tint.copy(alpha = 0.16f)),
        contentAlignment = Alignment.Center
    ) {
        LinearGlyph(
            glyph = glyph,
            tint = tone.content,
            modifier = Modifier.size(iconSize),
            strokeWidthDp = 1.6f
        )
    }
}

// ---------------------------------------------------------------- 区块一：砺儒云 Bento

@Composable
private fun AssignmentsHeroTile(
    assignments: List<Assignment>,
    pending: List<Assignment>,
    urgentCount: Int,
    now: Long,
    loading: String?,
    error: String?,
    hidden: Boolean,
    onClick: (() -> Rect) -> Unit
) {
    val tone = if (urgentCount > 0) CoursePalette.tone(2) else CoursePalette.tone(0)
    BentoGlassCard(
        onClick = onClick,
        corner = BentoHeroCorner,
        washTint = if (urgentCount > 0) ColorTokens.UrgentAccent else tone.tint,
        hidden = hidden,
        fillHeight = false,
        padding = 18.dp,
        modifier = Modifier.fillMaxWidth()
    ) {
        AssignmentsHeroBody(assignments, pending, urgentCount, now, loading, error)
    }
}

@Composable
private fun ColumnScope.AssignmentsHeroBody(
    assignments: List<Assignment>,
    pending: List<Assignment>,
    urgentCount: Int,
    now: Long,
    loading: String?,
    error: String?
) {
    val tone = if (urgentCount > 0) CoursePalette.tone(2) else CoursePalette.tone(0)
    val total = assignments.size
    val completed = (total - pending.size).coerceAtLeast(0)
    val ratio = if (total > 0) completed.toFloat() / total.toFloat() else 0f

    // 顶行：图标 + 名称 + 临期/异常提示 + 右箭头
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = Glyph.CHECK, tone = tone, size = 28.dp, iconSize = 14.dp, corner = 9.dp)
        Spacer(Modifier.width(8.dp))
        Text(
            text = "作业",
            fontSize = 14.5.sp,
            fontWeight = FontWeight.SemiBold,
            color = ColorTokens.TextPrimary
        )
        Spacer(Modifier.weight(1f))
        when {
            urgentCount > 0 -> BentoBadge(text = "$urgentCount 项 48h 内", accent = ColorTokens.UrgentAccent)
            error != null -> BentoBadge(text = "未能更新", accent = ColorTokens.Danger)
            loading != null && assignments.isEmpty() -> BentoBadge(text = "同步中", accent = null)
        }
        Spacer(Modifier.width(6.dp))
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(13.dp),
            strokeWidthDp = 1.5f
        )
    }

    Spacer(Modifier.height(12.dp))

    // 主数字 + 右侧完成环
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Row(verticalAlignment = Alignment.Bottom) {
                val emptyValue = assignments.isEmpty() && loading != null
                val displayValue = if (emptyValue) "--" else pending.size.toString()
                val numColor = if (emptyValue) ColorTokens.TextTertiary else ColorTokens.TextPrimary
                OdometerText(
                    value = displayValue,
                    color = numColor,
                    style = ScnuType.numeral(
                        fontSize = 32.sp,
                        fontWeight = FontWeight.SemiBold,
                        letterSpacing = (-0.96).sp,
                        lineHeight = 36.sp,
                        color = numColor,
                        proportional = true
                    ),
                    modifier = Modifier.alignByBaseline().clipToBounds()
                )
                Spacer(Modifier.width(5.dp))
                Text(
                    text = if (pending.isEmpty() && assignments.isNotEmpty()) "项待交 · 已清空" else "项待提交",
                    fontSize = 13.sp,
                    color = ColorTokens.TextSecondary,
                    modifier = Modifier.alignByBaseline()
                )
            }
        }
        if (total > 0) {
            CompletionRing(
                progress = ratio,
                size = 38.dp,
                strokeWidth = 3.5.dp,
                accent = if (pending.isEmpty()) CoursePalette.tone(1).tint else ColorTokens.TextPrimary.copy(alpha = 0.78f),
                label = "${(ratio * 100).toInt()}%"
            )
        }
    }

    if (pending.isNotEmpty()) {
        Spacer(Modifier.height(12.dp))
        Box(Modifier.fillMaxWidth().height(0.5.dp).background(ColorTokens.Hairline))
        Spacer(Modifier.height(6.dp))
        pending.take(3).forEach { item ->
            val remaining = if (item.dueDate > 0L) item.dueDate - now else null
            val urgent = remaining != null && remaining in 1..URGENT_WINDOW_MS
            val dueLabel = assignmentDueShort(remaining)
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(38.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                if (urgent) {
                    Box(
                        modifier = Modifier
                            .width(2.5.dp)
                            .height(22.dp)
                            .clip(RoundedCornerShape(2.dp))
                            .background(ColorTokens.UrgentAccent)
                    )
                    Spacer(Modifier.width(9.dp))
                }
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = DisplayTextFormatter.cleanItemTitle(
                            item.name,
                            fallback = DisplayTextFormatter.cleanCourseName(item.courseName) + "作业"
                        ),
                        fontSize = 13.5.sp,
                        lineHeight = 17.sp,
                        fontWeight = FontWeight.Medium,
                        color = ColorTokens.TextPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Text(
                        text = DisplayTextFormatter.cleanCourseName(item.courseName),
                        style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextMeta, lineHeight = 14.sp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                Spacer(Modifier.width(10.dp))
                Text(
                    text = dueLabel,
                    style = ScnuType.numeric(
                        fontSize = 12.5.sp,
                        fontWeight = if (urgent) FontWeight.SemiBold else FontWeight.Medium,
                        color = if (urgent) ColorTokens.UrgentAccent else ColorTokens.TextSecondary
                    ),
                    maxLines = 1
                )
            }
        }
        if (pending.size > 3) {
            Spacer(Modifier.height(4.dp))
            Text(
                text = "其余 ${pending.size - 3} 项待提交 · 点击查看全部",
                style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextTertiary),
                maxLines = 1
            )
        }
    } else if (assignments.isNotEmpty()) {
        Spacer(Modifier.height(10.dp))
        Box(Modifier.fillMaxWidth().height(0.5.dp).background(ColorTokens.Hairline))
        Spacer(Modifier.height(9.dp))
        Text(
            text = "本学期 $total 项作业已全部提交，点击可回看成绩与附件",
            style = ScnuType.numeric(fontSize = 12.sp, color = ColorTokens.TextMeta),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis
        )
    }
}

@Composable
private fun FilesCompactTile(
    files: List<MoodleFile>,
    loading: String?,
    error: String?,
    hidden: Boolean,
    onClick: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier
) {
    val fontScale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    BentoGlassCard(
        onClick = onClick,
        hidden = hidden,
        modifier = modifier.height(104.dp * fontScale)
    ) {
        FilesCompactBody(files, loading, error)
    }
}

@Composable
private fun ColumnScope.FilesCompactBody(
    files: List<MoodleFile>,
    loading: String?,
    error: String?
) {
    val courseCount = remember(files) { files.map { it.courseId }.distinct().size }
    val subtitle = when {
        error != null && files.isEmpty() -> "加载失败，点击重试"
        loading != null && files.isEmpty() -> "正在同步课件"
        files.isEmpty() -> "暂无课程课件"
        else -> "覆盖 $courseCount 门课程"
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = Glyph.FOLDER, tone = CoursePalette.tone(5))
        Spacer(Modifier.weight(1f))
        Row(verticalAlignment = Alignment.Bottom) {
            Text(
                text = if (files.isEmpty() && loading != null) "--" else files.size.toString(),
                style = ScnuType.numeral(
                    fontSize = 22.sp,
                    fontWeight = FontWeight.SemiBold,
                    letterSpacing = (-0.6).sp,
                    lineHeight = 25.sp,
                    color = if (files.isEmpty()) ColorTokens.TextTertiary else ColorTokens.TextPrimary,
                    proportional = true
                ),
                modifier = Modifier.alignByBaseline()
            )
            if (files.isNotEmpty()) {
                Spacer(Modifier.width(2.dp))
                Text(
                    text = "份",
                    fontSize = 11.sp,
                    color = ColorTokens.TextSecondary,
                    modifier = Modifier.alignByBaseline()
                )
            }
        }
    }
    Spacer(Modifier.weight(1f))
    Text(
        text = "课件",
        fontSize = 15.sp,
        lineHeight = 19.sp,
        fontWeight = FontWeight.SemiBold,
        color = ColorTokens.TextPrimary,
        maxLines = 1
    )
    Spacer(Modifier.height(2.dp))
    Text(
        text = subtitle,
        style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta, lineHeight = 15.sp),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis
    )
}

@Composable
private fun AnnouncementsCompactTile(
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    loading: String?,
    error: String?,
    hidden: Boolean,
    onClick: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier
) {
    val fontScale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    BentoGlassCard(
        onClick = onClick,
        hidden = hidden,
        modifier = modifier.height(104.dp * fontScale)
    ) {
        AnnouncementsCompactBody(announcements, quizzes, loading, error)
    }
}

@Composable
private fun ColumnScope.AnnouncementsCompactBody(
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    loading: String?,
    error: String?
) {
    val total = announcements.size + quizzes.size
    val latestSubject = remember(announcements, quizzes) {
        announcements.maxByOrNull { it.created }?.subject?.trim()?.takeIf { it.isNotBlank() }
            ?: quizzes.firstOrNull()?.name?.trim()?.takeIf { it.isNotBlank() }
    }
    val subtitle = when {
        error != null && total == 0 -> "加载失败，点击重试"
        loading != null && total == 0 -> "正在同步公告"
        latestSubject != null -> latestSubject
        else -> "近期暂无课程公告"
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = Glyph.BELL, tone = CoursePalette.tone(3))
        Spacer(Modifier.weight(1f))
        Row(verticalAlignment = Alignment.Bottom) {
            Text(
                text = if (total == 0 && loading != null) "--" else total.toString(),
                style = ScnuType.numeral(
                    fontSize = 22.sp,
                    fontWeight = FontWeight.SemiBold,
                    letterSpacing = (-0.6).sp,
                    lineHeight = 25.sp,
                    color = if (total == 0) ColorTokens.TextTertiary else ColorTokens.TextPrimary,
                    proportional = true
                ),
                modifier = Modifier.alignByBaseline()
            )
            if (total > 0) {
                Spacer(Modifier.width(2.dp))
                Text(
                    text = "条",
                    fontSize = 11.sp,
                    color = ColorTokens.TextSecondary,
                    modifier = Modifier.alignByBaseline()
                )
            }
        }
    }
    Spacer(Modifier.weight(1f))
    Text(
        text = "公告",
        fontSize = 15.sp,
        lineHeight = 19.sp,
        fontWeight = FontWeight.SemiBold,
        color = ColorTokens.TextPrimary,
        maxLines = 1
    )
    Spacer(Modifier.height(2.dp))
    Text(
        text = subtitle,
        style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta, lineHeight = 15.sp),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis
    )
}

// ---------------------------------------------------------------- 区块二：学业数据 Bento

@Composable
private fun GradesMetricTile(
    grades: List<Grade>,
    loading: String?,
    error: String?,
    hidden: Boolean,
    onClick: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier
) {
    val tone = CoursePalette.tone(1)
    val fontScale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    BentoGlassCard(
        onClick = onClick,
        washTint = if (grades.isNotEmpty()) tone.tint else null,
        hidden = hidden,
        modifier = modifier.height(156.dp * fontScale)
    ) {
        GradesMetricBody(grades, loading, error)
    }
}

@Composable
private fun ColumnScope.GradesMetricBody(
    grades: List<Grade>,
    loading: String?,
    error: String?
) {
    val gpa = remember(grades) { weightedGpaOrNull(grades) }
    val credits = remember(grades) { grades.sumOf { it.credit } }
    val sparkValues = remember(grades) {
        grades.mapNotNull { g -> g.effectiveGpa().takeIf { it >= 0.0 }?.let { g to it } }
            .sortedWith(compareBy({ it.first.code }, { it.first.name }))
            .take(10)
            .map { (it.second / 5.0).toFloat().coerceIn(0.16f, 1f) }
    }
    val tone = CoursePalette.tone(1)

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = Glyph.CHART, tone = tone, size = 26.dp, iconSize = 13.dp, corner = 8.dp)
        Spacer(Modifier.width(7.dp))
        Text(
            text = "成绩",
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            color = ColorTokens.TextPrimary,
            modifier = Modifier.weight(1f)
        )
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(12.dp),
            strokeWidthDp = 1.5f
        )
    }

    Spacer(Modifier.height(12.dp))

    val gpaText = if (gpa == null) "--" else String.format(Locale.CHINA, "%.2f", gpa)
    OdometerText(
        value = gpaText,
        color = if (gpa == null) ColorTokens.TextTertiary else ColorTokens.TextPrimary,
        style = ScnuType.numeral(
            fontSize = 31.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = (-0.93).sp,
            lineHeight = 35.sp,
            color = if (grades.isEmpty()) ColorTokens.TextTertiary else ColorTokens.TextPrimary,
            proportional = true
        ),
        modifier = Modifier.clipToBounds()
    )
    Spacer(Modifier.height(2.dp))
    Text(
        text = when {
            error != null && grades.isEmpty() -> "查询失败"
            loading != null && grades.isEmpty() -> "正在查询成绩"
            grades.isEmpty() -> "加权绩点"
            else -> String.format(Locale.CHINA, "%d 门 · %.1f 学分", grades.size, credits)
        },
        style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis
    )

    Spacer(Modifier.weight(1f))

    if (sparkValues.isNotEmpty()) {
        ScoreSparkBars(
            values = sparkValues,
            tint = tone.tint,
            modifier = Modifier.fillMaxWidth().height(22.dp)
        )
    } else {
        Text(
            text = if (loading != null) "加载中" else "该学期暂无成绩",
            style = ScnuType.Caption.copy(color = ColorTokens.TextTertiary),
            maxLines = 1
        )
    }
}

@Composable
private fun ExamsMetricTile(
    exams: List<Exam>,
    nextExam: Exam?,
    now: Long,
    loading: String?,
    error: String?,
    hidden: Boolean,
    onClick: (() -> Rect) -> Unit,
    modifier: Modifier = Modifier
) {
    val tone = CoursePalette.tone(4)
    val fontScale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    BentoGlassCard(
        onClick = onClick,
        washTint = if (nextExam != null) tone.tint else null,
        hidden = hidden,
        modifier = modifier.height(156.dp * fontScale)
    ) {
        ExamsMetricBody(exams, nextExam, now, loading, error)
    }
}

@Composable
private fun ColumnScope.ExamsMetricBody(
    exams: List<Exam>,
    nextExam: Exam?,
    now: Long,
    loading: String?,
    error: String?
) {
    val tone = CoursePalette.tone(4)
    val upcomingCount = remember(exams, now) { exams.count { it.timestamp > now } }
    val unscheduled = remember(exams) { exams.filter { it.timestamp <= 0L } }
    val hasUnreleased = remember(unscheduled) {
        unscheduled.any {
            DisplayTextFormatter.isExamUnreleased(it.timeText) ||
                DisplayTextFormatter.isExamUnreleased(it.location)
        }
    }
    val allPast = exams.isNotEmpty() && upcomingCount == 0 && unscheduled.isEmpty()

    val (heroNum, heroUnit) = remember(nextExam, unscheduled.size, allPast, now) {
        when {
            nextExam != null -> {
                val days = DisplayTextFormatter.calendarDaysUntil(nextExam.timestamp, now)
                val left = (nextExam.timestamp - now).coerceAtLeast(0L)
                when {
                    days > 0L -> "$days" to "天后"
                    left >= HOUR_MS -> "${left / HOUR_MS}" to "小时后"
                    else -> "今日" to ""
                }
            }
            unscheduled.isNotEmpty() -> "${unscheduled.size}" to "门"
            allPast -> "已结束" to ""
            else -> "--" to ""
        }
    }

    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = Glyph.CALENDAR, tone = tone, size = 26.dp, iconSize = 13.dp, corner = 8.dp)
        Spacer(Modifier.width(7.dp))
        Text(
            text = "考试",
            fontSize = 14.sp,
            fontWeight = FontWeight.SemiBold,
            color = ColorTokens.TextPrimary,
            modifier = Modifier.weight(1f)
        )
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(12.dp),
            strokeWidthDp = 1.5f
        )
    }

    Spacer(Modifier.height(12.dp))

    Row(verticalAlignment = Alignment.Bottom) {
        val isMuted = heroNum == "--"
        val fontSize = if (heroNum.length >= 2 && !heroNum[0].isDigit()) 22.sp else 31.sp
        Text(
            text = heroNum,
            style = ScnuType.numeral(
                fontSize = fontSize,
                fontWeight = FontWeight.SemiBold,
                letterSpacing = (-0.75).sp,
                lineHeight = 35.sp,
                color = if (isMuted) ColorTokens.TextTertiary else ColorTokens.TextPrimary,
                proportional = true
            ),
            modifier = Modifier.alignByBaseline()
        )
        if (heroUnit.isNotBlank()) {
            Spacer(Modifier.width(3.dp))
            Text(
                text = heroUnit,
                fontSize = 12.sp,
                color = ColorTokens.TextSecondary,
                modifier = Modifier.alignByBaseline()
            )
        }
    }
    Spacer(Modifier.height(2.dp))
    Text(
        text = when {
            nextExam != null -> DisplayTextFormatter.cleanCourseName(nextExam.name)
            unscheduled.isNotEmpty() -> if (hasUnreleased) "未放开不可查" else "考试时间待定"
            error != null && exams.isEmpty() -> "查询失败"
            loading != null && exams.isEmpty() -> "正在查询考试"
            allPast -> "共 ${exams.size} 场考试"
            else -> "暂无考试安排"
        },
        style = ScnuType.numeric(
            fontSize = 11.5.sp,
            fontWeight = if (nextExam != null) FontWeight.Medium else FontWeight.Normal,
            color = if (nextExam != null) ColorTokens.TextPrimary else ColorTokens.TextMeta
        ),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis
    )

    Spacer(Modifier.weight(1f))

    val ticket = remember(nextExam, unscheduled.size, hasUnreleased, allPast, upcomingCount, exams.size) {
        when {
            nextExam != null -> {
                val place = DisplayTextFormatter.splitExamPlace(nextExam.location)
                val seat = nextExam.seat.takeIf {
                    it.isNotBlank() && !DisplayTextFormatter.isExamUnreleased(it)
                }?.let { "${it}座" }
                listOf(place.room.ifBlank { null }, seat)
                    .filterNotNull()
                    .joinToString(" · ")
                    .ifBlank { "待考 $upcomingCount 场" }
            }
            unscheduled.isNotEmpty() -> if (hasUnreleased) "考务暂未放开" else "待公布时间考场"
            allPast -> "本学期已全部结束"
            else -> null
        }
    }
    if (ticket != null) {
        Text(
            text = ticket,
            style = ScnuType.numeric(fontSize = 11.sp, color = ColorTokens.TextTag, lineHeight = 14.sp),
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier
                .clip(RoundedCornerShape(7.dp))
                .background(ColorTokens.GlassControl)
                .padding(horizontal = 7.dp, vertical = 4.dp)
        )
    } else {
        Text(
            text = if (loading != null) "加载中" else "放考后自动同步",
            style = ScnuType.Caption.copy(color = ColorTokens.TextTertiary),
            maxLines = 1
        )
    }
}

@Composable
private fun AcademicProgressBannerTile(
    academic: AcademicData,
    loading: String?,
    error: String?,
    hidden: Boolean,
    onClick: (() -> Rect) -> Unit
) {
    val fontScale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    BentoGlassCard(
        onClick = onClick,
        washTint = CoursePalette.tone(0).tint,
        hidden = hidden,
        modifier = Modifier.fillMaxWidth().height(114.dp * fontScale)
    ) {
        AcademicProgressBannerBody(academic, loading, error)
    }
}

@Composable
private fun AcademicProgressBannerBody(
    academic: AcademicData,
    loading: String?,
    error: String?
) {
    val overview = academic.overview
    val validOverview = overview?.takeIf { it.requiredCredits > 0 }
    val ratio = if (validOverview != null) {
        (validOverview.earnedCredits / validOverview.requiredCredits).toFloat().coerceIn(0f, 1f)
    } else 0f

    val moduleDigest = remember(academic.nodes) {
        val children = academic.nodes.groupBy { it.parentId }
        val top = academic.nodes.filter { it.parentId.isBlank() }
            .sortedBy { it.sortIndex }
            .flatMap { root -> children[root.id].orEmpty().sortedBy { it.sortIndex }.ifEmpty { listOf(root) } }
            .filter { it.requiredCredits > 0 }
        top.sortedWith(compareBy<CurriculumNode> { it.satisfied }.thenByDescending { it.missingCredits })
            .take(2)
            .joinToString(" · ") { node ->
                val shortName = node.name.take(4)
                if (node.satisfied) "$shortName 已满" else "$shortName 差${formatCredit(node.missingCredits)}"
            }
    }

    Row(
        modifier = Modifier.fillMaxSize(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.Center
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    text = "学业进度",
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = ColorTokens.TextPrimary
                )
                val gpa = overview?.gpa?.takeIf { it.isNotBlank() }
                if (gpa != null) {
                    Spacer(Modifier.width(8.dp))
                    BentoBadge(text = "GPA $gpa", accent = null)
                } else if (error != null) {
                    Spacer(Modifier.width(8.dp))
                    BentoBadge(text = "加载失败", accent = ColorTokens.Danger)
                }
            }
            Spacer(Modifier.height(6.dp))
            Row(verticalAlignment = Alignment.Bottom) {
                val earnedText = if (validOverview != null) formatCredit(validOverview.earnedCredits) else "--"
                OdometerText(
                    value = earnedText,
                    color = if (validOverview != null) ColorTokens.TextPrimary else ColorTokens.TextTertiary,
                    style = ScnuType.numeral(
                        fontSize = 26.sp,
                        fontWeight = FontWeight.SemiBold,
                        letterSpacing = (-0.78).sp,
                        lineHeight = 30.sp,
                        color = if (validOverview != null) ColorTokens.TextPrimary else ColorTokens.TextTertiary,
                        proportional = true
                    ),
                    modifier = Modifier.alignByBaseline().clipToBounds()
                )
                if (validOverview != null) {
                    Spacer(Modifier.width(4.dp))
                    Text(
                        text = "/ ${formatCredit(validOverview.requiredCredits)} 学分",
                        style = ScnuType.numeric(fontSize = 12.5.sp, color = ColorTokens.TextSecondary),
                        modifier = Modifier.alignByBaseline()
                    )
                }
            }
            Spacer(Modifier.height(4.dp))
            Text(
                text = when {
                    loading != null && overview == null -> loading
                    moduleDigest.isNotBlank() -> moduleDigest
                    overview == null -> "点击查看毕业学分与培养方案"
                    else -> "已修通过 ${overview.passedCount} 门课程"
                },
                style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
        Spacer(Modifier.width(14.dp))
        CompletionRing(
            progress = ratio,
            size = 64.dp,
            strokeWidth = 5.dp,
            accent = CoursePalette.tone(0).tint,
            label = if (validOverview != null) "${(ratio * 100).toInt()}%" else "--",
            labelSize = 13.5f
        )
    }
}

// ---------------------------------------------------------------- 微数据可视化组件

@Composable
private fun CompletionRing(
    progress: Float,
    size: Dp,
    strokeWidth: Dp,
    accent: Color,
    label: String,
    labelSize: Float = 10.5f
) {
    val animated by animateFloatAsState(
        targetValue = progress.coerceIn(0f, 1f),
        animationSpec = AppMotion.spatialTransition(),
        label = "ringProgress"
    )
    Box(
        modifier = Modifier.size(size),
        contentAlignment = Alignment.Center
    ) {
        Canvas(modifier = Modifier.fillMaxSize()) {
            val strokePx = strokeWidth.toPx()
            val inset = strokePx / 2f
            val arcSize = Size(this.size.width - strokePx, this.size.height - strokePx)
            drawArc(
                color = ColorTokens.GlassControl,
                startAngle = -90f,
                sweepAngle = 360f,
                useCenter = false,
                topLeft = Offset(inset, inset),
                size = arcSize,
                style = Stroke(width = strokePx, cap = StrokeCap.Round)
            )
            if (animated > 0.005f) {
                drawArc(
                    color = accent,
                    startAngle = -90f,
                    sweepAngle = 360f * animated,
                    useCenter = false,
                    topLeft = Offset(inset, inset),
                    size = arcSize,
                    style = Stroke(width = strokePx, cap = StrokeCap.Round)
                )
            }
        }
        Text(
            text = label,
            style = ScnuType.numeric(
                fontSize = labelSize.sp,
                fontWeight = FontWeight.SemiBold,
                color = if (label == "--") ColorTokens.TextTertiary else ColorTokens.TextPrimary
            ),
            maxLines = 1
        )
    }
}

@Composable
private fun ScoreSparkBars(
    values: List<Float>,
    tint: Color,
    modifier: Modifier = Modifier
) {
    Canvas(modifier = modifier) {
        val count = values.size.coerceAtLeast(1)
        val gap = 4.dp.toPx()
        val barWidth = ((size.width - gap * (count - 1)) / count).coerceIn(4.dp.toPx(), 10.dp.toPx())
        val radius = CornerRadius(barWidth / 2f, barWidth / 2f)
        values.forEachIndexed { idx, v ->
            val h = (size.height * v.coerceIn(0.18f, 1f)).coerceAtLeast(4.dp.toPx())
            val x = idx * (barWidth + gap)
            drawRoundRect(
                color = tint.copy(alpha = 0.32f + 0.55f * v),
                topLeft = Offset(x, size.height - h),
                size = Size(barWidth, h),
                cornerRadius = radius
            )
        }
    }
}

// ---------------------------------------------------------------- 区块三：教务服务 Bento（2 + 1）

@Composable
private fun ServiceBentoSection(
    evaluation: EvaluationUiState,
    textbooks: List<Textbook>,
    textbookLoading: Boolean,
    certificate: CertificateRepository.State,
    hiddenService: HubService?,
    onOpenEvaluation: (() -> Rect) -> Unit,
    onOpenTextbooks: (() -> Rect) -> Unit,
    onOpenCertificate: (() -> Rect) -> Unit
) {
    val fontScale = LocalDensity.current.fontScale.coerceAtLeast(1f)
    Column(
        modifier = Modifier.fillMaxWidth(),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            BentoGlassCard(
                onClick = onOpenEvaluation,
                hidden = hiddenService == HubService.EVALUATION,
                modifier = Modifier.weight(1f).height(108.dp * fontScale)
            ) {
                EvaluationServiceBody(evaluation)
            }
            BentoGlassCard(
                onClick = onOpenTextbooks,
                hidden = hiddenService == HubService.TEXTBOOKS,
                modifier = Modifier.weight(1f).height(108.dp * fontScale)
            ) {
                TextbookServiceBody(textbooks, textbookLoading)
            }
        }

        BentoGlassCard(
            onClick = onOpenCertificate,
            hidden = hiddenService == HubService.CERTIFICATE,
            padding = 0.dp,
            modifier = Modifier.fillMaxWidth().height(74.dp * fontScale)
        ) {
            CertificateServiceBody(certificate)
        }
    }
}

@Composable
private fun ColumnScope.EvaluationServiceBody(evaluation: EvaluationUiState) {
    val badge = when {
        evaluation.pending > 0 -> "待评 ${evaluation.pending}"
        evaluation.loading -> "加载中"
        evaluation.error?.contains("未开放") == true -> "未开放"
        evaluation.stats != null && evaluation.courses.isNotEmpty() -> "已完成"
        else -> null
    }
    val subtitle = when {
        evaluation.stats != null -> "已提交 ${evaluation.stats.submitted} 门"
        evaluation.error?.contains("未开放") == true -> "当前不在评价期"
        else -> "查看课程评价"
    }
    BentoCompactServiceBody(
        title = "教学评价",
        subtitle = subtitle,
        glyph = Glyph.EVALUATE,
        tone = CoursePalette.tone(2),
        badge = badge,
        badgeAccent = if (evaluation.pending > 0) ColorTokens.UrgentAccent else null
    )
}

@Composable
private fun ColumnScope.TextbookServiceBody(textbooks: List<Textbook>, textbookLoading: Boolean) {
    val badge = when {
        textbooks.isNotEmpty() -> "${textbooks.size} 本"
        textbookLoading -> "查询中"
        else -> "只读"
    }
    val subtitle = remember(textbooks) {
        if (textbooks.isEmpty()) "版本、作者与出版信息"
        else {
            val courses = textbooks.map { it.courseCode.ifBlank { it.courseName } }.filter { it.isNotBlank() }.distinct().size
            if (courses > 0) "共 $courses 门课程教材" else "版本、作者与出版信息"
        }
    }
    BentoCompactServiceBody(
        title = "教材信息",
        subtitle = subtitle,
        glyph = Glyph.BOOK,
        tone = CoursePalette.tone(0),
        badge = badge,
        badgeAccent = null
    )
}

@Composable
private fun CertificateServiceBody(certificate: CertificateRepository.State) {
    val certCount = certificate.transcripts.size + certificate.proves.size + certificate.types.size
    val badge = when {
        certificate.loading -> "加载中"
        certCount > 0 -> "$certCount 项可用"
        else -> "校务行"
    }
    Row(
        modifier = Modifier.fillMaxSize().padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = Glyph.CERTIFICATE, tone = CoursePalette.tone(1), size = 38.dp, iconSize = 18.dp, corner = 12.dp)
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = "电子证明",
                fontSize = 15.sp,
                lineHeight = 20.sp,
                fontWeight = FontWeight.SemiBold,
                color = ColorTokens.TextPrimary,
                maxLines = 1
            )
            Spacer(Modifier.height(2.dp))
            Text(
                text = "校务行成绩单、在读证明预览与下载",
                style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta, lineHeight = 15.sp),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
        }
        Spacer(Modifier.width(8.dp))
        BentoBadge(text = badge, accent = null)
        Spacer(Modifier.width(6.dp))
        LinearGlyph(
            glyph = Glyph.CHEVRON_RIGHT,
            tint = ColorTokens.TextTertiary,
            modifier = Modifier.size(13.dp),
            strokeWidthDp = 1.5f
        )
    }
}

@Composable
private fun ColumnScope.BentoCompactServiceBody(
    title: String,
    subtitle: String,
    glyph: Glyph,
    tone: CoursePalette.CourseTone,
    badge: String?,
    badgeAccent: Color?
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically
    ) {
        IconBadge(glyph = glyph, tone = tone, size = 32.dp, iconSize = 16.dp, corner = 10.dp)
        Spacer(Modifier.weight(1f))
        if (!badge.isNullOrBlank()) {
            BentoBadge(text = badge, accent = badgeAccent)
        } else {
            LinearGlyph(
                glyph = Glyph.CHEVRON_RIGHT,
                tint = ColorTokens.TextTertiary,
                modifier = Modifier.size(12.dp),
                strokeWidthDp = 1.5f
            )
        }
    }
    Spacer(Modifier.weight(1f))
    Text(
        text = title,
        fontSize = 15.sp,
        lineHeight = 19.sp,
        fontWeight = FontWeight.SemiBold,
        color = ColorTokens.TextPrimary,
        maxLines = 1,
        overflow = TextOverflow.Ellipsis
    )
    Spacer(Modifier.height(2.dp))
    Text(
        text = subtitle,
        style = ScnuType.numeric(fontSize = 11.5.sp, color = ColorTokens.TextMeta, lineHeight = 15.sp),
        maxLines = 1,
        overflow = TextOverflow.Ellipsis
    )
}

@Composable
private fun BentoBadge(text: String, accent: Color?) {
    val bg = accent?.copy(alpha = 0.12f) ?: ColorTokens.GlassControl
    val fg = accent ?: ColorTokens.TextSecondary
    Text(
        text = text,
        style = ScnuType.numeric(
            fontSize = 11.sp,
            fontWeight = if (accent != null) FontWeight.SemiBold else FontWeight.Medium,
            color = fg,
            lineHeight = 14.sp
        ),
        maxLines = 1,
        modifier = Modifier
            .clip(RoundedCornerShape(8.dp))
            .background(bg)
            .padding(horizontal = 7.dp, vertical = 3.dp)
    )
}

private fun assignmentDueShort(remaining: Long?): String = when {
    remaining == null -> "无截止"
    remaining <= 0L -> "已截止"
    remaining >= DAY_MS -> "${remaining / DAY_MS} 天后"
    remaining >= HOUR_MS -> "${remaining / HOUR_MS} 小时后"
    else -> "${(remaining / MINUTE_MS).coerceAtLeast(1L)} 分钟后"
}

// ---------------------------------------------------------------- 全屏沉浸展开内容

internal fun HubCard.hasContent(
    grades: List<Grade>,
    exams: List<Exam>,
    assignments: List<Assignment>,
    files: List<MoodleFile>,
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    academic: AcademicData
): Boolean = when (this) {
    HubCard.GRADES -> grades.isNotEmpty()
    HubCard.EXAMS -> exams.isNotEmpty()
    HubCard.ACADEMIC -> academic.overview != null || academic.nodes.isNotEmpty()
    HubCard.ASSIGNMENTS -> assignments.isNotEmpty()
    HubCard.FILES -> files.isNotEmpty()
    HubCard.ANNOUNCEMENTS -> announcements.isNotEmpty() || quizzes.isNotEmpty()
}

/** 全屏沉浸展开内容（由根级 Overlay 调用）。 */
@Composable
fun HubImmersiveContent(
    card: HubCard,
    grades: List<Grade>,
    exams: List<Exam>,
    assignments: List<Assignment>,
    files: List<MoodleFile>,
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    downloadStates: Map<String, DownloadCenter.DownloadState>,
    onDownload: (MoodleFile) -> Unit,
    modifier: Modifier = Modifier,
    academic: AcademicData = AcademicData(),
    secondClass: List<SecondClassGrade> = emptyList(),
    loading: Map<HubCard, String> = emptyMap(),
    errors: Map<HubCard, String> = emptyMap(),
    onRetry: (HubCard) -> Unit = {},
    gradeDetails: Map<String, List<GradeDetailItem>> = emptyMap(),
    gradeDetailLoading: Set<String> = emptySet(),
    gradeDetailErrors: Map<String, String> = emptyMap(),
    onLoadGradeDetail: (Grade) -> Unit = {},
    onOpenCertificate: ((Rect) -> Unit)? = null
) {
    var assignmentTab by rememberSaveable { mutableIntStateOf(0) }
    val hasContent = card.hasContent(grades, exams, assignments, files, announcements, quizzes, academic) ||
        (card == HubCard.GRADES && secondClass.isNotEmpty())
    val label = loading[card].takeUnless { hasContent }
    val error = errors[card]
    val topInset = LocalDetailTopInset.current
    Column(modifier = modifier.fillMaxSize().padding(top = if (error != null) topInset else 0.dp)) {
        if (error != null) {
            if (hasContent) {
                RetryStatus(
                    message = error,
                    onRetry = { onRetry(card) },
                    loading = loading[card] != null,
                    style = RetryStyle.CARD,
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 6.dp)
                )
            } else {
                Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                    RetryStatus(
                        message = error,
                        onRetry = { onRetry(card) },
                        loading = loading[card] != null,
                        style = RetryStyle.CENTERED
                    )
                }
            }
        }
        if (error == null || hasContent) CompositionLocalProvider(
            LocalDetailTopInset provides if (error == null) topInset else 0.dp
        ) {
            Box(Modifier.weight(1f)) {
                when (card) {
                    HubCard.GRADES -> GradesImmersiveList(
                        grades, secondClass = secondClass, loading = label,
                        details = gradeDetails, detailLoading = gradeDetailLoading,
                        detailErrors = gradeDetailErrors, onLoadDetail = onLoadGradeDetail,
                        onSync = { onRetry(card) }, onOpenCertificate = onOpenCertificate
                    )
                    HubCard.EXAMS -> ExamsImmersiveList(exams, loading = label)
                    HubCard.ACADEMIC -> AcademicImmersiveList(academic.overview, academic.nodes, academic.courses, loading = label)
                    HubCard.ASSIGNMENTS -> AssignmentsImmersiveList(
                        assignments = assignments,
                        completedTab = assignmentTab,
                        onTabChange = { assignmentTab = it },
                        downloadStates = downloadStates,
                        onDownload = onDownload,
                        loading = label
                    )
                    HubCard.FILES -> FilesImmersiveList(files, downloadStates, onDownload, loading = label)
                    HubCard.ANNOUNCEMENTS -> AnnouncementsImmersiveList(announcements, quizzes, loading = label)
                }
            }
        }
    }
}
