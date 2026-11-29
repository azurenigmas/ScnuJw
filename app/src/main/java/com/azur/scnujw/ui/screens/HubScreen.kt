package com.azur.scnujw.ui.screens

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.expandVertically
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import com.azur.scnujw.ui.components.RetryStatus
import com.azur.scnujw.data.network.GradeDetailItem
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.azur.scnujw.data.DownloadCenter
import com.azur.scnujw.data.Term
import com.azur.scnujw.data.local.AcademicOverview
import com.azur.scnujw.data.local.Announcement
import com.azur.scnujw.data.local.Assignment
import com.azur.scnujw.data.local.CurriculumCourse
import com.azur.scnujw.data.local.CurriculumNode
import com.azur.scnujw.data.local.Exam
import com.azur.scnujw.data.local.Grade
import com.azur.scnujw.data.local.MoodleFile
import com.azur.scnujw.data.local.Quiz
import com.azur.scnujw.data.local.SecondClassGrade
import com.azur.scnujw.data.network.EvalCourse
import com.azur.scnujw.ui.EvaluationUiState
import com.azur.scnujw.ui.components.BookmarkDeck
import com.azur.scnujw.ui.components.DeckGlassAlpha
import com.azur.scnujw.ui.components.DeckSectionTitle
import com.azur.scnujw.ui.components.LocalAmbientBackdrop
import com.azur.scnujw.ui.components.frostedGlass
import com.azur.scnujw.ui.icons.Glyph
import com.azur.scnujw.ui.icons.LinearGlyph
import com.azur.scnujw.ui.theme.AppMotion
import com.azur.scnujw.ui.theme.ColorTokens
import com.azur.scnujw.ui.theme.ScnuType

/** 功能页七张可展开卡片。 */
enum class HubCard { GRADES, EXAMS, ACADEMIC, EVALUATION, ASSIGNMENTS, FILES, ANNOUNCEMENTS }

object HubCardTitles {
    fun titleOf(card: HubCard): String = when (card) {
        HubCard.GRADES -> "成绩"
        HubCard.EXAMS -> "考试"
        HubCard.ACADEMIC -> "学业"
        HubCard.EVALUATION -> "评教"
        HubCard.ASSIGNMENTS -> "作业"
        HubCard.FILES -> "课件"
        HubCard.ANNOUNCEMENTS -> "公告"
    }
}

private val QueryCards = listOf(HubCard.GRADES, HubCard.EXAMS, HubCard.ACADEMIC, HubCard.EVALUATION)
private val MoodleCards = listOf(HubCard.ASSIGNMENTS, HubCard.FILES, HubCard.ANNOUNCEMENTS)

/** 学业情况相关数据：预览卡、全屏页共用。 */
data class AcademicData(
    val overview: AcademicOverview? = null,
    val nodes: List<CurriculumNode> = emptyList(),
    val courses: List<CurriculumCourse> = emptyList()
)

/**
 * 功能页：画布 CanvasBg，区块标题「砺儒云」「查询」+ 实体书签堆叠卡片。
 * 卡片只承载预览（主数字 + 说明 + 3 行）；学期切换、作业分段都在全屏页。
 * 展开后的全屏列表由根级 Overlay 承载，避免嵌套滚动。
 * 学生评价是「查询」堆的第四张卡（原顶部提示条已去掉）。
 * 底部安全区 124dp，悬浮导航栏不会压住「查询」卡片底部。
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
    modifier: Modifier = Modifier,
    hiddenCard: HubCard? = null,
    evaluation: EvaluationUiState = EvaluationUiState(),
    loading: Map<HubCard, String> = emptyMap(),
    errors: Map<HubCard, String> = emptyMap(),
    onRetry: (HubCard) -> Unit = {}
) {
    var queryIndex by remember { mutableIntStateOf(0) }
    var moodleIndex by remember { mutableIntStateOf(0) }

    Column(
        modifier = modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(bottom = 124.dp)
    ) {
        // 砺儒云在上：作业是每天高频查看的内容；成绩、考试一学期才变几次，放到下方。
        // 不显示日期行，标题上边距取默认 20dp，与课表页「第 N 周」一致
        DeckSectionTitle("砺儒云")
        BookmarkDeck(
            tabLabels = MoodleCards.map(HubCardTitles::titleOf),
            activeIndex = moodleIndex,
            onSelectIndex = { moodleIndex = it },
            hideActive = hiddenCard != null && hiddenCard in MoodleCards,
            onExpandActive = { rect -> onExpand(MoodleCards[moodleIndex], rect) }
        ) { index ->
            HubCardPreview(
                card = MoodleCards[index],
                term = term,
                grades = grades,
                exams = exams,
                assignments = assignments,
                files = files,
                announcements = announcements,
                quizzes = quizzes,
                academic = academic,
                onRequestTermPicker = onRequestTermPicker,
                loading = loading,
                evaluation = evaluation,
                errors = errors,
                onRetry = onRetry
            )
        }

        DeckSectionTitle("查询", top = 28.dp)
        BookmarkDeck(
            tabLabels = QueryCards.map(HubCardTitles::titleOf),
            activeIndex = queryIndex,
            onSelectIndex = { queryIndex = it },
            hideActive = hiddenCard != null && hiddenCard in QueryCards,
            onExpandActive = { rect -> onExpand(QueryCards[queryIndex], rect) }
        ) { index ->
            HubCardPreview(
                card = QueryCards[index],
                term = term,
                grades = grades,
                exams = exams,
                assignments = assignments,
                files = files,
                announcements = announcements,
                quizzes = quizzes,
                academic = academic,
                onRequestTermPicker = onRequestTermPicker,
                loading = loading,
                evaluation = evaluation,
                errors = errors,
                onRetry = onRetry
            )
        }
    }
}

/**
 * 卡片预览内容。功能页卡片与根级 Overlay 的形变起始内容共用这一份，
 * 保证收回到终点时浮层画面与卡片逐像素一致。
 */
