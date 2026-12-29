package jwxt

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

const MaxWeek = 30

// CurrentTerm infers the current SCNU term from a calendar date.
// Aug-Dec -> year/3, Jan -> (year-1)/3, Feb-Jul -> (year-1)/12.
func CurrentTerm(today time.Time) domain.Term {
	m := today.Month()
	y := today.Year()
	switch {
	case m >= time.August:
		return domain.Term{XNM: strconv.Itoa(y), XQM: "3"}
	case m == time.January:
		return domain.Term{XNM: strconv.Itoa(y - 1), XQM: "3"}
	default:
		return domain.Term{XNM: strconv.Itoa(y - 1), XQM: "12"}
	}
}

// NextTerm returns the academic term immediately following term.
func NextTerm(term domain.Term) domain.Term {
	year, err := strconv.Atoi(term.XNM)
	if err != nil {
		return term
	}
	if term.XQM == "3" {
		return domain.Term{XNM: strconv.Itoa(year), XQM: "12"}
	}
	return domain.Term{XNM: strconv.Itoa(year + 1), XQM: "3"}
}

// PreviousTerm returns the academic term immediately preceding term.
func PreviousTerm(term domain.Term) domain.Term {
	year, err := strconv.Atoi(term.XNM)
	if err != nil {
		return term
	}
	if term.XQM == "3" {
		return domain.Term{XNM: strconv.Itoa(year - 1), XQM: "12"}
	}
	return domain.Term{XNM: strconv.Itoa(year), XQM: "3"}
}

// RecentTerms returns count recent terms (optionally prefixed with next term).
func RecentTerms(count int, today time.Time, includeNext bool) []domain.Term {
	cur := CurrentTerm(today)
	out := make([]domain.Term, 0, count+1)
	if includeNext {
		out = append(out, NextTerm(cur))
	}
	out = append(out, cur)
	for i := 1; i < count; i++ {
		out = append(out, PreviousTerm(out[len(out)-1]))
	}
	return out
}

// MondayOf returns the Monday (00:00:00 in d's location) of the week containing d.
func MondayOf(d time.Time) time.Time {
	wd := int(d.Weekday())
	if wd == 0 {
		wd = 7
	}
	offset := wd - 1
	return time.Date(d.Year(), d.Month(), d.Day()-offset, 0, 0, 0, 0, d.Location())
}

// DefaultTermStart returns the estimated Monday of week 1 for term.
// Autumn (3): Monday of Sep 1; Spring (12): Monday of Feb 15 of next calendar year.
func DefaultTermStart(term domain.Term) time.Time {
	year, err := strconv.Atoi(term.XNM)
	if err != nil {
		year = time.Now().Year()
	}
	var anchor time.Time
	if term.XQM == "3" {
		anchor = time.Date(year, time.September, 1, 0, 0, 0, 0, time.Local)
	} else {
		anchor = time.Date(year+1, time.February, 15, 0, 0, 0, 0, time.Local)
	}
	return MondayOf(anchor)
}

// WeekOf computes the teaching week (1..30) for today given termStart (Monday of week 1).
func WeekOf(termStart, today time.Time) int {
	startDay := time.Date(termStart.Year(), termStart.Month(), termStart.Day(), 0, 0, 0, 0, time.UTC)
	curDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	days := int(curDay.Sub(startDay).Hours() / 24)
	if days < 0 {
		return 1
	}
	week := days/7 + 1
	if week > MaxWeek {
		return MaxWeek
	}
	return week
}

// DaysUntilStart returns how many days remain until termStart, or 0 if already started.
func DaysUntilStart(termStart, today time.Time) int {
	startDay := time.Date(termStart.Year(), termStart.Month(), termStart.Day(), 0, 0, 0, 0, time.UTC)
	curDay := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	days := int(startDay.Sub(curDay).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

// TermFullLabel formats a term as "2025-2026 学年 第一学期".
func TermFullLabel(term domain.Term) string {
	year, err := strconv.Atoi(term.XNM)
	if err != nil {
		return term.XNM + " 学年"
	}
	suffix := "第二学期"
	if term.XQM == "3" {
		suffix = "第一学期"
	} else if term.XQM == "16" {
		suffix = "第三学期"
	}
	return fmt.Sprintf("%d-%d 学年 %s", year, year+1, suffix)
}

// TermShortLabel formats a term as "2025-26 秋".
func TermShortLabel(term domain.Term) string {
	year, err := strconv.Atoi(term.XNM)
	if err != nil {
		return term.XNM
	}
	season := "春"
	if term.XQM == "3" {
		season = "秋"
	} else if term.XQM == "16" {
		season = "夏"
	}
	return fmt.Sprintf("%d-%02d %s", year, (year+1)%100, season)
}

// TermKey returns a persistence key like "2025_3".
func TermKey(term domain.Term) string {
	return term.XNM + "_" + term.XQM
}

// TermStartStorageKey returns the settings map key for a term's start date override:
// "semester_start_<xnm>_<xqm>".
func TermStartStorageKey(term domain.Term) string {
	return "semester_start_" + term.XNM + "_" + term.XQM
}

// ResolveTermStart returns the Monday of week 1 for term, honoring any YYYY-MM-DD
// override in overrides keyed by TermStartStorageKey(term). The custom flag is true
// when a valid override was applied.
func ResolveTermStart(term domain.Term, overrides map[string]string) (start time.Time, custom bool) {
	if len(overrides) > 0 {
		if raw := strings.TrimSpace(overrides[TermStartStorageKey(term)]); raw != "" {
			if parsed, err := time.ParseInLocation("2006-01-02", raw, time.Local); err == nil {
				return MondayOf(parsed), true
			}
		}
	}
	return DefaultTermStart(term), false
}
