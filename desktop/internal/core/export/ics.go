package export

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

const crlf = "\r\n"

// ICSResult holds the exported RFC 5545 calendar content and number of generated events.
type ICSResult struct {
	Text       string
	EventCount int
}

// ExportICS converts courses into an RFC 5545 .ics calendar string (pure local, Asia/Shanghai).
// Each active week of each course becomes an explicit VEVENT so irregular and odd/even schedules
// never rely on RRULE.
func ExportICS(courses []domain.Course, term domain.Term, termStart time.Time, now ...time.Time) ICSResult {
	stampTime := time.Now().UTC()
	if len(now) > 0 && !now[0].IsZero() {
		stampTime = now[0].UTC()
	}
	stamp := stampTime.Format("20060102T150405Z")
	monday := time.Date(termStart.Year(), termStart.Month(), termStart.Day(), 0, 0, 0, 0, time.UTC)

	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//SCNU JW//Timetable Export//ZH",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
		"X-WR-CALNAME:" + EscapeText("SCNU 课表 "+jwxt.TermFullLabel(term)),
		"X-WR-TIMEZONE:Asia/Shanghai",
		"BEGIN:VTIMEZONE",
		"TZID:Asia/Shanghai",
		"BEGIN:STANDARD",
		"DTSTART:19700101T000000",
		"TZOFFSETFROM:+0800",
		"TZOFFSETTO:+0800",
		"TZNAME:CST",
		"END:STANDARD",
		"END:VTIMEZONE",
	}

	sorted := make([]domain.Course, len(courses))
	copy(sorted, courses)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].DayOfWeek != sorted[j].DayOfWeek {
			return sorted[i].DayOfWeek < sorted[j].DayOfWeek
		}
		return sorted[i].StartSection < sorted[j].StartSection
	})

	fallbackTable := jwxt.SectionTimesForCourses(sorted)
	count := 0

	for _, c := range sorted {
		table := jwxt.SectionTimesForCourse(c, fallbackTable)
		startHM := jwxt.SectionStart(table, c.StartSection)
		endHM := jwxt.SectionEnd(table, c.EndSection)
		if startHM == "" || endHM == "" {
			continue
		}
		sh, sm, ok1 := parseHM(startHM)
		eh, em, ok2 := parseHM(endHM)
		if !ok1 || !ok2 {
			continue
		}

		weeks := jwxt.ParseWeekNumbers(c.WeeksText)
		if len(weeks) == 0 {
			for w := 1; w <= 31; w++ {
				if jwxt.IncludesWeek(c.WeekMask, w) {
					weeks = append(weeks, w)
				}
			}
		}

		locParts := make([]string, 0, 2)
		if strings.TrimSpace(c.Campus) != "" {
			locParts = append(locParts, strings.TrimSpace(c.Campus))
		}
		if strings.TrimSpace(c.Room) != "" {
			locParts = append(locParts, strings.TrimSpace(c.Room))
		}
		location := strings.Join(locParts, " ")

		for _, w := range weeks {
			dayOffset := (w-1)*7 + (c.DayOfWeek - 1)
			date := monday.AddDate(0, 0, dayOffset)
			dtStart := fmt.Sprintf("%04d%02d%02dT%02d%02d00", date.Year(), date.Month(), date.Day(), sh, sm)
			dtEnd := fmt.Sprintf("%04d%02d%02dT%02d%02d00", date.Year(), date.Month(), date.Day(), eh, em)

			descParts := make([]string, 0, 3)
			if strings.TrimSpace(c.Teacher) != "" {
				descParts = append(descParts, "教师："+strings.TrimSpace(c.Teacher))
			}
			descParts = append(descParts, fmt.Sprintf("节次：第 %d-%d 节", c.StartSection, c.EndSection))
			descParts = append(descParts, fmt.Sprintf("周次：%s（第 %d 周）", c.WeeksText, w))
			desc := strings.Join(descParts, "\n")

			lines = append(lines,
				"BEGIN:VEVENT",
				"UID:"+eventUID(c.ID, w)+"@scnujw",
				"DTSTAMP:"+stamp,
				"DTSTART;TZID=Asia/Shanghai:"+dtStart,
				"DTEND;TZID=Asia/Shanghai:"+dtEnd,
				"SUMMARY:"+EscapeText(c.Name),
			)
			if location != "" {
				lines = append(lines, "LOCATION:"+EscapeText(location))
			}
			lines = append(lines,
				"DESCRIPTION:"+EscapeText(desc),
				"BEGIN:VALARM",
				"ACTION:DISPLAY",
				"DESCRIPTION:"+EscapeText(c.Name),
				"TRIGGER:-PT15M",
				"END:VALARM",
				"END:VEVENT",
			)
			count++
		}
	}

	lines = append(lines, "END:VCALENDAR")
	folded := make([]string, len(lines))
	for i, l := range lines {
		folded[i] = FoldLine(l)
	}
	return ICSResult{
		Text:       strings.Join(folded, crlf) + crlf,
		EventCount: count,
	}
}

// ICSFileName generates the default exported filename for term.
func ICSFileName(term domain.Term) string {
	y, err := strconv.Atoi(term.XNM)
	if err != nil {
		return "SCNU课表_" + term.XNM + ".ics"
	}
	sem := 2
	if term.XQM == "3" {
		sem = 1
	} else if term.XQM == "16" {
		sem = 3
	}
	return fmt.Sprintf("SCNU课表_%d-%d-%d.ics", y, y+1, sem)
}

// EscapeText applies RFC 5545 §3.3.11 text escaping.
func EscapeText(raw string) string {
	s := strings.ReplaceAll(raw, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\r\n", "\\n")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

// FoldLine folds a content line to at most 75 UTF-8 bytes per RFC 5545 §3.1
// without splitting multi-byte UTF-8 runes.
func FoldLine(line string) string {
	if len(line) <= 75 {
		return line
	}
	var sb strings.Builder
	used := 0
	limit := 75
	for _, r := range line {
		rs := string(r)
		n := len(rs)
		if used+n > limit {
			sb.WriteString(crlf)
			sb.WriteByte(' ')
			used = 0
			limit = 74
		}
		sb.WriteString(rs)
		used += n
	}
	return sb.String()
}

func eventUID(courseID string, week int) string {
	sum := sha1.Sum([]byte(fmt.Sprintf("%s#%d", courseID, week)))
	return hex.EncodeToString(sum[:])
}

func parseHM(hm string) (int, int, bool) {
	parts := strings.Split(hm, ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return h, m, true
}
