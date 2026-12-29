package export

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

func TestExportICSBasicAndCampusTimes(t *testing.T) {
	term := domain.Term{XNM: "2026", XQM: "3"}
	start := time.Date(2026, 9, 7, 0, 0, 0, 0, time.Local)
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

	courses := []domain.Course{
		{
			ID:           "c1",
			Name:         "软件工程; 实验, 第一课\\A",
			DayOfWeek:    1,
			StartSection: 5,
			EndSection:   6,
			WeekMask:     jwxt.WeekMask("1-3周(单)"),
			WeeksText:    "1-3周(单)",
			Room:         "西2-301",
			Campus:       "汕尾校区",
			Teacher:      "王老师",
		},
		{
			ID:           "c2",
			Name:         "大学物理",
			DayOfWeek:    3,
			StartSection: 5,
			EndSection:   6,
			WeekMask:     jwxt.WeekMask("2周"),
			WeeksText:    "2周",
			Room:         "理教101",
			Campus:       "大学城校区",
			Teacher:      "李老师",
		},
	}

	res := ExportICS(courses, term, start, now)
	if res.EventCount != 3 {
		t.Fatalf("EventCount = %d, want 3 (weeks 1, 3 + week 2)", res.EventCount)
	}
	if !strings.HasPrefix(res.Text, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(res.Text, "END:VCALENDAR\r\n") {
		t.Fatal("missing VCALENDAR envelope or CRLF endings")
	}
	if !strings.Contains(res.Text, "DTSTART;TZID=Asia/Shanghai:20260907T143000") {
		t.Fatal("expected Shanwei section 5 start 14:30")
	}
	if !strings.Contains(res.Text, "DTEND;TZID=Asia/Shanghai:20260907T160000") {
		t.Fatal("expected Shanwei section 6 end 16:00")
	}
	if !strings.Contains(res.Text, "DTSTART;TZID=Asia/Shanghai:20260916T140000") {
		t.Fatal("expected HEMC section 5 start 14:00")
	}
	if !strings.Contains(res.Text, "DTEND;TZID=Asia/Shanghai:20260916T153000") {
		t.Fatal("expected HEMC section 6 end 15:30")
	}
	if !strings.Contains(res.Text, `SUMMARY:软件工程\; 实验\, 第一课\\A`) {
		t.Fatalf("expected RFC 5545 escaping, got:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "DTSTAMP:20260901T120000Z") {
		t.Fatal("expected UTC DTSTAMP")
	}
	if got := ICSFileName(term); got != "SCNU课表_2026-2027-1.ics" {
		t.Fatalf("ICSFileName = %q", got)
	}
}

func TestFoldLineUTF8Safe(t *testing.T) {
	line := "DESCRIPTION:" + strings.Repeat("计算机网络与分布式系统实验课程说明", 6)
	folded := FoldLine(line)
	if !utf8.ValidString(folded) {
		t.Fatal("FoldLine produced invalid UTF-8")
	}
	parts := strings.Split(folded, "\r\n")
	if len(parts) < 2 {
		t.Fatal("expected long line to fold")
	}
	for i, p := range parts {
		if len(p) > 75 {
			t.Fatalf("line %d exceeds 75 bytes: %d", i, len(p))
		}
		if i > 0 && !strings.HasPrefix(p, " ") {
			t.Fatalf("continuation line %d missing leading space", i)
		}
	}
}