@Composable
fun HubCardPreview(
    card: HubCard,
    term: Term,
    grades: List<Grade>,
    exams: List<Exam>,
    assignments: List<Assignment>,
    files: List<MoodleFile>,
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    academic: AcademicData = AcademicData(),
    onRequestTermPicker: ((Rect) -> Unit)? = null,
    loading: Map<HubCard, String> = emptyMap(),
    evaluation: EvaluationUiState = EvaluationUiState(),
    errors: Map<HubCard, String> = emptyMap(),
    onRetry: (HubCard) -> Unit = {}
) {
    val label = loading[card]
    val hasContent = card.hasContent(grades, exams, assignments, files, announcements, quizzes, academic, evaluation)
    val error = errors[card]
    Column(Modifier.fillMaxSize()) {
        if (error != null) {
            RetryStatus(
                message = if (hasContent) "未能更新，正显示已有数据" else "暂时无法加载",
                onRetry = { onRetry(card) },
                loading = label != null
            )
        }
        if (error == null || hasContent) Box(Modifier.weight(1f)) {
        when (card) {
            HubCard.GRADES -> GradesCardContent(grades, term, onRequestTermPicker, loading = label)
            HubCard.EXAMS -> ExamsCardContent(exams, term, onRequestTermPicker, loading = label)
            HubCard.ACADEMIC -> AcademicCardContent(academic.overview, academic.nodes, loading = label)
            HubCard.EVALUATION -> EvaluationCardContent(evaluation)
            HubCard.ASSIGNMENTS -> AssignmentsCardContent(assignments, loading = label)
            HubCard.FILES -> FilesCardContent(files, loading = label)
            HubCard.ANNOUNCEMENTS -> AnnouncementsCardContent(announcements, quizzes, loading = label)
        }
        }
    }
}

internal fun HubCard.hasContent(
    grades: List<Grade>,
    exams: List<Exam>,
    assignments: List<Assignment>,
    files: List<MoodleFile>,
    announcements: List<Announcement>,
    quizzes: List<Quiz>,
    academic: AcademicData,
    evaluation: EvaluationUiState
): Boolean = when (this) {
    HubCard.GRADES -> grades.isNotEmpty()
    HubCard.EXAMS -> exams.isNotEmpty()
    HubCard.ACADEMIC -> academic.overview != null || academic.nodes.isNotEmpty()
    HubCard.EVALUATION -> evaluation.courses.isNotEmpty()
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
    evaluation: EvaluationUiState = EvaluationUiState(),
    onOpenEvalCourse: (EvalCourse, Rect) -> Unit = { _, _ -> },
    errors: Map<HubCard, String> = emptyMap(),
    onRetry: (HubCard) -> Unit = {},
    gradeDetails: Map<String, List<GradeDetailItem>> = emptyMap(),
    gradeDetailLoading: Set<String> = emptySet(),
    gradeDetailErrors: Map<String, String> = emptyMap(),
    onLoadGradeDetail: (Grade) -> Unit = {}
) {
    var assignmentTab by rememberSaveable { mutableIntStateOf(0) }
    val hasContent = card.hasContent(grades, exams, assignments, files, announcements, quizzes, academic, evaluation) ||
        (card == HubCard.GRADES && secondClass.isNotEmpty())
    val label = loading[card].takeUnless { hasContent }
    val error = errors[card]
    val topInset = LocalDetailTopInset.current
    Column(modifier = modifier.fillMaxSize().padding(top = if (error != null) topInset else 0.dp)) {
        if (error != null) {
            val statusModifier = if (hasContent) Modifier.padding(horizontal = 8.dp)
            else Modifier.weight(1f)
            Box(statusModifier, contentAlignment = Alignment.Center) {
                RetryStatus(error, onRetry = { onRetry(card) }, loading = loading[card] != null)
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
                        detailErrors = gradeDetailErrors, onLoadDetail = onLoadGradeDetail, onSync = { onRetry(card) }
                    )
                    HubCard.EXAMS -> ExamsImmersiveList(exams, loading = label)
                    HubCard.ACADEMIC -> AcademicImmersiveList(academic.overview, academic.nodes, academic.courses, loading = label)
                    HubCard.EVALUATION -> EvaluationImmersiveList(evaluation, onOpen = onOpenEvalCourse, onRetry = { onRetry(card) })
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
