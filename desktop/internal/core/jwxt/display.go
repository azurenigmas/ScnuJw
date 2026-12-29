package jwxt

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

var (
	courseSuffixRe = regexp.MustCompile(`\s*[\(（][^\)）]*(?:学期|学年|汕尾|20\d{2}|\d{2}-\d{2})[^\)）]*[\)）]\s*$`)
	whitespaceRe   = regexp.MustCompile(`\s+`)
	tagRe          = regexp.MustCompile(`<[^>]+>`)
	examSchedRe    = regexp.MustCompile(`(\d{4})\D{1,2}(\d{1,2})\D{1,2}(\d{1,2})\D*?(\d{1,2}):(\d{2})\s*[-–~～至]\s*(\d{1,2}):(\d{2})`)
	examDateOnlyRe = regexp.MustCompile(`(\d{4})\D{1,2}(\d{1,2})\D{1,2}(\d{1,2})`)
	placeSplitRe   = regexp.MustCompile(`[\s/|·,，]+`)
	knownCampuses  = []string{"石牌校区", "大学城校区", "南海校区", "汕尾校区"}
)

// ExamSchedule holds parsed exam calendar date and clock range components.
type ExamSchedule struct {
	MonthDay  string
	TimeRange string
	Year      string
}

// ExamPlace holds separated campus and room strings for an exam location.
type ExamPlace struct {
	Campus string
	Room   string
}

// IsExamUnreleased reports whether a field contains placeholder text for unreleased exam info.
func IsExamUnreleased(raw string) bool {
	t := strings.TrimSpace(raw)
	return strings.Contains(t, "未放开") || strings.Contains(t, "未开放")
}

// ParseExamSchedule parses exam time text such as "2026-01-05(08:30-10:30)" into
// MonthDay ("01/05"), TimeRange ("08:30-10:30"), and Year ("2026").
func ParseExamSchedule(timeText string) (ExamSchedule, bool) {
	text := strings.TrimSpace(timeText)
	if text == "" || IsExamUnreleased(text) {
		return ExamSchedule{}, false
	}
	if m := examSchedRe.FindStringSubmatch(text); len(m) == 8 {
		mon, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		sh, _ := strconv.Atoi(m[4])
		sm, _ := strconv.Atoi(m[5])
		eh, _ := strconv.Atoi(m[6])
		em, _ := strconv.Atoi(m[7])
		return ExamSchedule{
			MonthDay:  fmt.Sprintf("%02d/%02d", mon, day),
			TimeRange: fmt.Sprintf("%02d:%02d-%02d:%02d", sh, sm, eh, em),
			Year:      m[1],
		}, true
	}
	if m := examDateOnlyRe.FindStringSubmatch(text); len(m) == 4 {
		mon, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		return ExamSchedule{
			MonthDay:  fmt.Sprintf("%02d/%02d", mon, day),
			TimeRange: "",
			Year:      m[1],
		}, true
	}
	return ExamSchedule{}, false
}

