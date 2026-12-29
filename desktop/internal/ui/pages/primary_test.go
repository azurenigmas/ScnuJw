package pages

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/egoist/mygo/ui"
)

func TestPrimaryLoginPage(t *testing.T) {
	st := NewState()
	var gotAcc, gotPwd string
	var logins int
	st.Actions.OnLogin = func(acc, pwd string) {
		gotAcc, gotPwd = acc, pwd
		logins++
	}
	st.Actions.OnUpdateSettings = func(fn func(*domain.Settings)) {
		cfg := st.Settings.Peek()
		fn(&cfg)
		st.Settings.Set(cfg)
	}

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		LoginPage(st)
	}, 640, 640)
	t.Cleanup(tt.Close)

	if !tt.HasText("ScnuJw") || !tt.HasText("登录") {
		t.Fatalf("missing login texts: %q", tt.Texts())
	}
	if tt.HasText("记住密码") {
		t.Fatalf("removed feature 记住密码 should not appear on login page: %q", tt.Texts())
	}

	// Empty submit shows friendly hint without calling OnLogin.
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click 登录: %v", err)
	}
	if logins != 0 || !tt.HasText("请输入学号") {
		t.Fatalf("expected validation hint, logins=%d texts=%q", logins, tt.Texts())
	}

	// Fill credentials, toggle password visibility, and submit.
	if err := tt.Click("学号"); err != nil {
		t.Fatalf("focus 学号: %v", err)
	}
	tt.Type("20240001001")
	if err := tt.Click("密码"); err != nil {
		t.Fatalf("focus 密码: %v", err)
	}
	tt.Type("secret123")
	if err := tt.Click("显示密码"); err != nil {
		t.Fatalf("click 显示密码: %v", err)
	}
	if err := tt.Click("登录"); err != nil {
		t.Fatalf("click 登录: %v", err)
	}
	if logins != 1 || gotAcc != "20240001001" || gotPwd != "secret123" {
		t.Fatalf("login callback got (%d, %q, %q)", logins, gotAcc, gotPwd)
	}

	// Auth error displays cleanly without panic.
	st.AuthError.Set("账号或密码不正确")
	tt.Frame()
	if !tt.HasText("账号或密码不正确") {
		t.Fatalf("missing AuthError text: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
}

func TestPrimaryTimetablePageEmptyAndPopulated(t *testing.T) {
	// Empty state
	stEmpty := NewState()
	stEmpty.CurrentWeek.Set(3)
	stEmpty.TodayWeek.Set(3)
	ttEmpty := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		TimetablePage(stEmpty)
	}, 1120, 720)
	t.Cleanup(ttEmpty.Close)

	if !ttEmpty.HasText("暂无课表数据") {
		t.Fatalf("expected empty state text, got %q", ttEmpty.Texts())
	}
	if ttEmpty.HasText("A-") || ttEmpty.HasText("A+") {
		t.Fatalf("removed font scale buttons should not appear: %q", ttEmpty.Texts())
	}
	if u := ttEmpty.Untracked(); len(u) > 0 {
		t.Fatalf("empty timetable untracked reads: %v", u)
	}

	// Populated state
	st := NewState()
	st.CurrentWeek.Set(2)
	st.TodayWeek.Set(2)
	st.Courses.Set([]domain.Course{
		{
			ID:           "c1",
			Name:         "数据结构与算法",
			DayOfWeek:    1,
			StartSection: 1,
			EndSection:   2,
			WeekMask:     1 << 1, // week 2
			WeeksText:    "2周",
			Room:         "汕尾校区南1-201",
			Campus:       "汕尾",
			Teacher:      "张老师",
			Credit:       "4.0",
			Category:     "必修",
		},
		{
			ID:           "c2",
			Name:         "通信原理",
			DayOfWeek:    3,
			StartSection: 5,
			EndSection:   6,
			WeekMask:     1 << 1, // week 2
			WeeksText:    "2周",
			Room:         "南2-305",
			Campus:       "汕尾",
			Teacher:      "李老师",
			Credit:       "3.0",
		},
	})

	var inspectorOpened string
	var pdfExported bool
	st.Actions.OnOpenInspector = func(title string, body func()) {
		inspectorOpened = title
	}
	st.Actions.OnExportSchedulePDF = func() { pdfExported = true }

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		TimetablePage(st)
	}, 1120, 720)
	t.Cleanup(tt.Close)

	if !tt.HasText("数据结构与算法") || !tt.HasText("通信原理") {
		t.Fatalf("missing courses in timetable: %q", tt.Texts())
	}
	if err := tt.Click("导出 PDF 课表"); err != nil {
		t.Fatalf("click export pdf: %v", err)
	}
	if !pdfExported {
		t.Fatalf("export flag got pdf=%v", pdfExported)
	}

	if err := tt.Click("数据结构与算法 · 汕尾校区南1-201 · 2周"); err != nil {
		t.Fatalf("click course block: %v", err)
	}
	if inspectorOpened != "数据结构与算法" {
		t.Fatalf("inspectorOpened = %q, want 数据结构与算法", inspectorOpened)
	}

	// Switch to next week where no courses exist -> shows empty state cleanly.
	if err := tt.Click("下一周"); err != nil {
		t.Fatalf("click 下一周: %v", err)
	}
	tt.Frame()
	if st.CurrentWeek.Peek() != 3 || !tt.HasText("第 3 周暂无课程") {
		t.Fatalf("expected week 3 empty state, week=%d texts=%q", st.CurrentWeek.Peek(), tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("populated timetable untracked reads: %v", u)
	}
}

