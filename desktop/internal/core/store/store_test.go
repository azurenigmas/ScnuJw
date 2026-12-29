package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

func TestStoreSchemaAndCRUD(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "scnujw.db")
	st, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	// Verify WAL mode active on file DB.
	rows, err := st.DB().Query(ctx, "PRAGMA journal_mode")
	if err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if len(rows.Values) == 0 || colStr(rows.Values[0], 0) != "wal" {
		t.Fatalf("expected WAL journal mode, got %v", rows.Values)
	}

	// Courses
	courses := []domain.Course{{
		ID: "c1", Name: "计算机网络", Code: "CS101", DayOfWeek: 1, StartSection: 1, EndSection: 2,
		WeekMask: 0xffff, WeeksText: "1-16周", Room: "北301", Campus: "汕尾校区", Teacher: "张老师",
		Credit: "3.0", Category: "必修", ExamMode: "考试", ClassName: "计网01", XNM: "2026", XQM: "3",
	}}
	if err := st.ReplaceCourses(ctx, "2026", "3", courses); err != nil {
		t.Fatalf("ReplaceCourses: %v", err)
	}
	gotCourses, err := st.ListCourses(ctx, "2026", "3")
	if err != nil || len(gotCourses) != 1 || gotCourses[0].Name != "计算机网络" {
		t.Fatalf("ListCourses: %v, %+v", err, gotCourses)
	}

	// Grades
	grades := []domain.Grade{{
		ID: "g1", Name: "软件工程", Code: "SE101", Score: "92", ScoreValue: 92, GPA: 4.2, Credit: 3,
		CourseType: "专业必修", ExamMode: "考试", XNM: "2026", XQM: "3", JxbID: "jxb1", XhID: "xh1",
	}}
	if err := st.ReplaceGrades(ctx, "2026", "3", grades); err != nil {
		t.Fatal(err)
	}
	gotGrades, err := st.ListGrades(ctx, "2026", "3")
	if err != nil || len(gotGrades) != 1 || gotGrades[0].GPA != 4.2 {
		t.Fatalf("ListGrades: %v, %+v", err, gotGrades)
	}
	gIDs, err := st.GradeIDs(ctx, "2026", "3")
	if err != nil || len(gIDs) != 1 || gIDs[0] != "g1" {
		t.Fatalf("GradeIDs: %v, %+v", err, gIDs)
	}

	// Exams
	exams := []domain.Exam{{
		ID: "e1", Name: "软件工程", TimeText: "2027-01-10(09:00-11:00)", Timestamp: 1800000000000,
		Location: "北101", Seat: "12", ExamType: "期末", XNM: "2026", XQM: "3",
	}}
	if err := st.ReplaceExams(ctx, "2026", "3", exams); err != nil {
		t.Fatal(err)
	}
	gotExams, err := st.ListExams(ctx, "2026", "3")
	if err != nil || len(gotExams) != 1 || gotExams[0].Seat != "12" {
		t.Fatalf("ListExams: %v, %+v", err, gotExams)
	}

	// Moodle
	if err := st.ReplaceMoodleAll(
		ctx,
		[]domain.MoodleCourse{{ID: 42, FullName: "编译原理", ShortName: "COMP"}},
		[]domain.Assignment{{
			ID: "assign-1", CourseID: 42, CourseName: "编译原理", Name: "Lab 1", Intro: "do lab",
			DueDate: 1800000000000, Submitted: true, Graded: true, GradeText: "95",
			Attachments: []domain.AssignmentAttachment{{ID: "att1", Name: "spec.pdf", URL: "https://moodle.scnu.edu.cn/a.pdf", Size: 1024}},
		}},
		[]domain.Announcement{{ID: "disc-1", CourseID: 42, CourseName: "编译原理", Subject: "通知", Author: "师", Created: 1790000000000, Message: "hi"}},
		[]domain.Quiz{{ID: "quiz-1", CourseID: 42, CourseName: "编译原理", Name: "小测1", OpenDate: 1, CloseDate: 2}},
		[]domain.MoodleFile{{ID: "file-1", CourseID: 42, CourseName: "编译原理", Section: "W1", FileName: "ch1.pdf", FileURL: "https://moodle.scnu.edu.cn/f", Size: 99, MimeType: "application/pdf"}},
	); err != nil {
		t.Fatalf("ReplaceMoodleAll: %v", err)
	}
	atts, err := st.ListAssignments(ctx)
	if err != nil || len(atts) != 1 || !atts[0].Submitted || len(atts[0].Attachments) != 1 {
		t.Fatalf("ListAssignments: %v, %+v", err, atts)
	}

	// Academic overview + tree
	ov := domain.AcademicOverview{GPA: "3.85", PlannedCount: 50, PassedCount: 30, RequiredCredits: 160, EarnedCredits: 100, FetchedAt: 123}
	nodes := []domain.CurriculumNode{{ID: "n1", Name: "通识", RequiredCredits: 40, EarnedCredits: 30, Satisfied: false, CourseTotal: 1, CoursePassed: 1}}
	cc := []domain.CurriculumCourse{{ID: "cc1", NodeID: "n1", Name: "思政", Status: "已修", Credit: "2"}}
	if err := st.SaveAcademic(ctx, ov, nodes, cc, true); err != nil {
		t.Fatal(err)
	}
	gotOv, gotNodes, gotCC, err := st.LoadAcademic(ctx)
	if err != nil || gotOv == nil || gotOv.GPA != "3.85" || len(gotNodes) != 1 || len(gotCC) != 1 {
		t.Fatalf("LoadAcademic: err=%v ov=%+v nodes=%d cc=%d", err, gotOv, len(gotNodes), len(gotCC))
	}

	// Second class
	if err := st.ReplaceSecondClassGrades(ctx, []domain.SecondClassGrade{{ID: "sc1", Name: "志愿服务", Score: "通过"}}); err != nil {
		t.Fatal(err)
	}
	scg, err := st.ListSecondClassGrades(ctx)
	if err != nil || len(scg) != 1 {
		t.Fatalf("ListSecondClassGrades: %v, %+v", err, scg)
	}

	// Messages + preserve SeenAt
	if err := st.UpsertMessages(ctx, []domain.JwxtMessage{{ID: "m1", Title: "调课", Content: "顺延", Read: false}}, nil, false); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkMessageSeen(ctx, "m1", 5555); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertMessages(ctx, []domain.JwxtMessage{{ID: "m1", Title: "调课", Content: "顺延", Read: false}}, nil, false); err != nil {
		t.Fatal(err)
	}
	msgs, err := st.ListMessages(ctx)
	if err != nil || len(msgs) != 1 || msgs[0].SeenAt != 5555 {
		t.Fatalf("expected SeenAt preserved: %v, %+v", err, msgs)
	}

	// Filtered courses + preserve SeenAt
	if err := st.ReplaceFilteredCourses(ctx, []domain.FilteredCourse{{ID: "f1", Name: "体育", SelectedAt: "2026-09-01"}}); err != nil {
		t.Fatal(err)
	}
	if err := st.MarkFilteredSeen(ctx, "f1", 7777); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceFilteredCourses(ctx, []domain.FilteredCourse{{ID: "f1", Name: "体育", SelectedAt: "2026-09-01"}}); err != nil {
		t.Fatal(err)
	}
	fc, err := st.ListFilteredCourses(ctx)
	if err != nil || len(fc) != 1 || fc[0].SeenAt != 7777 {
		t.Fatalf("expected Filtered SeenAt preserved: %v, %+v", err, fc)
	}

	// Textbooks
	if err := st.ReplaceTextbooks(ctx, "2026", "3", []domain.Textbook{{ID: "tb1", XNM: "2026", XQM: "3", BookName: "算法导论"}}); err != nil {
		t.Fatal(err)
	}
	tbs, err := st.ListTextbooks(ctx, "2026", "3")
	if err != nil || len(tbs) != 1 {
		t.Fatalf("ListTextbooks: %v, %+v", err, tbs)
	}

	// Notified events
	if ok, err := st.IsEventNotified(ctx, "grade:g1"); err != nil || ok {
		t.Fatalf("expected not notified yet: ok=%v err=%v", ok, err)
	}
	if err := st.RecordEventNotified(ctx, "grade:g1", "grade", 999); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.IsEventNotified(ctx, "grade:g1"); err != nil || !ok {
		t.Fatalf("expected notified: ok=%v err=%v", ok, err)
	}

	// Settings
	cfg := domain.DefaultSettings()
	cfg.Theme = domain.ThemeDark
	cfg.SyncIntervalMin = 15
	cfg.ActiveXNM = "2026"
	cfg.ActiveXQM = "3"
	if err := st.SaveSettings(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadSettings(ctx)
	if err != nil || loaded.Theme != domain.ThemeDark || loaded.SyncIntervalMin != 15 {
		t.Fatalf("LoadSettings: %v, %+v", err, loaded)
	}

	// plugin.KVStore + Audit
	if _, ok, err := st.GetPluginKV(ctx, "mcp", "port"); err != nil || ok {
		t.Fatalf("expected missing kv: ok=%v err=%v", ok, err)
	}
	if err := st.SetPluginKV(ctx, "mcp", "port", "39123"); err != nil {
		t.Fatal(err)
	}
	val, ok, err := st.GetPluginKV(ctx, "mcp", "port")
	if err != nil || !ok || val != "39123" {
		t.Fatalf("GetPluginKV: val=%q ok=%v err=%v", val, ok, err)
	}
	now := time.Now().Truncate(time.Millisecond)
	if err := st.AppendAudit(ctx, plugin.AuditEntry{
		PluginID: "mcp", Tool: "get_timetable", ArgsDigest: "abc", ResultCode: "ok",
		Source: "local", DurationMS: 42, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	audits, err := st.ListAudit(ctx, "mcp", 10)
	if err != nil || len(audits) != 1 || audits[0].Tool != "get_timetable" || audits[0].DurationMS != 42 {
		t.Fatalf("ListAudit: %v, %+v", err, audits)
	}
	if err := st.ClearAudit(ctx, "mcp"); err != nil {
		t.Fatal(err)
	}
	audits, err = st.ListAudit(ctx, "mcp", 10)
	if err != nil || len(audits) != 0 {
		t.Fatalf("expected audit cleared: %v, %+v", err, audits)
	}
}

func TestStoreCloseTruncatesWALAndHelpers(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "wal_test.db")
	st, err := Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	// HasCourses before & after insert
	has, err := st.HasCourses(ctx, "2026", "3")
	if err != nil || has {
		t.Fatalf("HasCourses empty = (%v, %v), want (false, nil)", has, err)
	}
	if err := st.ReplaceCourses(ctx, "2026", "3", []domain.Course{
		{ID: "c1", Name: "通信原理", XNM: "2026", XQM: "3"},
	}); err != nil {
		t.Fatalf("ReplaceCourses: %v", err)
	}
	has, err = st.HasCourses(ctx, "2026", "3")
	if err != nil || !has {
		t.Fatalf("HasCourses populated = (%v, %v), want (true, nil)", has, err)
	}

	// GradeScoreMap
	if err := st.ReplaceGrades(ctx, "2026", "3", []domain.Grade{
		{ID: "g1", Name: "通信原理", Score: "94", XNM: "2026", XQM: "3"},
		{ID: "g2", Name: "数字信号处理", Score: "未出", XNM: "2026", XQM: "3"},
	}); err != nil {
		t.Fatalf("ReplaceGrades: %v", err)
	}
	scoreMap, err := st.GradeScoreMap(ctx, "2026", "3")
	if err != nil {
		t.Fatalf("GradeScoreMap: %v", err)
	}
	if len(scoreMap) != 2 || scoreMap["g1"] != "94" || scoreMap["g2"] != "未出" {
		t.Fatalf("unexpected GradeScoreMap: %+v", scoreMap)
	}

	// Close must checkpoint WAL (WAL either removed or truncated to 0 bytes).
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if info, err := os.Stat(dbPath + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("expected WAL truncated to 0 bytes after Close, got %d bytes", info.Size())
	}
}

func TestStoreLegacySettingsMigrationAndUnknownKeys(t *testing.T) {
	ctx := context.Background()
	st, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	// Seed legacy settings JSON containing removed fields and deprecated term_start_date
	legacyJSON := `{
		"theme": "dark",
		"dnd_enabled": true,
		"dnd_start_hour": 23,
		"dnd_end_hour": 7,
		"save_password": false,
		"timetable_font_scale": 1.25,
		"sidebar_collapsed": true,
		"debug_log": true,
		"active_xnm": "2026",
		"active_xqm": "3",
		"term_start_date": "2026-09-07"
	}`
	if _, err := st.DB().Execute(ctx, "INSERT OR REPLACE INTO settings(key, value) VALUES (?, ?)", settingsKey, legacyJSON); err != nil {
		t.Fatalf("seed legacy settings: %v", err)
	}

	loaded, err := st.LoadSettings(ctx)
	if err != nil {
		t.Fatalf("LoadSettings legacy: %v", err)
	}
	if loaded.Theme != domain.ThemeDark {
		t.Fatalf("Theme = %q, want dark", loaded.Theme)
	}
	if loaded.TermStartDate != "" {
		t.Fatalf("expected deprecated TermStartDate cleared, got %q", loaded.TermStartDate)
	}
	if got := loaded.TermStartDates["semester_start_2026_3"]; got != "2026-09-07" {
		t.Fatalf("expected migrated TermStartDates[semester_start_2026_3]=2026-09-07, got %q", got)
	}
	if !loaded.NotifyGrades || !loaded.NotifyExams || !loaded.NotifyMoodle || !loaded.NotifyMessages {
		t.Fatalf("expected granular notify defaults preserved as true: %+v", loaded)
	}
	if loaded.MoodleTokenMode != domain.MoodleModeMobileSync {
		t.Fatalf("expected default MoodleTokenMode=%q, got %q", domain.MoodleModeMobileSync, loaded.MoodleTokenMode)
	}
}
