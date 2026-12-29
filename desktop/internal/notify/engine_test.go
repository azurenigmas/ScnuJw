package notify

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

type fakeBackend struct {
	name      string
	sent      []Message
	closed    []string
	cleared   int
	sendErr   error
	closeErr  error
	clearErr  error
}

func (f *fakeBackend) Name() string {
	if f.name != "" {
		return f.name
	}
	return "fake"
}

func (f *fakeBackend) Send(ctx context.Context, msg Message) error {
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, msg)
	return nil
}

func (f *fakeBackend) Close(id string) error {
	if f.closeErr != nil {
		return f.closeErr
	}
	f.closed = append(f.closed, id)
	return nil
}

func (f *fakeBackend) ClearAll() error {
	if f.clearErr != nil {
		return f.clearErr
	}
	f.cleared++
	return nil
}

type memEventStore struct {
	events map[string]struct {
		kind  string
		refID string
		stage string
	}
}

func newMemEventStore() *memEventStore {
	return &memEventStore{
		events: make(map[string]struct {
			kind  string
			refID string
			stage string
		}),
	}
}

func (m *memEventStore) IsEventNotified(ctx context.Context, key string) (bool, error) {
	_, ok := m.events[key]
	return ok, nil
}

func (m *memEventStore) RecordEventNotified(ctx context.Context, key, kind, refID, stage string) error {
	m.events[key] = struct {
		kind  string
		refID string
		stage string
	}{kind: kind, refID: refID, stage: stage}
	return nil
}