func TestPrimaryMoodlePageEmptyAndPopulated(t *testing.T) {
	// Empty state across all 4 tabs
	stEmpty := NewState()
	ttEmpty := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		MoodlePage(stEmpty)
	}, 1120, 720)
	t.Cleanup(ttEmpty.Close)

	if !ttEmpty.HasText("暂无作业") {
		t.Fatalf("expected empty assignments text, got %q", ttEmpty.Texts())
	}
	for _, tc := range []struct {
		tab  string
		want string
	}{
		{"公告", "暂无公告"},
		{"课件", "暂无课件"},
		{"测验", "暂无测验"},
	} {
		if err := ttEmpty.Click(tc.tab); err != nil {
			t.Fatalf("click tab %s: %v", tc.tab, err)
		}
		ttEmpty.Frame()
		if !ttEmpty.HasText(tc.want) {
			t.Fatalf("tab %s expected %q, got %q", tc.tab, tc.want, ttEmpty.Texts())
		}
	}
	if u := ttEmpty.Untracked(); len(u) > 0 {
		t.Fatalf("empty moodle untracked reads: %v", u)
	}

	// Populated state
	st := NewState()
	st.MoodleCourses.Set([]domain.MoodleCourse{
		{ID: 101, FullName: "信号与系统(2025-2026学年第二学期)", ShortName: "信号"},
		{ID: 102, FullName: "软件工程", ShortName: "软工"},
	})
	st.Assignments.Set([]domain.Assignment{
		{
			ID:         "a1",
			CourseID:   101,
			CourseName: "信号与系统(2025-2026学年第二学期)",
			Name:       "实验一报告",
			Intro:      "<p>请提交 PDF 报告</p>",
			DueDate:    time.Now().Add(18 * time.Hour).UnixMilli(),
			Submitted:  false,
			Attachments: []domain.AssignmentAttachment{
				{ID: "att1", Name: "模板.docx", URL: "https://moodle.scnu.edu.cn/pluginfile.php/1/a.docx", Size: 20480},
			},
		},
		{
			ID:         "a2",
			CourseID:   102,
			CourseName: "软件工程",
			Name:       "需求分析",
			DueDate:    time.Now().Add(96 * time.Hour).UnixMilli(),
			Submitted:  true,
			Graded:     true,
			GradeText:  "95",
		},
	})
	st.Announcements.Set([]domain.Announcement{
		{ID: "n1", CourseID: 101, CourseName: "信号与系统", Subject: "周五调课通知", Author: "王老师", Created: time.Now().UnixMilli(), Message: "改为线上"},
	})
	st.MoodleFiles.Set([]domain.MoodleFile{
		{ID: "f1", CourseID: 101, CourseName: "信号与系统", Section: "第1章", FileName: "绪论.pdf", FileURL: "https://moodle.scnu.edu.cn/pluginfile.php/1/intro.pdf", Size: 1048576},
	})
	st.Quizzes.Set([]domain.Quiz{
		{ID: "q1", CourseID: 102, CourseName: "软件工程", Name: "第一次随堂测验", OpenDate: time.Now().UnixMilli(), CloseDate: time.Now().Add(24 * time.Hour).UnixMilli()},
	})

	var openedTitle, downloadedFile string
	var openedBody func()
	st.Actions.OnOpenInspector = func(title string, body func()) {
		openedTitle = title
		openedBody = body
	}
	st.Actions.OnDownloadMoodleFile = func(fileURL, fileName string) {
		downloadedFile = fileName
	}

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		MoodlePage(st)
	}, 1120, 720)
	t.Cleanup(tt.Close)

	if !tt.HasText("实验一报告") || !tt.HasText("需求分析") {
		t.Fatalf("missing assignments: %q", tt.Texts())
	}
	// Filter by course 102
	if err := tt.Click("软件工程"); err != nil {
		t.Fatalf("click course filter: %v", err)
	}
	tt.Frame()
	if tt.HasText("实验一报告") || !tt.HasText("需求分析") {
		t.Fatalf("filter failed: %q", tt.Texts())
	}
	// Verify graded assignment inspector does not repeat title or GradeText.
	if err := tt.Click("需求分析 已批改"); err != nil {
		t.Fatalf("click graded assignment: %v", err)
	}
	if openedTitle != "需求分析" || openedBody == nil {
		t.Fatalf("expected inspector for 需求分析, got %q", openedTitle)
	}
	inspTT := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		openedBody()
	}, 360, 480)
	t.Cleanup(inspTT.Close)
	if inspTT.HasText("需求分析") {
		t.Fatalf("assignment inspector must not duplicate title: %q", inspTT.Texts())
	}
	gradeHits := 0
	for _, txt := range inspTT.Texts() {
		if strings.TrimSpace(txt) == "95" {
			gradeHits++
		}
	}
	if gradeHits != 1 {
		t.Fatalf("assignment inspector GradeText count = %d, want 1; texts=%q", gradeHits, inspTT.Texts())
	}

	// Reset to all
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("click 全部: %v", err)
	}
	tt.Frame()
	if err := tt.Click("实验一报告 即将截止"); err != nil {
		t.Fatalf("click assignment card: %v", err)
	}
	if openedTitle != "实验一报告" {
		t.Fatalf("openedTitle = %q, want 实验一报告", openedTitle)
	}

	// Files tab download button
	if err := tt.Click("课件"); err != nil {
		t.Fatalf("click 课件: %v", err)
	}
	tt.Frame()
	if !tt.HasText("绪论.pdf") {
		t.Fatalf("missing moodle file: %q", tt.Texts())
	}
	if err := tt.Click("下载课件"); err != nil {
		t.Fatalf("click 下载课件: %v", err)
	}
	if downloadedFile != "绪论.pdf" {
		t.Fatalf("downloadedFile = %q, want 绪论.pdf", downloadedFile)
	}

	// Scoped error bar only appears on its tab
	st.MoodleErrors.Set(map[string]string{"announcements": "公告拉取失败"})
	tt.Frame()
	if tt.HasText("公告拉取失败") {
		t.Fatal("announcements error must not leak into files tab")
	}
	if err := tt.Click("公告"); err != nil {
		t.Fatalf("click 公告: %v", err)
	}
	tt.Frame()
	if !tt.HasText("公告拉取失败") || !tt.HasText("周五调课通知") {
		t.Fatalf("expected scoped error + cached announcement, got %q", tt.Texts())
	}

	// Global "moodle" error fallback displays across active tabs.
	st.MoodleErrors.Set(map[string]string{"moodle": "砺儒云认证已失效"})
	tt.Frame()
	if !tt.HasText("砺儒云认证已失效") {
		t.Fatalf("expected global moodle error fallback on announcements tab: %q", tt.Texts())
	}
	if err := tt.Click("测验"); err != nil {
		t.Fatalf("click 测验: %v", err)
	}
	tt.Frame()
	if !tt.HasText("砺儒云认证已失效") || !tt.HasText("第一次随堂测验") {
		t.Fatalf("expected moodle fallback error + quiz card, got %q", tt.Texts())
	}

	// Quiz card is clickable and opens quiz inspector without duplicate title.
	openedTitle = ""
	openedBody = nil
	if err := tt.Click("第一次随堂测验"); err != nil {
		t.Fatalf("click quiz card: %v", err)
	}
	if openedTitle != "第一次随堂测验" || openedBody == nil {
		t.Fatalf("expected quiz inspector opened, got %q", openedTitle)
	}
	quizTT := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		openedBody()
	}, 360, 420)
	t.Cleanup(quizTT.Close)
	if quizTT.HasText("第一次随堂测验") || !quizTT.HasText("截止时间") {
		t.Fatalf("unexpected quiz inspector texts: %q", quizTT.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("populated moodle untracked reads: %v", u)
	}
}

