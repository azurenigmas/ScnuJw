package pages

import (
	"slices"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/agentcfg"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/egoist/mygo/ui"
)

func TestSecondaryToolsPageAllTabs(t *testing.T) {
	st := NewState()
	st.AcademicOverview.Set(&domain.AcademicOverview{
		GPA:             "3.82",
		EarnedCredits:   92.5,
		RequiredCredits: 160,
		PlannedCount:    50,
		PassedCount:     32,
		InProgressCount: 6,
		StatTime:        "2026-12-28",
	})
	st.CurriculumNodes.Set([]domain.CurriculumNode{
		{ID: "n1", ParentID: "", Depth: 0, SortIndex: 0, Name: "专业必修", RequiredCredits: 60, EarnedCredits: 42, CourseTotal: 20, CoursePassed: 14},
		{ID: "n2", ParentID: "n1", Depth: 1, SortIndex: 0, Name: "核心课程", RequiredCredits: 30, EarnedCredits: 24, Satisfied: false, CourseTotal: 10, CoursePassed: 8},
	})
	st.CurriculumCourses.Set([]domain.CurriculumCourse{
		{ID: "c1", NodeID: "n2", SortIndex: 0, Name: "计算机网络", Credit: "3", BestScore: "91", Status: "已修"},
	})
	st.PrintDocs.Set([]domain.PrintDoc{{ID: "p1", Title: "中文成绩单", Kind: 0}})
	st.CertTypes.Set([]domain.CertType{{DocNo: "d1", Title: "在读证明"}})
	st.CertRecords.Set([]domain.CertRecord{{OrderID: "o1", Title: "英文成绩单", CreateTime: "2026-12-20", Status: "已完成"}})
	st.Terms.Set([]domain.Term{{XNM: "2026", XQM: "3"}, {XNM: "2025", XQM: "12"}})
	st.SelectedTerm.Set(domain.Term{XNM: "2026", XQM: "3"})
	st.Textbooks.Set([]domain.Textbook{{ID: "b1", BookName: "操作系统概念", CourseName: "操作系统", Edition: "第10版", Author: "Silberschatz", Publisher: "高等教育出版社", ISBN: "9787040000001"}})
	st.Messages.Set([]domain.JwxtMessage{{ID: "m1", Title: "调停课通知", Content: "本周三停课", CreatedAt: "2026-12-28"}})
	st.EvalCourses.Set([]domain.EvalCourse{{JxbID: "j1", JghID: "t1", CourseName: "数据结构", Teacher: "李老师", Tjzt: ""}})
	st.EvalStats.Set(domain.EvalStats{Pending: 1, Saved: 0, Submitted: 0})

	var markedMsg, previewedDoc string
	var submitted bool
	var loadedTabs []int
	st.Actions.OnEnsureToolsTabLoaded = func(tab int) { loadedTabs = append(loadedTabs, tab) }
	st.Actions.OnMarkMessageSeen = func(id string) { markedMsg = id }
	st.Actions.OnPreviewPrintDoc = func(doc domain.PrintDoc) { previewedDoc = doc.ID }
	st.Actions.OnSubmitEvalForm = func(_ domain.EvalCourse, _ domain.EvalForm) { submitted = true }

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		ToolsPage(st)
	}, 960, 720)
	t.Cleanup(tt.Close)

	// Tab 0: Academic progress (loaded on mount)
	if !tt.HasText("3.82") || !tt.HasText("专业必修") {
		t.Fatalf("academic tab missing content: %q", tt.Texts())
	}

	// Tab 1: Electronic certificates (read-only)
	st.ToolsTab.Set(1)
	tt.Frame()
	if !tt.HasText("中文成绩单") || !tt.HasText("英文成绩单") {
		t.Fatalf("cert tab missing content: %q", tt.Texts())
	}
	if err := tt.Click("预览 中文成绩单"); err != nil {
		t.Fatalf("click preview: %v", err)
	}
	if previewedDoc != "p1" {
		t.Fatalf("previewedDoc = %q, want p1", previewedDoc)
	}

	// Tab 2: Textbooks (standardized term label + hoisted term signal)
	st.ToolsTab.Set(2)
	tt.Frame()
	if !tt.HasText("操作系统概念") || !tt.HasText("9787040000001") {
		t.Fatalf("textbook tab missing content: %q", tt.Texts())
	}

	// Tab 3: Inbox optimistic read click
	st.ToolsTab.Set(3)
	tt.Frame()
	if !tt.HasText("调停课通知") {
		t.Fatalf("inbox tab missing message: %q", tt.Texts())
	}
	if err := tt.Click("调停课通知"); err != nil {
		t.Fatalf("click message: %v", err)
	}
	if markedMsg != "m1" {
		t.Fatalf("markedMsg = %q, want m1", markedMsg)
	}

	// Tab 4: Course evaluation form (hoisted comment + leak-free indicator options + confirm dialog)
	st.ToolsTab.Set(4)
	ec := st.EvalCourses.Peek()[0]
	st.SelectedEvalCourse.Set(&ec)
	st.EvalForm.Set(&domain.EvalForm{
		Pjmbmc: "期末课堂评价",
		Indicators: []domain.EvalIndicator{
			{Title: "教学态度", Options: []domain.EvalOption{{ID: "a", Label: "优秀"}, {ID: "b", Label: "良好"}}, Selected: "a"},
		},
	})
	tt.Frame()
	if !tt.HasText("教学态度") || !tt.HasText("期末课堂评价") {
		t.Fatalf("eval form missing indicator/title: %q", tt.Texts())
	}
	// Course name must NOT be duplicated inside renderEvalFormCard (after "期末课堂评价").
	sawForm := false
	for _, txt := range tt.Texts() {
		if txt == "期末课堂评价" {
			sawForm = true
			continue
		}
		if sawForm && txt == "数据结构" {
			t.Fatalf("course name duplicated inside eval form card: %q", tt.Texts())
		}
	}
	// Clicking option updates EvalForm directly without nested watchers.
	if err := tt.Click("良好"); err != nil {
		t.Fatalf("click eval option 良好: %v", err)
	}
	tt.Frame()
	if got := st.EvalForm.Peek().Indicators[0].Selected; got != "b" {
		t.Fatalf("indicator selected = %q, want b", got)
	}

	// Repeated tab switching across Textbooks & Eval must stay clean.
	st.ToolsTab.Set(2)
	tt.Frame()
	st.ToolsTab.Set(4)
	tt.Frame()

	if err := tt.Click("提交"); err != nil {
		t.Fatalf("click eval submit: %v", err)
	}
	if submitted {
		t.Fatal("submit must wait for confirmation dialog")
	}
	if !tt.HasText("确认提交评教") {
		t.Fatalf("expected confirmation dialog, texts=%q", tt.Texts())
	}

	wantTabs := []int{0, 1, 2, 3, 4, 2, 4}
	if !slices.Equal(loadedTabs, wantTabs) {
		t.Fatalf("OnEnsureToolsTabLoaded = %v, want %v", loadedTabs, wantTabs)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestSecondaryPluginsPage(t *testing.T) {
	st := NewState()
	st.PluginEnabled.Set(true)
	st.PluginStatus.Set(plugin.Status{State: plugin.Ready, Detail: "已就绪"})
	st.MoodleTokenBound.Set(true)
	st.PluginTools.Set([]plugin.Tool{
		{Name: "moodle_assignments", Title: "作业列表", Tier: 0, Available: true, Source: "wstoken"},
		{Name: "moodle_assignment_submit", Title: "确认提交", Tier: 2, Available: false, Source: "sso"},
	})
	st.AgentStatuses.Set([]agentcfg.AgentInfo{
		{ID: agentcfg.AgentClaudeCode, Name: "Claude Code", Group: agentcfg.GroupAuto, Detected: true, State: agentcfg.StateUpToDate, Detail: "已导入"},
		{ID: agentcfg.AgentCursor, Name: "Cursor", Group: agentcfg.GroupAuto, Detected: true, State: agentcfg.StateConflict, Detail: "同名条目冲突"},
		{ID: agentcfg.AgentCodex, Name: "Codex", Group: agentcfg.GroupAuto, Detected: true, State: agentcfg.StateNotConfigured, Detail: "尚未导入"},
		{ID: agentcfg.AgentDoubaoWork, Name: "豆包工作", Group: agentcfg.GroupGuided, State: agentcfg.StateManualOnly, ManualOnly: true, Detail: "技能包接入"},
	})
	st.PluginAudits.Set([]plugin.AuditEntry{
		{ID: 1, Tool: "moodle_assignments", ResultCode: "ok", Source: "wstoken", DurationMS: 120, CreatedAt: time.Now()},
	})

	var importedID string
	var importedForce bool
	var removedID string
	var doubaoExported bool
	st.Actions.OnImportAgent = func(id string, force bool) { importedID = id; importedForce = force }
	st.Actions.OnRemoveAgent = func(id string) { removedID = id }
	st.Actions.OnExportDoubaoPack = func() { doubaoExported = true }

	tt := ui.NewTesterWith(func() {
		theme.ApplyTheme(domain.ThemeLight)
		PluginsPage(st)
	}, 960, 1400, ui.TesterOptions{ReduceMotion: true})
	t.Cleanup(tt.Close)

	if !tt.HasText("让 AI 帮我处理砺儒云") || !tt.HasText("Claude Code") || !tt.HasText("Cursor") || !tt.HasText("豆包工作") {
		t.Fatalf("plugins page missing content: %q", tt.Texts())
	}
	if err := tt.Click("覆盖 Cursor"); err != nil {
		t.Fatalf("click 覆盖 Cursor: %v", err)
	}
	if importedID != string(agentcfg.AgentCursor) || !importedForce {
		t.Fatalf("import overwrite got (%q, %v), want (cursor, true)", importedID, importedForce)
	}
	if err := tt.Click("一键接入 Codex"); err != nil {
		t.Fatalf("click 一键接入 Codex: %v", err)
	}
	if importedID != string(agentcfg.AgentCodex) || importedForce {
		t.Fatalf("import got (%q, %v), want (codex, false)", importedID, importedForce)
	}
	if err := tt.Click("移除 Claude Code"); err != nil {
		t.Fatalf("click 移除 Claude Code: %v", err)
	}
	if removedID != string(agentcfg.AgentClaudeCode) {
		t.Fatalf("removedID = %q, want claude-code", removedID)
	}
	if err := tt.Click("生成技能包"); err != nil {
		t.Fatalf("click 生成技能包: %v", err)
	}
	if !doubaoExported {
		t.Fatal("expected OnExportDoubaoPack invoked")
	}

	// Expand collapsed advanced diagnostics accordion to inspect tools & audit log.
	if err := tt.Click("高级选项与诊断"); err != nil {
		t.Fatalf("click 高级选项与诊断: %v", err)
	}
	tt.Frame()
	if !tt.HasText("moodle_assignments") || !tt.HasText("moodle_assignment_submit") || !tt.HasText("最近调用日志") {
		t.Fatalf("advanced diagnostics missing tools/audit: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestSecondarySettingsPage(t *testing.T) {
	st := NewState()
	st.StudentID.Set("202400001")
	updated := 0
	st.Actions.OnUpdateSettings = func(fn func(*domain.Settings)) {
		updated++
		cfg := st.Settings.Peek()
		fn(&cfg)
		st.Settings.Set(cfg)
	}
	loggedOut := false
	st.Actions.OnLogout = func() { loggedOut = true }

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		SettingsPage(st)
	}, 900, 1600)
	t.Cleanup(tt.Close)

	for _, removed := range []string{"课表字号", "免打扰", "保存密码用于静默续期", "调试日志"} {
		if tt.HasText(removed) {
			t.Fatalf("removed setting %q should not appear: %q", removed, tt.Texts())
		}
	}
	if !tt.HasText("外观") || !tt.HasText("课表") || !tt.HasText("通知") {
		t.Fatalf("settings groups missing: %q", tt.Texts())
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("click 深色: %v", err)
	}
	if st.Settings.Peek().Theme != domain.ThemeDark {
		t.Fatalf("theme = %q, want dark", st.Settings.Peek().Theme)
	}
	if err := tt.Click("15m"); err != nil {
		t.Fatalf("click 15m: %v", err)
	}
	if st.Settings.Peek().SyncIntervalMin != 15 {
		t.Fatalf("sync interval = %d, want 15", st.Settings.Peek().SyncIntervalMin)
	}
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("click 退出登录: %v", err)
	}
	tt.Frame()
	if loggedOut {
		t.Fatal("logout must require second confirmation tap")
	}
	if !tt.HasText("再次点击确认退出") {
		t.Fatalf("expected two-tap logout confirm label: %q", tt.Texts())
	}
	if err := tt.Click("再次点击确认退出"); err != nil {
		t.Fatalf("click 再次点击确认退出: %v", err)
	}
	if !loggedOut {
		t.Fatal("second tap must trigger OnLogout")
	}
	if updated < 2 {
		t.Fatalf("expected settings updates >= 2, got %d", updated)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestSecondaryTrayPopupView(t *testing.T) {
	st := NewState()
	st.TodayWeek.Set(1)
	st.CurrentWeek.Set(5)
	st.LastSyncText.Set("14:30")
	now := time.Now()
	st.Assignments.Set([]domain.Assignment{
		{ID: "a1", Name: "实验报告三", DueDate: now.Add(5 * time.Hour).UnixMilli(), Submitted: false},
	})
	var synced, opened int
	var navigated domain.Route
	st.Actions.OnSyncAll = func() { synced++ }
	st.Actions.OnShowMainWindow = func() { opened++ }
	st.Actions.OnNavigate = func(r domain.Route) { navigated = r }

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeDark)
		TrayPopupView(st)
	}, 312, 220)
	t.Cleanup(tt.Close)
	tt.SetVibrancy(true)

	if !tt.HasText("实验报告三") || !tt.HasText("同步于 14:30") {
		t.Fatalf("expected urgent assignment and sync time in tray popup: %q", tt.Texts())
	}
	for _, removed := range []string{"免打扰", "切换窗口形态"} {
		if tt.HasText(removed) {
			t.Fatalf("removed control %q must not appear in tray popup: %q", removed, tt.Texts())
		}
	}
	if err := tt.Click("立即同步"); err != nil {
		t.Fatalf("click 立即同步: %v", err)
	}
	if err := tt.Click("打开主窗口"); err != nil {
		t.Fatalf("click 打开主窗口: %v", err)
	}
	if err := tt.Click("查看课表"); err != nil {
		t.Fatalf("click 查看课表: %v", err)
	}
	if synced != 1 || opened != 2 || navigated != domain.RouteTimetable {
		t.Fatalf("tray actions synced=%d opened=%d navigated=%q", synced, opened, navigated)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}