func TestDeepLinkRoundTripAndValidation(t *testing.T) {
	cases := []struct {
		raw    string
		want   DeepLink
		wantOK bool
	}{
		{"scnujw://assign/12345", DeepLink{Target: "assign", ID: "12345"}, true},
		{"scnujw://course/987", DeepLink{Target: "course", ID: "987"}, true},
		{"scnujw://grades", DeepLink{Target: "grades"}, true},
		{"scnujw://inbox", DeepLink{Target: "inbox"}, true},
		{"scnujw://login", DeepLink{Target: "login"}, true},
		{"scnujw://plugins", DeepLink{Target: "plugins"}, true},
		{"scnujw://timetable", DeepLink{Target: "timetable"}, true},
		{"SCNUJW://grades/", DeepLink{Target: "grades"}, true},
		{"scnujw://assign/abc%20def", DeepLink{Target: "assign", ID: "abc def"}, true},
		// Invalid cases
		{"", DeepLink{}, false},
		{"https://grades", DeepLink{}, false},
		{"scnujw://assign", DeepLink{}, false},
		{"scnujw://assign/", DeepLink{}, false},
		{"scnujw://assign/a/b", DeepLink{}, false},
		{"scnujw://course", DeepLink{}, false},
		{"scnujw://grades/extra", DeepLink{}, false},
		{"scnujw://unknown", DeepLink{}, false},
		{"scnujw://user@grades", DeepLink{}, false},
	}

	for _, tc := range cases {
		got, ok := ParseDeepLink(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("ParseDeepLink(%q) = (%+v, %v), want (%+v, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}

	if got := BuildDeepLink("assign", "a/b"); got != "scnujw://assign/a%2Fb" {
		t.Errorf("BuildDeepLink(assign, a/b) = %q", got)
	}
	if got := BuildDeepLink("course", ""); got != "" {
		t.Errorf("BuildDeepLink(course, empty) = %q, want empty", got)
	}
	if got := BuildDeepLink("unknown", ""); got != "" {
		t.Errorf("BuildDeepLink(unknown) = %q, want empty", got)
	}
	for _, route := range []string{"grades", "inbox", "login", "plugins", "timetable"} {
		built := BuildDeepLink(route, "")
		parsed, ok := ParseDeepLink(built)
		if !ok || parsed.Target != route {
			t.Errorf("roundtrip %s failed: built=%q parsed=%+v ok=%v", route, built, parsed, ok)
		}
	}
}

func TestDispatchDiffGradesAggregationAndDedup(t *testing.T) {
	ctx := context.Background()
	fb := &fakeBackend{}
	store := newMemEventStore()
	eng := NewEngine(fb, store, nil)
	eng.NowFunc = func() time.Time { return time.Date(2026, 12, 28, 14, 0, 0, 0, time.Local) }
	settings := domain.DefaultSettings()

	// Single grade
	diff1 := domain.SyncDiff{
		NewGrades: []domain.Grade{{ID: "g1", Name: "计算机网络", Score: "92"}},
	}
	if err := eng.DispatchDiff(ctx, diff1, settings); err != nil {
		t.Fatalf("DispatchDiff single grade: %v", err)
	}
	if len(fb.sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(fb.sent))
	}
	if !strings.Contains(fb.sent[0].Body, "计算机网络") || !strings.Contains(fb.sent[0].Body, "92") {
		t.Errorf("unexpected single grade body: %q", fb.sent[0].Body)
	}
	if fb.sent[0].DeepLink != "scnujw://grades" {
		t.Errorf("unexpected deeplink: %q", fb.sent[0].DeepLink)
	}

	// Duplicate grade must not re-notify
	if err := eng.DispatchDiff(ctx, diff1, settings); err != nil {
		t.Fatalf("DispatchDiff dup grade: %v", err)
	}
	if len(fb.sent) != 1 {
		t.Fatalf("dup grade sent again: total=%d", len(fb.sent))
	}

	// Multiple grades aggregated into one notification
	diffMulti := domain.SyncDiff{
		NewGrades: []domain.Grade{
			{ID: "g1", Name: "计算机网络", Score: "92"}, // already notified
			{ID: "g2", Name: "数字信号处理", Score: "88"},
			{ID: "g3", Name: "通信原理", Score: "95"},
			{ID: "g4", Name: "软件工程", Score: "90"},
			{ID: "g5", Name: "Java程序设计", Score: "91"},
			{ID: "g6", Name: "概率论", Score: "86"},
			{ID: "g7", Name: "大学英语", Score: "89"},
		},
	}
	if err := eng.DispatchDiff(ctx, diffMulti, settings); err != nil {
		t.Fatalf("DispatchDiff multi grades: %v", err)
	}
	if len(fb.sent) != 2 {
		t.Fatalf("sent = %d, want 2", len(fb.sent))
	}
	agg := fb.sent[1]
	if agg.Title != "成绩更新 · 6 门" {
		t.Errorf("agg title = %q, want %q", agg.Title, "成绩更新 · 6 门")
	}
	if !strings.Contains(agg.Body, "等 6 门") {
		t.Errorf("agg body should summarize >5 grades: %q", agg.Body)
	}
}

func TestDispatchDiffAnnouncementsMessagesExams(t *testing.T) {
	ctx := context.Background()
	fb := &fakeBackend{}
	store := newMemEventStore()
	eng := NewEngine(fb, store, nil)
	eng.NowFunc = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local) }
	settings := domain.DefaultSettings()

	diff := domain.SyncDiff{
		NewAnnouncements: []domain.Announcement{
			{ID: "a1", CourseID: 10, CourseName: "通信原理", Subject: "实验报告提交说明"},
			{ID: "a2", CourseID: 10, CourseName: "通信原理", Subject: "下周调课"},
			{ID: "a3", CourseID: 20, CourseName: "软件工程", Subject: "答辩分组"},
		},
		NewMessages: []domain.JwxtMessage{
			{ID: "m1", Title: "停课通知", Content: "周三第3-4节停课"},
		},
		NewExams: []domain.Exam{
			{ID: "e1", Name: "数字信号处理", TimeText: "2027-01-10 09:00", Location: "教A201", Seat: "15"},
		},
	}

	if err := eng.DispatchDiff(ctx, diff, settings); err != nil {
		t.Fatalf("DispatchDiff: %v", err)
	}
	// 2 course announcement groups + 1 message + 1 exam = 4
	if len(fb.sent) != 4 {
		t.Fatalf("sent = %d, want 4: %+v", len(fb.sent), fb.sent)
	}

	var gotAnn10, gotAnn20, gotMsg, gotExam bool
	for _, m := range fb.sent {
		switch m.ID {
		case "announce:course:10":
			gotAnn10 = true
			if m.Priority != PrioritySilent {
				t.Errorf("announcement priority = %v, want silent", m.Priority)
			}
			if !strings.Contains(m.Body, "2 条新公告") {
				t.Errorf("course 10 body = %q", m.Body)
			}
		case "announce:course:20":
			gotAnn20 = true
			if m.Priority != PrioritySilent {
				t.Errorf("announcement priority = %v, want silent", m.Priority)
			}
		case "msg:m1":
			gotMsg = true
			if m.Priority != PriorityNormal || m.Kind != KindMessage {
				t.Errorf("msg priority/kind = %v/%v", m.Priority, m.Kind)
			}
			if m.DeepLink != "scnujw://inbox" {
				t.Errorf("msg deeplink = %q", m.DeepLink)
			}
		case "exam:e1":
			gotExam = true
			if !strings.Contains(m.Body, "2027-01-10 09:00") || !strings.Contains(m.Body, "教A201") {
				t.Errorf("exam body = %q", m.Body)
			}
		}
	}
	if !gotAnn10 || !gotAnn20 || !gotMsg || !gotExam {
		t.Errorf("missing expected notifications: ann10=%v ann20=%v msg=%v exam=%v", gotAnn10, gotAnn20, gotMsg, gotExam)
	}

	// Re-dispatching same diff sends nothing
	if err := eng.DispatchDiff(ctx, diff, settings); err != nil {
		t.Fatalf("DispatchDiff repeat: %v", err)
	}
	if len(fb.sent) != 4 {
		t.Fatalf("repeat sent = %d, want 4", len(fb.sent))
	}
}

