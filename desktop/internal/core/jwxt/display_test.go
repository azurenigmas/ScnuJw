package jwxt

import (
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

func TestParseExamSchedule(t *testing.T) {
	cases := []struct {
		raw      string
		want     ExamSchedule
		wantOK   bool
	}{
		{
			raw:    "2026-01-05(08:30-10:30)",
			want:   ExamSchedule{MonthDay: "01/05", TimeRange: "08:30-10:30", Year: "2026"},
			wantOK: true,
		},
		{
			raw:    "2026年1月9日 9:00至11:00",
			want:   ExamSchedule{MonthDay: "01/09", TimeRange: "09:00-11:00", Year: "2026"},
			wantOK: true,
		},
		{
			raw:    "2026-06-20",
			want:   ExamSchedule{MonthDay: "06/20", TimeRange: "", Year: "2026"},
			wantOK: true,
		},
		{
			raw:    "未放开",
			want:   ExamSchedule{},
			wantOK: false,
		},
		{
			raw:    "暂未开放查询",
			want:   ExamSchedule{},
			wantOK: false,
		},
		{
			raw:    "",
			want:   ExamSchedule{},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		got, ok := ParseExamSchedule(tc.raw)
		if ok != tc.wantOK || got != tc.want {
			t.Errorf("ParseExamSchedule(%q) = (%+v, %v), want (%+v, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestSplitExamPlace(t *testing.T) {
	cases := []struct {
		raw  string
		want ExamPlace
	}{
		{"石牌校区 第一教学楼 101", ExamPlace{Campus: "石牌校区", Room: "第一教学楼 101"}},
		{"(大学城校区) 教2栋305", ExamPlace{Campus: "大学城校区", Room: "教2栋305"}},
		{"（南海校区）综合楼201", ExamPlace{Campus: "南海校区", Room: "综合楼201"}},
		{"汕尾校区/北101", ExamPlace{Campus: "汕尾校区", Room: "北101"}},
		{"北302", ExamPlace{Campus: "", Room: "北302"}},
		{"未放开", ExamPlace{}},
		{"石牌校区 未开放", ExamPlace{}},
	}

	for _, tc := range cases {
		got := SplitExamPlace(tc.raw)
		if got != tc.want {
			t.Errorf("SplitExamPlace(%q) = %+v, want %+v", tc.raw, got, tc.want)
		}
	}
}

func TestExamCountdownNaturalCalendarDays(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 28, 22, 0, 0, 0, loc)

	cases := []struct {
		name       string
		examTime   time.Time
		tsOverride *int64
		wantLabel  string
		wantUrgent bool
		wantPast   bool
	}{
		{
			name:       "unreleased zero ts",
			tsOverride: ptrInt64(0),
			wantLabel:  "",
			wantUrgent: false,
			wantPast:   false,
		},
		{
			name:       "already past",
			examTime:   now.Add(-10 * time.Minute),
			wantLabel:  "已结束",
			wantUrgent: false,
			wantPast:   true,
		},
		{
			name:       "same day 30m away",
			examTime:   now.Add(30 * time.Minute),
			wantLabel:  "30 分钟后",
			wantUrgent: true,
			wantPast:   false,
		},
		{
			name:       "same day 1h30m away",
			examTime:   now.Add(90 * time.Minute),
			wantLabel:  "1 小时后",
			wantUrgent: true,
			wantPast:   false,
		},
		{
			name:       "next calendar day even when <24h away (cross midnight)",
			examTime:   time.Date(2026, 12, 29, 8, 30, 0, 0, loc),
			wantLabel:  "1 天后",
			wantUrgent: true,
			wantPast:   false,
		},
		{
			name:       "3 calendar days away is urgent",
			examTime:   time.Date(2026, 12, 31, 9, 0, 0, 0, loc),
			wantLabel:  "3 天后",
			wantUrgent: true,
			wantPast:   false,
		},
		{
			name:       "4 calendar days away is not urgent",
			examTime:   time.Date(2027, 1, 1, 9, 0, 0, 0, loc),
			wantLabel:  "4 天后",
			wantUrgent: false,
			wantPast:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts := tc.examTime.UnixMilli()
			if tc.tsOverride != nil {
				ts = *tc.tsOverride
			}
			label, urgent, past := ExamCountdown(ts, now)
			if label != tc.wantLabel || urgent != tc.wantUrgent || past != tc.wantPast {
				t.Fatalf("ExamCountdown = (%q, urgent=%v, past=%v), want (%q, urgent=%v, past=%v)",
					label, urgent, past, tc.wantLabel, tc.wantUrgent, tc.wantPast)
			}
		})
	}
}

func ptrInt64(v int64) *int64 { return &v }

func TestSortExamsForDisplay(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	exams := []domain.Exam{
		{ID: "past-old", Name: "旧考", Timestamp: now.Add(-48 * time.Hour).UnixMilli()},
		{ID: "unrel-b", Name: "通信原理", Timestamp: 0},
		{ID: "up-late", Name: "晚考", Timestamp: now.Add(72 * time.Hour).UnixMilli()},
		{ID: "past-recent", Name: "近考", Timestamp: now.Add(-2 * time.Hour).UnixMilli()},
		{ID: "unrel-a", Name: "数字信号处理", Timestamp: 0},
		{ID: "up-soon", Name: "早考", Timestamp: now.Add(24 * time.Hour).UnixMilli()},
	}

	sorted := SortExamsForDisplay(exams, now)
	wantOrder := []string{"up-soon", "up-late", "unrel-a", "unrel-b", "past-recent", "past-old"}
	if len(sorted) != len(wantOrder) {
		t.Fatalf("len = %d, want %d", len(sorted), len(wantOrder))
	}
	for i, id := range wantOrder {
		if sorted[i].ID != id {
			t.Fatalf("sorted[%d] = %s, want %s (full=%+v)", i, sorted[i].ID, id, sorted)
		}
	}
}

func TestResolveTermStart(t *testing.T) {
	term := domain.Term{XNM: "2026", XQM: "3"}
	key := TermStartStorageKey(term)
	if key != "semester_start_2026_3" {
		t.Fatalf("TermStartStorageKey = %q", key)
	}

	// Default when no override
	defStart, custom := ResolveTermStart(term, nil)
	if custom {
		t.Fatal("expected custom=false when overrides nil")
	}
	if defStart.Weekday() != time.Monday {
		t.Fatalf("expected Monday default start, got %v", defStart.Weekday())
	}

	// Valid override snaps non-Monday (2026-09-09 is Wednesday) to Monday (2026-09-07)
	ovStart, custom := ResolveTermStart(term, map[string]string{
		key: "2026-09-09",
	})
	if !custom {
		t.Fatal("expected custom=true for valid override")
	}
	if ovStart.Format("2006-01-02") != "2026-09-07" || ovStart.Weekday() != time.Monday {
		t.Fatalf("override start = %s (%v), want 2026-09-07 (Monday)", ovStart.Format("2006-01-02"), ovStart.Weekday())
	}

	// Invalid date falls back to default
	badStart, custom := ResolveTermStart(term, map[string]string{
		key: "not-a-date",
	})
	if custom || !badStart.Equal(defStart) {
		t.Fatalf("expected fallback to default on invalid override: custom=%v start=%v", custom, badStart)
	}
}
