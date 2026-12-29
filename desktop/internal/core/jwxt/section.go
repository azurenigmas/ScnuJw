package jwxt

import (
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

// SectionTime represents a class period start/end in HH:mm format.
type SectionTime struct {
	Section int
	Start   string
	End     string
}

// CampusSchedule distinguishes the two official SCNU timetable schedules.
type CampusSchedule int

const (
	ScheduleShipaiShanwei CampusSchedule = iota
	ScheduleHemcNanhai
)

// ShipaiShanweiTimes is the schedule for 石牌校园 and 汕尾（滨海）校园.
var ShipaiShanweiTimes = []SectionTime{
	{1, "08:30", "09:10"},
	{2, "09:20", "10:00"},
	{3, "10:20", "11:00"},
	{4, "11:10", "11:50"},
	{5, "14:30", "15:10"},
	{6, "15:20", "16:00"},
	{7, "16:10", "16:50"},
	{8, "17:00", "17:40"},
	{9, "19:00", "19:40"},
	{10, "19:50", "20:30"},
	{11, "20:40", "21:20"},
}

// HemcNanhaiTimes is the schedule for 大学城校园 and 南海校园.
var HemcNanhaiTimes = []SectionTime{
	{1, "08:30", "09:10"},
	{2, "09:20", "10:00"},
	{3, "10:20", "11:00"},
	{4, "11:10", "11:50"},
	{5, "14:00", "14:40"},
	{6, "14:50", "15:30"},
	{7, "15:40", "16:20"},
	{8, "16:30", "17:10"},
	{9, "19:00", "19:40"},
	{10, "19:50", "20:30"},
	{11, "20:40", "21:20"},
}

// DefaultSectionTimes returns ShipaiShanweiTimes.
func DefaultSectionTimes() []SectionTime {
	return ShipaiShanweiTimes
}

// ScheduleOf maps a campus name to its schedule; returns false when unrecognized.
func ScheduleOf(campus string) (CampusSchedule, bool) {
	switch {
	case strings.Contains(campus, "大学城") || strings.Contains(campus, "南海"):
		return ScheduleHemcNanhai, true
	case strings.Contains(campus, "石牌") || strings.Contains(campus, "汕尾") || strings.Contains(campus, "滨海"):
		return ScheduleShipaiShanwei, true
	default:
		return ScheduleShipaiShanwei, false
	}
}

// TableOf returns the section times for a CampusSchedule.
func TableOf(s CampusSchedule) []SectionTime {
	if s == ScheduleHemcNanhai {
		return HemcNanhaiTimes
	}
	return ShipaiShanweiTimes
}

// SectionTimesForCourses chooses the most common recognized campus schedule in courses.
func SectionTimesForCourses(courses []domain.Course) []SectionTime {
	counts := map[CampusSchedule]int{}
	for _, c := range courses {
		if sched, ok := ScheduleOf(c.Campus); ok {
			counts[sched]++
		}
	}
	best := ScheduleShipaiShanwei
	bestCount := 0
	for sched, n := range counts {
		if n > bestCount {
			best = sched
			bestCount = n
		}
	}
	if bestCount == 0 {
		return DefaultSectionTimes()
	}
	return TableOf(best)
}

// SectionTimesForCourse selects the schedule for a single course, falling back when unrecognized.
func SectionTimesForCourse(course domain.Course, fallback []SectionTime) []SectionTime {
	if sched, ok := ScheduleOf(course.Campus); ok {
		return TableOf(sched)
	}
	if len(fallback) > 0 {
		return fallback
	}
	return DefaultSectionTimes()
}

// SectionStart returns HH:mm start time for section, or "" if not found.
func SectionStart(table []SectionTime, section int) string {
	for _, st := range table {
		if st.Section == section {
			return st.Start
		}
	}
	return ""
}

// SectionEnd returns HH:mm end time for section, or "" if not found.
func SectionEnd(table []SectionTime, section int) string {
	for _, st := range table {
		if st.Section == section {
			return st.End
		}
	}
	return ""
}