func TestGranularTogglesAndAuthBypass(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)

	diff := domain.SyncDiff{
		NewGrades:        []domain.Grade{{ID: "g-gran", Name: "操作系统", Score: "93"}},
		NewExams:         []domain.Exam{{ID: "e-gran", Name: "操作系统", TimeText: "2027-01-12 09:00"}},
		NewAnnouncements: []domain.Announcement{{ID: "a-gran", CourseID: 55, CourseName: "操作系统", Subject: "考前通知"}},
		NewMessages:      []domain.JwxtMessage{{ID: "m-gran", Title: "调课", Content: "顺延一周"}},
	}

	// Disable all granular flags -> nothing dispatched
	fb := &fakeBackend{}
	eng := NewEngine(fb, newMemEventStore(), nil)
	eng.NowFunc = func() time.Time { return now }
	s := domain.DefaultSettings()
	s.NotifyGrades = false
	s.NotifyExams = false
	s.NotifyMoodle = false
	s.NotifyMessages = false

	if err := eng.DispatchDiff(ctx, diff, s); err != nil {
		t.Fatalf("DispatchDiff all granular off: %v", err)
	}
	if len(fb.sent) != 0 {
		t.Fatalf("expected 0 sent when all granular toggles off, got %d", len(fb.sent))
	}

	// Deadlines respect NotifyMoodle=false
	if err := eng.CheckDeadlines(ctx, now, []domain.Assignment{
		{ID: "a-off", Name: "作业", DueDate: now.Add(time.Hour).UnixMilli()},
	}, nil, s); err != nil {
		t.Fatalf("CheckDeadlines moodle off: %v", err)
	}
	if len(fb.sent) != 0 {
		t.Fatalf("expected 0 deadline notifications when NotifyMoodle=false, got %d", len(fb.sent))
	}

	// Enable only NotifyGrades -> only grade dispatched
	s.NotifyGrades = true
	if err := eng.DispatchDiff(ctx, diff, s); err != nil {
		t.Fatalf("DispatchDiff grades only: %v", err)
	}
	if len(fb.sent) != 1 || fb.sent[0].Kind != KindGrade {
		t.Fatalf("expected 1 grade notification, got %+v", fb.sent)
	}

	// Enable NotifyExams -> only exam dispatched (grade already deduped)
	s.NotifyExams = true
	if err := eng.DispatchDiff(ctx, diff, s); err != nil {
		t.Fatalf("DispatchDiff exams: %v", err)
	}
	if len(fb.sent) != 2 || fb.sent[1].ID != "exam:e-gran" {
		t.Fatalf("expected exam notification, got %+v", fb.sent)
	}

	// Enable NotifyMoodle -> announcement dispatched
	s.NotifyMoodle = true
	if err := eng.DispatchDiff(ctx, diff, s); err != nil {
		t.Fatalf("DispatchDiff moodle: %v", err)
	}
	if len(fb.sent) != 3 || fb.sent[2].Kind != KindAnnouncement {
		t.Fatalf("expected announcement notification, got %+v", fb.sent)
	}

	// Enable NotifyMessages -> message dispatched
	s.NotifyMessages = true
	if err := eng.DispatchDiff(ctx, diff, s); err != nil {
		t.Fatalf("DispatchDiff messages: %v", err)
	}
	if len(fb.sent) != 4 || fb.sent[3].Kind != KindMessage {
		t.Fatalf("expected message notification, got %+v", fb.sent)
	}

	// Auth expiry bypasses NotifyEnabled=false and keeps PriorityNormal + ID="auth"
	if err := eng.NotifyAuthExpired(ctx, "统一认证已过期"); err != nil {
		t.Fatalf("NotifyAuthExpired: %v", err)
	}
	if len(fb.sent) != 5 {
		t.Fatalf("sent = %d, want 5", len(fb.sent))
	}
	authMsg := fb.sent[4]
	if authMsg.ID != "auth" || authMsg.Kind != KindAuth || authMsg.Priority != PriorityNormal {
		t.Errorf("unexpected auth msg: %+v", authMsg)
	}
	if authMsg.DeepLink != "scnujw://login" {
		t.Errorf("auth deeplink = %q", authMsg.DeepLink)
	}
}