// SplitExamPlace splits an exam location into Campus and Room, filtering out
// unreleased placeholder markers and recognizing SCNU campus prefixes or parentheses.
func SplitExamPlace(location string) ExamPlace {
	text := strings.TrimSpace(location)
	if text == "" || IsExamUnreleased(text) {
		return ExamPlace{}
	}

	var campus string
	for _, c := range knownCampuses {
		if strings.Contains(text, c) {
			campus = c
			for _, pat := range []string{"(" + c + ")", "（" + c + "）", c} {
				text = strings.ReplaceAll(text, pat, " ")
			}
			break
		}
	}

	// Normalize outer parentheses around remaining room fragments when separated from campus.
	rawParts := placeSplitRe.Split(text, -1)
	seen := make(map[string]struct{}, len(rawParts))
	var rooms []string
	for _, p := range rawParts {
		p = strings.TrimSpace(p)
		if p == "" || IsExamUnreleased(p) {
			continue
		}
		trimmed := trimMatchingParens(p)
		if trimmed == "" || IsExamUnreleased(trimmed) {
			continue
		}
		if campus == "" && strings.HasSuffix(trimmed, "校区") {
			campus = trimmed
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		rooms = append(rooms, trimmed)
	}

	return ExamPlace{
		Campus: campus,
		Room:   strings.Join(rooms, " "),
	}
}

func trimMatchingParens(s string) string {
	for {
		switch {
		case strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") && len(s) >= 2:
			s = strings.TrimSpace(s[1 : len(s)-1])
		case strings.HasPrefix(s, "（") && strings.HasSuffix(s, "）") && len(s) > len("（）"):
			s = strings.TrimSpace(s[len("（") : len(s)-len("）")])
		default:
			return s
		}
	}
}

// ExamCountdown computes the display countdown label for an exam timestamp (unix ms)
// using natural calendar days in now's location.
func ExamCountdown(examTsMs int64, now time.Time) (label string, urgent bool, past bool) {
	if examTsMs <= 0 {
		return "", false, false
	}
	if now.UnixMilli() >= examTsMs {
		return "已结束", false, true
	}
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	examTime := time.UnixMilli(examTsMs).In(loc)
	dayDiff := calendarDaysBetween(now.In(loc), examTime)
	if dayDiff >= 1 {
		return fmt.Sprintf("%d 天后", dayDiff), dayDiff <= 3, false
	}
	rem := examTime.Sub(now)
	if rem >= time.Hour {
		return fmt.Sprintf("%d 小时后", int(rem/time.Hour)), true, false
	}
	mins := int(rem / time.Minute)
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("%d 分钟后", mins), true, false
}

func calendarDaysBetween(from, to time.Time) int {
	fromDay := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	toDay := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(toDay.Sub(fromDay) / (24 * time.Hour))
}

// SortExamsForDisplay returns a sorted copy of exams:
// upcoming (timestamp > now) ascending -> unreleased (timestamp <= 0) by name -> past descending.
func SortExamsForDisplay(exams []domain.Exam, now time.Time) []domain.Exam {
	out := append([]domain.Exam(nil), exams...)
	nowMs := now.UnixMilli()

	groupOf := func(ts int64) int {
		switch {
		case ts > nowMs:
			return 0
		case ts <= 0:
			return 1
		default:
			return 2
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ga, gb := groupOf(a.Timestamp), groupOf(b.Timestamp)
		if ga != gb {
			return ga < gb
		}
		switch ga {
		case 0:
			if a.Timestamp != b.Timestamp {
				return a.Timestamp < b.Timestamp
			}
		case 2:
			if a.Timestamp != b.Timestamp {
				return a.Timestamp > b.Timestamp
			}
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ID < b.ID
	})
	return out
}

// CleanCourseName strips redundant term/campus parenthetical suffixes from a Moodle course name.
func CleanCourseName(raw string) string {
	text := strings.TrimSpace(raw)
	for range 3 {
		next := strings.TrimSpace(courseSuffixRe.ReplaceAllString(text, ""))
		if next == text || next == "" {
			return text
		}
		text = next
	}
	return text
}

// SameCourse checks whether a timetable course name and a Moodle course name refer to the same course.
func SameCourse(a, b string) bool {
	x := strings.ToLower(whitespaceRe.ReplaceAllString(CleanCourseName(a), ""))
	y := strings.ToLower(whitespaceRe.ReplaceAllString(CleanCourseName(b), ""))
	if x == "" || y == "" {
		return false
	}
	if x == y {
		return true
	}
	if len([]rune(x)) < 2 || len([]rune(y)) < 2 {
		return false
	}
	return strings.Contains(x, y) || strings.Contains(y, x)
}

// CleanText strips HTML tags, decodes &nbsp; and basic entities, and collapses whitespace.
func CleanText(raw string) string {
	s := tagRe.ReplaceAllString(raw, " ")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = unescapeBasicHTML(s)
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(s, " "))
}