func TestPrimaryGradesPageEmptyAndPopulated(t *testing.T) {
	// Empty state
	stEmpty := NewState()
	ttEmpty := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		GradesPage(stEmpty)
	}, 1120, 720)
	t.Cleanup(ttEmpty.Close)

	if !ttEmpty.HasText("本学期暂无成绩") {
		t.Fatalf("expected empty grades text, got %q", ttEmpty.Texts())
	}
	if err := ttEmpty.Click("考试"); err != nil {
		t.Fatalf("click 考试: %v", err)
	}
	ttEmpty.Frame()
	if !ttEmpty.HasText("暂无考试安排") {
		t.Fatalf("expected empty exams text, got %q", ttEmpty.Texts())
	}
	if err := ttEmpty.Click("第二类课"); err != nil {
		t.Fatalf("click 第二类课: %v", err)
	}
	ttEmpty.Frame()
	if !ttEmpty.HasText("暂无第二类课") {
		t.Fatalf("expected empty second-class text, got %q", ttEmpty.Texts())
	}
	if u := ttEmpty.Untracked(); len(u) > 0 {
		t.Fatalf("empty grades untracked reads: %v", u)
	}

	// Populated state with exam sorting, countdowns, and dominant campus omission
	now := time.Now()
	urgentTS := now.Add(48 * time.Hour).UnixMilli()
	laterTS := now.Add(144 * time.Hour).UnixMilli()
	pastTS := now.Add(-48 * time.Hour).UnixMilli()
	wantUrgentLabel, _, _ := jwxt.ExamCountdown(urgentTS, now)
	wantLaterLabel, _, _ := jwxt.ExamCountdown(laterTS, now)

	st := NewState()
	terms := []domain.Term{{XNM: "2025", XQM: "12"}, {XNM: "2025", XQM: "3"}}
	st.Terms.Set(terms)
	st.SelectedTerm.Set(terms[0])
	st.Grades.Set([]domain.Grade{
		{ID: "g1", Name: "高等数学", Score: "92", ScoreValue: 92, GPA: 4.2, Credit: 5.0, CourseType: "必修"},
		{ID: "g2", Name: "大学物理", Score: "85", ScoreValue: 85, GPA: 3.5, Credit: 3.0, CourseType: "必修"},
	})
	// Deliberately unsorted: past -> unreleased -> later -> urgent.
	st.Exams.Set([]domain.Exam{
		{ID: "e-past", Name: "大学英语(2025-2026学年第二学期)", TimeText: "2026-06-20(08:30-10:30)", Timestamp: pastTS, Location: "汕尾校区南1-102", Seat: "05"},
		{ID: "e-unrel", Name: "电路分析", TimeText: "未放开", Timestamp: 0, Location: "未放开", Seat: "未放开"},
		{ID: "e-later", Name: "离散数学", TimeText: "2026-06-29(09:00-11:00)", Timestamp: laterTS, Location: "石牌校区一课西201", Seat: "09"},
		{ID: "e-urgent", Name: "计算机网络", TimeText: "2026-06-25(14:30-16:30)", Timestamp: urgentTS, Location: "汕尾校区南1-101", Seat: "18"},
	})
	st.SecondClassGrades.Set([]domain.SecondClassGrade{
		{ID: "s1", XNM: "2025", XQM: "12", Name: "创新实践", TermText: "2025-2026-2", Score: "优秀", Category: "学科竞赛", Teacher: "陈老师", Hours: "16"},
	})

	var detailLoaded, inspectorOpened string
	var inspectorBody func()
	st.Actions.OnLoadGradeDetail = func(g domain.Grade) {
		detailLoaded = g.Name
	}
	st.Actions.OnOpenInspector = func(title string, body func()) {
		inspectorOpened = title
		inspectorBody = body
	}

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		GradesPage(st)
	}, 1120, 720)
	t.Cleanup(tt.Close)

	if !tt.HasText("加权 GPA") || !tt.HasText("高等数学") || !tt.HasText("8.0") {
		t.Fatalf("missing populated grades summary/rows: %q", tt.Texts())
	}
	if err := tt.Click("高等数学 92"); err != nil {
		t.Fatalf("click grade row: %v", err)
	}
	if detailLoaded != "高等数学" || inspectorOpened != "高等数学" || inspectorBody == nil {
		t.Fatalf("detailLoaded=%q inspectorOpened=%q", detailLoaded, inspectorOpened)
	}
	// Verify gradeInspector does not duplicate course name heading.
	gradeInspTT := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		inspectorBody()
	}, 360, 480)
	t.Cleanup(gradeInspTT.Close)
	if gradeInspTT.HasText("高等数学") || !gradeInspTT.HasText("92") {
		t.Fatalf("gradeInspector should not duplicate course title: %q", gradeInspTT.Texts())
	}

	// Switch to Exams tab and verify Android 1:1 Countdown Cards & sorting.
	if err := tt.Click("考试"); err != nil {
		t.Fatalf("click 考试: %v", err)
	}
	tt.Frame()
	texts := tt.Texts()
	for _, want := range []string{"计算机网络", "06/25", "14:30-16:30", wantUrgentLabel, "南1-101", "座位 18", "离散数学", wantLaterLabel, "石牌校区", "一课西201", "电路分析", "—", "待定", "大学英语", "已结束"} {
		if !tt.HasText(want) {
			t.Fatalf("missing exam token %q in %q", want, texts)
		}
	}
	// Dominant campus ("汕尾校区", 2 exams) must be omitted from pills, and verbose prose removed.
	for _, forbid := range []string{"汕尾校区", "时间待公布", "考场待公布"} {
		if tt.HasText(forbid) {
			t.Fatalf("unexpected text %q in exams list: %q", forbid, texts)
		}
	}
	// Verify upcoming ascending -> unreleased -> past descending order.
	idxUrgent := slices.Index(texts, "计算机网络")
	idxLater := slices.Index(texts, "离散数学")
	idxUnrel := slices.Index(texts, "电路分析")
	idxPast := slices.Index(texts, "大学英语")
	if !(idxUrgent >= 0 && idxUrgent < idxLater && idxLater < idxUnrel && idxUnrel < idxPast) {
		t.Fatalf("unexpected exam display order (urgent=%d later=%d unrel=%d past=%d) in %q", idxUrgent, idxLater, idxUnrel, idxPast, texts)
	}

	if err := tt.Click("第二类课"); err != nil {
		t.Fatalf("click 第二类课: %v", err)
	}
	tt.Frame()
	if !tt.HasText("创新实践") || !tt.HasText("优秀") || !tt.HasText("陈老师") {
		t.Fatalf("missing second class details: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("populated grades untracked reads: %v", u)
	}
}