func TestCheckDeadlinesStages(t *testing.T) {
	ctx := context.Background()
	fb := &fakeBackend{}
	store := newMemEventStore()
	eng := NewEngine(fb, store, nil)
	settings := domain.DefaultSettings()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)

	assignments := []domain.Assignment{
		{ID: "as-24h", CourseName: "计算机网络", Name: "实验一", DueDate: now.Add(20 * time.Hour).UnixMilli()},
		{ID: "as-2h", CourseName: "软件工程", Name: "作业二", DueDate: now.Add(90 * time.Minute).UnixMilli()},
		{ID: "as-sub", CourseName: "软件工程", Name: "已提交作业", DueDate: now.Add(1 * time.Hour).UnixMilli(), Submitted: true},
		{ID: "as-far", CourseName: "通信原理", Name: "远期作业", DueDate: now.Add(48 * time.Hour).UnixMilli()},
		{ID: "as-past", CourseName: "通信原理", Name: "已逾期", DueDate: now.Add(-1 * time.Hour).UnixMilli()},
	}
	quizzes := []domain.Quiz{
		{ID: "q-2h", CourseID: 77, CourseName: "DSP", Name: "随堂测验", CloseDate: now.Add(45 * time.Minute).UnixMilli()},
	}

	if err := eng.CheckDeadlines(ctx, now, assignments, quizzes, settings); err != nil {
		t.Fatalf("CheckDeadlines: %v", err)
	}
	if len(fb.sent) != 3 {
		t.Fatalf("sent = %d, want 3: %+v", len(fb.sent), fb.sent)
	}

	byID := make(map[string]Message)
	for _, m := range fb.sent {
		byID[m.ID] = m
	}
	if m, ok := byID["assign:as-24h"]; !ok || m.Priority != PrioritySilent {
		t.Errorf("as-24h want PrioritySilent, got %+v ok=%v", m, ok)
	}
	if m, ok := byID["assign:as-2h"]; !ok || m.Priority != PriorityReminder || m.DeepLink != "scnujw://assign/as-2h" {
		t.Errorf("as-2h want PriorityReminder + deeplink, got %+v ok=%v", m, ok)
	}
	if m, ok := byID["quiz:q-2h"]; !ok || m.Priority != PriorityReminder || m.DeepLink != "scnujw://course/77" {
		t.Errorf("q-2h want PriorityReminder + course deeplink, got %+v ok=%v", m, ok)
	}

	// Re-checking at same time must not duplicate
	if err := eng.CheckDeadlines(ctx, now, assignments, quizzes, settings); err != nil {
		t.Fatalf("CheckDeadlines repeat: %v", err)
	}
	if len(fb.sent) != 3 {
		t.Fatalf("repeat sent = %d, want 3", len(fb.sent))
	}

	// Advancing as-24h into T-2h window triggers the 2h reminder stage once
	later := now.Add(19 * time.Hour)
	if err := eng.CheckDeadlines(ctx, later, assignments, nil, settings); err != nil {
		t.Fatalf("CheckDeadlines later: %v", err)
	}
	if len(fb.sent) != 4 {
		t.Fatalf("later sent = %d, want 4", len(fb.sent))
	}
	if fb.sent[3].ID != "assign:as-24h" || fb.sent[3].Priority != PriorityReminder {
		t.Errorf("expected stage escalation to PriorityReminder, got %+v", fb.sent[3])
	}
}

func TestCheckUpcomingClasses(t *testing.T) {
	ctx := context.Background()
	fb := &fakeBackend{}
	store := newMemEventStore()
	eng := NewEngine(fb, store, nil)
	settings := domain.DefaultSettings()

	// 2026-12-28 is a Monday (DayOfWeek = 1)
	now := time.Date(2026, 12, 28, 10, 8, 0, 0, time.Local) // 12 min before section 3 (10:20)
	courses := []domain.Course{
		{ID: "c1", Name: "通信原理", DayOfWeek: 1, StartSection: 3, WeekMask: 1 << 9, Room: "教A101"},     // week 10, matches
		{ID: "c2", Name: "错周课程", DayOfWeek: 1, StartSection: 3, WeekMask: 1 << 0, Room: "教A102"},     // week 1 only, skip
		{ID: "c3", Name: "下午课程", DayOfWeek: 1, StartSection: 5, WeekMask: 1 << 9, Room: "教A103"},     // 14:30, too far
		{ID: "c4", Name: "周二课程", DayOfWeek: 2, StartSection: 3, WeekMask: 1 << 9, Room: "教A104"},     // wrong weekday
	}

	if err := eng.CheckUpcomingClasses(ctx, now, 10, courses, settings); err != nil {
		t.Fatalf("CheckUpcomingClasses: %v", err)
	}
	if len(fb.sent) != 1 {
		t.Fatalf("sent = %d, want 1: %+v", len(fb.sent), fb.sent)
	}
	m := fb.sent[0]
	wantID := "class:c1:2026-12-28:3"
	if m.ID != wantID {
		t.Errorf("ID = %q, want %q", m.ID, wantID)
	}
	if m.Priority != PrioritySilent || m.Kind != KindClass {
		t.Errorf("priority/kind = %v/%v, want Silent/class", m.Priority, m.Kind)
	}
	if !strings.Contains(m.Body, "10:20") || !strings.Contains(m.Body, "教A101") {
		t.Errorf("unexpected class body: %q", m.Body)
	}

	// Dedup
	if err := eng.CheckUpcomingClasses(ctx, now, 10, courses, settings); err != nil {
		t.Fatalf("CheckUpcomingClasses repeat: %v", err)
	}
	if len(fb.sent) != 1 {
		t.Fatalf("repeat sent = %d, want 1", len(fb.sent))
	}

	// Disabled class reminder sends nothing
	settings.ClassReminder = false
	if err := eng.CheckUpcomingClasses(ctx, now.Add(1*time.Minute), 10, []domain.Course{
		{ID: "c5", Name: "另一门课", DayOfWeek: 1, StartSection: 3, WeekMask: 1 << 9, Room: "教B202"},
	}, settings); err != nil {
		t.Fatalf("CheckUpcomingClasses disabled: %v", err)
	}
	if len(fb.sent) != 1 {
		t.Fatalf("disabled class reminder should not send, got %d", len(fb.sent))
	}
}

func TestFallbackBackend(t *testing.T) {
	ctx := context.Background()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))

	primary := &fakeBackend{name: "winnotify", sendErr: errors.New("COM failed"), clearErr: errors.New("unsupported")}
	secondary := &fakeBackend{name: "mygo"}
	fb := NewFallbackBackend(primary, secondary, logger)

	if fb.Name() != "winnotify->mygo" {
		t.Errorf("Name = %q", fb.Name())
	}

	msg := Message{ID: "t1", Title: "Hello", Body: "World"}
	if err := fb.Send(ctx, msg); err != nil {
		t.Fatalf("FallbackBackend.Send: %v", err)
	}
	if len(secondary.sent) != 1 || secondary.sent[0].ID != "t1" {
		t.Fatalf("expected fallback to secondary, got %+v", secondary.sent)
	}
	if !strings.Contains(logBuf.String(), "falling back") {
		t.Errorf("expected fallback log, got %q", logBuf.String())
	}

	// Close routes to secondary which sent t1
	if err := fb.Close("t1"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(secondary.closed) != 1 || secondary.closed[0] != "t1" {
		t.Errorf("expected close on secondary, got %v", secondary.closed)
	}

	// ClearAll succeeds even when primary fails if secondary succeeds
	if err := fb.ClearAll(); err != nil {
		t.Fatalf("ClearAll: %v", err)
	}
	if secondary.cleared != 1 {
		t.Errorf("secondary.cleared = %d, want 1", secondary.cleared)
	}

	// Context cancellation does NOT fall back to secondary
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := fb.Send(canceledCtx, Message{ID: "t2"}); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if len(secondary.sent) != 1 {
		t.Errorf("canceled send should not fall back")
	}

	// Primary returning context.Canceled also does NOT fall back
	primaryCancel := &fakeBackend{name: "winnotify", sendErr: context.Canceled}
	fb2 := NewFallbackBackend(primaryCancel, secondary, logger)
	if err := fb2.Send(ctx, Message{ID: "t3"}); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled from primary, got %v", err)
	}
	if len(secondary.sent) != 1 {
		t.Errorf("primary context.Canceled should not fall back")
	}
}
